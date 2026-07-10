package memrt

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func ValidateObject(obj *tobj.Object) error {
	if obj == nil {
		return fmt.Errorf("MEMRT1003 partial memory runtime provider: object is nil")
	}
	if obj.Target != "linux-x64" {
		return fmt.Errorf(
			"MEMRT1001 memory runtime v1 requires linux-x64, got %q",
			obj.Target,
		)
	}
	symbols := make(map[string]tobj.Symbol, len(obj.Symbols))
	for _, symbol := range obj.Symbols {
		if !strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
			continue
		}
		if _, known := runtimeabi.MemoryRuntimeV1SymbolContractForName(symbol.Name); !known {
			return fmt.Errorf(
				"MEMRT1002 unknown memory runtime symbol %q",
				symbol.Name,
			)
		}
		if _, duplicate := symbols[symbol.Name]; duplicate {
			return fmt.Errorf(
				"MEMRT1006 duplicate memory runtime symbol %q",
				symbol.Name,
			)
		}
		symbols[symbol.Name] = symbol
	}
	for _, contract := range runtimeabi.MemoryRuntimeV1SymbolContracts() {
		symbol, ok := symbols[contract.Name]
		if !ok {
			return fmt.Errorf(
				"MEMRT1003 partial memory runtime provider: missing symbol %q",
				contract.Name,
			)
		}
		if !symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots {
			return fmt.Errorf(
				("MEMRT1004 memory runtime symbol %q signature mismatch: " +
					"params=%d want=%d returns=%d want=%d"),
				contract.Name,
				symbol.ParamSlots,
				contract.ParamSlots,
				symbol.ReturnSlots,
				contract.ReturnSlots,
			)
		}
		if !symbol.HasContractDigest || symbol.ContractDigest != contract.Digest {
			return fmt.Errorf(
				"MEMRT1005 memory runtime symbol %q contract digest mismatch",
				contract.Name,
			)
		}
	}
	return nil
}

func SelectProvider(target string, objects []*tobj.Object) ([]*tobj.Object, error) {
	knownReferences := false
	providerObjects := make(map[*tobj.Object]struct{})
	for _, obj := range objects {
		if obj == nil {
			continue
		}
		for _, symbol := range obj.Symbols {
			if !strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
				continue
			}
			if _, known := runtimeabi.MemoryRuntimeV1SymbolContractForName(symbol.Name); !known {
				return nil, fmt.Errorf(
					"MEMRT1002 unknown memory runtime symbol %q",
					symbol.Name,
				)
			}
			providerObjects[obj] = struct{}{}
		}
		for _, reloc := range obj.Relocs {
			if !strings.HasPrefix(reloc.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
				continue
			}
			if _, known := runtimeabi.MemoryRuntimeV1SymbolContractForName(reloc.Name); !known {
				return nil, fmt.Errorf(
					"MEMRT1002 unknown memory runtime symbol %q",
					reloc.Name,
				)
			}
			knownReferences = true
		}
	}

	if len(providerObjects) > 1 {
		return nil, fmt.Errorf(
			"MEMRT1003 partial memory runtime provider spans %d objects",
			len(providerObjects),
		)
	}
	if (knownReferences || len(providerObjects) != 0) && target != "linux-x64" {
		return nil, fmt.Errorf(
			"MEMRT1001 memory runtime v1 requires linux-x64, got %q",
			target,
		)
	}
	for provider := range providerObjects {
		if err := ValidateObject(provider); err != nil {
			return nil, err
		}
		return objects, nil
	}
	if !knownReferences {
		return objects, nil
	}
	provider, err := BuildLinuxX64Object()
	if err != nil {
		return nil, err
	}
	selected := make([]*tobj.Object, 0, len(objects)+1)
	selected = append(selected, objects...)
	selected = append(selected, provider)
	return selected, nil
}
