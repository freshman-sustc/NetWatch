package monitor

import (
	"encoding/binary"
	"net"
	"net/netip"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	ipHelper     = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpOpen     = ipHelper.NewProc("IcmpCreateFile")
	icmpSend     = ipHelper.NewProc("IcmpSendEcho")
	icmpSendFrom = ipHelper.NewProc("IcmpSendEcho2Ex")
	icmpClose    = ipHelper.NewProc("IcmpCloseHandle")
)

// Use the interface that actually routes to the primary target. Do not silently
// attribute connectivity to some other adapter on VPN or multi-homed systems.
func linkFor(target string) (string, int) {
	ip, err := netip.ParseAddr(target)
	if err != nil || !ip.Is4() {
		return "", Skipped
	}
	var index uint32
	if windows.GetBestInterfaceEx(&windows.SockaddrInet4{Addr: ip.As4()}, &index) != nil {
		return "", Skipped
	}
	size := uint32(15000)
	for attempt := 0; attempt < 3; attempt++ {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err = windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return "", Skipped
		}
		for a := first; a != nil; a = a.Next {
			if a.IfIndex != index || a.OperStatus != windows.IfOperStatusUp {
				continue
			}
			signal := Skipped
			if a.IfType == windows.IF_TYPE_IEEE80211 && a.AdapterName != nil {
				signal = wifiQuality(windows.BytePtrToString(a.AdapterName))
			}
			for gw := a.FirstGatewayAddress; gw != nil; gw = gw.Next {
				if gw.Address.Sockaddr == nil {
					continue
				}
				ip := gw.Address.IP().To4()
				if ip != nil && !ip.IsUnspecified() {
					return ip.String(), signal
				}
			}
			return "", signal
		}
		break
	}
	return "", Skipped
}

func echo(target string, timeout int) int {
	return echoFrom(target, timeout, nil)
}

func physicalEcho(link PhysicalLink, timeout int) int {
	if !link.usable() {
		return Unavailable
	}
	return echoFrom(link.Gateway, timeout, link.source.AsSlice())
}

func echoFrom(target string, timeout int, src []byte) int {
	if target == "" {
		return Skipped
	}
	ip := net.ParseIP(target).To4()
	if ip == nil {
		return Failed
	}
	handle, _, _ := icmpOpen.Call()
	if handle == uintptr(windows.InvalidHandle) || handle == 0 {
		return Unavailable
	}
	defer icmpClose.Call(handle)
	payload := [32]byte{'N', 'e', 't', 'W', 'a', 't', 'c', 'h'}
	// ICMP_ECHO_REPLY starts with IPv4 address, status and RTT (three DWORDs)
	// on both 32-bit and 64-bit Windows. Leave room for options, data and errors.
	var reply [64]uint32
	var n uintptr
	if src == nil {
		n, _, _ = icmpSend.Call(handle, uintptr(binary.LittleEndian.Uint32(ip)), uintptr(unsafe.Pointer(&payload[0])),
			uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply), uintptr(timeout))
	} else {
		n, _, _ = icmpSendFrom.Call(handle, 0, 0, 0, uintptr(binary.LittleEndian.Uint32(src)), uintptr(binary.LittleEndian.Uint32(ip)),
			uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), 0, uintptr(unsafe.Pointer(&reply[0])), unsafe.Sizeof(reply), uintptr(timeout))
	}
	if n == 0 || reply[1] != 0 {
		return Failed
	}
	return int(reply[2])
}
