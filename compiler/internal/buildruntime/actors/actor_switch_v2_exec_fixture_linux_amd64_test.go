//go:build linux && amd64

package actors

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
)

const (
	asxCodeBase = uint64(0x401000)
	asxDataBase = uint64(0x1000000)
	asxDataSize = 0x200000
	asxTLS      = asxDataBase
	asxWorker   = asxDataBase + 0x100
	asxControl  = asxDataBase + 0x300
	asxContexts = asxDataBase + 0x400
	asxHeader   = asxDataBase + 0x1000
	asxRecords  = asxHeader + asxHeaderBytes

	asxHeaderBytes = 160
	asxRecordWords = 14
	asxRecordBytes = asxRecordWords * 8
	asxRounds      = 1000
	asxStackBytes  = 65536
	asxGuardBytes  = 4096

	asxHeaderMagic   = 0
	asxHeaderVersion = 8
	asxHeaderStatus  = 16
	asxHeaderMode    = 24
	asxHeaderRounds  = 32
	asxHeaderCount   = 40
	asxHeaderNormalA = 48
	asxHeaderNormalB = 56
	asxHeaderShadowA = 64
	asxHeaderShadowB = 72
	asxHeaderTokenA  = 80
	asxHeaderTokenB  = 88
	asxHeaderPoll    = 96
	asxMagic         = uint64(0x3256584548435341)
	asxContextBytes  = 128
	asxContextRSP    = 0
	asxContextToken  = 8
	asxContextNormal = 16
	asxContextShadow = 24
	asxCursor        = 0
	asxRound         = 8
	asxScratchFrame  = 16
	asxScratchResume = 24
	asxScratchReturn = 32
	asxRecordBefore  = 1
	asxRecordAfter   = 2
	asxRecordFresh   = 3
	asxRecordRound   = 4
	asxScheduler     = 0
	asxActorA        = 1
	asxActorB        = 2
	asxDirect        = 1
	asxMediated      = 2
	asxMismatch      = 3
	asxUsed          = 4
	asxBadR15        = 5
	asxPoll          = 6
)

const asxHeaderEvidence = 128

var asxRegs = []int{3, tsBP, 12, 13, 14}

func asxContext(id int) uint64 { return asxContexts + uint64(id*asxContextBytes) }

func asxSentinel(id, index int) uint64 {
	return [...]uint64{0x5100000000000000, 0xa100000000000000, 0xb100000000000000}[id] +
		uint64(index+1)
}

type asxEmitterV2 struct{ taskSourceEmitterV3 }

func (e *asxEmitterV2) label(name string) {
	if _, exists := e.labels[name]; exists {
		panic("duplicate fixture label: " + name)
	}
	e.labels[name] = len(e.code)
}

func (e *asxEmitterV2) address(name string) {
	e.emit(0x48, 0x8d, 0x05) // lea rax,[rip+label]
	e.patches = append(e.patches, taskSourcePatchV3{len(e.code), name})
	e.u32(0)
}

func (e *asxEmitterV2) set(address, value uint64) {
	e.imm(tsR11, address)
	e.imm(tsAX, value)
	e.store(tsR11, 0, tsAX)
}

func (e *asxEmitterV2) requireZero(reg int) {
	e.op(7, reg, 0)
	e.branch("fatal", 0x0f, 0x85)
}

func (e *asxEmitterV2) syscall(number uint64) {
	e.imm(tsAX, number)
	e.emit(0x0f, 0x05)
}

func (e *asxEmitterV2) positiveResult() {
	e.op(7, tsAX, 0)
	e.branch("fatal", 0x0f, 0x8e) // jle: error or null address
}

func (e *asxEmitterV2) writeHeader() {
	e.imm(tsDI, 1)
	e.imm(tsSI, asxHeader)
	e.imm(tsDX, asxHeaderBytes)
	e.syscall(1)
	e.op(7, tsAX, asxHeaderBytes)
	e.branch("fatal", 0x0f, 0x85)
}

