package actorsrt

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/actorprogram"
	buildactors "tetra_language/compiler/runtime/buildruntime/actors"
	"tetra_language/compiler/runtime/buildruntime/execkernel"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	townAX  = 0
	townCX  = 1
	townDX  = 2
	townBX  = 3
	townSP  = 4
	townBP  = 5
	townSI  = 6
	townDI  = 7
	townR8  = 8
	townR9  = 9
	townR10 = 10
	townR11 = 11
	townR12 = 12
	townR13 = 13
	townR14 = 14
	townR15 = 15
)

const (
	townStateProcessDomainV3    = 336
	townStateProcessAuthorityV3 = 344
	townStateRuntimeMappingV3   = 352
	townStateSchedulerStackV3   = 360
	townStateTLSV3              = 368
	townStateLocatorV3          = 376
	townStateLeaseLowV3         = 384
	townStateLeaseHighV3        = 392
	townStateLeaseOperationV3   = 400
	townStateLeaseResumeV3      = 408
	townStateLeaseNextV3        = 416
	townStateExecutedMaskV3     = 424
	townStateCancelCauseV3      = 432
	townStateSourcePointerV3    = 440
	townStateSourceTokenV3      = 448
	townStateSourceBytesV3      = 456
	// Scope drain clears these former allocation fields before operation 6.
	// The retained terminal transaction then owns the mask and ledger digest.
	townStateChildTerminalMaskV3 = runtimeabi.TaskOwnerRecordPayloadBytesOffsetV3
	townStateChildLedgerDigestV3 = runtimeabi.TaskOwnerRecordResultPointerOffsetV3
	townStateConstructGuardV3    = runtimeabi.TaskOwnerValidatorProofOffsetV4
	townStateFlagsV3             = 472
	townStateBindingPointerV3    = 480
	townStateKernelGlobalV3      = 488
	townStateRuntimePairV3       = 496
	townStateRuntimeAuthorityV3  = 504
)

const (
	townFlagSourceAllocationV3 = uint64(1) << iota
	townFlagStackMappedV3
	townFlagWorkerAttachedV3
	townFlagTaskDomainOpenV3
	townFlagTicketPublishedV3
	townFlagRuntimeMappedV3
	townFlagCompositeMappedV3
	townFlagLocatorSealedV3
	townFlagChildrenCommittedV3
	townFlagChildrenFrozenV3
)

const (
	townRDataTemplateV3 = 128
	townRDataRegistryV3 = townRDataTemplateV3 + actorprogram.RuntimeLocatorPageBytesV2
	townRDataProviderV3 = townRDataRegistryV3 + actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	townRDataLeafV3     = townRDataProviderV3 + actorprogram.ProviderDirectoryBytesV2
	townRDataProofV3    = townRDataLeafV3 + actorprogram.LeafDirectoryHeaderBytesV1 +
		actorprogram.LeafDirectoryRowBytesV1
	townRDataNoteV3        = townRDataProofV3 + 64
	townRDataRecordDomain  = townRDataNoteV3 + 224
	townRDataCensusDomain  = townRDataRecordDomain + len(taskOwnerRecordDomainV3)
	townRDataLocatorDomain = townRDataCensusDomain + len(taskOwnerCensusDomainV3)
	townRDataOwnedDomain   = townRDataLocatorDomain + len(actorprogram.RuntimeLocatorContentDomainV2)
	townRDataBytesV3       = townRDataOwnedDomain + len(taskOwnerOwnedDomainV3)
)

const (
	taskOwnerRecordDomainV3 = "tetra.task-owner.construction-record.v3\x00"
	taskOwnerCensusDomainV3 = "tetra.task-owner.census-record.v3\x00"
	taskOwnerOwnedDomainV3  = "tetra.actor.task-owned-region.v1\x00"
)

const (
	townConstructFrameV3       = 1608
	townLocalStateV3           = -8
	townLocalStatusV3          = -16
	townLocalOutV3             = -64
	townLocalDescriptorV3      = -176
	townLocalAllocationV3      = -224
	townLocalResultV3          = -272
	townLocalProcessV3         = -288
	townLocalDomainV3          = -304
	townLocalHashV3            = -336
	townLocalRollbackReceiptV3 = -512
	townLocalRollbackDigestV3  = -544
	townLocalScratchV3         = -1600
)

const (
	townSysMmapV3      = 9
	townSysMprotectV3  = 10
	townSysMunmapV3    = 11
	townSysGetrandomV3 = 318
)

type taskOwnerPatchV3 struct {
	at    int
	label string
}

// taskOwnerNativeEmitterV3 is a small, deterministic x86-64 assembler. It
// emits only direct local branches and declared TOBJ relocations.
type taskOwnerNativeEmitterV3 struct {
	code    []byte
	labels  map[string]int
	patches []taskOwnerPatchV3
	relocs  []tobj.Reloc

	locatorSite        uint32
	sourceRegistrySite uint32
	ownerCall          uint32
	program            runtimeabi.TaskOwnerProgramBindingV3
	integrated         [32]byte
}

func newTaskOwnerNativeEmitterV3() *taskOwnerNativeEmitterV3 {
	return &taskOwnerNativeEmitterV3{labels: make(map[string]int)}
}

func (e *taskOwnerNativeEmitterV3) emit(values ...byte) { e.code = append(e.code, values...) }

func (e *taskOwnerNativeEmitterV3) u32(value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	e.emit(raw[:]...)
}

func (e *taskOwnerNativeEmitterV3) u64(value uint64) {
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	e.emit(raw[:]...)
}

func (e *taskOwnerNativeEmitterV3) rex(wide bool, reg, base int) {
	prefix := byte(0x40)
	if wide {
		prefix |= 0x08
	}
	if reg >= 8 {
		prefix |= 0x04
	}
	if base >= 8 {
		prefix |= 0x01
	}
	if prefix != 0x40 {
		e.emit(prefix)
	}
}

func (e *taskOwnerNativeEmitterV3) rr(opcode byte, wide bool, dst, src int) {
	e.rex(wide, src, dst)
	e.emit(opcode, byte(0xc0|(src&7)<<3|dst&7))
}

func (e *taskOwnerNativeEmitterV3) mov(dst, src int) { e.rr(0x89, true, dst, src) }

func (e *taskOwnerNativeEmitterV3) mem(
	opcode byte,
	wide bool,
	reg, base int,
	offset int32,
) {
	e.rex(wide, reg, base)
	e.emit(opcode, byte(0x80|(reg&7)<<3|base&7))
	if base&7 == 4 {
		e.emit(0x24)
	}
	e.u32(uint32(offset))
}

func (e *taskOwnerNativeEmitterV3) load(dst, base int, offset int32) {
	e.mem(0x8b, true, dst, base, offset)
}

func (e *taskOwnerNativeEmitterV3) load32(dst, base int, offset int32) {
	e.mem(0x8b, false, dst, base, offset)
}

func (e *taskOwnerNativeEmitterV3) store(base int, offset int32, src int) {
	e.mem(0x89, true, src, base, offset)
}

func (e *taskOwnerNativeEmitterV3) store32(base int, offset int32, src int) {
	e.mem(0x89, false, src, base, offset)
}

func (e *taskOwnerNativeEmitterV3) lea(dst, base int, offset int32) {
	e.mem(0x8d, true, dst, base, offset)
}

func (e *taskOwnerNativeEmitterV3) imm64(reg int, value uint64) {
	e.rex(true, 0, reg)
	e.emit(byte(0xb8 | reg&7))
	e.u64(value)
}

func (e *taskOwnerNativeEmitterV3) imm32(reg int, value uint32) {
	if reg >= 8 {
		e.emit(0x41)
	}
	e.emit(byte(0xb8 | reg&7))
	e.u32(value)
}

func (e *taskOwnerNativeEmitterV3) opImm(reg, group int, value int32) {
	e.rex(true, 0, reg)
	e.emit(0x81, byte(0xc0|group<<3|reg&7))
	e.u32(uint32(value))
}

func (e *taskOwnerNativeEmitterV3) cmp(left, right int) { e.rr(0x39, true, left, right) }

func (e *taskOwnerNativeEmitterV3) test(reg int) { e.rr(0x85, true, reg, reg) }

func (e *taskOwnerNativeEmitterV3) xor(dst, src int) { e.rr(0x31, false, dst, src) }

func (e *taskOwnerNativeEmitterV3) or(dst, src int) { e.rr(0x09, true, dst, src) }

func (e *taskOwnerNativeEmitterV3) andImm(reg int, value uint32) {
	e.rex(true, 0, reg)
	e.emit(0x81, byte(0xe0|reg&7))
	e.u32(value)
}

func (e *taskOwnerNativeEmitterV3) cmpImm(reg int, value uint32) {
	e.rex(true, 0, reg)
	e.emit(0x81, byte(0xf8|reg&7))
	e.u32(value)
}

