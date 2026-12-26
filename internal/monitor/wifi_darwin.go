//go:build darwin && cgo

package monitor

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework CoreWLAN -framework Foundation
#import <Foundation/Foundation.h>
#import <CoreWLAN/CoreWLAN.h>
#include <stdlib.h>

// Query only RSSI on the routed adapter. Never scan or read a network name.
static int nwRSSI(const char *name) {
	@autoreleasepool {
		NSString *dev = [NSString stringWithUTF8String:name];
		CWWiFiClient *client = [CWWiFiClient sharedWiFiClient];
		CWInterface *iface = [client interfaceWithName:dev];
		if (iface == nil || ![iface.interfaceName isEqualToString:dev] || !iface.powerOn) return 0;
		return (int)iface.rssiValue;
	}
}
*/
import "C"
import (
	"strings"
	"unsafe"
)

func macSignal(dev string) int {
	if !strings.HasPrefix(dev, "en") {
		return Skipped
	}
	name := C.CString(dev)
	defer C.free(unsafe.Pointer(name))
	return signalPercent(float64(C.nwRSSI(name)))
}
