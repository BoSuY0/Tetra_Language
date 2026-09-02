//go:build linux

package testkit

import (
	"bytes"
	"errors"
	"os/exec"
	"syscall"
	"time"

	"tetra_language/internal/evidencestop"
)

const (
	binaryTextBusyRetryCount = 100
	binaryTextBusyRetryDelay = 2 * time.Millisecond
)

func runBinaryProcess(path string) (string, string, int, error) {
	for attempt := 0; ; attempt++ {
		command := exec.Command(path)
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		err := RunCommandContinuingEvidenceStops(command)
		if err == nil {
			return stdout.String(), stderr.String(), 0, nil
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			return stdout.String(), stderr.String(), exitErr.ExitCode(), nil
		}
		if !errors.Is(err, syscall.ETXTBSY) || attempt == binaryTextBusyRetryCount {
			return stdout.String(), stderr.String(), -1, err
		}
		time.Sleep(binaryTextBusyRetryDelay)
	}
}

func RunCommandContinuingEvidenceStops(command *exec.Cmd) error {
	return evidencestop.Run(command)
}

func ContinueEvidenceStops(command *exec.Cmd) func() {
	return evidencestop.Continue(command)
}