func (e *taskOwnerNativeEmitterV3) cmpMemImm(base int, offset int32, value uint32) {
	e.rex(true, 0, base)
	e.emit(0x81, byte(0xb8|base&7))
	if base&7 == 4 {
		e.emit(0x24)
	}
	e.u32(uint32(offset))
	e.u32(value)
}

func (e *taskOwnerNativeEmitterV3) storeImm(base int, offset int32, value uint64) {
	e.imm64(townAX, value)
	e.store(base, offset, townAX)
}

func (e *taskOwnerNativeEmitterV3) storeImm32(base int, offset int32, value uint32) {
	e.imm32(townAX, value)
	e.store32(base, offset, townAX)
}

func (e *taskOwnerNativeEmitterV3) shiftLeft(reg int, bits byte) {
	e.rex(true, 0, reg)
	e.emit(0xc1, byte(0xe0|reg&7), bits)
}

func (e *taskOwnerNativeEmitterV3) shiftRight(reg int, bits byte) {
	e.rex(true, 0, reg)
	e.emit(0xc1, byte(0xe8|reg&7), bits)
}

func (e *taskOwnerNativeEmitterV3) incMem(base int, offset int32) {
	e.rex(true, 0, base)
	e.emit(0xff, byte(0x80|base&7))
	if base&7 == 4 {
		e.emit(0x24)
	}
	e.u32(uint32(offset))
}

func (e *taskOwnerNativeEmitterV3) lockCmpxchg(base int, offset int32, next int) {
	e.emit(0xf0)
	e.rex(true, next, base)
	e.emit(0x0f, 0xb1, byte(0x80|(next&7)<<3|base&7))
	if base&7 == 4 {
		e.emit(0x24)
	}
	e.u32(uint32(offset))
}

func (e *taskOwnerNativeEmitterV3) imul(dst, src int, value uint32) {
	e.rex(true, dst, src)
	e.emit(0x69, byte(0xc0|(dst&7)<<3|src&7))
	e.u32(value)
}

func (e *taskOwnerNativeEmitterV3) branch(label string, opcode ...byte) {
	e.emit(opcode...)
	e.patches = append(e.patches, taskOwnerPatchV3{at: len(e.code), label: label})
	e.u32(0)
}

func (e *taskOwnerNativeEmitterV3) call(label string) { e.branch(label, 0xe8) }

func (e *taskOwnerNativeEmitterV3) jump(label string) { e.branch(label, 0xe9) }

func (e *taskOwnerNativeEmitterV3) label(name string) {
	if _, exists := e.labels[name]; exists {
		panic("duplicate task owner label: " + name)
	}
	e.labels[name] = len(e.code)
}

func (e *taskOwnerNativeEmitterV3) externalCall(name string) uint32 {
	e.emit(0xe8)
	at := uint32(len(e.code))
	e.u32(0)
	e.relocs = append(e.relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: at, Name: name})
	return at
}

func (e *taskOwnerNativeEmitterV3) ownData(dst int, addend uint32) {
	e.rex(true, dst, 0)
	e.emit(0x8d, byte(0x05|(dst&7)<<3))
	at := uint32(len(e.code))
	e.u32(0)
	e.relocs = append(e.relocs, tobj.Reloc{
		Kind: tobj.RelocDataDisp32, At: at, Addend: addend,
	})
}

func (e *taskOwnerNativeEmitterV3) ownRData(dst int, addend uint32) {
	e.rex(true, dst, 0)
	e.emit(0x8d, byte(0x05|(dst&7)<<3))
	at := uint32(len(e.code))
	e.u32(0)
	e.relocs = append(e.relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: at, Addend: addend,
	})
}

func (e *taskOwnerNativeEmitterV3) namedData(dst int, name string) {
	e.rex(true, dst, 0)
	e.emit(0x8d, byte(0x05|(dst&7)<<3))
	at := uint32(len(e.code))
	e.u32(0)
	e.relocs = append(e.relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: at, Name: name})
}

func (e *taskOwnerNativeEmitterV3) prologue() {
	// Six pushes retain every callee-saved register. RBP then names the bottom
	// of that save area, so all negative offsets belong to this endpoint.
	e.emit(0x55, 0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57)
	e.mov(townBP, townSP)
	e.opImm(townSP, 5, townConstructFrameV3)
	e.emit(0xfc)
}

func (e *taskOwnerNativeEmitterV3) epilogue() {
	e.mov(townSP, townBP)
	e.emit(0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0x5d, 0xc3)
}

func (e *taskOwnerNativeEmitterV3) returnStatus(status runtimeabi.TaskOwnerNativeStatusV3) {
	e.imm32(townAX, uint32(status))
	e.epilogue()
}

func (e *taskOwnerNativeEmitterV3) zero(base int, offset int32, bytes int) {
	e.lea(townDI, base, offset)
	e.xor(townAX, townAX)
	e.imm32(townCX, uint32(bytes/8))
	e.emit(0xf3, 0x48, 0xab)
	if bytes%8 != 0 {
		e.imm32(townCX, uint32(bytes%8))
		e.emit(0xf3, 0xaa)
	}
}

func (e *taskOwnerNativeEmitterV3) copy(
	dstBase int,
	dstOffset int32,
	srcBase int,
	srcOffset int32,
	bytes int,
) {
	e.lea(townDI, dstBase, dstOffset)
	e.lea(townSI, srcBase, srcOffset)
	e.imm32(townCX, uint32(bytes))
	e.emit(0xf3, 0xa4)
}

func (e *taskOwnerNativeEmitterV3) finish() error {
	for _, patch := range e.patches {
		target, ok := e.labels[patch.label]
		if !ok {
			return fmt.Errorf("Task owner scheduler v3: label %q is absent", patch.label)
		}
		delta := int64(target) - int64(patch.at+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			return fmt.Errorf("Task owner scheduler v3: local edge exceeds rel32")
		}
		binary.LittleEndian.PutUint32(e.code[patch.at:], uint32(int32(delta)))
	}
	return nil
}

// TaskOwnerSchedulerSitesV3 describes the private Code fields emitted by
// the closed scheduler constructor. It is comparison data, not patch authority.
type TaskOwnerSchedulerSitesV3 struct {
	LocatorDisplacement        uint32
	SourceRegistryDisplacement uint32
	OwnerCallDisplacement      uint32
	OwnerReturnOffset          uint32
}

