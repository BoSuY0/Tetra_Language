package trustedunits

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"sort"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	actorChildFullMemoryWireSHA256V3 = "86d418f3a39d77a5f77fcf730df47404882fed8f44692f456276321a76ad" +
		"6324"
	actorChildFragmentWireSHA256V3 = "df2235381e17964749d920139fdf14abe884ddb4a8e5f2e3130c3c478fcd4cca"
	actorChildSHA256SymbolV3       = "__tetra_memrt_sha256_v1"
	actorChildFragmentModuleV3     = "__memrt_actor_child_external_v1"
)

// BuildRuntimeTrustedActorChildProviderCandidateV3 combines two exact source
// wires into a distinct, unselected provider candidate. It does not create a
// linker origin permit, select a manifest, or authenticate private callers.
// The fragment's BSS is deliberately omitted: its lifecycle references become
// privileged sites into the same linker-owned lifecycle region as Memory.
func BuildRuntimeTrustedActorChildProviderCandidateV3(
	full, fragment *tobj.Object,
) (RuntimeTrustedUnitV1, error) {
	if err := actorChildPinSourceV3(
		full,
		actorChildFullMemoryWireSHA256V3,
		"full Memory",
	); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if err := actorChildPinSourceV3(
		fragment,
		actorChildFragmentWireSHA256V3,
		"Actor child fragment",
	); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if err := actorChildValidateFragmentV3(fragment); err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	units, err := BuildRuntimeTrustedUnitsActorTaskV2(full)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	if len(units) != 2 || units[0].Role != RuntimeTrustedRoleProviderV1 ||
		units[0].Profile != RuntimeTrustedProfileKernelCombinedV1 ||
		units[0].GeneratorVersion != 2 || units[0].Object == nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor child candidate: exact V2 provider predecessor is absent",
		)
	}
	unit := units[0]
	predecessor := unit.Object
	codeBase, err := actorChildAlignedAppendV3(len(predecessor.Code), len(fragment.Code), 16)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	dataBase, err := actorChildAlignedAppendV3(len(predecessor.Data), len(fragment.Data), 64)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	ledgerTarget := runtimeTrustedMemrtDataTargetNameV1(dataBase)
	rootTarget := runtimeabi.MemoryActorChildRootSlotV1Symbol
	if rootTarget != runtimeTrustedMemrtDataTargetNameV1(0) ||
		!actorChildExactDataTargetV3(predecessor, rootTarget, 0) ||
		actorChildSymbolExistsV3(predecessor, ledgerTarget) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor child candidate: root or ledger target identity is not exact",
		)
	}
	if !actorChildExactClosedDataTargetV3(unit.ClosedTargets, rootTarget) {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor child candidate: root target declaration is absent",
		)
	}
	shaSymbol, err := actorChildUniqueCodeSymbolV3(predecessor, actorChildSHA256SymbolV3)
	if err != nil {
		return RuntimeTrustedUnitV1{}, err
	}
	object := *predecessor
	object.CompilerVersion = "tetra-runtime-trusted-actor-child-provider-candidate-v3"
	object.Code = append(
		append([]byte(nil), predecessor.Code...),
		make([]byte, int(codeBase)-len(predecessor.Code))...)
	object.Code = append(object.Code, fragment.Code...)
	object.Data = append(
		append([]byte(nil), predecessor.Data...),
		make([]byte, int(dataBase)-len(predecessor.Data))...)
	object.Data = append(object.Data, fragment.Data...)
	object.RData = append([]byte(nil), predecessor.RData...)
	object.Symbols = append([]tobj.Symbol(nil), predecessor.Symbols...)
	object.Relocs = append([]tobj.Reloc(nil), predecessor.Relocs...)
	// The fragment's anonymous lifecycle BSS is never emitted as ordinary BSS.
	object.BSSBytes, object.BSSAlign = predecessor.BSSBytes, predecessor.BSSAlign
	for _, symbol := range fragment.Symbols {
		if actorChildSymbolExistsV3(&object, symbol.Name) {
			return RuntimeTrustedUnitV1{}, fmt.Errorf(
				"Actor child candidate: duplicate symbol %q",
				symbol.Name,
			)
		}
		symbol.Offset += codeBase
		symbol.HasCallABIDigest = true
		symbol.CallABIDigest = runtimeTrustedMemrtSymbolCallABIDigestV1(symbol)
		object.Symbols = append(object.Symbols, symbol)
	}
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name: ledgerTarget, Section: tobj.SymbolSectionDataV1, Offset: dataBase,
	})
	unit.ClosedTargets = append([]RuntimeTrustedClosedTargetV1(nil), unit.ClosedTargets...)
	unit.ClosedTargets = append(unit.ClosedTargets, RuntimeTrustedClosedTargetV1{
		Namespace: 1, RelocKindMask: 1 << 7, Name: ledgerTarget, UseMask: 4,
	})
	sortRuntimeTrustedClosedTargetsV1(unit.ClosedTargets)
	unit.Sites = append([]RuntimeTrustedSiteV1(nil), unit.Sites...)
	var rootCount, ledgerCount, lifecycleCount, hashCount int
	for _, source := range fragment.Relocs {
		at := codeBase + source.At
		switch {
		case source.Kind == tobj.RelocDataDisp32 && source.Name == rootTarget && source.Addend == 0:
			rootCount++
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocDataDisp32, At: at, Name: rootTarget},
			)
		case source.Kind == tobj.RelocDataDisp32 && source.Name == "" && source.Addend == 0:
			ledgerCount++
			object.Relocs = append(
				object.Relocs,
				tobj.Reloc{Kind: tobj.RelocDataDisp32, At: at, Name: ledgerTarget},
			)
		case source.Kind == tobj.RelocBSSDisp32 && source.Name == "" && source.Addend == 0:
			lifecycleCount++
			site, err := runtimeTrustedMemrtLifecycleSiteV1(
				object.Code,
				at,
				runtimeTrustedMemrtRegionAuthorityV1,
			)
			if err != nil {
				return RuntimeTrustedUnitV1{}, err
			}
			unit.Sites = append(unit.Sites, site)
		case source.Kind == tobj.RelocCallRel32 &&
			source.Name == actorChildSHA256SymbolV3 &&
			source.Addend == 0:
			hashCount++
			if at == 0 || object.Code[at-1] != 0xe8 ||
				!bytes.Equal(object.Code[at:at+4], []byte{0, 0, 0, 0}) {
				return RuntimeTrustedUnitV1{}, fmt.Errorf(
					"Actor child candidate: SHA call instruction is not exact",
				)
			}
			delta := int64(shaSymbol.Offset) - int64(at+4)
			if delta < math.MinInt32 || delta > math.MaxInt32 {
				return RuntimeTrustedUnitV1{}, fmt.Errorf("Actor child candidate: SHA call exceeds rel32")
			}
			binary.LittleEndian.PutUint32(object.Code[at:at+4], uint32(int32(delta)))
		default:
			return RuntimeTrustedUnitV1{}, fmt.Errorf(
				"Actor child candidate: unsupported fragment relocation kind=%d name=%q addend=%d",
				source.Kind,
				source.Name,
				source.Addend,
			)
		}
	}
	if rootCount != 7 || ledgerCount != 7 || lifecycleCount != 16 || hashCount != 2 {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor child candidate: relocation inventory root=%d ledger=%d lifecycle=%d SHA=%d",
			rootCount,
			ledgerCount,
			lifecycleCount,
			hashCount,
		)
	}
	sort.Slice(unit.Sites, func(left, right int) bool {
		return unit.Sites[left].PatchOffset < unit.Sites[right].PatchOffset
	})
	for index := range unit.Sites {
		unit.Sites[index].SiteOrdinal = uint32(index)
		if index > 0 &&
			unit.Sites[index].PatchOffset < unit.Sites[index-1].PatchOffset+uint64(
				unit.Sites[index-1].PatchWidth,
			) {
			return RuntimeTrustedUnitV1{}, fmt.Errorf("Actor child candidate: overlapping privileged sites")
		}
	}
	unit.GeneratorVersion = 3
	unit.Object = &object
	if _, err := tobj.MarshalObject(unit.Object); err != nil {
		return RuntimeTrustedUnitV1{}, fmt.Errorf(
			"Actor child candidate: invalid successor object: %w",
			err,
		)
	}
	return unit, nil
}

