package linker

import (
	"bytes"
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
)

// These source tests do not patch a fixture frame, issue a role, execute an
// image, or claim child admission. They prove the genuine emitter boundary.
func TestActorRetainedNativeEntryCandidateV3UsesRealAttachBeforeChildrenAndStopsGroup(
	t *testing.T,
) {
	for _, slots := range []int{0, 2} {
		config := defaultKernelMemrtEntryConfigV1()
		selectedBefore, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(
			60,
			slots,
			config,
		)
		if err != nil {
			t.Fatal(err)
		}
		oldActor, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(60, slots, config)
		if err != nil {
			t.Fatal(err)
		}
		base, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64ActorBridgeV2(231, slots, config)
		if err != nil {
			t.Fatal(err)
		}
		entry, err := emitActorRetainedNativeEntryStubCandidateV3(231, slots, config)
		if err != nil {
			t.Fatal(err)
		}
		if kernelMemrtEntryFrameBytesV1 != 1152 || entry.preflightAt != len(base.V1.code)+2 ||
			entry.bridgeCallAt != base.ActorBridgeCallAt || entry.originalDenyAt != base.AdmissionDenyAt ||
			entry.postAttachEdgeAt != base.V1.kernelInitAt || entry.attachAt != base.AdmissionDenyAt+4 {
			t.Fatal("candidate lost actual retained frame or construction-owned phase sites")
		}
		want := bytes.Clone(base.V1.code)
		copy(
			want[entry.originalDenyAt:entry.originalDenyAt+4],
			entry.code[entry.originalDenyAt:entry.originalDenyAt+4],
		)
		copy(
			want[entry.postAttachEdgeAt-1:entry.postAttachEdgeAt+4],
			entry.code[entry.postAttachEdgeAt-1:entry.postAttachEdgeAt+4],
		)
		if !bytes.Equal(want, entry.code[:entry.baseBytes]) ||
			!bytes.Equal(base.V1.code, entry.base.code) ||
			!bytes.Equal(
				entry.code[entry.attachAt:entry.postAttachEdgeAt-1],
				base.V1.code[entry.attachAt:entry.postAttachEdgeAt-1],
			) {
			t.Fatal("unrelated baseline or genuine attach/readback/CAS bytes changed")
		}
		if err := entry.validateUnboundV3(); err != nil {
			t.Fatal(err)
		}
		for _, at := range []int{entry.captureCallAt, entry.childrenCallAt, entry.bindChildrenCallAt} {
			if entry.code[at-1] != 0xe8 || binary.LittleEndian.Uint32(entry.code[at:at+4]) != 0 {
				t.Fatal("producer CALL is not a zero source-emitted E8")
			}
		}
		if entry.code[entry.postAttachEdgeAt-1] != 0xe9 ||
			base.V1.code[entry.postAttachEdgeAt-1] != 0xe8 {
			t.Fatal("postattach hook leaves a Kernel CALL or discards a SHSTK return")
		}
		prefix := &x64.Emitter{}
		prefix.MovRaxR15()
		prefix.Emit(0x4c, 0x89, 0xf1)
		prefix.CmpRaxRcx()
		if !bytes.Equal(entry.code[entry.postAttachAt:entry.postAttachAt+len(prefix.Buf)], prefix.Buf) {
			t.Fatal("postattach block changes RSP/SSP instead of checking real attached local")
		}
		for _, edge := range []struct{ at, target int }{
			{entry.originalDenyAt, entry.preflightAt}, {entry.attachEdgeAt, entry.attachAt},
			{entry.postAttachEdgeAt, entry.postAttachAt}, {entry.admissionDenyAt, entry.fatalAt},
		} {
			got, err := actorRetainedNativeBranchTargetV3(entry.code, edge.at, 0xe9)
			if err != nil || got != edge.target {
				t.Fatal("phase edge/fatal fence reaches another source")
			}
		}
		if entry.admissionDenyAt+4 != len(entry.code) ||
			!bytes.Equal(
				entry.code[entry.normalExitAt:entry.fatalAt],
				[]byte{0xb8, 231, 0, 0, 0, 0x0f, 0x05},
			) ||
			!bytes.Equal(
				entry.code[entry.fatalAt:entry.baseBytes],
				[]byte{0xbf, 70, 0, 0, 0, 0xb8, 231, 0, 0, 0, 0x0f, 0x05},
			) ||
			!bytes.Equal(entry.code[entry.baseBytes:entry.preflightAt], []byte{0x0f, 0x0b}) {
			t.Fatal("candidate group stop/status/fallback fence is absent")
		}
		// Both existing parameter sites are changed in the candidate component;
		// no selected byte or unrelated Actor predecessor byte is changed.
		for at, value := range oldActor.V1.code {
			if at >= entry.normalExitAt+1 && at < entry.normalExitAt+5 ||
				at >= entry.fatalAt+6 && at < entry.fatalAt+10 {
				continue
			}
			if value != base.V1.code[at] {
				t.Fatal("sysExit parameter changed unrelated predecessor bytes")
			}
		}
		if binary.LittleEndian.Uint32(
			oldActor.V1.code[entry.normalExitAt+1:entry.normalExitAt+5],
		) != 60 ||
			binary.LittleEndian.Uint32(oldActor.V1.code[entry.fatalAt+6:entry.fatalAt+10]) != 60 {
			t.Fatal("old Actor predecessor stopped using its selected exit parameter")
		}
		selectedAfter, err := emitKernelMemrtRuntimeTrustEntryStubSysVUnixX64WithConfig(60, slots, config)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(selectedBefore.code, selectedAfter.code) {
			t.Fatal("candidate changed selected predecessor output")
		}
		oldFatal, err := actorRetainedNativeBranchTargetV3(
			oldActor.V1.code,
			oldActor.AdmissionDenyAt,
			0xe9,
		)
		if err != nil || oldFatal != entry.fatalAt {
			t.Fatal("old Actor denial path changed")
		}
	}
}

