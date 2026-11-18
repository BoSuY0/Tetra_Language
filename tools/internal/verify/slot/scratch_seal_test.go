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

func TestScratchFixturePreservesSealedInputs(t *testing.T) {
	root, base := taskFixtureBase(t)
	fixture, err := os.MkdirTemp(base, "scratch-seal-")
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
	image := filepath.Join(fixture, "image")
	if err := btrfs(context.Background(), "subvolume", "create", image); err != nil {
		t.Fatal(err)
	}
	scratch := []string{"compiler/.cache", "reports/surface-ui-production-audit"}
	for _, name := range scratch {
		path := filepath.Join(image, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := btrfs(context.Background(), "subvolume", "create", path); err != nil {
			t.Fatal(err)
		}
	}
	input := filepath.Join(image, "input")
	if err := os.WriteFile(input, []byte("sealed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := btrfs(context.Background(), "property", "set", "-ts", image, "ro", "true"); err != nil {
		t.Fatal(err)
	}
	before, err := Hash(context.Background(), image, scratch)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(input, os.O_WRONLY|os.O_APPEND, 0)
	if file != nil {
		_ = file.Close()
	}
	if !errors.Is(err, syscall.EROFS) {
		t.Fatalf("sealed input writable: %v", err)
	}
	for _, name := range scratch {
		if err := os.WriteFile(filepath.Join(image, name, "output"),
			[]byte("result"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	after, err := Hash(context.Background(), image, scratch)
	if err != nil || before != after {
		t.Fatalf("scratch changed identity: before=%s after=%s error=%v", before, after, err)
	}
}
