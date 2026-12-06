//go:build linux

package testkit

import (
	"bytes"
	"context"
	"os/exec"

	"tetra_language/internal/evidencestop"
)

func runBinaryProcess(ctx context.Context, path string) (string, string, int, error) {
	type output struct{ stdout, stderr string }
	out, err := evidencestop.RetryLaunch(func() (output, error) {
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

func RunCommandContinuingEvidenceStops(command *exec.Cmd) error {
	return evidencestop.Run(command)
}

func ContinueEvidenceStops(command *exec.Cmd) func() {
	return evidencestop.Continue(command)
}
