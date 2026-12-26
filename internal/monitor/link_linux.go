package monitor

import (
	"os"
	"strconv"
	"strings"
)

func linkFor(target string) (string, int) {
	out := routeOutput([]string{"/usr/sbin/ip", "/usr/bin/ip", "/sbin/ip", "/bin/ip"}, "-4", "-o", "route", "get", target)
	gw, dev := parseRoute(out)
	if dev == "" {
		return gw, Skipped
	}
	data, err := os.ReadFile("/proc/net/wireless")
	if err != nil {
		return gw, Skipped
	}
	return gw, wirelessQuality(string(data), dev)
}

func wirelessQuality(data, dev string) int {
	for _, line := range strings.Split(data, "\n") {
		name, values, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) != dev {
			continue
		}
		fields := strings.Fields(values)
		if len(fields) < 3 {
			break
		}
		dbm, err := strconv.ParseFloat(strings.TrimSuffix(fields[2], "."), 64)
		if err == nil {
			return signalPercent(dbm)
		}
	}
	return Skipped
}
