package x64

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestProductionVEXAndEVEXPrefixesUseTypedISALedger(t *testing.T) {
	_, currentFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not return the source path")
	}
	backendRoot := filepath.Dir(filepath.Dir(currentFile))
	fset := token.NewFileSet()
	var violations []string
	err := filepath.WalkDir(backendRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch selector.Sel.Name {
			case "Emit":
				prefix, ok := literalVEXOrEVEXPrefix(call.Args, 0)
				if ok {
					violations = append(violations, fmt.Sprintf(
						"%s: direct 0x%02x prefix must use emitISA",
						fset.Position(call.Pos()),
						prefix,
					))
				}
			case "emitISA":
				prefix, prefixOK := literalVEXOrEVEXPrefix(call.Args, 1)
				requirement, requirementOK := typedISARequirement(call.Args)
				wantFile, wantRequirement := typedISABoundaryForPrefix(prefix)
				if !prefixOK || !requirementOK ||
					filepath.Base(path) != wantFile || requirement != wantRequirement {
					violations = append(violations, fmt.Sprintf(
						"%s: non-canonical typed ISA emission",
						fset.Position(call.Pos()),
					))
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("scan production backend emission: %v", err)
	}
	if len(violations) != 0 {
		t.Fatalf("untracked VEX/EVEX emission:\n%s", strings.Join(violations, "\n"))
	}
}

func literalVEXOrEVEXPrefix(args []ast.Expr, index int) (byte, bool) {
	if index < 0 || index >= len(args) {
		return 0, false
	}
	literal, ok := args[index].(*ast.BasicLit)
	if !ok || literal.Kind != token.INT {
		return 0, false
	}
	value, err := strconv.ParseUint(literal.Value, 0, 8)
	if err != nil {
		return 0, false
	}
	prefix := byte(value)
	if prefix != 0xc4 && prefix != 0xc5 && prefix != 0x62 {
		return 0, false
	}
	return prefix, true
}

func typedISABoundaryForPrefix(prefix byte) (string, string) {
	if prefix == 0x62 {
		return "intel_avx512f.go", "EmittedISARequirementIntelAVX512F"
	}
	return "intel_avx2.go", "EmittedISARequirementIntelAVX2"
}

func typedISARequirement(args []ast.Expr) (string, bool) {
	if len(args) < 2 {
		return "", false
	}
	identifier, ok := args[0].(*ast.Ident)
	if !ok {
		return "", false
	}
	return identifier.Name, true
}
