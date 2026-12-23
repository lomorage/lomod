package diskhealth

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// smartctlAttempts are tried in order. Plain first (internal SATA/NVMe),
// then the USB bridge translations common on external enclosures. The
// first attempt whose output parses wins.
var smartctlAttempts = [][]string{
	{"-H", "-A"},
	{"-H", "-A", "-d", "sat"},
	{"-H", "-A", "-d", "usbjmicron"},
	{"-H", "-A", "-d", "usbprolific"},
	{"-H", "-A", "-d", "sntjmicron"},
}

// ReadSmart runs smartctl against device (e.g. /dev/sda) and parses the
// result. Any failure (smartctl missing, no permission, unsupported
// bridge) returns Smart{Available:false}; callers degrade gracefully.
// timedOut reports that nothing was read and at least one attempt ran out
// of time (e.g. a sleeping disk spinning up), so asking again may work.
func ReadSmart(ctx context.Context, device string) (smart *Smart, timedOut bool) {
	if device == "" {
		return &Smart{}, false
	}
	bin, err := exec.LookPath("smartctl")
	if err != nil {
		return &Smart{}, false
	}
	for _, args := range smartctlAttempts {
		cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		out, _ := exec.CommandContext(cctx, bin, append(args, device)...).Output()
		if cctx.Err() != nil {
			timedOut = true
		}
		cancel()
		if s := ParseSmartctl(string(out)); s.Available {
			return s, false
		}
	}
	return &Smart{}, timedOut
}

var (
	attrLineRe   = regexp.MustCompile(`^\s*(\d+)\s+(\S+)\s+0x[0-9a-fA-F]+\s+\d+\s+\d+\s+\d+\s+\S+\s+\S+\s+\S+\s+(-?\d+)`)
	modelRe      = regexp.MustCompile(`(?m)^(?:Device Model|Model Number|Product):\s+(.+)$`)
	percentageRe = regexp.MustCompile(`(?m)^Percentage Used:\s+(\d+)%`)
	tempNvmeRe   = regexp.MustCompile(`(?m)^Temperature:\s+(\d+) Celsius`)
	powerOnRe    = regexp.MustCompile(`(?m)^Power On Hours:\s+([\d,]+)`)
)

// ParseSmartctl extracts the attributes we care about from
// `smartctl -H -A` output (ATA and NVMe layouts).
func ParseSmartctl(out string) *Smart {
	s := &Smart{}
	if m := modelRe.FindStringSubmatch(out); m != nil {
		s.Model = strings.TrimSpace(m[1])
	}
	switch {
	case strings.Contains(out, "SMART overall-health self-assessment test result: PASSED"),
		strings.Contains(out, "SMART Health Status: OK"):
		passed := true
		s.Passed = &passed
		s.Available = true
	case strings.Contains(out, "SMART overall-health self-assessment test result: FAILED"),
		strings.Contains(out, "SMART Health Status: FAILED"):
		passed := false
		s.Passed = &passed
		s.Available = true
	}
	for _, line := range strings.Split(out, "\n") {
		m := attrLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		id, _ := strconv.Atoi(m[1])
		raw, err := strconv.ParseInt(m[3], 10, 64)
		if err != nil {
			continue
		}
		s.Available = true
		switch id {
		case 4:
			s.StartStopCount = &raw
		case 5:
			s.ReallocatedSector = &raw
		case 9:
			// Some vendors encode extra data in high bytes; WD raw
			// values here are plain hours.
			s.PowerOnHours = &raw
		case 193:
			s.LoadCycleCount = &raw
		case 194:
			t := int(raw & 0xff)
			s.TemperatureC = &t
		case 197:
			s.PendingSector = &raw
		case 198:
			s.OfflineUncorrect = &raw
		}
	}
	// NVMe layout has no attribute table.
	if m := percentageRe.FindStringSubmatch(out); m != nil {
		if v, err := strconv.Atoi(m[1]); err == nil {
			s.PercentageUsed = &v
			s.Available = true
		}
	}
	if s.TemperatureC == nil {
		if m := tempNvmeRe.FindStringSubmatch(out); m != nil {
			if v, err := strconv.Atoi(m[1]); err == nil {
				s.TemperatureC = &v
			}
		}
	}
	if s.PowerOnHours == nil {
		if m := powerOnRe.FindStringSubmatch(out); m != nil {
			if v, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64); err == nil {
				s.PowerOnHours = &v
				s.Available = true
			}
		}
	}
	return s
}
