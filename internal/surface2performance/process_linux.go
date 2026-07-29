//go:build linux

package surface2performance

import (
	"os"
	"syscall"
)

func processStateMaxRSSBytes(state *os.ProcessState) uint64 {
	if state == nil {
		return 0
	}
	usage, ok := state.SysUsage().(*syscall.Rusage)
	if !ok || usage == nil || usage.Maxrss <= 0 {
		return 0
	}
	return uint64(usage.Maxrss) * 1024
}
