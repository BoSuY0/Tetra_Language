//go:build linux

package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixtureToolchainArchive(t *testing.T, module string, files map[string]string) string {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for path, content := range files {
		header := &zip.FileHeader{Name: fullToolchainPrefix + path}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(path, "bin/") {
			mode = 0o755
		}
		header.SetMode(mode)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(module, fullToolchainArchive)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data.Bytes())
	return hex.EncodeToString(digest[:])
}

func TestVerifyFullToolchainArchive(t *testing.T) {
	for _, tc := range []struct {
		name, change string
		wantErr      bool
	}{
		{"valid", "", false},
		{"changed binary", "binary", true},
		{"extra file", "extra", true},
		{"extra directory", "directory", true},
		{"wrong binary mode", "mode", true},
		{"unreadable file", "unreadable", true},
		{"changed copied module", "module", true},
		{"missing copied module", "missing", true},
		{"wrong archive digest", "digest", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			module := t.TempDir()
			root := filepath.Join(module, "toolchain")
			files := map[string]string{"bin/go": "go", "src/_go.mod": "module"}
			for path, content := range files {
				target := filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					t.Fatal(err)
				}
				mode := os.FileMode(0o644)
				if strings.HasPrefix(path, "bin/") {
					mode = 0o755
				}
				if err := os.WriteFile(target, []byte(content), mode); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(root, "src/go.mod"), []byte("module"), 0o644); err != nil {
				t.Fatal(err)
			}
			digest := fixtureToolchainArchive(t, module, files)
			switch tc.change {
			case "binary":
				if err := os.WriteFile(filepath.Join(root, "bin/go"), []byte("bad"), 0o755); err != nil {
					t.Fatal(err)
				}
			case "extra":
				if err := os.WriteFile(filepath.Join(root, "extra"), []byte("extra"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "mode":
				if err := os.Chmod(filepath.Join(root, "bin/go"), 0o700); err != nil {
					t.Fatal(err)
				}
			case "unreadable":
				if err := os.Chmod(filepath.Join(root, "src/_go.mod"), 0o200); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(filepath.Join(root, "extra-dir"), 0o755); err != nil {
					t.Fatal(err)
				}
			case "missing":
				if err := os.Remove(filepath.Join(root, "src/go.mod")); err != nil {
					t.Fatal(err)
				}
			case "module":
				if err := os.WriteFile(filepath.Join(root, "src/go.mod"), []byte("change"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "digest":
				digest = strings.Repeat("0", 64)
			}
			err := verifyFullToolchain(context.Background(), root,
				filepath.Join(module, fullToolchainArchive), digest)
			if (err != nil) != tc.wantErr {
				t.Fatalf("toolchain verification: %v", err)
			}
		})
	}
}

func TestVerifyFullRealToolchainArchive(t *testing.T) {
	root := os.Getenv("TETRA_FULL_REAL_TOOLCHAIN")
	module := os.Getenv("TETRA_FULL_REAL_MODULE_CACHE")
	if root == "" || module == "" {
		t.Skip("set the real toolchain and module cache paths for this opt-in check")
	}
	start := time.Now()
	err := verifyFullToolchain(context.Background(), root,
		filepath.Join(module, fullToolchainArchive), fullToolchainArchiveSHA256)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("verified pinned real toolchain in %.3f seconds", time.Since(start).Seconds())
}
