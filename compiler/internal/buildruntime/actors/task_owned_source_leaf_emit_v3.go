package actors

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	tsAX              = 0
	tsCX              = 1
	tsDX              = 2
	tsSP              = 4
	tsBP              = 5
	tsSI              = 6
	tsDI              = 7
	tsR8              = 8
	tsR9              = 9
	tsR10             = 10
	tsR11             = 11
	tsWorker          = 15
	tsFrame           = 1024
	tsSlot            = 0
	tsRow             = 8
	tsGeneration      = 16
	tsLifecycle       = 24
	tsTicket          = 32
	tsTicketControl   = 40
	tsDomain          = 48
	tsAuthority       = 56
	tsOwnedControl    = 64
	tsCandidate       = 72
	tsCandidateToken  = 80
	tsCandidateUsable = 88
	tsHandle          = 96
	tsStatus          = 112
	tsAllocation      = 128
	tsHash            = 176
	tsRegionCopy      = 256
)

type taskSourcePatchV3 struct {
	at    int
	label string
}

type taskSourceEmitterV3 struct {
	code    []byte
	labels  map[string]int
	patches []taskSourcePatchV3
	relocs  []tobj.Reloc
}

func (e *taskSourceEmitterV3) emit(b ...byte) { e.code = append(e.code, b...) }
func (e *taskSourceEmitterV3) u32(n uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], n)
	e.emit(b[:]...)
}
func (e *taskSourceEmitterV3) rex(wide bool, reg, base int) {
	b := byte(0x40)
	if wide {
		b |= 8
	}
	if reg >= 8 {
		b |= 4
	}
	if base >= 8 {
		b |= 1
	}
	if b != 0x40 {
		e.emit(b)
	}
}
func (e *taskSourceEmitterV3) mov(dst, src int) {
	e.rex(true, src, dst)
	e.emit(0x89, byte(0xc0|(src&7)<<3|dst&7))
}
func (e *taskSourceEmitterV3) mem(op byte, wide bool, reg, base, offset int) {
	e.rex(wide, reg, base)
	e.emit(op, byte(0x80|(reg&7)<<3|base&7))
	if base&7 == 4 {
		e.emit(0x24)
	}
	e.u32(uint32(offset))
}
func (e *taskSourceEmitterV3) load(reg, base, offset int) {
	e.mem(0x8b, true, reg, base, offset)
}
func (e *taskSourceEmitterV3) store(base, offset, reg int) {
	e.mem(0x89, true, reg, base, offset)
}
func (e *taskSourceEmitterV3) imm(reg int, n uint64) {
	e.rex(true, 0, reg)
	e.emit(byte(0xb8 | reg&7))
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], n)
	e.emit(b[:]...)
}
func (e *taskSourceEmitterV3) op(group, reg int, n int32) {
	e.rex(true, 0, reg)
	e.emit(0x81, byte(0xc0|group<<3|reg&7))
	e.u32(uint32(n))
}
func (e *taskSourceEmitterV3) branch(label string, opcode ...byte) {
	e.emit(opcode...)
	e.patches = append(e.patches, taskSourcePatchV3{len(e.code), label})
	e.u32(0)
}
func (e *taskSourceEmitterV3) equal(left, right int) {
	e.rex(true, right, left)
	e.emit(0x39, byte(0xc0|(right&7)<<3|left&7))
	e.branch("fatal", 0x0f, 0x85)
}
func (e *taskSourceEmitterV3) literal(reg int, value uint64) {
	e.imm(tsCX, value)
	e.equal(reg, tsCX)
}
func (e *taskSourceEmitterV3) nonzero(reg int) {
	e.op(7, reg, 0)
	e.branch("fatal", 0x0f, 0x84)
}
func (e *taskSourceEmitterV3) pointer(reg, align, extent int) {
	// Preserve the original pointer even when the input itself is RAX.
	e.mov(tsR8, reg)
	e.nonzero(tsR8)
	e.mov(tsAX, tsR8)
	e.op(4, tsAX, int32(align-1))
	e.literal(tsAX, 0)
	e.mov(tsAX, tsR8)
	e.op(0, tsAX, int32(extent))
	e.branch("fatal", 0x0f, 0x82)
}
func (e *taskSourceEmitterV3) snapshot(field, slotOffset int) {
	e.load(tsAX, tsR10, slotOffset)
	e.store(tsBP, field, tsAX)
}
func (e *taskSourceEmitterV3) repeat(field, slotOffset int) {
	e.load(tsAX, tsR10, slotOffset)
	e.load(tsDX, tsBP, field)
	e.equal(tsAX, tsDX)
}
func (e *taskSourceEmitterV3) external(name string, call bool) uint32 {
	if call {
		e.emit(0xe8)
	} else {
		e.emit(0xe9)
	}
	at := uint32(len(e.code))
	e.u32(0)
	kind := tobj.RelocCallRel32
	// A direct fatal JMP uses the same exact PC-relative Code relocation.
	e.relocs = append(e.relocs, tobj.Reloc{Kind: kind, At: at, Name: name})
	return at
}

