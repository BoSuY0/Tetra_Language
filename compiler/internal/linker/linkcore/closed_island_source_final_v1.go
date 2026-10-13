package linkcore

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"

	"tetra_language/compiler/internal/backend/x64decode"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// These records are consistency inputs for a later closed-Island Auto link.
// They are not source credentials or runtime permits. The compiler must make
// Sources only from a fresh checked-source derivation; Generated entries must
// be retained at their actual constructor or selector return.
type ClosedIslandSourceObjectV1 struct {
	module      string
	object      *tobj.Object
	wire        []byte
	instruction x64obj.P68InstructionInventoryV3
}

type ClosedIslandGeneratedObjectV1 struct {
	object *tobj.Object
	wire   []byte
}

type ClosedIslandLinkOriginV1 struct {
	Sources   []ClosedIslandSourceObjectV1
	Generated []ClosedIslandGeneratedObjectV1
	// This checked selector controls diagnostic detail only, never admission.
	ExplicitMemoryRuntimeV2 bool
}

func closedIslandForeignPrivateCallDiagnosticV2(
	origin ClosedIslandLinkOriginV1, name string,
) error {
	if origin.ExplicitMemoryRuntimeV2 {
		return fmt.Errorf("closed Island source has a foreign private CALL %q", name)
	}
	return fmt.Errorf("closed Island source has a foreign private CALL")
}

func CaptureClosedIslandSourceObjectV1(
	module string,
	object *tobj.Object,
	wire []byte,
	instruction x64obj.P68InstructionInventoryV3,
) (ClosedIslandSourceObjectV1, error) {
	if object == nil || object.Module != module || len(wire) == 0 {
		return ClosedIslandSourceObjectV1{}, fmt.Errorf("closed Island source object identity is absent")
	}
	current, err := tobj.MarshalObject(object)
	if err != nil || !bytes.Equal(current, wire) {
		return ClosedIslandSourceObjectV1{}, fmt.Errorf(
			"closed Island source object wire changed: %v",
			err,
		)
	}
	return ClosedIslandSourceObjectV1{
		module: module, object: object, wire: bytes.Clone(wire),
		instruction: instruction,
	}, nil
}

func CaptureClosedIslandGeneratedObjectV1(
	object *tobj.Object,
) (ClosedIslandGeneratedObjectV1, error) {
	if object == nil {
		return ClosedIslandGeneratedObjectV1{}, fmt.Errorf("closed Island generated object is missing")
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return ClosedIslandGeneratedObjectV1{}, fmt.Errorf("closed Island generated object wire: %w", err)
	}
	return ClosedIslandGeneratedObjectV1{object: object, wire: bytes.Clone(wire)}, nil
}

func (source ClosedIslandSourceObjectV1) ObjectV1() *tobj.Object       { return source.object }
func (generated ClosedIslandGeneratedObjectV1) ObjectV1() *tobj.Object { return generated.object }

// CaptureClosedIslandGeneratedObjectV1 is deliberately callable for any TOBJ.
// Only the compiler's exact constructor-return call edge gives it an origin;
// the final observer below can check placement and mutation, not that origin.

// ValidateClosedIslandInputV1 binds the source prefix and generated suffix to
// the actual link argument order. The last object is the canonical full Memory
// provider. RTM-V1 removes that provider from ordinary placement and injects
// its trusted unit through a separate plan; it must never be assigned a false
// ordinary ledger placement.
func ValidateClosedIslandInputV1(objects []*tobj.Object, origin ClosedIslandLinkOriginV1) error {
	if len(origin.Sources) == 0 || len(origin.Generated) == 0 ||
		len(objects) != len(origin.Sources)+len(origin.Generated) {
		return fmt.Errorf("closed Island complete input inventory is absent")
	}
	seenObjects := make(map[*tobj.Object]bool, len(objects))
	seenModules := make(map[string]bool, len(objects))
	for index, object := range objects {
		if object == nil || seenObjects[object] || seenModules[object.Module] {
			return fmt.Errorf("closed Island input object or module is duplicated")
		}
		seenObjects[object], seenModules[object.Module] = true, true
		var copied []byte
		if index < len(origin.Sources) {
			source := origin.Sources[index]
			if source.object != object || source.module != object.Module {
				return fmt.Errorf("closed Island source input order changed at %d", index)
			}
			copied = source.wire
		} else {
			generated := origin.Generated[index-len(origin.Sources)]
			if generated.object != object {
				return fmt.Errorf("closed Island generated input order changed at %d", index)
			}
			copied = generated.wire
		}
		current, err := tobj.MarshalObject(object)
		if err != nil || !bytes.Equal(current, copied) {
			return fmt.Errorf("closed Island input wire changed at %d: %v", index, err)
		}
		if index < len(objects)-1 {
			for _, symbol := range object.Symbols {
				if strings.HasPrefix(symbol.Name, runtimeabi.MemoryRuntimeV1SymbolPrefix) {
					return fmt.Errorf("closed Island nonfinal input defines a Memory provider symbol")
				}
			}
		}
	}
	if !isExactMemoryRuntimeV2FullProviderV1(objects[len(objects)-1]) {
		return fmt.Errorf("closed Island final full Memory provider is not canonical")
	}
	return nil
}