// BuildTaskOwnerSchedulerV3 emits package A's one-row native scheduler. The
// object remains unselected. Final placement and private binding are separate.
func BuildTaskOwnerSchedulerV3(
	input *buildactors.TaskOwnerConstructorInputsV3,
) (*tobj.Object, error) {
	if input == nil {
		return nil, fmt.Errorf("Task owner scheduler v3: constructor input is absent")
	}
	program := input.ProgramBindingV3()
	if err := program.ValidateV3(); err != nil {
		return nil, err
	}
	rdata, err := buildTaskOwnerSchedulerRDataV3(input, program)
	if err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		return nil, err
	}
	e := newTaskOwnerNativeEmitterV3()
	e.program = program
	e.integrated = input.IntegratedRuntimeDigestV3()
	if e.integrated == ([32]byte{}) {
		return nil, fmt.Errorf("Task owner scheduler v3: integrated Runtime identity is absent")
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__tetra_task_owner_scheduler_v3",
		CompilerVersion:    "tetra-task-owner-scheduler-v3",
		RequirementProfile: &profile,
		Data:               make([]byte, runtimeabi.TaskOwnerNativeStateBytesV3),
		RData:              rdata, RDataAlign: 64,
	}
	initializeTaskOwnerStateV3(object.Data, program)

	for _, endpoint := range []struct {
		name string
		emit func(*taskOwnerNativeEmitterV3)
	}{
		{runtimeabi.TaskOwnerConstructV3Symbol, emitTaskOwnerConstructV3},
		{runtimeabi.TaskOwnerKernelHandoffV3Symbol, emitTaskOwnerHandoffV3},
		{runtimeabi.TaskOwnerCancelV3Symbol, emitTaskOwnerCancelV3},
		{runtimeabi.TaskOwnerRetainedFinalizeV3Symbol, emitTaskOwnerFinalizeV3},
		{runtimeabi.TaskOwnerLeaseClaimV3Symbol, emitTaskOwnerLeaseClaimV3},
		{runtimeabi.TaskOwnerScopeDrainV3Symbol, emitTaskOwnerScopeDrainV3},
		{runtimeabi.TaskOwnerWorkerJoinV3Symbol, emitTaskOwnerWorkerJoinV3},
		{runtimeabi.TaskOwnerDomainCloseV3Symbol, emitTaskOwnerDomainCloseV3},
		{runtimeabi.TaskOwnerCensusGetV3Symbol, emitTaskOwnerCensusGetV3},
		{runtimeabi.TaskOwnerConstructionGetV3Symbol, emitTaskOwnerConstructionGetV3},
		{runtimeabi.TaskOwnerLeaseReleaseV3Symbol, emitTaskOwnerLeaseReleaseV3},
		{runtimeabi.TaskOwnerChildIdentityGetV3Symbol, emitTaskOwnerChildIdentityGetV3},
		{runtimeabi.TaskOwnerChildPrepareV3Symbol, emitTaskOwnerChildPrepareV3},
		{runtimeabi.TaskOwnerChildDigestGetV3Symbol, emitTaskOwnerChildDigestGetV3},
		{runtimeabi.TaskOwnerChildUnmapOnceV3Symbol, emitTaskOwnerChildUnmapOnceV3},
		{runtimeabi.TaskOwnerChildReleaseV3Symbol, emitTaskOwnerChildReleaseV3},
		{runtimeabi.TaskOwnerChildrenFreezeV3Symbol, emitTaskOwnerChildrenFreezeV3},
	} {
		object.Symbols = append(object.Symbols, taskOwnerSchedulerSymbolV3(
			endpoint.name,
			uint32(len(e.code)),
		))
		endpoint.emit(e)
	}
	shaCode, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, err
	}
	for len(e.code)%16 != 0 {
		e.emit(0x90)
	}
	e.label("sha")
	e.code = append(e.code, shaCode...)
	if err := e.finish(); err != nil {
		return nil, err
	}
	object.Code = e.code
	object.Relocs = e.relocs
	object.Symbols = append(object.Symbols, tobj.Symbol{
		Name:    runtimeabi.TaskOwnerNativeStateSymbolV3,
		Section: tobj.SymbolSectionDataV1,
	})
	copy(object.RData[runtimeabi.TaskOwnerSchedulerManifestOffsetV3:],
		[]byte(runtimeabi.TaskOwnerSchedulerManifestMagicV3))
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerLocatorSiteV3:], e.locatorSite,
	)
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerOwnerCallSiteV3:], e.ownerCall,
	)
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerOwnerReturnV3:], e.ownerCall+4,
	)
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerTemplateOffsetV3:], townRDataTemplateV3,
	)
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerRegistryOffsetV3:], townRDataRegistryV3,
	)
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerRegistryOffsetV3+4:],
		actorprogram.HeaderBytesV1+actorprogram.RowBytesV1,
	)
	binary.LittleEndian.PutUint32(
		object.RData[runtimeabi.TaskOwnerSchedulerSourceRegistrySiteV4:],
		e.sourceRegistrySite,
	)
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, fmt.Errorf("Task owner scheduler v3: %w", err)
	}
	return object, nil
}

func TaskOwnerSchedulerPrivateSitesV3(object *tobj.Object) (TaskOwnerSchedulerSitesV3, error) {
	var result TaskOwnerSchedulerSitesV3
	if object == nil || len(object.RData) < runtimeabi.TaskOwnerSchedulerManifestOffsetV3+
		runtimeabi.TaskOwnerSchedulerManifestBytesV3 ||
		!bytes.Equal(
			object.RData[runtimeabi.TaskOwnerSchedulerManifestOffsetV3:][:8],
			[]byte(runtimeabi.TaskOwnerSchedulerManifestMagicV3),
		) {
		return result, fmt.Errorf("Task owner scheduler v3: manifest is absent")
	}
	result = TaskOwnerSchedulerSitesV3{
		LocatorDisplacement: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerLocatorSiteV3:],
		),
		OwnerCallDisplacement: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerOwnerCallSiteV3:],
		),
		OwnerReturnOffset: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerOwnerReturnV3:],
		),
		SourceRegistryDisplacement: binary.LittleEndian.Uint32(
			object.RData[runtimeabi.TaskOwnerSchedulerSourceRegistrySiteV4:],
		),
	}
	if uint64(result.LocatorDisplacement)+4 > uint64(len(object.Code)) ||
		result.LocatorDisplacement < 3 ||
		!bytes.Equal(
			object.Code[result.LocatorDisplacement-3:result.LocatorDisplacement],
			[]byte{0x48, 0x8d, 0x3d},
		) ||
		!bytes.Equal(object.Code[result.LocatorDisplacement:result.LocatorDisplacement+4],
			[]byte{0, 0, 0, 0}) ||
		uint64(result.OwnerCallDisplacement)+4 > uint64(len(object.Code)) ||
		result.OwnerCallDisplacement == 0 ||
		object.Code[result.OwnerCallDisplacement-1] != 0xe8 ||
		result.OwnerReturnOffset != result.OwnerCallDisplacement+4 ||
		result.SourceRegistryDisplacement < 3 ||
		uint64(result.SourceRegistryDisplacement)+4 > uint64(len(object.Code)) ||
		!bytes.Equal(
			object.Code[result.SourceRegistryDisplacement-3:result.SourceRegistryDisplacement],
			[]byte{0x48, 0x8d, 0x05},
		) ||
		!bytes.Equal(
			object.Code[result.SourceRegistryDisplacement:result.SourceRegistryDisplacement+4],
			[]byte{0, 0, 0, 0},
		) {
		return TaskOwnerSchedulerSitesV3{}, fmt.Errorf(
			"Task owner scheduler v3: private Code site differs",
		)
	}
	return result, nil
}

func initializeTaskOwnerStateV3(
	state []byte,
	program runtimeabi.TaskOwnerProgramBindingV3,
) {
	binary.LittleEndian.PutUint32(state[0:4], runtimeabi.TaskOwnerConstructionABIVersionV3)
	binary.LittleEndian.PutUint32(state[4:8], runtimeabi.TaskOwnerConstructionRecordBytesV3)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordLeaseEpochOffsetV3:], 1,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordRuntimeHandleOffsetV3:],
		runtimeabi.TaskOwnerRuntimeHandleV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordMappingBytesOffsetV3:],
		runtimeabi.TaskOwnerCompositeBytesV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordMappingGenerationOffsetV3:],
		runtimeabi.TaskOwnerMappingGenerationV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordTaskOrdinalOffsetV3:],
		runtimeabi.TaskOwnerTaskOrdinalV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordWorkerPhysicalOffsetV3:],
		runtimeabi.TaskOwnerWorkerPhysicalIDV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordWorkerGenerationOffsetV3:],
		runtimeabi.TaskOwnerWorkerGenerationV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordResultBytesOffsetV3:],
		runtimeabi.TaskOwnerResultReserveBytesV3,
	)
	binary.LittleEndian.PutUint64(
		state[runtimeabi.TaskOwnerRecordScopeGenerationOffsetV3:], 1,
	)
	digest := program.DigestV3()
	copy(state[runtimeabi.TaskOwnerRecordProgramDigestOffsetV3:], digest[:])
}

func taskOwnerSchedulerSymbolV3(name string, offset uint32) tobj.Symbol {
	contract := runtimeabi.BuildTaskOwnerConstructionContractV3()
	for _, endpoint := range contract.Endpoints {
		if endpoint.Name != name {
			continue
		}
		return tobj.Symbol{
			Name: name, Section: tobj.SymbolSectionCodeV1, Offset: offset,
			HasSignature: true, ParamSlots: int(endpoint.ParamSlots),
			ReturnSlots:       int(endpoint.ReturnSlots),
			HasContractDigest: true, ContractDigest: endpoint.ContractDigest,
			HasCallABIDigest: true, CallABIDigest: endpoint.PhysicalDigest,
		}
	}
	panic("Task owner scheduler v3: endpoint contract is absent: " + name)
}

