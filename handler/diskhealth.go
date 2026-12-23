package handler

import (
	"context"
	"net/http"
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

// A report with a disk that didn't answer in time is only kept this long.
const diskHealthRetryTTL = 5 * time.Minute

// readSmart is replaced in tests.
var readSmart = diskhealth.ReadSmart

var diskHealthCache struct {
	sync.Mutex
	report  *diskhealth.Report
	expires time.Time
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
		time.Now().Before(diskHealthCache.expires) {
		common.WriteBody(w, diskHealthCache.report)
		return
	}

	report := &diskhealth.Report{
		CheckedAt: time.Now().Unix(),
		Disks:     []diskhealth.Disk{},
	}
	devices := diskDevicesByMountpoint()
	seen := map[string]bool{}
	ttl := diskHealthCacheTTL
	add := func(dir string) {
		if dir == "" {
			return
		}
		// Several folders can be on one disk; report the disk once.
		root, name := diskOf(dir)
		if seen[root] {
			return
		}
		m, err := mountinfo.GetMountDir(dir, dir)
		if err != nil {
			logrus.Tracef("diskhealth: stat %s: %v", dir, err)
			return
		}
		seen[root] = true
		d := diskhealth.Disk{
			Name:       name,
			Mountpoint: root,
			Device:     devices[dir],
			TotalMB:    m.TotalSize,
			FreeMB:     m.FreeSize,
		}
		// Not r.Context(): a client that gives up waiting must not turn the
		// check into a cached "unknown". Each attempt has its own timeout.
		var timedOut bool
		if d.Details, timedOut = readSmart(context.Background(), d.Device); timedOut {
			ttl = diskHealthRetryTTL
		}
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
	diskHealthCache.expires = time.Now().Add(ttl)
	common.WriteBody(w, report)
}
