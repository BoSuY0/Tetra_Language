//go:build linux && amd64

package memrt

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func actorBindingQueryFixtureV1(
	t *testing.T, root maintenanceRootProbeForTest,
) *tobj.Object {
	t.Helper()
	object, err := BuildLinuxX64ActorBindingQueryObject()
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	// Only the root acquisition is test instrumentation. Production selection
	// remains denied. The ownership query body is the production emitter.
	emitActorBindingQueryV1(actorBindingQueryEmitterV1{e: e, loadRoot: func() {
		emitMaintenanceLoadExactRootForTest(e, &relocs, root)
	}})
	object.Code, object.Relocs = e.Buf, relocs
	return object
}

func TestLinuxX64ActorBindingQueryV1(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, task := range []bool{false, true} {
		for _, ordinal := range []uint32{0, 127, 4095} {
			t.Run(fmt.Sprintf("task-%v-row-%d", task, ordinal), func(t *testing.T) {
				main := actorTypedOwnerBindMainForTest(t, root, nil,
					func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
						emitActorQuerySetupForTest(e, relocs, done, task, ordinal)
						for n := 0; n < 32; n++ {
							emitActorQueryCallForTest(e, relocs, task, ordinal, nil)
							emitLifecycleStatusCheckForTest(e,
								runtimeabi.MemoryRuntimeV2StatusOK, 40, done)
						}
						emitActorQuerySnapshotForTest(e, ordinal, false, done)
						emitActorDomainUnlockedForTest(e, done)
						emitActorDomainCloseForTest(e, relocs, task, ordinal)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusOK, 41, done)
						emitActorQueryCallForTest(e, relocs, task, ordinal, nil)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusStaleHandle, 42, done)
						emitActorDomainUnlockedForTest(e, done)
					})
				path := linkMemoryRuntimeObjectsForTest(t, "actor-query", main, full, maintenance, query)
				runLifecycleConcurrentRoundForTest(t, path, 0)
			})
		}
	}
}

type actorQueryMutationForTest struct {
	name, target string
	offset       int32
	value        uint64
	status       runtimeabi.MemoryRuntimeV2StatusCode
}

func TestLinuxX64ActorBindingQueryRejectsV1(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	query := actorBindingQueryFixtureV1(t, root)
	for _, task := range []bool{false, true} {
		for _, mutation := range actorQueryMutationsV1(task) {
			t.Run(fmt.Sprintf("task-%v/%s", task, mutation.name), func(t *testing.T) {
				const ordinal = 127
				main := actorTypedOwnerBindMainForTest(t, root, nil,
					func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
						emitActorQuerySetupForTest(e, relocs, done, task, ordinal)
						if mutation.target != "argument" {
							emitActorQueryMutationAddressForTest(e, mutation, ordinal)
							e.MovRaxFromRdiDisp(0)
							e.MovMem64RspDispRax(88)
							e.MovRaxImm64(mutation.value)
							e.MovMem64RdiDispRax(0)
						}
						emitActorQueryCallForTest(e, relocs, task, ordinal, &mutation)
						emitLifecycleStatusCheckForTest(e, mutation.status, 50, done)
						if mutation.target != "argument" {
							emitActorQueryMutationAddressForTest(e, mutation, ordinal)
							e.MovRaxFromRspDisp(88)
							e.MovMem64RdiDispRax(0)
						}
						emitActorQuerySnapshotForTest(e, ordinal, false, done)
						emitActorDomainUnlockedForTest(e, done)
						emitActorQueryCallForTest(e, relocs, task, ordinal, nil)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusOK, 51, done)
						emitActorDomainCloseForTest(e, relocs, task, ordinal)
						emitLifecycleStatusCheckForTest(e,
							runtimeabi.MemoryRuntimeV2StatusOK, 52, done)
					})
				path := linkMemoryRuntimeObjectsForTest(t, "query-reject", main, full, maintenance, query)
				runLifecycleConcurrentRoundForTest(t, path, 0)
			})
		}
	}
}

func emitActorQuerySetupForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int, task bool, ordinal uint32,
) {
	emitActorDomainRowForTest(e, task, ordinal, true, false)
	emitActorDomainOpenForTest(e, relocs, task, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 30, done)
	emitActorDomainSavePairForTest(e)
	emitLifecycleMmapForTest(e, 32768)
	emitLifecycleMmapCheckForTest(e, 31, done)
	e.MovMem64RspDispRax(80)
	emitActorQuerySnapshotForTest(e, ordinal, true, done)
}

func emitActorQueryCallForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, task bool, ordinal uint32,
	mutation *actorQueryMutationForTest,
) {
	emitActorDomainRowAddressForTest(e, ordinal)
	emitTestMovRegReg(e, testRegR9, testRegRdi)
	emitTestMovRegRsp(e, testRegRdi, 96)
	emitTestMovRegRsp(e, testRegRsi, 104)
	kind := runtimeabi.MemoryDomainOwnerActorV2
	if task {
		kind = runtimeabi.MemoryDomainOwnerTaskV2
	}
	e.MovEdxImm32(uint32(kind))
	emitTestMovRegImm64(e, testRegRcx, uint64(ordinal)+1)
	emitTestMovRegImm64(e, testRegR8, actorDomainGenerationForTest)
	e.MovRaxImm64(actorBindGenerationForTest)
	e.MovMem64RspDispRax(0)
	if mutation != nil && mutation.target == "argument" {
		if mutation.offset == 6 {
			e.MovRaxImm64(mutation.value)
			e.MovMem64RspDispRax(0)
		} else {
			registers := []byte{testRegRdi, testRegRsi, testRegRdx, testRegRcx, testRegR8, testRegR9}
			emitTestMovRegImm64(e, registers[mutation.offset], mutation.value)
		}
	}
	emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1)
}

func emitActorQueryMutationAddressForTest(
	e *x64.Emitter, mutation actorQueryMutationForTest, ordinal uint32,
) {
	switch mutation.target {
	case "child-domain", "child-authority":
		e.MovRaxFromRspDisp(96)
		e.Emit(0x89, 0xc0)
		e.SubEaxImm32(1)
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		if mutation.target == "child-domain" {
			e.ShlRaxImm8(7)
			e.AddRaxImm32(4096)
			e.MovRdxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
		} else {
			e.ShlRaxImm8(6)
			e.MovRdxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
		}
		e.AddRaxRdx()
		e.MovRdiRax()
	case "root":
		emitTestMovRegReg(e, testRegRdi, testRegR15)
	case "domain-header":
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
		e.MovRdiRax()
	default:
		emitActorDomainMutationAddressForTest(e, actorDomainMutationForTest{
			target: mutation.target, offset: mutation.offset,
		}, ordinal)
		return
	}
	e.AddRdiImm32(mutation.offset)
}

// Compare the complete root, domain header, both owner rows and both queried
// child records. This catches telemetry, counters, publication or lock leaks.
func emitActorQuerySnapshotForTest(
	e *x64.Emitter, ordinal uint32, save bool, done *[]int,
) {
	offset := int32(0)
	for _, region := range []struct {
		target string
		bytes  int32
	}{
		{"root", linuxX64MemoryRootBytes}, {"domain-header", 4096},
		{"actor-row", 896}, {"row", 64}, {"child-domain", 128}, {"child-authority", 64},
		{"domain", 128}, {"authority", 64},
	} {
		emitActorQueryMutationAddressForTest(e, actorQueryMutationForTest{target: region.target}, ordinal)
		emitTestMovRegReg(e, testRegRsi, testRegRdi)
		emitTestMovRegRsp(e, testRegRdi, 80)
		e.AddRdiImm32(offset)
		e.MovEcxImm32(uint32(region.bytes))
		if save {
			e.Emit(0xf3, 0xa4) // rep movsb
		} else {
			e.Emit(0xf3, 0xa6) // repe cmpsb
			matched := e.JzRel32()
			emitLifecycleFailureForTest(e, 60, done)
			patchMemoryRuntimeJump(e, matched, len(e.Buf))
		}
		offset += region.bytes
	}
}
