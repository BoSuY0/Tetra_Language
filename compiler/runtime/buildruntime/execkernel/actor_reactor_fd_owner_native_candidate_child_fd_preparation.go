package execkernel

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/buildruntime/trustedunits"
	"tetra_language/compiler/runtime/runtimeabi"
)

// The sole genuine child creates exactly these two sources, then owns every
// class check, private admission, native identity hash and internal READ ADD.
// It reads only Kernel-owned Data/BSS and entry-owned WorkerShadow precommit.
func (c *actorReactorNativeCodeV3) childFDPreparation() {
	c.mark("child_fd_create")
	c.coldTables()
	c.constant(72, ^uint64(0))
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 3, 80)
	c.constant(84, uint64(actorReactorInternalReadMaskV3)<<32|0x80800)
	c.e.Emit(0x4c, 0x89, 0xe8)
	c.store(96)
	c.e.Emit(0x4c, 0x89, 0xf0)
	c.store(104)
	c.sites.OwnerControlAdmitCallAt = c.ownerCall(actorReactorOwnerControlAdmitV3,
		"__tetra_actor_reactor_deadline_owner_control_admit_return_candidate_v3", "child_fd_failed")
	c.e.TestRaxRax()
	c.different("child_fd_failed")
	c.ownerSource()
	c.load(0, 5, 120)
	c.expect(1, "fatal")
	c.store(actorReactorControlSequenceV3)
	c.e.MovEdiImm32(0)
	c.e.MovEsiImm32(0x80800)
	c.sites.EventFDCreateSyscallAt = c.rawSyscall(ActorReactorEventFDCreateSyscallSymbolV3, 290)
	c.store(actorReactorControlRawResultV3)
	c.e.TestRaxRax()
	c.branch("child_fd_failed", c.e.JlRel32())
	c.put32(0, 3, 72)
	c.e.MovRdxImm64(uint64(^uint32(0) >> 1))
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JaRel32())
	c.sites.OwnerTimerAdmitCallAt = c.ownerCall(actorReactorOwnerTimerAdmitV3,
		"__tetra_actor_reactor_deadline_owner_timer_admit_return_candidate_v3", "child_fd_failed")
	c.e.TestRaxRax()
	c.different("child_fd_failed")
	c.ownerSource()
	c.load(0, 5, 120)
	c.expect(2, "fatal")
	c.store(actorReactorTimerSequenceV3)
	c.e.MovEdiImm32(1)
	c.e.MovEsiImm32(0x80800)
	c.sites.TimerFDCreateSyscallAt = c.rawSyscall(ActorReactorTimerFDCreateSyscallSymbolV3, 283)
	c.store(actorReactorTimerRawResultV3)
	c.e.TestRaxRax()
	c.branch("child_fd_failed", c.e.JlRel32())
	c.put32(0, 3, 76)
	c.e.MovRdxImm64(uint64(^uint32(0) >> 1))
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JaRel32())
	for slot := int32(0); slot < 2; slot++ {
		c.load32(7, 3, 72+slot*4)
		c.e.MovEsiImm32(1) // F_GETFD
		c.rawSyscall("", 72)
		c.store(actorReactorFDFlagsProofV3 + slot*16)
		c.expect(1, "child_fd_failed")
		c.load32(7, 3, 72+slot*4)
		c.e.MovEsiImm32(3) // F_GETFL
		c.rawSyscall("", 72)
		c.store(actorReactorFDFlagsProofV3 + slot*16 + 8)
		c.e.TestRaxRax()
		c.branch("child_fd_failed", c.e.JlRel32())
		c.e.Emit(0x48, 0x25, 0, 8, 0, 0)
		c.expect(0x800, "child_fd_failed")
	}
	// Exact generated type origin plus actual class-specific cold behavior.
	// An eventfd born with count0 must return -EAGAIN for an eight-byte read.
	c.load32(7, 3, 72)
	c.address(6, 3, actorReactorChildWakeScratchV3)
	c.e.MovEdxImm32(8)
	c.rawSyscall("", 0)
	c.store(actorReactorFDFlagsProofV3 + 32)
	c.expect(^uint64(10), "child_fd_failed")
	c.load32(7, 3, 76)
	c.address(6, 3, actorReactorTimerScratchV3)
	c.rawSyscall("", 287)
	c.store(actorReactorFDFlagsProofV3 + 40)
	c.expect(0, "child_fd_failed")
	c.zeroWords(3, actorReactorTimerScratchV3, 4, "child_fd_failed")
	c.requirePrivateOwnerOpen("child_fd_failed")
	c.e.MovEdiImm32(0x80000) // EPOLL_CLOEXEC only; epoll has no O_NONBLOCK flag
	c.sites.EpollCreateSyscallAt = c.rawSyscall(
		"__tetra_actor_reactor_epoll_create1_syscall_candidate_v3",
		291,
	)
	c.store(actorReactorEpollRawResultV3)
	c.e.TestRaxRax()
	c.branch("child_fd_failed", c.e.JlRel32())
	c.e.MovRdxImm64(0x7fffffff)
	c.e.CmpRaxRdx()
	c.branch("fatal", c.e.JaRel32())
	c.put32(0, 3, 80)
	for slot := 0; slot < 2; slot++ {
		c.preparePrivateSlot(slot)
		c.hashIdentity(slot, true, fmt.Sprintf("create_slot_%d", slot), "child_fd_failed")
		c.e.MovEaxImm32(actorReactorInternalReadMaskV3)
		c.put32(0, 3, actorReactorEpollEventV3)
		c.constant(actorReactorEpollEventV3+4, uint64(0x100000001)+uint64(slot))
		c.load32(7, 3, 80)
		c.e.MovEsiImm32(1)
		c.load32(2, 3, 72+int32(slot*4))
		c.address(10, 3, actorReactorEpollEventV3)
		name := "__tetra_actor_reactor_control_epoll_add_syscall_candidate_v3"
		if slot == 1 {
			name = "__tetra_actor_reactor_timer_epoll_add_syscall_candidate_v3"
		}
		at := c.rawSyscall(name, 233)
		c.store(actorReactorControlAddResultV3 + int32(slot*8))
		c.expect(0, "child_fd_failed")
		if slot == 0 {
			c.sites.ControlEpollAddSyscallAt = at
		} else {
			c.sites.TimerEpollAddSyscallAt = at
		}
		c.e.MovEaxImm32(actorReactorInternalReadMaskV3)
		c.put32(0, 14, int32(slot*64+20))
		c.put32(0, 14, int32(slot*64+40))
		c.cas(14, int32(slot*64), 0x100000002, 0x100000012, "fatal")
		_, publicationAt, publicationCASAt := c.cas(13, int32(slot*64), 0x100000001, 0x100000002, "fatal")
		if slot == 0 {
			c.sites.ControlCapabilityOpenPublicationImmediateAt = publicationAt
			c.sites.ControlCapabilityOpenPublicationCASAt = publicationCASAt
		} else {
			c.sites.TimerCapabilityOpenPublicationImmediateAt = publicationAt
			c.sites.TimerCapabilityOpenPublicationCASAt = publicationCASAt
		}
		c.consumePrivateAdmission(slot)
		c.constant(40+int32(slot*16), uint64(0x100000001)+uint64(slot))
		c.constant(48+int32(slot*16), uint64(0x100000001)+uint64(slot))
	}
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("child_fd_failed")
	c.publish(0, 1, 2)
	c.address(7, 3, 0)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.jump("child_cold_idle")
	c.mark("child_fd_failed")
	// Linux close results are never retried. These unpublished raw sources
	// do not issue a complete table-drain, owner-retirement or join certificate.
	// Any partially installed private metadata remains retained and unusable.
	for slot := int32(0); slot < 3; slot++ {
		name := fmt.Sprintf("child_raw_close_skip_%d", slot)
		c.load32(0, 3, 72+slot*4)
		c.expect(^uint64(0)>>32, name+"_present")
		c.jump(name)
		c.mark(name + "_present")
		c.e.MovRdiRax()
		c.rawSyscall("", 3)
		c.store(1936 + slot*8)
		c.expect(0, "fatal")
		c.e.MovEaxImm32(^uint32(0))
		c.put32(0, 3, 72+slot*4)
		c.mark(name)
	}
	c.constant(actorReactorMissingFDStatusV3, uint64(runtimeabi.ExecStatusBusyV1))
	c.publish(actorReactorChildExitV3, 0, 2)
	c.address(7, 3, 0)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.MovEdiImm32(0)
	c.rawSyscall("", 60)
	c.e.Emit(0x0f, 0x0b)
}

