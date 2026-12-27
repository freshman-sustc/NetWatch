package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/freshman-sustc/NetWatch/internal/monitor"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// Package checks use isolated temporary data. They never touch the user's
// history, and use either loopback or documentation addresses.
func seedSmokeData(store *monitor.Store) error {
	c := monitor.Defaults()
	c.Layers.Direct = true
	c.Layers.ViaProxy = true
	c.Layers.URL = "https://example.org/"
	if err := store.SaveConfig(c); err != nil {
		return err
	}
	start := time.Now().Add(-15 * time.Second).UnixMilli()
	for i, ms := range []int{15, 173, 20} {
		_, err := store.Record(monitor.Sample{At: start + int64(i)*5000, Primary: "192.0.2.1", Backup: "192.0.2.2", Gateway: "192.0.2.3", Host: "example.org",
			P: ms, B: 25, G: 2, D: 3, TCP: monitor.Skipped, Interval: 5, Threshold: 150, WiFi: monitor.Skipped})
		if err != nil {
			return err
		}
	}
	for i := range 3 {
		direct := monitor.WebResult{State: "ok", Code: 200, DNS: 2, Connect: 9, Tunnel: monitor.Skipped, TLS: 18, TTFB: 52 + i}
		proxy := monitor.WebResult{State: "ok", Code: 204, DNS: monitor.Skipped, Connect: 1, Tunnel: 40, TLS: 28, TTFB: 102 + i}
		if i == 1 {
			proxy = monitor.WebResult{State: "failed", Phase: "connect", Reason: "代理端口连接失败", DNS: monitor.Skipped, Tunnel: monitor.Skipped, TLS: monitor.Skipped, TTFB: monitor.Skipped}
		}
		if _, err := store.RecordLayers(monitor.LayerSample{
			At: start - 60000 + int64(i)*30000, Interval: 30, URL: c.Layers.URL, Proxy: c.Layers.Proxy,
			Link:  monitor.PhysicalLink{Name: "ethernet", Kind: "ethernet", Gateway: "192.0.2.3", WiFi: monitor.Skipped},
			Route: "virtual", LAN: 2, Direct: direct, Proxied: proxy,
		}); err != nil {
			return err
		}
	}
	return nil
}

func selfTest() error {
	dir, err := os.MkdirTemp("", "netwatch-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	store, err := monitor.Open(dir)
	if err != nil {
		return err
	}
	defer store.Close()
	c := monitor.Defaults()
	c.Primary = "127.0.0.1"
	c.Backup = "127.0.0.1"
	c.Gateway = "127.0.0.1"
	c.Host = "localhost"
	v := monitor.Probe(context.Background(), c)
	if v.P < 0 || v.B < 0 || v.G < 0 || v.D < 0 {
		return fmt.Errorf("loopback probe failed: primary=%d backup=%d gateway=%d lookup=%d", v.P, v.B, v.G, v.D)
	}
	if err = seedSmokeData(store); err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	w := monitor.Window{From: now - 900000, To: now}
	o, err := store.Overview(w)
	if err != nil {
		return err
	}
	if o.Stats.Total != 3 || o.Stats.Peak != 173 || len(o.Events) != 1 || o.Events[0].Kind != monitor.Slow {
		return fmt.Errorf("incorrect sample aggregation")
	}
	layers, err := store.LayerOverview(w)
	if err != nil {
		return err
	}
	if layers.Rounds != 3 || layers.Pairs != 2 || layers.Delta != 50 || len(layers.Events) != 1 || layers.Events[0].Recovered == 0 {
		return fmt.Errorf("incorrect three-layer aggregation")
	}
	if err = store.Export(filepath.Join(dir, "NetWatch-layers.csv"), "layers", w); err != nil {
		return err
	}
	for _, ext := range []string{"html", "csv"} {
		if err = store.Export(filepath.Join(dir, "NetWatch."+ext), ext, w); err != nil {
			return err
		}
	}
	fmt.Printf("NetWatch %s %s/%s: loopback, three layers, SQLite, HTML and CSV passed\n", version, runtime.GOOS, runtime.GOARCH)
	return nil
}

// SmokeCheck is attached to the native bridge only in --check-ui mode.
type SmokeCheck struct {
	app *App
	ok  atomic.Bool
}

func (check *SmokeCheck) Complete() {
	check.ok.Store(true)
	go check.app.ExitApp()
}

func (a *App) testDesktop(opts *options.App) error {
	check := &SmokeCheck{app: a}
	opts.Bind = append(opts.Bind, check)
	opts.SingleInstanceLock = nil
	opts.OnDomReady = func(ctx context.Context) {
		wr.WindowExecJS(ctx, `
			(() => {
				const timer = setInterval(async () => {
					if (document.querySelectorAll('.metric').length !== 4 ||
						!document.querySelector('.plot svg polyline') ||
						!document.querySelector('button.eventRow')) return
					clearInterval(timer)
					document.querySelectorAll('nav button')[1].click()
					const layerTimer = setInterval(() => {
						if (document.querySelectorAll('.layerCard').length !== 3 ||
							!document.querySelector('.layerEvent .positive') ||
							!document.querySelector('.stageSum')?.textContent.includes('54 ms')) return
						clearInterval(layerTimer)
						document.querySelectorAll('nav button')[2].click()
						const historyTimer = setInterval(() => {
						if (document.querySelectorAll('button.sampleRow').length !== 3) return
						clearInterval(historyTimer)
						window.go.main.SmokeCheck.Complete()
						}, 100)
					}, 100)
				}, 100)
			})()
		`)
	}
	deadline := time.AfterFunc(45*time.Second, func() {
		fmt.Fprintln(os.Stderr, "NetWatch UI check timed out")
		os.Exit(2)
	})
	defer deadline.Stop()
	if err := wails.Run(opts); err != nil {
		return err
	}
	if !check.ok.Load() {
		return fmt.Errorf("UI ended before the dashboard, three layers and history were verified")
	}
	fmt.Printf("NetWatch %s %s/%s: native WebView, three layers, chart, event and history passed\n", version, runtime.GOOS, runtime.GOARCH)
	return nil
}
