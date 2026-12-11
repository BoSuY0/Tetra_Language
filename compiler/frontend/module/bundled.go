package module

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"strings"

	"tetra_language/compiler/frontend/formats"
	"tetra_language/compiler/frontend/syntax"
)

// LoadBundled resolves exactly one compiler-supplied module and its fragments.
// The virtual root is used for positions only. No disk lookup is performed.
func LoadBundled(
	files fs.FS, root, name string,
) (*frontend.FileAST, error) {
	parse := func(rel string) (*frontend.FileAST, error) {
		data, err := fs.ReadFile(files, rel)
		if err != nil {
			return nil, err
		}
		return parseModuleSource(filepath.Join(root, rel), data)
	}
	for _, candidate := range formats.ModuleCandidateRelPaths(name) {
		rel := strings.TrimPrefix(filepath.ToSlash(candidate), "lib/")
		f, err := parse(rel)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if f.Module != name {
			return nil, fmt.Errorf("bundled module %q declares %q", name, f.Module)
		}
		ext := path.Ext(rel)
		pattern := strings.TrimSuffix(rel, ext) + ".parts/*" + ext
		parts, err := fs.Glob(files, pattern)
		if err != nil {
			return nil, err
		}
		return joinFragments(f, parts, parse)
	}
	return nil, fmt.Errorf("missing bundled module %q", name)
}
