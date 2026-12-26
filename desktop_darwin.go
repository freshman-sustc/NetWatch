package main

/*
#cgo darwin LDFLAGS: -framework Cocoa -framework UniformTypeIdentifiers
void nwInstallMenu(void);
void nwDisplayError(const char *);
#include <stdlib.h>
*/
import "C"

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

var desktop atomic.Pointer[App]

func defaultDirectory() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "NetWatch"), nil
}

func startupFailure(err error) {
	msg := C.CString(err.Error())
	defer C.free(unsafe.Pointer(msg))
	C.nwDisplayError(msg)
}

func (a *App) platformOptions(opts *options.App) {
	opts.Mac = &mac.Options{About: &mac.AboutInfo{Title: "NetWatch " + version, Message: "网络质量记录仪", Icon: appIcon}}
	m := menu.NewMenu()
	netwatch := m.AddSubmenu("NetWatch")
	netwatch.AddText("显示主窗口", nil, func(*menu.CallbackData) { go a.show() })
	netwatch.AddSeparator()
	netwatch.AddText("退出 NetWatch", keys.CmdOrCtrl("q"), func(*menu.CallbackData) { go a.ExitApp() })
	m.Append(menu.EditMenu())
	m.Append(menu.WindowMenu())
	opts.Menu = m
}

func (a *App) startDesktop() {
	desktop.Store(a)
	C.nwInstallMenu()
}

func (a *App) stopDesktop() { desktop.Store(nil) }

//export nwMenuAction
func nwMenuAction(action C.int) {
	a := desktop.Load()
	if a == nil || a.quitting.Load() {
		return
	}
	switch int(action) {
	case 0:
		a.trayReady.Store(true)
	case 1:
		go a.show()
	case 2:
		go a.rec.Pause(!a.rec.Status().Paused)
	case 3:
		go a.ExitApp()
	case 4:
		a.suspend(true)
	case 5:
		a.suspend(false)
	case 6:
		if !a.visible.Load() {
			go a.show()
		}
	}
}
