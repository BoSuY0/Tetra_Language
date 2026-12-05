//go:build linux

package testkit

import (
	"bytes"
	"context"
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

func runBinaryProcess(ctx context.Context, path string) (string, string, int, error) {
	type output struct{ stdout, stderr string }
	out, err := retryBinaryLaunch(func() (output, error) {
		command := exec.CommandContext(ctx, path)
		var stdout bytes.Buffer
		var stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		err := RunCommandContinuingEvidenceStops(command)
		return output{stdout.String(), stderr.String()}, err
	})
	if err == nil {
		return out.stdout, out.stderr, 0, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return out.stdout, out.stderr, exitErr.ExitCode(), nil
	}
	return out.stdout, out.stderr, -1, err
}

func retryBinaryLaunch[T any](launch func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		out, err := launch()
		if !errors.Is(err, syscall.ETXTBSY) || attempt == binaryTextBusyRetryCount {
			return out, err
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
