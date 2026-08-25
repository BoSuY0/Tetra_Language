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
	memoryfactsReason := "memoryfacts core has a stdlib-only architectural contract; " +
		"external commands preflight reports before entering this core"
	schemaSniffReason := "bounded truncated-prefix schema sniffing is not a " +
		"full-document ingress decoder"
	lspReason := "LSP JSON-RPC wire semantics are intentionally governed by encoding/json " +
		"and are outside report-validator strictness"
	v1KernelReason := "the V1 execution kernel applies its frozen closed RFC 8785 " +
		"canonical decoder before typed projection"
	sharedCanonicalReason := "the shared RFC 8785 decoder owns duplicate-key " +
		"rejection and canonical product bytes"
	nativeBootstrapReason := "the native bootstrap boundary applies its frozen " +
		"duplicate-key and canonical-document validator before typed projection"
	authorityContractReason := "the line-length authority applies bounded strict " +
		"JCS validation before schema and registry projections"
	strictProjectionReason := "bounded strictjson validation precedes the canonical " +
		"generic JSON projection"
	roadmapCurrentV2Reason := "the current V2 roadmap store applies its closed ordered " +
		"I-JSON parser before typed projection"
	goListStreamReason := "the runtime trust generator reads the compiler-owned " +
		"multi-document go list -json stream; the shared decoder accepts one document"
	controlSealReason := "the control-seal boundary applies its frozen bounded " +
		"canonical JSON decoder before typed projection"
	seccompCompilerReason := "the seccomp compiler applies its closed bounded RFC 8785 " +
		"decoder before discriminated typed projection"
	trustedDecoderAllowlist := map[string]string{
		"internal/strictjson/canonical.go":                 sharedCanonicalReason,
		"compiler/runtimeobjecttrustgen/source_closure.go": goListStreamReason,
		"compiler/internal/memoryfacts/report.go":          memoryfactsReason,
		"compiler/internal/jsonrt/json.go": "runtime parser preflights full values " +
			"and separately parses validated number lexemes",
		"internal/outputformat/outputformat.go": "semantic comparison preflights " +
			"converted JSON before decoding with UseNumber",
		"internal/toon/json_ordered.go": "ordered parser owns duplicate detection " +
			"and validates encoding before tokenization",
		"internal/toon/toon.go": "host normalization decodes only encoding/json " +
			"output and validated number lexemes",
		"tools/cmd/memory-fuzz-short/main.go":                          schemaSniffReason,
		"tools/cmd/validate-artifact-hashes/main.go":                   schemaSniffReason,
		"tools/cmd/validate-memory-fuzz-oracle/main.go":                schemaSniffReason,
		"tools/cmd/validate-memory-production/main.go":                 schemaSniffReason,
		"tools/cmd/validate-ram-contract-release/main.go":              schemaSniffReason,
		"tools/internal/v1roadmapexec/canonical/canonical.go":          v1KernelReason,
		"tools/internal/v1roadmapexec/controller/mutation.go":          v1KernelReason,
		"tools/internal/v1roadmapexec/enginea/main.go":                 v1KernelReason,
		"tools/internal/v1roadmapexec/model/capacity_lease_v2.go":      v1KernelReason,
		"tools/internal/v1roadmapexec/proxy/channel_linux.go":          v1KernelReason,
		"tools/internal/v1roadmapexec/runner/launch_linux.go":          v1KernelReason,
		"tools/cmd/capture-native-bootstrap-sources/main.go":           nativeBootstrapReason,
		"tools/internal/nativebootstrapcapture/contract.go":            nativeBootstrapReason,
		"tools/internal/nativebootstrapverify/verify.go":               nativeBootstrapReason,
		"tools/internal/nativepublication/attempt_linux.go":            nativeBootstrapReason,
		"tools/cmd/validate/line-length/authority_line_bindings.go":    authorityContractReason,
		"tools/cmd/validate/line-length/exact_fixture_authority.go":    strictProjectionReason,
		"tools/cmd/validate/line-length/machine_artifact_authority.go": strictProjectionReason,
		"tools/internal/roadmapschemastore/current_v2.go":              roadmapCurrentV2Reason,
		"tools/internal/seccompc/normalize.go":                         seccompCompilerReason,
	}
	localStrictDecoderAllowlist := map[string]string{
		"compiler/internal/memoryfacts/report.go":                 memoryfactsReason,
		"tools/internal/v1roadmapexec/controller/mutation.go":     v1KernelReason,
		"tools/internal/v1roadmapexec/model/capacity_lease_v2.go": v1KernelReason,
		"tools/internal/v1roadmapexec/proxy/channel_linux.go":     v1KernelReason,
		"tools/internal/v1roadmapexec/runner/launch_linux.go":     v1KernelReason,
		"tools/internal/nativebootstrapcapture/contract.go":       nativeBootstrapReason,
		"tools/internal/roadmapschemastore/current_v2.go":         roadmapCurrentV2Reason,
	}
	permissiveUnmarshalAllowlist := map[string]string{
		"cli/cmd/tetra/tetra_lsp_smoke.go":                          lspReason,
		"tools/internal/v1roadmapexec/capture/main.go":              v1KernelReason,
		"tools/internal/v1roadmapexec/controller/capture.go":        v1KernelReason,
		"tools/internal/v1roadmapexec/freeze/coordinator.go":        v1KernelReason,
		"tools/internal/v1roadmapexec/model/capacity_lease_v2.go":   v1KernelReason,
		"tools/internal/v1roadmapexec/model/schema.go":              v1KernelReason,
		"tools/internal/v1roadmapexec/model/semantic_u64.go":        v1KernelReason,
		"tools/internal/v1roadmapexec/planroot/planroot.go":         v1KernelReason,
		"tools/internal/v1roadmapexec/recovery/recovery.go":         v1KernelReason,
		"tools/internal/v1roadmapexec/seal/main.go":                 v1KernelReason,
		"tools/internal/nativebootstrapcapture/contract.go":         nativeBootstrapReason,
		"tools/internal/nativebootstrapverify/verify.go":            nativeBootstrapReason,
		"tools/internal/nativepublication/attempt_linux.go":         nativeBootstrapReason,
		"tools/internal/nativepublication/publisher_linux.go":       nativeBootstrapReason,
		"tools/cmd/validate/line-length/authority_line_bindings.go": authorityContractReason,
		"tools/internal/controlseal/capture_ready_launch_v13.go":    controlSealReason,
		"tools/internal/controlseal/domain_verdict_v3.go":           controlSealReason,
		"tools/internal/controlseal/execution_identity_v1.go":       controlSealReason,
		"tools/internal/controlseal/launch_trace_v10.go":            controlSealReason,
		"tools/internal/controlseal/launch_trace_v4.go":             controlSealReason,
		"tools/internal/controlseal/launch_trace_v5.go":             controlSealReason,
		"tools/internal/controlseal/launch_trace_v6.go":             controlSealReason,
		"tools/internal/controlseal/launch_trace_v7.go":             controlSealReason,
		"tools/internal/controlseal/raw_output_envelope_v1.go":      controlSealReason,
		"tools/internal/controlseal/runtime_input_v6.go":            controlSealReason,
		"tools/internal/controlseal/static_seccomp_v8.go":           controlSealReason,
		"tools/internal/seccompc/normalize.go":                      seccompCompilerReason,
	}
	var violations []string
	for _, module := range []string{"internal", "tools", "cli", "compiler"} {
		err := filepath.WalkDir(
			filepath.Join(root, module),
			func(path string, entry fs.DirEntry, err error) error {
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
					ident, isIdent := selector.X.(*ast.Ident)
					if isIdent && ident.Name == "json" && selector.Sel.Name == "Unmarshal" {
						if permissiveUnmarshalAllowlist[rel] == "" {
							violations = append(violations, rel+":"+position.String()+": json.Unmarshal")
						}
					}
					if isIdent && ident.Name == "json" && selector.Sel.Name == "NewDecoder" {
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
			},
		)
		if err != nil {
			t.Fatalf("scan %s: %v", module, err)
		}
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		t.Fatalf(
			"production JSON ingress bypasses shared strict decoding:\n%s",
			strings.Join(violations, "\n"),
		)
	}
}
