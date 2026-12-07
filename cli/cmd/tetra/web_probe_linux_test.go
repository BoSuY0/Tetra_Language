package main

import (
	"bufio"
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
	childPIDPath := filepath.Join(tmp, "child-ready")
	if err := syscall.Mkfifo(childPIDPath, 0o600); err != nil {
		t.Fatalf("create probe readiness pipe: %v", err)
	}
	ready, err := os.OpenFile(childPIDPath, os.O_RDWR|syscall.O_NONBLOCK, 0)
	if err != nil {
		t.Fatalf("open probe readiness pipe: %v", err)
	}
	defer ready.Close()
	t.Setenv("TETRA_WEB_PROBE_CHILD_PID", childPIDPath)
	script := "#!/bin/sh\nsleep 30 &\nchild=$!\necho $child > \"$TETRA_WEB_PROBE_CHILD_PID\"\nwait\n"
	if err := os.WriteFile(probe, []byte(script), 0o755); err != nil {
		t.Fatalf("write probe: %v", err)
	}

	var rawPID string
	var readErr error
	var started time.Time
	startTimer := func(timeout time.Duration) *time.Timer {
		// Arm the real timer after the child exists, even when the shell starts slowly.
		readErr = ready.SetReadDeadline(time.Now().Add(5 * time.Second))
		if readErr == nil {
			rawPID, readErr = bufio.NewReader(ready).ReadString('\n')
		}
		started = time.Now()
		return time.NewTimer(timeout)
	}
	err = probeWebRunnerWithTimeout(probe, 100*time.Millisecond, startTimer)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("probe error = %v, want timeout", err)
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("probe timeout took %s, want at most 3s", elapsed)
	}
	if readErr != nil {
		t.Fatalf("read probe child PID: %v", readErr)
	}
	childPID, parseErr := strconv.Atoi(strings.TrimSpace(rawPID))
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
