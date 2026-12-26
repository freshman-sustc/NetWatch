//go:build windows || linux

package main

import "github.com/energye/systray"

func (a *App) initTray(icon []byte) {
	systray.SetIcon(icon)
	systray.SetTooltip("NetWatch · 网络质量记录仪")
	systray.SetOnClick(func(systray.IMenu) { go a.show() })
	systray.AddMenuItem("打开 NetWatch", "").Click(func() { go a.show() })
	systray.AddMenuItem("暂停 / 继续监测", "").Click(func() { go a.rec.Pause(!a.rec.Status().Paused) })
	systray.AddSeparator()
	systray.AddMenuItem("退出 NetWatch", "").Click(func() { go a.ExitApp() })
	a.trayReady.Store(true)
}

func (a *App) stopDesktop() {
	if a.trayReady.Load() {
		systray.Quit()
	}
}