func TestActorRetainedNativeEntryCandidateV3RejectsWrongExitArityAndChangedPhase(t *testing.T) {
	if _, err := emitActorRetainedNativeEntryStubCandidateV3(
		60,
		0,
		defaultKernelMemrtEntryConfigV1(),
	); err == nil {
		t.Fatal("per-thread candidate exit accepted")
	}
	if _, err := emitActorRetainedNativeEntryStubCandidateV3(
		231,
		1,
		defaultKernelMemrtEntryConfigV1(),
	); err == nil {
		t.Fatal("invalid native main arity accepted")
	}
	for _, mutate := range []func(*actorRetainedNativeEntryStubCandidateV3){
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[0] ^= 1 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.captureCallAt] = 1 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.childrenCallAt] = 1 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.attachEdgeAt] ^= 1 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.postAttachEdgeAt-1] = 0xe8 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.admissionDenyAt-1] = 0x90 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.normalExitAt+1] = 60 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.fatalAt+1] = 0 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.code[e.fatalAt+6] = 60 },
		func(e *actorRetainedNativeEntryStubCandidateV3) { e.preflightAt++ },
	} {
		entry, err := emitActorRetainedNativeEntryStubCandidateV3(
			231,
			0,
			defaultKernelMemrtEntryConfigV1(),
		)
		if err != nil {
			t.Fatal(err)
		}
		mutate(&entry)
		if err := entry.validateUnboundV3(); err == nil {
			t.Fatal("changed source/fatal/phase accepted")
		}
	}
}

func TestActorRetainedNativeEntryCandidateV3RejectsOutOfCodePhaseEdge(t *testing.T) {
	entry, err := emitActorRetainedNativeEntryStubCandidateV3(
		231,
		0,
		defaultKernelMemrtEntryConfigV1(),
	)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(
		entry.code[entry.postAttachEdgeAt:entry.postAttachEdgeAt+4],
		0x7fffffff,
	)
	if err := entry.validateUnboundV3(); err == nil {
		t.Fatal("out-of-Code source phase edge accepted")
	}
}