func buildTaskOwnerSchedulerRDataV3(
	input *buildactors.TaskOwnerConstructorInputsV3,
	program runtimeabi.TaskOwnerProgramBindingV3,
) ([]byte, error) {
	source, err := input.ObjectV3(runtimeabi.TaskOwnerObjectSourceLeafV3)
	if err != nil {
		return nil, err
	}
	const registryBytes = actorprogram.HeaderBytesV1 + actorprogram.RowBytesV1
	if len(source.RData) < registryBytes {
		return nil, fmt.Errorf("Task owner scheduler v3: complete P61 registry is absent")
	}
	registry, err := actorprogram.ParseActorTaskProgramRegistryV1(source.RData[:registryBytes])
	if err != nil || len(registry.Rows) != 1 ||
		registry.Header.RegistryDigest != program.DigestFieldV3(176) {
		return nil, fmt.Errorf("Task owner scheduler v3: P61 registry identity differs")
	}
	provider := taskOwnerDeterministicPayloadV3(
		"provider-directory",
		actorprogram.ProviderDirectoryBytesV2,
	)
	leaf := taskOwnerDeterministicPayloadV3(
		"leaf-directory",
		actorprogram.LeafDirectoryHeaderBytesV1+actorprogram.LeafDirectoryRowBytesV1,
	)
	proof := taskOwnerDeterministicPayloadV3("dispatch-proof", 64)
	note := taskOwnerDeterministicPayloadV3("target-note", 224)
	authority, err := actorprogram.CurrentAuthorityV1()
	if err != nil {
		return nil, err
	}
	compositeRaw, err := hex.DecodeString(runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex)
	if err != nil || len(compositeRaw) != sha256.Size {
		return nil, fmt.Errorf("Task owner scheduler v3: composite digest is invalid")
	}
	var composite [32]byte
	copy(composite[:], compositeRaw)
	integrated, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(
		runtimeabi.TaskOwnerRuntimeHandleV3,
	)
	if !ok {
		return nil, fmt.Errorf("Task owner scheduler v3: Runtime owner identity is absent")
	}
	query := runtimeabi.MemoryRuntimeActorBindingQuerySymbolContractV1()
	locator := actorprogram.RuntimeLocatorV2{
		ActorMappingBase: 0x1000_0000, ActorMappingGeneration: 1,
		CompositeLayoutDigest: composite, IntegratedRuntimeDigest: integrated,
		DirectoryControlGeneration: 1, ActorEntryControlGeneration: 1,
		TypedOwnerDirectoryLayoutDigest: runtimeabi.MemoryRuntimeTypedOwnerDirectoryLayoutDigest(),
		TicketArenaBase:                 0x2000_0000,
		TicketLayoutDigest:              runtimeabi.ExecutionKernelLayoutDigestBytesV1(),
		ActivationDescriptorDigest:      runtimeabi.ActivationDescriptorDigestBytesV1(),
		ExecutionKernelCombinedDigest:   runtimeabi.ExecutionKernelCombinedDigestBytesV1(),
		ProgramRegistryBase:             0x3000_0000, ProgramRegistryBytes: registryBytes,
		ProgramRegistryDigest:   registry.Header.RegistryDigest,
		ProviderDirectoryBase:   0x3001_0000,
		ProviderDirectoryDigest: sha256.Sum256(provider),
		LeafDirectoryBase:       0x3002_0000, LeafDirectoryBytes: uint64(len(leaf)),
		LeafDirectoryDigest: sha256.Sum256(leaf),
		DispatchProofBase:   0x3003_0000, DispatchProofDigest: sha256.Sum256(proof),
		TargetNoteV3Base: 0x3004_0000, TargetNoteV3Digest: sha256.Sum256(note),
		ProviderBoundPlanV3Digest:    sha256.Sum256([]byte("tetra.task-owner.provider-plan.v3")),
		CapabilityUnionDigest:        sha256.Sum256([]byte("tetra.task-owner.capability-union.v3")),
		CallShapeTableDigest:         sha256.Sum256([]byte("tetra.task-owner.call-shape.v3")),
		ActorEntryABIDigest:          authority.ActorEntryABIDigest,
		ActorRuntimeIntegratedDigest: integrated,
		QueryContractDigest:          query.Digest, QueryPhysicalDigest: query.PhysicalDigest,
	}
	template, err := locator.PageBytes()
	if err != nil {
		return nil, err
	}
	for _, offset := range []int{16, 160, 288, 336, 384, 432, 480, 688} {
		clear(template[offset : offset+8])
		if offset == 688 {
			clear(template[offset : offset+32])
		}
	}
	rdata := make([]byte, townRDataBytesV3)
	digest := program.DigestV3()
	copy(rdata[:32], digest[:])
	copy(rdata[townRDataTemplateV3:], template)
	copy(rdata[townRDataRegistryV3:], source.RData[:registryBytes])
	copy(rdata[townRDataProviderV3:], provider)
	copy(rdata[townRDataLeafV3:], leaf)
	copy(rdata[townRDataProofV3:], proof)
	copy(rdata[townRDataNoteV3:], note)
	copy(rdata[townRDataRecordDomain:], taskOwnerRecordDomainV3)
	copy(rdata[townRDataCensusDomain:], taskOwnerCensusDomainV3)
	copy(rdata[townRDataLocatorDomain:], actorprogram.RuntimeLocatorContentDomainV2)
	copy(rdata[townRDataOwnedDomain:], taskOwnerOwnedDomainV3)
	return rdata, nil
}

func taskOwnerDeterministicPayloadV3(name string, bytes int) []byte {
	result := make([]byte, bytes)
	seed := sha256.Sum256([]byte("tetra.task-owner.scheduler-payload.v3\x00" + name))
	for offset := 0; offset < len(result); offset++ {
		result[offset] = seed[offset%len(seed)] ^ byte(offset*29+17)
	}
	return result
}

func taskOwnerBeginEndpointV3(e *taskOwnerNativeEmitterV3) {
	e.prologue()
	e.ownData(townBX, 0)
	e.store(townBP, townLocalStateV3, townBX)
}

func taskOwnerSetPhaseV3(
	e *taskOwnerNativeEmitterV3,
	from, to runtimeabi.TaskOwnerConstructionPhaseV3,
	failure string,
) {
	e.imm32(townAX, uint32(from))
	e.imm32(townCX, uint32(to))
	e.lockCmpxchg(townBX, runtimeabi.TaskOwnerRecordPhaseOffsetV3, townCX)
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerRequirePhaseV3(
	e *taskOwnerNativeEmitterV3,
	phase runtimeabi.TaskOwnerConstructionPhaseV3,
	failure string,
) {
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordPhaseOffsetV3)
	e.cmpImm(townAX, uint32(phase))
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerSetFlagV3(e *taskOwnerNativeEmitterV3, flag uint64) {
	e.load(townAX, townBX, townStateFlagsV3)
	e.imm64(townCX, flag)
	e.or(townAX, townCX)
	e.store(townBX, townStateFlagsV3, townAX)
}

func taskOwnerClearFlagV3(e *taskOwnerNativeEmitterV3, flag uint64) {
	e.load(townAX, townBX, townStateFlagsV3)
	e.imm64(townCX, ^flag)
	e.rr(0x21, true, townAX, townCX)
	e.store(townBX, townStateFlagsV3, townAX)
}

func taskOwnerCallCheckedV3(
	e *taskOwnerNativeEmitterV3,
	name, failure string,
) uint32 {
	at := e.externalCall(name)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	return at
}

func taskOwnerMmapV3(e *taskOwnerNativeEmitterV3, bytes uint64, failure string) {
	e.xor(townDI, townDI)
	e.imm64(townSI, bytes)
	e.imm32(townDX, 3)
	e.imm32(townR10, 0x22)
	e.imm64(townR8, ^uint64(0))
	e.xor(townR9, townR9)
	e.imm32(townAX, townSysMmapV3)
	e.emit(0x0f, 0x05)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x88)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.mov(townCX, townAX)
	e.opImm(townCX, 4, 4095)
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerMunmapV3(
	e *taskOwnerNativeEmitterV3,
	pointer int,
	bytes uint64,
	failure string,
) {
	e.mov(townDI, pointer)
	e.imm64(townSI, bytes)
	e.imm32(townAX, townSysMunmapV3)
	e.emit(0x0f, 0x05)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerHashDomainBodyV3(
	e *taskOwnerNativeEmitterV3,
	domainOffset int,
	domainBytes int,
	bodyBase int,
	bodyOffset int32,
	bodyBytes int,
	outputBase int,
	outputOffset int32,
) {
	e.lea(townDI, townBP, townLocalScratchV3)
	e.ownRData(townSI, uint32(domainOffset))
	e.imm32(townCX, uint32(domainBytes))
	e.emit(0xf3, 0xa4)
	e.lea(townSI, bodyBase, bodyOffset)
	e.imm32(townCX, uint32(bodyBytes))
	e.emit(0xf3, 0xa4)
	e.lea(townDI, townBP, townLocalScratchV3)
	e.imm32(townSI, uint32(domainBytes+bodyBytes))
	e.lea(townDX, outputBase, outputOffset)
	e.call("sha")
}

func taskOwnerHashConstructionRecordV3(e *taskOwnerNativeEmitterV3) {
	taskOwnerHashDomainBodyV3(
		e,
		townRDataRecordDomain,
		len(taskOwnerRecordDomainV3),
		townBX,
		0,
		runtimeabi.TaskOwnerRecordDigestOffsetV3,
		townBX,
		runtimeabi.TaskOwnerRecordDigestOffsetV3,
	)
}

func taskOwnerValidateLeaseV3(
	e *taskOwnerNativeEmitterV3,
	operation runtimeabi.TaskOwnerLeaseOperationV3,
	failure string,
) {
	taskOwnerRequirePhaseV3(e, runtimeabi.TaskOwnerPhaseLeaseIssuedV3, failure)
	e.load(townAX, townBX, townStateLeaseLowV3)
	e.cmp(townAX, townDI)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townBX, townStateLeaseHighV3)
	e.cmp(townAX, townSI)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordLeaseEpochOffsetV3)
	e.cmp(townAX, townDX)
	e.branch(failure, 0x0f, 0x85)
	e.load(townAX, townBX, townStateLeaseOperationV3)
	e.cmpImm(townAX, uint32(operation))
	e.branch(failure, 0x0f, 0x85)
}

