package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/energye/systray"
	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

func defaultDirectory() (string, error) {
	base := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(base) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "netwatch"), nil
}

func (a *App) platformOptions(opts *options.App) {
	opts.Linux = &linux.Options{Icon: appIcon, ProgramName: "netwatch", WebviewGpuPolicy: linux.WebviewGpuPolicyNever}
}

func startupFailure(err error) { fmt.Fprintln(os.Stderr, "NetWatch 启动失败", err) }

func (a *App) startDesktop() {
	go a.watchSleep()
	go func() {
		conn, err := dbus.ConnectSessionBus()
		if err != nil {
			return
		}
		defer conn.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		var available bool
		err = conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&available)
		cancel()
		if err != nil || !available || a.quitting.Load() {
			return
		}
		// Set the image before registering the notifier on D-Bus.
		systray.SetIcon(appIcon)
		systray.Run(func() { a.initTray(appIcon) }, func() { a.trayReady.Store(false) })
	}()
}

// logind is optional. The store also detects sampling gaps after sleep.
func (a *App) watchSleep() {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return
	}
	defer conn.Close()
	if err = conn.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.login1.Manager"),
		dbus.WithMatchMember("PrepareForSleep"), dbus.WithMatchObjectPath("/org/freedesktop/login1")); err != nil {
		return
	}
	events := make(chan *dbus.Signal, 4)
	conn.Signal(events)
	defer conn.RemoveSignal(events)
	for {
		select {
		case <-a.done:
			return
		case msg, ok := <-events:
			if !ok {
				return
			}
			if msg.Name == "org.freedesktop.login1.Manager.PrepareForSleep" && len(msg.Body) == 1 {
				if sleeping, ok := msg.Body[0].(bool); ok {
					a.suspend(sleeping)
				}
			}
		}
	}
}
