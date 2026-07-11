package structure

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestProductionJSONIngressUsesSharedStrictDecoder(t *testing.T) {
	root := repoRoot(t)
	trustedDecoderAllowlist := map[string]string{
		"compiler/internal/memoryfacts/report.go":         "memoryfacts core has a stdlib-only architectural contract; external commands preflight reports before entering this core",
		"compiler/internal/jsonrt/json.go":                "runtime parser preflights full values and separately parses validated number lexemes",
		"internal/outputformat/outputformat.go":           "semantic comparison preflights converted JSON before decoding with UseNumber",
		"internal/toon/json_ordered.go":                   "ordered parser owns duplicate detection and validates encoding before tokenization",
		"internal/toon/toon.go":                           "host normalization decodes only encoding/json output and validated number lexemes",
		"tools/cmd/memory-fuzz-short/main.go":             "bounded truncated-prefix schema sniffing is not a full-document ingress decoder",
		"tools/cmd/validate-artifact-hashes/main.go":      "bounded truncated-prefix schema sniffing is not a full-document ingress decoder",
		"tools/cmd/validate-memory-fuzz-oracle/main.go":   "bounded truncated-prefix schema sniffing is not a full-document ingress decoder",
		"tools/cmd/validate-memory-production/main.go":    "bounded truncated-prefix schema sniffing is not a full-document ingress decoder",
		"tools/cmd/validate-ram-contract-release/main.go": "bounded truncated-prefix schema sniffing is not a full-document ingress decoder",
	}
	localStrictDecoderAllowlist := map[string]string{
		"compiler/internal/memoryfacts/report.go": "memoryfacts core has a stdlib-only architectural contract; external commands preflight reports before entering this core",
	}
	permissiveUnmarshalAllowlist := map[string]string{
		"cli/cmd/tetra/tetra_lsp_smoke.go": "LSP JSON-RPC wire semantics are intentionally governed by encoding/json and are outside report-validator strictness",
	}
	var violations []string
	for _, module := range []string{"internal", "tools", "cli", "compiler"} {
		err := filepath.WalkDir(filepath.Join(root, module), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" || entry.Name() == "vendor" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return relErr
			}
			rel = filepath.ToSlash(rel)
			if rel == "internal/strictjson/strictjson.go" {
				return nil
			}
			fileSet := token.NewFileSet()
			parsed, parseErr := parser.ParseFile(fileSet, path, nil, 0)
			if parseErr != nil {
				return parseErr
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				position := fileSet.Position(call.Pos())
				if ident, ok := selector.X.(*ast.Ident); ok && ident.Name == "json" && selector.Sel.Name == "Unmarshal" {
					if permissiveUnmarshalAllowlist[rel] == "" {
						violations = append(violations, rel+":"+position.String()+": json.Unmarshal")
					}
				}
				if ident, ok := selector.X.(*ast.Ident); ok && ident.Name == "json" && selector.Sel.Name == "NewDecoder" {
					if trustedDecoderAllowlist[rel] == "" {
						violations = append(violations, rel+":"+position.String()+": json.NewDecoder")
					}
				}
				if selector.Sel.Name == "DisallowUnknownFields" && localStrictDecoderAllowlist[rel] == "" {
					violations = append(violations, rel+":"+position.String()+": local strict decoder")
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("scan %s: %v", module, err)
		}
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Fatalf("production JSON ingress bypasses shared strict decoding:\n%s", strings.Join(violations, "\n"))
	}
}
