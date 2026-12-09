package trustedunits

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

func actorLifecycleWitnessDeadlineLiveParentV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure, suffix string,
) {
	g := x.gate
	x.lea64(
		runtimeTrustedX64R8V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1,
	)
	x.lea64(
		runtimeTrustedX64R9V1,
		runtimeTrustedX64RBPV1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64R15V1, runtimeTrustedX64R9V1)
	g.jne(failure)
	x.mov32Imm(runtimeTrustedX64RAXV1, 158)
	x.mov32Imm(runtimeTrustedX64RDIV1, 0x1003)
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, 0)
	g.code = append(g.code, 0x0f, 0x05)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64RSPV1, 0)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.MemrtTLSSlotBytesV1,
		runtimeabi.MemrtTLSSlotAlignV1,
		failure,
	)
	x.lea64(runtimeTrustedX64R11V1, runtimeTrustedX64R14V1, -192)
	for index, pair := range []struct{ base, extent int }{
		{runtimeTrustedX64RBPV1, runtimeabi.KernelRuntimeGlobalBytesV1},
		{runtimeTrustedX64R11V1, actorLifecycleDeadlineLiveOuterBytesV3},
		{runtimeTrustedX64R12V1, 128}, {runtimeTrustedX64R13V1, 128}, {runtimeTrustedX64RSPV1, 112},
	} {
		actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.MemrtTLSSlotBytesV1,
			pair.base, pair.extent, failure, fmt.Sprintf("%s_tls_%d", suffix, index))
	}
	for _, field := range []struct {
		base, at int
		value    uint32
	}{
		{runtimeTrustedX64R8V1, 0, 1}, {
			runtimeTrustedX64R8V1,
			4,
			192,
		}, {runtimeTrustedX64R8V1, 8, 4}, {runtimeTrustedX64R8V1, 12, 1},
		{runtimeTrustedX64R9V1, 76, 1}, {runtimeTrustedX64R9V1, 80, 192}, {runtimeTrustedX64R9V1, 84, 0},
	} {
		x.load32(runtimeTrustedX64RAXV1, field.base, field.at)
		x.mov32Imm(runtimeTrustedX64RDXV1, field.value)
		appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct {
		base, at int
		value    uint64
	}{
		{runtimeTrustedX64R8V1, 16, 0}, {runtimeTrustedX64R8V1, 24, 1}, {runtimeTrustedX64R8V1, 72, 1}, {
			runtimeTrustedX64R8V1,
			184,
			0,
		},
		{runtimeTrustedX64R9V1, 24, 1},
	} {
		actorLifecycleWitnessDeadlineLiveWordV3(x, field.base, field.at, field.value, failure)
	}
	for _, field := range []struct{ base, at, other, otherAt int }{
		{
			runtimeTrustedX64R8V1,
			32,
			runtimeTrustedX64R13V1,
			32,
		}, {runtimeTrustedX64R8V1, 40, runtimeTrustedX64R10V1, -1},
		{
			runtimeTrustedX64R8V1,
			56,
			runtimeTrustedX64R15V1,
			-1,
		}, {runtimeTrustedX64R8V1, 64, runtimeTrustedX64R12V1, 80},
		{
			runtimeTrustedX64R9V1,
			0,
			runtimeTrustedX64R15V1,
			-1,
		}, {runtimeTrustedX64R9V1, 8, runtimeTrustedX64RBPV1, -1},
		{runtimeTrustedX64R9V1, 16, runtimeTrustedX64R8V1, -1}, {
			runtimeTrustedX64R9V1,
			88,
			runtimeTrustedX64R12V1,
			80,
		},
	} {
		actorLifecycleWitnessDeadlineLiveSameV3(
			x,
			field.base,
			field.at,
			field.other,
			field.otherAt,
			failure,
		)
	}
	for _, field := range []struct {
		fs        uint32
		other, at int
	}{
		{0, runtimeTrustedX64R10V1, -1}, {16, runtimeTrustedX64R9V1, 24}, {
			24,
			runtimeTrustedX64R12V1,
			80,
		}, {32, runtimeTrustedX64R15V1, -1},
		{8, runtimeTrustedX64R8V1, 48}, {8, runtimeTrustedX64R9V1, 56}, {368, runtimeTrustedX64R8V1, 176},
	} {
		actorLifecycleWitnessFSWordV3(x, field.fs)
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
		if field.at < 0 {
			x.mov64(runtimeTrustedX64RDXV1, field.other)
		} else {
			x.load64(runtimeTrustedX64RDXV1, field.other, field.at)
		}
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
}

// The caller never supplies a context or an address. These two finite entries
// derive the frame from their real stacks and the Kernel rows from one exact
// native Data binding. This is a live RW check, not a terminal seal.
func actorLifecycleWitnessAttachedGetterV3(emitter *runtimeTrustedCoordinatorEmitterV1,
	relocs *[]tobj.Reloc, candidate *ActorLifecycleWitnessNativeCandidateV3,
	frameDelta int, prefix string, continuation, entry *uint32, emitGlobalGate bool,
) {
	x, g := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}, &emitter.gate
	originBad, bad := prefix+"_origin_refuse", prefix+"_refuse"
	*entry = uint32(len(g.code))
	*continuation = actorLifecycleWitnessOriginImmediateV3(x, runtimeTrustedX64R10V1)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64R10V1, originBad)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	g.jne(originBad)
	actorLifecycleWitnessRequireIncomingE8V3(x, int(*entry), originBad)
	x.lea64(runtimeTrustedX64RAXV1, runtimeTrustedX64RSPV1, frameDelta)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	g.jne(originBad)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R12V1, 1152, 64, originBad)
	if emitGlobalGate {
		candidate.attachedGlobalImmediate = actorLifecycleWitnessOriginImmediateV3(
			x,
			runtimeTrustedX64R10V1,
		)
	} else {
		actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64R10V1, candidate.attachedGlobalImmediate)
	}
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R10V1,
		runtimeabi.KernelRuntimeGlobalBytesV1,
		64,
		originBad,
	)
	x.lea64(
		runtimeTrustedX64RAXV1,
		runtimeTrustedX64R10V1,
		runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1,
	)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	g.jne(originBad)
	actorLifecycleWitnessRequireAlignedV3(x, runtimeTrustedX64R15V1, 63, originBad)
	actorLifecycleWitnessSaveV3(x)
	x.sub64Imm32(runtimeTrustedX64RSPV1, 32)
	x.store64(runtimeTrustedX64RSPV1, 8, runtimeTrustedX64R10V1)
	actorLifecycleWitnessOwnDataV3(x, relocs)
	actorLifecycleWitnessSpanV3(x, runtimeTrustedX64R13V1, 128, 64, bad)
	actorLifecycleWitnessRequirePublicationV3(x, bad)
	actorLifecycleWitnessAttachedContextV3(x, bad, prefix+"_initial")
	actorLifecycleWitnessObserveMainV3(x, bad)
	actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
	actorLifecycleWitnessCanonicalFieldsV3(x, bad)
	actorLifecycleWitnessCheckFrameV3(x, bad)
	actorLifecycleWitnessAttachedPublicationFieldsV3(x, candidate.enterImmediate, bad)
	// Observe the live attached context and process again after the first full
	// protected tuple. A published snapshot cannot replace these reads.
	actorLifecycleWitnessAttachedContextV3(x, bad, prefix+"_final")
	actorLifecycleWitnessObserveMainV3(x, bad)
	actorLifecycleWitnessAuthorityFieldsV3(emitter, false, bad)
	actorLifecycleWitnessCanonicalFieldsV3(x, bad)
	actorLifecycleWitnessCheckFrameV3(x, bad)
	actorLifecycleWitnessAttachedPublicationFieldsV3(x, candidate.enterImmediate, bad)
	actorLifecycleWitnessRequirePublicationV3(x, bad)
	x.mov64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1)
	g.jmp(prefix + "_return")
	g.label(bad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.label(prefix + "_return")
	x.add64Imm32(runtimeTrustedX64RSPV1, 32)
	actorLifecycleWitnessRestoreReturnV3(x)
	g.label(originBad)
	x.xor32(runtimeTrustedX64RAXV1, runtimeTrustedX64RAXV1)
	g.code = append(g.code, 0xc3)
}

