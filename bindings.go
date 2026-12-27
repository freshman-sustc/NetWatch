package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/freshman-sustc/NetWatch/internal/monitor"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

// All exported methods on App are reachable from the bundled WebView.
type DesktopInfo struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	Tray     bool   `json:"tray"`
}

func (a *App) Desktop() DesktopInfo {
	<-a.ready
	return DesktopInfo{version, runtime.GOOS, runtime.GOARCH, a.trayReady.Load()}
}

func (a *App) check() error {
	<-a.ready
	if a.startErr != nil {
		return fmt.Errorf("无法打开本地数据库：%w", a.startErr)
	}
	return nil
}

func (a *App) Status() (monitor.Status, error) {
	if err := a.check(); err != nil {
		return monitor.Status{}, err
	}
	return a.rec.Status(), nil
}
func (a *App) Defaults() monitor.Config { return monitor.Defaults() }
func (a *App) DataDirectory() string    { return a.dir }
func (a *App) SetPaused(v bool) error {
	if err := a.check(); err != nil {
		return err
	}
	a.rec.Pause(v)
	return nil
}
func (a *App) Configure(c monitor.Config) error {
	if err := a.check(); err != nil {
		return err
	}
	return a.rec.Configure(c)
}
func (a *App) CheckLayers() error {
	if err := a.check(); err != nil {
		return err
	}
	return a.rec.CheckLayers()
}
func (a *App) LayerOverview(w monitor.Window) (monitor.LayerOverview, error) {
	if err := a.check(); err != nil {
		return monitor.LayerOverview{}, err
	}
	return a.store.LayerOverview(w)
}
func (a *App) Overview(w monitor.Window) (monitor.Overview, error) {
	if err := a.check(); err != nil {
		return monitor.Overview{}, err
	}
	return a.store.Overview(w)
}
func (a *App) Samples(p monitor.Page) (monitor.Results[monitor.Sample], error) {
	if err := a.check(); err != nil {
		return monitor.Results[monitor.Sample]{}, err
	}
	return a.store.Samples(p)
}
func (a *App) Events(p monitor.Page) (monitor.Results[monitor.Incident], error) {
	if err := a.check(); err != nil {
		return monitor.Results[monitor.Incident]{}, err
	}
	return a.store.Events(p)
}

func (a *App) Export(w monitor.Window, format string) (string, error) {
	if err := a.check(); err != nil {
		return "", err
	}
	if err := w.Validate(); err != nil {
		return "", err
	}
	title := "网页报告"
	ext := format
	prefix := "NetWatch-"
	switch format {
	case "csv":
		title = "采样明细"
	case "layers":
		title = "三层监测明细"
		prefix = "NetWatch-layers-"
		ext = "csv"
	case "html":
	default:
		return "", fmt.Errorf("不支持的导出格式")
	}
	path, err := wr.SaveFileDialog(a.ctx, wr.SaveDialogOptions{
		Title:                "导出" + title,
		DefaultFilename:      prefix + time.UnixMilli(w.To).Format("20060102-150405") + "." + ext,
		CanCreateDirectories: true,
		Filters:              []wr.FileFilter{{DisplayName: title + " (*." + ext + ")", Pattern: "*." + ext}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.EqualFold(filepath.Ext(path), "."+ext) {
		return "", fmt.Errorf("请将文件保存为 .%s 格式", ext)
	}
	if err = a.store.Export(path, format, w); err != nil {
		return "", err
	}
	return filepath.Base(path), nil
}
