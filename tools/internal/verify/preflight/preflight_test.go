package preflight

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSpaceFailuresNameFix(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, path string
		minimum    uint64
	}{
		{"low space", root, ^uint64(0)},
		{"unavailable path", filepath.Join(root, "missing"), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			message := spaceFailure(tc.path, tc.minimum, "free space")
			if !strings.Contains(message, "free space") {
				t.Fatalf("failure did not name its fix: %q", message)
			}
		})
	}
}
