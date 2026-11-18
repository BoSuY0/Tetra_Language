package slot

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEmptyKeepsSiblingAndSymlinkTarget(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run("serial_"+mode, func(t *testing.T) {
			t.Setenv("TETRA_VERIFY_SERIAL_CLEANUP", mode)
			testEmpty(t)
		})
	}
}

func testEmpty(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	slot := filepath.Join(root, "slot")
	if err := os.Mkdir(slot, 0o700); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 32; n++ {
		dir := filepath.Join(slot, fmt.Sprintf("directory-%02d", n))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "file"), []byte("input"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sibling := filepath.Join(root, "sibling")
	if err := os.WriteFile(sibling, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sibling, filepath.Join(slot, "link")); err != nil {
		t.Fatal(err)
	}
	if err := empty(slot); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(slot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("slot was not emptied: %v, %v", entries, err)
	}
	if data, err := os.ReadFile(sibling); err != nil || string(data) != "keep" {
		t.Fatalf("sibling changed: %q, %v", data, err)
	}
}
