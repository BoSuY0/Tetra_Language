package linkcore

import (
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
)

// P68ActorBridgeOriginV3 records an ordinary-link placement. It is not a
// final-image permit: injected Memory calls, privileged startup sites and
// Actor admission still need final proof.
type P68ActorBridgeOriginV3 struct {
	bridgeCodeOffset int
	rootCodeOffset   int
	actorCodeOffset  int
	sourceDataOffset int
	rootCallAt       int
	dataLEAAt        int
}

func (origin P68ActorBridgeOriginV3) BridgeCodeOffsetV3() int {
	return origin.bridgeCodeOffset
}

func (origin P68ActorBridgeOriginV3) RootCodeOffsetV3() int {
	return origin.rootCodeOffset
}

func (origin P68ActorBridgeOriginV3) ActorCodeOffsetV3() int {
	return origin.actorCodeOffset
}

func (origin P68ActorBridgeOriginV3) SourceDataOffsetV3() int {
	return origin.sourceDataOffset
}

// InspectP68ActorBridgeOriginV3 binds three closed native constructors to
// objects retained by this exact ordinary RTM link. It checks all bridge
// relocation fields and its same-image root CALL. It also checks the root
// and Actor owner stages' ordinary calls, deferred Memory call records and
// own-Data sites. Foreign TOBJ references to these private entries are denied.
// The deferred calls need final injected-target proof before image selection.
func InspectP68ActorBridgeOriginV3(
	result *Result,
	bridge *tobj.Object,
	root *tobj.Object,
	actor *tobj.Object,
) (P68ActorBridgeOriginV3, error) {
	var zero P68ActorBridgeOriginV3
	if result == nil || result.p68OriginLedgerV3 == nil ||
		result.p68OriginLedgerV3.image != result || bridge == nil || root == nil ||
		actor == nil || bridge == root || bridge == actor || root == actor {
		return zero, fmt.Errorf("P68 entry: retained RTM bridge origin is missing")
	}
	if err := trustedunits.ValidateActorRuntimeEntryBridgeObjectV2(bridge); err != nil {
		return zero, fmt.Errorf("P68 entry: bridge source: %w", err)
	}
	if err := trustedunits.ValidateActorRuntimeRootBootstrapObjectV2(root); err != nil {
		return zero, fmt.Errorf("P68 entry: root source: %w", err)
	}
	if err := trustedunits.ValidateActorTaskOwnerBootstrapObjectV2(actor); err != nil {
		return zero, fmt.Errorf("P68 entry: Actor owner source: %w", err)
	}
	ledger := result.p68OriginLedgerV3
	if err := ledger.validateCurrentV3(); err != nil {
		return zero, err
	}
	bridgePlacement, err := ledger.placementForV3(bridge)
	if err != nil {
		return zero, err
	}
	rootPlacement, err := ledger.placementForV3(root)
	if err != nil {
		return zero, err
	}
	actorPlacement, err := ledger.placementForV3(actor)
	if err != nil {
		return zero, err
	}
	bridgeEntry, err := p68UniqueCodeSymbolV2(
		bridge, trustedunits.ActorRuntimeEntryBridgeSymbolV2,
	)
	if err != nil {
		return zero, err
	}
	rootEntry, err := p68UniqueCodeSymbolV2(
		root, trustedunits.ActorRuntimeRootBootstrapSymbolV2,
	)
	if err != nil {
		return zero, err
	}
	actorEntry, err := p68UniqueCodeSymbolV2(
		actor, trustedunits.ActorTaskOwnerBootstrapSymbolV2,
	)
	if err != nil {
		return zero, err
	}
	if bridgeEntry.Offset != 0 || rootEntry.Offset != 0 || actorEntry.Offset != 0 ||
		len(bridge.Relocs) != 2 || len(bridge.Data) != 128 ||
		len(bridge.RData) != 0 || bridge.BSSBytes != 0 ||
		!p68ExactSectionBytesV3(result.Data, bridgePlacement.dataBase, bridge.Data) {
		return zero, fmt.Errorf("P68 entry: source extent or initial Data changed")
	}
	if err := p68MatchFinalCodeV2(result, bridge, uint64(bridgePlacement.codeBase)); err != nil {
		return zero, err
	}
	if err := p68MatchFinalCodeV2(result, root, uint64(rootPlacement.codeBase)); err != nil {
		return zero, err
	}
	if err := p68MatchFinalCodeV2(result, actor, uint64(actorPlacement.codeBase)); err != nil {
		return zero, err
	}
	if err := p68CheckActorBootstrapOrdinaryRelocsV3(result, root, rootPlacement); err != nil {
		return zero, err
	}
	if err := p68CheckActorBootstrapOrdinaryRelocsV3(result, actor, actorPlacement); err != nil {
		return zero, err
	}
	if err := p68CheckPrivateActorCallersV3(ledger, bridge, root); err != nil {
		return zero, err
	}
	dataReloc, callReloc := bridge.Relocs[0], bridge.Relocs[1]
	if dataReloc.Kind != tobj.RelocDataDisp32 || dataReloc.Name != "" ||
		dataReloc.Addend != 0 || callReloc.Kind != tobj.RelocCallRel32 ||
		callReloc.Name != trustedunits.ActorRuntimeRootBootstrapSymbolV2 ||
		callReloc.Addend != 0 || dataReloc.At < 3 || callReloc.At == 0 ||
		uint64(dataReloc.At)+4 > uint64(len(bridge.Code)) ||
		uint64(callReloc.At)+4 > uint64(len(bridge.Code)) ||
		bridge.Code[callReloc.At-1] != 0xe8 ||
		binary.LittleEndian.Uint32(bridge.Code[callReloc.At:callReloc.At+4]) != 0 {
		return zero, fmt.Errorf("P68 entry: bridge constructor relocation changed")
	}
	dataAt := bridgePlacement.codeBase + int(dataReloc.At)
	callAt := bridgePlacement.codeBase + int(callReloc.At)
	if !p68ExactSectionBytesV3(result.Text, dataAt-3,
		[]byte{0x48, 0x8d, 0x1d}) ||
		!p68ExactSectionBytesV3(result.Text, callAt-1, []byte{0xe8}) ||
		binary.LittleEndian.Uint32(result.Text[dataAt:dataAt+4]) != 0 ||
		p68UnexpectedActorBridgeDeferredV3(result, bridgePlacement, len(bridge.Code)) ||
		!p68OnlyActorBridgeDataRelocV3(result, bridgePlacement, len(bridge.Code),
			len(bridge.Data), dataAt) {
		return zero, fmt.Errorf("P68 entry: bridge final relocation inventory changed")
	}
	decoded := int64(callAt) + 4 + int64(int32(binary.LittleEndian.Uint32(
		result.Text[callAt:callAt+4],
	)))
	want := int64(rootPlacement.codeBase) + int64(rootEntry.Offset)
	if decoded != want || decoded < 0 || decoded >= int64(len(result.Text)) {
		return zero, fmt.Errorf("P68 entry: bridge CALL misses retained root Code")
	}
	return P68ActorBridgeOriginV3{
		bridgeCodeOffset: bridgePlacement.codeBase + int(bridgeEntry.Offset),
		rootCodeOffset:   rootPlacement.codeBase + int(rootEntry.Offset),
		actorCodeOffset:  actorPlacement.codeBase + int(actorEntry.Offset),
		sourceDataOffset: bridgePlacement.dataBase,
		rootCallAt:       callAt, dataLEAAt: dataAt,
	}, nil
}

