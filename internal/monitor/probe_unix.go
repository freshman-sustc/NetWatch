//go:build linux || darwin

package monitor

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

var sequence atomic.Uint32

// Use a non-privileged ICMP datagram socket. The kernel may rewrite the ID,
// so match the peer, sequence and private payload, not the original ID.
func echo(target string, timeout int) int {
	return echoFrom(target, timeout, "0.0.0.0", "")
}

func physicalEcho(link PhysicalLink, timeout int) int {
	if !link.usable() {
		return Unavailable
	}
	return echoFrom(link.Gateway, timeout, link.source.String(), link.Name)
}

func echoFrom(target string, timeout int, source, dev string) int {
	if target == "" {
		return Skipped
	}
	ip := net.ParseIP(target).To4()
	if ip == nil {
		return Unavailable
	}
	conn, err := icmp.ListenPacket("udp4", source)
	if err != nil {
		return pingFrom(target, timeout, source, dev)
	}
	defer conn.Close()

	seq := sequence.Add(1)
	payload := [24]byte{'N', 'e', 't', 'W', 'a', 't', 'c', 'h'}
	binary.BigEndian.PutUint64(payload[8:], uint64(time.Now().UnixNano()))
	binary.BigEndian.PutUint32(payload[16:], seq)
	body := &icmp.Echo{ID: os.Getpid() & 0xffff, Seq: int(seq & 0xffff), Data: payload[:]}
	msg := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: body}
	packet, err := msg.Marshal(nil)
	if err != nil {
		return Unavailable
	}
	start := time.Now()
	if err = conn.SetDeadline(start.Add(time.Duration(timeout) * time.Millisecond)); err != nil {
		return Unavailable
	}
	if _, err = conn.WriteTo(packet, &net.UDPAddr{IP: ip}); err != nil {
		if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			return pingFrom(target, timeout, source, dev)
		}
		return Failed
	}
	buf := make([]byte, 1500)
	for {
		n, addr, err := conn.ReadFrom(buf)
		if err != nil {
			return Failed
		}
		peer, ok := addr.(*net.UDPAddr)
		if !ok || !peer.IP.Equal(ip) {
			continue
		}
		if matchesReply(buf[:n], body) {
			return int(time.Since(start).Milliseconds())
		}
	}
}

func matchesReply(packet []byte, request *icmp.Echo) bool {
	reply, err := icmp.ParseMessage(1, packet)
	if err != nil || reply.Type != ipv4.ICMPTypeEchoReply || reply.Code != 0 {
		return false
	}
	v, ok := reply.Body.(*icmp.Echo)
	return ok && v.Seq == request.Seq && bytes.Equal(v.Data, request.Data)
}

var pingMS = regexp.MustCompile(`time[=<]\s*([0-9]+(?:\.[0-9]+)?)\s*ms`)

func parsePing(out []byte) int {
	m := pingMS.FindSubmatch(out)
	if m == nil {
		return Unavailable
	}
	ms, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil || ms < 0 || ms > 60000 {
		return Unavailable
	}
	// "time<1 ms" means a sub-millisecond response. Rounding the upper
	// bound up to 1 would disagree with the native socket measurement.
	if bytes.HasPrefix(m[0], []byte("time<")) {
		return max(0, int(math.Ceil(ms))-1)
	}
	return int(ms)
}

// Some Linux distributions restrict ping sockets to specific groups. Only
// invoke a system-provided ping, with literal arguments and a bounded timeout.
func systemPing(target string, timeout int) int {
	return pingFrom(target, timeout, "0.0.0.0", "")
}

func pingFrom(target string, timeout int, source, dev string) int {
	ip, err := netip.ParseAddr(target)
	if err != nil || !ip.Is4() {
		return Unavailable
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Millisecond)
	defer cancel()
	for _, exe := range []string{"/sbin/ping", "/usr/bin/ping", "/bin/ping", "/usr/sbin/ping"} {
		args := []string{"-n", "-c", "1"}
		if dev != "" {
			args = append(args, pingSource(source, dev)...)
		}
		cmd := exec.CommandContext(ctx, exe, append(args, ip.String())...)
		cmd.Env = []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			return Failed
		}
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			continue
		}
		if err != nil {
			if bytes.Contains(out, []byte("Operation not permitted")) || bytes.Contains(out, []byte("Permission denied")) {
				return Unavailable
			}
			return Failed
		}
		return parsePing(out)
	}
	return Unavailable
}

func routeOutput(paths []string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	for _, p := range paths {
		cmd := exec.CommandContext(ctx, p, args...)
		cmd.Env = []string{"LC_ALL=C", "PATH=/usr/sbin:/usr/bin:/sbin:/bin"}
		out, err := cmd.Output()
		if err == nil {
			return string(out)
		}
		if !errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	return ""
}

// Strip non-address routes such as "link#4" on point-to-point adapters.
func parseRoute(out string) (string, string) {
	var gateway, dev string
	lines := strings.Fields(out)
	for i := 0; i+1 < len(lines); i++ {
		switch lines[i] {
		case "via", "gateway:":
			if ip, err := netip.ParseAddr(lines[i+1]); err == nil && ip.Is4() && !ip.IsUnspecified() {
				gateway = ip.String()
			}
		case "dev", "interface:":
			dev = lines[i+1]
		}
	}
	return gateway, dev
}

func signalPercent(dbm float64) int {
	if math.IsNaN(dbm) || dbm >= 0 || dbm < -130 {
		return Skipped
	}
	return max(0, min(100, int(math.Round(2*(dbm+100)))))
}
