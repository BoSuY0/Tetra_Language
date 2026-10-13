package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func emitDomainActorRow(
	e *x64.Emitter, class domainOwnerClass, locals domainOwnerLocals, failAt int,
) {
	task := class.ownerKind == runtimeabi.MemoryDomainOwnerTaskV2
	var invalid []int
	e.MovRdiFromRbpDisp(locals.row)
	e.MovRaxFromRdiDisp(0)
	emitDomainMovRdxFromRbp(e, locals.ownerGeneration)
	e.Emit(0x48, 0x39, 0xd0)
	generation := e.JzRel32()
	if locals.closing {
		emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
	} else {
		patchMemoryRuntimeJump(e, e.JmpRel32(), failAt)
	}
	patchMemoryRuntimeJump(e, generation, len(e.Buf))
	e.MovRaxFromRdiDisp(280)
	kind := int32(0)
	if task {
		kind = 1
	}
	e.CmpRaxImm32(kind)
	if locals.closing {
		variant := e.JzRel32()
		emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
		patchMemoryRuntimeJump(e, variant, len(e.Buf))
		for _, pair := range []struct{ offset, local int32 }{
			{464, locals.domain}, {472, locals.authority},
		} {
			e.MovRaxFromRdiDisp(pair.offset)
			emitDomainMovRdxFromRbp(e, pair.local)
			e.Emit(0x48, 0x39, 0xd0)
			matched := e.JzRel32()
			emitDomainFatal(e, runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode)
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
	} else {
		invalid = append(invalid, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(8)
	e.MovMem64RbpDispRax(domainActorLifecycle)
	e.ShrRaxImm8(16)
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.MovRaxFromRdiDisp(domainActorUnionOffset)
	e.MovMem64RbpDispRax(domainActorUnionControl)
	e.ShrRaxImm8(8)
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.MovRaxFromRdiDisp(domainActorUnionOffset + 8)
	emitDomainMovRdxFromRbp(e, locals.ownerGeneration)
	e.Emit(0x48, 0x39, 0xd0)
	invalid = append(invalid, e.JnzRel32())
	if !task {
		emitDomainActorRequireZero(e, domainActorUnionOffset+224, 32, &invalid)
	}
	e.MovRaxFromRbpDisp(domainActorLifecycle)
	e.Emit(0x25, 0xff, 0xff, 0x00, 0x00) // exact low lifecycle word
	e.CmpEaxImm32(1)                     // INITIALIZING with no flags or worker
	initializing := e.JzRel32()
	if !locals.closing {
		invalid = append(invalid, e.JmpRel32())
	} else {
		emitDomainActorTerminalPhase(e, task, &invalid)
		emitDomainActorRequireUnionState(e, []int32{14}, &invalid)
		emitDomainActorAllocationZero(e, task, &invalid)
		emitDomainActorRequireZero(e, 40, 8, &invalid) // typed state/result root
		if !task {
			emitDomainActorRequireZero(e, 16, 8, &invalid)  // frame root
			emitDomainActorRequireZero(e, 48, 48, &invalid) // state digest and mailboxes
		}
		e.MovRaxFromRdiDisp(200) // route 0, ActorSlot index plus one
		emitDomainMovRdxFromRbp(e, locals.ownerHandle)
		e.ShlRdxImm8(32)
		e.Emit(0x48, 0x39, 0xd0)
		invalid = append(invalid, e.JnzRel32())
		emitDomainActorPublishedUnion(e, task, locals, &invalid)
	}
	terminalDone := e.JmpRel32()
	patchMemoryRuntimeJump(e, initializing, len(e.Buf))
	if locals.closing {
		// Private construction may have cleared allocation records without
		// republishing a digest. It still owns the same INITIALIZING slot.
		states := []int32{1, 2, 3, 4, 12}
		if task {
			states = []int32{6, 7}
		}
		emitDomainActorRequireUnionState(e, states, &invalid)
		emitDomainActorAllocationZero(e, task, &invalid)
	} else {
		reserved, allocated := int32(1), int32(2)
		if task {
			reserved, allocated = 6, 7
		}
		emitDomainActorRequireUnionState(e, []int32{reserved, allocated}, &invalid)
		e.CmpEaxImm32(reserved)
		published := e.JnzRel32()
		emitDomainActorAllocationZero(e, task, &invalid)
		privateDone := e.JmpRel32()
		patchMemoryRuntimeJump(e, published, len(e.Buf))
		emitDomainActorPublishedUnion(e, task, locals, &invalid)
		patchMemoryRuntimeJump(e, privateDone, len(e.Buf))
	}
	patchMemoryRuntimeJump(e, terminalDone, len(e.Buf))
	// Do not use a snapshot across a lifecycle or ownership-epoch transition.
	e.MovRdiFromRbpDisp(locals.row)
	for _, field := range []struct{ offset, local int32 }{
		{0, locals.ownerGeneration}, {8, domainActorLifecycle},
		{domainActorUnionOffset, domainActorUnionControl},
	} {
		e.MovRaxFromRdiDisp(field.offset)
		emitDomainMovRdxFromRbp(e, field.local)
		e.Emit(0x48, 0x39, 0xd0)
		invalid = append(invalid, e.JnzRel32())
	}
	e.MovRaxFromRdiDisp(280)
	e.CmpRaxImm32(kind)
	invalid = append(invalid, e.JnzRel32())
	for _, at := range invalid {
		patchMemoryRuntimeJump(e, at, failAt)
	}
}

func emitDomainActorTerminalPhase(e *x64.Emitter, task bool, invalid *[]int) {
	if task {
		e.CmpEaxImm32(8) // CLOSED, no flags or worker
		*invalid = append(*invalid, e.JnzRel32())
		e.MovRaxFromRdiDisp(360)
		e.MovRdxRax()
		e.ShrRaxImm8(8)
		e.TestRaxRax()
		*invalid = append(*invalid, e.JzRel32())
		e.MovRaxRdx()
		e.Emit(0x25, 0xc7, 0x00, 0x00, 0x00) // result plus reserved bits
		e.CmpEaxImm32(4)                     // CONSUMED; wait state has its own owner
		*invalid = append(*invalid, e.JnzRel32())
		return
	}
	e.MovRdxRax()
	e.Emit(0x25, 0xff, 0x01, 0x00, 0x00)
	e.CmpEaxImm32(0x1c7) // CLEANUP_RUNNING, CANCEL, TERMINAL, CLEANUP_STARTED
	*invalid = append(*invalid, e.JnzRel32())
	e.MovRaxRdx()
	e.ShrRaxImm8(9)
	e.SubEaxImm32(1)
	e.CmpEaxImm32(63) // physical worker 1..64
	*invalid = append(*invalid, e.JaRel32())
}

func emitDomainActorRequireUnionState(e *x64.Emitter, states []int32, invalid *[]int) {
	e.MovRaxFromRbpDisp(domainActorUnionControl)
	e.Emit(0x25, 0xff, 0x00, 0x00, 0x00)
	var matched []int
	for _, state := range states {
		e.CmpEaxImm32(state)
		matched = append(matched, e.JzRel32())
	}
	*invalid = append(*invalid, e.JmpRel32())
	for _, at := range matched {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
}

func emitDomainActorAllocationZero(e *x64.Emitter, task bool, invalid *[]int) {
	offset, count := int32(56), int32(40)
	if task {
		offset, count = 48, 80
	}
	emitDomainActorRequireZero(e, domainActorUnionOffset+offset, count, invalid)
}

func emitDomainActorRequireZero(e *x64.Emitter, offset, count int32, invalid *[]int) {
	for n := int32(0); n < count; n += 8 {
		emitDomainCmpQwordZeroAtRdi(e, offset+n)
		*invalid = append(*invalid, e.JnzRel32())
	}
}

func emitDomainActorPublishedUnion(
	e *x64.Emitter, task bool, locals domainOwnerLocals, invalid *[]int,
) {
	e.MovRaxFromRdiDisp(domainActorUnionOffset + 16)
	emitDomainMovRdxFromRbp(e, locals.ownerHandle)
	e.Emit(0x48, 0x39, 0xd0) // local ActorRef / TaskHandle, route zero
	*invalid = append(*invalid, e.JnzRel32())
	e.MovRaxFromRdiDisp(domainActorUnionOffset + 24)
	emitDomainMovRdxFromRbp(e, locals.ownerGeneration)
	e.Emit(0x48, 0x39, 0xd0)
	*invalid = append(*invalid, e.JnzRel32())
	separator := "tetra.actor.actor-owned-region.v1\x00"
	digestOffset := int32(192)
	if task {
		separator, digestOffset = "tetra.actor.task-owned-region.v1\x00", 224
	}
	prefix := append([]byte(separator), make([]byte, 7)...)
	for n := 0; n < len(separator); n += 8 {
		e.MovRaxImm64(binary.LittleEndian.Uint64(prefix[n:]))
		e.MovMem64RbpDispRax(domainActorDigestInput + int32(n))
	}
	for n := int32(0); n < 256; n += 8 {
		if n == 0 || (n >= digestOffset && n < digestOffset+32) {
			e.XorEaxEax()
		} else {
			e.MovRaxFromRdiDisp(domainActorUnionOffset + n)
		}
		e.MovMem64RbpDispRax(domainActorDigestInput + int32(len(separator)) + n)
	}
	e.Emit(0x48, 0x8d, 0xbd) // lea rdi, [rbp+digest input]
	emitWorkerUint32(e, domainActorDigestInput)
	e.MovEsiImm32(uint32(len(separator) + 256))
	e.Emit(0x48, 0x8d, 0x95) // lea rdx, [rbp+digest output]
	emitWorkerUint32(e, domainActorDigest)
	at := e.CallRel32()
	*locals.relocs = append(*locals.relocs, tobj.Reloc{
		Kind: tobj.RelocCallRel32, At: uint32(at), Name: linuxX64MemorySha256Symbol,
	})
	e.MovRdiFromRbpDisp(locals.row)
	for n := int32(0); n < 32; n += 8 {
		e.MovRaxFromRdiDisp(domainActorUnionOffset + digestOffset + n)
		emitDomainMovRdxFromRbp(e, domainActorDigest+n)
		e.Emit(0x48, 0x39, 0xd0)
		*invalid = append(*invalid, e.JnzRel32())
	}
}
