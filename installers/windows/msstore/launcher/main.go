// Command lomorage is the Microsoft Store (MSIX) edition's entry point: it starts the
// packaged lomod.exe with the same arguments install.ps1 writes to lomod.args, shows a
// native tray icon, and never updates itself (the Store does that).
//
// It is a separate Go module so the existing release build (the root module, vendored,
// built by scripts/release-all.sh) is unchanged.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// version is set with -ldflags "-X main.version=..." by the MSIX workflow.
var version = "dev"

const (
	defaultPort       = 8000
	defaultWebdavPort = 8004
	maxLogBytes       = 5 << 20
)

func main() {
	headless := flag.Bool("headless", false, "run without a tray icon, logging only")
	flag.Parse()

	exe, err := os.Executable()
	if err != nil {
		fatal(err)
	}
	paths, err := resolvePaths(exe, os.Getenv)
	if err != nil {
		fatal(err)
	}
	if err := os.MkdirAll(paths.StateDir, 0o755); err != nil {
		fatal(fmt.Errorf("create %s: %w", paths.StateDir, err))
	}
	logger := openLog(filepath.Join(paths.StateDir, "launcher.log"))

	release, first := acquireSingleton()
	if !first {
		// Launched again from the Start menu while already running: just show the UI.
		logger.Printf("another launcher instance is running; opening the web UI")
		_ = openURL(webURL(defaultPort))
		return
	}
	defer release()

	logger.Printf("Lomorage Store edition %s starting: package=%s data=%s state=%s",
		version, paths.PackageDir, paths.DataDir, paths.StateDir)

	app := newApp(paths, defaultPort, defaultWebdavPort, logger)
	if *headless || !trayAvailable {
		runHeadless(app)
		return
	}
	runTray(app)
}

func openLog(path string) *log.Logger {
	if fi, err := os.Stat(path); err == nil && fi.Size() > maxLogBytes {
		_ = os.Rename(path, path+".1")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return log.New(os.Stderr, "", log.LstdFlags)
	}
	return log.New(io.MultiWriter(f, os.Stderr), "", log.LstdFlags)
}

func fatal(err error) {
	msg := "Lomorage could not start: " + err.Error()
	fmt.Fprintln(os.Stderr, msg)
	alertBlocking("Lomorage", msg)
	os.Exit(1)
}