func emitTaskSourceLeafV3(
	plan SourceEntryPlanV3, registry []byte, length uint64,
	result, transfer, payload [32]byte,
) (*tobj.Object, []TaskSourceEdgeV3, TaskSourceLocatorSiteV3, error) {
	var absent TaskSourceLocatorSiteV3
	e := &taskSourceEmitterV3{labels: make(map[string]int)}
	// This is the actual first instruction, before a prologue, access or call.
	e.emit(0x4c, 0x8d, 0x1d)
	e.u32(0)
	e.relocs = append(e.relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: 3, Addend: actorprogram.HeaderBytesV1,
	})
	e.emit(0x55)
	e.op(5, tsSP, tsFrame)
	e.mov(tsBP, tsSP)
	e.emit(0xfc)
	e.store(tsBP, tsSlot, tsR10)
	e.store(tsBP, tsRow, tsR11)
	e.literal(tsDI, actorprogram.FirstEntryIDV1)
	e.branch("worker", 0xe8)
	e.literal(tsAX, 0)
	e.emit(0x48, 0x8d, 0x3d)
	locatorAt := uint32(len(e.code))
	e.u32(0) // private deferred reference, never an ordinary named relocation
	e.store(tsBP, 120, tsDI)
	e.branch("locator", 0xe8)
	e.literal(tsAX, 0)
	e.load(tsDI, tsBP, 120)
	e.branch("activation", 0xe8)
	e.literal(tsAX, actorprogram.FirstEntryIDV1)
	e.load(tsCX, tsBP, tsSlot)
	e.equal(tsR10, tsCX)
	e.store(tsBP, tsTicket, tsR11)
	e.store(tsBP, tsTicketControl, tsR8)
	e.store(tsBP, tsLifecycle, tsR9)
	e.store(tsBP, tsGeneration, tsDX)
	e.load(tsDI, tsBP, 120)
	e.branch("row", 0xe8)
	e.literal(tsAX, actorprogram.FirstEntryIDV1)
	e.load(tsCX, tsBP, tsSlot)
	e.equal(tsR10, tsCX)
	e.load(tsCX, tsBP, tsRow)
	e.equal(tsR11, tsCX)
	// The upstream validator is the sole 0->1 publisher. A leaf never repairs it.
	e.load(tsAX, tsR10, 264)
	e.literal(tsAX, 1)
	e.snapshot(tsDomain, 464)
	e.nonzero(tsAX)
	e.imm(tsCX, runtimeabi.MemoryProcessRootDomainHandleV2)
	e.rex(true, tsCX, tsAX)
	e.emit(0x39, 0xc8)
	e.branch("fatal", 0x0f, 0x84)
	e.snapshot(tsAuthority, 472)
	e.nonzero(tsAX)
	e.snapshot(tsOwnedControl, 640)
	e.mov(tsDX, tsAX)
	e.op(4, tsDX, 255)
	e.literal(tsDX, 8) // TASK_OWNED, never TASK_FINALIZING on the user stack
	e.op(7, tsAX, 255)
	e.branch("fatal", 0x0f, 0x86)
	e.repeat(tsGeneration, 648)
	e.load(tsAX, tsR10, 368)
	e.op(4, tsAX, 7) // only the result-state bits; an armed waiter may coexist
	e.literal(tsAX, 0)
	// Full 896-byte row geometry was rechecked by the activation fragment.
	e.load(tsDI, tsBP, 120)
	e.load(tsDX, tsDI, 16)
	e.mov(tsAX, tsR10)
	e.rex(true, tsDX, tsAX)
	e.emit(0x29, 0xd0)
	e.branch("fatal", 0x0f, 0x82)
	e.imm(tsDX, 0)
	e.imm(tsCX, 896)
	e.emit(0x48, 0xf7, 0xf1)
	e.literal(tsDX, 0)
	e.store(tsBP, tsHandle, tsAX)
	e.load(tsDX, tsR10, 656)
	e.equal(tsAX, tsDX) // predecessor physical Task handle slot, route high bits zero
	e.repeat(tsGeneration, 664)
	e.load(tsAX, tsBP, tsHandle)
	e.op(0, tsAX, 1)
	e.store(tsBP, tsHandle, tsAX)
	for word := 0; word < 4; word++ {
		e.load(tsAX, tsR10, 768+word*8)
		e.literal(tsAX, binary.LittleEndian.Uint64(payload[word*8:]))
		e.load(tsAX, tsR10, 800+word*8)
		e.literal(tsAX, binary.LittleEndian.Uint64(result[word*8:]))
	}
	e.load(tsAX, tsR10, 680)
	e.literal(tsAX, 136)
	e.snapshot(tsCandidate, 728)
	e.pointer(tsAX, 16, 136)
	e.load(tsAX, tsBP, tsCandidate)
	e.load(tsDX, tsR10, 688)
	e.rex(true, tsDX, tsAX)
	e.emit(0x39, 0xd0)
	e.branch("fatal", 0x0f, 0x84)
	e.snapshot(tsCandidateToken, 736)
	e.nonzero(tsAX)
	e.snapshot(tsCandidateUsable, 744)
	e.op(7, tsAX, 136)
	e.branch("fatal", 0x0f, 0x82)
	e.repeat(tsDomain, 752)
	e.repeat(tsAuthority, 760)
	emitTaskSourceRegionHashV3(e)
	e.load(tsDI, tsBP, tsCandidate)
	for offset := 0; offset < 136; offset += 8 {
		e.load(tsAX, tsDI, offset)
		e.literal(tsAX, 0)
	}
	// Compile the checked source allocation intent directly, with the slot pair.
	for offset := 0; offset < 40; offset += 8 {
		e.imm(tsAX, 0)
		e.store(tsBP, tsAllocation+offset, tsAX)
	}
	e.imm(tsDI, length)
	e.imm(tsSI, 16)
	e.load(tsDX, tsBP, tsDomain)
	e.load(tsCX, tsBP, tsAuthority)
	e.mem(0x8d, true, tsR8, tsBP, tsAllocation)
	allocateAt := e.external(runtimeabi.MemoryRuntimeAllocateV2Symbol, true)
	e.store(tsBP, tsStatus, tsAX)
	emitTaskSourceTerminalRecheckV3(e)
	e.load(tsAX, tsBP, tsStatus)
	e.op(7, tsAX, 0)
	e.branch("allocated", 0x0f, 0x84)
	emitTaskSourceBuildFailureV3(e)
	e.imm(tsR9, runtimeabi.TaskSourceCandidateBuildFailedV3)
	e.branch("candidate", 0xe9)
	e.labels["allocated"] = len(e.code)
	e.load(tsDI, tsBP, tsAllocation)
	e.pointer(tsDI, 16, int(length))
	e.load(tsAX, tsBP, tsAllocation+8)
	e.nonzero(tsAX)
	e.load(tsAX, tsBP, tsAllocation+16)
	e.op(7, tsAX, int32(length))
	e.branch("fatal", 0x0f, 0x82)
	for _, field := range []struct{ out, expected int }{
		{24, tsDomain}, {32, tsAuthority},
	} {
		e.load(tsAX, tsBP, tsAllocation+field.out)
		e.load(tsDX, tsBP, field.expected)
		e.equal(tsAX, tsDX)
	}
	e.imm(tsR9, runtimeabi.TaskSourceCandidateSuccessV3)
	e.labels["candidate"] = len(e.code)
	e.load(tsDI, tsBP, tsCandidate)
	e.imm(tsAX, uint64(runtimeabi.TaskSourceCandidateBytesV3)<<32|3)
	e.store(tsDI, 0, tsAX)
	e.load(tsAX, tsBP, tsHandle)
	e.store(tsDI, 16, tsAX)
	e.load(tsAX, tsBP, tsGeneration)
	e.store(tsDI, 24, tsAX)
	for _, field := range []struct {
		offset int
		digest [32]byte
	}{
		{32, result}, {64, transfer},
	} {
		for word := 0; word < 4; word++ {
			e.imm(tsAX, binary.LittleEndian.Uint64(field.digest[word*8:]))
			e.store(tsDI, field.offset+word*8, tsAX)
		}
	}
	e.load(tsAX, tsBP, tsAllocation)
	e.store(tsDI, 96, tsAX)
	e.imm(tsAX, length)
	e.op(7, tsR9, runtimeabi.TaskSourceCandidateSuccessV3)
	e.branch("candidate_length", 0x0f, 0x84)
	e.imm(tsAX, 0)
	e.labels["candidate_length"] = len(e.code)
	e.store(tsDI, 104, tsAX)
	e.load(tsAX, tsBP, tsAllocation+8)
	e.store(tsDI, 112, tsAX)
	e.load(tsAX, tsBP, tsStatus)
	e.store(tsDI, 120, tsAX)
	e.mem(0x89, false, tsR9, tsDI, 8) // outcome commit is the last candidate write
	e.imm(tsAX, 0)                    // READY only after the complete immutable candidate
	e.op(0, tsSP, tsFrame)
	e.emit(0x5d, 0xfc, 0xc3)
	e.labels["fatal"] = len(e.code)
	e.emit(0xfc)
	fatalAt := e.external(taskSourceFatalSymbolV3, false)
	for _, part := range []struct {
		name  string
		build func() ([]byte, error)
	}{
		{"worker", actorprogramrt.BuildWorkerIdentityCheckV2},
		{"locator", actorprogramrt.BuildRuntimeLocatorCheckV2},
		{"activation", func() ([]byte, error) {
			return actorprogramrt.BuildActivationSnapshotV2(actorprogram.EntryKindTaskV1)
		}},
		{"row", func() ([]byte, error) {
			return actorprogramrt.BuildProgramRowCheckV2(actorprogram.EntryKindTaskV1)
		}},
		{"sha", trustedunits.BuildOwnedSHA256CodeV1},
	} {
		code, err := part.build()
		if err != nil {
			return nil, nil, absent, err
		}
		for len(e.code)%16 != 0 {
			e.emit(0x90)
		}
		e.labels[part.name] = len(e.code)
		e.code = append(e.code, code...)
	}
	if len(e.code) > actorprogram.LeafMaxOwnedCodeBytesV2 {
		return nil, nil, absent, fmt.Errorf("Task source leaf: complete owned Code exceeds 65536")
	}
	for _, patch := range e.patches {
		target, ok := e.labels[patch.label]
		if !ok {
			return nil, nil, absent, fmt.Errorf("Task source leaf: absent local edge")
		}
		binary.LittleEndian.PutUint32(e.code[patch.at:], uint32(int32(target-patch.at-4)))
	}
	if err := checkTaskSourceInstructionsV3(e.code, map[uint32]bool{
		allocateAt: true, fatalAt: true,
	}); err != nil {
		return nil, nil, absent, err
	}
	allocate, err := taskSourceAllocateEdgeV3(allocateAt)
	if err != nil {
		return nil, nil, absent, err
	}
	fatalABI, err := actorprogram.DispatchRoleCallABIDigestV3(actorprogram.DispatchRoleFatalV3)
	if err != nil {
		return nil, nil, absent, err
	}
	fatal, err := actorprogramrt.BuildFatalV2(0x400000, 0x500000)
	if err != nil {
		return nil, nil, absent, err
	}
	messageField := actorprogramrt.FatalMessageLEADisplacementOffsetV2
	for i := messageField; i < messageField+4; i++ {
		fatal.Code[i] = 0
	}
	edges := []TaskSourceEdgeV3{allocate, {
		At: fatalAt, Target: taskSourceFatalSymbolV3, ContractDigest: fatalABI,
		CallABIDigest: fatalABI, CodeDigest: sha256.Sum256(fatal.Code),
	}}
	page, err := actorprogramrt.BuildLinuxX64StartupLocatorPageObjectV2()
	if err != nil {
		return nil, nil, absent, err
	}
	pageWire, err := tobj.MarshalObject(page)
	if err != nil {
		return nil, nil, absent, err
	}
	locator := TaskSourceLocatorSiteV3{
		At: locatorAt, Module: actorprogramrt.StartupLocatorPageModuleV2,
		ObjectDigest: sha256.Sum256(pageWire),
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "__tetra_task_owned_source_leaf_v3",
		CompilerVersion: "tetra-task-source-leaf-v3", Code: e.code,
		RData: append([]byte(nil), registry...), RDataAlign: 64,
		RequirementProfile: &plan.Input.ObjectRequirements,
		Symbols:            []tobj.Symbol{plan.Input.EntrySymbol}, Relocs: e.relocs,
		EmittedISARequirement: tobj.EmittedISARequirementPortable,
	}
	return object, edges, locator, nil
}

