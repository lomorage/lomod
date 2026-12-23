package handler

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lomorage/lomod/common/mountinfo"
)

var partitionSuffix = regexp.MustCompile(`^(.*?(?:sd|hd|vd|xvd)[a-z]+)\d+$|^(.*(?:nvme\d+n\d+|mmcblk\d+))p\d+$`)

// diskDevicesByMountpoint maps mountpoint -> whole-disk device path
// (e.g. /media/WD_xxx -> /dev/sda) so smartctl can interrogate it.
func diskDevicesByMountpoint() map[string]string {
	devices := map[string]string{}
	mounts, err := mountinfo.GetMounts(nil)
	if err != nil {
		return devices
	}
	for _, m := range mounts {
		if !strings.HasPrefix(m.Source, "/dev/") {
			continue
		}
		dev := m.Source
		if sub := partitionSuffix.FindStringSubmatch(dev); sub != nil {
			if sub[1] != "" {
				dev = sub[1]
			} else {
				dev = sub[2]
			}
		}
		devices[m.Mountpoint] = dev
	}
	return devices
}

// diskOf returns the root and display name of the disk dir is on. dir is
// already a mountpoint on Linux.
func diskOf(dir string) (root, name string) {
	return dir, filepath.Base(dir)
}
