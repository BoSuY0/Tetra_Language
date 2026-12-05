//go:build !linux

package testkit

import (
	"bytes"
	"context"
	"os/exec"

	"tetra_language/internal/evidencestop"
)

func runBinaryProcess(ctx context.Context, path string) (string, string, int, error) {
	command := exec.CommandContext(ctx, path)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if err == nil {
		return stdout.String(), stderr.String(), 0, nil
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return stdout.String(), stderr.String(), exitErr.ExitCode(), nil
	}
	return stdout.String(), stderr.String(), -1, err
}

func retryBinaryLaunch[T any](launch func() (T, error)) (T, error) {
	return launch()
}

func RunCommandContinuingEvidenceStops(command *exec.Cmd) error {
	return evidencestop.Run(command)
}

func ContinueEvidenceStops(command *exec.Cmd) func() {
	return evidencestop.Continue(command)
}
