// Package diskhealth turns raw disk signals (SMART attributes when
// available, capacity otherwise) into a plain-language health verdict
// for non-technical users. Everything here is best-effort: a disk we
// cannot interrogate still gets a capacity-only report, never an error.
package diskhealth

import (
	"fmt"
	"strings"
)

// Status is the user-facing verdict for one disk.
type Status string

const (
	StatusGood     Status = "good"
	StatusWarning  Status = "warning"
	StatusCritical Status = "critical"
	StatusUnknown  Status = "unknown"
)

// Reason codes let clients localize the explanation; Summary is a
// ready-to-show fallback sentence.
const (
	ReasonBadSectors   = "bad_sectors"
	ReasonSmartFailed  = "smart_failed"
	ReasonWornOut      = "worn_out"
	ReasonOldDisk      = "old_disk"
	ReasonHot          = "hot"
	ReasonSpaceLow     = "space_low"
	ReasonSpaceVeryLow = "space_very_low"
	ReasonNoSmart      = "no_smart"
	ReasonHealthy      = "healthy"
)

// Thresholds, kept deliberately simple and explainable.
const (
	OldDiskYears     = 5.0      // power-on time beyond this deserves a heads-up
	HotTempC         = 55       // sustained temperature above this shortens life
	SpaceLowRatio    = 0.10     // free space below 10% of capacity
	SpaceVeryLowFree = 5 * 1024 // MB; below 5GB free backups start failing
)

// Smart holds the few SMART values we care about. Pointers distinguish
// "not reported" from zero.
type Smart struct {
	Available         bool   `json:"available"`
	Passed            *bool  `json:"passed,omitempty"`
	Model             string `json:"model,omitempty"`
	PowerOnHours      *int64 `json:"powerOnHours,omitempty"`
	ReallocatedSector *int64 `json:"reallocatedSectors,omitempty"`
	PendingSector     *int64 `json:"pendingSectors,omitempty"`
	OfflineUncorrect  *int64 `json:"offlineUncorrectable,omitempty"`
	TemperatureC      *int   `json:"temperatureC,omitempty"`
	LoadCycleCount    *int64 `json:"loadCycleCount,omitempty"`
	StartStopCount    *int64 `json:"startStopCount,omitempty"`
	// NVMe wear indicator, 0-100+.
	PercentageUsed *int `json:"percentageUsed,omitempty"`
}

// Disk is one entry of the health report.
type Disk struct {
	Name         string   `json:"name"`
	Mountpoint   string   `json:"mountpoint"`
	Device       string   `json:"device,omitempty"`
	Status       Status   `json:"status"`
	Summary      string   `json:"summary"`
	Reasons      []string `json:"reasons"`
	TotalMB      uint64   `json:"totalMB"`
	FreeMB       uint64   `json:"freeMB"`
	UsedMB       uint64   `json:"usedMB"`
	PowerOnYears *float64 `json:"powerOnYears,omitempty"`
	TemperatureC *int     `json:"temperatureC,omitempty"`
	// Details carries the raw numbers for advanced users; the default
	// UI is not expected to show them.
	Details *Smart `json:"details,omitempty"`
}

// Report is the full response body.
type Report struct {
	CheckedAt int64  `json:"checkedAt"` // unix seconds
	Disks     []Disk `json:"disks"`
}

// Evaluate fills Status/Reasons/Summary/PowerOnYears/TemperatureC from
// capacity + SMART data. It never fails.
func Evaluate(d *Disk) {
	d.Reasons = []string{}
	if d.TotalMB > d.FreeMB {
		d.UsedMB = d.TotalMB - d.FreeMB
	}
	s := d.Details
	if s != nil && s.PowerOnHours != nil {
		years := float64(*s.PowerOnHours) / 24 / 365.25
		years = float64(int(years*10+0.5)) / 10
		d.PowerOnYears = &years
	}
	if s != nil {
		d.TemperatureC = s.TemperatureC
	}

	critical := false
	warning := false
	if s != nil && s.Available {
		if s.Passed != nil && !*s.Passed {
			critical = true
			d.Reasons = append(d.Reasons, ReasonSmartFailed)
		}
		if bad := sumPtr(s.ReallocatedSector, s.PendingSector, s.OfflineUncorrect); bad > 0 {
			critical = true
			d.Reasons = append(d.Reasons, ReasonBadSectors)
		}
		if s.PercentageUsed != nil && *s.PercentageUsed >= 90 {
			critical = true
			d.Reasons = append(d.Reasons, ReasonWornOut)
		}
		if d.PowerOnYears != nil && *d.PowerOnYears > OldDiskYears {
			warning = true
			d.Reasons = append(d.Reasons, ReasonOldDisk)
		}
		if s.TemperatureC != nil && *s.TemperatureC >= HotTempC {
			warning = true
			d.Reasons = append(d.Reasons, ReasonHot)
		}
	}
	if d.TotalMB > 0 {
		freeRatio := float64(d.FreeMB) / float64(d.TotalMB)
		if d.FreeMB < SpaceVeryLowFree {
			warning = true
			d.Reasons = append(d.Reasons, ReasonSpaceVeryLow)
		} else if freeRatio < SpaceLowRatio {
			warning = true
			d.Reasons = append(d.Reasons, ReasonSpaceLow)
		}
	}

	switch {
	case critical:
		d.Status = StatusCritical
	case warning:
		d.Status = StatusWarning
	case s == nil || !s.Available:
		// Capacity looks fine but we could not check the disk itself.
		d.Status = StatusUnknown
		d.Reasons = append(d.Reasons, ReasonNoSmart)
	default:
		d.Status = StatusGood
		d.Reasons = append(d.Reasons, ReasonHealthy)
	}
	d.Summary = summarize(d)
}

func sumPtr(vals ...*int64) int64 {
	var total int64
	for _, v := range vals {
		if v != nil {
			total += *v
		}
	}
	return total
}

func summarize(d *Disk) string {
	parts := []string{}
	if d.PowerOnYears != nil {
		parts = append(parts, fmt.Sprintf("in use for about %.1f years", *d.PowerOnYears))
	}
	for _, r := range d.Reasons {
		switch r {
		case ReasonSmartFailed:
			parts = append(parts, "the disk reports it is failing, replace it soon")
		case ReasonBadSectors:
			parts = append(parts, "damaged areas were found, back up and replace it soon")
		case ReasonWornOut:
			parts = append(parts, "this SSD is close to the end of its rated life, back up and replace it soon")
		case ReasonOldDisk:
			parts = append(parts, "it is getting old, keep an eye on it")
		case ReasonHot:
			parts = append(parts, "it is running hot, check ventilation")
		case ReasonSpaceVeryLow:
			parts = append(parts, "almost full, free up space")
		case ReasonSpaceLow:
			parts = append(parts, "space is getting low")
		case ReasonNoSmart:
			parts = append(parts, "detailed health check is not available for this disk")
		case ReasonHealthy:
			parts = append(parts, "no problems found")
		}
	}
	if len(parts) == 0 {
		return "No problems found."
	}
	s := strings.Join(parts, "; ")
	return strings.ToUpper(s[:1]) + s[1:] + "."
}
