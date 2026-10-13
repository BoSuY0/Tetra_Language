package linkcore

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/internal/strictjson"
)

// These are detached ordinary placement facts. They convey no RTM role,
// constructor origin, final Code origin or admission capability.
type ActorRetainedNativeSourcePlacementV3 struct {
	CodeOffset, CodeBytes, RDataOffset, RDataBytes, DataOffset, DataBytes int
	BSSOffset, BSSBytes, BSSAlign                                         int
}

type ActorRetainedNativeDeferredPublicReferenceV3 struct {
	SourceIndex uint32
	At          int
	Kind        tobj.RelocKind
	Name        string
}

// ActorRetainedNativeUnboundPlacementV3 is an inert ordinary link. Its
// private legacy binding has no V1 plan and cannot be consumed by LinkV1.
// Only a separately source-authenticated sibling can compare these facts.
type ActorRetainedNativeUnboundPlacementV3 struct {
	result                 *Result
	objects                []*tobj.Object
	full                   *tobj.Object
	roots                  []tobj.ObjectRequirementProfileV1
	placements             []ActorRetainedNativeSourcePlacementV3
	public                 []ActorRetainedNativeDeferredPublicReferenceV3
	reserved               map[string]tobj.Symbol
	prefixBytes            uint32
	wire                   []byte
	inputWires             [][]byte
	fullWire               []byte
	rootWire, reservedWire []byte
}

