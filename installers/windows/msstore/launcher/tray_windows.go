//go:build windows

package main

import (
	_ "embed"
	"fmt"
	"time"

	"fyne.io/systray"
)

//go:embed assets/lomorage.ico
var iconICO []byte

const trayAvailable = true

type trayUI struct {
	status, start, stop, restart *systray.MenuItem
}

func (t *trayUI) SetStatus(running bool, text string) {
	t.status.SetTitle(text)
	if running {
		t.start.Disable()
		t.stop.Enable()
	} else {
		t.start.Enable()
		t.stop.Disable()
	}
	systray.SetTooltip("Lomorage - " + text)
}

func (t *trayUI) Alert(title, msg string) { go alertBlocking(title, msg) }

// runTray: same menu as installers/windows/lomorage-tray.ps1, minus "Check for Updates"
// (the Store updates the app) and "Reset to initial state" (left to a later change).
func runTray(a *App) {
	systray.Run(func() { trayReady(a) }, func() { a.Shutdown() })
}

func trayReady(a *App) {
	systray.SetIcon(iconICO)
	systray.SetTitle("Lomorage")
	systray.SetTooltip("Lomorage")

	t := &trayUI{}
	t.status = systray.AddMenuItem("Lomorage is starting...", "")
	t.status.Disable()
	systray.AddSeparator()
	open := systray.AddMenuItem("Open Lomorage", "Open the Lomorage web page")
	gallery := systray.AddMenuItem("View my photos", "")
	folder := systray.AddMenuItem("Open in File Explorer", "Your photos as a WebDAV folder")
	dataDir := systray.AddMenuItem("Open library folder", a.Paths.DataDir)
	systray.AddSeparator()
	t.start = systray.AddMenuItem("Start", "")
	t.stop = systray.AddMenuItem("Stop", "")
	t.restart = systray.AddMenuItem("Restart", "")
	systray.AddSeparator()
	ver := systray.AddMenuItem("Version "+version, "")
	ver.Disable()
	upd := systray.AddMenuItem("Updates come from the Microsoft Store", "")
	upd.Disable()
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "Stop Lomorage and remove this icon")

	systray.SetOnTapped(func() { _ = openURL(webURL(a.Port)) })
	a.SetUI(t)
	_ = a.Start()
	go a.AfterStart()

	go func() {
		tick := time.NewTicker(5 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-open.ClickedCh:
				_ = openURL(webURL(a.Port))
			case <-gallery.ClickedCh:
				_ = openURL(webURL(a.Port) + "/gallery")
			case <-folder.ClickedCh:
				openWebdav(a)
			case <-dataDir.ClickedCh:
				_ = shellOpen(a.Paths.DataDir)
			case <-t.start.ClickedCh:
				_ = a.Start()
			case <-t.stop.ClickedCh:
				a.Stop()
			case <-t.restart.ClickedCh:
				_ = a.Restart()
			case <-quit.ClickedCh:
				systray.Quit()
				return
			case <-tick.C:
				if a.Running() {
					t.SetStatus(true, "Lomorage is running")
				}
			}
		}
	}()
}

// openWebdav opens lomod's WebDAV view (\\localhost@8004\DavWWWRoot) like the PowerShell tray.
func openWebdav(a *App) {
	if !a.Running() {
		alertBlocking("Lomorage", "Lomorage is stopped. Start it first.")
		return
	}
	unc := fmt.Sprintf(`\\localhost@%d\DavWWWRoot`, a.WebdavPort)
	if err := shellOpen(unc); err != nil {
		a.Log.Printf("open %s: %v; opening the gallery instead", unc, err)
		_ = openURL(webURL(a.Port) + "/gallery")
	}
}