func (c *actorReactorNativeCodeV3) requireOpenSlots(bad string) {
	for slot := 0; slot < 2; slot++ {
		offset := int32(slot * 64)
		class, access, flag := uint64(8), uint64(3), uint64(1)
		if slot == 1 {
			class, access, flag = 6, 1, 2
		}
		c.load(0, 13, offset)
		c.expect(0x100000002, bad)
		c.load32(0, 13, offset+12)
		c.expect(class, bad)
		c.load(0, 13, offset+16)
		c.expect(flag<<32|access, bad)
		c.load(0, 13, offset+24)
		c.expect(actorReactorPrivateOwnerTokenV3, bad)
		c.ownWord(actorReactorControlRawResultV3 + int32(slot*8))
		c.e.TestRaxRax()
		c.branch(bad, c.e.JlRel32())
		c.e.MovRdxImm64(0x7fffffff)
		c.e.CmpRaxRdx()
		c.branch(bad, c.e.JaRel32())
		c.e.MovRsiRax()
		c.load32(0, 3, 72+int32(slot*4))
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
		c.load32(0, 13, offset+8)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
		c.load32(0, 14, offset+16)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
		c.load(0, 14, offset)
		c.expect(0x100000012, bad)
		c.load(0, 14, offset+8)
		c.expect(0x100000001+uint64(slot), bad)
		c.load32(0, 14, offset+20)
		c.expect(uint64(actorReactorInternalReadMaskV3), bad)
		c.zeroWords(14, offset+24, 2, bad)
		c.load(0, 14, offset+40)
		c.expect(uint64(actorReactorInternalReadMaskV3), bad)
		c.load(0, 14, offset+48)
		c.expect(0x100000001+uint64(slot), bad)
		c.load(0, 14, offset+56)
		c.expect(0, bad)
		c.ownWord(40 + int32(slot*16))
		c.expect(0x100000001+uint64(slot), bad)
		c.ownWord(48 + int32(slot*16))
		c.expect(0x100000001+uint64(slot), bad)
		c.ownWord(actorReactorFDFlagsProofV3 + int32(slot*16))
		c.expect(1, bad)
		c.ownWord(actorReactorFDFlagsProofV3 + int32(slot*16+8))
		c.e.TestRaxRax()
		c.branch(bad, c.e.JlRel32())
		c.e.Emit(0x48, 0x25, 0, 8, 0, 0)
		c.expect(0x800, bad)
		c.ownWord(actorReactorControlAddResultV3 + int32(slot*8))
		c.expect(0, bad)
	}
	c.ownWord(actorReactorFDFlagsProofV3 + 32)
	c.expect(^uint64(10), bad)
	c.ownWord(actorReactorFDFlagsProofV3 + 40)
	c.expect(0, bad)
	c.zeroWords(3, actorReactorTimerScratchV3, 4, bad)
	c.ownWord(actorReactorEpollRawResultV3)
	c.e.TestRaxRax()
	c.branch(bad, c.e.JlRel32())
	c.e.MovRdxImm64(0x7fffffff)
	c.e.CmpRaxRdx()
	c.branch(bad, c.e.JaRel32())
	c.e.MovRsiRax()
	c.load32(0, 3, 80)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different(bad)
}

// Every unused capacity row remains exact FREE1. The two consumed admission
// rows are FREE2. This is slot/resource conservation, not a dynamic credit.
func (c *actorReactorNativeCodeV3) requireUnusedTables(bad, prefix string) {
	for kind := 0; kind < 2; kind++ {
		base, rawOffset := 13, int32(8)
		if kind == 1 {
			base, rawOffset = 14, 16
		}
		c.address(7, base, 128)
		c.e.MovEcxImm32(65534)
		loop := fmt.Sprintf("%s_unused_%d", prefix, kind)
		c.mark(loop)
		c.load(0, 7, 0)
		c.expect(0x100000000, bad)
		for offset := int32(8); offset < 64; offset += 8 {
			c.load(0, 7, offset)
			if offset == rawOffset {
				c.expect(uint64(^uint32(0)), bad)
			} else {
				c.expect(0, bad)
			}
		}
		c.e.Emit(0x48, 0x83, 0xc7, 64, 0x48, 0xff, 0xc9)
		c.different(loop)
	}
	c.address(7, 13, actorReactorAdmissionOffsetV3)
	c.e.MovEcxImm32(256)
	c.e.Emit(0x45, 0x31, 0xc0)
	c.mark(prefix + "_admission_census")
	c.load(0, 7, 0)
	c.e.Emit(0x41, 0x83, 0xf8, 2)
	c.branch(prefix+"_admission_unchanged", c.e.JaeRel32())
	c.expect(0x200000000, bad)
	c.jump(prefix + "_admission_control_ok")
	c.mark(prefix + "_admission_unchanged")
	c.expect(0x100000000, bad)
	c.mark(prefix + "_admission_control_ok")
	for offset := int32(8); offset < 128; offset += 8 {
		c.load(0, 7, offset)
		if offset == 48 {
			c.expect(uint64(^uint32(0)), bad)
		} else {
			c.expect(0, bad)
		}
	}
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x41, 0xff, 0xc0, 0x48, 0xff, 0xc9)
	c.different(prefix + "_admission_census")
	c.address(7, 13, actorReactorImportOffsetV3)
	c.e.MovEcxImm32(16)
	c.mark(prefix + "_import_census")
	c.load(0, 7, 0)
	c.expect(0x100000000, bad)
	c.zeroWords(7, 8, 15, bad)
	// zeroWords consumes RCX, so the fixed sixteen import rows are unrolled.
	for slot := 1; slot < 16; slot++ {
		c.load(0, 13, actorReactorImportOffsetV3+int32(slot*128))
		c.expect(0x100000000, bad)
		c.zeroWords(13, actorReactorImportOffsetV3+int32(slot*128+8), 15, bad)
	}
	c.zeroWords(13, ActorReactorFDLogicalBytesV3, ActorReactorFDZeroTailBytesV3/8, bad)
}

