//go:build !linux

package slot

import "os"

func sameChangeTime(_, _ os.FileInfo) bool { return false }
