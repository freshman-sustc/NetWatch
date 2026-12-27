package monitor

import (
	"net/netip"
	"testing"
)

func TestDiscoverPhysical(t *testing.T) {
	link, kind := discoverPhysical(Defaults().Primary)
	if kind != "virtual" && kind != "physical" && kind != "unknown" {
		t.Error("invalid route kind")
	}
	t.Logf("primary route %s, hardware link %t, kind %s", kind, link.usable(), link.Kind)
	if link.usable() {
		if _, err := netip.ParseAddr(link.Gateway); err != nil || link.Name == "" || link.Kind != "wifi" && link.Kind != "ethernet" {
			t.Error("incomplete link")
		}
	} else if link.Gateway != "" || physicalEcho(link, 400) != Unavailable {
		t.Error("uncertain route reported as physical")
	}
}