// ObserveClosedIslandSourceFinalV1 adds a source-object restriction to the
// existing Standalone RTM-V1 result. It has no permit or admission output. The
// caller must pass addresses derived from the same ELF layout it will write.
// It does not claim whole-RX coverage or validate generated constructors.
func ObserveClosedIslandSourceFinalV1(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	origin ClosedIslandLinkOriginV1,
	codeVAddr, rdataVAddr, dataVAddr uint64,
) error {
	if result == nil || linked == nil ||
		linked.Profile != runtimeobjecttrust.ProfileStandalone ||
		!linked.OriginRegistryClosed || result.runtimeTrustOrdinary == nil ||
		result.p68OriginLedgerV3 == nil ||
		len(origin.Sources) == 0 || len(origin.Generated) == 0 ||
		!isExactMemoryRuntimeV2FullProviderV1(origin.Generated[len(origin.Generated)-1].object) {
		return fmt.Errorf("closed Island final trust transaction is incomplete")
	}
	if codeVAddr > math.MaxInt64 || rdataVAddr > math.MaxInt64 ||
		dataVAddr > math.MaxInt64 ||
		uint64(len(linked.Code)) > math.MaxInt64-codeVAddr ||
		uint64(len(linked.RData)) > math.MaxInt64-rdataVAddr ||
		uint64(len(linked.Data)) > math.MaxInt64-dataVAddr {
		return fmt.Errorf("closed Island final section address overflows")
	}
	ledger := result.p68OriginLedgerV3
	if err := ledger.validateCurrentV3(); err != nil {
		return err
	}
	ordinary := make([]*tobj.Object, 0, len(origin.Sources)+len(origin.Generated)-1)
	for _, source := range origin.Sources {
		ordinary = append(ordinary, source.object)
	}
	for _, generated := range origin.Generated[:len(origin.Generated)-1] {
		ordinary = append(ordinary, generated.object)
	}
	if len(ordinary) != len(ledger.entries) {
		return fmt.Errorf("closed Island ordinary placement count changed")
	}
	for _, object := range ordinary {
		if object == nil {
			return fmt.Errorf("closed Island ordinary source is missing")
		}
	}
	sort.Slice(ordinary, func(i, j int) bool { return ordinary[i].Module < ordinary[j].Module })
	for index, object := range ordinary {
		entry := ledger.entries[index]
		if object == nil || entry.object != object ||
			(index > 0 && ordinary[index-1].Module == object.Module) {
			return fmt.Errorf("closed Island ordinary placement order or module changed")
		}
	}
	for _, source := range origin.Sources {
		placement, err := ledger.placementForV3(source.object)
		if err != nil {
			return err
		}
		if err := observeClosedIslandPlacedSourceV1(
			result, linked, origin, source, placement,
			codeVAddr, rdataVAddr, dataVAddr,
		); err != nil {
			return err
		}
	}
	return nil
}

