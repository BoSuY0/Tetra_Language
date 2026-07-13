package fromplir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
)

func TestBuildCopiesFunctionSummaryContractDigestToSummaryFacts(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name:   "borrow_bytes",
		Module: "main",
		Summary: &plir.FunctionSummary{
			ContractSchema:      "tetra.semantic.function-contract.v2",
			ContractDigest:      "digest:borrow-bytes",
			ParamNames:          []string{"xs"},
			ParamTypes:          []string{"[]u8"},
			ParamOwnership:      []string{"borrow"},
			ReturnType:          "[]u8",
			ReturnOwnership:     "borrow",
			ReturnRegionSummary: map[string]int{"": 0},
		},
	}}}
	graph, err := Build("prog", prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.FunctionID != "borrow_bytes" || fact.Claim != "may_return_region" {
			continue
		}
		if got := fact.ContractSchema; got != "tetra.semantic.function-contract.v2" {
			t.Fatalf("Fact.ContractSchema = %q", got)
		}
		if got := fact.ContractDigest; got != "digest:borrow-bytes" {
			t.Fatalf("Fact.ContractDigest = %q", got)
		}
		return
	}
	t.Fatalf("missing may_return_region fact: %#v", graph.Facts())
}

func TestBuildProjectsExactReturnOwnerBindings(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name:   "swap",
		Module: "main",
		Summary: &plir.FunctionSummary{
			ContractSchema:  "tetra.semantic.function-contract.v2",
			ContractDigest:  "digest:swap",
			ParamNames:      []string{"pair"},
			ParamTypes:      []string{"Pair"},
			ParamOwnership:  []string{"borrow"},
			ReturnType:      "Pair",
			ReturnOwnership: "borrow",
			ReturnOwnerSummary: plir.ResourceProvenanceSummary{
				"left":  {{ParamIndex: 0, ParamPath: "right"}},
				"right": {{ParamIndex: 0, ParamPath: "left"}},
			},
		},
	}}}
	graph, err := Build("prog", prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	want := map[string]string{"left": "right", "right": "left"}
	for _, fact := range graph.Facts() {
		if fact.FunctionID != "swap" || fact.Claim != memoryfacts.ClaimReturnOwnerBinding {
			continue
		}
		resultLeaf := returnOwnerResultLeaf(fact.Reason)
		if sourcePath, ok := want[resultLeaf]; ok && fact.ParamIndex != nil &&
			*fact.ParamIndex == 0 && fact.ParamPath == sourcePath &&
			fact.OwnerID == "pair" && fact.ContractDigest == "digest:swap" {
			delete(want, resultLeaf)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing exact return owner facts for %#v: %#v", want, graph.Facts())
	}
}

func returnOwnerResultLeaf(reason string) string {
	const prefix = "returned owner leaf."
	if !strings.HasPrefix(reason, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(reason, prefix)
	if index := strings.IndexByte(rest, ' '); index >= 0 {
		return rest[:index]
	}
	return rest
}

func TestBuildRejectsSourceFunctionSummaryMissingContractDigest(t *testing.T) {
	_, err := Build("prog", &plir.Program{Funcs: []plir.Function{{
		Name:   "missing_digest",
		Module: "main",
		Summary: &plir.FunctionSummary{
			ContractSchema: "tetra.semantic.function-contract.v2",
			ParamTypes:     []string{"i32"},
			ReturnType:     "i32",
		},
	}}})
	if err == nil {
		t.Fatalf("Build accepted source summary without contract digest")
	}
	if !strings.Contains(err.Error(), "missing contract digest") {
		t.Fatalf("Build error = %v, want missing contract digest", err)
	}
}
