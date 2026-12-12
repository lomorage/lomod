package storever

import (
	"regexp"
	"testing"
)

var fourPartLastZero = regexp.MustCompile(`^\d{1,5}\.\d{1,5}\.\d{1,5}\.0$`)

func TestFromRelease(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-07.12-22-30.0.7bb2713": "2026.1207.1222.0",
		"2027-01-05.00-01-00.0.abc":     "2027.105.1.0",
		"2026-12-07.12-22-30":           "2026.1207.1222.0",
		"1.0.27":                        "1.0.27.0",
		"1.0.27.0":                      "1.0.27.0",
	} {
		got, err := FromRelease(in)
		if err != nil || got != want {
			t.Errorf("FromRelease(%q) = %q, %v; want %q", in, got, err, want)
		}
		if !fourPartLastZero.MatchString(got) {
			t.Errorf("%q is not four-part with a trailing 0", got)
		}
	}
	for _, bad := range []string{"", "2026-13-07.12-22-30.0.x", "2026-12-07.25-00-00", "1.0.27.3", "1.70000.0", "v1"} {
		if got, err := FromRelease(bad); err == nil {
			t.Errorf("FromRelease(%q) = %q, want an error", bad, got)
		}
	}
}

func TestMonotonic(t *testing.T) {
	order := []string{
		"2026-12-07.12-22-30.0.a", "2026-12-07.12-23-00.0.b", "2026-12-08.00-00-00.0.c",
		"2027-01-01.00-00-00.0.d",
	}
	prev := [4]int{}
	for i, v := range order {
		s, err := FromRelease(v)
		if err != nil {
			t.Fatal(err)
		}
		var cur [4]int
		for j, m := range regexp.MustCompile(`\d+`).FindAllString(s, -1) {
			for _, c := range m {
				cur[j] = cur[j]*10 + int(c-'0')
			}
		}
		if i > 0 && !less(prev, cur) {
			t.Fatalf("%s (%v) is not greater than the previous %v", v, cur, prev)
		}
		prev = cur
	}
}

func less(a, b [4]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}
