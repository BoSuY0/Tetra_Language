//go:build linux

package slot

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSlotCleanupTimingFixture(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR for the Btrfs fixture")
	}
	if err := RequireMetadataHeadroom(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(base, "slot-cleanup-")
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, "image")
	probe := filepath.Join(root, "delete-probe")
	run := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
			t.Fatalf("btrfs %v: %v: %s", args, err, out)
		}
	}
	t.Cleanup(func() {
		for _, path := range []string{image, probe} {
			if _, err := os.Lstat(path); err == nil {
				if err := Cleanup(context.Background(), path, []string{".cache", ".tetra_cache"}); err != nil {
					t.Error(err)
					return
				}
			}
		}
		if err := os.Remove(root); err != nil {
			t.Error(err)
		}
	})
	run("subvolume", "create", probe)
	if err := os.WriteFile(filepath.Join(probe, "entry"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, deleteErr := exec.Command("btrfs", "subvolume", "delete", probe).CombinedOutput()
	t.Logf("non-empty subvolume delete: error=%v output=%s", deleteErr, output)
	run("subvolume", "create", image)
	for _, name := range []string{".cache", ".tetra_cache"} {
		run("subvolume", "create", filepath.Join(image, name))
	}
	for i := 0; i < 100; i++ {
		dir := filepath.Join(image, fmt.Sprintf("dir-%03d", i))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for j := 0; j < 100; j++ {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("file-%03d", j)),
				[]byte("fixture"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	run("property", "set", "-ts", image, "ro", "true")
	timings := map[string]time.Duration{}
	started := time.Now()
	err = cleanupMeasured(context.Background(), image, []string{".cache", ".tetra_cache"},
		func(name string, duration time.Duration) { timings[name] = duration })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(image); !os.IsNotExist(err) || len(timings) != 5 {
		t.Fatalf("cleanup did not remove the image: %v phases=%v", err, timings)
	}
	t.Logf("cleanup 10,000 files total=%s phases=%v", time.Since(started), timings)
}
