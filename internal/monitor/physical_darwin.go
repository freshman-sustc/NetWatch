package monitor

import (
	"net"
	"net/netip"
	"regexp"
	"strings"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

func bindDevice(fd uintptr, link PhysicalLink) error {
	return unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, link.index)
}
func pingSource(src, _ string) []string { return []string{"-S", src} }

var hardwareName = regexp.MustCompile(`^en[0-9]+$`)

// Require an Ethernet-style device listed among system hardware ports.
// Do not mistake a utun, a bridge, or a point-to-point route for a router.
func macPorts(out string) map[string]string {
	ports := make(map[string]string)
	var port string
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(line, "Hardware Port: "); ok {
			port = strings.ToLower(strings.TrimSpace(name))
		}
		if dev, ok := strings.CutPrefix(line, "Device: "); ok && hardwareName.MatchString(dev) && port != "" {
			switch {
			case strings.Contains(port, "wi-fi"), strings.Contains(port, "airport"):
				ports[dev] = "wifi"
			case !strings.Contains(port, "bridge") && !strings.Contains(port, "virtual"):
				ports[dev] = "ethernet"
			}
			port = ""
		}
	}
	return ports
}

func discoverPhysical(primary string) (PhysicalLink, string) {
	best := PhysicalLink{WiFi: Skipped}
	ports := macPorts(routeOutput([]string{"/usr/sbin/networksetup"}, "-listallhardwareports"))
	_, dev := parseRoute(routeOutput([]string{"/sbin/route", "/usr/sbin/route"}, "-n", "get", primary))
	kind := "unknown"
	if ports[dev] != "" {
		kind = "physical"
	} else if dev != "" && !hardwareName.MatchString(dev) {
		kind = "virtual"
	}
	data, err := route.FetchRIB(unix.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return best, kind
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, data)
	if err != nil {
		return best, kind
	}
	score := -1
	for _, msg := range msgs {
		r, ok := msg.(*route.RouteMessage)
		if !ok || r.Flags&unix.RTF_UP == 0 || r.Flags&(unix.RTF_REJECT|unix.RTF_BLACKHOLE|unix.RTF_HOST) != 0 || len(r.Addrs) <= unix.RTAX_NETMASK {
			continue
		}
		dst, ok := r.Addrs[unix.RTAX_DST].(*route.Inet4Addr)
		if !ok || dst.IP != [4]byte{} {
			continue
		}
		if mask, ok := r.Addrs[unix.RTAX_NETMASK].(*route.Inet4Addr); ok && mask.IP != [4]byte{} {
			continue
		}
		hop, ok := r.Addrs[unix.RTAX_GATEWAY].(*route.Inet4Addr)
		if !ok {
			continue
		}
		nic, err := net.InterfaceByIndex(r.Index)
		if err != nil || ports[nic.Name] == "" {
			continue
		}
		priority := 0
		if r.Flags&unix.RTF_IFSCOPE == 0 {
			priority++
		}
		if nic.Name == dev {
			priority += 2
		}
		if priority <= score {
			continue
		}
		gw := netip.AddrFrom4(hop.IP).String()
		src := physicalSource(r.Index, gw)
		if !src.Is4() {
			continue
		}
		score = priority
		best = PhysicalLink{Name: nic.Name, Kind: ports[nic.Name], Gateway: gw, WiFi: Skipped, index: r.Index, source: src}
	}
	if best.Kind == "wifi" {
		best.WiFi = macSignal(best.Name)
	}
	return best, kind
}
