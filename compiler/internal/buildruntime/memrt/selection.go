package memrt

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type MemoryRuntimeProviderProfile uint8

const (
	MemoryRuntimeProviderProfileNone MemoryRuntimeProviderProfile = iota
	MemoryRuntimeProviderProfileV1
	MemoryRuntimeProviderProfileV2Full
)

func RequiredSymbolsForProfile(
	profile MemoryRuntimeProviderProfile,
) ([]string, bool) {
	switch profile {
	case MemoryRuntimeProviderProfileV1:
		return runtimeabi.RequiredMemoryBackendSymbols(), true
	case MemoryRuntimeProviderProfileV2Full:
		return runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols(), true
	default:
		return nil, false
	}
}

type memoryRuntimeSymbolContract struct {
	name        string
	paramSlots  int
	returnSlots int
	digest      [32]byte
}

func ValidateObject(obj *tobj.Object) error {
	return validateObjectForProfile(obj, MemoryRuntimeProviderProfileV1)
}

func ValidateProviderObject(
	obj *tobj.Object,
) (MemoryRuntimeProviderProfile, error) {
	symbols, err := memoryRuntimeProviderSymbols(obj)
	if err != nil {
		return MemoryRuntimeProviderProfileNone, err
	}
	profile := profileForMemoryRuntimeSymbols(symbols)
	if profile == MemoryRuntimeProviderProfileNone {
		return profile, fmt.Errorf(
			"MEMRT1003 partial or mixed memory runtime provider",
		)
	}
	if err := validateMemoryRuntimeContracts(symbols, profile); err != nil {
		return MemoryRuntimeProviderProfileNone, err
	}
	return profile, nil
}

func validateObjectForProfile(
	obj *tobj.Object,
	profile MemoryRuntimeProviderProfile,
) error {
	symbols, err := memoryRuntimeProviderSymbols(obj)
	if err != nil {
		return err
	}
	if profileForMemoryRuntimeSymbols(symbols) != profile {
		return fmt.Errorf(
			"MEMRT1003 partial or mixed memory runtime provider",
		)
	}
	return validateMemoryRuntimeContracts(symbols, profile)
}

func memoryRuntimeProviderSymbols(obj *tobj.Object) ([]tobj.Symbol, error) {
	if obj == nil {
		return nil, fmt.Errorf(
			"MEMRT1003 partial memory runtime provider: object is nil",
		)
	}
	if obj.Target != "linux-x64" {
		return nil, fmt.Errorf(
			"MEMRT1001 memory runtime requires linux-x64, got %q",
			obj.Target,
		)
	}
	symbols := make([]tobj.Symbol, 0, len(obj.Symbols))
	seen := make(map[string]struct{}, len(obj.Symbols))
	for _, symbol := range obj.Symbols {
		if !strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
			continue
		}
		if _, known := memoryRuntimeContractForName(symbol.Name); !known {
			return nil, fmt.Errorf(
				"MEMRT1002 unknown memory runtime symbol %q",
				symbol.Name,
			)
		}
		if _, duplicate := seen[symbol.Name]; duplicate {
			return nil, fmt.Errorf(
				"MEMRT1006 duplicate memory runtime symbol %q",
				symbol.Name,
			)
		}
		seen[symbol.Name] = struct{}{}
		symbols = append(symbols, symbol)
	}
	return symbols, nil
}

func profileForMemoryRuntimeSymbols(
	symbols []tobj.Symbol,
) MemoryRuntimeProviderProfile {
	for _, profile := range []MemoryRuntimeProviderProfile{
		MemoryRuntimeProviderProfileV1,
		MemoryRuntimeProviderProfileV2Full,
	} {
		required, _ := RequiredSymbolsForProfile(profile)
		if len(symbols) != len(required) {
			continue
		}
		matches := true
		for i := range required {
			if symbols[i].Name != required[i] {
				matches = false
				break
			}
		}
		if matches {
			return profile
		}
	}
	return MemoryRuntimeProviderProfileNone
}

func validateMemoryRuntimeContracts(
	symbols []tobj.Symbol,
	profile MemoryRuntimeProviderProfile,
) error {
	contracts, ok := memoryRuntimeContractsForProfile(profile)
	if !ok || len(symbols) != len(contracts) {
		return fmt.Errorf("MEMRT1003 partial or mixed memory runtime provider")
	}
	for i, contract := range contracts {
		symbol := symbols[i]
		if !symbol.HasSignature || symbol.ParamSlots != contract.paramSlots ||
			symbol.ReturnSlots != contract.returnSlots {
			return fmt.Errorf(
				("MEMRT1004 memory runtime symbol %q signature mismatch: " +
					"params=%d want=%d returns=%d want=%d"),
				contract.name,
				symbol.ParamSlots,
				contract.paramSlots,
				symbol.ReturnSlots,
				contract.returnSlots,
			)
		}
		if !symbol.HasContractDigest || symbol.ContractDigest != contract.digest {
			return fmt.Errorf(
				"MEMRT1005 memory runtime symbol %q contract digest mismatch",
				contract.name,
			)
		}
	}
	return nil
}

func memoryRuntimeContractsForProfile(
	profile MemoryRuntimeProviderProfile,
) ([]memoryRuntimeSymbolContract, bool) {
	var contracts []memoryRuntimeSymbolContract
	if profile != MemoryRuntimeProviderProfileV1 &&
		profile != MemoryRuntimeProviderProfileV2Full {
		return nil, false
	}
	for _, contract := range runtimeabi.MemoryRuntimeV1SymbolContracts() {
		contracts = append(contracts, memoryRuntimeSymbolContract{
			name:        contract.Name,
			paramSlots:  contract.ParamSlots,
			returnSlots: contract.ReturnSlots,
			digest:      contract.Digest,
		})
	}
	if profile == MemoryRuntimeProviderProfileV2Full {
		for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
			contracts = append(contracts, memoryRuntimeSymbolContract{
				name:        contract.Name,
				paramSlots:  contract.ParamSlots,
				returnSlots: contract.ReturnSlots,
				digest:      contract.Digest,
			})
		}
	}
	return contracts, true
}

