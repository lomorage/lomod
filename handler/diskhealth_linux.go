package handler

import (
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
