//go:build linux

package slot

import (
	"os"
	"syscall"
)

func sameChangeTime(a, b os.FileInfo) bool {
	x, ok := a.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	y, ok := b.Sys().(*syscall.Stat_t)
	return ok && x.Ctim == y.Ctim
}
