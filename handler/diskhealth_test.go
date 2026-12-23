package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/lomorage/lomod/common/diskhealth"
	"github.com/lomorage/lomod/common/logger"
)

// setupDiskHealth returns a handler storing two users' folders on one disk,
// with SMART reads replaced by read.
func setupDiskHealth(t *testing.T, read func(context.Context, string) (*diskhealth.Smart, bool)) *Handler {
	dir := t.TempDir()
	for _, name := range []string{"alice", "bob"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	reset := func() {
		diskHealthCache.report, diskHealthCache.expires = nil, time.Time{}
	}
	orig := readSmart
	readSmart = read
	reset()
	t.Cleanup(func() { readSmart = orig; reset() })
	return &Handler{conf: &Config{MountDir: dir}}
}

func getDiskHealth(t *testing.T, h *Handler, ctx context.Context) diskhealth.Report {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/system/diskhealth", nil).WithContext(ctx)
	h.diskHealth(logger.NewResponseLogger(rec), req)
	var report diskhealth.Report
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatalf("%v: %s", err, rec.Body.String())
	}
	if len(report.Disks) == 0 {
		t.Fatal("no disks reported")
	}
	return report
}

func TestDiskHealthUserFoldersAreOneDisk(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("Linux lists real mountpoints, not folders")
	}
	h := setupDiskHealth(t, diskhealth.ReadSmart)
	report := getDiskHealth(t, h, context.Background())
	if len(report.Disks) != 1 {
		t.Fatalf("two folders on one disk reported as %d disks: %+v", len(report.Disks), report.Disks)
	}
	if name := report.Disks[0].Name; name == "alice" || name == "bob" {
		t.Fatalf("disk is named after the user folder %q", name)
	}
}

func TestDiskHealthSurvivesClientGivingUp(t *testing.T) {
	passed := true
	calls := 0
	h := setupDiskHealth(t, func(ctx context.Context, _ string) (*diskhealth.Smart, bool) {
		calls++
		if ctx.Err() != nil {
			return &diskhealth.Smart{}, true
		}
		return &diskhealth.Smart{Available: true, Passed: &passed}, false
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	getDiskHealth(t, h, ctx)
	first := calls
	for _, d := range getDiskHealth(t, h, context.Background()).Disks {
		if !d.Details.Available {
			t.Fatalf("cached a failed check of %s after the client gave up", d.Name)
		}
	}
	if calls != first {
		t.Fatal("the second request should be answered from the cache")
	}
}

func TestDiskHealthRetriesSoonAfterTimeout(t *testing.T) {
	timedOut := true
	h := setupDiskHealth(t, func(context.Context, string) (*diskhealth.Smart, bool) {
		return &diskhealth.Smart{}, timedOut
	})
	getDiskHealth(t, h, context.Background())
	if left := time.Until(diskHealthCache.expires); left > diskHealthRetryTTL {
		t.Fatalf("a timed-out check is cached for %s", left)
	}
	timedOut = false
	diskHealthCache.expires = time.Time{}
	getDiskHealth(t, h, context.Background())
	if left := time.Until(diskHealthCache.expires); left <= diskHealthRetryTTL {
		t.Fatalf("a finished check is cached for only %s", left)
	}
}
