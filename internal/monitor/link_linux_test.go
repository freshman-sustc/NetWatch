package monitor

import "testing"

func TestWirelessQuality(t *testing.T) {
	data := "Inter-| sta | Quality\n  wlan0: 0000   52.  -58.  -256  0\n wlp3s0: 0000    0.  0.  0\n"
	if wirelessQuality(data, "wlan0") != 84 || wirelessQuality(data, "enp0s1") != Skipped || wirelessQuality(data, "wlp3s0") != Skipped {
		t.Fatal("signal reported for wrong interface or unavailable reading")
	}
}