func memoryRuntimeContractForName(
	name string,
) (memoryRuntimeSymbolContract, bool) {
	if contract, ok := runtimeabi.MemoryRuntimeV1SymbolContractForName(name); ok {
		return memoryRuntimeSymbolContract{
			name:        contract.Name,
			paramSlots:  contract.ParamSlots,
			returnSlots: contract.ReturnSlots,
			digest:      contract.Digest,
		}, true
	}
	if contract, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(name); ok {
		return memoryRuntimeSymbolContract{
			name:        contract.Name,
			paramSlots:  contract.ParamSlots,
			returnSlots: contract.ReturnSlots,
			digest:      contract.Digest,
		}, true
	}
	return memoryRuntimeSymbolContract{}, false
}

func selectMemoryProvider(target string, objects []*tobj.Object) ([]*tobj.Object, error) {
	requiredProfile := MemoryRuntimeProviderProfileNone
	firstV2Reference := ""
	providerObjects := make([]*tobj.Object, 0, 1)
	providerSeen := make(map[*tobj.Object]struct{})
	providerSymbolOwners := make(map[string]*tobj.Object)
	memoryObjects := make(map[*tobj.Object]struct{})
	for _, obj := range objects {
		if obj == nil {
			continue
		}
		for _, symbol := range obj.Symbols {
			if !strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
				continue
			}
			if _, known := memoryRuntimeContractForName(symbol.Name); !known {
				return nil, fmt.Errorf(
					"MEMRT1002 unknown memory runtime symbol %q",
					symbol.Name,
				)
			}
			if _, duplicate := providerSymbolOwners[symbol.Name]; duplicate {
				return nil, fmt.Errorf(
					"MEMRT1006 duplicate memory runtime symbol %q",
					symbol.Name,
				)
			}
			providerSymbolOwners[symbol.Name] = obj
			memoryObjects[obj] = struct{}{}
			if _, seen := providerSeen[obj]; !seen {
				providerSeen[obj] = struct{}{}
				providerObjects = append(providerObjects, obj)
			}
		}
		for _, reloc := range obj.Relocs {
			if !strings.HasPrefix(reloc.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
				continue
			}
			profile, known := memoryRuntimeReferenceProfile(reloc.Name)
			if !known {
				return nil, fmt.Errorf(
					"MEMRT1002 unknown memory runtime symbol %q",
					reloc.Name,
				)
			}
			memoryObjects[obj] = struct{}{}
			if profile == MemoryRuntimeProviderProfileV2Full {
				requiredProfile = profile
				if firstV2Reference == "" {
					firstV2Reference = reloc.Name
				}
			} else if requiredProfile == MemoryRuntimeProviderProfileNone {
				requiredProfile = profile
			}
		}
	}

	if (requiredProfile != MemoryRuntimeProviderProfileNone ||
		len(providerObjects) != 0) && target != "linux-x64" {
		return nil, fmt.Errorf(
			"MEMRT1001 memory runtime requires linux-x64, got %q",
			target,
		)
	}
	for obj := range memoryObjects {
		if obj.Target != "linux-x64" {
			return nil, fmt.Errorf(
				"MEMRT1001 memory runtime requires linux-x64, got %q",
				obj.Target,
			)
		}
	}
	if len(providerObjects) > 1 {
		return nil, fmt.Errorf(
			"MEMRT1003 partial memory runtime provider spans %d objects",
			len(providerObjects),
		)
	}
	providerProfile := MemoryRuntimeProviderProfileNone
	if len(providerObjects) == 1 {
		profile, err := ValidateProviderObject(providerObjects[0])
		if err != nil {
			return nil, err
		}
		providerProfile = profile
	}
	if requiredProfile == MemoryRuntimeProviderProfileNone {
		return objects, nil
	}
	if requiredProfile == MemoryRuntimeProviderProfileV2Full {
		if providerProfile == MemoryRuntimeProviderProfileV2Full {
			return objects, nil
		}
		if providerProfile == MemoryRuntimeProviderProfileV1 {
			return nil, fmt.Errorf(
				"MEMRT1007 memory runtime v1 provider cannot satisfy %q",
				firstV2Reference,
			)
		}
		provider, err := BuildLinuxX64V2FullObject()
		if err != nil {
			return nil, fmt.Errorf(
				"MEMRT1007 embedded memory runtime v2 unavailable for %q: %w",
				firstV2Reference,
				err,
			)
		}
		selected := make([]*tobj.Object, 0, len(objects)+1)
		selected = append(selected, objects...)
		selected = append(selected, provider)
		return selected, nil
	}
	if providerProfile == MemoryRuntimeProviderProfileV1 ||
		providerProfile == MemoryRuntimeProviderProfileV2Full {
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

func memoryRuntimeReferenceProfile(
	name string,
) (MemoryRuntimeProviderProfile, bool) {
	if _, ok := runtimeabi.MemoryRuntimeV2SymbolContractForName(name); ok {
		return MemoryRuntimeProviderProfileV2Full, true
	}
	if _, ok := runtimeabi.MemoryRuntimeV1SymbolContractForName(name); ok {
		return MemoryRuntimeProviderProfileV1, true
	}
	return MemoryRuntimeProviderProfileNone, false
}
