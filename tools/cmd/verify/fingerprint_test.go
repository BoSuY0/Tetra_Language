package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/mod/modfile"
)

type fingerprintModule struct{ name, dir string }
type fingerprintPackage struct {
	path   string
	module fingerprintModule
	dir    string
}

func TestVerifyFingerprintCoversLocalImportClosure(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the verifier source")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(source), "../../.."))
	script, err := os.ReadFile(filepath.Join(root, "scripts/ci/verify"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(script)
	_, block, ok := strings.Cut(text, "# fingerprint-source-paths: begin\n")
	if !ok {
		t.Fatal("fingerprint source list is missing")
	}
	block, _, ok = strings.Cut(block, "# fingerprint-source-paths: end")
	if !ok || !strings.Contains(text, `git ls-files -z --cached --others -- `+
		`"${fingerprint_sources[@]}"`) {
		t.Fatal("fingerprint does not use the declared source list")
	}
	block = strings.TrimSpace(block)
	block, ok = strings.CutPrefix(block, "fingerprint_sources=(")
	if !ok {
		t.Fatal("invalid fingerprint source list")
	}
	block, ok = strings.CutSuffix(strings.TrimSpace(block), ")")
	if !ok {
		t.Fatal("invalid fingerprint source list")
	}
	sources := strings.Fields(block)
	covered := func(name string) bool {
		name = filepath.ToSlash(name)
		for _, source := range sources {
			if name == source || strings.HasPrefix(name, source+"/") {
				return true
			}
		}
		return false
	}
	workData, err := os.ReadFile(filepath.Join(root, "go.work"))
	if err != nil {
		t.Fatal(err)
	}
	work, err := modfile.ParseWork("go.work", workData, nil)
	if err != nil {
		t.Fatal(err)
	}
	var modules []fingerprintModule
	addReplacements := func(base string, replacements []*modfile.Replace) {
		for _, replacement := range replacements {
			replacementPath := replacement.New.Path
			if replacement.New.Version != "" ||
				(!filepath.IsAbs(replacementPath) && !strings.HasPrefix(replacementPath, ".")) {
				continue
			}
			dir := replacementPath
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(base, dir)
			}
			modules = append(modules, fingerprintModule{replacement.Old.Path, filepath.Clean(dir)})
		}
	}
	for _, use := range work.Use {
		dir := filepath.Clean(filepath.Join(root, use.Path))
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		module, err := modfile.Parse(filepath.Join(dir, "go.mod"), data, nil)
		if err != nil || module.Module == nil {
			t.Fatalf("invalid workspace module %s: %v", dir, err)
		}
		modules = append(modules, fingerprintModule{module.Module.Mod.Path, dir})
		addReplacements(dir, module.Replace)
	}
	addReplacements(root, work.Replace)
	sort.Slice(modules, func(i, j int) bool { return len(modules[i].name) > len(modules[j].name) })
	localDirs := func(path string) []fingerprintPackage {
		var matches []fingerprintPackage
		longest := 0
		seenDirs := map[string]bool{}
		for _, module := range modules {
			if longest != 0 && len(module.name) < longest {
				break
			}
			dir := module.dir
			if path != module.name {
				rest, ok := strings.CutPrefix(path, module.name+"/")
				if !ok {
					continue
				}
				dir = filepath.Join(dir, filepath.FromSlash(rest))
			}
			longest = len(module.name)
			if !seenDirs[dir] {
				matches = append(matches, fingerprintPackage{path, module, dir})
				seenDirs[dir] = true
			}
		}
		return matches
	}
	pending := localDirs("tetra_language/tools/cmd/verify")
	if len(pending) == 0 {
		t.Fatal("verifier package is absent from the workspace")
	}
	seen := map[string]bool{}
	for len(pending) != 0 {
		pkg := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		key := pkg.path + "\x00" + pkg.dir
		if seen[key] {
			continue
		}
		seen[key] = true
		rel, err := filepath.Rel(root, pkg.dir)
		if err != nil || !covered(rel) {
			t.Errorf("local package %s at %s is missing from the fingerprint", pkg.path, pkg.dir)
		}
		moduleRel, err := filepath.Rel(root, filepath.Join(pkg.module.dir, "go.mod"))
		if err != nil || !covered(moduleRel) {
			t.Errorf("module file for %s is missing from the fingerprint", pkg.path)
		}
		entries, err := os.ReadDir(pkg.dir)
		if err != nil {
			t.Fatalf("read local package %s: %v", pkg.path, err)
		}
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(pkg.dir, name), nil,
				parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse imports in %s: %v", name, err)
			}
			for _, spec := range file.Imports {
				importPath, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				pending = append(pending, localDirs(importPath)...)
			}
		}
	}
	if len(seen) == 0 || !covered("go.work") {
		t.Fatal("fingerprint did not cover the workspace")
	}
}
