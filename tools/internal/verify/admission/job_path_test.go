//go:build linux

package admission

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestJobExecutableUsesJobEnvironmentPath(t *testing.T) {
	root := t.TempDir()
	jobDir, callerDir := filepath.Join(root, "job"), filepath.Join(root, "caller")
	for _, dir := range []string{jobDir, callerDir} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "tool"), []byte("fixture"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", callerDir)
	for _, tc := range []struct {
		name    string
		env     []string
		want    string
		wantErr bool
	}{
		{"job path", []string{"PATH=" + jobDir}, filepath.Join(jobDir, "tool"), false},
		{"missing path", []string{"HOME=/private"}, "", true},
		{"relative path", []string{"PATH=."}, "", true},
		{"relative suffix", []string{"PATH=" + jobDir + ":."}, "", true},
		{"missing tool", []string{"PATH=" + filepath.Join(root, "missing")}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args, err := jobArgs(verifyexec.Job{Argv: []string{"tool", "arg"}, Env: tc.env})
			if (err != nil) != tc.wantErr {
				t.Fatalf("args=%v err=%v", args, err)
			}
			if err == nil && (len(args) < 2 || args[len(args)-2] != tc.want ||
				!strings.HasPrefix(args[0], "/")) {
				t.Fatalf("resolved job args: %v", args)
			}
		})
	}
}

func TestAdmissionScopeUsesJobPath(t *testing.T) {
	executor := isolatedIntegrationExecutor(t)
	root := t.TempDir()
	jobDir, callerDir := filepath.Join(root, "job"), filepath.Join(root, "caller")
	for _, item := range []struct{ dir, output string }{{jobDir, "job"}, {callerDir, "caller"}} {
		if err := os.Mkdir(item.dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(item.dir, "tool"),
			[]byte("#!/bin/sh\nprintf "+item.output+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", callerDir+":/usr/bin:/bin")
	var output bytes.Buffer
	result, err := executor.Run(context.Background(), verifyexec.Job{Class: "interactive",
		CompilerWeight: 1, MemoryMiB: 64, Argv: []string{"tool"},
		Env: []string{"PATH=" + jobDir + ":/usr/bin:/bin"}, Stdout: &output})
	if err != nil || result.ExitCode != 0 || output.String() != "job" {
		t.Fatalf("output=%q outcome=%+v err=%v", output.String(), result, err)
	}
}

// The surrounding Go test already holds a global slot. An isolated test queue
// avoids a deadlock behind a global four-slot request; these child jobs run no compiler.
func isolatedIntegrationExecutor(t *testing.T) *Executor {
	t.Helper()
	if os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_ADMISSION_INTEGRATION=1 for user-systemd scope tests")
	}
	root := t.TempDir()
	locks := filepath.Join(root, "locks")
	executor, err := New(Config{StateDir: filepath.Join(locks, "verify-admission"),
		LegacyDir: locks})
	if err != nil || executor.Limitation() != "" {
		t.Fatalf("scope executor is unavailable: %v", err)
	}
	return executor
}

func TestAdmissionScopeInheritedFile(t *testing.T) {
	executor := isolatedIntegrationExecutor(t)
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte("bound\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var output bytes.Buffer
	out, err := executor.Run(context.Background(), verifyexec.Job{Class: "interactive",
		CompilerWeight: 1, MemoryMiB: 64, InheritedFiles: []*os.File{file},
		Argv: []string{"/bin/sh", "-c", "cat <&6"}, Stdout: &output})
	if err != nil || out.ExitCode != 0 || output.String() != "bound\n" {
		t.Fatalf("out=%+v output=%q err=%v", out, output.String(), err)
	}
}

func TestAdmissionLegacyRefusesInheritedFile(t *testing.T) {
	file, err := os.Open("/dev/null")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	executor := &Executor{limitation: "legacy"}
	_, err = executor.Run(context.Background(), verifyexec.Job{Class: "interactive",
		CompilerWeight: 1, InheritedFiles: []*os.File{file}, Argv: []string{"/bin/true"}})
	if err == nil || !strings.Contains(err.Error(), "cannot pass inherited files") {
		t.Fatalf("legacy admission accepted inherited files: %v", err)
	}
}
