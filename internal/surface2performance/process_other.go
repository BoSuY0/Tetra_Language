//go:build !linux

package surface2performance

import (
	"errors"
	"os"
	"os/exec"
)

var errLinuxProcessControlRequired = errors.New(
	"isolated performance process control requires linux",
)

func configureIsolatedProcessGroup(_ *exec.Cmd) error {
	return errLinuxProcessControlRequired
}

func isolatedProcessGroupID(_ int) (int, error) {
	return 0, errLinuxProcessControlRequired
}

func terminateProcessGroup(_ int) error {
	return errLinuxProcessControlRequired
}

func processStateTerminatedBySamplerSignal(_ *os.ProcessState) bool {
	return false
}

func killProcessGroup(_ int) {}

func openPerformanceInputNoFollow(_ *os.File, _ string) (*os.File, error) {
	return nil, errors.New("descriptor-relative performance input reads require linux")
}

func processStateMaxRSSBytes(_ *os.ProcessState) uint64 {
	return 0
}
