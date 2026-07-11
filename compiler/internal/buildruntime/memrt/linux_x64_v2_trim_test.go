package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64TrimCandidateExportsExactV2Symbol(t *testing.T) {
	candidate, err := buildLinuxX64TrimCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TrimCandidateObject: %v", err)
	}
	contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(
		runtimeabi.MemoryRuntimeTrimV2Symbol,
	)
	if !ok {
		t.Fatal("missing frozen trim v2 contract")
	}
	for _, symbol := range candidate.Symbols {
		if symbol.Name != contract.Name {
			continue
		}
		if !symbol.HasSignature || symbol.ParamSlots != 0 ||
			symbol.ReturnSlots != 1 || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			t.Fatalf("trim v2 symbol = %#v", symbol)
		}
		if _, err := ValidateProviderObject(candidate); err == nil ||
			!strings.Contains(err.Error(), "MEMRT1003") {
			t.Fatalf("trim-only candidate entered production: %v", err)
		}
		return
	}
	t.Fatalf("candidate missing %s", contract.Name)
}
