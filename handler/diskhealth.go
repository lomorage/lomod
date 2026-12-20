package handler

import (
	"net/http"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/lomorage/lomod/common"
	"github.com/lomorage/lomod/common/diskhealth"
	"github.com/lomorage/lomod/common/logger"
	"github.com/lomorage/lomod/common/mountinfo"
	"github.com/sirupsen/logrus"
)

// Disk health changes slowly and probing a sleeping USB disk wakes it,
// so reports are cached. ?refresh=1 forces a fresh check.
const diskHealthCacheTTL = 12 * time.Hour

var diskHealthCache struct {
	sync.Mutex
	report    *diskhealth.Report
	checkedAt time.Time
}

// diskHealth serves GET /system/diskhealth: a plain-language health
// verdict per data disk for the mobile app. Best-effort by design:
// disks whose SMART data cannot be read still report capacity.
func (h *Handler) diskHealth(w http.ResponseWriter, r *http.Request) {
	if wl := w.(*logger.ResponseLogger); wl.Err != nil {
		common.WriteError(w, wl.Err)
		return
	}
	refresh := r.URL.Query().Get("refresh") == "1"

	diskHealthCache.Lock()
	defer diskHealthCache.Unlock()
	if !refresh && diskHealthCache.report != nil &&
		time.Since(diskHealthCache.checkedAt) < diskHealthCacheTTL {
		common.WriteBody(w, diskHealthCache.report)
		return
	}

	report := &diskhealth.Report{
		CheckedAt: time.Now().Unix(),
		Disks:     []diskhealth.Disk{},
	}
	devices := diskDevicesByMountpoint()
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		m, err := mountinfo.GetMountDir(dir, dir)
		if err != nil {
			logrus.Tracef("diskhealth: stat %s: %v", dir, err)
			return
		}
		d := diskhealth.Disk{
			Name:       filepath.Base(dir),
			Mountpoint: dir,
			Device:     devices[dir],
			TotalMB:    m.TotalSize,
			FreeMB:     m.FreeSize,
		}
		d.Details = diskhealth.ReadSmart(r.Context(), d.Device)
		diskhealth.Evaluate(&d)
		report.Disks = append(report.Disks, d)
	}

	if mounts, err := listMounts(h.conf.MountDir); err == nil {
		dirs := make([]string, 0, len(mounts))
		for dir := range mounts {
			dirs = append(dirs, dir)
		}
		sort.Strings(dirs)
		for _, dir := range dirs {
			add(dir)
		}
	} else {
		logrus.Tracef("diskhealth: list mounts: %v", err)
	}
	for _, m := range extraStorageRoots(h.conf.MountDir) {
		add(m.Dir)
	}
	if len(report.Disks) == 0 {
		add(h.conf.MountDir)
	}

	diskHealthCache.report = report
	diskHealthCache.checkedAt = time.Now()
	common.WriteBody(w, report)
}
