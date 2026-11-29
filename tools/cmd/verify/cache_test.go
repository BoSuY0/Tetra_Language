package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGoCacheSharedAcrossSlots(t *testing.T) {
	root := t.TempDir()
	value := func(env []string, key string) string {
		for _, entry := range env {
			if name, v, ok := strings.Cut(entry, "="); ok && name == key {
				return v
			}
		}
		return ""
	}
	a, b := jobEnvironment(root, 1), jobEnvironment(root, 2)
	got, want := value(a, "GOCACHE"), filepath.Join(root, ".cache/verify/gocache/1")
	if got != want || value(b, "GOCACHE") != want {
		t.Fatalf("Go cache differs across slots: %q, %q", got, value(b, "GOCACHE"))
	}
	if value(a, "GOTMPDIR") == "" || value(a, "GOTMPDIR") == value(b, "GOTMPDIR") {
		t.Fatal("Go temporary directories are not per slot")
	}
}