func p68CheckActorBootstrapOrdinaryRelocsV3(
	result *Result,
	root *tobj.Object,
	placement p68ObjectPlacementV3,
) error {
	if result == nil || root == nil || result.runtimeTrustOrdinary == nil ||
		!p68ExactSectionBytesV3(result.Data, placement.dataBase, root.Data) {
		return fmt.Errorf("P68 entry: root ordinary Data or trust binding is absent")
	}
	expectedData := make(map[int]struct{})
	expectedDeferred := make(map[int]string)
	for _, relocation := range root.Relocs {
		at := placement.codeBase + int(relocation.At)
		if relocation.Addend != 0 || uint64(relocation.At)+4 > uint64(len(root.Code)) ||
			at < 1 || at+4 > len(result.Text) ||
			binary.LittleEndian.Uint32(root.Code[relocation.At:relocation.At+4]) != 0 {
			return fmt.Errorf("P68 entry: root relocation field is not exact")
		}
		switch relocation.Kind {
		case tobj.RelocDataDisp32:
			if relocation.Name != "" || relocation.At < 3 ||
				!p68ExactSectionBytesV3(root.Code, int(relocation.At)-3,
					[]byte{0x4c, 0x8d, 0x15}) ||
				!p68ExactSectionBytesV3(result.Text, at-3,
					[]byte{0x4c, 0x8d, 0x15}) ||
				binary.LittleEndian.Uint32(result.Text[at:at+4]) != 0 {
				return fmt.Errorf("P68 entry: root own-Data LEA changed")
			}
			if _, duplicate := expectedData[at]; duplicate {
				return fmt.Errorf("P68 entry: root own-Data LEA duplicated")
			}
			expectedData[at] = struct{}{}
		case tobj.RelocCallRel32:
			if relocation.Name == "" || relocation.At == 0 ||
				root.Code[relocation.At-1] != 0xe8 ||
				result.Text[at-1] != 0xe8 {
				return fmt.Errorf("P68 entry: root CALL opcode changed")
			}
			if target, ordinary := result.Symbols[relocation.Name]; ordinary {
				decoded := int64(at) + 4 + int64(int32(binary.LittleEndian.Uint32(
					result.Text[at:at+4],
				)))
				if decoded != int64(target) || target < 0 || target >= len(result.Text) {
					return fmt.Errorf("P68 entry: root ordinary CALL target changed")
				}
				continue
			}
			if _, trusted := result.runtimeTrustOrdinary.providerSymbols[relocation.Name]; !trusted ||
				binary.LittleEndian.Uint32(result.Text[at:at+4]) != 0 {
				return fmt.Errorf("P68 entry: root deferred CALL is not closed")
			}
			if _, duplicate := expectedDeferred[at]; duplicate {
				return fmt.Errorf("P68 entry: root deferred CALL duplicated")
			}
			expectedDeferred[at] = relocation.Name
		default:
			return fmt.Errorf("P68 entry: root relocation kind is not closed")
		}
	}
	seenData := make(map[int]struct{})
	for _, relocation := range result.DataRelocs {
		if !p68InSectionV3(relocation.At, placement.codeBase, len(root.Code)) {
			continue
		}
		if _, expected := expectedData[relocation.At]; !expected ||
			relocation.TargetOff != placement.dataBase {
			return fmt.Errorf("P68 entry: root final Data relocation changed")
		}
		if _, duplicate := seenData[relocation.At]; duplicate {
			return fmt.Errorf("P68 entry: root final Data relocation duplicated")
		}
		seenData[relocation.At] = struct{}{}
	}
	seenDeferred := make(map[int]struct{})
	for _, deferred := range result.runtimeTrustOrdinary.deferredCalls {
		if !p68InSectionV3(deferred.At, placement.codeBase, len(root.Code)) {
			continue
		}
		if expectedDeferred[deferred.At] != deferred.Name || deferred.Name == "" {
			return fmt.Errorf("P68 entry: root deferred target changed")
		}
		if _, duplicate := seenDeferred[deferred.At]; duplicate {
			return fmt.Errorf("P68 entry: root deferred CALL duplicated")
		}
		seenDeferred[deferred.At] = struct{}{}
	}
	if len(seenData) != len(expectedData) ||
		len(seenDeferred) != len(expectedDeferred) ||
		p68UnexpectedActorRootPrivateRelocV3(result, placement, len(root.Code)) ||
		p68UnexpectedTicketRelocationsV3(result, placement, len(root.Code),
			len(root.Data), -1) {
		return fmt.Errorf("P68 entry: root excluded relocation inventory changed")
	}
	return nil
}

