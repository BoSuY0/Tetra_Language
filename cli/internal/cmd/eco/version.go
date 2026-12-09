package ecopm

import (
	"fmt"
	"regexp"
	"strings"
)

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.` +
	`(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?` +
	`(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)

type version struct {
	core [3]string
	pre  string
}

func parseVersion(text string) (version, bool) {
	m := versionPattern.FindStringSubmatch(text)
	if m == nil {
		return version{}, false
	}
	for _, part := range strings.Split(m[4], ".") {
		if len(part) > 1 && part[0] == '0' && numeric(part) {
			return version{}, false
		}
	}
	return version{core: [3]string{m[1], m[2], m[3]}, pre: m[4]}, true
}

func numeric(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func compareNumber(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func compare(a, b version) int {
	for i := range a.core {
		if n := compareNumber(a.core[i], b.core[i]); n != 0 {
			return n
		}
	}
	if a.pre == b.pre {
		return 0
	}
	if a.pre == "" {
		return 1
	}
	if b.pre == "" {
		return -1
	}
	x, y := strings.Split(a.pre, "."), strings.Split(b.pre, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] == y[i] {
			continue
		}
		left, right := numeric(x[i]), numeric(y[i])
		switch {
		case left && right:
			return compareNumber(x[i], y[i])
		case left:
			return -1
		case right:
			return 1
		default:
			return strings.Compare(x[i], y[i])
		}
	}
	return len(x) - len(y)
}

func ValidVersion(text string) bool {
	_, ok := parseVersion(text)
	return ok
}

func parseConstraint(text string) (string, version, error) {
	for _, op := range []string{"^", "~", ">=", "="} {
		if after, found := strings.CutPrefix(text, op); found {
			if v, ok := parseVersion(after); ok {
				return op, v, nil
			}
			break
		}
	}
	if v, ok := parseVersion(text); ok {
		return "=", v, nil
	}
	return "", version{}, fmt.Errorf("invalid SemVer constraint %q", text)
}

func ValidConstraint(text string) bool {
	_, _, err := parseConstraint(text)
	return err == nil
}

func Matches(candidate, requirement string) bool {
	got, ok := parseVersion(candidate)
	op, want, err := parseConstraint(requirement)
	if !ok || err != nil || (got.pre != "" && (want.pre == "" || got.core != want.core)) {
		return false
	}
	order := compare(got, want)
	switch op {
	case ">=":
		return order >= 0
	case "~":
		return order >= 0 && got.core[0] == want.core[0] && got.core[1] == want.core[1]
	case "^":
		if order < 0 || got.core[0] != want.core[0] {
			return false
		}
		if want.core[0] != "0" {
			return true
		}
		return got.core[1] == want.core[1] && (want.core[1] != "0" || got.core == want.core)
	default:
		return order == 0
	}
}