// This helper accepts ordinary data only. It does not accept trusted units,
// manifests, native gates, target maps or authority flags. Its success is
// never evidence of native authority. The exact full-Memory hash check is the
// existing compiler-owned isExactMemoryRuntimeV2FullProviderV1 identity; the
// final sibling must independently replay the genuine producer/root.
func LinkActorRetainedNativeUnboundPlacementV3(
	objects []*tobj.Object,
	originalFullMemory *tobj.Object,
	roots []tobj.ObjectRequirementProfileV1,
	entryReservationBytes uint32,
) (*ActorRetainedNativeUnboundPlacementV3, error) {
	if len(objects) == 0 || originalFullMemory == nil ||
		!isExactMemoryRuntimeV2FullProviderV1(originalFullMemory) ||
		entryReservationBytes < 6 || entryReservationBytes > 64<<10 {
		return nil, fmt.Errorf("retained native placement: exact ordinary inputs or reservation absent")
	}
	fullWire, err := tobj.MarshalObject(originalFullMemory)
	if err != nil {
		return nil, err
	}
	full, err := tobj.ParseObject(bytes.Clone(fullWire))
	if err != nil || !isExactMemoryRuntimeV2FullProviderV1(full) {
		return nil, fmt.Errorf("retained native placement: full-Memory alias break failed: %v", err)
	}
	privateObjects := make([]*tobj.Object, len(objects))
	wires := make([][]byte, len(objects))
	for index, object := range objects {
		if object == nil || isExactMemoryRuntimeV2FullProviderV1(object) {
			return nil, fmt.Errorf("retained native placement: ordinary provider was not excluded")
		}
		wire, err := tobj.MarshalObject(object)
		if err != nil {
			return nil, err
		}
		privateObjects[index], err = tobj.ParseObject(bytes.Clone(wire))
		if err != nil {
			return nil, err
		}
		wires[index] = bytes.Clone(wire)
		for _, reloc := range object.Relocs {
			if reloc.Name == runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 {
				return nil, fmt.Errorf("retained native placement: private-root transform is not authorized")
			}
		}
	}
	reserved := make(map[string]tobj.Symbol, 18)
	for _, name := range runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols() {
		var found *tobj.Symbol
		for index := range full.Symbols {
			symbol := &full.Symbols[index]
			if symbol.Name != name {
				continue
			}
			if found != nil {
				return nil, fmt.Errorf("retained native placement: duplicate full-provider public symbol")
			}
			found = symbol
		}
		if found == nil || found.Section != tobj.SymbolSectionCodeV1 || !found.HasSignature ||
			!found.HasContractDigest || uint64(found.Offset) >= uint64(len(full.Code)) {
			return nil, fmt.Errorf("retained native placement: exact public symbol %q absent", name)
		}
		reserved[name] = *found
	}
	if len(reserved) != 18 {
		return nil, fmt.Errorf("retained native placement: public reservation is not the fixed18")
	}
	privateRoots := make([]tobj.ObjectRequirementProfileV1, len(roots), len(roots)+1)
	for index, root := range roots {
		if err := tobj.ValidateObjectRequirementProfileV1(root); err != nil {
			return nil, err
		}
		privateRoots[index] = tobj.CloneObjectRequirementProfileV1(root)
	}
	privateRoots = append(privateRoots, tobj.CloneObjectRequirementProfileV1(*full.RequirementProfile))
	prefix := make([]byte, int(entryReservationBytes))
	for at := range prefix {
		prefix[at] = 0xcc
	}
	copy(prefix, []byte{0x0f, 0x0b, 0, 0, 0, 0})
	// Reuse ordinary placement, exclusion, duplicate and relocation checks.
	// No invocation, role permit or RuntimeTrustPlanV1 is made here.
	binding := &runtimeTrustOrdinaryBindingV1{providerSymbols: reserved}
	result, err := linkX64ObjectsV1(privateObjects, privateRoots, binding, false,
		"__rtm_actor_retained_native_fatal_main_v3", prefix, 2, 0, 0)
	if err != nil {
		return nil, err
	}
	if result.p68OriginLedgerV3 == nil || len(binding.deferredPrivateRoots) != 0 ||
		len(result.IATRelocs) != 0 || len(result.ImportCalls) != 0 || result.hasPrivateMemrtRoot {
		return nil, fmt.Errorf(
			"retained native placement: unresolved private root/import or source ledger",
		)
	}
	placements := make([]ActorRetainedNativeSourcePlacementV3, len(privateObjects))
	var public []ActorRetainedNativeDeferredPublicReferenceV3
	for index, object := range privateObjects {
		p, err := result.p68OriginLedgerV3.placementForV3(object)
		if err != nil {
			return nil, err
		}
		placements[index] = ActorRetainedNativeSourcePlacementV3{
			CodeOffset:  p.codeBase,
			CodeBytes:   len(object.Code),
			RDataOffset: p.rdataBase,
			RDataBytes:  len(object.RData),
			DataOffset:  p.dataBase,
			DataBytes:   len(object.Data),
			BSSOffset:   p.bssBase,
			BSSBytes:    int(object.BSSBytes),
		}
		if object.BSSBytes != 0 {
			placements[index].BSSAlign, err = tobj.SectionAlignment(object.BSSAlign)
			if err != nil {
				return nil, err
			}
		}
		for _, reloc := range object.Relocs {
			if _, ok := reserved[reloc.Name]; !ok {
				continue
			}
			at := p.codeBase + int(reloc.At)
			if at < int(entryReservationBytes) || at+4 > len(result.Text) ||
				binary.LittleEndian.Uint32(result.Text[at:at+4]) != 0 {
				return nil, fmt.Errorf("retained native placement: public reference is already bound")
			}
			public = append(
				public,
				ActorRetainedNativeDeferredPublicReferenceV3{
					SourceIndex: uint32(index),
					At:          at,
					Kind:        reloc.Kind,
					Name:        reloc.Name,
				},
			)
		}
	}
	if len(public) != len(binding.deferredCalls) {
		return nil, fmt.Errorf("retained native placement: public reference cardinality differs")
	}
	for _, deferred := range binding.deferredCalls {
		found := 0
		for _, ref := range public {
			if ref.At == deferred.At && ref.Name == deferred.Name {
				found++
			}
		}
		if found != 1 {
			return nil, fmt.Errorf("retained native placement: public reference differs or aliases")
		}
	}
	wire, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	rootWire, err := json.Marshal(privateRoots)
	if err != nil {
		return nil, err
	}
	reservedWire, err := json.Marshal(reserved)
	if err != nil {
		return nil, err
	}
	placement := &ActorRetainedNativeUnboundPlacementV3{
		result: result, objects: privateObjects, full: full, roots: privateRoots, placements: placements,
		public: public, reserved: reserved, prefixBytes: entryReservationBytes,
		wire: bytes.Clone(wire), inputWires: wires, fullWire: bytes.Clone(fullWire),
		rootWire: bytes.Clone(rootWire), reservedWire: bytes.Clone(reservedWire),
	}
	if err := placement.VerifyUnboundV3(); err != nil {
		return nil, err
	}
	return placement, nil
}

