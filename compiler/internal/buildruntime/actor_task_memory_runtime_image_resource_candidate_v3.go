package buildruntime

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/execkernel"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ActorRuntimeImageResourceGetterSymbolV3       = "__rtm_actor_runtime_image_resource_get_v3"
	ActorRuntimeImageResourceRecordSymbolV3       = "__rtm_actor_runtime_image_resource_record_v3"
	ActorRuntimeImageResourceMemoryReturnSymbolV3 = "__memrt_actor_runtime_image_resource_" +
		"get_return_candidate_v2"
	actorRuntimeImageResourceMagicV3       uint64 = 0x000033494d525441
	actorRuntimeImageResourceRecordBytesV3        = 192
)

const actorRuntimeImageStaticPolicyPreimageV3 = "domain=domain:process\nplacement=static\ngrade=" +
	"M2\nlifetime=image\ncredit=none\n"

// This row describes static process-image accounting. It grants no reclaim,
// join, reader, FD, or charge authority. The closed final image must prove the
// exact source, placement, nonalias and canonical report before it binds the
// getter CALL or its expected return. No final address or output hash is stored
// here, and no row byte is patched after source authentication.
//
// RData bytes: magic0, version8, recordBytes16, sourceKind24, sourceIndex32,
// logical40, physical48, zeroTail56, alignment64, imageLifetime72,
// sourceWireSHA80..111, nativeOriginContract112..143, staticPolicy144..175,
// reserved176..191. All scalar fields are little-endian full uint64.
type ActorRuntimeImageResourceEntrySiteV3 struct {
	EntryOffset                         uint32
	ExpectedContinuationImmediateOffset uint32
	OwnEntryLEADisplacementOffset       uint32
	RecordAddressLEADisplacementOffset  uint32
}

// No caller object, row, digest, placement, address, or site enters this value.
// The constructor emits the getter and row from the actual fixed reactor.
type ActorTaskMemoryRuntimeImageResourceSourceV3 struct {
	wire []byte
	site ActorRuntimeImageResourceEntrySiteV3
}

func BuildActorTaskMemoryRuntimeImageResourceSourceV3() (
	*ActorTaskMemoryRuntimeImageResourceSourceV3,
	error,
) {
	object, site, err := buildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		return nil, err
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return &ActorTaskMemoryRuntimeImageResourceSourceV3{wire: wire, site: site}, nil
}

func (source *ActorTaskMemoryRuntimeImageResourceSourceV3) VerifyV3() error {
	if source == nil {
		return fmt.Errorf("Actor native image resource source v3: absent")
	}
	want, site, err := buildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		return err
	}
	wire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(source.wire, wire) || source.site != site {
		return fmt.Errorf("Actor native image resource source v3: complete constructor changed")
	}
	return nil
}

func (source *ActorTaskMemoryRuntimeImageResourceSourceV3) ObjectV3() (*tobj.Object, error) {
	if err := source.VerifyV3(); err != nil {
		return nil, err
	}
	return tobj.ParseObject(append([]byte(nil), source.wire...))
}

func (
	source *ActorTaskMemoryRuntimeImageResourceSourceV3,
) EntrySitesV3() ([]ActorRuntimeImageResourceEntrySiteV3, error) {
	if err := source.VerifyV3(); err != nil {
		return nil, err
	}
	return []ActorRuntimeImageResourceEntrySiteV3{source.site}, nil
}

// Replay validation of a detached object is descriptive. Only the opaque
// construction and final private image proof can take part in binding.
func ValidateActorTaskMemoryRuntimeImageResourceSourceV3(object *tobj.Object) error {
	want, _, err := buildActorTaskMemoryRuntimeImageResourceSourceV3()
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(object)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("Actor native image resource source v3: detached source changed")
	}
	return nil
}

// The private variant is selected only by the two fixed noarg constructors.
// It is not an origin input, caller policy or post-emission digest replacement.
// The legacy branch must reproduce the captured complete predecessor wire.
type actorRuntimeImageResourceVariantV3 uint8

const (
	actorRuntimeImageResourceLegacyV3 actorRuntimeImageResourceVariantV3 = iota + 1
	actorRuntimeImageResourceProcessV4
)

