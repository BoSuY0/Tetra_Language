package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPinnedStaticTextGeneratorRejectsTamperedSourceArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), harfBuzzArchive)
	if err := os.WriteFile(path, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := verifyFileHash(path, harfBuzzSHA256)
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("tampered archive error = %v", err)
	}
}

func TestPinnedStaticTextGeneratorAcceptsExactHash(t *testing.T) {
	raw := []byte("pinned fixture")
	path := filepath.Join(t.TempDir(), "source.tar.xz")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(raw))
	if err := verifyFileHash(path, want); err != nil {
		t.Fatalf("exact source hash: %v", err)
	}
}

func TestPinnedStaticTextGeneratorRejectsToolVersionMismatch(t *testing.T) {
	err := verifyToolVersion("go", "impossible tool version")
	if err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("tool version mismatch error = %v", err)
	}
}

func TestPinnedStaticTextGeneratorPinsDependencyVersions(t *testing.T) {
	if harfBuzzArchive != "harfbuzz-14.2.0.tar.xz" ||
		freeTypeArchive != "freetype-2.14.3.tar.xz" ||
		len(harfBuzzSHA256) != 64 || len(freeTypeSHA256) != 64 {
		t.Fatalf("dependency pins = %q/%q", harfBuzzArchive, freeTypeArchive)
	}
}