func taskOwnerMarkOperationV3(
	e *taskOwnerNativeEmitterV3,
	operation runtimeabi.TaskOwnerLeaseOperationV3,
	failure string,
) {
	bit := uint64(1) << (uint32(operation) - 1)
	e.load(townAX, townBX, townStateExecutedMaskV3)
	e.imm64(townCX, bit)
	e.mov(townDX, townAX)
	e.rr(0x21, true, townDX, townCX)
	e.test(townDX)
	e.branch(failure, 0x0f, 0x85)
	e.or(townAX, townCX)
	e.store(townBX, townStateExecutedMaskV3, townAX)
}

func taskOwnerStoreDigestV3(
	e *taskOwnerNativeEmitterV3,
	base int,
	offset int32,
	digest [32]byte,
) {
	for word := 0; word < 4; word++ {
		e.imm64(townAX, binary.LittleEndian.Uint64(digest[word*8:]))
		e.store(base, offset+int32(word*8), townAX)
	}
}

func emitTaskOwnerConstructV3(e *taskOwnerNativeEmitterV3) {
	const failure = "construct_failure"
	taskOwnerBeginEndpointV3(e)
	// The separate one-shot guard prevents a replay even if a corrupt caller
	// rewrites the public phase word.
	e.xor(townAX, townAX)
	e.imm32(townCX, runtimeabi.TaskOwnerValidatorProofConstructedV4)
	e.lockCmpxchg(townBX, townStateConstructGuardV3, townCX)
	e.branch("construct_stale", 0x0f, 0x85)
	taskOwnerSetPhaseV3(
		e,
		runtimeabi.TaskOwnerPhaseVirginV3,
		runtimeabi.TaskOwnerPhaseConstructingV3,
		failure,
	)
	e.xor(townR15, townR15)
	e.zero(townBP, townLocalProcessV3, 16)
	e.lea(townDI, townBP, townLocalProcessV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeInitV2Symbol, failure)
	e.load(townAX, townBP, townLocalProcessV3)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, townStateProcessDomainV3, townAX)
	e.load(townCX, townBP, townLocalProcessV3+8)
	e.test(townCX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, townStateProcessAuthorityV3, townCX)

	// Bind the canonical five-row Runtime owner arena before owner 3 opens its
	// Runtime domain. Only the first 320 bytes are typed-owner rows; the page is
	// retained for checked extent arithmetic.
	taskOwnerMmapV3(e, runtimeabi.MemoryTypedOwnerRuntimeMappingBytesV2, failure)
	e.mov(townR12, townAX)
	e.store(townBX, townStateRuntimeMappingV3, townR12)
	taskOwnerSetFlagV3(e, townFlagRuntimeMappedV3)
	for ordinal := uint64(1); ordinal < 5; ordinal++ {
		e.storeImm32(townR12, int32(ordinal*64+4), uint32(ordinal))
	}
	e.storeImm32(townR12, 0, 1)
	e.storeImm(townR12, 8, 1)
	taskOwnerStoreDigestV3(e, townR12, 32, e.integrated)
	shape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		1,
	)
	if !ok {
		panic("Task owner scheduler v3: Runtime owner shape is absent")
	}
	e.zero(townBP, townLocalDescriptorV3, 96)
	e.lea(townDI, townBP, townLocalDescriptorV3)
	for word, value := range [8]uint64{
		uint64(runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2)<<32 |
			uint64(runtimeabi.MemoryTypedOwnerDirectoryABIVersionV2),
		uint64(shape.OwnerKindMask)<<32 | uint64(shape.ResolverClass),
		0,
		shape.ArenaGeneration,
		uint64(shape.RowBytes)<<32 | uint64(shape.ArenaBytes),
		uint64(shape.StateOffset)<<32 | uint64(shape.RowCount),
		uint64(shape.DomainOffset)<<32 | uint64(shape.GenerationOffset),
		uint64(shape.ResolverProfile)<<32 | uint64(shape.AuthorityOffset),
	} {
		if word == 2 {
			e.mov(townAX, townR12)
		} else {
			e.imm64(townAX, value)
		}
		e.store(townDI, int32(word*8), townAX)
	}
	taskOwnerStoreDigestV3(e, townDI, 64, shape.LayoutDigest)
	e.imm32(townSI, 96)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol, failure)

	// Open and publish the independent Kernel Runtime handle 1. The successor
	// owner authenticates this row before it can claim Runtime handle 3.
	e.zero(townBP, townLocalDomainV3, 16)
	e.load(townDI, townBX, townStateProcessDomainV3)
	e.load(townSI, townBX, townStateProcessAuthorityV3)
	e.imm32(townDX, uint32(runtimeabi.MemoryDomainExternalV2))
	e.imm32(townCX, uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	e.imm64(townR8, 1)
	e.imm64(townR9, 1)
	e.imm64(townAX, runtimeabi.MemoryRuntimeKernelBudgetBytesV2)
	e.store(townSP, 0, townAX)
	e.lea(townAX, townBP, townLocalDomainV3)
	e.store(townSP, 8, townAX)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeDomainOpenV2Symbol, failure)
	for _, field := range []struct {
		local int32
		row   int32
	}{{townLocalDomainV3, 16}, {townLocalDomainV3 + 8, 24}} {
		e.load(townAX, townBP, field.local)
		e.test(townAX)
		e.branch(failure, 0x0f, 0x84)
		e.store(townR12, field.row, townAX)
	}
	taskOwnerCASLiteralV3(e, townR12, 0, 1, 2, failure)

	// The genuine owner bridge authenticates this exact retained frame, its
	// caller continuation, Kernel RuntimeGlobal, process pair, and Runtime map.
	e.namedData(townR14, runtimeabi.TaskOwnerKernelRuntimeGlobalSymbolV3)
	e.test(townR14)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, townStateKernelGlobalV3, townR14)
	e.storeImm(townR14, 0, 2)
	e.storeImm(townR14, 8, 1)
	e.storeImm(townR14, 16, 1)
	e.storeImm(townR14, 24, 1)
	e.storeImm(townR14, 144, 0x0e)
	e.mov(townR13, townSP)
	e.andImm(townSP, ^uint32(63))
	e.opImm(townSP, 5, 704)
	e.mov(townDI, townSP)
	e.xor(townAX, townAX)
	e.imm32(townCX, 88)
	e.emit(0xf3, 0x48, 0xab)
	e.load(townAX, townBX, townStateProcessDomainV3)
	e.store(townSP, 0, townAX)
	e.load(townAX, townBX, townStateProcessAuthorityV3)
	e.store(townSP, 8, townAX)
	e.store(townSP, 568, townR14)
	e.store(townSP, 600, townR12)
	e.mov(townDI, townSP)
	e.ownerCall = e.externalCall(trustedunits.ActorRuntimeEntryBridgeSymbolV3)
	e.mov(townSP, townR13)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x85)
	e.namedData(townR13, trustedunits.ActorRuntimeEntrySourceSymbolV3)
	e.load(townR12, townR13, 8)
	e.test(townR12)
	e.branch(failure, 0x0f, 0x84)
	e.load(townAX, townR13, 16)
	e.imm64(townCX, runtimeabi.TaskOwnerCompositeBytesV3)
	e.cmp(townAX, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.store(townBX, runtimeabi.TaskOwnerRecordMappingBaseOffsetV3, townR12)
	e.store(townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3, townR12)
	e.load(townAX, townR13, 24)
	e.store(townBX, runtimeabi.TaskOwnerRecordMappingGenerationOffsetV3, townAX)
	e.load(townAX, townR13, 48)
	e.store(townBX, townStateRuntimePairV3, townAX)
	e.load(townAX, townR13, 56)
	e.store(townBX, townStateRuntimeAuthorityV3, townAX)
	taskOwnerSetFlagV3(e, townFlagCompositeMappedV3)

	// Reserve the first Task row and open its genuine Task-domain pair before
	// allocating either precharge.
	e.storeImm(townR12, 0, runtimeabi.TaskOwnerTaskGenerationV3)
	e.storeImm(townR12, 8, uint64(runtimeabi.TaskOwnerActivationGenerationV3)<<16|
		uint64(ActorLifecycleInitializingV1))
	e.storeImm(townR12, 280, uint64(ActorSlotKindTaskV1))
	e.storeImm(townR12, 640, uint64(1)<<8|uint64(ActorTaskOwnedTaskReservedV1))
	e.storeImm(townR12, 648, runtimeabi.TaskOwnerTaskGenerationV3)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordTaskGenerationOffsetV3,
		runtimeabi.TaskOwnerTaskGenerationV3)
	e.zero(townBP, townLocalDomainV3, 16)
	e.load(townDI, townBX, townStateProcessDomainV3)
	e.load(townSI, townBX, townStateProcessAuthorityV3)
	e.imm32(townDX, uint32(runtimeabi.MemoryDomainTaskV2))
	e.imm32(townCX, uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	e.imm64(townR8, runtimeabi.TaskOwnerTaskHandleV3)
	e.imm64(townR9, runtimeabi.TaskOwnerTaskGenerationV3)
	e.imm64(townAX, runtimeabi.MemoryTaskBudgetBytesV2)
	e.store(townSP, 0, townAX)
	e.lea(townAX, townBP, townLocalDomainV3)
	e.store(townSP, 8, townAX)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeDomainOpenV2Symbol, failure)
	e.load(townAX, townBP, townLocalDomainV3)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townR12, 464, townAX)
	e.store(townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3, townAX)
	e.load(townCX, townBP, townLocalDomainV3+8)
	e.test(townCX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townR12, 472, townCX)
	e.store(townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3, townCX)
	taskOwnerSetFlagV3(e, townFlagTaskDomainOpenV3)
	emitTaskOwnerAttachWorkerV3(e, failure)
	emitTaskOwnerConstructChildrenV3(e, failure)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)

	// Payload and first-carrier reserve are real Memory allocations. The source
	// leaf can allocate only its final value after both precharges exist.
	e.zero(townBP, townLocalAllocationV3, 40)
	e.imm64(townDI, runtimeabi.TaskOwnerPayloadAllocationBytesV3)
	e.imm32(townSI, 16)
	e.load(townDX, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.load(townCX, townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3)
	e.lea(townR8, townBP, townLocalAllocationV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeAllocateV2Symbol, failure)
	emitTaskOwnerRetainAllocationV3(
		e,
		townLocalAllocationV3,
		688,
		runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
		runtimeabi.TaskOwnerPayloadAllocationBytesV3,
	)
	e.zero(townBP, townLocalResultV3, 40)
	e.imm64(townDI, runtimeabi.TaskOwnerResultReserveBytesV3)
	e.imm32(townSI, 16)
	e.load(townDX, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.load(townCX, townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3)
	e.lea(townR8, townBP, townLocalResultV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeAllocateV2Symbol, failure)
	emitTaskOwnerRetainAllocationV3(
		e,
		townLocalResultV3,
		728,
		runtimeabi.TaskOwnerRecordResultPointerOffsetV3,
		runtimeabi.TaskOwnerResultReserveBytesV3,
	)

	emitTaskOwnerProgramRowV3(e)

	// Scheduler stack, ticket binding, worker attachment, locator publication,
	// and activation are completed in that order.
	taskOwnerMmapV3(e, runtimeabi.TaskOwnerSchedulerStackBytesV3, failure)
	e.store(townBX, townStateSchedulerStackV3, townAX)
	e.store(townR12, 24, townAX)
	e.storeImm(townR12, 32, runtimeabi.TaskOwnerSchedulerStackBytesV3)
	taskOwnerSetFlagV3(e, townFlagStackMappedV3)
	e.externalCall(execkernel.KernelTicketArenaBootstrapSymbolV2)
	// Bootstrap returns an address, so zero is failure and nonzero is success.
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townBX, runtimeabi.TaskOwnerRecordTicketArenaOffsetV3, townAX)
	e.store(townBX, runtimeabi.TaskOwnerRecordTicketOffsetV3, townAX)
	e.mov(townR13, townAX)
	emitTaskOwnerBindTicketV3(e, failure)
	emitTaskOwnerLocatorV3(e, failure)

	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	e.storeImm(townR12, 8, uint64(runtimeabi.TaskOwnerActivationGenerationV3)<<16|
		uint64(ActorLifecycleReadyV1))
	e.load(townDI, townBX, runtimeabi.TaskOwnerRecordMappingBaseOffsetV3)
	e.load(townSI, townBX, runtimeabi.TaskOwnerRecordTicketArenaOffsetV3)
	e.xor(townDX, townDX)
	e.imm64(townCX, 1)
	e.imm32(townR8, uint32(
		execkernel.KernelActorPublishInitialReadyV2|execkernel.KernelActorQueueGlobalV2<<8,
	))
	e.xor(townR9, townR9)
	e.externalCall(runtimeabi.TaskOwnerActivationPublishV3Symbol)
	e.test(townAX)
	e.branch(failure, 0x0f, 0x84)
	e.store(townR12, 176, townAX)
	taskOwnerSetFlagV3(e, townFlagTicketPublishedV3)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordTicketGenerationOffsetV3,
		runtimeabi.TaskOwnerTicketGenerationV3)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordActivationGenerationV3,
		runtimeabi.TaskOwnerActivationGenerationV3)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordLifecycleGenerationV3,
		runtimeabi.TaskOwnerActivationGenerationV3)
	taskOwnerSetPhaseV3(
		e,
		runtimeabi.TaskOwnerPhaseConstructingV3,
		runtimeabi.TaskOwnerPhaseActivatedV3,
		failure,
	)
	taskOwnerHashConstructionRecordV3(e)
	e.xor(townAX, townAX)
	e.epilogue()

	e.label(failure)
	emitTaskOwnerConstructionRollbackV3(e)
	e.label("construct_stale")
	e.returnStatus(runtimeabi.TaskOwnerStatusInvalidStateV3)
}