func (placement *ActorRetainedNativeUnboundPlacementV3) VerifyUnboundV3() error {
	if placement == nil || placement.result == nil || placement.result.p68OriginLedgerV3 == nil ||
		placement.result.runtimeTrustOrdinary == nil ||
		placement.result.runtimeTrustOrdinary.plan != nil ||
		len(
			placement.objects,
		) != len(
			placement.placements,
		) || len(placement.objects) != len(placement.inputWires) {
		return fmt.Errorf("retained native placement: inert source state absent")
	}
	if err := placement.result.p68OriginLedgerV3.validateCurrentV3(); err != nil {
		return err
	}
	current, err := json.Marshal(placement.result)
	if err != nil || !bytes.Equal(current, placement.wire) {
		return fmt.Errorf("retained native placement: complete ordinary output changed")
	}
	full, err := tobj.MarshalObject(placement.full)
	if err != nil || !bytes.Equal(full, placement.fullWire) ||
		!isExactMemoryRuntimeV2FullProviderV1(placement.full) {
		return fmt.Errorf("retained native placement: original full-Memory source changed")
	}
	binding := placement.result.runtimeTrustOrdinary
	rootWire, err := json.Marshal(placement.roots)
	if err != nil || !bytes.Equal(rootWire, placement.rootWire) {
		return fmt.Errorf("retained native placement: ordinary requirement roots changed")
	}
	reservedWire, err := json.Marshal(binding.providerSymbols)
	if err != nil || !bytes.Equal(reservedWire, placement.reservedWire) {
		return fmt.Errorf("retained native placement: reserved public18 changed")
	}
	if !reflect.DeepEqual(binding.providerSymbols, placement.reserved) ||
		len(binding.providerSymbols) != 18 ||
		len(binding.deferredPrivateRoots) != 0 ||
		len(binding.deferredCalls) != len(placement.public) {
		return fmt.Errorf("retained native placement: private ordinary reservation changed")
	}
	var expectedPublic []ActorRetainedNativeDeferredPublicReferenceV3
	for index, object := range placement.objects {
		wire, err := tobj.MarshalObject(object)
		if err != nil || !bytes.Equal(wire, placement.inputWires[index]) {
			return fmt.Errorf("retained native placement: source copy changed")
		}
		p, err := placement.result.p68OriginLedgerV3.placementForV3(object)
		if err != nil {
			return err
		}
		stored := placement.placements[index]
		if stored.CodeOffset != p.codeBase ||
			stored.RDataOffset != p.rdataBase ||
			stored.DataOffset != p.dataBase ||
			stored.BSSOffset != p.bssBase || stored.CodeBytes != len(object.Code) ||
			stored.RDataBytes != len(object.RData) ||
			stored.DataBytes != len(object.Data) ||
			stored.BSSBytes != int(object.BSSBytes) {
			return fmt.Errorf("retained native placement: captured source interval changed")
		}
		if object.BSSBytes != 0 {
			align, err := tobj.SectionAlignment(object.BSSAlign)
			if err != nil || align != stored.BSSAlign {
				return fmt.Errorf("retained native placement: BSS alignment changed: %v", err)
			}
		} else if stored.BSSAlign != 0 {
			return fmt.Errorf("retained native placement: empty source acquired BSS alignment")
		}
		for _, relocation := range object.Relocs {
			if _, ok := placement.reserved[relocation.Name]; !ok {
				continue
			}
			expectedPublic = append(expectedPublic, ActorRetainedNativeDeferredPublicReferenceV3{
				SourceIndex: uint32(
					index,
				),
				At:   p.codeBase + int(relocation.At),
				Kind: relocation.Kind,
				Name: relocation.Name,
			})
		}
	}
	if !reflect.DeepEqual(expectedPublic, placement.public) {
		return fmt.Errorf(
			"retained native placement: complete deferred source/offset/kind/name inventory changed",
		)
	}
	if len(placement.result.Text) < int(placement.prefixBytes) ||
		!bytes.Equal(placement.result.Text[:2], []byte{0x0f, 0x0b}) {
		return fmt.Errorf("retained native placement: reservation is callable")
	}
	for _, ref := range placement.public {
		if ref.At < int(placement.prefixBytes) || ref.At+4 > len(placement.result.Text) ||
			binary.LittleEndian.Uint32(placement.result.Text[ref.At:ref.At+4]) != 0 {
			return fmt.Errorf("retained native placement: deferred public reference armed")
		}
		found := 0
		for _, d := range binding.deferredCalls {
			if ref.At == d.At && ref.Name == d.Name {
				found++
			}
		}
		if found != 1 {
			return fmt.Errorf("retained native placement: deferred reference changed")
		}
	}
	return nil
}

func (placement *ActorRetainedNativeUnboundPlacementV3) ResultViewV3() (*Result, error) {
	if err := placement.VerifyUnboundV3(); err != nil {
		return nil, err
	}
	return decodeActorRetainedNativeResultViewV4(placement.wire)
}

func decodeActorRetainedNativeResultViewV4(wire []byte) (*Result, error) {
	var result Result
	if err := strictjson.Decode(wire, &result, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	// JSON omits all private ledgers, bindings and object pointers.
	return &result, nil
}

func (
	placement *ActorRetainedNativeUnboundPlacementV3,
) PlacementsV3() ([]ActorRetainedNativeSourcePlacementV3, error) {
	if err := placement.VerifyUnboundV3(); err != nil {
		return nil, err
	}
	return append([]ActorRetainedNativeSourcePlacementV3(nil), placement.placements...), nil
}

func (placement *ActorRetainedNativeUnboundPlacementV3) DeferredPublicReferencesV3() (
	[]ActorRetainedNativeDeferredPublicReferenceV3,
	error,
) {
	if err := placement.VerifyUnboundV3(); err != nil {
		return nil, err
	}
	return append([]ActorRetainedNativeDeferredPublicReferenceV3(nil), placement.public...), nil
}

func (placement *ActorRetainedNativeUnboundPlacementV3) OrdinaryOutputDigestV3() ([32]byte, error) {
	if err := placement.VerifyUnboundV3(); err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(placement.wire), nil
}