func actorLifecycleWitnessAttachedPublicationFieldsV3(
	x runtimeTrustedSHA256X64EmitterV1,
	entryImmediate uint32,
	failure string,
) {
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 28)
	x.mov32Imm(runtimeTrustedX64RDXV1, RuntimeTrustedProfileKernelCombinedV1)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	actorLifecycleWitnessReadImmediateV3(x, runtimeTrustedX64RAXV1, entryImmediate)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, 64)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	actorLifecycleWitnessRequireTailZeroV3(x, failure)
}

func actorLifecycleWitnessReadImmediateV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	target uint32,
) {
	at := len(x.gate.code)
	x.rex(true, register, 0, 5)
	x.gate.code = append(x.gate.code, 0x8b)
	x.modRM(0, register, 5)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, uint32(int32(target)-int32(at+7)))
}

func actorLifecycleWitnessSpanV3(
	x runtimeTrustedSHA256X64EmitterV1,
	base, extent, alignment int,
	failure string,
) {
	actorLifecycleWitnessRequireNonzeroV3(x, base, failure)
	actorLifecycleWitnessRequireAlignedV3(x, base, uint32(alignment-1), failure)
	x.mov64(runtimeTrustedX64RAXV1, base)
	x.add64Imm32(runtimeTrustedX64RAXV1, extent)
	x.gate.jb(failure)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, uint64(1)<<47)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.ja(failure)
}

