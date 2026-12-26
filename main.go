package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/energye/systray"
	"github.com/freshman-sustc/NetWatch/internal/monitor"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	win "golang.org/x/sys/windows"
)

//go:embed all:ui/dist
var assets embed.FS

//go:embed winres/netwatch.ico
var icon []byte

type App struct {
	ctx       context.Context
	dir       string
	ready     chan struct{}
	startErr  error
	store     *monitor.Store
	rec       *monitor.Recorder
	trayReady atomic.Bool
	quitting  atomic.Bool
	visible   atomic.Bool
}

func (a *App) init(ctx context.Context) {
	defer close(a.ready)
	a.ctx = ctx
	a.visible.Store(true)
	a.store, a.startErr = monitor.Open(a.dir)
	if a.startErr != nil {
		return
	}
	a.rec, a.startErr = monitor.NewRecorder(a.store, func() {
		if a.visible.Load() && !a.quitting.Load() {
			wr.EventsEmit(ctx, "refresh")
		}
	})
	if a.startErr != nil {
		a.store.Close()
		return
	}
	a.rec.Start()
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(a.initTray, func() { a.trayReady.Store(false) })
	}()
}

func (a *App) initTray() {
	systray.SetIcon(icon)
	systray.SetTooltip("NetWatch · 网络质量记录仪")
	systray.SetOnClick(func(systray.IMenu) { go a.show() })
	systray.AddMenuItem("打开 NetWatch", "").Click(func() { go a.show() })
	systray.AddMenuItem("暂停 / 继续监测", "").Click(func() { go func() { a.rec.Pause(!a.rec.Status().Paused) }() })
	systray.AddSeparator()
	systray.AddMenuItem("退出 NetWatch", "").Click(func() { go a.ExitApp() })
	a.trayReady.Store(true)
}

func (a *App) show() {
	<-a.ready
	if a.quitting.Load() {
		return
	}
	a.visible.Store(true)
	wr.WindowShow(a.ctx)
	if wr.WindowIsMinimised(a.ctx) {
		wr.WindowUnminimise(a.ctx)
	}
	wr.EventsEmit(a.ctx, "refresh")
}

func (a *App) beforeClose(ctx context.Context) bool {
	select {
	case <-a.ready:
		if !a.quitting.Load() && a.trayReady.Load() && a.rec.Status().Config.Tray {
			a.visible.Store(false)
			wr.WindowHide(ctx)
			return true
		}
	default:
	}
	return false
}

func (a *App) suspend(v bool) {
	select {
	case <-a.ready:
		if a.rec != nil {
			a.rec.Suspend(v)
		}
	default:
	}
}

func (a *App) shutdown(context.Context) {
	a.quitting.Store(true)
	<-a.ready
	if a.trayReady.Load() {
		systray.Quit()
	}
	if a.rec != nil {
		a.rec.Stop()
	}
}

func (a *App) ExitApp() {
	<-a.ready
	a.quitting.Store(true)
	wr.Quit(a.ctx)
}

// A marker beside the executable keeps both SQLite and WebView state on the
// same drive. No registry writes or changes to the system profile are needed.
func dataDirectory() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(exe)
	if marker, err := os.Stat(filepath.Join(parent, "NetWatch.portable")); err == nil && !marker.IsDir() {
		return filepath.Join(parent, "NetWatch-data"), nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "NetWatch"), nil
}

func run() error {
	dir, err := dataDirectory()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	app := &App{ready: make(chan struct{}), dir: dir}
	return wails.Run(&options.App{
		Title: "NetWatch · 网络质量记录仪", Width: 1220, Height: 826, MinWidth: 860, MinHeight: 570,
		BackgroundColour: options.NewRGB(245, 247, 251),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{app}, OnStartup: app.init, OnShutdown: app.shutdown, OnBeforeClose: app.beforeClose,
		DragAndDrop: &options.DragAndDrop{DisableWebViewDrop: true},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "45fa3019-061c-4645-b79a-b8662f6f260d",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { go app.show() }},
		Windows: &windows.Options{
			WebviewUserDataPath: filepath.Join(dir, "webview"),
			Theme:               windows.Light, DisablePinchZoom: true,
			OnSuspend: func() { app.suspend(true) }, OnResume: func() { app.suspend(false) },
		},
	})
}

func main() {
	if err := run(); err != nil {
		msg, _ := win.UTF16PtrFromString(fmt.Sprintf("NetWatch 启动失败\n%v", err))
		title, _ := win.UTF16PtrFromString("NetWatch")
		win.MessageBox(0, msg, title, win.MB_ICONERROR)
		os.Exit(1)
	}
}