const (
	ActorRuntimeProcessImageResourceGetterSymbolV4 = "__rtm_actor_runtime_process_image_" +
		"resource_get_v4"
	ActorRuntimeProcessImageResourceRecordSymbolV4 = "__rtm_actor_runtime_process_image_" +
		"resource_record_v4"
	ActorRuntimeProcessImageResourceMemoryReturnSymbolV4 = "__memrt_actor_runtime_process_image_" +
		"resource_get_return_candidate_v3"
)

type ActorRuntimeProcessImageResourceEntrySiteV4 struct {
	EntryOffset                         uint32
	ExpectedContinuationImmediateOffset uint32
	OwnEntryLEADisplacementOffset       uint32
	RecordAddressLEADisplacementOffset  uint32
}

type ActorTaskMemoryRuntimeProcessImageResourceSourceV4 struct {
	wire []byte
	site ActorRuntimeProcessImageResourceEntrySiteV4
}

func actorRuntimeProcessImageResourceSiteV4(
	site ActorRuntimeImageResourceEntrySiteV3,
) ActorRuntimeProcessImageResourceEntrySiteV4 {
	return ActorRuntimeProcessImageResourceEntrySiteV4{
		site.EntryOffset,
		site.ExpectedContinuationImmediateOffset,
		site.OwnEntryLEADisplacementOffset,
		site.RecordAddressLEADisplacementOffset,
	}
}

// This constructor uses the genuine fixed ProcessImage reactor, not a caller
// object, digest, report, address, row or target list. Its getter stays unbound.
func BuildActorTaskMemoryRuntimeProcessImageResourceSourceV4() (
	*ActorTaskMemoryRuntimeProcessImageResourceSourceV4,
	error,
) {
	object, site, err := buildActorTaskMemoryRuntimeImageResourceVariantV3(
		actorRuntimeImageResourceProcessV4,
	)
	if err != nil {
		return nil, err
	}
	wire, err := tobj.MarshalObject(object)
	if err != nil {
		return nil, err
	}
	return &ActorTaskMemoryRuntimeProcessImageResourceSourceV4{
		wire: wire,
		site: actorRuntimeProcessImageResourceSiteV4(site),
	}, nil
}

func (source *ActorTaskMemoryRuntimeProcessImageResourceSourceV4) VerifyV4() error {
	if source == nil {
		return fmt.Errorf("Actor process-image resource source v4: absent")
	}
	want, site, err := buildActorTaskMemoryRuntimeImageResourceVariantV3(
		actorRuntimeImageResourceProcessV4,
	)
	if err != nil {
		return err
	}
	wire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(source.wire, wire) || source.site != actorRuntimeProcessImageResourceSiteV4(site) {
		return fmt.Errorf("Actor process-image resource source v4: complete constructor changed")
	}
	return nil
}

func (source *ActorTaskMemoryRuntimeProcessImageResourceSourceV4) ObjectV4() (*tobj.Object, error) {
	if err := source.VerifyV4(); err != nil {
		return nil, err
	}
	return tobj.ParseObject(append([]byte(nil), source.wire...))
}

func (
	source *ActorTaskMemoryRuntimeProcessImageResourceSourceV4,
) EntrySitesV4() ([]ActorRuntimeProcessImageResourceEntrySiteV4, error) {
	if err := source.VerifyV4(); err != nil {
		return nil, err
	}
	return []ActorRuntimeProcessImageResourceEntrySiteV4{source.site}, nil
}

func ValidateActorTaskMemoryRuntimeProcessImageResourceSourceV4(object *tobj.Object) error {
	want, _, err := buildActorTaskMemoryRuntimeImageResourceVariantV3(
		actorRuntimeImageResourceProcessV4,
	)
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(object)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("Actor process-image resource source v4: detached source changed")
	}
	return nil
}

func buildActorTaskMemoryRuntimeImageResourceSourceV3() (
	*tobj.Object,
	ActorRuntimeImageResourceEntrySiteV3,
	error,
) {
	return buildActorTaskMemoryRuntimeImageResourceVariantV3(actorRuntimeImageResourceLegacyV3)
}

