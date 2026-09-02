package evidencestop

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunContinuesLinuxEvidenceStop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux evidence-stop behavior")
	}
	path := filepath.Join(t.TempDir(), "evidence-stop")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nkill -STOP $$\nexit 42\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := Run(exec.Command(path))
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 42 {
		t.Fatalf("Run() error = %v, want exit code 42", err)
	}
}