func (e *asxEmitterV2) exit(code uint64) {
	e.imm(tsDI, code)
	e.syscall(231)
	e.emit(0x0f, 0x0b)
}

// setup runs without CALL before enabling SHSTK. The initial thread stack is the
// scheduler stack. Actor stacks are separate guarded mappings.
func (e *asxEmitterV2) setup(mode int) {
	e.set(asxHeader+asxHeaderMagic, asxMagic)
	e.set(asxHeader+asxHeaderVersion, 2)
	e.set(asxHeader+asxHeaderMode, uint64(mode))
	e.set(asxHeader+asxHeaderRounds, asxRounds)
	e.set(asxControl+asxCursor, asxRecords)
	e.set(asxTLS+32, asxWorker)
	e.set(asxWorker, asxWorker)
	e.set(asxWorker+uint64(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.CurrentActor)), 1)

	// Prevent expected fatal signals from leaving a core file in the checkout.
	e.imm(tsDI, 4) // RLIMIT_CORE
	e.imm(tsSI, asxControl+64)
	e.syscall(160) // setrlimit, two zero u64s in BSS
	e.requireZero(tsAX)
	e.imm(tsDI, 0x1002) // ARCH_SET_FS
	e.imm(tsSI, asxTLS)
	e.syscall(158)
	e.requireZero(tsAX)
	e.imm(15, asxWorker)
	e.imm(tsDI, 0x5001) // ARCH_SHSTK_ENABLE
	e.imm(tsSI, 1)
	e.syscall(158)
	e.requireZero(tsAX)
	e.imm(tsDI, 0x5005) // ARCH_SHSTK_STATUS
	e.imm(tsSI, asxHeader+asxHeaderStatus)
	e.syscall(158)
	e.requireZero(tsAX)
	e.imm(tsR11, asxHeader)
	e.load(tsAX, tsR11, asxHeaderStatus)
	e.op(7, tsAX, 1)
	e.branch("fatal", 0x0f, 0x85)

	for _, id := range []int{asxActorA, asxActorB} {
		e.mapActor(id)
	}
	for index, reg := range asxRegs {
		e.imm(reg, asxSentinel(asxScheduler, index))
	}
}

func (e *asxEmitterV2) mapActor(id int) {
	ctx := asxContext(id)
	normalHeader := asxHeaderNormalA
	shadowHeader := asxHeaderShadowA
	tokenHeader := asxHeaderTokenA
	if id == asxActorB {
		normalHeader = asxHeaderNormalB
		shadowHeader = asxHeaderShadowB
		tokenHeader = asxHeaderTokenB
	}
	// Reserve the guards and normal stack as PROT_NONE, then open only the middle.
	e.imm(tsDI, 0)
	e.imm(tsSI, asxStackBytes+2*asxGuardBytes)
	e.imm(tsDX, 0)
	e.imm(tsR10, 0x22)
	e.imm(tsR8, ^uint64(0))
	e.imm(tsR9, 0)
	e.syscall(9)
	e.positiveResult()
	e.op(0, tsAX, asxGuardBytes)
	e.imm(tsR11, ctx)
	e.store(tsR11, asxContextNormal, tsAX)
	e.imm(tsR11, asxHeader)
	e.store(tsR11, normalHeader, tsAX)
	e.mov(tsDI, tsAX)
	e.imm(tsSI, asxStackBytes)
	e.imm(tsDX, 3)
	e.syscall(10) // mprotect
	e.requireZero(tsAX)

	e.imm(tsDI, 0)
	e.imm(tsSI, asxStackBytes)
	e.imm(tsDX, 1) // SHADOW_STACK_SET_TOKEN
	e.syscall(453)
	e.positiveResult()
	e.imm(tsR11, ctx)
	e.store(tsR11, asxContextShadow, tsAX)
	e.imm(tsR11, asxHeader)
	e.store(tsR11, shadowHeader, tsAX)
	e.op(0, tsAX, asxStackBytes)
	e.mov(tsR8, tsAX) // expected initial SSP
	e.op(5, tsAX, 8)
	e.imm(tsR11, ctx)
	e.store(tsR11, asxContextToken, tsAX)
	e.load(tsR9, tsAX, 0)
	e.op(1, tsR8, 1)
	e.rex(true, tsR8, tsR9)
	e.emit(0x39, byte(0xc0|(tsR8&7)<<3|tsR9&7))
	e.branch("fatal", 0x0f, 0x85)
	e.imm(tsR11, asxHeader)
	e.store(tsR11, tokenHeader, tsR9)
	asxFrameV2(e, id)
}

