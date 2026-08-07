package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProbeWebRunnerTimesOutAndTerminatesProcessGroup(t *testing.T) {
	tmp := t.TempDir()
	probe := filepath.Join(tmp, "chromium-probe")
	childPIDPath := filepath.Join(tmp, "child.pid")
	t.Setenv("TETRA_WEB_PROBE_CHILD_PID", childPIDPath)
	script := "#!/bin/sh\nsleep 30 &\nchild=$!\necho $child > \"$TETRA_WEB_PROBE_CHILD_PID\"\nwait\n"
	if err := os.WriteFile(probe, []byte(script), 0o755); err != nil {
		t.Fatalf("write probe: %v", err)
	}

	started := time.Now()
	err := probeWebRunnerWithTimeout(probe, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("probe error = %v, want timeout", err)
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("probe timeout took %s, want at most 3s", elapsed)
	}
	rawPID, readErr := os.ReadFile(childPIDPath)
	if readErr != nil {
		t.Fatalf("read probe child PID: %v", readErr)
	}
	childPID, parseErr := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if parseErr != nil {
		t.Fatalf("parse probe child PID: %v", parseErr)
	}
	deadline := time.Now().Add(time.Second)
	for {
		killErr := syscall.Kill(childPID, 0)
		if errors.Is(killErr, syscall.ESRCH) {
			break
		}
		if killErr != nil {
			t.Fatalf("inspect probe child %d: %v", childPID, killErr)
		}
		if time.Now().After(deadline) {
			t.Fatalf("probe child %d survived process-group termination", childPID)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
