package memrt

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// SelectProvider closes Island dependencies before selecting the Memory
// provider. No source gate is changed here. The final linker independently
// authenticates executable identities and every private import.
func SelectProvider(target string, objects []*tobj.Object) ([]*tobj.Object, error) {
	objects, islands, err := selectIslandCompanionsV2(target, objects)
	if err != nil {
		return nil, err
	}
	selected, err := selectMemoryProvider(target, objects)
	if err != nil || !islands {
		return selected, err
	}
	wantFull, err := BuildLinuxX64V2FullObject()
	if err != nil {
		return nil, err
	}
	for _, object := range selected {
		if profile, err := ValidateProviderObject(object); err == nil &&
			profile == MemoryRuntimeProviderProfileV2Full {
			if !sameIslandRuntimeObjectV2(object, wantFull) {
				return nil, fmt.Errorf("ISLANDSELECT3004 Island requires the exact full Memory executable")
			}
			return selected, nil
		}
	}
	return nil, fmt.Errorf("ISLANDSELECT3004 Island requires the exact full Memory provider")
}

func selectIslandCompanionsV2(target string, objects []*tobj.Object) ([]*tobj.Object, bool, error) {
	consumerEntries := make(map[string]bool)
	for _, contract := range runtimeabi.MemoryRuntimeIslandConsumerSymbolContractsV2() {
		consumerEntries[contract.Name] = true
	}
	backingEntries := map[string]bool{runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol: true,
		runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol: true}
	used, kernel := false, false
	for _, object := range objects {
		if object == nil {
			continue
		}
		used = used || object.Module == runtimeabi.MemoryRuntimeIslandConsumerModuleV2 ||
			object.Module == runtimeabi.MemoryRuntimeIslandBackingModuleV1 ||
			object.Module == runtimeabi.MemoryRuntimeIslandBootstrapModuleV1
		kernel = kernel || object.RequirementProfile != nil &&
			object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1)
		for _, symbol := range object.Symbols {
			used = used || consumerEntries[symbol.Name] || backingEntries[symbol.Name] ||
				symbol.Name == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol
		}
		for _, reloc := range object.Relocs {
			used = used || consumerEntries[reloc.Name] || backingEntries[reloc.Name] ||
				reloc.Name == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol
		}
	}
	if !used {
		return objects, false, nil
	}
	if target != "linux-x64" {
		return nil, false, fmt.Errorf("ISLANDSELECT3001 Island runtime requires linux-x64")
	}
	wantConsumer, err := BuildLinuxX64IslandConsumerObject()
	if err != nil {
		return nil, false, err
	}
	wantBacking, err := BuildLinuxX64IslandBackingObject()
	if err != nil {
		return nil, false, err
	}
	wantBootstrap, err := BuildLinuxX64IslandBootstrapObject()
	if err != nil {
		return nil, false, err
	}
	consumerCount, backingCount, bootstrapCount, calls := 0, 0, 0, 0
	for _, object := range objects {
		if object == nil {
			continue
		}
		consumer := sameIslandRuntimeObjectV2(object, wantConsumer)
		backing := sameIslandRuntimeObjectV2(object, wantBacking)
		bootstrap := sameIslandRuntimeObjectV2(object, wantBootstrap)
		if consumer {
			consumerCount++
		}
		if backing {
			backingCount++
		}
		if bootstrap {
			bootstrapCount++
		}
		if (object.Module == wantConsumer.Module && !consumer) ||
			(object.Module == wantBacking.Module && !backing) ||
			(object.Module == wantBootstrap.Module && !bootstrap) {
			return nil, false, fmt.Errorf("ISLANDSELECT3002 substituted Island runtime object")
		}
		for _, symbol := range object.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol && !bootstrap {
				return nil, false, fmt.Errorf("ISLANDSELECT3002 unauthenticated Island bootstrap")
			}
			if (consumerEntries[symbol.Name] && !consumer) || (backingEntries[symbol.Name] && !backing) {
				return nil, false, fmt.Errorf(
					"ISLANDSELECT3002 unauthenticated Island definition %q", symbol.Name)
			}
		}
		for _, reloc := range object.Relocs {
			if reloc.Name == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol {
				return nil, false, fmt.Errorf("ISLANDSELECT3003 Island bootstrap is entry-private")
			}
			if !consumerEntries[reloc.Name] && !backingEntries[reloc.Name] {
				continue
			}
			if !consumer && (backingEntries[reloc.Name] ||
				reloc.Name == runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol) {
				return nil, false, fmt.Errorf("ISLANDSELECT3003 forbidden private Island import %q", reloc.Name)
			}
			at := uint64(reloc.At)
			if reloc.Kind != tobj.RelocCallRel32 || reloc.Addend != 0 || at == 0 ||
				at+4 > uint64(len(object.Code)) || object.Code[at-1] != 0xe8 ||
				!bytes.Equal(object.Code[at:at+4], []byte{0, 0, 0, 0}) {
				return nil, false, fmt.Errorf("ISLANDSELECT3003 Island imports require canonical direct calls")
			}
			if object.RequirementProfile == nil || object.Target != target ||
				object.RequirementProfile.Target != target ||
				object.RequirementProfile.Requirements&islandConsumerRequirementsV2 !=
					islandConsumerRequirementsV2 {
				return nil, false, fmt.Errorf("ISLANDSELECT3003 Island caller lacks its requirement closure")
			}
			if err := tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile); err != nil {
				return nil, false, err
			}
			if consumerEntries[reloc.Name] {
				calls++
			}
		}
	}
	if consumerCount > 1 || backingCount > 1 || bootstrapCount > 1 ||
		(kernel && bootstrapCount != 0) || (consumerCount == 0 && calls == 0) {
		return nil, false, fmt.Errorf("ISLANDSELECT3004 duplicate or orphan Island companion")
	}
	selected := append([]*tobj.Object(nil), objects...)
	if consumerCount == 0 {
		selected = append(selected, wantConsumer)
	}
	if backingCount == 0 {
		selected = append(selected, wantBacking)
	}
	if !kernel && bootstrapCount == 0 {
		selected = append(selected, wantBootstrap)
	}
	return selected, true, nil
}

func sameIslandRuntimeObjectV2(object, want *tobj.Object) bool {
	if object == nil || want == nil || object.Module != want.Module || object.Target != want.Target {
		return false
	}
	// Match the linker's treatment of target-selection attestations. All code,
	// storage, symbols, contracts, requirements and relocations remain bound.
	normalized := *object
	normalized.CodegenCacheVariant, normalized.EmittedISARequirement = "", ""
	wire, err := tobj.MarshalObject(&normalized)
	if err != nil {
		return false
	}
	wantWire, err := tobj.MarshalObject(want)
	return err == nil && bytes.Equal(wire, wantWire)
}