func asxFrameV2(e *asxEmitterV2, id int) {
	// The switch restores this synthetic frame and JMPs to the trampoline.
	e.imm(tsR11, asxContext(id))
	e.load(tsAX, tsR11, asxContextNormal)
	e.op(0, tsAX, asxStackBytes-48)
	e.store(tsR11, asxContextRSP, tsAX)
	e.mov(tsR11, tsAX)
	for slot, regIndex := range []int{4, 3, 2, 1, 0} {
		e.imm(tsAX, asxSentinel(id, regIndex))
		e.store(tsR11, slot*8, tsAX)
	}
	name := "actorA.trampoline"
	if id == asxActorB {
		name = "actorB.trampoline"
	}
	e.address(name)
	e.store(tsR11, 40, tsAX)
}

// record captures the saved frame before CALL read_ssp can overwrite its return slot.
func (e *asxEmitterV2) record(kind, id, site int) {
	if kind == asxRecordAfter {
		e.imm(tsR10, asxContext(id))
		e.load(tsAX, tsR10, asxContextRSP)
		e.imm(tsR11, asxControl)
		e.store(tsR11, asxScratchFrame, tsAX)
		e.load(tsR8, tsAX, 40)
		e.store(tsR11, asxScratchResume, tsR8)
		e.load(tsR8, tsAX, 48)
		e.store(tsR11, asxScratchReturn, tsR8)
	}
	e.branch(ActorReadSSPSymbolV2, 0xe8)
	e.mov(tsR9, tsAX)
	e.op(0, tsR9, 8) // remove the read-SSP helper's own shadow return
	if kind == asxRecordBefore {
		e.mov(tsAX, tsR9)
		e.op(5, tsAX, 16) // switch CALL, then SAVEPREVSSP's token word
		e.imm(tsR10, asxContext(id))
		e.store(tsR10, asxContextToken, tsAX)
	}
	e.imm(tsR10, asxControl)
	e.load(tsR11, tsR10, asxCursor)
	for index, value := range []uint64{uint64(kind), uint64(id), uint64(site)} {
		e.imm(tsAX, value)
		e.store(tsR11, index*8, tsAX)
	}
	e.store(tsR11, 24, tsSP)
	e.store(tsR11, 32, tsR9)
	for index, reg := range asxRegs {
		e.store(tsR11, (5+index)*8, reg)
	}
	e.store(tsR11, 80, 15)
	if kind == asxRecordAfter {
		fields := []int{asxScratchFrame, asxScratchResume, asxScratchReturn}
		for index, offset := range fields {
			e.load(tsAX, tsR10, offset)
			e.store(tsR11, (11+index)*8, tsAX)
		}
	}
	e.op(0, tsR11, asxRecordBytes)
	e.store(tsR10, asxCursor, tsR11)
	e.imm(tsR8, asxHeader)
	e.load(tsAX, tsR8, asxHeaderCount)
	e.op(0, tsAX, 1)
	e.store(tsR8, asxHeaderCount, tsAX)
}

func asxSiteLabel(site int) string { return fmt.Sprintf("site.%d.after", site) }