func actorLifecycleWitnessDisjointV3(
	x runtimeTrustedSHA256X64EmitterV1,
	first, firstBytes, second, secondBytes int,
	failure, suffix string,
) {
	x.mov64(runtimeTrustedX64RAXV1, first)
	x.add64Imm32(runtimeTrustedX64RAXV1, firstBytes)
	x.gate.jb(failure)
	x.mov64(runtimeTrustedX64RDXV1, second)
	x.add64Imm32(runtimeTrustedX64RDXV1, secondBytes)
	x.gate.jb(failure)
	appendRuntimeTrustedCmp64V1(x, first, runtimeTrustedX64RDXV1)
	x.gate.ja("attached_disjoint_" + suffix)
	x.gate.je("attached_disjoint_" + suffix)
	appendRuntimeTrustedCmp64V1(x, second, runtimeTrustedX64RAXV1)
	x.gate.jb(failure)
	x.gate.label("attached_disjoint_" + suffix)
}

func actorLifecycleWitnessFSWordV3(x runtimeTrustedSHA256X64EmitterV1, offset uint32) {
	// mov rax,qword fs:[disp32]. This observes the actual current FS base.
	x.gate.code = append(x.gate.code, 0x64, 0x48, 0x8b, 0x04, 0x25)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, offset)
}