func buildActorTaskMemoryRuntimeImageResourceVariantV3(
	variant actorRuntimeImageResourceVariantV3,
) (*tobj.Object, ActorRuntimeImageResourceEntrySiteV3, error) {
	var reactor *tobj.Object
	var err error
	getter, record := ActorRuntimeImageResourceGetterSymbolV3, ActorRuntimeImageResourceRecordSymbolV3
	module, compiler := "__tetra_actor_runtime_image_resource_source_v3",
		"tetra-actor-runtime-image-resource-source-v3"
	fields := [10]uint64{
		actorRuntimeImageResourceMagicV3,
		3,
		actorRuntimeImageResourceRecordBytesV3,
		uint64(
			NativeOriginLocationOrdinaryV3,
		),
		uint64(actorNativeReactorObjectV3),
		execkernel.ActorReactorFDLogicalBytesV3,
		execkernel.ActorReactorFDPhysicalBytesV3,
		execkernel.ActorReactorFDZeroTailBytesV3,
		4096,
		1,
	}
	contract := NativeOriginBindingContractDigestV2()
	policy := sha256.Sum256([]byte(actorRuntimeImageStaticPolicyPreimageV3))
	switch variant {
	case actorRuntimeImageResourceLegacyV3:
		reactor, err = execkernel.BuildActorReactorFDOwnerNativeCandidateV3()
		if err != nil {
			return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
		}
		if err := execkernel.ValidateActorReactorFDOwnerNativeCandidateV3(reactor); err != nil {
			return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
		}
	case actorRuntimeImageResourceProcessV4:
		reactor, err = execkernel.BuildActorReactorFDOwnerProcessImageNativeCandidateV4()
		if err != nil {
			return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
		}
		if err := execkernel.ValidateActorReactorFDOwnerProcessImageNativeCandidateV4(
			reactor,
		); err != nil {
			return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
		}
		getter, record = ActorRuntimeProcessImageResourceGetterSymbolV4,
			ActorRuntimeProcessImageResourceRecordSymbolV4
		module, compiler = "__tetra_actor_runtime_process_image_resource_source_v4",
			"tetra-actor-runtime-process-image-resource-source-v4"
		fields = runtimeabi.RuntimeProcessImageResourceFixedFieldsV2()
		policy = runtimeabi.RuntimeProcessImageResourcePolicyDigestV2()
		if contract != runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2() ||
			fields[3] != uint64(
				NativeOriginLocationOrdinaryV3,
			) || fields[4] != uint64(actorNativeReactorObjectV3) {
			return nil, ActorRuntimeImageResourceEntrySiteV3{}, fmt.Errorf(
				"Actor process-image resource source v4: approved policy or fixed source location changed",
			)
		}
	default:
		return nil, ActorRuntimeImageResourceEntrySiteV3{}, fmt.Errorf(
			"Actor image resource source: private fixed variant unknown",
		)
	}
	if reactor.BSSBytes != execkernel.ActorReactorFDPhysicalBytesV3 || reactor.BSSAlign != 4096 ||
		execkernel.ActorReactorFDLogicalBytesV3+execkernel.ActorReactorFDZeroTailBytesV3 != uint64(
			reactor.BSSBytes,
		) {
		return nil, ActorRuntimeImageResourceEntrySiteV3{}, fmt.Errorf(
			"Actor native image resource source v3: genuine reactor geometry changed",
		)
	}
	reactorWire, err := tobj.MarshalObject(reactor)
	if err != nil {
		return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             module,
		CompilerVersion:    compiler,
		RequirementProfile: &profile,
		RData:              make([]byte, actorRuntimeImageResourceRecordBytesV3),
	}
	if variant == actorRuntimeImageResourceProcessV4 {
		object.RDataAlign = runtimeabi.RuntimeProcessImageResourceRecordAlignmentV2
	}
	if fields[5] != execkernel.ActorReactorFDLogicalBytesV3 || fields[6] != uint64(reactor.BSSBytes) ||
		fields[7] != execkernel.ActorReactorFDZeroTailBytesV3 || fields[8] != uint64(reactor.BSSAlign) {
		return nil, ActorRuntimeImageResourceEntrySiteV3{}, fmt.Errorf(
			"Actor image resource source: actual reactor differs from fixed physical policy",
		)
	}
	for index, value := range fields {
		binary.LittleEndian.PutUint64(object.RData[index*8:], value)
	}
	sourceDigest := sha256.Sum256(reactorWire)
	copy(object.RData[80:112], sourceDigest[:])
	copy(object.RData[112:144], contract[:])
	copy(object.RData[144:176], policy[:])
	e := &x64.Emitter{}
	site := ActorRuntimeImageResourceEntrySiteV3{}
	e.Emit(0x49, 0xbb, 0, 0, 0, 0, 0, 0, 0, 0)
	site.ExpectedContinuationImmediateOffset = 2
	e.Emit(0x4d, 0x85, 0xdb)
	refuse := []int{e.JzRel32()}
	e.MovRaxFromRspDisp(0)
	e.Emit(0x4c, 0x39, 0xd8)
	refuse = append(refuse, e.JnzRel32())
	e.Emit(0x80, 0x78, 0xfb, 0xe8)
	refuse = append(refuse, e.JnzRel32())
	e.Emit(0x48, 0x63, 0x48, 0xfc, 0x48, 0x01, 0xc1)
	e.Emit(0x48, 0x8d, 0x15, 0, 0, 0, 0)
	site.OwnEntryLEADisplacementOffset = uint32(len(e.Buf) - 4)
	object.Relocs = append(
		object.Relocs,
		tobj.Reloc{Kind: tobj.RelocFuncAddrDisp32, At: site.OwnEntryLEADisplacementOffset, Name: getter},
	)
	e.Emit(0x48, 0x39, 0xd1)
	refuse = append(refuse, e.JnzRel32())
	e.Emit(0x48, 0x8d, 0x05, 0, 0, 0, 0)
	site.RecordAddressLEADisplacementOffset = uint32(len(e.Buf) - 4)
	object.Relocs = append(
		object.Relocs,
		tobj.Reloc{
			Kind: tobj.RelocRDataDisp32,
			At:   site.RecordAddressLEADisplacementOffset,
			Name: record,
		},
	)
	e.Emit(0xc3)
	refusalAt := len(e.Buf)
	e.XorEaxEax()
	e.Emit(0xc3)
	for _, at := range refuse {
		if err := x64.PatchRel32(e.Buf, at, refusalAt); err != nil {
			return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
		}
	}
	object.Code = e.Buf
	object.Symbols = []tobj.Symbol{
		{Name: getter, Section: tobj.SymbolSectionCodeV1, HasSignature: true, ReturnSlots: 1},
		{Name: record, Section: tobj.SymbolSectionRDataV1},
	}
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, ActorRuntimeImageResourceEntrySiteV3{}, err
	}
	return object, site, nil
}

