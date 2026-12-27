package main

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"

	"github.com/freshman-sustc/NetWatch/internal/monitor"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed all:ui/dist
var assets embed.FS

//go:embed assets/netwatch.png
var appIcon []byte

const version = "1.2.0"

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
	done      chan struct{}
	uiTest    bool
}

func (a *App) init(ctx context.Context) {
	defer close(a.ready)
	a.ctx = ctx
	a.visible.Store(!a.uiTest)
	a.store, a.startErr = monitor.Open(a.dir)
	if a.startErr != nil {
		return
	}
	if a.uiTest {
		a.startErr = seedSmokeData(a.store)
		if a.startErr != nil {
			a.store.Close()
			return
		}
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
	if a.uiTest {
		a.rec.Pause(true)
		a.visible.Store(true)
	}
	a.rec.Start()
	a.startDesktop()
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
		if !a.quitting.Load() && a.rec != nil && a.rec.Status().Config.Tray {
			if !a.trayReady.Load() {
				// Some Linux desktops have no status notifier. Keep a way back.
				wr.WindowMinimise(ctx)
				return true
			}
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
	close(a.done)
	a.stopDesktop()
	if a.rec != nil {
		a.rec.Stop()
	}
}

func (a *App) ExitApp() {
	<-a.ready
	a.quitting.Store(true)
	wr.Quit(a.ctx)
}

// On macOS keep portable data beside the application bundle, never inside it.
func dataDirectory() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return directoryFor(exe, runtime.GOOS)
}

func directoryFor(exe, platform string) (string, error) {
	parent := filepath.Dir(exe)
	if platform == "darwin" && filepath.Base(parent) == "MacOS" && filepath.Base(filepath.Dir(parent)) == "Contents" && filepath.Ext(filepath.Dir(filepath.Dir(parent))) == ".app" {
		parent = filepath.Dir(filepath.Dir(filepath.Dir(parent)))
	}
	if marker, err := os.Stat(filepath.Join(parent, "NetWatch.portable")); err == nil && !marker.IsDir() {
		return filepath.Join(parent, "NetWatch-data"), nil
	}
	return defaultDirectory()
}

func run(smoke bool) error {
	dir, err := dataDirectory()
	if smoke {
		dir, err = os.MkdirTemp("", "netwatch-ui-")
		if err == nil {
			defer os.RemoveAll(dir)
		}
	}
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	app := &App{ready: make(chan struct{}), done: make(chan struct{}), dir: dir, uiTest: smoke}
	opts := &options.App{
		Title: "NetWatch · 网络质量记录仪", Width: 1220, Height: 826, MinWidth: 860, MinHeight: 570,
		BackgroundColour: options.NewRGB(245, 247, 251),
		AssetServer:      &assetserver.Options{Assets: assets},
		Bind:             []interface{}{app}, OnStartup: app.init, OnShutdown: app.shutdown, OnBeforeClose: app.beforeClose,
		DragAndDrop: &options.DragAndDrop{DisableWebViewDrop: true},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "45fa3019-061c-4645-b79a-b8662f6f260d",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { go app.show() }},
	}
	app.platformOptions(opts)
	if smoke {
		return app.testDesktop(opts)
	}
	return wails.Run(opts)
}

func main() {
	check := len(os.Args) == 2 && os.Args[1] == "--self-test"
	smoke := len(os.Args) == 2 && os.Args[1] == "--check-ui"
	var err error
	if check {
		err = selfTest()
	} else {
		err = run(smoke)
	}
	if err != nil {
		if check || smoke {
			fmt.Fprintln(os.Stderr, err)
		} else {
			startupFailure(err)
		}
		os.Exit(1)
	}
}