func p68CheckPrivateActorCallersV3(
	ledger *p68OriginLedgerV3,
	bridge *tobj.Object,
	root *tobj.Object,
) error {
	bridgeRootCallAt := bridge.Relocs[1].At
	rootActorCallAt := uint32(0)
	for _, relocation := range root.Relocs {
		if relocation.Name != trustedunits.ActorTaskOwnerBootstrapSymbolV2 {
			continue
		}
		if rootActorCallAt != 0 || relocation.Kind != tobj.RelocCallRel32 ||
			relocation.At == 0 {
			return fmt.Errorf("P68 entry: Actor owner caller is not unique")
		}
		rootActorCallAt = relocation.At
	}
	if rootActorCallAt == 0 {
		return fmt.Errorf("P68 entry: Actor owner caller is absent")
	}
	rootCallCount, actorCallCount := 0, 0
	for _, entry := range ledger.entries {
		for _, relocation := range entry.object.Relocs {
			switch relocation.Name {
			case trustedunits.ActorRuntimeEntryBridgeSymbolV2,
				trustedunits.ActorRuntimeEntrySourceSymbolV2:
				return fmt.Errorf("P68 entry: foreign bridge or source reference")
			case trustedunits.ActorRuntimeRootBootstrapSymbolV2:
				if entry.object != bridge || relocation.Kind != tobj.RelocCallRel32 ||
					relocation.At != bridgeRootCallAt {
					return fmt.Errorf("P68 entry: foreign root-stage caller")
				}
				rootCallCount++
			case trustedunits.ActorTaskOwnerBootstrapSymbolV2:
				if entry.object != root || relocation.Kind != tobj.RelocCallRel32 ||
					relocation.At != rootActorCallAt {
					return fmt.Errorf("P68 entry: foreign Actor owner caller")
				}
				actorCallCount++
			}
		}
	}
	if rootCallCount != 1 || actorCallCount != 1 {
		return fmt.Errorf("P68 entry: private call inventory is incomplete")
	}
	return nil
}

