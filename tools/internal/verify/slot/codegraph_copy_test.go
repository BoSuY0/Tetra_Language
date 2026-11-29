package slot

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCodeGraphCopyIsBoundAndIsolated(t *testing.T) {
	root, base := taskFixtureBase(t)
	fixture, err := os.MkdirTemp(base, "codegraph-copy-")
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(root, fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		remove := filepath.Join(root, ".cache/smart-tests-20261108/impl/orchestrator",
			"remove-task-image.sh")
		cmd := exec.Command("bash", remove, rel)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(output), "GONE ") {
			t.Errorf("remove task fixture: %v: %s", err, output)
		}
	})
	ctx := context.Background()
	image := filepath.Join(fixture, "image")
	if err := btrfs(ctx, "subvolume", "create", image); err != nil {
		t.Fatal(err)
	}
	if err := btrfs(ctx, "subvolume", "create", filepath.Join(image, ".cache")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(image, ".codegraph"), 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(image, ".codegraph", "codegraph.db")
	if err := os.WriteFile(source, []byte("captured"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := PrepareCodeGraphCopy(ctx, image); err == nil {
		t.Fatal("unsealed image accepted")
	}
	if err := btrfs(ctx, "property", "set", "-ts", image, "ro", "true"); err != nil {
		t.Fatal(err)
	}
	first, digest, err := PrepareCodeGraphCopy(ctx, image)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(first, "codegraph.db"), []byte("changed"),
		0o600); err != nil {
		t.Fatal(err)
	}
	second, secondDigest, err := PrepareCodeGraphCopy(ctx, image)
	if err != nil || second == first || secondDigest != digest {
		t.Fatalf("new copy: %s, digest=%s, error=%v", second, secondDigest, err)
	}
	data, err := os.ReadFile(filepath.Join(second, "codegraph.db"))
	if err != nil || string(data) != "captured" {
		t.Fatalf("copy inherited earlier writes: %q, %v", data, err)
	}
	file, err := os.OpenFile(source, os.O_WRONLY|os.O_APPEND, 0)
	if file != nil {
		_ = file.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatalf("captured index was writable: %v", err)
	}
}