func observeClosedIslandPlacedSourceV1(
	result *Result,
	linked *RuntimeTrustLinkOutputV1,
	origin ClosedIslandLinkOriginV1,
	source ClosedIslandSourceObjectV1,
	placement p68ObjectPlacementV3,
	codeVAddr, rdataVAddr, dataVAddr uint64,
) error {
	object := source.object
	if object == nil || object.Module != source.module ||
		len(object.Code) == 0 ||
		placement.codeBase < 0 ||
		placement.codeBase > len(linked.Code) ||
		len(object.Code) > len(linked.Code)-placement.codeBase {
		return fmt.Errorf("closed Island source Code placement is missing")
	}
	currentWire, err := tobj.MarshalObject(object)
	if err != nil || !bytes.Equal(currentWire, source.wire) {
		return fmt.Errorf("closed Island source wire changed: %v", err)
	}
	if len(source.instruction.IndirectSitesV3()) != 0 ||
		len(source.instruction.CodeAddressSitesV3()) != 0 {
		return fmt.Errorf("closed Island source has unresolved indirect or Code-address authority")
	}
	if len(object.Data) != 0 &&
		(placement.dataBase < 0 || placement.dataBase > len(linked.Data) ||
			len(object.Data) > len(linked.Data)-placement.dataBase ||
			!bytes.Equal(linked.Data[placement.dataBase:placement.dataBase+len(object.Data)], object.Data)) {
		return fmt.Errorf("closed Island source Data changed after placement")
	}
	if len(object.RData) != 0 &&
		(placement.rdataBase < 0 || placement.rdataBase > len(linked.RData) ||
			len(object.RData) > len(linked.RData)-placement.rdataBase ||
			!bytes.Equal(
				linked.RData[placement.rdataBase:placement.rdataBase+len(object.RData)],
				object.RData,
			)) {
		return fmt.Errorf("closed Island source RData changed after placement")
	}
	expected := bytes.Clone(object.Code)
	used := make(map[int]bool, len(object.Relocs))
	for _, reloc := range object.Relocs {
		at := int(reloc.At)
		if at < 0 || at > len(expected)-4 || used[at] {
			return fmt.Errorf("closed Island source relocation field is invalid")
		}
		used[at] = true
		globalAt := placement.codeBase + at
		var target int64
		var absolute bool
		switch reloc.Kind {
		case tobj.RelocCallRel32:
			if reloc.Name == "" || reloc.Addend != 0 ||
				closedIslandSourceInstructionFieldV1(object.Code, at, x64decode.OpCALL) != nil ||
				!closedIslandSourceDirectWitnessV1(source.instruction, at-1) {
				return fmt.Errorf("closed Island source CALL field is not witnessed")
			}
			if symbol, ok := result.runtimeTrustOrdinary.providerSymbols[reloc.Name]; ok {
				if !closedIslandAllowedProviderCallV1(reloc.Name) {
					return closedIslandForeignPrivateCallDiagnosticV2(origin, reloc.Name)
				}
				if !closedIslandDeferredCallV1(result.runtimeTrustOrdinary, globalAt, reloc.Name) {
					return fmt.Errorf("closed Island private CALL has no selected provider binding")
				}
				target = int64(linked.Layout.ProviderCodeOffset) + int64(symbol.Offset)
				if linked.Layout.ProviderCodeOffset < 0 ||
					linked.Layout.CoordinatorCodeOffset <= linked.Layout.ProviderCodeOffset ||
					target < int64(linked.Layout.ProviderCodeOffset) ||
					target >= int64(linked.Layout.CoordinatorCodeOffset) ||
					target >= int64(len(linked.Code)) {
					return fmt.Errorf("closed Island private CALL target is outside selected provider Code")
				}
			} else {
				if strings.HasPrefix(reloc.Name, "__tetra_") &&
					!closedIslandAllowedProviderCallV1(reloc.Name) {
					return closedIslandForeignPrivateCallDiagnosticV2(origin, reloc.Name)
				}
				ordinaryTarget, ok := result.Symbols[reloc.Name]
				if !ok {
					return fmt.Errorf("closed Island source CALL target is absent")
				}
				if !closedIslandOrdinaryCallOriginV1(result, origin, reloc.Name, ordinaryTarget) {
					return fmt.Errorf("closed Island source CALL has no exact placed target owner")
				}
				target = int64(ordinaryTarget)
			}
		case tobj.RelocRDataDisp32:
			if reloc.Name != "" ||
				closedIslandSourceInstructionFieldV1(object.Code, at, x64decode.OpLEA) != nil {
				return fmt.Errorf("closed Island source RData field is not a known LEA")
			}
			offset, err := resolveRDataTarget(result, object, placement.rdataBase, reloc)
			if err != nil {
				return err
			}
			target = int64(rdataVAddr) + int64(offset)
			absolute = true
		case tobj.RelocDataDisp32:
			if reloc.Name != "" ||
				closedIslandSourceInstructionFieldV1(object.Code, at, x64decode.OpLEA) != nil {
				return fmt.Errorf("closed Island source Data field is not a known LEA")
			}
			offset, err := resolveDataTarget(result, object, placement.dataBase, reloc)
			if err != nil {
				return err
			}
			target = int64(dataVAddr) + int64(offset)
			absolute = true
		default:
			return fmt.Errorf("closed Island source relocation kind %d is unproved", reloc.Kind)
		}
		from := int64(globalAt) + 4
		if absolute {
			if codeVAddr > math.MaxInt64 || uint64(globalAt)+4 > math.MaxInt64-codeVAddr {
				return fmt.Errorf("closed Island source Code address overflows")
			}
			from += int64(codeVAddr)
		}
		delta := target - from
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return fmt.Errorf("closed Island source relocation target exceeds disp32")
		}
		binary.LittleEndian.PutUint32(expected[at:at+4], uint32(int32(delta)))
	}
	actual := linked.Code[placement.codeBase : placement.codeBase+len(object.Code)]
	if !bytes.Equal(actual, expected) {
		return fmt.Errorf("closed Island final source Code differs outside exact patches")
	}
	base := codeVAddr + uint64(placement.codeBase)
	final, err := inventoryP68FinalCodeExtentV3(actual, base)
	if err != nil {
		return err
	}
	if len(final.indirect) != 0 || len(final.transfers) != len(source.instruction.DirectSitesV3()) {
		return fmt.Errorf("closed Island final source control inventory changed")
	}
	for _, direct := range source.instruction.DirectSitesV3() {
		found := false
		for _, transfer := range final.transfers {
			if transfer.at == base+uint64(direct.AtV3()) && transfer.op == direct.OpV3() {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("closed Island direct source edge disappeared")
		}
	}
	return nil
}

