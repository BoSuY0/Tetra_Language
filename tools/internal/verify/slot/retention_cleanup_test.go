//go:build linux

package slot

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCleanupRetainedInterruptedKeepsManifest(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" || os.Getenv("TETRA_RETAIN_SPACE_CHECK") == "" {
		t.Skip("set the Btrfs fixture directory and metadata check")
	}
	root, err := os.MkdirTemp(base, "interrupted-retain-")
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, "image")
	var identity string
	t.Cleanup(func() {
		if identity != "" {
			if _, err := os.Lstat(image); err == nil {
				if err := CleanupRetained(context.Background(), image, identity, nil); err != nil {
					t.Errorf("clean fixture image: %v", err)
					return
				}
			}
		}
		if err := os.Remove(root); err != nil {
			t.Error(err)
		}
	})
	output, err := exec.Command("btrfs", "subvolume", "create", image).CombinedOutput()
	if err != nil {
		t.Fatalf("create image: %v: %s", err, output)
	}
	identity, err = RetainedIdentity(context.Background(), image)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(image, "scripts/ci"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"first": "first", "second": "second",
		manifestPath: `{"schema":"tetra.verify.slot-manifest.v1","scratch":[]}`,
	} {
		if err := os.WriteFile(filepath.Join(image, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	removed := 0
	err = cleanupRetained(ctx, image, identity, nil, func(path string) error {
		if err := os.RemoveAll(path); err != nil {
			return err
		}
		removed++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || removed != 1 {
		t.Fatalf("partial cleanup: removed=%d error=%v", removed, err)
	}
	manifest, err := ReadManifest(image)
	if err != nil || manifest.Schema != "tetra.verify.slot-manifest.v1" {
		t.Fatalf("identity record lost: %+v, %v", manifest, err)
	}
	err = ValidateRetainedCleanup(context.Background(), image, identity, manifest.Scratch)
	if err != nil {
		t.Fatalf("partial image is no longer identifiable: %v", err)
	}
	if err := CleanupRetained(context.Background(), image, identity, manifest.Scratch); err != nil {
		t.Fatalf("resume cleanup: %v", err)
	}
	if _, err := os.Lstat(image); !os.IsNotExist(err) {
		t.Fatalf("resumed image remains: %v", err)
	}
}

func TestCleanupRetainedReadOnlySubvolumes(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	check := os.Getenv("TETRA_RETAIN_SPACE_CHECK")
	if base == "" || check == "" {
		t.Skip("set the Btrfs fixture directory and metadata check")
	}
	root, err := os.MkdirTemp(base, "cleanup-")
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, "image")
	var identity string
	var scratch []string
	t.Cleanup(func() {
		if identity != "" {
			if _, err := os.Lstat(image); err == nil {
				if err := CleanupRetained(context.Background(), image, identity, scratch); err != nil {
					t.Errorf("cleanup fixture: %v", err)
					return
				}
			}
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	command := func(args ...string) {
		t.Helper()
		if len(args) > 1 && args[0] == "subvolume" && args[1] == "create" {
			if output, err := exec.Command("python3", check).CombinedOutput(); err != nil {
				t.Fatalf("metadata check: %v: %s", err, output)
			}
		}
		if output, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
			t.Fatalf("btrfs %v: %v: %s", args, err, output)
		}
	}
	command("subvolume", "create", image)
	identity, err = RetainedIdentity(context.Background(), image)
	if err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(image, "cache")
	command("subvolume", "create", cache)
	scratch = []string{"cache"}
	module := filepath.Join(cache, "module")
	command("subvolume", "create", module)
	dir := filepath.Join(module, "readonly")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data"), []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(image, "link")); err != nil {
		t.Fatal(err)
	}
	command("property", "set", "-ts", module, "ro", "true")
	command("property", "set", "-ts", cache, "ro", "true")
	command("property", "set", "-ts", image, "ro", "true")
	if err := CleanupRetained(context.Background(), image, identity, scratch); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(image); !os.IsNotExist(err) {
		t.Fatalf("image remains: %v", err)
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "keep" {
		t.Fatalf("outside target changed: %q, %v", got, err)
	}
}

func TestCleanupRetainedDirectory(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "outside")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(work, "link")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(work)
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	if err := CleanupRetainedDirectory(context.Background(), root, work,
		uint64(stat.Dev), stat.Ino+1); err == nil {
		t.Fatal("accepted a changed directory identity")
	}
	if err := CleanupRetainedDirectory(context.Background(), filepath.Join(root, "other"), work,
		uint64(stat.Dev), stat.Ino); err == nil {
		t.Fatal("accepted a different parent")
	}
	if err := os.Chmod(work, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := CleanupRetainedDirectory(context.Background(), root, work,
		uint64(stat.Dev), stat.Ino); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "keep" {
		t.Fatalf("outside target changed: %q, %v", got, err)
	}
}
