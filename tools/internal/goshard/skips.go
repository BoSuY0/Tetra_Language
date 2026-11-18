package goshard

import (
	"fmt"
	"path/filepath"
	"strings"

	"tetra_language/tools/internal/verify/skips"
)

func inventorySkipApprover(root string, entries []skips.Entry, packages []goPackage) (
	func(string, string, string, []string) string, error,
) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	paths := make(map[string]string, len(packages))
	for _, pkg := range packages {
		dir, err := filepath.EvalSymlinks(pkg.Dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("skip inventory package is outside the repository: %s", pkg.ImportPath)
		}
		paths[pkg.ImportPath] = "./" + filepath.ToSlash(rel)
	}
	return func(pkg, test, message string, env []string) string {
		path, ok := paths[pkg]
		if !ok {
			return ""
		}
		return skips.Approve(entries, path, test, message, env, skips.CurrentHost())
	}, nil
}
