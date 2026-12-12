package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestResolvePathsDefaults(t *testing.T) {
	home := t.TempDir()
	local := filepath.Join(home, "AppData", "Local")
	exe := filepath.Join(home, "WindowsApps", "Lomorage_1.0.0.0_x64__abc", "lomorage.exe")
	p, err := resolvePaths(exe, env(map[string]string{"USERPROFILE": home, "LOCALAPPDATA": local}))
	if err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Dir(exe)
	want := Paths{
		PackageDir: pkg,
		LomodDir:   filepath.Join(pkg, "lomod"),
		DataDir:    filepath.Join(home, "Pictures", "Lomorage"),
		StateDir:   filepath.Join(local, "Lomorage", "Store"),
	}
	if p != want {
		t.Fatalf("got %+v\nwant %+v", p, want)
	}
	for _, d := range []string{p.DataDir, p.StateDir} {
		if isWithin(d, p.PackageDir) {
			t.Errorf("%s is inside the package dir", d)
		}
	}
}

func TestResolvePathsOverrides(t *testing.T) {
	home := t.TempDir()
	local := filepath.Join(home, "local")
	exe := filepath.Join(home, "pkg", "lomorage.exe")
	state := filepath.Join(local, "Lomorage", "Store")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	fromSettings := filepath.Join(home, "lib-from-settings")
	if err := os.WriteFile(filepath.Join(state, "settings.json"), []byte(`{"dataDir":`+quote(fromSettings)+"}"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := map[string]string{"USERPROFILE": home, "LOCALAPPDATA": local}
	p, err := resolvePaths(exe, env(e))
	if err != nil || p.DataDir != fromSettings {
		t.Fatalf("settings.json: got %q, %v", p.DataDir, err)
	}
	fromEnv := filepath.Join(home, "lib-from-env")
	e["LOMORAGE_DATA_DIR"] = fromEnv
	if p, err = resolvePaths(exe, env(e)); err != nil || p.DataDir != fromEnv {
		t.Fatalf("env: got %q, %v", p.DataDir, err)
	}
}

func TestResolvePathsRejectsDataInsidePackage(t *testing.T) {
	home := t.TempDir()
	exe := filepath.Join(home, "pkg", "lomorage.exe")
	_, err := resolvePaths(exe, env(map[string]string{"USERPROFILE": home, "LOMORAGE_DATA_DIR": filepath.Join(home, "PKG", "data")}))
	if err == nil {
		t.Fatal("a data dir inside the read-only package dir must be refused (case-insensitive)")
	}
	if _, err := resolvePaths(exe, env(map[string]string{"USERPROFILE": home, "LOMORAGE_DATA_DIR": "relative"})); err == nil {
		t.Fatal("a relative data dir must be refused")
	}
}

func TestIsWithin(t *testing.T) {
	cases := []struct {
		path, dir string
		want      bool
	}{
		{"/a/b", "/a/b", true},
		{"/a/b/c", "/a/b", true},
		{"/a/bc", "/a/b", false},
		{"/a", "/a/b", false},
		{"/A/B/c", "/a/b", true},
	}
	for _, c := range cases {
		if got := isWithin(c.path, c.dir); got != c.want {
			t.Errorf("isWithin(%q, %q) = %v", c.path, c.dir, got)
		}
	}
}

func TestLomodArgsMatchInstallPs1(t *testing.T) {
	p := Paths{DataDir: "/data dir/Lomorage", LomodDir: "/pkg/lomod"}
	got := lomodArgs(p, 8000)
	want := []string{"--base", "/data dir/Lomorage", "--exe-dir", "/pkg/lomod", "--no-mdns", "--port", "8000"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q want %q", got, want)
	}
}

func quote(s string) string { b, _ := jsonMarshal(s); return string(b) }
