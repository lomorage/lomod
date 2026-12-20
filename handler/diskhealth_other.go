//go:build !linux

package handler

// On Windows/macOS there is no reliable zero-config way to map a
// folder to a physical disk for smartctl, so health reports there are
// capacity-only (status "unknown" unless space runs low).
func diskDevicesByMountpoint() map[string]string {
	return map[string]string{}
}