func emitTaskSourceRegionHashV3(e *taskSourceEmitterV3) {
	for offset := 0; offset < 256; offset += 8 {
		e.load(tsAX, tsR10, 640+offset)
		if offset == 0 || offset >= 224 {
			e.imm(tsAX, 0)
		}
		e.store(tsBP, tsRegionCopy+offset, tsAX)
	}
	e.mem(0x8d, true, tsDI, tsBP, tsRegionCopy)
	e.imm(tsSI, 256)
	e.mem(0x8d, true, tsDX, tsBP, tsHash)
	e.branch("sha", 0xe8)
	e.literal(tsAX, 0)
	e.load(tsR10, tsBP, tsSlot)
	for word := 0; word < 4; word++ {
		e.load(tsAX, tsBP, tsHash+word*8)
		e.load(tsDX, tsR10, 864+word*8)
		e.equal(tsAX, tsDX)
	}
}

func emitTaskSourceTerminalRecheckV3(e *taskSourceEmitterV3) {
	e.branch("worker", 0xe8)
	e.literal(tsAX, 0)
	e.load(tsDI, tsBP, 120)
	e.branch("activation", 0xe8)
	e.literal(tsAX, actorprogram.FirstEntryIDV1)
	for _, field := range []struct{ reg, saved int }{
		{tsR10, tsSlot}, {tsR11, tsTicket}, {tsR8, tsTicketControl},
		{tsR9, tsLifecycle}, {tsDX, tsGeneration},
	} {
		e.load(tsCX, tsBP, field.saved)
		e.equal(field.reg, tsCX)
	}
	e.load(tsDI, tsBP, 120)
	e.branch("row", 0xe8)
	e.literal(tsAX, actorprogram.FirstEntryIDV1)
	e.load(tsCX, tsBP, tsRow)
	e.equal(tsR11, tsCX)
	e.load(tsCX, tsBP, tsSlot)
	e.equal(tsR10, tsCX)
	for _, field := range []struct{ saved, offset int }{
		{tsDomain, 464}, {tsAuthority, 472}, {tsOwnedControl, 640},
		{tsCandidate, 728}, {tsCandidateToken, 736}, {tsCandidateUsable, 744},
	} {
		e.repeat(field.saved, field.offset)
	}
	e.load(tsAX, tsR10, 264)
	e.literal(tsAX, 1)
	emitTaskSourceRegionHashV3(e)
	// No writer may have constructed the candidate while this execution ran.
	e.load(tsDI, tsBP, tsCandidate)
	for offset := 0; offset < 136; offset += 8 {
		e.load(tsAX, tsDI, offset)
		e.literal(tsAX, 0)
	}
}

func emitTaskSourceBuildFailureV3(e *taskSourceEmitterV3) {
	// A failed provider operation cannot leave an unregistered allocation.
	for offset := 0; offset < 40; offset += 8 {
		e.load(tsAX, tsBP, tsAllocation+offset)
		e.literal(tsAX, 0)
	}
	e.load(tsAX, tsBP, tsStatus)
	e.emit(0x89, 0xc2) // mov edx,eax, exact low status code
	e.op(7, tsDX, int32(runtimeabi.MemoryRuntimeV2StatusOSError))
	e.branch("os_failure", 0x0f, 0x84)
	e.op(7, tsAX, int32(runtimeabi.MemoryRuntimeV2StatusResourceExhausted))
	e.branch("recoverable", 0x0f, 0x84)
	e.op(7, tsAX, int32(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded))
	e.branch("recoverable", 0x0f, 0x84)
	e.branch("fatal", 0xe9)
	e.labels["os_failure"] = len(e.code)
	e.emit(0x48, 0xc1, 0xe8, 32)
	e.nonzero(tsAX)
	e.op(7, tsAX, 1<<31-1)
	e.branch("fatal", 0x0f, 0x87)
	e.labels["recoverable"] = len(e.code)
}
