// Package selector resolves an explicit request without choosing tests.
package selector

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// Test names a Go test in a repository package.
type Test struct {
	Package  string   `json:"package"`
	Name     string   `json:"name"`
	File     string   `json:"file"`
	Subtests []string `json:"-"`
}

func (t Test) ID() string { return t.Package + "/" + t.Name }

// Index enumerates Go tests from Git's tracked and non-ignored paths.
func Index(root string) ([]Test, error) {
	return indexFiles(root, nil)
}

// Select resolves a named request without parsing unrelated Go files. It still
// enumerates Git paths afresh in each tree. Refusals use the full name index
// so a typo gets the same suggestions as Resolve.
func Select(root string, selectors []string) ([]Test, error) {
	filter := newFileFilter(selectors)
	index, err := indexFiles(root, filter)
	if err != nil {
		return nil, err
	}
	tests, err := Resolve(index, selectors)
	if err != nil && len(selectors) != 0 {
		index, err = Index(root)
		if err == nil {
			tests, err = Resolve(index, selectors)
		}
	}
	return tests, err
}

type fileFilter struct {
	names    [][]byte
	paths    []string
	suffixes *[256][][]byte
}

const bareTestPrefix = "Test"

func newFileFilter(selectors []string) *fileFilter {
	f := &fileFilter{}
	for _, s := range selectors {
		if strings.HasPrefix(s, bareTestPrefix) {
			name, _, _ := strings.Cut(s, "/")
			f.names = append(f.names, []byte(name))
		} else {
			f.paths = append(f.paths, normalizePath(s))
		}
	}
	// A shared scan improved whole selection on twelve-name requests. Keep the
	// original search for smaller requests and the bare prefix itself.
	if len(f.names) >= 12 {
		suffixes := new([256][][]byte)
		for _, name := range f.names {
			tail := name[len(bareTestPrefix):]
			if len(tail) == 0 {
				return f
			}
			suffixes[tail[0]] = append(suffixes[tail[0]], tail)
		}
		f.suffixes = suffixes
	}
	return f
}

func (f *fileFilter) matchesPath(path string) bool {
	pkg := filePackage(path)
	for _, s := range f.paths {
		if s == pkg || strings.TrimPrefix(s, "./") == path {
			return true
		}
		if tail, ok := strings.CutPrefix(s, pkg+"/"); ok {
			name, _, _ := strings.Cut(tail, "/")
			if isTest(name) || strings.HasPrefix(name, "Example") {
				return true
			}
		}
	}
	return false
}

func filePackage(path string) string {
	dir := filepath.Dir(path)
	if dir == "." {
		return dir
	}
	return "./" + filepath.ToSlash(dir)
}

func (f *fileFilter) mentionsTest(data []byte) bool {
	if f.suffixes != nil {
		// Bound prefix probes so dense files fall back to the old substring
		// search. The fallback only needs the unread bytes.
		for range min(64, 1+len(data)/128) {
			at := bytes.Index(data, []byte(bareTestPrefix))
			if at < 0 {
				return false
			}
			// No proper suffix of "Test" is also its prefix.
			data = data[at+len(bareTestPrefix):]
			if len(data) == 0 {
				return false
			}
			for _, tail := range f.suffixes[data[0]] {
				if bytes.HasPrefix(data, tail) {
					return true
				}
			}
		}
	}
	for _, name := range f.names {
		if bytes.Contains(data, name) {
			return true
		}
	}
	return false
}

func indexFiles(root string, filter *fileFilter) ([]Test, error) {
	cmd := exec.Command("git", "ls-files", "-z", "--cached", "--others", "--exclude-standard",
		"--", "*_test.go")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list Go sources: %w", err)
	}
	seen := make(map[string]bool)
	var tests []Test
	ctx := build.Default
	ctx.CgoEnabled = false
	for _, name := range bytes.Split(raw, []byte{0}) {
		path := string(name)
		if seen[path] || !strings.HasSuffix(path, "_test.go") || ignoredDir(path) {
			continue
		}
		seen[path] = true
		absolute := filepath.Join(root, path)
		var source any
		if filter != nil && !filter.matchesPath(path) {
			if len(filter.names) == 0 {
				continue
			}
			data, readErr := os.ReadFile(absolute)
			if os.IsNotExist(readErr) {
				continue
			}
			if readErr != nil {
				return nil, readErr
			}
			if !filter.mentionsTest(data) {
				continue
			}
			source = data
		}
		if _, statErr := os.Stat(absolute); os.IsNotExist(statErr) {
			continue
		} else if statErr != nil {
			return nil, fmt.Errorf("stat %s: %w", path, statErr)
		}
		dir := filepath.Dir(filepath.Join(root, path))
		match, matchErr := ctx.MatchFile(dir, filepath.Base(path))
		if matchErr != nil {
			return nil, fmt.Errorf("check build constraints for %s: %w", path, matchErr)
		}
		if !match {
			continue
		}
		file, parseErr := parser.ParseFile(token.NewFileSet(), absolute, source, parser.ParseComments)
		if parseErr != nil {
			return nil, fmt.Errorf("parse %s: %w", path, parseErr)
		}
		aliases := testingAliases(file)
		pkg := filePackage(path)
		for _, example := range doc.Examples(file) {
			if example.Output == "" && !example.EmptyOutput {
				continue
			}
			tests = append(tests, Test{Package: pkg, Name: "Example" + example.Name,
				File: filepath.ToSlash(path)})
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !isTest(fn.Name.Name) || !testSignature(fn, aliases) {
				continue
			}
			test := Test{Package: pkg, Name: fn.Name.Name, File: filepath.ToSlash(path)}
			test.Subtests = knownSubtests(fn)
			tests = append(tests, test)
		}
	}
	sort.Slice(tests, func(i, j int) bool { return tests[i].ID() < tests[j].ID() })
	return tests, nil
}

