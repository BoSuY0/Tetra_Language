package linkcore

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

func TestAsyncAuthorityPermitV3RefusesWithoutSourceAndConsume(t *testing.T) {
	permit, err := prepareAsyncAuthorityPermitV3(asyncAuthorityPermitInputV3{})
	if err == nil || permit != nil ||
		!strings.Contains(err.Error(), "source binding is absent") {
		t.Fatalf("prepare = %v, %v; want source refusal", permit, err)
	}
	var none *asyncAuthorityPermitV3
	if grant, err := none.consumeV3(TaskAuthorityFinalInputV4{}, nil); err == nil ||
		grant != nil {
		t.Fatal("absent async authority permit was consumed")
	}
	origin, err := CaptureAsyncSourceOriginV3(nil, plir.AsyncNativeLifecycleCertificateV3{})
	if err == nil || origin != nil {
		t.Fatalf("capture without a replay leaf = %v, %v", origin, err)
	}
}

// No production file may create, join, or use the P3 permit. Each owner file
// itself must join twice (prepare and consume) and use C's permit once. No
// production file may prepare or consume C's v5 final permit.
func TestAsyncAuthorityPermitV3HasNoProductionCaller(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	guarded := map[string]bool{
		"prepareAsyncAuthorityPermitV3": true,
		"consumeV3":                     true,
		"asyncAuthorityJoinV3":          true,
		"asyncAuthorityClosedImageV3":   true,
		"asyncAuthoritySealV3":          true,
		"consumeForAsyncV4":             true,
		"readyV4":                       true,
		"BindAsyncSourceCodeV3":         true,
		// P3 v5 and C v5: the async permit, its join and C's async use.
		"prepareAsyncAuthorityPermitV5":     true,
		"consumeV5":                         true,
		"asyncAuthorityJoinV5":              true,
		"asyncAuthorityClosedImageV5":       true,
		"asyncAuthoritySealV5":              true,
		"consumeForAsyncV5":                 true,
		"readyV5":                           true,
		"issueAsyncV5":                      true,
		"useV5":                             true,
		"PrepareTaskAuthorityFinalPermitV5": true,
		"ConsumeV5":                         true,
	}
	owners := map[string]map[string]int{
		filepath.Join("internal", "linker", "linkcore", "async_authority_permit_v3.go"): {
			"asyncAuthorityJoinV3": 2, "asyncAuthorityClosedImageV3": 1,
			"asyncAuthoritySealV3": 2, "consumeForAsyncV4": 1, "readyV4": 1,
		},
		filepath.Join("internal", "linker", "linkcore", "task_authority_final_v4.go"): {},
		filepath.Join("internal", "linker", "linkcore", "async_authority_permit_v5.go"): {
			"asyncAuthorityJoinV5": 2, "asyncAuthorityClosedImageV5": 1,
			"asyncAuthoritySealV5": 2, "consumeForAsyncV5": 1, "readyV5": 1,
			"issueAsyncV5": 1,
		},
		filepath.Join("internal", "linker", "linkcore", "task_authority_final_v5.go"): {
			"useV5": 2,
		},
	}
	seen := map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (entry.Name() == "testdata" ||
				strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		allowed, owner := owners[rel]
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			var name string
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				name = fn.Name
			case *ast.SelectorExpr:
				name = fn.Sel.Name
			}
			if !guarded[name] {
				return true
			}
			if owner && allowed[name] > 0 {
				seen[rel+":"+name]++
			} else {
				t.Errorf("%s calls fail-closed P3 entry %s", rel, name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, calls := range owners {
		for name, want := range calls {
			if got := seen[rel+":"+name]; got != want {
				t.Errorf("scan saw %d %s calls in %s, want %d", got, name, rel, want)
			}
		}
	}
}
