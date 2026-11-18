//go:build linux && amd64

package evidence

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// hasCreatedDirectory applies only to ancestors proven by successful mkdir calls.
func hasCreatedDirectory(path string, dirs map[string]bool) bool {
	for filepath.IsAbs(path) {
		parent := filepath.Dir(path)
		if parent == path {
			return false
		}
		if dirs[parent] {
			return true
		}
		path = parent
	}
	return false
}

// The roots themselves are process scratch; their pre-existing children are not.
func traceScratchRoots() map[string]bool {
	roots := make(map[string]bool)
	for _, path := range []string{os.TempDir(), os.Getenv("GOTMPDIR")} {
		if !filepath.IsAbs(path) {
			continue
		}
		path = strings.TrimRight(path, "/")
		if path == "" {
			path = "/"
		}
		if filepath.Clean(path) != path {
			continue
		}
		roots[path] = true
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			roots[resolved] = true
		}
	}
	return roots
}

// A root symlink selects which pre-existing entries a test can read.
func scratchRootSymlink(item PathObservation, roots map[string]bool) bool {
	if !roots[item.Path] || item.Operation != "lookup" {
		return false
	}
	info, err := os.Lstat(item.Path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

func scratchRootObservation(item PathObservation, roots map[string]bool) bool {
	if !roots[item.Path] {
		return false
	}
	switch item.Operation {
	case "lookup", "listing":
		return true
	case "open":
		if item.Errno == int(syscall.ENOENT) || item.Errno == int(syscall.ENOTDIR) {
			return true
		}
		info, err := os.Stat(item.Path)
		return err == nil && info.IsDir()
	default:
		return false
	}
}