func actorLifecycleWitnessAttachedContextV3(
	x runtimeTrustedSHA256X64EmitterV1,
	failure, suffix string,
) {
	g := x.gate
	x.mov32Imm(runtimeTrustedX64RAXV1, 158)
	x.mov32Imm(runtimeTrustedX64RDIV1, 0x1003) // ARCH_GET_FS; never changes FS.
	x.lea64(runtimeTrustedX64RSIV1, runtimeTrustedX64RSPV1, 0)
	g.code = append(g.code, 0x0f, 0x05)
	actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64R14V1, runtimeTrustedX64RSPV1, 0)
	actorLifecycleWitnessSpanV3(
		x,
		runtimeTrustedX64R14V1,
		runtimeabi.MemrtTLSSlotBytesV1,
		runtimeabi.MemrtTLSSlotAlignV1,
		failure,
	)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 40)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	g.jne(failure)
	x.load64(runtimeTrustedX64R10V1, runtimeTrustedX64RSPV1, 8)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 568)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	g.jne(failure)
	x.lea64(8, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalWorkerBindingArenaOffsetV1)
	x.lea64(9, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalWorkerLocalArenaOffsetV1)
	for _, field := range []struct{ frame, expected int }{
		{128, 8},
		{136, 9},
		{144, runtimeTrustedX64R10V1},
	} {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, field.frame)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, field.expected)
		g.jne(failure)
	}
	appendRuntimeTrustedCmp64V1(x, 9, runtimeTrustedX64R15V1)
	g.jne(failure)
	// Check numeric separation before reading the actual TLS or Global rows.
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalBytesV1,
		runtimeTrustedX64R14V1, runtimeabi.MemrtTLSSlotBytesV1, failure, suffix+"_global_tls")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalBytesV1,
		runtimeTrustedX64R12V1, 1152, failure, suffix+"_global_frame")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R14V1, runtimeabi.MemrtTLSSlotBytesV1,
		runtimeTrustedX64R12V1, 1152, failure, suffix+"_tls_frame")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R13V1, 128,
		runtimeTrustedX64R10V1, runtimeabi.KernelRuntimeGlobalBytesV1, failure, suffix+"_witness_global")
	actorLifecycleWitnessDisjointV3(x, runtimeTrustedX64R13V1, 128,
		runtimeTrustedX64R14V1, runtimeabi.MemrtTLSSlotBytesV1, failure, suffix+"_witness_tls")
	actorLifecycleWitnessFSWordV3(x, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R14V1)
	g.jne(failure)
	actorLifecycleWitnessFSWordV3(x, 16)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
	actorLifecycleWitnessFSWordV3(x, 24)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R12V1, 0)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
	actorLifecycleWitnessFSWordV3(x, 32)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R15V1)
	g.jne(failure)
	for _, field := range []struct {
		base, offset int
		value        uint32
	}{
		{
			runtimeTrustedX64R10V1,
			0,
			0,
		}, {8, 0, 1}, {8, 4, 192}, {8, 8, 4}, {8, 12, 1}, {9, 76, 1}, {9, 80, 192},
	} {
		x.load32(runtimeTrustedX64RAXV1, field.base, field.offset)
		x.mov32Imm(runtimeTrustedX64RDXV1, field.value)
		appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct{ base, offset int }{{8, 24}, {9, 24}} {
		x.load64(runtimeTrustedX64RAXV1, field.base, field.offset)
		appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, 1)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	for _, field := range []struct{ base, at, other, otherAt int }{
		{8, 32, runtimeTrustedX64R13V1, 32}, {8, 40, runtimeTrustedX64R14V1, -1},
		{8, 56, runtimeTrustedX64R15V1, -1}, {8, 64, runtimeTrustedX64R12V1, 0},
		{9, 0, runtimeTrustedX64R15V1, -1}, {9, 8, runtimeTrustedX64R10V1, -1},
		{9, 16, 8, -1}, {9, 88, runtimeTrustedX64R12V1, 0},
	} {
		x.load64(runtimeTrustedX64RAXV1, field.base, field.at)
		if field.otherAt < 0 {
			x.mov64(runtimeTrustedX64RDXV1, field.other)
		} else {
			x.load64(runtimeTrustedX64RDXV1, field.other, field.otherAt)
		}
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	// Memory owns these opaque values and its private ACTIVE/full-generation
	// check. Equality here never substitutes for that native Memory service.
	actorLifecycleWitnessFSWordV3(x, 8)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	for _, field := range []struct{ base, at int }{{8, 48}, {9, 56}} {
		x.load64(runtimeTrustedX64RDXV1, field.base, field.at)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		g.jne(failure)
	}
	actorLifecycleWitnessFSWordV3(x, 368)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load64(runtimeTrustedX64RDXV1, 8, 176)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	g.jne(failure)
}

func actorLifecycleWitnessOriginImmediateV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
) uint32 {
	x.rex(true, 0, 0, register)
	x.gate.code = append(x.gate.code, byte(0xb8|register&7))
	at := uint32(len(x.gate.code))
	x.gate.code = binary.LittleEndian.AppendUint64(x.gate.code, 0)
	return at
}

