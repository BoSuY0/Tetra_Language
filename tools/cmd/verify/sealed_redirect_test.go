package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestVerifyRedirectDoesNotUnsealSource(t *testing.T) {
	root := os.Getenv("TETRA_VERIFY_IMAGE_ROOT")
	if root == "" {
		t.Skip("requires a verify image")
	}
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		t.Fatal("verify image path is not canonical")
	}
	out, err := exec.Command("btrfs", "property", "get", "-ts", root, "ro").Output()
	if err != nil || strings.TrimSpace(string(out)) != "ro=true" {
		t.Fatal("verify image is not read-only")
	}
	path := filepath.Join(root, "compiler", "internal", "cache", ".verify-write-probe")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if file != nil {
		_ = file.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatalf("sealed source write = %v, want EROFS", err)
	}
}
