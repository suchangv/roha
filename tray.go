package main

import (
	_ "embed"
	"log"

	"github.com/egoist/mygo"
)

//go:embed assets/tray.png
var trayIconPNG []byte

// showMainWindow restores and focuses the main window from hidden or minimized state.
func (a *app) showMainWindow() {
	if a.win == nil {
		return
	}
	a.win.Show()
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Focus()
	mygo.App.Focus()
}

// applyTray creates or removes the system tray icon according to a.trayEnabled.
func (a *app) applyTray() {
	if a.win == nil {
		return
	}
	if a.trayEnabled {
		if a.tray != nil {
			return
		}
		t, err := mygo.NewTray(mygo.TrayOptions{
			ID:      "roha",
			Icon:    trayIconPNG,
			ToolTip: a.trNow("roha · Game Library", "roha · 游戏库"),
			Menu:    a.trayMenu(),
		})
		if err != nil {
			log.Printf("roha: tray init failed: %v", err)
			return
		}
		t.OnClick(func() {
			a.win.Update(func() {
				a.showMainWindow()
			})
		})
		a.tray = t
		return
	}
	a.destroyTray()
}

func (a *app) destroyTray() {
	if a.tray != nil {
		a.tray.Destroy()
		a.tray = nil
	}
}

func (a *app) refreshTray() {
	if a.tray == nil {
		return
	}
	a.tray.SetToolTip(a.trNow("roha · Game Library", "roha · 游戏库"))
	a.tray.SetMenu(a.trayMenu())
}

func (a *app) setTrayEnabled(on bool) {
	if a.trayEnabled == on {
		return
	}
	a.trayEnabled = on
	a.applyTray()
	a.playToggleSFX(on)
	if on {
		a.notify(a.trNow("System tray residency enabled", "已开启系统托盘常驻"))
	} else {
		a.notify(a.trNow("System tray residency disabled", "已关闭系统托盘常驻"))
	}
	saveState(a)
	a.syncUI()
}

func (a *app) trayMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: a.trNow("Show Window", "显示主窗口"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.win != nil {
					a.win.Update(func() {
						a.showMainWindow()
					})
				}
			},
		},
		{
			Label: a.trNow("Toggle Fullscreen", "切换全屏模式"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.win != nil {
					a.win.Update(func() {
						a.showMainWindow()
						a.toggleFullScreen()
					})
				}
			},
		},
		mygo.Separator(),
		{
			Label: a.trNow("Global Settings", "全局设置"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if a.win != nil {
					a.win.Update(func() {
						a.showMainWindow()
						if a.overlay != overlayAppSettings {
							a.openAppSettings()
						}
					})
				}
			},
		},
		mygo.Separator(),
		{
			Label: a.trNow("Quit", "退出程序"),
			Click: func(*mygo.MenuItem, *mygo.Window) {
				mygo.App.Quit()
			},
		},
	})
}