func (c *actorReactorNativeCodeV3) fdInterfaces() {
	c.function(ActorReactorFDOwnedVerifySymbolV3, 1)
	c.mark("verify_owned_internal")
	c.begin()
	c.requireNativeRange("verify_owned_refused", "verify_owned")
	c.ownWord(0)
	c.expect(1, "verify_owned_not_claiming")
	c.jump("verify_owned_phase_ok")
	c.mark("verify_owned_not_claiming")
	c.ownWord(0)
	c.expect(2, "verify_owned_bound")
	c.jump("verify_owned_phase_ok")
	c.mark("verify_owned_bound")
	c.ownWord(0)
	c.expect(4, "verify_owned_refused")
	c.mark("verify_owned_phase_ok")
	c.requireOpenSlots("verify_owned_refused")
	c.requireUnusedTables("verify_owned_refused", "verify_owned")
	c.requirePrivateOwnerOpen("verify_owned_refused")
	c.hashIdentity(0, false, "verify_control", "verify_owned_refused")
	c.hashIdentity(1, false, "verify_timer", "verify_owned_refused")
	c.localCall("owner_verify_shared")
	c.e.TestRaxRax()
	c.different("verify_owned_refused")
	c.e.XorEaxEax()
	c.end()
	c.mark("verify_owned_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	for slot, name := range []string{
		ActorReactorFDCapabilityTableGetSymbolV3,
		ActorReactorFDRegistrationTableGetSymbolV3,
	} {
		prefix := fmt.Sprintf("table_get_%d", slot)
		c.function(name, 1)
		c.begin()
		c.requireNativeRange(prefix+"_refused", prefix)
		c.ownWord(0)
		c.expect(6, prefix+"_live_census")
		c.requireDrainRecord(prefix + "_refused")
		c.requireClosedTables(prefix + "_refused")
		c.jump(prefix + "_return_range")
		c.mark(prefix + "_live_census")
		c.requireOpenSlots(prefix + "_refused")
		c.requireUnusedTables(prefix+"_refused", prefix)
		c.mark(prefix + "_return_range")
		if slot == 0 {
			c.e.Emit(0x4c, 0x89, 0xe8)
		} else {
			c.e.Emit(0x4c, 0x89, 0xf0)
		}
		c.end()
		c.mark(prefix + "_refused")
		c.e.XorEaxEax()
		c.end()
	}
	c.function(ActorReactorFDOwnerSourceGetSymbolV3, 1)
	c.begin()
	c.ownWord(0)
	c.expect(2, "fd_source_get_bound")
	c.jump("fd_source_get_live")
	c.mark("fd_source_get_bound")
	c.ownWord(0)
	c.expect(4, "fd_source_get_closed")
	c.mark("fd_source_get_live")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("fd_source_get_refused")
	c.jump("fd_source_get_return")
	c.mark("fd_source_get_closed")
	c.ownWord(0)
	c.expect(6, "fd_source_get_refused")
	c.requireNativeRange("fd_source_get_refused", "fd_source_get")
	c.requireDrainRecord("fd_source_get_refused")
	c.requireClosedTables("fd_source_get_refused")
	c.mark("fd_source_get_return")
	c.e.Emit(0x48, 0x89, 0xd8)
	c.end()
	c.mark("fd_source_get_refused")
	c.e.XorEaxEax()
	c.end()
	c.sharedOwnerCall("owner_verify_shared", actorReactorOwnerVerifyV3,
		"__tetra_actor_reactor_deadline_owner_verify_return_candidate_v3", &c.sites.OwnerVerifyCallAt)
}

func (c *actorReactorNativeCodeV3) continuationGate(entry, bad string) int {
	c.e.MovRdxImm64(0)
	at := len(c.e.Buf) - 8
	c.e.Emit(0x48, 0x85, 0xd2)
	c.zero(bad)
	c.load(0, 4, 0)
	c.e.CmpRaxRdx()
	c.different(bad)
	c.e.Emit(0x80, 0x78, 0xfb, 0xe8)
	c.different(bad)
	c.load(1, 4, 0)
	c.e.Emit(0x48, 0x63, 0x41, 0xfc, 0x48, 0x01, 0xc8)
	c.lea([]byte{0x48, 0x8d, 0x15}, tobj.RelocFuncAddrDisp32, entry, 0)
	c.e.CmpRaxRdx()
	c.different(bad)
	return at
}