func (e *asxEmitterV2) switchContext(from, to, site int) {
	e.record(asxRecordBefore, from, site)
	e.imm(tsDI, asxContext(from)+asxContextRSP)
	e.imm(tsSI, asxContext(to)+asxContextRSP)
	e.imm(tsR11, asxContext(to))
	e.load(tsDX, tsR11, asxContextToken)
	e.branch(ActorContextSwitchSymbolV2, 0xe8)
	e.label(asxSiteLabel(site))
	e.record(asxRecordAfter, from, site)
}

func (e *asxEmitterV2) dumpAndExit() {
	e.imm(tsR10, asxControl)
	e.load(tsDX, tsR10, asxCursor)
	e.imm(tsAX, asxHeader)
	e.rex(true, tsAX, tsDX)
	e.emit(0x29, byte(0xc0|(tsAX&7)<<3|tsDX&7)) // sub rdx,rax
	e.mov(tsR8, tsDX)
	e.op(5, tsR8, asxHeaderBytes)
	// The parent independently checks both record count and exact output length.
	e.imm(tsDI, 1)
	e.imm(tsSI, asxHeader)
	e.syscall(1)
	// r8 contains record bytes, while write returned header+record bytes.
	e.op(0, tsR8, asxHeaderBytes)
	e.rex(true, tsR8, tsAX)
	e.emit(0x39, byte(0xc0|(tsR8&7)<<3|tsAX&7))
	e.branch("fatal", 0x0f, 0x85)
	e.exit(0)
}

type asxImageV2 struct {
	elf                     []byte
	switchResume, switchRet uint64
	switchPivot, switchTrap uint64
	actorATrampolineReturn  uint64
	returnSites             map[int]uint64
}

func (e *asxEmitterV2) mismatchEvidence() {
	e.imm(tsR11, asxContext(asxActorA))
	e.load(tsAX, tsR11, asxContextRSP)
	e.load(tsR8, tsAX, 48) // Actor A's pending normal-stack return
	e.imm(tsR11, asxHeader)
	e.store(tsR11, asxHeaderEvidence, tsR8)
	e.imm(tsR11, asxContext(asxActorB))
	e.load(tsR8, tsR11, asxContextToken)
	e.load(tsR9, tsR8, 0) // Actor B's live restore token
	e.load(tsAX, tsR8, 8) // Actor B's pending shadow-stack return
	e.imm(tsR11, asxHeader)
	e.store(tsR11, asxHeaderEvidence+8, tsAX)
	e.store(tsR11, asxHeaderEvidence+16, tsR8)
	e.store(tsR11, asxHeaderEvidence+24, tsR9)
}

func (e *asxEmitterV2) usedTokenEvidence() {
	e.imm(tsR11, asxContext(asxActorA))
	e.load(tsR8, tsR11, asxContextShadow)
	e.op(0, tsR8, asxStackBytes-8)
	e.load(tsR9, tsR8, 0)
	e.imm(tsR11, asxHeader)
	e.store(tsR11, asxHeaderEvidence, tsR8)
	e.store(tsR11, asxHeaderEvidence+8, tsR9)
}