func actorLifecycleWitnessRequireIncomingE8V3(
	x runtimeTrustedSHA256X64EmitterV1,
	target int,
	failure string,
) {
	// R10 is the exact bound continuation. Check the actual E8 rel32 target.
	x.gate.code = append(x.gate.code, 0x41, 0x80, 0x7a, 0xfb, 0xe8)
	x.gate.jne(failure)
	x.gate.code = append(x.gate.code, 0x49, 0x63, 0x42, 0xfc)
	appendRuntimeTrustedAdd64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R10V1)
	at := len(x.gate.code)
	x.gate.code = append(x.gate.code, 0x4c, 0x8d, 0x0d)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, uint32(int32(target-at-7)))
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R9V1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessOwnDataV3(x runtimeTrustedSHA256X64EmitterV1, relocs *[]tobj.Reloc) {
	x.gate.code = append(x.gate.code, 0x4c, 0x8d, 0x2d, 0, 0, 0, 0)
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(len(x.gate.code) - 4), Name: ActorLifecycleWitnessDataSymbolV3})
}

func actorLifecycleWitnessSaveV3(x runtimeTrustedSHA256X64EmitterV1) {
	for _, register := range []int{runtimeTrustedX64RBPV1, runtimeTrustedX64RBXV1,
		runtimeTrustedX64R12V1, runtimeTrustedX64R13V1, runtimeTrustedX64R14V1} {
		x.push(register)
	}
}

func actorLifecycleWitnessRestoreReturnV3(x runtimeTrustedSHA256X64EmitterV1) {
	for _, register := range []int{runtimeTrustedX64R14V1, runtimeTrustedX64R13V1,
		runtimeTrustedX64R12V1, runtimeTrustedX64RBXV1, runtimeTrustedX64RBPV1} {
		x.pop(register)
	}
	x.gate.code = append(x.gate.code, 0xc3)
}

func actorLifecycleWitnessRequireNonzeroV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	failure string,
) {
	appendRuntimeTrustedTest64V1(x, register)
	x.gate.je(failure)
}

func actorLifecycleWitnessRequireZeroV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	failure string,
) {
	appendRuntimeTrustedTest64V1(x, register)
	x.gate.jne(failure)
}

func actorLifecycleWitnessRequireAlignedV3(
	x runtimeTrustedSHA256X64EmitterV1,
	register int,
	mask uint32,
	failure string,
) {
	x.rex(true, 0, 0, register)
	x.gate.code = append(x.gate.code, 0xf7)
	x.modRM(3, 0, register)
	x.gate.code = binary.LittleEndian.AppendUint32(x.gate.code, mask)
	x.gate.jne(failure)
}

func actorLifecycleWitnessObserveMainV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.mov32Imm(runtimeTrustedX64RAXV1, 39)
	x.gate.code = append(x.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedTest64V1(x, runtimeTrustedX64RAXV1)
	x.gate.js(failure)
	x.gate.je(failure)
	x.mov32(runtimeTrustedX64RBXV1, runtimeTrustedX64RAXV1)
	x.mov32Imm(runtimeTrustedX64RAXV1, 186)
	x.gate.code = append(x.gate.code, 0x0f, 0x05)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessAuthorityFieldsV3(
	emitter *runtimeTrustedCoordinatorEmitterV1,
	capture bool,
	failure string,
) {
	x := runtimeTrustedSHA256X64EmitterV1{gate: &emitter.gate}
	for _, field := range []struct {
		authority uint64
		own       int
		width     uint32
	}{{0, 8, 8}, {40, 16, 8}, {28, 24, 4}, {32, 32, 8}} {
		emitter.privilegedLEAV1(runtimeTrustedTargetLifecycleAuthorityV1,
			field.authority, runtimeTrustedAccessAuthorityFieldAtomicV1, field.width)
		if field.width == 4 {
			x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
		} else {
			x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
		}
		x.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
		if capture {
			if field.width == 4 {
				x.store32(runtimeTrustedX64R13V1, field.own, runtimeTrustedX64RAXV1)
			} else {
				x.store64(runtimeTrustedX64R13V1, field.own, runtimeTrustedX64RAXV1)
			}
		} else {
			if field.width == 4 {
				x.load32(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, field.own)
				appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
			} else {
				x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, field.own)
				appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
			}
			emitter.gate.jne(failure)
		}
	}
	// Acquire-recheck the full packed control after the other protected reads.
	emitter.privilegedLEAV1(runtimeTrustedTargetLifecycleAuthorityV1, 0,
		runtimeTrustedAccessAuthorityFieldAtomicV1, 8)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R11V1, 0)
	x.xor32(runtimeTrustedX64R11V1, runtimeTrustedX64R11V1)
	x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, 8)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.gate.jne(failure)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, runtimeTrustedMemrtControlActiveV1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	emitter.gate.jne(failure)
}

