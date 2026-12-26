//go:build darwin || linux

package monitor

import (
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"testing"
)

func TestGatewayParsing(t *testing.T) {
	for _, v := range []struct{ txt, gw, dev string }{
		{"203.0.113.4 via 192.0.2.1 dev wlan0 src 192.0.2.34", "192.0.2.1", "wlan0"},
		{"203.0.113.4 dev tun0 scope link", "", "tun0"},
		{"route to: 203.0.113.4\n gateway: 192.0.2.1\n interface: en0\n", "192.0.2.1", "en0"},
		{"gateway: link#11\ninterface: utun2", "", "utun2"},
		{"", "", ""},
	} {
		gw, dev := parseRoute(v.txt)
		if gw != v.gw || dev != v.dev {
			t.Fatalf("%q -> %q %q", v.txt, gw, dev)
		}
	}
}

func TestDatagramValidation(t *testing.T) {
	q := &icmp.Echo{ID: 15, Seq: 12, Data: []byte("example")}
	r := &icmp.Echo{ID: 222, Seq: 12, Data: []byte("example")}
	m := icmp.Message{Type: ipv4.ICMPTypeEchoReply, Body: r}
	raw, err := m.Marshal(nil)
	if err != nil || !matchesReply(raw, q) {
		t.Fatalf("matching reply rejected: %v", err)
	}
	q.Seq++
	if matchesReply(raw, q) || matchesReply(nil, q) {
		t.Fatal("invalid sequence accepted")
	}
	q.Seq--
	q.Data[0] = 'z'
	if matchesReply(raw, q) {
		t.Fatal("foreign datagram accepted")
	}
}

func TestCommandFallback(t *testing.T) {
	for input, want := range map[string]int{
		"time=10.45 ms": 10, "time<1 ms": 0, "time=1.77ms": 1,
		"time=1 ms": 1, "time<0.1 ms": 0, "no response": Unavailable,
	} {
		if got := parsePing([]byte(input)); got != want {
			t.Errorf("%q got %d", input, got)
		}
	}
	if got := systemPing("127.0.0.1", 1500); got < 0 {
		t.Fatalf("system ping failed: %d", got)
	}
	if got := systemPing("-V", 300); got != Unavailable {
		t.Fatal("invalid target accepted")
	}
	if signalPercent(-68) != 64 || signalPercent(-45) != 100 || signalPercent(0) != Skipped || signalPercent(-105) != 0 {
		t.Fatal("bad dBm mapping")
	}
}