func actorChildPinSourceV3(object *tobj.Object, expected, label string) error {
	if object == nil {
		return fmt.Errorf("Actor child candidate: %s source is absent", label)
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return fmt.Errorf("Actor child candidate: invalid %s source: %w", label, err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(wire)) != expected {
		return fmt.Errorf("Actor child candidate: %s source wire is not canonical", label)
	}
	return nil
}

func actorChildValidateFragmentV3(fragment *tobj.Object) error {
	if fragment.Target != "linux-x64" || fragment.Module != actorChildFragmentModuleV3 ||
		len(fragment.Code) == 0 || len(fragment.Data) != runtimeabi.MemoryActorChildLedgerBytesV1 ||
		len(fragment.RData) != 0 || fragment.BSSBytes != 536576 || fragment.BSSAlign != 4096 ||
		len(fragment.Symbols) != int(runtimeabi.MemoryActorChildCountV1)+1 {
		return fmt.Errorf("Actor child candidate: fragment sections are not exact")
	}
	if !bytes.Equal(fragment.Data, make([]byte, runtimeabi.MemoryActorChildLedgerBytesV1)) {
		return fmt.Errorf("Actor child candidate: source ledger is not zero")
	}
	contracts := runtimeabi.MemoryActorChildPrivateSymbolsV1()
	for index, contract := range contracts {
		symbol := fragment.Symbols[index]
		if symbol.Name != contract.Name || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest || symbol.HasCallABIDigest ||
			(index == 0 && symbol.Offset != 0) ||
			(index > 0 && symbol.Offset <= fragment.Symbols[index-1].Offset) ||
			int(symbol.Offset) >= len(fragment.Code) {
			return fmt.Errorf("Actor child candidate: fragment symbol %d is not exact", index)
		}
	}
	if len(fragment.Relocs) != 32 {
		return fmt.Errorf("Actor child candidate: fragment relocation count is not exact")
	}
	relocs := append([]tobj.Reloc(nil), fragment.Relocs...)
	sort.Slice(relocs, func(left, right int) bool { return relocs[left].At < relocs[right].At })
	for index, reloc := range relocs {
		if uint64(reloc.At)+4 > uint64(len(fragment.Code)) ||
			(index > 0 && reloc.At < relocs[index-1].At+4) ||
			!bytes.Equal(fragment.Code[reloc.At:reloc.At+4], []byte{0, 0, 0, 0}) {
			return fmt.Errorf(
				"Actor child candidate: duplicate, overlapping or invalid relocation at %d",
				reloc.At,
			)
		}
	}
	return nil
}

func actorChildAlignedAppendV3(prefix, suffix, alignment int) (uint32, error) {
	if prefix < 0 || suffix <= 0 || alignment <= 0 || alignment&(alignment-1) != 0 {
		return 0, fmt.Errorf("Actor child candidate: invalid appended section")
	}
	base := (uint64(prefix) + uint64(alignment-1)) &^ uint64(alignment-1)
	if base+uint64(suffix) > math.MaxInt32 {
		return 0, fmt.Errorf("Actor child candidate: appended section exceeds rel32 range")
	}
	return uint32(base), nil
}

func actorChildSymbolExistsV3(object *tobj.Object, name string) bool {
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			return true
		}
	}
	return false
}

func actorChildExactDataTargetV3(object *tobj.Object, name string, offset uint32) bool {
	count := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			count++
			if symbol.Section != tobj.SymbolSectionDataV1 || symbol.Offset != offset {
				return false
			}
		}
	}
	return count == 1
}

func actorChildExactClosedDataTargetV3(targets []RuntimeTrustedClosedTargetV1, name string) bool {
	count := 0
	for _, target := range targets {
		if target.Name == name {
			count++
			if target.Namespace != 1 || target.RelocKindMask != 1<<7 || target.UseMask != 4 {
				return false
			}
		}
	}
	return count == 1
}

func actorChildUniqueCodeSymbolV3(object *tobj.Object, name string) (tobj.Symbol, error) {
	var found tobj.Symbol
	count := 0
	for _, symbol := range object.Symbols {
		if symbol.Name == name {
			found = symbol
			count++
		}
	}
	if count != 1 || found.Section != tobj.SymbolSectionCodeV1 ||
		int(found.Offset) >= len(object.Code) {
		return tobj.Symbol{}, fmt.Errorf(
			"Actor child candidate: SHA target is not unique same-image Code",
		)
	}
	return found, nil
}
