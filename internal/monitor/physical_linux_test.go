package monitor

import (
	"net/netip"
	"testing"
)

func TestLinuxPhysicalRoute(t *testing.T) {
	raw := `default via 198.18.0.2 dev tun0 metric 1
default via 192.0.2.1 dev eth0 metric 100
default via 192.0.2.1 dev eth2 metric 50 linkdown
default via 192.0.2.1 dev wlan0 metric 60
default via 192.0.2.1 dev eth9 metric 200`
	l := linuxDefaults(raw, func(dev, gw string) PhysicalLink {
		if dev == "tun0" {
			return PhysicalLink{}
		}
		return PhysicalLink{Name: dev, index: 2, Gateway: gw, source: netip.MustParseAddr("192.0.2.10")}
	})
	if l.Name != "wlan0" || l.Gateway != "192.0.2.1" {
		t.Fatal(l)
	}
	if linuxRouteKind("lo") != "virtual" {
		t.Error("loopback classified as hardware")
	}
}
