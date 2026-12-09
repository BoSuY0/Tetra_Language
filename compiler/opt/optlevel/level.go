// Package optlevel defines the optimization setting shared by the build and
// the native backend.
package optlevel

type Level string

const (
	O0 Level = "0"
	O1 Level = "1"
	O2 Level = "2"
	O3 Level = "3"
	Os Level = "s"
)

func (level Level) Effective(release bool) Level {
	if level != "" {
		return level
	}
	if release {
		return O2
	}
	return O0
}

func (level Level) Valid() bool {
	switch level {
	case "", O0, O1, O2, O3, Os:
		return true
	default:
		return false
	}
}

func (level Level) ReleasePasses() bool {
	return level == O2 || level == O3 || level == Os
}