func ignoredDir(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
		if part == "testdata" || strings.HasPrefix(part, ".") || strings.HasPrefix(part, "_") {
			if part != "." {
				return true
			}
		}
	}
	return false
}

func testingAliases(file *ast.File) map[string]bool {
	aliases := map[string]bool{}
	for _, imp := range file.Imports {
		if imp.Path.Value != `"testing"` {
			continue
		}
		name := "testing"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		aliases[name] = true
	}
	return aliases
}

func isTest(name string) bool {
	prefix := "Test"
	if strings.HasPrefix(name, "Fuzz") {
		prefix = "Fuzz"
	}
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	if len(name) == len(prefix) {
		return true
	}
	r := []rune(name[4:])[0]
	return !unicode.IsLower(r)
}

func testSignature(fn *ast.FuncDecl, aliases map[string]bool) bool {
	if fn.Type.Results != nil || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	p := fn.Type.Params.List[0]
	if len(p.Names) > 1 {
		return false
	}
	ptr, ok := p.Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	want := "T"
	if strings.HasPrefix(fn.Name.Name, "Fuzz") {
		want = "F"
	}
	if id, ok := ptr.X.(*ast.Ident); ok {
		return id.Name == want && aliases["."]
	}
	sel, ok := ptr.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != want {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && aliases[id.Name]
}

// Refusal means at least one requested selector could not be resolved.
type Refusal struct {
	Selector string
	Nearest  []string
	Reason   string
}

func (e *Refusal) Error() string {
	return fmt.Sprintf("%s: %s; nearest: %s", e.Selector, e.Reason, strings.Join(e.Nearest, ", "))
}

// Resolve returns only explicitly requested tests. Literal subtests are accepted
// conservatively; dynamically generated names cannot be proven without running
// their parent and are refused.
func Resolve(index []Test, selectors []string) ([]Test, error) {
	chosen := map[string]Test{}
	for _, request := range selectors {
		var matches []Test
		if strings.HasPrefix(request, "Test") {
			name, sub, hasSub := strings.Cut(request, "/")
			for _, t := range index {
				if t.Name != name {
					continue
				}
				if hasSub {
					found := false
					for _, candidate := range t.Subtests {
						found = found || candidate == sub
					}
					if !found {
						return nil, &Refusal{request, nearest(sub, t.Subtests),
							"subtest is absent or its name is dynamic"}
					}
					t.Name += "/" + sub
				}
				matches = append(matches, t)
			}
		} else {
			// A test ID, as receipts print it, names that one test.
			path := normalizePath(request)
			for _, t := range index {
				if path == t.Package || strings.TrimPrefix(path, "./") == t.File || path == t.ID() {
					matches = append(matches, t)
				} else if sub, ok := strings.CutPrefix(path, t.ID()+"/"); ok {
					for _, candidate := range t.Subtests {
						if candidate == sub {
							t.Name += "/" + sub
							matches = append(matches, t)
							break
						}
					}
				}
			}
		}
		if len(matches) == 0 {
			candidates := make([]string, 0, len(index)*2)
			for _, t := range index {
				if strings.HasPrefix(request, "Test") {
					candidates = append(candidates, t.Name)
				} else {
					candidates = append(candidates, t.Package)
				}
			}
			return nil, &Refusal{request, nearest(request, candidates), "no matching tests"}
		}
		for _, t := range matches {
			chosen[t.ID()] = t
		}
	}
	if len(chosen) == 0 {
		return nil, &Refusal{"request", nil, "no selectors"}
	}
	result := make([]Test, 0, len(chosen))
	for _, t := range chosen {
		result = append(result, t)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID() < result[j].ID() })
	return result, nil
}

func normalizePath(path string) string {
	path = strings.TrimPrefix(path, "tetra_language/")
	if path == "tetra_language" {
		return "."
	}
	path = filepath.ToSlash(filepath.Clean(path))
	if path == "." {
		return path
	}
	return "./" + strings.TrimPrefix(path, "./")
}

func nearest(want string, candidates []string) []string {
	type pair struct {
		name     string
		distance int
	}
	var all []pair
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if !seen[candidate] {
			seen[candidate] = true
			all = append(all, pair{candidate, editDistance(want, candidate)})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].distance != all[j].distance {
			return all[i].distance < all[j].distance
		}
		return all[i].name < all[j].name
	})
	var result []string
	for _, p := range all[:min(5, len(all))] {
		result = append(result, p.name)
	}
	return result
}

func editDistance(a, b string) int {
	x, y := []rune(a), []rune(b)
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i, c := range x {
		prev := row[0]
		row[0] = i + 1
		for j, d := range y {
			old := row[j+1]
			cost := 0
			if c != d {
				cost = 1
			}
			row[j+1] = min(row[j+1]+1, row[j]+1, prev+cost)
			prev = old
		}
	}
	return row[len(y)]
}
