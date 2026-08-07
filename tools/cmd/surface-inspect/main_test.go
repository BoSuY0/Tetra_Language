package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLegacySurfaceInspectRejectsReportReconstruction(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := runSurfaceInspect([]string{"--report", "legacy.json", "--out", "snapshot.json"}, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("legacy surface-inspect exit code = %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Fatalf("legacy surface-inspect wrote stdout: %q", stdout.String())
	}
	diagnostic := stderr.String()
	if !strings.Contains(diagnostic, "removed") ||
		!strings.Contains(diagnostic, "tetra surface inspect") ||
		!strings.Contains(diagnostic, "--frame-packet") ||
		!strings.Contains(diagnostic, "--host-packet") {
		t.Fatalf("legacy surface-inspect diagnostic = %q", diagnostic)
	}
}

func TestLegacySurfaceInspectHelpDoesNotClaimReportSupport(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := runSurfaceInspect([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("help exit code = %d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "--report") {
		t.Fatalf("legacy report option remained in help: %q", stderr.String())
	}
}
