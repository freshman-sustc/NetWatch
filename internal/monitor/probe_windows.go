package monitor

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ipHelper  = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpOpen  = ipHelper.NewProc("IcmpCreateFile")
	icmpSend  = ipHelper.NewProc("IcmpSendEcho")
	icmpClose = ipHelper.NewProc("IcmpCloseHandle")
)

// Use the interface that actually routes to the primary target. Do not silently
// attribute connectivity to some other adapter on VPN or multi-homed systems.
func linkFor(target string) (string, int) {
	ip, err := netip.ParseAddr(target)
	if err != nil || !ip.Is4() {
		return "", Skipped
	}
	var index uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: ip.As4()}, &index) != nil {
		return "", Skipped
	}
	size := uint32(15000)
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err = windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return "", Skipped
		}
		for a := first; a != nil; a = a.Next {
			if a.IfIndex != index || a.OperStatus != windows.IfOperStatusUp {
				continue
			}
			signal := Skipped
			if a.IfType == windows.IF_TYPE_IEEE80211 && a.AdapterName != nil {
				signal = wifiQuality(windows.BytePtrToString(a.AdapterName))
			}
			for gw := a.FirstGatewayAddress; gw != nil; gw = gw.Next {
				if gw.Address.Sockaddr == nil {
					continue
				}
				ip := gw.Address.IP().To4()
				if ip != nil && !ip.IsUnspecified() {
					return ip.String(), signal
				}
			}
			return "", signal
		}
		break
	}
	return "", Skipped
}

func echo(target string, timeout int) int {
	if target == "" {
		return Skipped
	}
	ip := net.ParseIP(target).To4()
	if ip == nil {
		return Failed
	}
	handle, _, _ := icmpOpen.Call()
	if handle == uintptr(windows.InvalidHandle) || handle == 0 {
		return Failed
	}
	defer icmpClose.Call(handle)
	payload := [32]byte{'N', 'e', 't', 'W', 'a', 't', 'c', 'h'}
	// ICMP_ECHO_REPLY starts with IPv4 address, status and RTT (three DWORDs)
	// on both 32-bit and 64-bit Windows. Leave room for options, data and errors.
	var reply [64]uint32
	n, _, _ := icmpSend.Call(handle, uintptr(binary.LittleEndian.Uint32(ip)), uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply), uintptr(timeout))
	if n == 0 || reply[1] != 0 {
		return Failed
	}
	return int(reply[2])
}

func lookup(ctx context.Context, host string, timeout time.Duration) int {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil || len(ips) == 0 {
		return Failed
	}
	return int(time.Since(start).Milliseconds())
}

func connect(ctx context.Context, target string, timeout time.Duration) int {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(target, "443"))
	if err != nil {
		return Failed
	}
	elapsed := time.Since(start)
	conn.Close()
	return int(elapsed.Milliseconds())
}

// Probe performs at most one ICMP echo per target per cycle. TCP is an
// independent cross-check, never mixed into ICMP latency or packet loss.
func Probe(ctx context.Context, c Config) Sample {
	return probes{linkFor, echo, lookup, connect}.run(ctx, c)
}

type probes struct {
	link   func(string) (string, int)
	echo   func(string, int) int
	lookup func(context.Context, string, time.Duration) int
	tcp    func(context.Context, string, time.Duration) int
}

func (p probes) run(ctx context.Context, c Config) Sample {
	s := Sample{At: time.Now().UnixMilli(), Primary: c.Primary, Backup: c.Backup, Host: c.Host, Gateway: c.Gateway,
		Interval: c.Interval, Threshold: c.Threshold, TCP: Skipped}
	gateway, signal := p.link(s.Primary)
	s.WiFi = signal
	if s.Gateway == "" {
		s.Gateway = gateway
	}
	timeout := time.Duration(c.Timeout) * time.Millisecond
	var wg sync.WaitGroup
	wg.Go(func() { s.P = p.echo(s.Primary, c.Timeout) })
	wg.Go(func() { s.B = p.echo(s.Backup, c.Timeout) })
	wg.Go(func() { s.G = p.echo(s.Gateway, c.Timeout) })
	wg.Go(func() { s.D = p.lookup(ctx, s.Host, timeout) })
	wg.Wait()
	if ctx.Err() == nil && s.P < 0 && s.B < 0 {
		var a, b int
		wg.Go(func() { a = p.tcp(ctx, s.Primary, timeout) })
		wg.Go(func() { b = p.tcp(ctx, s.Backup, timeout) })
		wg.Wait()
		s.TCP = a
		if a < 0 || (b >= 0 && b < a) {
			s.TCP = b
		}
	}
	return s
}
