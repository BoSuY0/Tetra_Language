package lib

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreCacheConcurrentPublication(t *testing.T) {
	cache := t.TempDir()
	type result struct {
		root string
		err  error
	}
	const workers = 4
	results := make(chan result, workers)
	for i := 0; i < workers; i++ {
		go func() {
			root, err := coreRoot(cache)
			results <- result{root, err}
		}()
	}
	var root string
	for i := 0; i < workers; i++ {
		r := <-results
		if r.err != nil {
			t.Error(r.err)
			continue
		}
		if root != "" && r.root != root {
			t.Errorf("published different library roots: %s and %s", root, r.root)
		}
		root = r.root
	}
	if _, err := coreRoot(cache); err != nil {
		t.Fatalf("published cache is incomplete: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(root))
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected only the published core tree: %v, %v", entries, err)
	}
}

func TestCoreCacheRejectsChangedSources(t *testing.T) {
	cache := t.TempDir()
	root, err := coreRoot(cache)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, CoreMathPath), []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := coreRoot(cache); err == nil || !strings.Contains(err.Error(), "remove "+root) {
		t.Fatalf("expected a cache repair error, got %v", err)
	}
}

func TestCoreCacheIncludesLinuxSystemLibrary(t *testing.T) {
	cache := t.TempDir()
	root, err := coreRoot(cache)
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "lib/sys/linux.t4")
	data, err := os.ReadFile(source)
	if err != nil || !strings.Contains(string(data), "module lib.sys.linux") {
		t.Fatalf("missing embedded Linux library: %v", err)
	}
	if err := os.WriteFile(source, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := coreRoot(cache); err == nil {
		t.Fatal("accepted a changed Linux library in the cache")
	}
}
