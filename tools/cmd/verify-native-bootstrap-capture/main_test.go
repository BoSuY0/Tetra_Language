package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsLeaseAlias(t *testing.T) {
	root := filepath.Join("testdata", "negative")
	var stdout, stderr bytes.Buffer
	err := run([]string{
		"--source-lock", filepath.Join(root, "source-lock.json"),
		"--intel", filepath.Join(root, "capture-intel.json"),
		"--amd", filepath.Join(root, "capture-amd-lease-alias.json"),
		"--out", filepath.Join(t.TempDir(), "report.json"),
	}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "LEASE_ALIAS") {
		t.Fatalf("error = %v", err)
	}
}