func actorLifecycleWitnessCanonicalFieldsV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 8)
	appendRuntimeTrustedMov64ImmV1(x, runtimeTrustedX64RDXV1, runtimeTrustedMemrtControlActiveV1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 16)
	actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
	x.load32(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 24)
	appendRuntimeTrustedCmp32V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.gate.jne(failure)
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 32)
	x.mov32Imm(runtimeTrustedX64RDXV1, 1)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessCheckFrameV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 40)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1)
	x.gate.jne(failure)
	for _, pair := range []struct{ frame, own int }{{0, 48}, {8, 56}} {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, pair.frame)
		actorLifecycleWitnessRequireNonzeroV3(x, runtimeTrustedX64RAXV1, failure)
		x.load64(runtimeTrustedX64RDXV1, runtimeTrustedX64R13V1, pair.own)
		appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
		x.gate.jne(failure)
	}
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R12V1, 48)
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RBXV1)
	x.gate.jne(failure)
}

func actorLifecycleWitnessRequireTailZeroV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	for offset := 72; offset < ActorLifecycleWitnessBytesV3; offset += 8 {
		x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, offset)
		actorLifecycleWitnessRequireZeroV3(x, runtimeTrustedX64RAXV1, failure)
	}
}

func actorLifecycleWitnessRequirePublicationV3(x runtimeTrustedSHA256X64EmitterV1, failure string) {
	x.load64(runtimeTrustedX64RAXV1, runtimeTrustedX64R13V1, 0)
	x.mov32Imm(runtimeTrustedX64RDXV1, uint32(ActorLifecycleWitnessPublishedV3))
	appendRuntimeTrustedCmp64V1(x, runtimeTrustedX64RAXV1, runtimeTrustedX64RDXV1)
	x.gate.jne(failure)
}

// ValidateActorLifecycleWitnessUnitV3 compares the entire detached source.
// It intentionally rejects final patched Code as a source preimage.
func ValidateActorLifecycleWitnessUnitV3(unit RuntimeTrustedUnitV1) error {
	return validateActorLifecycleWitnessUnitSourceV3(unit, actorLifecycleWitnessFixed05V3)
}

// ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3 accepts only the new
// complete source. The old fixed05 validator rejects it and vice versa.
func ValidateActorLifecycleCoordinatorOwnerWitnessUnitV3(unit RuntimeTrustedUnitV1) error {
	return validateActorLifecycleWitnessUnitSourceV3(unit, actorLifecycleWitnessCoordinatorOwner07V3)
}

func validateActorLifecycleWitnessUnitSourceV3(
	unit RuntimeTrustedUnitV1,
	variant actorLifecycleWitnessVariantV3,
) error {
	want, err := buildActorLifecycleWitnessSourceV3(variant)
	if err != nil {
		return err
	}
	if unit.Object == nil {
		return fmt.Errorf("Actor lifecycle witness v3 source object is absent")
	}
	actualWire, err := tobj.MarshalObject(unit.Object)
	if err != nil {
		return err
	}
	wantWire, err := tobj.MarshalObject(want.unit.Object)
	if err != nil {
		return err
	}
	actual, expected := unit, want.unit
	actual.Object, expected.Object = nil, nil
	if !bytes.Equal(actualWire, wantWire) || !reflect.DeepEqual(actual, expected) {
		return fmt.Errorf("Actor lifecycle witness v3 source unit was substituted")
	}
	return nil
}
