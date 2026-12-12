package main

import (
	"os"
	"path/filepath"
)

// legacyInstallDir is where install.ps1 puts the PowerShell-installed Lomorage.
func legacyInstallDir(getenv func(string) string) string {
	local := getenv("LOCALAPPDATA")
	if local == "" {
		return ""
	}
	return filepath.Join(local, "Lomorage", "lomod")
}

// detectLegacy only reports: it never stops, removes or edits the older install (its
// Startup shortcut and LomorageUpdate scheduled task stay as they are). PLAN.md 5a.6.
func detectLegacy(getenv func(string) string) (string, bool) {
	dir := legacyInstallDir(getenv)
	if dir == "" {
		return "", false
	}
	if _, err := os.Stat(filepath.Join(dir, lomodBinaryName())); err != nil {
		return "", false
	}
	return dir, true
}

const legacyNotice = "Lomorage installed from lomorage.com (with PowerShell) was also found on this PC.\n\n" +
	"Both versions use the same photo library and port 8000, so only one can run at a time. " +
	"The older version also starts at sign-in and updates itself. To avoid confusion, uninstall it " +
	"and keep this Microsoft Store version, which is updated by the Store. Your photos are not affected."
