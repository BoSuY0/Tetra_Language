//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime/trustedunits"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type actorRuntimeRootBootstrapCaseV2 uint8

const (
	actorRuntimeRootSuccessV2 actorRuntimeRootBootstrapCaseV2 = iota
	actorRuntimeRootOpenFailureV2
	actorRuntimeRootActorFailureV2
)

// This is the real Memory domain-open and typed-owner binder. Only process
// root acquisition and the pre-existing bound Runtime arena are test-only
// setup; a selected V2 entry stub must supply those trusted origins. The
// producer itself claims row 2, opens handle 3 and binds the Actor mapping.
func TestLinuxX64ActorRuntimeRootBootstrapV2RealMemory(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	producer, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, task := range []bool{false, true} {
		t.Run(fmt.Sprintf("task-%v", task), func(t *testing.T) {
			main := actorRuntimeRootBootstrapMainV2(t, root, actorRuntimeRootSuccessV2, task)
			path := linkMemoryRuntimeObjectsForTest(
				t, "actor-runtime-root-bootstrap", main, full, maintenance, stage, producer, query,
			)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

// A rejected Memory domain_open must retire row 2 and burn the stage guard.
// The actual Memory provider, not an oracle, returns this rejection.
func TestLinuxX64ActorRuntimeRootBootstrapV2OpenRollback(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	producer, err := trustedunits.BuildActorTaskOwnerBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	main := actorRuntimeRootBootstrapMainV2(t, root, actorRuntimeRootOpenFailureV2, false)
	path := linkMemoryRuntimeObjectsForTest(
		t, "actor-runtime-open-rollback", main, full, maintenance, stage, producer,
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

// The actor call is deliberately replaced by a test-only rejection oracle.
// This checks the stage's rollback of a REAL Memory handle-3 domain. It does
// not claim the production Actor producer can fail after an authenticated
// Memory bind or that the oracle is an accepted RTM-v2 target.
func TestLinuxX64ActorRuntimeRootBootstrapV2ActorRollback(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	stage, err := trustedunits.BuildActorRuntimeRootBootstrapObjectV2()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	main := actorRuntimeRootBootstrapMainV2(t, root, actorRuntimeRootActorFailureV2, false)
	path := linkMemoryRuntimeObjectsForTest(
		t, "actor-runtime-actor-rollback", main, full, maintenance, stage,
		actorRuntimeRejectOracleV2(t),
	)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func actorRuntimeRootBootstrapMainV2(
	t *testing.T, root maintenanceRootProbeForTest,
	mode actorRuntimeRootBootstrapCaseV2, task bool,
) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitMaintenanceLoadExactRootForTest(e, &relocs, root)
	emitTestMovRegReg(e, testRegR15, testRegRax)
	runtimeShape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
	)
	if !ok {
		t.Fatal("Runtime owner shape absent")
	}
	emitLifecycleMmapForTest(e, runtimeShape.ArenaBytes)
	emitLifecycleMmapCheckForTest(e, 2, &done)
	emitTestMovRegReg(e, testRegR12, testRegRax)
	// The V1 combined entry has already made the Runtime arena and row 0.
	// This fixture supplies the same bound arena. Row 2 remains FREE until
	// the tested V2 stage claims it.
	for ordinal := uint32(0); ordinal < runtimeabi.RuntimeDomainOwnerSlotCountV1; ordinal++ {
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.MovMem32RdiDispImm32(
			int32(ordinal*runtimeabi.RuntimeDomainOwnerSlotBytesV1+4),
			int32(ordinal),
		)
	}
	emitActorBindDescriptorForTest(e, runtimeShape, testRegR12, 1)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &done)
	emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegImm64(e, testRegRsi, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
	if mode == actorRuntimeRootOpenFailureV2 {
		emitTestMovRegImm64(e, testRegRdi, 0x7fff_ffff_0000_0001)
	}
	emitTestMovRegReg(e, testRegRdx, testRegR12)
	emitTestMovRegImm64(e, testRegRcx, actorBindGenerationForTest)
	emitRuntimeCallForTest(e, &relocs, trustedunits.ActorRuntimeRootBootstrapSymbolV2)
	if mode == actorRuntimeRootSuccessV2 {
		e.TestRaxRax()
		validBase := e.JnzRel32()
		emitLifecycleFailureForTest(e, 4, &done)
		patchMemoryRuntimeJump(e, validBase, len(e.Buf))
		emitTestMovRegReg(e, testRegR13, testRegRax)
		actorRuntimeRequireRowV2(t, e, mode, &done)
		actorShape, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
			runtimeabi.MemoryTypedOwnerResolverActorTaskV2, actorBindGenerationForTest,
		)
		if !ok {
			t.Fatal("Actor/Task owner shape absent")
		}
		emitActorBindDescriptorForTest(e, actorShape, testRegR13, actorBindGenerationForTest)
		emitActorBindPublicationCheckForTest(e, true, &done)
		for _, ordinal := range []uint32{0, 4095} {
			emitActorDomainRowAddressForTest(e, ordinal)
			e.MovRaxFromRdiDisp(512)
			e.CmpRaxImm32(1)
			validWaiter := e.JzRel32()
			emitLifecycleFailureForTest(e, 5, &done)
			patchMemoryRuntimeJump(e, validWaiter, len(e.Buf))
		}
		const ordinal = uint32(127)
		emitActorQuerySetupForTest(e, &relocs, &done, task, ordinal)
		emitActorQueryCallForTest(e, &relocs, task, ordinal, nil)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 6, &done)
		emitActorQuerySnapshotForTest(e, ordinal, false, &done)
		emitActorDomainUnlockedForTest(e, &done)
		emitActorDomainCloseForTest(e, &relocs, task, ordinal)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 7, &done)
	} else {
		e.TestRaxRax()
		failed := e.JzRel32()
		emitLifecycleFailureForTest(e, 8, &done)
		patchMemoryRuntimeJump(e, failed, len(e.Buf))
		actorRuntimeRequireRowV2(t, e, mode, &done)
		emitActorBindPublicationCheckForTest(e, false, &done)
		// A second call cannot open a second domain or bind a second mapping.
		emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
		emitTestMovRegImm64(e, testRegRsi, runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
		emitTestMovRegReg(e, testRegRdx, testRegR12)
		emitTestMovRegImm64(e, testRegRcx, actorBindGenerationForTest)
		emitRuntimeCallForTest(e, &relocs, trustedunits.ActorRuntimeRootBootstrapSymbolV2)
		e.TestRaxRax()
		stillFailed := e.JzRel32()
		emitLifecycleFailureForTest(e, 9, &done)
		patchMemoryRuntimeJump(e, stillFailed, len(e.Buf))
		actorRuntimeRequireRowV2(t, e, mode, &done)
	}
	emitMaintenanceTestEpilogue(e, done)
	main := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	main.RequirementProfile = &profile
	return main
}

func actorRuntimeRequireRowV2(
	t *testing.T, e *x64.Emitter, mode actorRuntimeRootBootstrapCaseV2, done *[]int,
) {
	active := mode == actorRuntimeRootSuccessV2
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.AddRdiImm32(128)
	state := int32(3) // failed Actor bind leaves a closed QUIESCING row
	if active {
		state = 2
	} else if mode == actorRuntimeRootOpenFailureV2 {
		state = 4 // rejected open retires the claimed row
	}
	emitDomainCmpDwordAtRdi(e, 0, state)
	validState := e.JzRel32()
	emitLifecycleFailureForTest(e, 10, done)
	patchMemoryRuntimeJump(e, validState, len(e.Buf))
	e.MovRaxFromRdiDisp(8)
	emitDomainMovRdxImm64(e, actorBindGenerationForTest)
	e.CmpRaxRdx()
	validGeneration := e.JzRel32()
	emitLifecycleFailureForTest(e, 11, done)
	patchMemoryRuntimeJump(e, validGeneration, len(e.Buf))
	digest := actorRuntimeRootRowDigestV2(t)
	for word := 0; word < 4; word++ {
		e.MovRaxFromRdiDisp(int32(32 + word*8))
		emitDomainMovRdxImm64(e, binary.LittleEndian.Uint64(digest[word*8:word*8+8]))
		e.CmpRaxRdx()
		validDigest := e.JzRel32()
		emitLifecycleFailureForTest(e, 13, done)
		patchMemoryRuntimeJump(e, validDigest, len(e.Buf))
	}
	for _, offset := range []int32{16, 24} {
		e.MovRaxFromRdiDisp(offset)
		e.TestRaxRax()
		var valid int
		if active {
			valid = e.JnzRel32()
		} else {
			valid = e.JzRel32()
		}
		emitLifecycleFailureForTest(e, 12, done)
		patchMemoryRuntimeJump(e, valid, len(e.Buf))
	}
	if active {
		e.MovRaxFromRdiDisp(16)
		emitTestMovRegReg(e, testRegR14, testRegRax)
		e.MovRaxFromRdiDisp(24)
		emitTestMovRegReg(e, testRegRbx, testRegRax)
	}
}

func actorRuntimeRejectOracleV2(t *testing.T) *tobj.Object {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.MovRaxImm64(actorBindGenerationForTest)
	e.CmpRaxRdi()
	valid := e.JzRel32()
	e.MovEaxImm32(70)
	e.Ret()
	patchMemoryRuntimeJump(e, valid, len(e.Buf))
	e.XorEaxEax()
	e.Ret()
	return &tobj.Object{
		Target: "linux-x64", Module: "__actor_runtime_reject_oracle_test",
		RequirementProfile: &profile,
		Code:               e.Buf,
		Symbols: []tobj.Symbol{{
			Name:         trustedunits.ActorTaskOwnerBootstrapSymbolV2,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true, ParamSlots: 1, ReturnSlots: 1,
		}},
	}
}

func actorRuntimeRootRowDigestV2(t *testing.T) [32]byte {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64", tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range profile.Rows {
		if row.Kind == tobj.ObjectContractActorRuntimeIntegratedV1 {
			return row.Digest
		}
	}
	t.Fatal("missing kind-32 digest")
	return [32]byte{}
}
