package exec

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDirectRejectsCPUBudget(t *testing.T) {
	_, err := (Direct{}).Run(context.Background(), Job{
		Argv: []string{"/bin/true"}, CPUBudgetSeconds: 1,
	})
	if err == nil {
		t.Fatal("direct executor accepted an unenforceable CPU budget")
	}
}

func TestDirectRun(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		exit         int
	}{
		{"success", "printf ready", 0},
		{"failure", "exit 7", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			result, err := (Direct{}).Run(context.Background(), Job{
				Name: tc.name, Argv: []string{"/bin/sh", "-c", tc.script}, Stdout: &out,
			})
			if err != nil || result.ExitCode != tc.exit || result.EndedAt.Before(result.StartedAt) {
				t.Fatalf("outcome = %+v, error = %v", result, err)
			}
		})
	}
}

func TestDirectInheritedFile(t *testing.T) {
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
	out, err := (Direct{}).Run(context.Background(), Job{CompilerWeight: 1,
		InheritedFiles: []*os.File{file}, Argv: []string{"/bin/sh", "-c", "cat <&6"},
		Stdout: &output})
	if err != nil || out.ExitCode != 0 || output.String() != "bound\n" {
		t.Fatalf("out=%+v output=%q err=%v", out, output.String(), err)
	}
}

func TestDirectStopsOnDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	_, err := (Direct{}).Run(ctx, Job{Name: "deadline", Argv: []string{"/bin/sh", "-c", "sleep 5"}})
	if err != context.DeadlineExceeded {
		t.Fatalf("got %v", err)
	}
}

func TestDirectDoesNotStartAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(t.TempDir(), "started")
	_, err := (Direct{}).Run(ctx, Job{Name: "canceled", Argv: []string{"touch", path}})
	if err != context.Canceled {
		t.Fatalf("got %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("command started: %v", err)
	}
}
