package monitor

import (
	"math/bits"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

// IP_UNICAST_IF is a network-order index, unlike IPV6_UNICAST_IF.
// Only the monitoring socket is affected. No route or proxy is modified.
func bindDevice(fd uintptr, link PhysicalLink) error {
	const ipUnicastIF = 31
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipUnicastIF, int(bits.ReverseBytes32(uint32(link.index))))
}

func physicalInfo(index uint32) (windows.MibIfRow2, string) {
	row := windows.MibIfRow2{InterfaceIndex: index}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row) != nil || row.OperStatus != windows.IfOperStatusUp {
		return row, "unknown"
	}
	// First bit of InterfaceAndOperStatusFlags is HardwareInterface.
	if row.InterfaceAndOperStatusFlags&1 == 0 || row.Type == windows.IF_TYPE_TUNNEL {
		return row, "virtual"
	}
	if row.Type == windows.IF_TYPE_IEEE80211 || row.Type == windows.IF_TYPE_ETHERNET_CSMACD {
		return row, "physical"
	}
	return row, "unknown"
}

// Prefer the lowest-cost physical default route even if the primary is
// reached through a virtual adapter or a more specific tunnel route.
func discoverPhysical(primary string) (PhysicalLink, string) {
	link := PhysicalLink{WiFi: Skipped}
	var routed uint32
	route := "unknown"
	if ip, err := netip.ParseAddr(primary); err == nil && ip.Is4() && windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: ip.As4()}, &routed) == nil {
		_, route = physicalInfo(routed)
	}
	var table *windows.MibIpForwardTable2
	if windows.GetIpForwardTable2(windows.AF_INET, &table) != nil {
		return link, route
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	best := ^uint64(0)
	for _, r := range table.Rows() {
		if r.DestinationPrefix.PrefixLength != 0 || r.NextHop.Family != windows.AF_INET || r.Loopback != 0 {
			continue
		}
		row, kind := physicalInfo(r.InterfaceIndex)
		if kind != "physical" {
			continue
		}
		raw := (*windows.RawSockaddrInet4)(unsafe.Pointer(&r.NextHop))
		gw := netip.AddrFrom4(raw.Addr).String()
		ipif := windows.MibIpInterfaceRow{Family: windows.AF_INET, InterfaceIndex: r.InterfaceIndex}
		if windows.GetIpInterfaceEntry(&ipif) != nil {
			continue
		}
		cost := uint64(r.Metric) + uint64(ipif.Metric)
		if cost >= best {
			continue
		}
		src := physicalSource(int(r.InterfaceIndex), gw)
		if !src.Is4() {
			continue
		}
		best = cost
		link = PhysicalLink{Name: windows.UTF16ToString(row.Alias[:]), Kind: "ethernet", Gateway: gw, WiFi: Skipped, index: int(r.InterfaceIndex), source: src}
		if row.Type == windows.IF_TYPE_IEEE80211 {
			link.Kind = "wifi"
			link.WiFi = wifiQuality(row.InterfaceGuid.String())
		}
	}
	return link, route
}