func emitTaskOwnerRetainAllocationV3(
	e *taskOwnerNativeEmitterV3,
	localOffset, rowOffset, recordOffset int32,
	allocationBytes uint64,
) {
	for word := int32(0); word < 5; word++ {
		e.load(townAX, townBP, localOffset+word*8)
		e.store(townR12, rowOffset+word*8, townAX)
	}
	for word := int32(0); word < 2; word++ {
		e.load(townAX, townBP, localOffset+word*8)
		e.store(townBX, recordOffset+word*8, townAX)
	}
	e.storeImm(townBX, recordOffset+16, allocationBytes)
	e.incMem(townBX, runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3)
}

func emitTaskOwnerConstructionRollbackV3(e *taskOwnerNativeEmitterV3) {
	const rollbackFailure = "construct_rollback_failure"
	e.incMem(townBX, runtimeabi.TaskOwnerRecordRollbackCountOffsetV3)

	// A successfully published activation is recycled before the Task row is
	// rewritten into its Memory-authenticated terminal form.
	e.load(townAX, townBX, townStateFlagsV3)
	e.andImm(townAX, uint32(townFlagTicketPublishedV3))
	e.branch("construct_rollback_ticket_done", 0x0f, 0x84)
	e.load(townR13, townBX, runtimeabi.TaskOwnerRecordTicketOffsetV3)
	e.test(townR13)
	e.branch(rollbackFailure, 0x0f, 0x84)
	published := uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32 |
		uint64(runtimeabi.ActivationTicketPublishedV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	claimed := uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32 |
		uint64(runtimeabi.ActivationTicketClaimedV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	taskOwnerCASLiteralV3(e, townR13, 0, published, claimed, rollbackFailure)
	for offset := int32(64); offset < 160; offset += 8 {
		e.storeImm(townR13, offset, 0)
	}
	e.storeImm(townR13, 168, uint64(2)<<32)
	dormant := uint64(2)<<32 | uint64(runtimeabi.ActivationTicketDormantV1)<<16 |
		uint64(runtimeabi.TicketKindActivationV1)
	taskOwnerCASLiteralV3(e, townR13, 0, claimed, dormant, rollbackFailure)
	taskOwnerClearFlagV3(e, townFlagTicketPublishedV3)
	e.label("construct_rollback_ticket_done")

	// The provider owns both rollback forms. An unpublished ledger uses its
	// reverse abort endpoint. A committed ledger uses the genuine prepare,
	// unmap-once, and charge-release chain for every child.
	emitTaskOwnerConstructionChildrenRollbackV3(e, rollbackFailure)

	// Allocation records become visible in state immediately after each
	// successful allocation. A failure after the first allocation cannot lose
	// that token on the endpoint stack.
	e.load(townAX, townBX, townStateFlagsV3)
	e.andImm(townAX, uint32(townFlagTaskDomainOpenV3))
	e.branch("construct_rollback_allocations_done", 0x0f, 0x84)
	e.load(townR15, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
	emitTaskOwnerDropOneV3(
		e,
		runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
		runtimeabi.TaskOwnerRecordPayloadTokenOffsetV3,
		"construct_rollback_payload",
		rollbackFailure,
	)
	emitTaskOwnerDropOneV3(
		e,
		runtimeabi.TaskOwnerRecordResultPointerOffsetV3,
		runtimeabi.TaskOwnerRecordResultTokenOffsetV3,
		"construct_rollback_result",
		rollbackFailure,
	)
	e.zero(
		townBX,
		runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
		runtimeabi.TaskOwnerRecordAllocationBirthsOffsetV3-
			runtimeabi.TaskOwnerRecordPayloadPointerOffsetV3,
	)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	for offset := int32(688); offset < 768; offset += 8 {
		e.storeImm(townR12, offset, 0)
	}
	e.label("construct_rollback_allocations_done")

	// Worker detach precedes stack unmap. The state words are cleared only after
	// the genuine Memory endpoint and raw unmap both succeed.
	e.load(townAX, townBX, townStateFlagsV3)
	e.andImm(townAX, uint32(townFlagWorkerAttachedV3))
	e.branch("construct_rollback_worker_done", 0x0f, 0x84)
	e.load(townR15, townBX, runtimeabi.TaskOwnerRecordWorkerLocalOffsetV3)
	e.load(townDI, townBX, townStateTLSV3)
	e.test(townDI)
	e.branch(rollbackFailure, 0x0f, 0x84)
	e.imm32(townSI, uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, rollbackFailure)
	e.storeImm(townBX, townStateTLSV3, 0)
	taskOwnerClearFlagV3(e, townFlagWorkerAttachedV3)
	e.label("construct_rollback_worker_done")

	e.load(townAX, townBX, townStateFlagsV3)
	e.andImm(townAX, uint32(townFlagStackMappedV3))
	e.branch("construct_rollback_stack_done", 0x0f, 0x84)
	e.load(townR12, townBX, townStateSchedulerStackV3)
	e.test(townR12)
	e.branch(rollbackFailure, 0x0f, 0x84)
	taskOwnerMunmapV3(
		e,
		townR12,
		runtimeabi.TaskOwnerSchedulerStackBytesV3,
		rollbackFailure,
	)
	e.storeImm(townBX, townStateSchedulerStackV3, 0)
	e.load(townR13, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	e.storeImm(townR13, 24, 0)
	e.storeImm(townR13, 32, 0)
	taskOwnerClearFlagV3(e, townFlagStackMappedV3)
	e.label("construct_rollback_stack_done")

	// The locator is constructor-owned static BSS, not an allocation. Failure is
	// one-shot, so revoke the state reference without unmapping the final image.
	e.storeImm(townBX, townStateLocatorV3, 0)
	taskOwnerClearFlagV3(e, townFlagLocatorSealedV3)

	// Close the Task domain with the same published terminal union that the
	// normal retained transaction uses. Runtime-owner infrastructure stays live
	// because package A has no success-side owner-3 teardown authority.
	e.load(townAX, townBX, townStateFlagsV3)
	e.andImm(townAX, uint32(townFlagTaskDomainOpenV3))
	e.branch("construct_rollback_domain_done", 0x0f, 0x84)
	e.load(townR12, townBX, runtimeabi.TaskOwnerRecordTaskRowOffsetV3)
	emitTaskOwnerProgramRowV3(e)
	e.storeImm(townR12, 8, uint64(4)<<16|uint64(ActorLifecycleClosedV1))
	e.storeImm(townR12, 200, uint64(runtimeabi.TaskOwnerTaskHandleV3)<<32)
	e.storeImm(townR12, 360, uint64(1)<<8|uint64(TaskResultConsumedV1))
	e.storeImm(townR12, 656, runtimeabi.TaskOwnerTaskHandleV3)
	e.storeImm(townR12, 640, 0)
	for offset := int32(864); offset < 896; offset += 8 {
		e.storeImm(townR12, offset, 0)
	}
	taskOwnerHashDomainBodyV3(
		e,
		townRDataOwnedDomain,
		len(taskOwnerOwnedDomainV3),
		townR12,
		640,
		256,
		townR12,
		864,
	)
	e.storeImm(
		townR12,
		640,
		uint64(1)<<8|uint64(ActorTaskOwnedDomainCloseClaimedV1),
	)
	e.load(townDI, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.load(townSI, townBX, runtimeabi.TaskOwnerRecordAuthorityOffsetV3)
	e.imm32(townDX, uint32(runtimeabi.MemoryDomainOwnerTaskV2))
	e.imm64(townCX, runtimeabi.TaskOwnerTaskHandleV3)
	e.imm64(townR8, runtimeabi.TaskOwnerTaskGenerationV3)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryRuntimeDomainCloseV2Symbol, rollbackFailure)
	e.storeImm(townR12, 464, 0)
	e.storeImm(townR12, 472, 0)
	e.storeImm(townBX, runtimeabi.TaskOwnerRecordLifecycleGenerationV3, 4)
	taskOwnerClearFlagV3(e, townFlagTaskDomainOpenV3)
	e.label("construct_rollback_domain_done")

	e.storeImm(
		townBX,
		runtimeabi.TaskOwnerRecordPhaseOffsetV3,
		uint64(runtimeabi.TaskOwnerPhaseRolledBackV3),
	)
	taskOwnerHashConstructionRecordV3(e)
	e.returnStatus(runtimeabi.TaskOwnerStatusAllocationFailedV3)

	e.label(rollbackFailure)
	e.storeImm(
		townBX,
		runtimeabi.TaskOwnerRecordPhaseOffsetV3,
		uint64(runtimeabi.TaskOwnerPhaseFailedV3),
	)
	taskOwnerHashConstructionRecordV3(e)
	e.returnStatus(runtimeabi.TaskOwnerStatusRollbackFailedV3)
}

func emitTaskOwnerConstructionChildrenRollbackV3(
	e *taskOwnerNativeEmitterV3,
	failure string,
) {
	e.namedData(townR14, runtimeabi.TaskOwnerChildLedgerV3Symbol)
	e.load(townAX, townR14, runtimeabi.MemoryActorChildHeaderStateOffsetV1)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerCommittedV1))
	e.branch("construct_rollback_children_committed", 0x0f, 0x84)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerOpenV1))
	e.branch("construct_rollback_children_abort", 0x0f, 0x84)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerAbortingV1))
	e.branch("construct_rollback_children_abort", 0x0f, 0x84)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerEmptyV1))
	e.branch("construct_rollback_children_done", 0x0f, 0x84)
	e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildLedgerAbortedV1))
	e.branch("construct_rollback_children_done", 0x0f, 0x84)
	e.branch(failure, 0xe9)

	e.label("construct_rollback_children_abort")
	for kind := runtimeabi.TaskOwnerChildCountV3; kind >= 1; kind-- {
		rowOffset := runtimeabi.MemoryActorChildHeaderBytesV1 +
			(kind-1)*runtimeabi.MemoryActorChildRowBytesV1
		skip := fmt.Sprintf("construct_rollback_child_abort_%d_done", kind)
		call := fmt.Sprintf("construct_rollback_child_abort_%d_call", kind)
		e.lea(townR15, townR14, int32(rowOffset))
		e.load(townAX, townR15, runtimeabi.MemoryActorChildRowStateOffsetV1)
		e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowEmptyV1))
		e.branch(skip, 0x0f, 0x84)
		e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowAbortedV1))
		e.branch(skip, 0x0f, 0x84)
		e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowConstructingV1))
		e.branch(call, 0x0f, 0x84)
		e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowInitializedV1))
		e.branch(call, 0x0f, 0x84)
		e.branch(failure, 0xe9)
		e.label(call)
		e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
		taskOwnerCallCheckedV3(e, runtimeabi.MemoryActorChildAbortV1Symbol, failure)
		e.label(skip)
	}
	e.branch("construct_rollback_children_done", 0xe9)

	e.label("construct_rollback_children_committed")
	for kind := 1; kind <= runtimeabi.TaskOwnerChildCountV3; kind++ {
		rowOffset := runtimeabi.MemoryActorChildHeaderBytesV1 +
			(kind-1)*runtimeabi.MemoryActorChildRowBytesV1
		e.lea(townR15, townR14, int32(rowOffset))
		e.load(townAX, townR15, runtimeabi.MemoryActorChildRowStateOffsetV1)
		e.cmpImm(townAX, uint32(runtimeabi.MemoryActorChildRowInitializedV1))
		e.branch(failure, 0x0f, 0x85)
		e.zero(townBP, townLocalOutV3, runtimeabi.MemoryActorChildTupleBytesV1)
		for _, field := range []struct{ tuple, row int32 }{
			{runtimeabi.MemoryActorChildOutBaseOffsetV1,
				runtimeabi.MemoryActorChildRowBaseOffsetV1},
			{runtimeabi.MemoryActorChildOutExtentOffsetV1,
				runtimeabi.MemoryActorChildRowExtentOffsetV1},
			{runtimeabi.MemoryActorChildOutMappingGenerationV1,
				runtimeabi.MemoryActorChildRowMappingGenerationV1},
			{runtimeabi.MemoryActorChildOutTokenOffsetV1,
				runtimeabi.MemoryActorChildRowTokenOffsetV1},
			{runtimeabi.MemoryActorChildOutDomainOffsetV1,
				runtimeabi.MemoryActorChildRowDomainOffsetV1},
			{runtimeabi.MemoryActorChildOutAuthorityOffsetV1,
				runtimeabi.MemoryActorChildRowAuthorityOffsetV1},
		} {
			e.load(townAX, townR15, field.row)
			e.store(townBP, townLocalOutV3+field.tuple, townAX)
		}
		for _, field := range []struct{ tuple, row int32 }{
			{runtimeabi.MemoryActorChildOutKindOffsetV1,
				runtimeabi.MemoryActorChildRowKindOffsetV1},
			{runtimeabi.MemoryActorChildOutRankOffsetV1,
				runtimeabi.MemoryActorChildRowRankOffsetV1},
			{runtimeabi.MemoryActorChildOutEntryKindOffsetV1,
				runtimeabi.MemoryActorChildRowEntryKindOffsetV1},
		} {
			e.load32(townAX, townR15, field.row)
			e.store32(townBP, townLocalOutV3+field.tuple, townAX)
		}
		e.load(townDI, townR15, runtimeabi.MemoryActorChildRowBaseOffsetV1)
		e.load(townSI, townR15, runtimeabi.MemoryActorChildRowExtentOffsetV1)
		e.lea(townDX, townBP, townLocalHashV3)
		e.call("sha")
		e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
		e.lea(townSI, townBP, townLocalOutV3)
		e.load(townDX, townR14, runtimeabi.MemoryActorChildHeaderRootGenerationV1)
		e.lea(townCX, townBP, townLocalHashV3)
		taskOwnerCallCheckedV3(e, runtimeabi.MemoryActorChildPrepareV1Symbol, failure)

		e.zero(
			townBP,
			townLocalRollbackReceiptV3,
			runtimeabi.MemoryActorChildReceiptBytesV1,
		)
		e.storeImm(
			townBP,
			townLocalRollbackReceiptV3,
			uint64(runtimeabi.MemoryActorChildReceiptBytesV1)<<32|1,
		)
		for _, field := range []struct{ receipt, row int32 }{
			{8, runtimeabi.MemoryActorChildRowRankOffsetV1},
			{12, runtimeabi.MemoryActorChildRowEntryKindOffsetV1},
		} {
			e.load32(townAX, townR15, field.row)
			e.store32(townBP, townLocalRollbackReceiptV3+field.receipt, townAX)
		}
		for _, field := range []struct{ receipt, row int32 }{
			{16, runtimeabi.MemoryActorChildRowLifecycleGenerationV1},
			{24, runtimeabi.MemoryActorChildRowMappingGenerationV1},
			{32, runtimeabi.MemoryActorChildRowBaseOffsetV1},
			{40, runtimeabi.MemoryActorChildRowExtentOffsetV1},
		} {
			e.load(townAX, townR15, field.row)
			e.store(townBP, townLocalRollbackReceiptV3+field.receipt, townAX)
		}
		e.copy(
			townBP,
			townLocalRollbackReceiptV3+48,
			townR15,
			runtimeabi.MemoryActorChildRowLayoutDigestOffsetV1,
			32,
		)
		e.copy(
			townBP,
			townLocalRollbackReceiptV3+80,
			townR15,
			runtimeabi.MemoryActorChildRowContentDigestOffsetV1,
			32,
		)
		e.storeImm32(townBP, townLocalRollbackReceiptV3+124, 2)

		e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
		taskOwnerCallCheckedV3(e, runtimeabi.MemoryActorChildUnmapOnceV1Symbol, failure)
		e.lea(townDI, townBP, townLocalRollbackReceiptV3)
		e.imm32(townSI, runtimeabi.MemoryActorChildReceiptBytesV1)
		e.lea(townDX, townBP, townLocalRollbackDigestV3)
		e.call("sha")
		e.load(townDI, townR15, runtimeabi.MemoryActorChildRowTokenOffsetV1)
		e.lea(townSI, townBP, townLocalRollbackReceiptV3)
		e.lea(townDX, townBP, townLocalRollbackDigestV3)
		taskOwnerCallCheckedV3(e, runtimeabi.MemoryActorChildReleaseChargeV1Symbol, failure)
	}
	taskOwnerClearFlagV3(e, townFlagChildrenCommittedV3|townFlagChildrenFrozenV3)
	e.label("construct_rollback_children_done")
}

