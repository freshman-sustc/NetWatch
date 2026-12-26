package monitor

import (
	"context"
	"os"
	"testing"
)

func TestNativeEcho(t *testing.T) {
	if got := echo("127.0.0.1", 1000); got < 0 {
		t.Fatal("Windows ICMP loopback did not respond")
	}
	if got := echo("", 1000); got != Skipped {
		t.Fatal("absent gateway must be skipped")
	}
}

func TestLiveProbe(t *testing.T) {
	if os.Getenv("NETWATCH_LIVE_TEST") != "1" {
		t.Skip("set NETWATCH_LIVE_TEST=1 for external connectivity test")
	}
	s := Probe(context.Background(), Defaults())
	s.prepare(nil)
	if s.WiFi != Skipped && (s.WiFi < 0 || s.WiFi > 100) {
		t.Fatalf("invalid wireless quality: %d", s.WiFi)
	}
	t.Logf("Wi-Fi quality available on routed interface: %t", s.WiFi >= 0)
	t.Logf("gateway available=%t; gateway=%d primary=%d backup=%d dns=%d tcp=%d; status=%s",
		s.Gateway != "", s.G, s.P, s.B, s.D, s.TCP, s.Kind)
	if s.P < 0 && s.B < 0 && s.TCP < 0 {
		t.Fatal("no external response")
	}
}
