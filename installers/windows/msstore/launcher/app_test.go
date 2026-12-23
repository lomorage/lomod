package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type recUI struct {
	mu     sync.Mutex
	status []string
	alerts []string
}

func (r *recUI) SetStatus(running bool, text string) {
	r.mu.Lock()
	r.status = append(r.status, text)
	r.mu.Unlock()
}
func (r *recUI) Alert(title, msg string) {
	r.mu.Lock()
	r.alerts = append(r.alerts, msg)
	r.mu.Unlock()
}
func (r *recUI) snapshot() ([]string, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.status...), append([]string(nil), r.alerts...)
}

// A port conflict must be reported to the user and must not start lomod.
func TestStartReportsPortConflictWithoutStartingLomod(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "1") }))
	defer s.Close()
	dir := t.TempDir()
	p := Paths{PackageDir: filepath.Join(dir, "pkg"), LomodDir: filepath.Join(dir, "pkg", "lomod-missing"),
		DataDir: filepath.Join(dir, "data"), StateDir: filepath.Join(dir, "state")}
	os.MkdirAll(p.StateDir, 0o755)
	a := newApp(p, serverPort(t, s), 8004, log.New(io.Discard, "", 0))
	ui := &recUI{}
	a.SetUI(ui)
	if err := a.Start(); err != errPortBusy {
		t.Fatalf("Start() = %v, want errPortBusy", err)
	}
	if a.Running() {
		t.Fatal("lomod must not be started on a busy port")
	}
	st, al := ui.snapshot()
	if len(al) != 1 || !strings.Contains(al[0], "already running") {
		t.Fatalf("alerts: %q", al)
	}
	if len(st) == 0 || !strings.Contains(st[len(st)-1], "Another Lomorage") {
		t.Fatalf("status: %q", st)
	}
}

// fakeLomod builds a stand-in "lomod" that records its args and working dir, then
// sleeps (or exits at once with FAKE_LOMOD_EXIT).
func fakeLomod(t *testing.T, dir string) {
	if runtime.GOOS == "windows" {
		t.Skip("fake lomod helper is built for unix in this test")
	}
	src := filepath.Join(t.TempDir(), "main.go")
	os.WriteFile(src, []byte(`package main
import ("os";"strings";"time")
func main(){
	wd,_ := os.Getwd()
	os.WriteFile(os.Getenv("FAKE_LOMOD_OUT"), []byte(wd+"\n"+strings.Join(os.Args[1:],"\n")), 0o644)
	if os.Getenv("FAKE_LOMOD_EXIT") != "" { os.Exit(3) }
	time.Sleep(time.Minute)
}
`), 0o644)
	os.MkdirAll(dir, 0o755)
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, lomodBinaryName()), src)
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GO111MODULE=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake lomod: %v\n%s", err, out)
	}
}

func TestStartStopRunsLomodFromDataDir(t *testing.T) {
	dir := t.TempDir()
	p := Paths{PackageDir: filepath.Join(dir, "pkg"), LomodDir: filepath.Join(dir, "pkg", "lomod"),
		DataDir: filepath.Join(dir, "Pictures", "Lomorage"), StateDir: filepath.Join(dir, "state")}
	os.MkdirAll(p.StateDir, 0o755)
	fakeLomod(t, p.LomodDir)
	out := filepath.Join(dir, "args.txt")
	t.Setenv("FAKE_LOMOD_OUT", out)

	a := newApp(p, freePort(t), 8004, log.New(io.Discard, "", 0))
	ui := &recUI{}
	a.SetUI(ui)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if !a.Running() {
		t.Fatal("not running after Start")
	}
	var b []byte
	for i := 0; i < 50; i++ {
		if b, _ = os.ReadFile(out); len(b) > 0 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) < 2 || lines[0] != p.DataDir {
		t.Fatalf("lomod working dir = %q, want the data dir %q", lines[0], p.DataDir)
	}
	if got := strings.Join(lines[1:], " "); !strings.Contains(got, "--base "+p.DataDir) || !strings.Contains(got, "--exe-dir "+p.LomodDir) {
		t.Fatalf("args: %q", got)
	}
	a.Stop()
	if a.Running() {
		t.Fatal("still running after Stop")
	}
	if _, al := ui.snapshot(); len(al) != 0 {
		t.Fatalf("a requested stop must not alert: %q", al)
	}
}

func TestEarlyExitIsReported(t *testing.T) {
	dir := t.TempDir()
	p := Paths{PackageDir: filepath.Join(dir, "pkg"), LomodDir: filepath.Join(dir, "pkg", "lomod"),
		DataDir: filepath.Join(dir, "data"), StateDir: filepath.Join(dir, "state")}
	os.MkdirAll(p.StateDir, 0o755)
	fakeLomod(t, p.LomodDir)
	t.Setenv("FAKE_LOMOD_OUT", filepath.Join(dir, "args.txt"))
	t.Setenv("FAKE_LOMOD_EXIT", "1")
	a := newApp(p, freePort(t), 8004, log.New(io.Discard, "", 0))
	ui := &recUI{}
	a.SetUI(ui)
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50 && a.Running(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	_, al := ui.snapshot()
	if len(al) != 1 || !strings.Contains(al[0], "exit code 3") {
		t.Fatalf("alerts: %q", al)
	}
}
