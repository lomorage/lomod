package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Paths are the directories the Store edition uses.
//
// PackageDir (and LomodDir inside it) is the MSIX install directory under
// C:\Program Files\WindowsApps, which is read-only: nothing may be written there.
// DataDir is lomod's --base: its database, config, logs, certs, previews and the photos
// themselves. StateDir holds only the launcher's own log and markers.
type Paths struct {
	PackageDir string
	LomodDir   string
	DataDir    string
	StateDir   string
}

type settings struct {
	DataDir string `json:"dataDir"`
}

func lomodBinaryName() string {
	if runtime.GOOS == "windows" {
		return "lomod.exe"
	}
	return "lomod"
}

// resolvePaths works out the directories from the launcher's own path and the environment.
//
// Default DataDir is %USERPROFILE%PicturesLomorage, the same as install.ps1's, so a user
// moving from the PowerShell install keeps their library. LOMORAGE_DATA_DIR or "dataDir" in
// <StateDir>settings.json override it.
func resolvePaths(exe string, getenv func(string) string) (Paths, error) {
	home := getenv("USERPROFILE")
	if home == "" {
		home = getenv("HOME")
	}
	if home == "" {
		return Paths{}, errors.New("neither USERPROFILE nor HOME is set")
	}
	local := getenv("LOCALAPPDATA")
	if local == "" {
		local = filepath.Join(home, ".local", "share")
	}
	p := Paths{
		PackageDir: filepath.Dir(exe),
		StateDir:   filepath.Join(local, "Lomorage", "Store"),
		DataDir:    filepath.Join(home, "Pictures", "Lomorage"),
	}
	p.LomodDir = filepath.Join(p.PackageDir, "lomod")

	if s, err := loadSettings(filepath.Join(p.StateDir, "settings.json")); err == nil && s.DataDir != "" {
		p.DataDir = s.DataDir
	}
	if d := getenv("LOMORAGE_DATA_DIR"); d != "" {
		p.DataDir = d
	}
	if !filepath.IsAbs(p.DataDir) {
		return Paths{}, fmt.Errorf("data directory %q is not an absolute path", p.DataDir)
	}
	if isWithin(p.DataDir, p.PackageDir) {
		return Paths{}, fmt.Errorf("data directory %s is inside the read-only package directory %s", p.DataDir, p.PackageDir)
	}
	return p, nil
}

func loadSettings(path string) (settings, error) {
	var s settings
	b, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(b, &s)
}

// isWithin reports whether path is dir or inside it (case-insensitively, as on Windows).
func isWithin(path, dir string) bool {
	rel, err := filepath.Rel(strings.ToLower(filepath.Clean(dir)), strings.ToLower(filepath.Clean(path)))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// lomodArgs mirrors the lomod.args install.ps1 writes:
//
//	--base "<DataDir>" --exe-dir "<InstallDir>" --no-mdns --port 8000
//
// --base is always passed: without it lomod uses its working directory as the base, which
// for a packaged app could be the read-only install directory.
func lomodArgs(p Paths, port int) []string {
	return []string{
		"--base", p.DataDir,
		"--exe-dir", p.LomodDir,
		"--no-mdns",
		"--port", strconv.Itoa(port),
	}
}

func webURL(port int) string { return fmt.Sprintf("http://localhost:%d", port) }
