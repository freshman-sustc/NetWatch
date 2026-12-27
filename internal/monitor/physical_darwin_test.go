package monitor

import "testing"

func TestMacPorts(t *testing.T) {
	raw := `Hardware Port: USB 10/100/1000 LAN
Device: en5
Ethernet Address: 00:00:00:00:00:00

Hardware Port: Wi-Fi
Device: en0

Hardware Port: Thunderbolt Bridge
Device: bridge0

Hardware Port: Virtual Adapter
Device: en8

Hardware Port: VPN
Device: utun0
`
	p := macPorts(raw)
	if len(p) != 2 || p["en0"] != "wifi" || p["en5"] != "ethernet" {
		t.Fatal(p)
	}
}
