package proof

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedEntryLedgerBoundary(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "compiler", "driver", "entryledger")
	load := func(c build.Context, dir string) *typedPackage {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		pkg := &typedPackage{meta: listedPackage{Dir: dir}, sources: map[string][]byte{}}
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			matched, err := c.MatchFile(dir, name)
			if err != nil {
				t.Fatal(err)
			}
			if !matched {
				continue
			}
			path := filepath.Join(dir, name)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, raw, 0)
			if err != nil {
				t.Fatal(err)
			}
			pkg.meta.GoFiles = append(pkg.meta.GoFiles, name)
			pkg.sources[path] = raw
			for _, decl := range file.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok {
					pkg.decls = append(pkg.decls, fn)
				}
			}
		}
		return pkg
	}
	captureDir := filepath.Join(root, "capture")
	ledger := load(build.Default, root)
	capture := load(build.Default, captureDir)
	if !entryLedgerSnapshotValid(ledger, capture) {
		t.Fatal("entry ledger exports or audited sources changed")
	}
	gate := build.Default
	gate.BuildTags = append([]string{"tetra_compiler_gate"}, gate.BuildTags...)
	if entryLedgerSnapshotValid(ledger, load(gate, captureDir)) {
		t.Fatal("the alternate admission header must still require a separate proof review")
	}
	fset := token.NewFileSet()
	fset.AddFile("compiler.go", -1, 100)
	caller := &typedPackage{fset: fset,
		meta: listedPackage{ImportPath: "tetra_language/compiler/driver"}}
	node := &ast.Ident{NamePos: token.Pos(1), Name: "caller"}
	pkg := types.NewPackage(entryLedgerImport, "entryledger")
	function := func(name string) *types.Func {
		return types.NewFunc(token.NoPos, pkg, name,
			types.NewSignatureType(nil, nil, nil, types.NewTuple(), types.NewTuple(), false))
	}
	for _, tc := range []struct {
		name  string
		valid bool
		want  bool
	}{
		{"Unrecordable", true, true},
		{"Enabled", true, false},
		{"EnvironmentDigest", true, false},
		{"BeginBuild", true, false},
		{"CaptureIR", true, false},
		{"RegisterIncrementalSession", true, false},
		{"NewExport", true, false},
		{"Unrecordable", false, false},
	} {
		scan := &TypedProcessClassifier{ledgerChecked: true, ledgerValid: tc.valid}
		if got := scan.allowLedgerBoundary(caller, node, nil, nil, function(tc.name)); got != tc.want {
			t.Fatalf("%s snapshot=%t: allowed=%t", tc.name, tc.valid, got)
		}
	}
	ledger.decls = append(ledger.decls, &ast.FuncDecl{Name: ast.NewIdent("NewExport")})
	if entryLedgerSnapshotValid(ledger, capture) {
		t.Fatal("a new export must make the boundary unknown")
	}
}

func TestTypedEntryLedgerHandleFlow(t *testing.T) {
	source := `package entryledger
type Build struct{}
func BeginBuild() *Build { return nil }
func (*Build) Finish(any, error) {}
func (*Build) Refuse(string) {}
func (*Build) RecordValue(string, any) {}
func (*Build) Error() string { return "" }
type observer struct{}
func (observer) MarshalJSON() ([]byte, error) { return nil, nil }
var leaked *Build
var buildError error
func use(*Build) {}
func side() any { leaked = &Build{}; return nil }
func safe() { x := BeginBuild(); if x != nil { defer func() { x.Finish(nil, nil) }() } }
func safeDirect() { x := BeginBuild(); x.Refuse("x") }
func safeGuarded() { x := BeginBuild(); if x != nil { x.Refuse("x"); x.Finish(nil, nil) } }
func safeValue() { x := BeginBuild(); x.RecordValue("value", 42) }
func marshalValue() { x := BeginBuild(); x.RecordValue("value", observer{}) }
func leakedResult() { x := BeginBuild(); leaked = x }
func passedResult() { x := BeginBuild(); use(x) }
func observedNil() { x := BeginBuild(); if x != nil { leaked = x } }
func guardedWork() { x := BeginBuild(); if x != nil { use(nil); x.Finish(nil, nil) } }
func guardedEffect() { x := BeginBuild(); if x != nil { defer func() { x.Finish(side(), nil) }() } }
func guardedError() {
 x := BeginBuild(); if x != nil { defer func() { x.Finish(nil, buildError) }() }
}
func shadowedNil() {
 nil := &Build{}; x := BeginBuild()
 if x != nil { defer func() { x.Finish(nil, nil) }() }
}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "ledger.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	_, err = new(types.Config).Check(entryLedgerImport, fset, []*ast.File{file}, info)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"safe", true}, {"safeDirect", true}, {"safeGuarded", true},
		{"safeValue", true}, {"marshalValue", true},
		{"leakedResult", false},
		{"passedResult", false}, {"observedNil", false}, {"guardedWork", false},
		{"guardedEffect", false},
		{"guardedError", true},
		{"shadowedNil", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var fn *ast.FuncDecl
			for _, decl := range file.Decls {
				if candidate, ok := decl.(*ast.FuncDecl); ok && candidate.Name.Name == tc.name {
					fn = candidate
				}
			}
			var call *ast.CallExpr
			ast.Inspect(fn, func(node ast.Node) bool {
				if candidate, ok := node.(*ast.CallExpr); ok {
					if id, ok := candidate.Fun.(*ast.Ident); ok && id.Name == "BeginBuild" {
						call = candidate
					}
				}
				return true
			})
			id := call.Fun.(*ast.Ident)
			call.Fun = &ast.SelectorExpr{X: ast.NewIdent("ledger"), Sel: id}
			if got := ledgerHandleSafe(info, fn, nodeParents(fn), id); got != tc.want {
				t.Fatalf("safe = %t, want %t", got, tc.want)
			}
		})
	}
}