// Only retained main reaches this separately bound post-COMMIT handoff. The
// child prefix/FD preparation has no edge to this Code or to any child source.
// The Memory receiver independently authenticates all six protected tuples
// and actual RUNNING clone before recording its one-way readerBound bit.
func (c *actorReactorNativeCodeV3) bindChildren() {
	c.function(ActorReactorFDOwnerBindChildrenSymbolV3, 1)
	c.sites.BindChildrenContinuationImmediateAt = c.continuationGate(
		ActorReactorFDOwnerBindChildrenSymbolV3,
		"bind_pre_refused",
	)
	c.begin()
	c.sites.BindCaptureStateImmediateAt = c.requireCaptured("bind_refused", false, 96)
	c.requireIssuer("bind_refused")
	c.ownWord(0)
	c.expect(2, "bind_refused")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("bind_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "bind_refused")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "bind_refused")
	for child := 0; child < 6; child++ {
		name := fmt.Sprintf("__rtm_actor_child_source_%02d_v3", child+1)
		c.lea([]byte{0x48, 0x8d, 0x35}, tobj.RelocDataDisp32, name, 0)
		c.load(0, 6, 64)
		c.expect(3, "bind_refused")
		c.load(0, 6, 72)
		c.e.MovRdxRax()
		c.ownWord(152)
		c.e.CmpRaxRdx()
		c.different("bind_refused")
		c.address(7, 3, actorReactorChildCopiesOffsetV3+int32(child*128))
		c.e.MovEcxImm32(16)
		c.e.Emit(0xf3, 0x48, 0xa5)
	}
	c.ownWord(152)
	c.store(actorReactorReaderOffsetV3 + 8)
	c.e.Emit(0x4c, 0x89, 0xe0)
	c.store(actorReactorReaderOffsetV3 + 16)
	c.captureWord(56)
	c.store(actorReactorReaderOffsetV3 + 24)
	c.address(0, 3, actorReactorChildCopiesOffsetV3)
	c.store(actorReactorReaderOffsetV3 + 32)
	c.constant(actorReactorReaderOffsetV3+40, 768)
	c.publish(actorReactorReaderOffsetV3, 0, 1)
	c.sites.BindChildrenCallAt = c.memoryCall(actorReactorStackBindV3,
		"__tetra_actor_reactor_stack_bind_children_return_v3", "bind_refused")
	c.store(actorReactorReaderOffsetV3 + 48)
	c.e.TestRaxRax()
	c.different("bind_refused")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorReaderOffsetV3, 1, 2)
	c.publish(0, 2, 4)
	// A distinct private value2 closes the lost-wake window of cold park.
	// Value1 is reserved for startup drain. This is not a public FD control.
	c.publish(actorReactorDrainRequestV3, 0, 2)
	c.address(7, 3, actorReactorDrainRequestV3)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.XorEaxEax()
	c.end()
	c.mark("bind_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("bind_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

func (c *actorReactorNativeCodeV3) requireClosedTables(bad string) {
	prefix := fmt.Sprintf("closed_census_%d", len(c.labels))
	c.requireOwnedImage(bad)
	for kind := 0; kind < 2; kind++ {
		base, rawOffset := 13, int32(8)
		if kind == 1 {
			base, rawOffset = 14, 16
		}
		c.address(7, base, 0)
		c.e.MovEcxImm32(65536)
		c.e.Emit(0x45, 0x31, 0xc0)
		loop, unchanged, checked := fmt.Sprintf("%s_table_%d_loop", prefix, kind),
			fmt.Sprintf(
				"%s_table_%d_unchanged",
				prefix,
				kind,
			), fmt.Sprintf("%s_table_%d_checked", prefix, kind)
		c.mark(loop)
		c.load(0, 7, 0)
		c.e.Emit(0x41, 0x83, 0xf8, 2)
		c.branch(unchanged, c.e.JaeRel32())
		c.expect(uint64(2)<<32, bad)
		c.jump(checked)
		c.mark(unchanged)
		c.expect(uint64(1)<<32, bad)
		c.mark(checked)
		for offset := int32(8); offset < 64; offset += 8 {
			c.load(0, 7, offset)
			if offset == rawOffset {
				c.expect(uint64(^uint32(0)), bad)
			} else {
				c.expect(0, bad)
			}
		}
		c.e.Emit(0x48, 0x83, 0xc7, 64, 0x41, 0xff, 0xc0, 0x48, 0xff, 0xc9)
		c.different(loop)
	}
	c.address(7, 13, actorReactorAdmissionOffsetV3)
	c.e.MovEcxImm32(256)
	c.e.Emit(0x45, 0x31, 0xc0)
	c.mark(prefix + "_admission_loop")
	c.load(0, 7, 0)
	c.e.Emit(0x41, 0x83, 0xf8, 2)
	c.branch(prefix+"_admission_unchanged", c.e.JaeRel32())
	c.expect(uint64(2)<<32, bad)
	c.jump(prefix + "_admission_checked")
	c.mark(prefix + "_admission_unchanged")
	c.expect(uint64(1)<<32, bad)
	c.mark(prefix + "_admission_checked")
	for offset := int32(8); offset < 128; offset += 8 {
		c.load(0, 7, offset)
		if offset == 48 {
			c.expect(uint64(^uint32(0)), bad)
		} else {
			c.expect(0, bad)
		}
	}
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x41, 0xff, 0xc0, 0x48, 0xff, 0xc9)
	c.different(prefix + "_admission_loop")
	c.address(7, 13, actorReactorImportOffsetV3)
	c.e.MovEcxImm32(16)
	c.mark(prefix + "_import_loop")
	c.load(0, 7, 0)
	c.expect(uint64(1)<<32, bad)
	for offset := int32(8); offset < 128; offset += 8 {
		c.load(0, 7, offset)
		c.expect(0, bad)
	}
	c.e.Emit(0x48, 0x81, 0xc7, 128, 0, 0, 0, 0x48, 0xff, 0xc9)
	c.different(prefix + "_import_loop")
	c.zeroWords(13, ActorReactorFDLogicalBytesV3, ActorReactorFDZeroTailBytesV3/8, bad)
}

func (c *actorReactorNativeCodeV3) requireDrainRecord(bad string) {
	c.ownWord(0)
	c.expect(6, bad)
	for offset := int32(40); offset <= 64; offset += 8 {
		c.ownWord(offset)
		c.expect(0, bad)
	}
	c.ownWord(72)
	c.expect(^uint64(0), bad)
	c.ownWord(80)
	c.expect(uint64(0x80800)<<32|uint64(^uint32(0)), bad)
	c.ownWord(88)
	c.expect(uint64(actorReactorInternalReadMaskV3), bad)
	c.zeroWords(3, 112, 2, bad)
	c.ownWord(actorReactorDrainOffsetV3)
	c.expect(2, bad)
	for offset := int32(32); offset <= 72; offset += 8 {
		c.ownWord(actorReactorDrainOffsetV3 + offset)
		c.expect(0, bad)
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{80, 0x100000001}, {88, 0x100000002}, {96, 0x100000001}, {104, 0x100000002},
		{112, uint64(1)<<32 | uint64(actorReactorInternalReadMaskV3)}, {120, 2},
	} {
		c.ownWord(actorReactorDrainOffsetV3 + field.offset)
		c.expect(field.value, bad)
	}
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}} {
		c.ownWord(actorReactorDrainOffsetV3 + pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different(bad)
	}
}

