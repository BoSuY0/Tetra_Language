package compiler_test

import (
	"runtime"
	"testing"

	"tetra_language/compiler/tests/testkit"
)

func TestFlowFixedPointActorTaskBoundedStressConverges(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	path := testkit.RepoPath(t, "examples", "actors", "tasks", "task_bounded_stress.tetra")
	stdout, exitCode := buildActorTaskStressFile(t, path)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code = %d, want 42", exitCode)
	}
}

func TestFlowFixedPointActorTaskBoundedStressDeterministic(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	path := testkit.RepoPath(t, "examples", "actors", "tasks", "task_bounded_stress.tetra")
	for i := 0; i < 3; i++ {
		stdout, exitCode := buildActorTaskStressFile(t, path)
		if stdout != "" {
			t.Fatalf("run %d stdout mismatch: %q", i, stdout)
		}
		if exitCode != 42 {
			t.Fatalf("run %d exit code = %d, want 42", i, exitCode)
		}
	}
}
