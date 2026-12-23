package diskhealth

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Real output captured from a WD My Passport (1TB, USB) via
// `smartctl -H -A -d sat`, trimmed to the relevant lines.
const wdSample = `smartctl 7.1 2019-12-30 r5022 [armv7l-linux-5.10] (local build)
=== START OF INFORMATION SECTION ===
Device Model:     WDC WD10JMVW-11AJGS3
Serial Number:    WX11A0000000
=== START OF READ SMART DATA SECTION ===
SMART overall-health self-assessment test result: PASSED
ID# ATTRIBUTE_NAME          FLAG     VALUE WORST THRESH TYPE      UPDATED  WHEN_FAILED RAW_VALUE
  1 Raw_Read_Error_Rate     0x002f   200   200   051    Pre-fail  Always       -       0
  4 Start_Stop_Count        0x0032   088   088   000    Old_age   Always       -       12484
  5 Reallocated_Sector_Ct   0x0033   200   200   140    Pre-fail  Always       -       0
  9 Power_On_Hours          0x0032   008   008   000    Old_age   Always       -       67769
 12 Power_Cycle_Count       0x0032   100   100   000    Old_age   Always       -       164
193 Load_Cycle_Count        0x0032   128   128   000    Old_age   Always       -       217755
194 Temperature_Celsius     0x0022   126   094   000    Old_age   Always       -       21
196 Reallocated_Event_Count 0x0032   200   200   000    Old_age   Offline      -       0
197 Current_Pending_Sector  0x0032   200   200   000    Old_age   Always       -       0
198 Offline_Uncorrectable   0x0030   100   100   000    Old_age   Offline      -       0
199 UDMA_CRC_Error_Count    0x0032   200   200   000    Old_age   Always       -       0
`

func TestParseWD(t *testing.T) {
	s := ParseSmartctl(wdSample)
	if !s.Available || s.Passed == nil || !*s.Passed {
		t.Fatalf("expected available+passed, got %+v", s)
	}
	if *s.PowerOnHours != 67769 || *s.ReallocatedSector != 0 ||
		*s.PendingSector != 0 || *s.OfflineUncorrect != 0 ||
		*s.TemperatureC != 21 || *s.LoadCycleCount != 217755 {
		t.Fatalf("attribute mismatch: %+v", s)
	}
}

func TestEvaluateOldDiskWarns(t *testing.T) {
	d := Disk{TotalMB: 931 * 1024, FreeMB: 348 * 1024, Details: ParseSmartctl(wdSample)}
	Evaluate(&d)
	if d.Status != StatusWarning {
		t.Fatalf("7.7-year disk should warn, got %s (%v)", d.Status, d.Reasons)
	}
	if d.PowerOnYears == nil || *d.PowerOnYears != 7.7 {
		t.Fatalf("powerOnYears = %v, want 7.7", d.PowerOnYears)
	}
	t.Log(d.Summary)
}

func TestEvaluateBadSectorsCritical(t *testing.T) {
	bad := int64(12)
	d := Disk{TotalMB: 100 * 1024, FreeMB: 50 * 1024,
		Details: &Smart{Available: true, ReallocatedSector: &bad}}
	Evaluate(&d)
	if d.Status != StatusCritical {
		t.Fatalf("bad sectors should be critical, got %s", d.Status)
	}
}

func TestEvaluateNoSmartUnknown(t *testing.T) {
	d := Disk{TotalMB: 100 * 1024, FreeMB: 50 * 1024, Details: &Smart{}}
	Evaluate(&d)
	if d.Status != StatusUnknown {
		t.Fatalf("no SMART should be unknown, got %s", d.Status)
	}
}

func TestEvaluateSpaceLowWarnsWithoutSmart(t *testing.T) {
	d := Disk{TotalMB: 100 * 1024, FreeMB: 2 * 1024, Details: &Smart{}}
	Evaluate(&d)
	if d.Status != StatusWarning {
		t.Fatalf("nearly full should warn even without SMART, got %s", d.Status)
	}
}

func TestEvaluateHealthy(t *testing.T) {
	hours := int64(26314)
	zero := int64(0)
	d := Disk{TotalMB: 1900 * 1024, FreeMB: 1300 * 1024,
		Details: &Smart{Available: true, PowerOnHours: &hours,
			ReallocatedSector: &zero, PendingSector: &zero}}
	Evaluate(&d)
	if d.Status != StatusGood {
		t.Fatalf("3-year clean disk should be good, got %s (%v)", d.Status, d.Reasons)
	}
}

func TestParseGarbage(t *testing.T) {
	if s := ParseSmartctl("smartctl: /dev/sda: Unknown USB bridge"); s.Available {
		t.Fatal("garbage output must not be available")
	}
}

func TestEvaluateWornSSD(t *testing.T) {
	d := Disk{TotalMB: 100 * 1024, FreeMB: 50 * 1024,
		Details: ParseSmartctl("SMART overall-health self-assessment test result: PASSED\nPercentage Used:                    93%\n")}
	Evaluate(&d)
	if d.Status != StatusCritical || len(d.Reasons) != 1 || d.Reasons[0] != ReasonWornOut {
		t.Fatalf("worn SSD: got %s %v", d.Status, d.Reasons)
	}
	if strings.Contains(d.Summary, "damaged") || !strings.Contains(d.Summary, "SSD") {
		t.Fatalf("summary = %q", d.Summary)
	}
}

func TestReadSmartReportsTimeout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as smartctl")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	fake := func(script string) {
		if err := os.WriteFile(filepath.Join(dir, "smartctl"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	fake("exec sleep 5")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if s, timedOut := ReadSmart(ctx, "/dev/sda"); s.Available || !timedOut {
		t.Fatalf("slow disk: available=%v timedOut=%v", s.Available, timedOut)
	}
	fake("echo Unknown USB bridge; exit 1")
	if s, timedOut := ReadSmart(context.Background(), "/dev/sda"); s.Available || timedOut {
		t.Fatalf("unsupported disk: available=%v timedOut=%v", s.Available, timedOut)
	}
}
