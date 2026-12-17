//go:build linux

package trust

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSystemInputsBindExternalLocaleFile(t *testing.T) {
	tree := t.TempDir()
	file := filepath.Join(t.TempDir(), "locale.alias")
	if err := os.Symlink(file, filepath.Join(tree, "locale.alias")); err != nil {
		t.Fatal(err)
	}
	digest := func(value string) []byte {
		t.Helper()
		if err := os.WriteFile(file, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
		sum, err := digestTree(t.Context(), tree, "system", nil)
		if err != nil {
			t.Fatal(err)
		}
		return sum
	}
	if bytes.Equal(digest("one"), digest("two")) {
		t.Fatal("changed locale data kept its fingerprint")
	}
	if _, err := digestTree(t.Context(), tree, "slot", nil); !errors.Is(err, errCacheUnavailable) {
		t.Fatalf("slot accepted external data: %v", err)
	}
}

func TestSystemInputsBindExternalDirAndDanglingLocaleLinks(t *testing.T) {
	tree := t.TempDir()
	extDir := t.TempDir()
	payload := filepath.Join(extDir, "messages.mo")
	if err := os.WriteFile(payload, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(extDir, filepath.Join(tree, "langpack")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(extDir, "missing.mo"),
		filepath.Join(tree, "dangling.mo")); err != nil {
		t.Fatal(err)
	}
	first, err := digestTree(t.Context(), tree, "system", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(payload, []byte("v2"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := digestTree(t.Context(), tree, "system", nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(first, second) {
		t.Fatal("changed external locale directory kept its fingerprint")
	}
	if _, err := digestTree(t.Context(), tree, "slot", nil); !errors.Is(err, errCacheUnavailable) {
		t.Fatalf("slot accepted external/dangling symlinks: %v", err)
	}
}

func TestSystemInputsBindLibrariesAndRejectLoaderOverrides(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("[core]\n\tbare = false\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=/usr/bin:/bin", "HOME=" + root, "GIT_CONFIG_NOSYSTEM=1"}
	tools := []string{"/usr/bin/true", "/usr/bin/git"}
	first, err := systemInputs(context.Background(), root, env, tools, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := systemInputs(context.Background(), root, env, tools, nil)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("stable system inputs differ: %v", err)
	}
	_, err = systemInputs(context.Background(), root, append(env, "LD_PRELOAD=untrusted"), tools, nil)
	if !errors.Is(err, errCacheUnavailable) {
		t.Fatalf("loader override was accepted: %v", err)
	}
}
