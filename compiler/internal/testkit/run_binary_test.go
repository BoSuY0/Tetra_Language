package testkit

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRunBinaryContinuesLinuxEvidenceStop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux evidence-stop behavior")
	}
	path := filepath.Join(t.TempDir(), "evidence-stop")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nkill -STOP $$\nexit 42\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	stdout, exitCode := RunBinary(t, path)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("stdout/exit = %q/%d, want empty/42", stdout, exitCode)
	}
}