func asxEmitProgramV2(t *testing.T, mode int) asxImageV2 {
	t.Helper()
	e := &asxEmitterV2{taskSourceEmitterV3: taskSourceEmitterV3{labels: map[string]int{}}}
	e.setup(mode)
	switch mode {
	case asxDirect, asxMediated:
		e.record(asxRecordFresh, asxScheduler, 0)
		e.label("scheduler.loop")
		e.switchContext(asxScheduler, asxActorA, 1)
		e.switchContext(asxScheduler, asxActorB, 3)
		if mode == asxMediated {
			e.switchContext(asxScheduler, asxActorA, 6)
		}
		e.record(asxRecordRound, asxScheduler, 0)
		e.imm(tsR11, asxControl)
		e.load(tsAX, tsR11, asxRound)
		e.op(0, tsAX, 1)
		e.store(tsR11, asxRound, tsAX)
		e.op(7, tsAX, asxRounds)
		e.branch("scheduler.loop", 0x0f, 0x85)
		e.dumpAndExit()
	case asxMismatch:
		e.switchContext(asxScheduler, asxActorA, 1)
		e.switchContext(asxScheduler, asxActorB, 3)
		e.mismatchEvidence()
		e.writeHeader()
		e.imm(tsDI, asxContext(asxScheduler)+asxContextRSP)
		e.imm(tsSI, asxContext(asxActorA)+asxContextRSP)
		e.imm(tsR11, asxContext(asxActorB))
		e.load(tsDX, tsR11, asxContextToken)
		e.branch(ActorContextSwitchSymbolV2, 0xe8)
		e.exit(98)
	case asxUsed:
		e.switchContext(asxScheduler, asxActorA, 1)
		e.exit(98)
	case asxBadR15:
		e.writeHeader()
		e.imm(15, asxWorker+8)
		e.imm(tsDI, asxContext(asxScheduler)+asxContextRSP)
		e.imm(tsSI, asxContext(asxActorA)+asxContextRSP)
		e.imm(tsR11, asxContext(asxActorA))
		e.load(tsDX, tsR11, asxContextToken)
		e.branch(ActorContextSwitchSymbolV2, 0xe8)
		e.exit(98)
	case asxPoll:
		for index, value := range []uint64{0, 1, 0xa5a55a5a, 0xffffffff} {
			e.imm(tsR11, asxWorker)
			e.imm(tsAX, value)
			e.mem(0x89, false, tsAX, tsR11,
				int(unsafe.Offsetof(runtimeabi.WorkerLocalV1{}.HandoffAction)))
			e.imm(tsAX, ^uint64(0))
			e.branch(ActorSafepointSymbolV2, 0xe8)
			e.imm(tsR11, asxHeader)
			e.store(tsR11, asxHeaderPoll+index*8, tsAX)
		}
		e.writeHeader()
		e.exit(0)
	default:
		t.Fatalf("unknown fixture mode %d", mode)
	}

	e.label("actorA.trampoline")
	e.branch("actorA.body", 0xe8)
	e.label("actorA.trampoline.return")
	e.emit(0x0f, 0x0b)
	e.label("actorA.body")
	e.op(5, tsSP, 8) // align the call site; this entry never returns
	if mode == asxUsed {
		e.usedTokenEvidence()
		e.writeHeader()
		e.imm(tsDI, asxContext(asxActorA)+asxContextRSP)
		e.imm(tsSI, asxContext(asxScheduler)+asxContextRSP)
		e.imm(tsR11, asxContext(asxActorA))
		e.load(tsDX, tsR11, asxContextShadow)
		e.op(0, tsDX, asxStackBytes-8) // the consumed initial token slot
		e.branch(ActorContextSwitchSymbolV2, 0xe8)
		e.exit(98)
	} else {
		e.record(asxRecordFresh, asxActorA, 0)
		e.label("actorA.loop")
		e.switchContext(asxActorA, asxScheduler, 2)
		e.switchContext(asxActorA, asxScheduler, 5)
		e.branch("actorA.loop", 0xe9)
	}

	e.label("actorB.trampoline")
	e.branch("actorB.body", 0xe8)
	e.emit(0x0f, 0x0b)
	e.label("actorB.body")
	e.op(5, tsSP, 8)
	e.record(asxRecordFresh, asxActorB, 0)
	e.label("actorB.loop")
	target := asxActorA
	if mode != asxDirect {
		target = asxScheduler
	}
	e.switchContext(asxActorB, target, 4)
	e.branch("actorB.loop", 0xe9)
	e.label("fatal")
	e.exit(99)

	image := asxLinkSwitchV2(t, e)
	image.elf = asxELFV2(t, e.code)
	return image
}