func closedIslandSourceInstructionFieldV1(code []byte, at int, op x64decode.Op) error {
	for start := 0; start < len(code); {
		inst, err := x64decode.Decode(code[start:])
		if err != nil || inst.Len <= 0 || inst.Len > len(code)-start {
			return fmt.Errorf("closed Island source has undecodable Code")
		}
		if start+inst.PCRelOff == at && inst.PCRel == 4 && inst.Op == op {
			if op == x64decode.OpCALL {
				if _, ok := inst.Args[0].Relative(); ok {
					return nil
				}
			} else if op == x64decode.OpLEA {
				if _, ok := inst.Args[1].RIPMemory(); ok {
					return nil
				}
			}
		}
		start += inst.Len
	}
	return fmt.Errorf("closed Island source patch is not an exact instruction field")
}

func closedIslandSourceDirectWitnessV1(inventory x64obj.P68InstructionInventoryV3, at int) bool {
	for _, site := range inventory.DirectSitesV3() {
		if site.AtV3() == at && site.OpV3() == x64decode.OpCALL {
			return true
		}
	}
	return false
}

func closedIslandDeferredCallV1(binding *runtimeTrustOrdinaryBindingV1, at int, name string) bool {
	if binding == nil {
		return false
	}
	for _, call := range binding.deferredCalls {
		if call.At == at && call.Name == name {
			return true
		}
	}
	return false
}

func closedIslandAllowedProviderCallV1(name string) bool {
	switch name {
	case runtimeabi.MemoryRuntimeIslandNewV2Symbol,
		runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol,
		runtimeabi.MemoryRuntimeIslandMakeV2Symbol,
		runtimeabi.MemoryRuntimeIslandResetV2Symbol,
		runtimeabi.MemoryRuntimeIslandDropV2Symbol,
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol:
		return true
	default:
		return false
	}
}

func closedIslandOrdinaryCallOriginV1(
	result *Result, origin ClosedIslandLinkOriginV1,
	name string, target int,
) bool {
	if result == nil || result.p68OriginLedgerV3 == nil {
		return false
	}
	match := 0
	check := func(object *tobj.Object, generated bool) {
		if object == nil {
			return
		}
		for _, symbol := range object.Symbols {
			if symbol.Name != name || symbol.Section != tobj.SymbolSectionCodeV1 {
				continue
			}
			if runtimeabi.IsIslandPrivateSymbolV2(name) &&
				(!generated || !isExactIslandConsumerV2(object)) {
				continue
			}
			placement, err := result.p68OriginLedgerV3.placementForV3(object)
			if err == nil && placement.codeBase+int(symbol.Offset) == target {
				match++
			}
		}
	}
	for _, source := range origin.Sources {
		check(source.object, false)
	}
	for _, generated := range origin.Generated[:len(origin.Generated)-1] {
		check(generated.object, true)
	}
	return match == 1
}
