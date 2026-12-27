package monitor

import (
	"net"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func bindDevice(fd uintptr, link PhysicalLink) error {
	return unix.BindToDevice(int(fd), link.Name)
}

func pingSource(_, dev string) []string { return []string{"-I", dev} }

func linuxRouteKind(dev string) string {
	if dev == "" || dev == "." || dev == ".." || strings.ContainsRune(dev, '/') {
		return "unknown"
	}
	base := "/sys/class/net/" + dev
	if _, err := os.Stat(base + "/device"); os.IsNotExist(err) {
		if _, err = os.Stat(base); err == nil {
			return "virtual"
		}
	}
	t, err := os.ReadFile(base + "/type")
	if err == nil && strings.TrimSpace(string(t)) == "1" {
		if _, err := os.Stat(base + "/device"); err == nil {
			return "physical"
		}
	}
	return "unknown"
}

func linuxDefaults(out string, lookup func(string, string) PhysicalLink) PhysicalLink {
	best := PhysicalLink{WiFi: Skipped}
	var lowest uint64
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] != "default" || strings.Contains(line, "linkdown") || strings.Contains(line, "nexthop") {
			continue
		}
		gw, dev := parseRoute(line)
		if dev == "" || gw == "" {
			continue
		}
		var metric uint64
		for i, field := range fields {
			if field == "metric" && i+1 < len(fields) {
				metric, _ = strconv.ParseUint(fields[i+1], 10, 32)
			}
		}
		if best.usable() && metric >= lowest {
			continue
		}
		if link := lookup(dev, gw); link.usable() {
			best, lowest = link, metric
		}
	}
	return best
}

func discoverPhysical(primary string) (PhysicalLink, string) {
	paths := []string{"/usr/sbin/ip", "/usr/bin/ip", "/sbin/ip", "/bin/ip"}
	_, dev := parseRoute(routeOutput(paths, "-4", "-o", "route", "get", primary))
	out := routeOutput(paths, "-4", "-o", "route", "show", "default")
	best := linuxDefaults(out, func(dev, gw string) PhysicalLink {
		if linuxRouteKind(dev) != "physical" {
			return PhysicalLink{}
		}
		nic, err := net.InterfaceByName(dev)
		if err != nil {
			return PhysicalLink{}
		}
		l := PhysicalLink{Name: dev, Gateway: gw, Kind: "ethernet", WiFi: Skipped, index: nic.Index, source: physicalSource(nic.Index, gw)}
		if _, err := os.Stat("/sys/class/net/" + dev + "/wireless"); err == nil {
			l.Kind = "wifi"
			data, _ := os.ReadFile("/proc/net/wireless")
			l.WiFi = wirelessQuality(string(data), dev)
		}
		return l
	})
	return best, linuxRouteKind(dev)
}
