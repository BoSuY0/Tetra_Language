package proof

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewedLedgerGuards(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..", "compiler", "driver")
	for _, tc := range []struct {
		file, function, receiver string
	}{
		{"compiler.go", "buildFileWithStatsOptAndSingleMemoryRouteV8", ""},
		{"compiler_incremental_session.go", "NewIncrementalBuildSession", ""},
		{"compiler_incremental_session.go", "buildIncremental", "compilerOperation"},
	} {
		t.Run(tc.function, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(root, tc.file))
			if err != nil {
				t.Fatal(err)
			}
			parse := func(raw []byte) (*typedPackage, *ast.FuncDecl) {
				t.Helper()
				fset := token.NewFileSet()
				file, err := parser.ParseFile(fset, tc.file, raw, 0)
				if err != nil {
					t.Fatal(err)
				}
				info := &types.Info{Defs: map[*ast.Ident]types.Object{}}
				pkg := types.NewPackage("tetra_language/compiler/driver", "driver")
				for _, decl := range file.Decls {
					fn, ok := decl.(*ast.FuncDecl)
					if !ok || fn.Name.Name != tc.function || (fn.Recv != nil) != (tc.receiver != "") {
						continue
					}
					var receiver *types.Var
					if tc.receiver != "" {
						named := types.NewNamed(types.NewTypeName(token.NoPos, pkg,
							tc.receiver, nil), types.NewStruct(nil, nil), nil)
						receiver = types.NewVar(token.NoPos, pkg, "op", named)
					}
					sig := types.NewSignatureType(receiver, nil, nil, nil, nil, false)
					info.Defs[fn.Name] = types.NewFunc(fn.Pos(), pkg, fn.Name.Name, sig)
					return &typedPackage{meta: listedPackage{ImportPath: pkg.Path()}, fset: fset,
						info: info, sources: map[string][]byte{tc.file: raw}}, fn
				}
				t.Fatal("reviewed function missing")
				return nil, nil
			}
			pkg, fn := parse(raw)
			region := reviewedLedgerRegion(pkg, fn)
			if region == nil {
				t.Fatal("reviewed source did not match")
			}
			start := pkg.fset.File(region.Pos()).Offset(region.Pos())
			end := pkg.fset.File(region.End()).Offset(region.End())
			if _, isGuard := region.(*ast.IfStmt); isGuard {
				duplicate := append([]byte(nil), raw[:end]...)
				duplicate = append(duplicate, []byte("\n\t")...)
				duplicate = append(duplicate, raw[start:end]...)
				duplicate = append(duplicate, raw[end:]...)
				other, otherFn := parse(duplicate)
				if reviewedLedgerRegion(other, otherFn) != nil {
					t.Fatal("a duplicate reviewed guard was accepted")
				}
			}
			changed := append([]byte(nil), raw[:start]...)
			// A comment inside the reviewed text changes the digest without changing behavior.
			changed = append(changed, bytes.Replace(raw[start:], []byte("entryledger.Enabled()"),
				[]byte("entryledger.Enabled( /* changed */ )"), 1)...)
			pkg, fn = parse(changed)
			if reviewedLedgerRegion(pkg, fn) != nil {
				t.Fatal("edited review was accepted")
			}
		})
	}
}