func p68UnexpectedActorBridgeDeferredV3(
	result *Result,
	placement p68ObjectPlacementV3,
	codeBytes int,
) bool {
	if result.runtimeTrustOrdinary == nil {
		return true
	}
	for _, deferred := range result.runtimeTrustOrdinary.deferredCalls {
		if p68InSectionV3(deferred.At, placement.codeBase, codeBytes) {
			return true
		}
	}
	return p68UnexpectedActorRootPrivateRelocV3(result, placement, codeBytes)
}

func p68UnexpectedActorRootPrivateRelocV3(
	result *Result,
	placement p68ObjectPlacementV3,
	codeBytes int,
) bool {
	for _, at := range result.runtimeTrustOrdinary.deferredPrivateRoots {
		if p68InSectionV3(at, placement.codeBase, codeBytes) {
			return true
		}
	}
	return false
}

func p68OnlyActorBridgeDataRelocV3(
	result *Result,
	placement p68ObjectPlacementV3,
	codeBytes int,
	dataBytes int,
	wantAt int,
) bool {
	count := 0
	for _, relocation := range result.DataRelocs {
		if !p68InSectionV3(relocation.At, placement.codeBase, codeBytes) {
			continue
		}
		if relocation.At != wantAt || relocation.TargetOff != placement.dataBase {
			return false
		}
		count++
	}
	if count != 1 || p68UnexpectedTicketRelocationsV3(
		result, placement, codeBytes, dataBytes, -1,
	) {
		return false
	}
	return true
}
