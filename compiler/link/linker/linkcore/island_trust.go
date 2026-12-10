package linkcore

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// These executable identities are separate from the frozen semantic contract
// digests. A module name, symbol signature or requirement profile grants no
// private-root authority. The identity tests bind these values to the builders.
const (
	exactIslandConsumerObjectSHA256V2 = "5b57c6d5ec7ba1f274b4e5fce4f9012dd" +
		"becdb9bd6e4c52de4d8e512aff17ef0"
	exactIslandBackingObjectSHA256V1 = "1b49353074ba4b8e9ca276e5f5df6b140" +
		"9852b58ed15a345efa15589a15cdf37"
	exactIslandBootstrapObjectSHA256V1 = "b75cfe10dd945ee749e0280e4ac49502" +
		"c6304dc45fb087bb92ac3b7a9440a2b3"
	exactHostedIslandMemoryObjectSHA256 = "2561235956efbe94ee81ea9cfdf277fa" +
		"3406cc4721060e60518284f8a52fd44c"
	exactHostedIslandBackingObjectSHA256 = "3cd7db3d782d824dc212957ab9661110" +
		"57276cc5df350f02642f04ce5a5e0016"
)

// IsExactHostedIslandMemoryProvider identifies the separate dynamic provider.
// It never qualifies as the full provider used by a static trust plan.
func IsExactHostedIslandMemoryProvider(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeV2Module &&
		exactCompilerRuntimeObjectV1(object, exactHostedIslandMemoryObjectSHA256)
}

func isExactIslandConsumerV2(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeIslandConsumerModuleV2 &&
		exactCompilerRuntimeObjectV1(object, exactIslandConsumerObjectSHA256V2)
}

func isExactIslandBackingV1(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeIslandBackingModuleV1 &&
		exactCompilerRuntimeObjectV1(object, exactIslandBackingObjectSHA256V1)
}

func isExactHostedIslandBacking(object *tobj.Object) bool {
	return object != nil && object.Module == runtimeabi.MemoryRuntimeIslandBackingModuleV1 &&
		exactCompilerRuntimeObjectV1(object, exactHostedIslandBackingObjectSHA256)
}

func isExactPrivateMemrtRootOwnerV2(object *tobj.Object, hosted bool) bool {
	if hosted {
		return isExactIslandConsumerV2(object) || isExactHostedIslandBacking(object)
	}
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
	objects []*tobj.Object, runtimeTrust *runtimeTrustOrdinaryBindingV1, discovery, hosted bool,
) error {
	consumerCount, backingCount, fullCount, bootstrapCount := 0, 0, 0, 0
	hostedCount := 0
	used, kernel, dynamic := false, false, false
	for _, object := range objects {
		consumer := isExactIslandConsumerV2(object)
		backing := (!hosted && isExactIslandBackingV1(object)) ||
			(hosted && isExactHostedIslandBacking(object))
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
		if IsExactHostedIslandMemoryProvider(object) {
			hostedCount++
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
			dynamic = dynamic || reloc.Kind == tobj.RelocImportCallRel32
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
	if hosted || hostedCount != 0 {
		if !hosted || discovery || runtimeTrust != nil || !dynamic || kernel {
			return fmt.Errorf("ISLANDTRUST3007 hosted Island requires a dynamic Linux standalone link")
		}
		if hostedCount != 1 || consumerCount != 1 || backingCount != 1 ||
			bootstrapCount != 0 || fullCount != 0 {
			return fmt.Errorf("ISLANDTRUST3004 hosted Island requires exact provider and companions")
		}
		return nil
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
