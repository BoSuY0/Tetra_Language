// Package surfacebundle locates the separately installed Surface sources and objects.
package surfacebundle

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"tetra_language/compiler/internal/entryledger/capture"
)

const maxAssetBytes = 16 << 20

// RootFrom finds the in-tree package beside a source root or compiler. It
// stops at the first matching directory so mixed package revisions cannot load.
func RootFrom(path string) string {
	if path == "" {
		return ""
	}
	for dir := filepath.Clean(path); ; dir = filepath.Dir(dir) {
		root := filepath.Join(dir, "packages", "tetra-surface")
		manifest := filepath.Join(root, "Capsule.t4")
		info, err := os.Stat(manifest)
		capture.Lookup(manifest, err)
		if err == nil && info.Mode().IsRegular() {
			return root
		}
		if filepath.Dir(dir) == dir {
			return ""
		}
	}
}

func installedRoot() string {
	exe, _ := os.Executable()
	if exe != "" {
		dir := filepath.Dir(exe)
		for _, candidate := range []string{dir, filepath.Join(dir, "..", "share", "tetra")} {
			if root := RootFrom(candidate); root != "" {
				return root
			}
		}
	}
	cwd, _ := os.Getwd()
	if root := RootFrom(cwd); root != "" {
		return root
	}
	// Go tests and development binaries may run from a temporary directory.
	_, src, _, ok := runtime.Caller(0)
	if ok && filepath.IsAbs(src) {
		return RootFrom(filepath.Dir(src))
	}
	return ""
}

// Read checks the bytes it returns. Package files never acquire native-link
// authority from a directory name or from a manifest supplied by that directory.
func Read(name, digest string) ([]byte, error) {
	if !fs.ValidPath(name) || strings.ContainsRune(name, '\\') {
		return nil, fmt.Errorf("invalid tetra-surface asset path %q", name)
	}
	root := installedRoot()
	if root == "" {
		return nil, fmt.Errorf("tetra-surface package is not installed (need %s)", name)
	}
	path := filepath.Join(root, filepath.FromSlash(name))
	file, err := os.Open(path)
	if err != nil {
		capture.Read(path, nil, err)
		return nil, fmt.Errorf("read tetra-surface asset %q: %w", name, err)
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("tetra-surface asset %q is not a regular file", name)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxAssetBytes+1))
	capture.Read(path, data, err)
	if err != nil {
		return nil, fmt.Errorf("read tetra-surface asset %q: %w", name, err)
	}
	if len(data) > maxAssetBytes || fmt.Sprintf("%x", sha256.Sum256(data)) != digest {
		return nil, fmt.Errorf("tetra-surface asset %q SHA-256 mismatch", name)
	}
	return data, nil
}

func OwnsModule(name string) bool {
	switch name {
	case "lib.surface.canvas", "lib.core.accessibility", "lib.core.component", "lib.core.draw",
		"lib.core.i18n", "lib.core.scene", "lib.core.style", "lib.core.text":
		return true
	}
	modules := [...]string{"lib.core.surface", "lib.core.block", "lib.core.morph", "lib.core.widgets"}
	for _, module := range modules {
		if name == module || strings.HasPrefix(name, module+".") ||
			module == "lib.core.surface" && strings.HasPrefix(name, module+"_") {
			return true
		}
	}
	return false
}
