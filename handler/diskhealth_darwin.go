package handler

import (
	"path/filepath"
	"strings"
	"syscall"
)

// diskOf returns the root and display name of the disk dir is on. The
// storage folders are usually plain folders (one per user), not disks.
func diskOf(dir string) (root, name string) {
	stat := syscall.Statfs_t{}
	if err := syscall.Statfs(dir, &stat); err != nil {
		return dir, filepath.Base(dir)
	}
	b := make([]byte, 0, len(stat.Mntonname))
	for _, c := range stat.Mntonname {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	root = string(b)
	if strings.HasPrefix(root, "/Volumes/") {
		return root, filepath.Base(root)
	}
	return root, "This Mac"
}