// Until the distinct Memory bind admits all six committed tuples, this child
// cannot touch their mappings. The cold loop uses only its own request word.
// The reader-bound/runtime reactor and general terminal drain remain separate
// refused dependencies; this candidate never claims Kernel READY.
func (c *actorReactorNativeCodeV3) childColdLoopAndDrain() {
	c.sites.ColdIdleCodeAt = len(c.e.Buf)
	c.mark("child_cold_idle")
	c.ownWord(0)
	c.expect(2, "child_reader_bound_idle")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(1, "child_cold_park")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "fatal")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "fatal")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("fatal")
	c.zeroWords(3, actorReactorDrainOffsetV3, 128/8, "fatal")
	c.ownWord(152)
	c.store(actorReactorDrainOffsetV3 + 8)
	c.ownWord(136)
	c.store(actorReactorDrainOffsetV3 + 16)
	c.ownWord(144)
	c.store(actorReactorDrainOffsetV3 + 24)
	for _, pair := range [][2]int32{{80, 40}, {88, 56}, {96, 48}, {104, 64}} {
		c.ownWord(pair[1])
		c.store(actorReactorDrainOffsetV3 + pair[0])
	}
	c.constant(actorReactorDrainOffsetV3+112, uint64(1)<<32|uint64(actorReactorInternalReadMaskV3))
	c.constant(actorReactorDrainOffsetV3+120, 2)
	c.publish(0, 2, 5)
	// The real issuer closes admission before any disarm/DEL/close syscall.
	c.localCall("owner_quiesce_shared")
	c.e.TestRaxRax()
	c.different("fatal")
	c.zeroWords(3, actorReactorTimerScratchV3, 4, "fatal")
	c.load32(7, 3, 76)
	c.e.MovEsiImm32(0)
	c.address(2, 3, actorReactorTimerScratchV3)
	c.e.Emit(0x45, 0x31, 0xd2)
	c.sites.TimerDisarmSyscallAt = c.rawSyscall(
		"__tetra_actor_reactor_timer_disarm_syscall_candidate_v3",
		286,
	)
	c.store(actorReactorDrainOffsetV3 + 56)
	c.expect(0, "fatal")
	for slot := 0; slot < 2; slot++ {
		c.load32(7, 3, 80)
		c.e.MovEsiImm32(2)
		c.load32(2, 3, 72+int32(slot*4))
		c.e.Emit(0x45, 0x31, 0xd2)
		name := "__tetra_actor_reactor_control_epoll_del_syscall_candidate_v3"
		if slot == 1 {
			name = "__tetra_actor_reactor_timer_epoll_del_syscall_candidate_v3"
		}
		at := c.rawSyscall(name, 233)
		c.store(actorReactorDrainOffsetV3 + 64 + int32(slot*8))
		c.expect(0, "fatal")
		if slot == 0 {
			c.sites.ControlEpollDelSyscallAt = at
		} else {
			c.sites.TimerEpollDelSyscallAt = at
		}
		c.e.XorEaxEax()
		c.put32(0, 14, int32(slot*64+20))
		c.put32(0, 14, int32(slot*64+40))
		c.cas(14, int32(slot*64), 0x100000012, 0x100000002, "fatal")
		c.cas(13, int32(slot*64), 0x100000002, 0x100000103, "fatal")
		c.cas(14, int32(slot*64), 0x100000002, 0x100000003, "fatal")
		c.load32(7, 3, 72+int32(slot*4))
		c.rawSyscall("", 3)
		c.store(actorReactorDrainOffsetV3 + 32 + int32(slot*8))
		c.e.MovRsiRax()
		// Every Linux close return revokes this generation. A nonzero result
		// retains the poisoned row/owner; it never retries the raw number.
		c.cas(13, int32(slot*64), 0x100000103, 0x100000104, "fatal")
		c.e.Emit(0x48, 0x89, 0xf0)
		c.expect(0, "fatal")
		c.address(7, 14, int32(slot*64+8))
		c.e.XorEaxEax()
		c.e.MovEcxImm32(7)
		c.e.Emit(0xf3, 0x48, 0xab)
		c.e.MovEaxImm32(^uint32(0))
		c.put32(0, 14, int32(slot*64+16))
		c.cas(14, int32(slot*64), 0x100000003, 0x200000000, "fatal")
		c.address(7, 13, int32(slot*64+8))
		c.e.XorEaxEax()
		c.e.MovEcxImm32(7)
		c.e.Emit(0xf3, 0x48, 0xab)
		c.e.MovEaxImm32(^uint32(0))
		c.put32(0, 13, int32(slot*64+8))
		c.cas(13, int32(slot*64), 0x100000104, 0x200000000, "fatal")
	}
	c.load32(7, 3, 80)
	c.rawSyscall("", 3)
	c.store(actorReactorDrainOffsetV3 + 48)
	c.expect(0, "fatal")
	c.constant(72, ^uint64(0))
	c.e.MovEaxImm32(^uint32(0))
	c.put32(0, 3, 80)
	for offset := int32(40); offset <= 64; offset += 8 {
		c.constant(offset, 0)
	}
	c.requireClosedTables("fatal")
	c.publish(actorReactorDrainOffsetV3, 0, 2)
	c.publish(0, 5, 6)
	// This same authentic E8 now consumes only the actual completed drain
	// and publishes owner CLOSED4. It does not grant a join or reclamation.
	c.localCall("owner_quiesce_shared")
	c.e.TestRaxRax()
	c.different("fatal")
	c.publish(actorReactorChildExitV3, 0, 2)
	c.address(7, 3, 0)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.address(7, 3, actorReactorChildExitV3)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.MovEdiImm32(0)
	c.rawSyscall("__tetra_actor_reactor_child_exit_syscall_candidate_v3", 60)
	c.e.Emit(0x0f, 0x0b)
	c.mark("child_cold_park")
	c.sites.ColdParkRequestReloadCodeAt = len(c.e.Buf)
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(0, "child_cold_request_changed")
	c.address(7, 3, actorReactorDrainRequestV3)
	c.e.MovEsiImm32(128)
	c.e.MovEdxImm32(0)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.TestRaxRax()
	c.zero("child_cold_idle")
	c.expect(^uint64(10), "child_cold_eintr")
	c.jump("child_cold_idle")
	c.mark("child_cold_eintr")
	c.expect(^uint64(3), "fatal")
	c.jump("child_cold_idle")
	c.mark("child_cold_request_changed")
	c.ownWord(actorReactorDrainRequestV3)
	c.sites.ColdParkDrainCompareImmediateAt = len(c.e.Buf) + 2
	c.expect(1, "child_bind_wake_seen")
	c.sites.ColdParkDrainRedispatchJumpAt = len(c.e.Buf) + 1
	c.jump("child_cold_idle")
	c.mark("child_bind_wake_seen")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(2, "fatal")
	c.jump("child_cold_idle")
	c.mark("child_reader_bound_idle")
	c.ownWord(0)
	c.expect(4, "fatal")
	c.ownWord(actorReactorReaderOffsetV3)
	c.expect(2, "fatal")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(0, "child_bound_wake_recheck")
	c.jump("child_bound_park")
	c.mark("child_bound_wake_recheck")
	c.ownWord(actorReactorDrainRequestV3)
	c.expect(2, "fatal")
	c.mark("child_bound_park")
	// No mapping read is implemented here. The old READY/role/filter and
	// real full-runtime drain remain unavailable, so only private cold FD
	// ownership has been constructed. No service operation is fabricated.
	c.e.Emit(0xf3, 0x90)
	c.jump("child_reader_bound_idle")
	c.sharedOwnerCall("owner_quiesce_shared", actorReactorOwnerQuiesceV3,
		"__tetra_actor_reactor_deadline_owner_quiesce_return_candidate_v3", &c.sites.OwnerQuiesceCallAt)
}

