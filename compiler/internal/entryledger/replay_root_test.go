package entryledger

import (
	"path/filepath"
	"testing"
)

func TestReplayImageRootOverride(t *testing.T) {
	start := t.TempDir()
	previous := findImageRoot(start)
	root := filepath.Join(start, "virtual-image")
	restore, err := OverrideReplayImageRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findImageRoot(start); got != root {
		t.Fatalf("replay image root = %q, want %q", got, root)
	}
	restore()
	if got := findImageRoot(start); got != previous {
		t.Fatalf("image root after restore = %q, want %q", got, previous)
	}
	for _, invalid := range []string{"", "/", "relative", "/outside/../changed"} {
		if restore, err := OverrideReplayImageRoot(invalid); err == nil {
			restore()
			t.Errorf("accepted invalid replay image root %q", invalid)
		}
	}
}
