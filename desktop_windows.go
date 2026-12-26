package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/energye/systray"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	win "golang.org/x/sys/windows"
)

//go:embed winres/netwatch.ico
var winIcon []byte

func defaultDirectory() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	// Keep the Windows v1.0.0 database in place.
	return filepath.Join(base, "NetWatch"), nil
}
func (a *App) platformOptions(opts *options.App) {
	opts.Windows = &windows.Options{
		WebviewUserDataPath: filepath.Join(a.dir, "webview"), Theme: windows.Light, DisablePinchZoom: true,
		OnSuspend: func() { a.suspend(true) }, OnResume: func() { a.suspend(false) },
	}
}
func (a *App) startDesktop() {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(func() { a.initTray(winIcon) }, func() { a.trayReady.Store(false) })
	}()
}
func startupFailure(err error) {
	msg, _ := win.UTF16PtrFromString(fmt.Sprintf("NetWatch 启动失败\n%v", err))
	title, _ := win.UTF16PtrFromString("NetWatch")
	win.MessageBox(0, msg, title, win.MB_ICONERROR)
}
