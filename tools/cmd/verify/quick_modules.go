package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	verifyfull "tetra_language/tools/internal/verify/full"
)

type quickModuleScope struct {
	module string
	inputs map[string][]string
}

var quickModuleScopes = map[string]quickModuleScope{
	"./compiler/actorwire": {
		module: "compiler",
		inputs: map[string][]string{
			"tetra_language/compiler/actorwire": {
				"encoding/binary", "errors", "fmt", "hash/fnv", "reflect", "testing",
			},
		},
	},
	"./tools/internal/reportdecode": {
		module: "tools",
		inputs: map[string][]string{
			"tetra_language/tools/internal/reportdecode": {
				"bytes", "fmt", "strings", "testing",
				"tetra_language/internal/strictjson", "tetra_language/internal/toon",
			},
			"tetra_language/internal/strictjson": {
				"bytes", "encoding/json", "errors", "fmt", "io", "math", "os", "sort",
				"strconv", "strings", "unicode/utf16", "unicode/utf8",
			},
			"tetra_language/internal/toon": {
				"bytes", "encoding", "encoding/json", "errors", "fmt", "io", "math",
				"math/big", "reflect", "regexp", "sort", "strconv", "strings",
				"tetra_language/internal/strictjson", "unicode/utf16", "unicode/utf8",
			},
		},
	},
}

func (s quickModuleScope) verify(root string, pkg quickPackage, listed map[string]quickGoPackage,
	tree map[string]verifyfull.TreeEntry,
) error {
	if pkg.moduleDir != s.module {
		return fmt.Errorf("package %s is not in the pinned %s module", pkg.importPath, s.module)
	}
	inputs := slices.Sorted(maps.Keys(pkg.imports))
	if !pkg.imports[pkg.importPath] {
		inputs = append(inputs, pkg.importPath)
	}
	for _, name := range inputs {
		row := listed[name]
		if row.Standard {
			continue
		}
		imports, ok := s.inputs[name]
		if !ok || row.Module == nil || !row.Module.Main || row.Module.Replace != nil {
			return fmt.Errorf("Go dependency %s is outside the reviewed advisory inputs", name)
		}
		module, dir := ".", strings.TrimPrefix(name, "tetra_language/")
		moduleName := "tetra_language"
		lists := [][]string{row.Imports}
		files := [][]string{row.GoFiles}
		if name == pkg.importPath {
			module, moduleName = s.module, moduleName+"/"+s.module
			lists = append(lists, row.TestImports, row.XTestImports)
			files = append(files, row.TestGoFiles, row.XTestGoFiles)
		}
		if row.Module.Path != moduleName || row.Module.Dir != filepath.Join(root, module) ||
			row.Dir != filepath.Join(root, dir) || len(row.GoFiles) == 0 ||
			len(row.EmbedFiles)+len(row.TestEmbedFiles)+len(row.XTestEmbedFiles) != 0 ||
			len(row.CgoFiles)+len(row.CFiles)+len(row.CXXFiles)+len(row.MFiles)+
				len(row.HFiles)+len(row.FFiles)+len(row.SFiles)+len(row.SysoFiles)+
				len(row.SwigFiles)+len(row.SwigCXXFiles) != 0 {
			return fmt.Errorf("Go package %s has unreviewed source or fixture inputs", name)
		}
		for _, list := range lists {
			for _, dep := range list {
				if !slices.Contains(imports, dep) {
					return fmt.Errorf("Go package %s has unreviewed import %s", name, dep)
				}
			}
		}
		for _, list := range files {
			for _, file := range list {
				if !filepath.IsLocal(file) || tree[filepath.Join(dir, file)].Mode != "100644" {
					return fmt.Errorf("Go package %s contains untracked or nonregular source", name)
				}
			}
		}
	}
	return nil
}
