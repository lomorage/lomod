package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// UI is the tray (Windows) or the log (headless).
type UI interface {
	SetStatus(running bool, text string)
	Alert(title, msg string)
}

type logUI struct{ log *log.Logger }

func (u logUI) SetStatus(running bool, text string) { u.log.Printf("status: %s", text) }
func (u logUI) Alert(title, msg string)             { u.log.Printf("ALERT %s: %s", title, msg) }

// App ties the paths, the port check and the lomod supervisor together.
type App struct {
	Paths      Paths
	Port       int
	WebdavPort int
	Log        *log.Logger

	mu  sync.Mutex
	ui  UI
	sup *Supervisor
	// probe identifies what holds the port; replaced in tests.
	probe func(string) (string, error)
}

var errPortBusy = errors.New("port in use")

// earlyExit: a lomod that dies this soon after starting failed to start (port 8004 taken,
// a reserved port range, a broken data dir...), so the user is told instead of it failing silently.
const earlyExit = 15 * time.Second

func newApp(p Paths, port, webdav int, l *log.Logger) *App {
	a := &App{Paths: p, Port: port, WebdavPort: webdav, Log: l, ui: logUI{l}, probe: httpProbe}
	a.sup = &Supervisor{ConsoleLog: filepath.Join(p.StateDir, "lomod-console.log"), OnExit: a.onExit}
	return a
}

func (a *App) SetUI(u UI) { a.mu.Lock(); a.ui = u; a.mu.Unlock() }
func (a *App) UI() UI     { a.mu.Lock(); defer a.mu.Unlock(); return a.ui }

func (a *App) lomodExe() string { return filepath.Join(a.Paths.LomodDir, lomodBinaryName()) }

// Start checks lomod's port, then starts lomod.
func (a *App) Start() error {
	if a.sup.Running() {
		return nil
	}
	if st := checkPort(a.Port, a.probe); st != PortFree {
		msg := portConflictMessage(st, a.Port)
		a.Log.Printf("not starting lomod: %s", msg)
		a.UI().SetStatus(false, portStatusLine(st, a.Port))
		a.UI().Alert("Lomorage", msg)
		return errPortBusy
	}
	if err := os.MkdirAll(a.Paths.DataDir, 0o755); err != nil {
		a.UI().Alert("Lomorage", fmt.Sprintf("Lomorage could not create its photo folder %s: %v", a.Paths.DataDir, err))
		return err
	}
	args := lomodArgs(a.Paths, a.Port)
	a.Log.Printf("starting %s %q", a.lomodExe(), args)
	// Working directory: the data dir, never the read-only package dir.
	if err := a.sup.Start(a.lomodExe(), args, a.Paths.DataDir); err != nil {
		a.Log.Printf("start lomod: %v", err)
		a.UI().SetStatus(false, "Lomorage is stopped")
		a.UI().Alert("Lomorage", "Lomorage could not start lomod.exe: "+err.Error())
		return err
	}
	a.UI().SetStatus(true, "Lomorage is running")
	return nil
}

func (a *App) Stop() {
	if err := a.sup.Stop(10 * time.Second); err != nil {
		a.Log.Printf("stop lomod: %v", err)
	}
	a.UI().SetStatus(false, "Lomorage is stopped")
}

func (a *App) Restart() error {
	a.Stop()
	time.Sleep(500 * time.Millisecond)
	return a.Start()
}

func (a *App) Running() bool { return a.sup.Running() }

func (a *App) onExit(e ExitInfo) {
	a.Log.Printf("lomod exited: code=%d err=%v requested=%v uptime=%s", e.Code, e.Err, e.Requested, e.Uptime.Round(time.Millisecond))
	if e.Requested {
		return
	}
	a.UI().SetStatus(false, "Lomorage stopped unexpectedly")
	if e.Uptime < earlyExit {
		a.UI().Alert("Lomorage", fmt.Sprintf("Lomorage stopped right after starting (exit code %d). "+
			"Port %d or %d may be in use or reserved by Windows.\n\nDetails: %s and the logs in %s.",
			e.Code, a.Port, a.WebdavPort, a.sup.ConsoleLog, filepath.Join(a.Paths.DataDir, "var")))
	}
}

// WaitReady polls lomod's /status until it answers or the timeout passes.
func (a *App) WaitReady(timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if b, err := httpProbe(fmt.Sprintf("http://127.0.0.1:%d/status", a.Port)); err == nil && isLomodStatus(b) {
			return true
		}
		time.Sleep(time.Second)
	}
	return false
}

// AfterStart runs once at launch: the legacy-install notice and the first-run browser open.
func (a *App) AfterStart() {
	marker := filepath.Join(a.Paths.StateDir, "legacy-notice-shown")
	if dir, found := detectLegacy(os.Getenv); found {
		a.Log.Printf("PowerShell-installed Lomorage found at %s", dir)
		if _, err := os.Stat(marker); err != nil {
			_ = os.WriteFile(marker, []byte(time.Now().Format(time.RFC3339)), 0o644)
			a.UI().Alert("Lomorage", legacyNotice)
		}
	}
	first := filepath.Join(a.Paths.StateDir, "first-run-done")
	if _, err := os.Stat(first); err == nil {
		return
	}
	if a.Running() && a.WaitReady(90*time.Second) {
		_ = os.WriteFile(first, []byte(time.Now().Format(time.RFC3339)), 0o644)
		_ = openURL(webURL(a.Port))
	}
}

// Shutdown stops lomod: like the PowerShell tray, quitting the tray also stops lomod.
func (a *App) Shutdown() {
	if a.Running() {
		a.Stop()
	}
}

func runHeadless(a *App) {
	_ = a.Start()
	go a.AfterStart()
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
	<-ch
	a.Shutdown()
}
