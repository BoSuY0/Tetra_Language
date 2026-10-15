package linkcore

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// These executable identities are separate from the frozen semantic contract
// digests. A module name, symbol signature or requirement profile grants no
// private-root authority. The identity tests bind these values to the builders.
const (
	exactIslandConsumerObjectSHA256V2 = "b29cbe1f01b269ed9164f5f71396f226" +
		"6c96d50624490c0e15540205a1312737"
	exactIslandBackingObjectSHA256V1 = "0af711aa2d471b6a024d796cbbc8a027" +
		"9b2f87ec3685b53bcf6c2b0a62f1fa67"
	exactIslandBootstrapObjectSHA256V1 = "b75cfe10dd945ee749e0280e4ac49502" +
		"c6304dc45fb087bb92ac3b7a9440a2b3"
)

func isExactIslandConsumerV2(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeIslandConsumerModuleV2 &&
		exactCompilerRuntimeObjectV1(object, exactIslandConsumerObjectSHA256V2)
}

func isExactIslandBackingV1(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeIslandBackingModuleV1 &&
		exactCompilerRuntimeObjectV1(object, exactIslandBackingObjectSHA256V1)
}

func isExactPrivateMemrtRootOwnerV2(object *tobj.Object) bool {
	return isExactMemoryRuntimeMaintenanceProviderV1(object) ||
		isExactIslandConsumerV2(object) || isExactIslandBackingV1(object) ||
		isExactIslandBootstrapV1(object)
}

func isExactIslandBootstrapV1(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeIslandBootstrapModuleV1 &&
		exactCompilerRuntimeObjectV1(object, exactIslandBootstrapObjectSHA256V1)
}

func islandConsumerEntryV2(name string) bool {
	switch name {
	case runtimeabi.MemoryRuntimeIslandNewV2Symbol, runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol,
		runtimeabi.MemoryRuntimeIslandMakeV2Symbol, runtimeabi.MemoryRuntimeIslandResetV2Symbol,
		runtimeabi.MemoryRuntimeIslandDropV2Symbol, runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol:
		return true
	}
	return false
}

func islandBackingEntryV1(name string) bool {
	return name == runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol ||
		name == runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol
}

// Validate the complete object set before placement, including definitions
// nobody calls. The authenticated provider can be held by the opaque RTM plan
// after ordinary-provider removal; a requirement root alone cannot replace it.
func validateIslandRuntimeClosureV2(
	objects []*tobj.Object, runtimeTrust *runtimeTrustOrdinaryBindingV1, discovery bool,
) error {
	consumerCount, backingCount, fullCount, bootstrapCount := 0, 0, 0, 0
	used, kernel := false, false
	for _, object := range objects {
		consumer := isExactIslandConsumerV2(object)
		backing := isExactIslandBackingV1(object)
		bootstrap := isExactIslandBootstrapV1(object)
		kernel = kernel || object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1)
		if bootstrap {
			bootstrapCount++
		}
		if object.Module == runtimeabi.MemoryRuntimeIslandBootstrapModuleV1 && !bootstrap {
			return fmt.Errorf("ISLANDTRUST3001 substituted Island bootstrap")
		}
		if consumer {
			consumerCount++
		}
		if backing {
			backingCount++
		}
		if isExactMemoryRuntimeV2FullProviderV1(object) {
			fullCount++
		}
		for _, symbol := range object.Symbols {
			if symbol.Name == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol {
				used = true
				if !bootstrap {
					return fmt.Errorf("ISLANDTRUST3001 unauthenticated Island bootstrap")
				}
			}
			isConsumer, isBacking := islandConsumerEntryV2(symbol.Name), islandBackingEntryV1(symbol.Name)
			if !isConsumer && !isBacking {
				continue
			}
			used = true
			if (isConsumer && !consumer) || (isBacking && !backing) {
				return fmt.Errorf("ISLANDTRUST3001 unauthenticated Island definition %q", symbol.Name)
			}
		}
		for _, reloc := range object.Relocs {
			if reloc.Name == runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol {
				return fmt.Errorf("ISLANDTRUST3002 Island bootstrap is entry-private")
			}
			isConsumer, isBacking := islandConsumerEntryV2(reloc.Name), islandBackingEntryV1(reloc.Name)
			if !isConsumer && !isBacking {
				continue
			}
			used = true
			if isBacking && !consumer {
				return fmt.Errorf("ISLANDTRUST3002 backing import requires the exact Island consumer")
			}
			if reloc.Name == runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol && !consumer {
				return fmt.Errorf("ISLANDTRUST3002 Island close retry is private to trusted cleanup")
			}
			if err := validateIslandDirectCallV2(object, reloc); err != nil {
				return err
			}
			const required = tobj.ObjectRequirementUsesMemoryV1 |
				tobj.ObjectRequirementOwnerIslandV1 | tobj.ObjectRequirementIslandBackingV1
			if object.RequirementProfile == nil ||
				object.RequirementProfile.Requirements&required != required {
				return fmt.Errorf("ISLANDTRUST3003 Island caller lacks its exact requirement closure")
			}
		}
	}
	if !used {
		return nil
	}
	if runtimeTrust == nil && !discovery {
		return fmt.Errorf("private memrt root relocation requires runtime-trust Island selection")
	}
	if runtimeTrust != nil {
		fullCount++
	}
	if consumerCount != 1 || backingCount != 1 || fullCount != 1 ||
		bootstrapCount > 1 || (kernel && bootstrapCount != 0) {
		return fmt.Errorf("ISLANDTRUST3004 Island requires one exact consumer, backing and full provider")
	}
	return nil
}

func validateIslandDirectCallV2(object *tobj.Object, reloc tobj.Reloc) error {
	at := uint64(reloc.At)
	if reloc.Kind != tobj.RelocCallRel32 || reloc.Addend != 0 || at == 0 ||
		at+4 > uint64(len(object.Code)) || object.Code[at-1] != 0xe8 ||
		!bytes.Equal(object.Code[at:at+4], []byte{0, 0, 0, 0}) {
		return fmt.Errorf("ISLANDTRUST3005 Island entry %q requires a canonical direct call", reloc.Name)
	}
	return nil
}