func (c *actorReactorNativeCodeV3) startupDrain() {
	c.function(ActorReactorStartupDrainSymbolV3, 1)
	c.sites.StartupDrainContinuationImmediateAt = c.continuationGate(
		ActorReactorStartupDrainSymbolV3,
		"startup_drain_pre_refused",
	)
	c.begin()
	c.requireCaptured("startup_drain_refused", false, 96)
	c.requireIssuer("startup_drain_refused")
	c.ownWord(0)
	c.expect(2, "startup_drain_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "startup_drain_refused")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "startup_drain_refused")
	c.localCall("verify_owned_internal")
	c.e.TestRaxRax()
	c.different("startup_drain_refused")
	c.requireCaptured("startup_drain_refused", false, 96)
	c.publish(actorReactorDrainRequestV3, 0, 1)
	c.address(7, 3, actorReactorDrainRequestV3)
	c.e.MovEsiImm32(129)
	c.e.MovEdxImm32(1)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.mark("startup_drain_poll")
	c.ownWord(0)
	c.expect(6, "startup_drain_pending")
	c.ownWord(actorReactorChildExitV3)
	c.expect(2, "startup_drain_exit_pending")
	c.requireNativeRange("startup_drain_refused", "startup_drain_range")
	c.requireDrainRecord("startup_drain_refused")
	c.requireClosedTables("startup_drain_refused")
	c.ownerSource()
	c.load(0, 5, 0)
	c.expect(0x100000004, "startup_drain_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "startup_drain_refused")
	c.zeroWords(3, actorReactorChildCopiesOffsetV3, 768/8, "startup_drain_refused")
	c.e.XorEaxEax()
	c.end()
	c.mark("startup_drain_pending")
	c.ownWord(0)
	c.expect(2, "startup_drain_phase5")
	c.e.MovEdxImm32(2)
	c.jump("startup_drain_wait_source")
	c.mark("startup_drain_phase5")
	c.ownWord(0)
	c.expect(5, "startup_drain_refused")
	c.e.MovEdxImm32(5)
	c.mark("startup_drain_wait_source")
	c.address(7, 3, 0)
	c.jump("startup_drain_wait")
	c.mark("startup_drain_exit_pending")
	c.ownWord(actorReactorChildExitV3)
	c.expect(0, "startup_drain_refused")
	c.address(7, 3, actorReactorChildExitV3)
	c.e.MovEdxImm32(0)
	c.mark("startup_drain_wait")
	c.e.MovEsiImm32(128)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.rawSyscall("", 202)
	c.e.TestRaxRax()
	c.zero("startup_drain_poll")
	c.expect(^uint64(10), "startup_drain_wait_eintr")
	c.jump("startup_drain_poll")
	c.mark("startup_drain_wait_eintr")
	c.expect(^uint64(3), "startup_drain_refused")
	c.jump("startup_drain_poll")
	c.mark("startup_drain_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("startup_drain_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

// Retained-main startup join has a real FUTEX_WAIT0 site and actual native
// zero observations. It never reads the six child mappings. It requires the
// complete native drain and owner retirement before actual Memory reclaim;
// clearTID, a shutdown flag or stack join alone cannot grant child abort.
func (c *actorReactorNativeCodeV3) startupJoin() {
	c.function(ActorReactorStartupJoinSymbolV3, 1)
	c.sites.StartupJoinContinuationImmediateAt = c.continuationGate(
		ActorReactorStartupJoinSymbolV3,
		"join_pre_refused",
	)
	c.begin()
	c.requireCaptured("join_refused", false, 96)
	c.requireIssuer("join_refused")
	c.ownWord(0)
	c.expect(6, "join_refused")
	c.ownWord(actorReactorCloneControlV3)
	c.expect(3, "join_refused")
	c.ownWord(actorReactorChildProofV3)
	c.expect(2, "join_refused")
	c.ownWord(actorReactorChildExitV3)
	c.expect(2, "join_refused")
	c.zeroWords(3, actorReactorReaderOffsetV3, 8, "join_refused")
	c.zeroWords(3, actorReactorStartupJoinedOffsetV3, 8, "join_refused")
	c.zeroWords(3, actorReactorJoinRecordV3, 128/8, "join_refused")
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}, {32, 168}} {
		c.ownWord(pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different("join_refused")
	}
	for offset := int32(40); offset <= 64; offset += 8 {
		c.ownWord(offset)
		c.expect(0, "join_refused")
	}
	c.ownWord(72)
	c.expect(^uint64(0), "join_refused")
	c.ownWord(80)
	c.expect(uint64(0x80800)<<32|uint64(^uint32(0)), "join_refused")
	c.ownWord(88)
	c.expect(uint64(actorReactorInternalReadMaskV3), "join_refused")
	c.zeroWords(3, 112, 2, "join_refused")
	c.ownWord(actorReactorDrainOffsetV3)
	c.expect(2, "join_refused")
	for offset := int32(32); offset <= 72; offset += 8 {
		c.ownWord(actorReactorDrainOffsetV3 + offset)
		c.expect(0, "join_refused")
	}
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{80, 0x100000001}, {88, 0x100000002}, {96, 0x100000001}, {104, 0x100000002},
		{112, uint64(1)<<32 | uint64(actorReactorInternalReadMaskV3)}, {120, 2},
	} {
		c.ownWord(actorReactorDrainOffsetV3 + field.offset)
		c.expect(field.value, "join_refused")
	}
	for _, pair := range [][2]int32{{8, 152}, {16, 136}, {24, 144}} {
		c.ownWord(actorReactorDrainOffsetV3 + pair[0])
		c.e.MovRsiRax()
		c.ownWord(pair[1])
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different("join_refused")
	}
	c.ownWord(actorReactorCloneResultV3)
	c.e.TestRaxRax()
	c.branch("join_refused", c.e.JleRel32())
	for _, tid := range []int32{
		actorReactorParentTIDV3,
		actorReactorBoundTIDV3,
		actorReactorProofTIDV3,
	} {
		c.e.MovRsiRax()
		c.load32(0, 3, tid)
		c.e.Emit(0x48, 0x39, 0xf0)
		c.different("join_refused")
	}
	c.requireClosedTables("join_refused")
	c.ownWord(96)
	c.e.Emit(0x4c, 0x39, 0xe8)
	c.different("join_refused")
	c.ownWord(104)
	c.e.Emit(0x4c, 0x39, 0xf0)
	c.different("join_refused")
	c.publish(actorReactorCloneControlV3, 3, 4)
	c.address(0, 3, actorReactorChildTIDV3)
	c.store(actorReactorJoinRecordV3 + 8)
	c.load32(0, 3, actorReactorBoundTIDV3)
	c.put32(0, 3, actorReactorJoinRecordV3+16)
	c.constant(actorReactorJoinRecordV3+48, 2)
	c.constant(actorReactorJoinRecordV3+56, 4)
	c.ownWord(136)
	c.store(actorReactorJoinRecordV3 + 64)
	c.ownWord(144)
	c.store(actorReactorJoinRecordV3 + 72)
	c.ownWord(actorReactorLeaseCopyV3)
	c.store(actorReactorJoinRecordV3 + 80)
	c.constant(actorReactorJoinRecordV3+88, 270336)
	c.ownWord(actorReactorLeaseCopyV3 + 32)
	c.store(actorReactorJoinRecordV3 + 96)
	c.captureWord(56)
	c.store(actorReactorJoinRecordV3 + 104)
	c.ownWord(176)
	c.store(actorReactorJoinRecordV3 + 112)
	c.mark("native_join_wait")
	c.load32(0, 3, actorReactorChildTIDV3)
	c.store(actorReactorJoinRecordV3 + 40)
	c.e.TestRaxRax()
	c.zero("native_join_observed_zero")
	c.load32(2, 3, actorReactorBoundTIDV3)
	c.e.CmpRaxRdx()
	c.different("fatal")
	c.ownWord(actorReactorJoinRecordV3 + 32)
	c.e.AddRaxImm32(1)
	c.zero("fatal")
	c.store(actorReactorJoinRecordV3 + 32)
	c.address(7, 3, actorReactorChildTIDV3)
	c.e.MovEsiImm32(0)
	c.load32(2, 3, actorReactorBoundTIDV3)
	c.e.Emit(0x45, 0x31, 0xd2, 0x45, 0x31, 0xc0, 0x45, 0x31, 0xc9)
	c.sites.JoinFutexSyscallAt = c.rawSyscall(ActorReactorJoinFutexSyscallSymbolV3, 202)
	c.store(actorReactorJoinRecordV3 + 24)
	c.e.TestRaxRax()
	c.zero("native_join_wait")
	c.expect(^uint64(10), "native_join_eintr")
	c.jump("native_join_wait")
	c.mark("native_join_eintr")
	c.expect(^uint64(3), "fatal")
	c.jump("native_join_wait")
	c.mark("native_join_observed_zero")
	c.ownWord(168)
	c.e.Emit(0x49, 0x89, 0xc6)
	c.load(0, 14, 0)
	c.e.MovRsiRax()
	c.ownWord(136)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("fatal")
	c.load(0, 14, 8)
	c.expect(0, "fatal")
	c.load(0, 14, 48)
	c.e.MovRsiRax()
	c.ownWord(144)
	c.e.Emit(0x48, 0x39, 0xf0)
	c.different("fatal")
	c.e.MovEaxImm32(3)
	c.e.MovEcxImm32(4)
	c.e.Emit(0xf0, 0x49, 0x0f, 0xb1, 0x8e)
	c.disp(56)
	c.different("fatal")
	c.e.XorEaxEax()
	for offset := int32(16); offset <= 48; offset += 8 {
		c.put(0, 14, offset)
	}
	c.sites.WorkerShadowCloseExpectedImmediateAt, c.sites.WorkerShadowClosePublicationImmediateAt,
		c.sites.WorkerShadowCloseCASAt = c.cas(14, 56, 4, 5, "fatal")
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorJoinRecordV3, 0, 2)
	c.publish(actorReactorCloneControlV3, 4, 5)
	c.ownWord(152)
	c.store(actorReactorStartupJoinedOffsetV3 + 8)
	c.captureWord(56)
	c.store(actorReactorStartupJoinedOffsetV3 + 16)
	c.ownWord(136)
	c.store(actorReactorStartupJoinedOffsetV3 + 24)
	c.ownWord(144)
	c.store(actorReactorStartupJoinedOffsetV3 + 32)
	c.address(0, 3, actorReactorCloneOffsetV3)
	c.store(actorReactorStartupJoinedOffsetV3 + 40)
	c.address(0, 3, actorReactorDrainOffsetV3)
	c.store(actorReactorStartupJoinedOffsetV3 + 48)
	c.address(0, 3, actorReactorReaderOffsetV3)
	c.store(actorReactorStartupJoinedOffsetV3 + 56)
	c.requireCaptured("fatal", false, 96)
	c.publish(actorReactorStartupJoinedOffsetV3, 0, 2)
	c.sites.OwnerRetireCallAt = c.ownerCall(actorReactorOwnerRetireV3,
		"__tetra_actor_reactor_deadline_owner_retire_return_candidate_v3", "join_refused")
	c.e.TestRaxRax()
	c.different("join_refused")
	reclaim := actorReactorStackReclaimV3
	if c.variant == actorReactorNativeProcessImageV4 {
		reclaim = actorReactorStackProcessImageReclaimV4
	}
	c.sites.ReclaimCallAt = c.memoryCall(reclaim,
		"__tetra_actor_reactor_stack_reclaim_return_v3", "join_refused")
	c.e.TestRaxRax()
	c.different("join_refused")
	c.e.XorEaxEax()
	c.end()
	c.mark("join_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.end()
	c.mark("join_pre_refused")
	c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
	c.e.Ret()
}

// BuildActorReactorFDOwnerNativeCandidateV3 is unselected. It owns the real
// issuance/charged-stack/clone3/pre-CALL/FD/hash/READ/drain/retained-join sites.
// Every external origin remains zero. Actual placement/accounting/entry and
// approved private-owner bindings must close before any positive execution.
// This constructor grants no Kernel READY or general terminal reclamation.
func BuildActorReactorFDOwnerNativeCandidateV3() (*tobj.Object, error) {
	object, _, err := buildActorReactorFDOwnerNativeCandidateV3()
	return object, err
}

func ActorReactorFDOwnerNativeCandidateSitesV3() (ActorReactorFDOwnerNativeSitesV3, error) {
	_, sites, err := buildActorReactorFDOwnerNativeCandidateV3()
	return sites, err
}

func buildActorReactorFDOwnerNativeCandidateV3() (
	*tobj.Object,
	ActorReactorFDOwnerNativeSitesV3,
	error,
) {
	return buildActorReactorFDOwnerNativeVariantV3(actorReactorNativeCompleteV3)
}

func buildActorReactorFDOwnerNativeVariantV3(
	variant actorReactorNativeVariantV3,
) (*tobj.Object, ActorReactorFDOwnerNativeSitesV3, error) {
	module := "__tetra_actor_reactor_fd_owner_native_candidate_v3"
	compilerVersion := "tetra-actor-reactor-fd-owner-native-candidate-v3"
	switch variant {
	case actorReactorNativeCompleteV3:
	case actorReactorNativeProcessImageV4:
		module = actorReactorProcessImageModuleV4
		compilerVersion = actorReactorProcessImageCompilerVersionV4
	default:
		return nil, ActorReactorFDOwnerNativeSitesV3{}, fmt.Errorf(
			"reactor native candidate: unknown closed constructor variant",
		)
	}
	if LinuxX64CloneFlagsV1 != 0x01bd0f00 || LinuxX64CloneArgsBytesV1 != 88 ||
		runtimeabi.WorkerShadowReactorRowV1 != 64 || runtimeabi.KernelAuxStackBytesV1 != 262144 ||
		runtimeabi.FdCapabilityCapacityV1 != 65536 || runtimeabi.ReactorRegistrationCapacityV1 != 65536 ||
		runtimeabi.FdCapabilityRecordBytesV1 != 64 || runtimeabi.ReactorRegistrationBytesV1 != 64 ||
		runtimeabi.FdAdmissionCapacityV1 != 256 || runtimeabi.FdAdmissionRecordBytesV1 != 128 ||
		runtimeabi.FdImportAuthorityCapacityV1 != 16 || runtimeabi.FdImportAuthorityBytesV1 != 128 ||
		actorReactorFDBSSBytesV3 != ActorReactorFDLogicalBytesV3 ||
		ActorReactorFDLogicalBytesV3+ActorReactorFDZeroTailBytesV3 != ActorReactorFDPhysicalBytesV3 {
		return nil, ActorReactorFDOwnerNativeSitesV3{}, fmt.Errorf(
			"reactor native candidate: frozen geometry changed",
		)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, ActorReactorFDOwnerNativeSitesV3{}, err
	}
	object := &tobj.Object{
		Target:             "linux-x64",
		Module:             module,
		CompilerVersion:    compilerVersion,
		RequirementProfile: &profile,
		Data: make(
			[]byte,
			actorReactorFDDataBytesV3,
		),
		BSSBytes: ActorReactorFDPhysicalBytesV3,
		BSSAlign: 4096,
	}
	binary.LittleEndian.PutUint64(object.Data[136:144], actorReactorActivationSeedV3)
	binary.LittleEndian.PutUint64(object.Data[144:152], actorReactorContextSeedV3)
	c := &actorReactorNativeCodeV3{e: &x64.Emitter{}, object: object, variant: variant,
		labels: map[string]int{}, branches: map[string][]int{}}
	c.generation()
	c.start()
	c.firstChild()
	c.childFDPreparation()
	c.childColdLoopAndDrain()
	c.fdInterfaces()
	c.bindChildren()
	c.startupDrain()
	c.startupJoin()
	// Reader-bound/full-runtime shutdown is a distinct unavailable producer.
	for _, name := range []string{ActorReactorFDOwnerDrainSymbolV3, ActorReactorFDOwnerJoinSymbolV3} {
		c.function(name, 1)
		c.e.MovEaxImm32(uint32(runtimeabi.ExecStatusBusyV1))
		c.e.Ret()
	}
	c.mark("fatal")
	c.e.MovEdiImm32(70)
	c.e.MovEaxImm32(231)
	c.e.Syscall()
	c.e.Emit(0x0f, 0x0b)
	sha, err := trustedunits.BuildOwnedSHA256CodeV1()
	if err != nil {
		return nil, c.sites, err
	}
	c.mark("owned_sha256")
	c.sites.OwnedSHA256CodeAt = len(c.e.Buf)
	c.e.Emit(sha...)
	c.sites.OwnedSHA256CodeEndAt = len(c.e.Buf)
	for name, branches := range c.branches {
		target, ok := c.labels[name]
		if !ok {
			return nil, c.sites, fmt.Errorf("reactor native candidate: missing label %s", name)
		}
		for _, at := range branches {
			if err := x64.PatchRel32(c.e.Buf, at, target); err != nil {
				return nil, c.sites, err
			}
		}
	}
	object.Code = c.e.Buf
	object.Symbols = append(
		object.Symbols,
		tobj.Symbol{Name: ActorReactorFDOwnerSourceSymbolV3, Section: tobj.SymbolSectionDataV1},
		tobj.Symbol{
			Name:    ActorReactorCloneSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorCloneOffsetV3,
		},
		tobj.Symbol{
			Name:    ActorReactorFDDrainSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorDrainOffsetV3,
		},
		tobj.Symbol{
			Name:    ActorReactorMappingReaderSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorReaderOffsetV3,
		},
		tobj.Symbol{
			Name:    ActorReactorStartupJoinedSourceSymbolV3,
			Section: tobj.SymbolSectionDataV1,
			Offset:  actorReactorStartupJoinedOffsetV3,
		},
	)
	if _, err := tobj.MarshalObject(object); err != nil {
		return nil, c.sites, err
	}
	return object, c.sites, nil
}

func ValidateActorReactorFDOwnerNativeCandidateV3(candidate *tobj.Object) error {
	if candidate == nil {
		return fmt.Errorf("reactor native candidate is absent")
	}
	want, err := BuildActorReactorFDOwnerNativeCandidateV3()
	if err != nil {
		return err
	}
	gotWire, err := tobj.MarshalObject(candidate)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want)
	if err != nil {
		return err
	}
	if !bytes.Equal(gotWire, wantWire) {
		return fmt.Errorf("reactor native candidate differs from closed constructor")
	}
	return nil
}