// This source extent is descriptive compiler evidence. It has no final
// placement, runtime charge, physical address, or actual-storage assertion.
// PhysicalBytes includes ZeroTailBytes; the tail must not become a second row.
type ActorTaskMemoryRuntimeImageSourceExtentV3 struct {
	ConstructorDigest, SourceWireDigest, NativeOriginContractDigest [32]byte
	Source                                                          NativeOriginLocationV3
	LogicalBytes, PhysicalBytes, ZeroTailBytes, Alignment           uint64
}

type ActorTaskMemoryRuntimeImageResourceCandidateV3 struct {
	candidate *RuntimeActorTaskMemoryNativeCandidateV3
	extent    ActorTaskMemoryRuntimeImageSourceExtentV3
}

// The only input is the opaque fixed construction. No caller extent, object
// label, static credit, section map, or claimed placement enters this API.
func BuildActorTaskMemoryRuntimeImageResourceCandidateV3(
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) (*ActorTaskMemoryRuntimeImageResourceCandidateV3, error) {
	if err := candidate.VerifyV3(); err != nil {
		return nil, err
	}
	replayed, err := candidate.ReplayedV3()
	if err != nil {
		return nil, err
	}
	extent, err := actorTaskMemoryRuntimeImageExtentV3(replayed)
	if err != nil {
		return nil, err
	}
	return &ActorTaskMemoryRuntimeImageResourceCandidateV3{candidate: replayed, extent: extent}, nil
}

func (resource *ActorTaskMemoryRuntimeImageResourceCandidateV3) VerifyV3() error {
	if resource == nil || resource.candidate == nil {
		return fmt.Errorf("Actor native image resource v3: source candidate absent")
	}
	if err := resource.candidate.VerifyV3(); err != nil {
		return err
	}
	want, err := actorTaskMemoryRuntimeImageExtentV3(resource.candidate)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(resource.extent, want) {
		return fmt.Errorf("Actor native image resource v3: complete source extent changed")
	}
	return nil
}