func emitTaskOwnerConstructChildrenV3(
	e *taskOwnerNativeEmitterV3,
	failure string,
) {
	for kind := uint32(1); kind <= uint32(runtimeabi.TaskOwnerChildCountV3); kind++ {
		e.zero(townBP, townLocalOutV3, runtimeabi.MemoryActorChildOutBytesV1)
		e.load(townDI, townBX, townStateRuntimePairV3)
		e.load(townSI, townBX, townStateRuntimeAuthorityV3)
		e.imm64(townDX, 1)
		e.imm32(townCX, kind)
		e.lea(townR8, townBP, townLocalOutV3)
		taskOwnerCallCheckedV3(e, runtimeabi.MemoryActorChildCreateV1Symbol, failure)
		e.load(townDI, townBP, townLocalOutV3+runtimeabi.MemoryActorChildOutTokenOffsetV1)
		taskOwnerCallCheckedV3(
			e,
			runtimeabi.MemoryActorChildMarkInitializedV1Symbol,
			failure,
		)
	}
	e.load(townDI, townBX, townStateRuntimePairV3)
	e.load(townSI, townBX, townStateRuntimeAuthorityV3)
	e.imm64(townDX, 1)
	taskOwnerCallCheckedV3(e, runtimeabi.MemoryActorChildrenCommitV1Symbol, failure)
	taskOwnerSetFlagV3(e, townFlagChildrenCommittedV3)
}

