package linker

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
)

const (
	actorRetainedNativeBridgeSymbolV3       = "__rtm_actor_runtime_entry_bridge_v3"
	actorRetainedNativeCaptureSymbolV3      = "__tetra_actor_retained_main_capture_candidate_v2"
	actorRetainedNativeChildrenSymbolV3     = "__rtm_actor_children_initialize_native_v3"
	actorRetainedNativeBindChildrenSymbolV3 = "__tetra_actor_retained_main_bind_children_candidate_v2"
	actorRetainedNativeFatalMainSymbolV3    = "__rtm_actor_retained_native_fatal_main_v3"
)

// Only the actual retained-frame source constructor creates this value.
// It takes no caller patch list, frame, generation, authority or continuation.
type actorRetainedNativeEntryStubCandidateV3 struct {
	base                                                runtimeTrustEntryStubV1
	code                                                []byte
	baseBytes                                           int
	bridgeCallAt, originalDenyAt, fatalAt, normalExitAt int
	preflightAt, captureCallAt, attachEdgeAt, attachAt  int
	postAttachEdgeAt, postAttachAt                      int
	childrenCallAt, bindChildrenCallAt, admissionDenyAt int
}

// This successor owns two exact source changes. The recorded Actor denial
// reaches preattach capture, then the exact existing attach fallthrough. The
// recorded Kernel-init E8 becomes an E9 to the attached candidate block.
// It never creates or discards a SHSTK CALL return. The unchanged real attach
// and binding1->2->3->4 run before children, but Kernel READY, user main and
// inherited shutdown remain unreachable. Selected emitters are unchanged.
func emitActorRetainedNativeEntryStubCandidateV3(
	sysExit uint32,
	mainParamSlots int,
	kernelConfig kernelMemrtEntryConfigV1,
) (actorRetainedNativeEntryStubCandidateV3, error) {
	var zero actorRetainedNativeEntryStubCandidateV3
	if sysExit != 231 {
		return zero, fmt.Errorf("Actor retained entry candidate: process-wide fatal exit is required")
	}
	base, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(
		sysExit,
		mainParamSlots,
		kernelConfig,
	)
	if err != nil {
		return zero, err
	}
	fatalAt, err := actorRetainedNativeBranchTargetV3(base.V1.code, base.AdmissionDenyAt, 0xe9)
	if err != nil {
		return zero, err
	}
	var fatal []byte
	fatal = append(fatal, 0xbf)
	fatal = binary.LittleEndian.AppendUint32(fatal, 70)
	fatal = append(fatal, 0xb8)
	fatal = binary.LittleEndian.AppendUint32(fatal, sysExit)
	fatal = append(fatal, 0x0f, 0x05)
	normalExitAt := fatalAt - 7
	var normalExit []byte
	normalExit = append(normalExit, 0xb8)
	normalExit = binary.LittleEndian.AppendUint32(normalExit, sysExit)
	normalExit = append(normalExit, 0x0f, 0x05)
	attachAt := base.AdmissionDenyAt + 4
	if fatalAt < 7 || fatalAt+len(fatal) != len(base.V1.code) ||
		!bytes.Equal(base.V1.code[fatalAt:], fatal) ||
		!bytes.Equal(base.V1.code[normalExitAt:fatalAt], normalExit) ||
		attachAt+3 >= base.V1.workerAttachAt ||
		!bytes.Equal(base.V1.code[attachAt:attachAt+3], []byte{0x4d, 0x89, 0xf7}) ||
		base.V1.kernelInitAt <= base.V1.workerAttachAt+4 || base.V1.kernelInitAt+4 >= fatalAt ||
		base.V1.code[base.V1.kernelInitAt-1] != 0xe8 ||
		binary.LittleEndian.Uint32(base.V1.code[base.V1.kernelInitAt:base.V1.kernelInitAt+4]) != 0 {
		return zero, fmt.Errorf(
			"Actor retained entry candidate: exact attach/Kernel/fatal source geometry changed",
		)
	}
	e := &x64.Emitter{Buf: bytes.Clone(base.V1.code)}
	// A failed exit_group cannot fall into the appended producer block.
	e.Emit(0x0f, 0x0b)
	preflightAt := len(e.Buf)
	var failed []int
	requireNoWorker := func() {
		e.Emit(0x4d, 0x85, 0xff)
		failed = append(failed, e.JnzRel32())
	}
	checkStatus := func() { e.TestRaxRax(); failed = append(failed, e.JnzRel32()) }
	requireAttachedLocal := func() {
		e.MovRaxR15()
		e.Emit(0x4c, 0x89, 0xf1) // mov rcx,r14: actual reserved main-local row
		e.CmpRaxRcx()
		failed = append(failed, e.JnzRel32())
		e.TestRaxRax()
		failed = append(failed, e.JzRel32())
	}
	requireNoWorker()
	e.Emit(0x48, 0x89, 0xe7) // actual retained frame, not a caller fixture
	captureAt := e.CallRel32()
	checkStatus()
	requireNoWorker()
	attachEdgeAt := e.JmpRel32()
	postAttachAt := len(e.Buf)
	// The source-owned E9 arrives with the original RSP and SSP. The real
	// worker_attach/readbacks/READY CAS chain has already completed.
	requireAttachedLocal()
	childrenAt := e.CallRel32()
	checkStatus()
	requireAttachedLocal()
	bindAt := e.CallRel32()
	checkStatus()
	requireAttachedLocal()
	denyAt := e.JmpRel32()
	failed = append(failed, denyAt)
	for _, at := range failed {
		if err := x64.PatchRel32(e.Buf, at, fatalAt); err != nil {
			return zero, err
		}
	}
	if err := x64.PatchRel32(e.Buf, base.AdmissionDenyAt, preflightAt); err != nil {
		return zero, err
	}
	if err := x64.PatchRel32(e.Buf, attachEdgeAt, attachAt); err != nil {
		return zero, err
	}
	// This is a constructor-owned instruction replacement, not a V1
	// relocation or a caller-authored late native-origin patch.
	e.Buf[base.V1.kernelInitAt-1] = 0xe9
	if err := x64.PatchRel32(e.Buf, base.V1.kernelInitAt, postAttachAt); err != nil {
		return zero, err
	}
	entry := actorRetainedNativeEntryStubCandidateV3{
		base: base.V1, code: e.Buf, baseBytes: len(base.V1.code),
		bridgeCallAt: base.ActorBridgeCallAt, originalDenyAt: base.AdmissionDenyAt,
		fatalAt: fatalAt, normalExitAt: normalExitAt, preflightAt: preflightAt,
		captureCallAt: captureAt, attachEdgeAt: attachEdgeAt, attachAt: attachAt,
		postAttachEdgeAt: base.V1.kernelInitAt, postAttachAt: postAttachAt,
		childrenCallAt: childrenAt, bindChildrenCallAt: bindAt, admissionDenyAt: denyAt,
	}
	if err := entry.validateUnboundV3(); err != nil {
		return zero, err
	}
	return entry, nil
}

