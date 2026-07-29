package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestLegacySurfaceRuntimeSmokeCannotProduceSurface2Evidence(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	code := runSurfaceRuntimeSmoke([]string{
		"--mode", "headless-morph",
		"--report", "runtime.json",
		"--morph-rendered-beauty-report", "beauty.json",
	}, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 {
		t.Fatalf("legacy runtime smoke result code=%d stdout=%q", code, stdout.String())
	}
	for _, required := range []string{"removed", "Surface 2", "tetra surface"} {
		if !strings.Contains(stderr.String(), required) {
			t.Fatalf("legacy runtime smoke diagnostic %q lacks %q", stderr.String(), required)
		}
	}
}

func TestLegacySurfaceRuntimeSmokeHelpDoesNotAdvertiseEvidenceFlags(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	if code := runSurfaceRuntimeSmoke([]string{"--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("help code=%d stderr=%q", code, stderr.String())
	}
	if strings.Contains(stderr.String(), "--report") || strings.Contains(stderr.String(), "morph-rendered-beauty") {
		t.Fatalf("removed evidence flags remain in help: %q", stderr.String())
	}
}
