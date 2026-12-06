package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/internal/evidencestop"
)

func TestBuildCommandSupervisorRestartsTreeAndReusesSlots(t *testing.T) {
	root, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(root, "examples", "actors", "supervision", "restart_tree.tetra")
	output := filepath.Join(t.TempDir(), "supervisor")
	var build bytes.Buffer
	if status := runCLI([]string{
		"build", "--target=linux-x64", "--allocator=global", "--actor-workers=2", "--actor-limit=4",
		"-O2", "-o", output, input,
	}, &build, &build); status != 0 {
		t.Fatalf("build returned %d: %s", status, &build)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var diagnostics bytes.Buffer
	err = evidencestop.RunRetryLaunch(func() *exec.Cmd {
		child := exec.CommandContext(ctx, output)
		child.Stdout, child.Stderr = &diagnostics, &diagnostics
		return child
	})
	if err != nil {
		t.Fatalf("supervised actor run: %v: %s", err, &diagnostics)
	}
}