func (entry actorRetainedNativeEntryStubCandidateV3) validateUnboundV3() error {
	if entry.baseBytes != len(entry.base.code) || entry.baseBytes <= 0 ||
		entry.baseBytes+2 != entry.preflightAt || entry.preflightAt >= len(entry.code) ||
		!bytes.Equal(entry.code[entry.baseBytes:entry.preflightAt], []byte{0x0f, 0x0b}) ||
		entry.originalDenyAt < 1 || entry.originalDenyAt+4 > entry.baseBytes ||
		entry.attachAt != entry.originalDenyAt+4 || entry.attachAt+3 >= entry.base.workerAttachAt ||
		!bytes.Equal(entry.base.code[entry.attachAt:entry.attachAt+3], []byte{0x4d, 0x89, 0xf7}) ||
		entry.postAttachEdgeAt != entry.base.kernelInitAt ||
		entry.postAttachEdgeAt <= entry.base.workerAttachAt+4 ||
		entry.postAttachEdgeAt+4 >= entry.fatalAt || entry.postAttachAt != entry.attachEdgeAt+4 {
		return fmt.Errorf("Actor retained entry candidate: phase geometry is incomplete")
	}
	for at, want := range entry.base.code {
		if at >= entry.originalDenyAt && at < entry.originalDenyAt+4 ||
			at >= entry.postAttachEdgeAt-1 && at < entry.postAttachEdgeAt+4 {
			continue
		}
		if entry.code[at] != want {
			return fmt.Errorf("Actor retained entry candidate: unrelated baseline byte %d changed", at)
		}
	}
	for _, edge := range []struct{ at, target int }{
		{entry.originalDenyAt, entry.preflightAt}, {entry.attachEdgeAt, entry.attachAt},
		{entry.postAttachEdgeAt, entry.postAttachAt}, {entry.admissionDenyAt, entry.fatalAt},
	} {
		target, err := actorRetainedNativeBranchTargetV3(entry.code, edge.at, 0xe9)
		if err != nil || target != edge.target {
			return fmt.Errorf("Actor retained entry candidate: exact source phase edge changed")
		}
	}
	if entry.base.code[entry.postAttachEdgeAt-1] != 0xe8 ||
		binary.LittleEndian.Uint32(
			entry.base.code[entry.postAttachEdgeAt:entry.postAttachEdgeAt+4],
		) != 0 ||
		entry.captureCallAt <= entry.preflightAt || entry.captureCallAt+4 >= entry.attachEdgeAt ||
		entry.childrenCallAt <= entry.postAttachAt ||
		entry.childrenCallAt+4 >= entry.bindChildrenCallAt ||
		entry.bindChildrenCallAt+4 >= entry.admissionDenyAt ||
		entry.admissionDenyAt+4 != len(entry.code) {
		return fmt.Errorf("Actor retained entry candidate: source CALL phases changed")
	}
	for _, at := range []int{entry.captureCallAt, entry.childrenCallAt, entry.bindChildrenCallAt} {
		if at < 1 || at+4 > len(entry.code) || entry.code[at-1] != 0xe8 ||
			binary.LittleEndian.Uint32(entry.code[at:at+4]) != 0 {
			return fmt.Errorf("Actor retained entry candidate: producer CALL is not unbound")
		}
	}
	if entry.fatalAt < 7 || entry.fatalAt+12 != entry.baseBytes ||
		entry.normalExitAt != entry.fatalAt-7 ||
		!bytes.Equal(
			entry.code[entry.normalExitAt:entry.fatalAt],
			[]byte{0xb8, 231, 0, 0, 0, 0x0f, 0x05},
		) ||
		!bytes.Equal(
			entry.code[entry.fatalAt:entry.baseBytes],
			[]byte{0xbf, 70, 0, 0, 0, 0xb8, 231, 0, 0, 0, 0x0f, 0x05},
		) {
		return fmt.Errorf("Actor retained entry candidate: process-wide fatal fence changed")
	}
	return nil
}

func actorRetainedNativeBranchTargetV3(code []byte, at int, opcode byte) (int, error) {
	if at < 1 || at+4 > len(code) || code[at-1] != opcode {
		return 0, fmt.Errorf("Actor retained entry candidate: exact source edge is not bounded")
	}
	target := int64(at) + 4 + int64(int32(binary.LittleEndian.Uint32(code[at:at+4])))
	if target < 0 || target >= int64(len(code)) {
		return 0, fmt.Errorf("Actor retained entry candidate: source edge is outside Code")
	}
	return int(target), nil
}
