package handler

import "path/filepath"

// diskOf returns the root and display name of the drive dir is on. The
// storage folders are usually plain folders (one per user), not drives.
func diskOf(dir string) (root, name string) {
	vol := filepath.VolumeName(filepath.Clean(dir))
	if vol == "" {
		return dir, filepath.Base(dir)
	}
	return vol + `\`, vol
}
