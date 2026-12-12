// Package storever maps Lomorage release versions to the four-part MSIX package version.
//
// MSIX versions are Major.Minor.Build.Revision, each 0-65535, and the Microsoft Store
// requires Revision to be 0 (it is reserved for the Store). Lomorage release versions are
// timestamps like 2026-12-07.12-22-30.0.7bb2713, mapped to YYYY.MMDD.HHMM.0
// (2026.1207.1222.0): still increasing release over release, as the Store requires.
// Two releases within the same minute map to the same version.
package storever

import (
	"fmt"
	"regexp"
	"strconv"
)

var (
	reRelease = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})\.(\d{2})-(\d{2})-(\d{2})(\..*)?$`)
	reSemver  = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)(\.0)?$`)
)

// FromRelease returns the MSIX version for a release version.
func FromRelease(v string) (string, error) {
	if m := reRelease.FindStringSubmatch(v); m != nil {
		y, mo, d, h, mi := atoi(m[1]), atoi(m[2]), atoi(m[3]), atoi(m[4]), atoi(m[5])
		if mo < 1 || mo > 12 || d < 1 || d > 31 || h > 23 || mi > 59 || y > 65535 {
			return "", fmt.Errorf("%q is not a valid release timestamp", v)
		}
		return fmt.Sprintf("%d.%d.%d.0", y, mo*100+d, h*100+mi), nil
	}
	if m := reSemver.FindStringSubmatch(v); m != nil {
		parts := []int{atoi(m[1]), atoi(m[2]), atoi(m[3])}
		for _, p := range parts {
			if p > 65535 {
				return "", fmt.Errorf("%q: each part must be at most 65535", v)
			}
		}
		return fmt.Sprintf("%d.%d.%d.0", parts[0], parts[1], parts[2]), nil
	}
	return "", fmt.Errorf("unrecognised version %q (want YYYY-MM-DD.HH-MM-SS... or A.B.C)", v)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }
