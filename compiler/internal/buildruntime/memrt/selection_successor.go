package memrt

import (
	"encoding/hex"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// ValidateSuccessorProviderObject checks one provider object against the
// successor full-provider contract (tetra.memrt.full-provider-contract.v3)
// that the generated runtimeabi table carries. It is stricter than
// ValidateProviderObject: the object must expose exactly the eighteen
// successor symbols in provider order, each with the successor signature and
// the successor contract digest. Every rejection carries the stable MEMRT1008
// code so stale objects, the old provider order, and mixed providers fail
// before runtime-object selection. Nothing activates the successor contract;
// the live embedded v2 object is expected to fail this check until the
// successor provider ships.
func ValidateSuccessorProviderObject(obj *tobj.Object) error {
	if err := runtimeabi.ValidateMemrtSuccessorContractV3(); err != nil {
		return fmt.Errorf("MEMRT1008 successor contract table is invalid: %w", err)
	}
	if obj == nil {
		return fmt.Errorf("MEMRT1008 successor memory runtime provider: object is nil")
	}
	if obj.Target != "linux-x64" {
		return fmt.Errorf(
			"MEMRT1001 memory runtime requires linux-x64, got %q",
			obj.Target,
		)
	}
	contracts := runtimeabi.MemrtSuccessorSymbolContractsV3()
	known := make(map[string]struct{}, len(contracts))
	for _, contract := range contracts {
		known[contract.Name] = struct{}{}
	}
	symbols := make([]tobj.Symbol, 0, len(contracts))
	seen := make(map[string]struct{}, len(contracts))
	for _, symbol := range obj.Symbols {
		if !strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
			continue
		}
		if _, ok := known[symbol.Name]; !ok {
			return fmt.Errorf(
				"MEMRT1008 unknown successor memory runtime symbol %q",
				symbol.Name,
			)
		}
		if _, duplicate := seen[symbol.Name]; duplicate {
			return fmt.Errorf(
				"MEMRT1008 duplicate successor memory runtime symbol %q",
				symbol.Name,
			)
		}
		seen[symbol.Name] = struct{}{}
		symbols = append(symbols, symbol)
	}
	if len(symbols) != len(contracts) {
		return fmt.Errorf(
			"MEMRT1008 partial successor memory runtime provider: %d symbols, want %d",
			len(symbols),
			len(contracts),
		)
	}
	for slot, contract := range contracts {
		symbol := symbols[slot]
		if symbol.Name != contract.Name {
			return fmt.Errorf(
				"MEMRT1008 successor provider order mismatch at slot %d: got %q, want %q",
				slot,
				symbol.Name,
				contract.Name,
			)
		}
		if !symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots {
			return fmt.Errorf(
				("MEMRT1008 successor symbol %q signature mismatch: " +
					"params=%d want=%d returns=%d want=%d"),
				contract.Name,
				symbol.ParamSlots,
				contract.ParamSlots,
				symbol.ReturnSlots,
				contract.ReturnSlots,
			)
		}
		want, err := successorContractDigest(contract)
		if err != nil {
			return err
		}
		if !symbol.HasContractDigest || symbol.ContractDigest != want {
			return fmt.Errorf(
				"MEMRT1008 stale successor contract digest for symbol %q",
				contract.Name,
			)
		}
	}
	return nil
}

func successorContractDigest(
	contract runtimeabi.MemrtSuccessorSymbolContractV3,
) ([32]byte, error) {
	var digest [32]byte
	raw, err := hex.DecodeString(contract.SHA256)
	if err != nil || len(raw) != len(digest) {
		return digest, fmt.Errorf(
			"MEMRT1008 successor symbol %q carries a malformed contract digest",
			contract.Name,
		)
	}
	copy(digest[:], raw)
	return digest, nil
}
