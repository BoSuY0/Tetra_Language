//go:build !linux

package surface2performance

import "os"

func processStateMaxRSSBytes(_ *os.ProcessState) uint64 {
	return 0
}