func asxLinkSwitchV2(t *testing.T, e *asxEmitterV2) asxImageV2 {
	t.Helper()
	object, err := BuildActorSwitchV2LinuxX64()
	if err != nil {
		t.Fatal(err)
	}
	if len(object.Relocs) != 0 || len(object.Data) != 0 || len(object.RData) != 0 {
		t.Fatal("fixture requires a relocation-free switch TOBJ")
	}
	start := len(e.code)
	for _, symbol := range object.Symbols {
		e.labels[symbol.Name] = start + int(symbol.Offset)
	}
	e.code = append(e.code, object.Code...)
	contextStart := e.labels[ActorContextSwitchSymbolV2]
	contextEnd := e.labels[ActorSafepointSymbolV2]
	context := e.code[contextStart:contextEnd]
	pivot := bytes.Index(context, actorShadowPivotV2)
	jump := bytes.Index(context, []byte{0xff, 0xe0})
	if pivot < 0 || jump < 0 || jump+2+len(actorTLSR15CheckV2)+9 > len(context) {
		t.Fatal("switch pivot or resume tail missing")
	}
	resume := jump + 2
	ret := resume + len(actorTLSR15CheckV2) + 6
	if context[ret] != 0xc3 || !bytes.Equal(context[ret+1:ret+3], []byte{0x0f, 0x0b}) {
		t.Fatal("switch resume RET/UD2 tail changed")
	}
	for _, patch := range e.patches {
		target, ok := e.labels[patch.label]
		if !ok {
			t.Fatalf("fixture label %q missing", patch.label)
		}
		delta := int64(target) - int64(patch.at+4)
		if delta < -1<<31 || delta > 1<<31-1 {
			t.Fatalf("fixture branch %q out of range", patch.label)
		}
		binary.LittleEndian.PutUint32(e.code[patch.at:], uint32(int32(delta)))
	}
	image := asxImageV2{
		switchResume:           asxCodeBase + uint64(contextStart+resume),
		switchRet:              asxCodeBase + uint64(contextStart+ret),
		switchPivot:            asxCodeBase + uint64(contextStart+pivot),
		switchTrap:             asxCodeBase + uint64(contextStart+ret+1),
		actorATrampolineReturn: asxCodeBase + uint64(e.labels["actorA.trampoline.return"]),
		returnSites:            map[int]uint64{},
	}
	for site := 1; site <= 6; site++ {
		if offset, ok := e.labels[asxSiteLabel(site)]; ok {
			image.returnSites[site] = asxCodeBase + uint64(offset)
		}
	}
	return image
}

func asxELFV2(t *testing.T, code []byte) []byte {
	t.Helper()
	codeEnd := 4096 + len(code)
	dataOffset := (codeEnd + 4095) &^ 4095
	image := make([]byte, dataOffset+asxDataSize)
	copy(image[4096:], code)
	copy(image, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	binary.LittleEndian.PutUint16(image[16:], 2)
	binary.LittleEndian.PutUint16(image[18:], 62)
	binary.LittleEndian.PutUint32(image[20:], 1)
	binary.LittleEndian.PutUint64(image[24:], asxCodeBase)
	binary.LittleEndian.PutUint64(image[32:], 64)
	binary.LittleEndian.PutUint16(image[52:], 64)
	binary.LittleEndian.PutUint16(image[54:], 56)
	binary.LittleEndian.PutUint16(image[56:], 2)
	for index, segment := range []struct {
		flags                   uint32
		offset, address, length uint64
	}{{5, 0, 0x400000, uint64(codeEnd)}, {6, uint64(dataOffset), asxDataBase, asxDataSize}} {
		ph := image[64+56*index:]
		binary.LittleEndian.PutUint32(ph, 1)
		binary.LittleEndian.PutUint32(ph[4:], segment.flags)
		binary.LittleEndian.PutUint64(ph[8:], segment.offset)
		binary.LittleEndian.PutUint64(ph[16:], segment.address)
		binary.LittleEndian.PutUint64(ph[24:], segment.address)
		binary.LittleEndian.PutUint64(ph[32:], segment.length)
		binary.LittleEndian.PutUint64(ph[40:], segment.length)
		binary.LittleEndian.PutUint64(ph[48:], 4096)
	}
	return image
}
