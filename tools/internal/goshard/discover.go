package goshard

import (
	"context"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"tetra_language/internal/strictjson"
)

// DiscoveredPackage is a conservative source-level inventory. It includes any
// top-level Test, Fuzz or Example function, even if Go would not run it.
// Such extra names force a fresh run instead of making an omission unsafe.
type DiscoveredPackage struct {
	ImportPath string
	Tests      []string
}

// developmentNames inventories the tests that Go registers from the active
// files returned by go list. Proof discovery below is deliberately broader.
func developmentNames(pkg goPackage) ([]string, error) {
	names := []string{}
	seen := map[string]bool{}
	add := func(name string) error {
		if seen[name] {
			return fmt.Errorf("duplicate test %s in %s", name, pkg.ImportPath)
		}
		seen[name] = true
		names = append(names, name)
		return nil
	}
	files := append(append([]string{}, pkg.TestGoFiles...), pkg.XTestGoFiles...)
	fset := token.NewFileSet()
	for _, name := range files {
		file, err := parser.ParseFile(fset, filepath.Join(pkg.Dir, name), nil,
			parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			name := fn.Name.Name
			if name == "TestMain" && !ordinaryTestMain(fn) {
				continue
			}
			runnable := func(prefix string) bool {
				suffix, ok := strings.CutPrefix(name, prefix)
				first, _ := utf8.DecodeRuneInString(suffix)
				return ok && !unicode.IsLower(first)
			}
			if runnable("Test") || runnable("Fuzz") {
				if err := add(name); err != nil {
					return nil, err
				}
			}
		}
		for _, example := range doc.Examples(file) {
			if example.Output != "" || example.EmptyOutput {
				if err := add("Example" + example.Name); err != nil {
					return nil, err
				}
			}
		}
	}
	sort.Strings(names)
	return names, nil
}

// TestMain(*testing.T) is a test; TestMain(*testing.M) is the package entry point.
func ordinaryTestMain(fn *ast.FuncDecl) bool {
	params := fn.Type.Params.List
	if len(params) != 1 {
		return false
	}
	ptr, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	switch target := ptr.X.(type) {
	case *ast.SelectorExpr:
		return target.Sel.Name == "T"
	case *ast.Ident:
		return target.Name == "T"
	default:
		return false
	}
}

// AuditEnvironmentChanged reports package-specific settings that a plain Go
// test audit would not reproduce. Those packages must be run fresh.
func AuditEnvironmentChanged(root, config, importPath string) (bool, error) {
	if importPath == "tetra_language/compiler/tests/memory" {
		return true, nil
	}
	if config == "" {
		return false, nil
	}
	if filepath.IsAbs(config) || filepath.Clean(config) != config || config == ".." ||
		strings.HasPrefix(config, ".."+string(filepath.Separator)) {
		return false, fmt.Errorf("shard configuration is outside the image")
	}
	path, err := filepath.EvalSymlinks(filepath.Join(root, config))
	if err != nil {
		return false, err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false, fmt.Errorf("shard configuration is outside the image")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	var cfg configFile
	if err := strictjson.DecodeExtensible(data, &cfg, strictjson.UnlimitedLimits()); err != nil ||
		cfg.Schema != configSchema {
		return false, fmt.Errorf("invalid shard configuration")
	}
	item := cfg.Packages[importPath]
	return item.MemorySoaks || len(item.Env) != 0, nil
}

// Discover uses the executor's go list and reads only selected test sources in
// the sealed root. Unlike go test -list, it does not build a test binary.
func Discover(ctx context.Context, opts Options, patterns []string) ([]DiscoveredPackage, error) {
	if !filepath.IsAbs(opts.Root) || len(patterns) == 0 || opts.Executor == nil {
		return nil, fmt.Errorf("discovery requires a sealed root, patterns and executor")
	}
	if opts.SealedPlacement != nil {
		if opts.Class != "cold" || opts.ExactMemorySlots < 1 {
			return nil, fmt.Errorf("placed discovery requires exact slots and a cold executor")
		}
		plan, err := bindSealedPlacement(*opts.SealedPlacement, opts.ExactMemorySlots,
			"/sys/devices/system/cpu")
		if err != nil {
			return nil, err
		}
		opts.SealedPlacement = &plan
	}
	packages, err := listPackages(ctx, opts.Root, patterns, opts)
	if err != nil {
		return nil, err
	}
	var result []DiscoveredPackage
	for _, pkg := range packages {
		dir, err := filepath.EvalSymlinks(pkg.Dir)
		if err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(opts.Root, dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("package is outside the sealed image: %s", pkg.ImportPath)
		}
		item := DiscoveredPackage{ImportPath: pkg.ImportPath}
		seen := map[string]bool{}
		files := append(append([]string{}, pkg.TestGoFiles...), pkg.XTestGoFiles...)
		for _, name := range files {
			if filepath.Base(name) != name {
				return nil, fmt.Errorf("invalid test source name %q", name)
			}
			file, err := filepath.EvalSymlinks(filepath.Join(dir, name))
			if err != nil || filepath.Dir(file) != dir {
				return nil, fmt.Errorf("test source is outside its sealed package: %s", name)
			}
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				return nil, err
			}
			for _, declaration := range parsed.Decls {
				fn, ok := declaration.(*ast.FuncDecl)
				if !ok || fn.Recv != nil {
					continue
				}
				name := fn.Name.Name
				if !strings.HasPrefix(name, "Test") && !strings.HasPrefix(name, "Fuzz") &&
					!strings.HasPrefix(name, "Example") {
					continue
				}
				if seen[name] {
					return nil, fmt.Errorf("duplicate possible test %s in %s", name, pkg.ImportPath)
				}
				seen[name] = true
				item.Tests = append(item.Tests, name)
			}
		}
		sort.Strings(item.Tests)
		result = append(result, item)
	}
	return result, nil
}
