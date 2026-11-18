//go:build linux

package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestMain keeps the test binary from acting as the verify command. Production code starts its
// detached helpers (the cleaner, the follow-up recording) by running its own executable with a
// hidden first argument. A Go test binary ignores that argument and runs every test again, and
// each copy starts more copies. So a hidden argument ends this binary at once, and no test
// starts a helper unless it asks to.
func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && (os.Args[1] == "_clean_retired" || os.Args[1] == followUpArgument) {
		os.Exit(0)
	}
	spawnRetiredCleaner = func(string) error { return nil }
	spawnRecordFollowUp = func(string, string, followUpPlan, []string) error { return nil }
	os.Exit(m.Run())
}

func TestTestBinaryIsNeverTheDetachedCleaner(t *testing.T) {
	if err := spawnRetiredCleaner(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := cleanerCommand(os.Args[0])
	cmd = exec.CommandContext(deadline, cmd.Path, cmd.Args[1:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil || out.Len() != 0 {
		t.Fatalf("test binary ran as the cleaner: %v\n%s", err, out.String())
	}
}

func TestTestBinaryIsNeverTheFollowUpRecorder(t *testing.T) {
	plan := followUpPlan{tests: []string{"./p/TestOne"}, budget: time.Minute}
	if err := spawnRecordFollowUp(t.TempDir(), "run", plan, nil); err != nil {
		t.Fatal(err)
	}
	deadline, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := followUpCommand(os.Args[0], "run", plan)
	if len(cmd.Args) != 5 || cmd.Args[1] != followUpArgument || cmd.Args[3] != "1m0s" {
		t.Fatalf("follow-up command: %q", cmd.Args)
	}
	cmd = exec.CommandContext(deadline, cmd.Path, cmd.Args[1:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil || out.Len() != 0 {
		t.Fatalf("test binary ran as the follow-up recorder: %v\n%s", err, out.String())
	}
}
