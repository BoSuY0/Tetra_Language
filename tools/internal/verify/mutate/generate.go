// Package mutate provides opt-in, non-authoritative test-strength experiments.
package mutate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// Change names the lines in the sealed image that the agent changed.
type Change struct {
	Path  string
	Lines []int
}

// Mutant describes exactly one replacement in a single changed line.
type Mutant struct {
	Path, Function, Kind string
	Line                 int
	Before, After        string
	start, end           int
}

// Candidates returns deterministic Go syntax mutations, capped by limit. Files
// that cannot be mutated are returned by name, even when the cap is reached.
func Candidates(root string, changes []Change, limit int) ([]Mutant, []string, error) {
	if limit < 1 {
		return nil, nil, fmt.Errorf("mutation limit must be positive")
	}
	linesByPath := make(map[string]map[int]bool)
	for _, change := range changes {
		if !safeRelative(change.Path) {
			return nil, nil, fmt.Errorf("unsafe change path %q", change.Path)
		}
		if linesByPath[change.Path] == nil {
			linesByPath[change.Path] = make(map[int]bool)
		}
		for _, line := range change.Lines {
			if line < 1 {
				return nil, nil, fmt.Errorf("invalid changed line for %s", change.Path)
			}
			linesByPath[change.Path][line] = true
		}
	}
	paths := make([]string, 0, len(linesByPath))
	for path := range linesByPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var mutants []Mutant
	var unsupported []string
	for _, path := range paths {
		if filepath.Ext(path) != ".go" {
			unsupported = append(unsupported, path)
			continue
		}
		file, err := regularFile(root, path)
		if err != nil {
			if os.IsNotExist(err) {
				unsupported = append(unsupported, path+": deleted or missing")
				continue
			}
			return nil, nil, err
		}
		source, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, path, source, parser.SkipObjectResolution)
		if err != nil {
			unsupported = append(unsupported, path+": invalid Go syntax")
			continue
		}
		var found []Mutant
		seen := make(map[string]bool)
		inspect := func(root ast.Node, function string) {
			add := func(start, end token.Pos, kind, replacement string) {
				a, b := fset.Position(start), fset.Position(end)
				if a.Offset < 0 || b.Offset > len(source) || a.Offset >= b.Offset ||
					!linesByPath[path][a.Line] || strings.Contains(string(source[a.Offset:b.Offset]), "\n") {
					return
				}
				before := string(source[a.Offset:b.Offset])
				if kind == "condition negation" {
					replacement = "!(" + before + ")"
				}
				key := fmt.Sprintf("%d:%d:%s", a.Offset, b.Offset, replacement)
				if before == replacement || seen[key] {
					return
				}
				seen[key] = true
				found = append(found, Mutant{Path: path, Function: function, Kind: kind,
					Line: a.Line, Before: before, After: replacement, start: a.Offset, end: b.Offset})
			}
			ast.Inspect(root, func(node ast.Node) bool {
				switch n := node.(type) {
				case *ast.IfStmt:
					add(n.Cond.Pos(), n.Cond.End(), "condition negation", "")
				case *ast.ForStmt:
					if n.Cond != nil {
						add(n.Cond.Pos(), n.Cond.End(), "condition negation", "")
					}
				case *ast.BinaryExpr:
					replace := map[token.Token]string{token.LSS: "<=", token.ADD: "-",
						token.SUB: "+", token.MUL: "/", token.QUO: "*"}[n.Op]
					if replace != "" {
						add(n.OpPos, n.OpPos+token.Pos(len(n.Op.String())), "operator swap", replace)
					}
				case *ast.BasicLit:
					if n.Kind == token.INT {
						value, ok := new(big.Int).SetString(strings.ReplaceAll(n.Value, "_", ""), 0)
						if ok {
							value.Add(value, big.NewInt(1))
							add(n.Pos(), n.End(), "constant change", value.String())
						}
					} else if n.Kind == token.STRING {
						if value, err := strconv.Unquote(n.Value); err == nil {
							add(n.Pos(), n.End(), "constant change", strconv.Quote(value+"_"))
						}
					}
				case *ast.Ident:
					if n.Name == "true" {
						add(n.Pos(), n.End(), "constant change", "false")
					} else if n.Name == "false" {
						add(n.Pos(), n.End(), "constant change", "true")
					}
				case *ast.BlockStmt:
					for _, stmt := range n.List {
						switch stmt.(type) {
						case *ast.AssignStmt, *ast.IncDecStmt, *ast.ExprStmt, *ast.SendStmt,
							*ast.GoStmt, *ast.DeferStmt, *ast.ReturnStmt:
							add(stmt.Pos(), stmt.End(), "statement removal", ";")
						}
					}
				}
				return true
			})
		}
		for _, decl := range parsed.Decls {
			switch node := decl.(type) {
			case *ast.FuncDecl:
				if node.Body != nil {
					inspect(node.Body, node.Name.Name)
				}
			case *ast.GenDecl:
				if node.Tok == token.CONST || node.Tok == token.VAR {
					for _, spec := range node.Specs {
						for _, value := range spec.(*ast.ValueSpec).Values {
							inspect(value, "<package>")
						}
					}
				}
			}
		}
		sort.SliceStable(found, func(i, j int) bool {
			if found[i].Line != found[j].Line {
				return found[i].Line < found[j].Line
			}
			if found[i].start != found[j].start {
				return found[i].start < found[j].start
			}
			return found[i].Kind < found[j].Kind
		})
		for _, mutant := range found {
			if len(mutants) < limit {
				mutants = append(mutants, mutant)
			}
		}
	}
	return mutants, unsupported, nil
}

func safeRelative(path string) bool {
	return path != "" && path != "." && !filepath.IsAbs(path) && filepath.Clean(path) == path &&
		path != ".." && !strings.HasPrefix(path, ".."+string(filepath.Separator))
}

// Do not follow a source symlink into a live tree or another slot.
func regularFile(root, path string) (string, error) {
	current := root
	for _, part := range strings.Split(path, string(filepath.Separator)) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symlink in mutation path %s", path)
		}
	}
	info, err := os.Lstat(current)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("mutation path is not a regular file: %s", path)
	}
	return current, nil
}