func (
	resource *ActorTaskMemoryRuntimeImageResourceCandidateV3,
) SourceExtentV3() (ActorTaskMemoryRuntimeImageSourceExtentV3, error) {
	if err := resource.VerifyV3(); err != nil {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, err
	}
	return resource.extent, nil
}

func actorTaskMemoryRuntimeImageExtentV3(
	candidate *RuntimeActorTaskMemoryNativeCandidateV3,
) (ActorTaskMemoryRuntimeImageSourceExtentV3, error) {
	if candidate == nil || len(candidate.sourceWires) != int(actorNativeOrdinaryCountV3) ||
		len(candidate.objectWires) != len(candidate.sourceWires) {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, fmt.Errorf(
			"Actor native image resource v3: fixed paired source inventory absent",
		)
	}
	source, err := tobj.ParseObject(candidate.sourceWires[actorNativeReactorObjectV3])
	if err != nil {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, err
	}
	placement, err := tobj.ParseObject(candidate.objectWires[actorNativeReactorObjectV3])
	if err != nil {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, err
	}
	if err := execkernel.ValidateActorReactorFDOwnerNativeCandidateV3(source); err != nil {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, err
	}
	if source.BSSBytes != execkernel.ActorReactorFDPhysicalBytesV3 || source.BSSAlign != 4096 ||
		placement.BSSBytes != source.BSSBytes || placement.BSSAlign != source.BSSAlign ||
		execkernel.ActorReactorFDLogicalBytesV3 != 8423424 ||
		execkernel.ActorReactorFDPhysicalBytesV3 != 8425472 ||
		execkernel.ActorReactorFDZeroTailBytesV3 != 2048 ||
		execkernel.ActorReactorFDLogicalBytesV3+execkernel.ActorReactorFDZeroTailBytesV3 !=
			execkernel.ActorReactorFDPhysicalBytesV3 {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, fmt.Errorf(
			"Actor native image resource v3: authenticated physical/logical/tail geometry changed",
		)
	}
	// The real source must contain owned BSS address instructions. The final
	// adapter later proves their exact relocated interval and nonalias. Finding
	// a source relocation here makes no claim about an ELF or mapped pages.
	owned := 0
	for _, relocation := range source.Relocs {
		if relocation.Kind != tobj.RelocBSSDisp32 {
			continue
		}
		if relocation.Name != "" || uint64(relocation.Addend) >= uint64(source.BSSBytes) ||
			uint64(relocation.At)+4 > uint64(len(source.Code)) {
			return ActorTaskMemoryRuntimeImageSourceExtentV3{}, fmt.Errorf(
				"Actor native image resource v3: owned source BSS relocation changed",
			)
		}
		if _, _, err := actorNativeTemplateV3(
			source.Code,
			relocation.At,
			NativeOriginPatchLEARIPRel32V3,
		); err != nil {
			return ActorTaskMemoryRuntimeImageSourceExtentV3{}, err
		}
		owned++
	}
	if owned == 0 {
		return ActorTaskMemoryRuntimeImageSourceExtentV3{}, fmt.Errorf(
			"Actor native image resource v3: no genuine owned BSS source",
		)
	}
	return ActorTaskMemoryRuntimeImageSourceExtentV3{
		ConstructorDigest: candidate.constructorDigest,
		SourceWireDigest: sha256.Sum256(
			candidate.sourceWires[actorNativeReactorObjectV3],
		),
		NativeOriginContractDigest: NativeOriginBindingContractDigestV2(),
		Source: NativeOriginLocationV3{
			NativeOriginLocationOrdinaryV3,
			actorNativeReactorObjectV3,
		},
		LogicalBytes: uint64(source.BSSBytes) - execkernel.ActorReactorFDZeroTailBytesV3,
		PhysicalBytes: uint64(
			source.BSSBytes,
		),
		ZeroTailBytes: execkernel.ActorReactorFDZeroTailBytesV3,
		Alignment:     uint64(source.BSSAlign),
	}, nil
}