func emitTaskOwnerProgramRowV3(e *taskOwnerNativeEmitterV3) {
	row := townR12
	e.storeImm32(row, 204, e.program.ProgramIDV3()-actorprogram.FirstEntryIDV1+1)
	e.storeImm32(row, 216, e.program.ProgramIDV3())
	e.storeImm(row, 264, 0)
	e.storeImm(row, 280, uint64(ActorSlotKindTaskV1))
	taskOwnerStoreDigestV3(e, row, 400, e.program.DigestFieldV3(208))
	e.storeImm(row, 656, runtimeabi.TaskOwnerTaskOrdinalV3)
	e.storeImm(row, 664, runtimeabi.TaskOwnerTaskGenerationV3)
	e.storeImm(row, 672, 0)
	e.storeImm(row, 680, runtimeabi.TaskOwnerResultReserveBytesV3)
	taskOwnerStoreDigestV3(e, row, 768, e.program.DigestFieldV3(240))
	taskOwnerStoreDigestV3(e, row, 800, e.program.DigestFieldV3(272))
	taskOwnerStoreDigestV3(e, row, 832, e.program.DigestFieldV3(304))
	// The stage-1 source authenticates the raw 256-byte union with Control and
	// OwnerDigest zero. Publish TASK_OWNED only after that digest is complete.
	e.storeImm(row, 640, 0)
	for offset := int32(864); offset < 896; offset += 8 {
		e.storeImm(row, offset, 0)
	}
	e.lea(townDI, row, 640)
	e.imm32(townSI, 256)
	e.lea(townDX, row, 864)
	e.call("sha")
	e.storeImm(row, 640, uint64(1)<<8|uint64(ActorTaskOwnedTaskOwnedV1))
}

func emitTaskOwnerBindTicketV3(
	e *taskOwnerNativeEmitterV3,
	failure string,
) {
	const activationKind = uint64(runtimeabi.TicketKindActivationV1)
	unbound := uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32 | activationKind
	binding := uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32 |
		uint64(runtimeabi.ActivationTicketBindingV1)<<16 | activationKind
	dormant := uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32 |
		uint64(runtimeabi.ActivationTicketDormantV1)<<16 | activationKind
	e.imm64(townAX, unbound)
	e.imm64(townCX, binding)
	e.lockCmpxchg(townR13, 0, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.storeImm(townR13, 8, 0)
	e.load(townAX, townBX, runtimeabi.TaskOwnerRecordDomainOffsetV3)
	e.store(townR13, 16, townAX)
	e.storeImm(townR13, 24, runtimeabi.TaskOwnerTaskGenerationV3)
	taskOwnerStoreDigestV3(
		e,
		townR13,
		32,
		runtimeabi.ActivationDescriptorDigestBytesV1(),
	)
	for offset := int32(64); offset < 168; offset += 8 {
		e.storeImm(townR13, offset, 0)
	}
	e.storeImm(townR13, 168, uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32)
	e.storeImm(townR13, 176, 0)
	e.storeImm(townR13, 184, 0)
	e.imm64(townAX, binding)
	e.imm64(townCX, dormant)
	e.lockCmpxchg(townR13, 0, townCX)
	e.branch(failure, 0x0f, 0x85)
	e.storeImm(townR12, 176, uint64(runtimeabi.TaskOwnerTicketGenerationV3)<<32|1)
}
