package monitor

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var (
	wlan      = windows.NewLazySystemDLL("wlanapi.dll")
	openWLAN  = wlan.NewProc("WlanOpenHandle")
	queryWLAN = wlan.NewProc("WlanQueryInterface")
	closeWLAN = wlan.NewProc("WlanCloseHandle")
	freeWLAN  = wlan.NewProc("WlanFreeMemory")
)

// The realtime quality opcode deliberately omits SSIDs, BSSIDs and location
// data. On older systems leave the measurement absent instead of scanning.
func wifiQuality(name string) int {
	const realtimeConnectionQuality = 19
	id, err := windows.GUIDFromString(name)
	if err != nil || openWLAN.Find() != nil || queryWLAN.Find() != nil || closeWLAN.Find() != nil || freeWLAN.Find() != nil {
		return Skipped
	}
	var handle windows.Handle
	var version, size uint32
	result, _, _ := openWLAN.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&handle)))
	if result != 0 {
		return Skipped
	}
	defer closeWLAN.Call(uintptr(handle), 0)
	// WLAN_REALTIME_CONNECTION_QUALITY begins with two DWORDs, PHY type and link quality.
	var data *struct{ PHY, Quality uint32 }
	result, _, _ = queryWLAN.Call(uintptr(handle), uintptr(unsafe.Pointer(&id)), realtimeConnectionQuality, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
	if result != 0 || data == nil {
		return Skipped
	}
	defer freeWLAN.Call(uintptr(unsafe.Pointer(data)))
	if size < 8 || data.Quality > 100 {
		return Skipped
	}
	return int(data.Quality)
}
