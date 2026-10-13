//go:build linux && amd64

package memrt

import (
	"fmt"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

type actorDomainMutationForTest struct {
	name, target string
	offset       int32
	value        uint64
	fatal        bool
}

func TestLinuxX64ActorTaskDomainRejectsSubstitution(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	for _, task := range []bool{false, true} {
		for _, closing := range []bool{false, true} {
			for _, mutation := range actorDomainMutationsForTest(task, closing) {
				name := fmt.Sprintf("task-%v-close-%v/%s", task, closing, mutation.name)
				t.Run(name, func(t *testing.T) {
					main := actorTypedOwnerBindMainForTest(t, root, nil,
						func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
							emitActorDomainRejectionForTest(
								e, relocs, done, task, closing, mutation,
							)
						})
					path := linkMemoryRuntimeObjectsForTest(
						t, "actor-reject", main, full, maintenance,
					)
					if !mutation.fatal {
						runLifecycleConcurrentRoundForTest(t, path, 0)
						return
					}
					output, runErr := exec.Command(path).CombinedOutput()
					exitErr, ok := runErr.(*exec.ExitError)
					if !ok || exitErr.ExitCode() != int(runtimeabi.MemoryRuntimeV2FatalExitCode) {
						t.Fatalf("tamper run = %v, output=%q", runErr, output)
					}
					want, _ := runtimeabi.MemoryRuntimeV2DomainFatalMessage(
						runtimeabi.MemoryRuntimeV2DomainCloseOwnerFatalDiagnosticCode,
					)
					if string(output) != want {
						t.Fatalf("tamper output = %q, want %q", output, want)
					}
				})
			}
		}
	}
}

func actorDomainMutationsForTest(task, closing bool) []actorDomainMutationForTest {
	variant, digest := uint64(1), int32(832)
	state := uint64(2)
	if task {
		variant, digest, state = 0, 864, 7
	}
	if closing {
		state = 14
	}
	tests := []actorDomainMutationForTest{
		{"actor-unbound", "directory", linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset, 8, false},
		{"runtime-unbound", "directory",
			linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset, 1, false},
		{"entry-state", "actor-entry", 0, uint64(1)<<32 | 1, false},
		{"entry-epoch", "actor-entry", 0, uint64(2)<<32 | 2, false},
		{"entry-mask", "actor-entry", 8, uint64(2) << 32, false},
		{"entry-null", "actor-entry", 16, 0, false},
		{"entry-interior", "actor-entry", 16, 1, false},
		{"entry-overflow", "actor-entry", 16, ^uint64(63), false},
		{"entry-arena-generation", "actor-entry", 24, 7, false},
		{"entry-stride", "actor-entry", 32, uint64(512)<<32 | 3670016, false},
		{"entry-count", "actor-entry", 40, uint64(8)<<32 | 4095, false},
		{"entry-state-offset", "actor-entry", 40, 4096, false},
		{"entry-pair-offset", "actor-entry", 48, uint64(16) << 32, false},
		{"entry-digest", "actor-entry", 64, 0, false},
		{"runtime-quiescing", "row", 0, uint64(2)<<32 | 3, false},
		{"runtime-generation", "row", 8, 7, false},
		{"runtime-integrated-digest", "row", 32, 0, false},
		{"runtime-domain-closing", "domain", 0, uint64(2)<<32 | 3, false},
		{"runtime-authority-state", "authority", 0, uint64(2)<<32 | 3, false},
		{"runtime-authority-domain", "authority", 8, 0, false},
		{"slot-truncated-generation", "actor-row", 0, 11, closing},
		{"slot-variant", "actor-row", 280, variant, closing},
		{"slot-reserved-flags", "actor-row", 280, 2, closing},
		{"lifecycle-generation", "actor-row", 8, 1, false},
		{"lifecycle-ready", "actor-row", 8, uint64(41)<<16 | 2, false},
		{"union-generation", "actor-row", 648, 11, false},
		{"union-epoch", "actor-row", 640, state, false},
		{"union-state", "actor-row", 640, uint64(3)<<8 | 255, false},
		{"union-interior-ref", "actor-row", 656, 127, false},
		{"union-remote-ref", "actor-row", 656, uint64(1)<<32 | 128, false},
		{"union-ref-generation", "actor-row", 664, 11, false},
	}
	for word := int32(0); word < 4; word++ {
		tests = append(tests, actorDomainMutationForTest{
			fmt.Sprintf("union-digest-%d", word), "actor-row", digest + 8*word, 0, false,
		})
	}
	if closing {
		tests = append(tests,
			actorDomainMutationForTest{"pair-domain", "actor-row", 464, 0, true},
			actorDomainMutationForTest{"pair-authority", "actor-row", 472, 0, true},
			actorDomainMutationForTest{"typed-root", "actor-row", 40, 1, false},
			actorDomainMutationForTest{"slot-route", "actor-row", 200, 1, false},
			actorDomainMutationForTest{"union-requested", "actor-row", 640, 3<<8 | 13, false},
		)
		allocationOffset := int32(696)
		if task {
			allocationOffset = 688
			tests = append(tests,
				actorDomainMutationForTest{"result-ready", "actor-row", 360, 5<<8 | 2, false},
				actorDomainMutationForTest{"result-epoch", "actor-row", 360, 4, false},
				actorDomainMutationForTest{"result-reserved", "actor-row", 360, 5<<8 | 68, false},
			)
		} else {
			for _, offset := range []int32{16, 48, 80, 88} {
				tests = append(tests, actorDomainMutationForTest{
					fmt.Sprintf("actor-root-%d", offset), "actor-row", offset, 1, false,
				})
			}
			tests = append(tests,
				actorDomainMutationForTest{
					"cleanup-unclaimed", "actor-row", 8, 41<<16 | 0x1c7, false,
				},
				actorDomainMutationForTest{
					"cleanup-worker", "actor-row", 8, 41<<16 | 65<<9 | 0x1c7, false,
				},
			)
		}
		tests = append(tests, actorDomainMutationForTest{
			"live-allocation-record", "actor-row", allocationOffset, 1, false,
		})
	}
	if !task {
		tests = append(tests, actorDomainMutationForTest{
			"actor-reserved-tail", "actor-row", 864, 1, false,
		})
	}
	return tests
}

func emitActorDomainRejectionForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int,
	task, closing bool, mutation actorDomainMutationForTest,
) {
	const ordinal = 127
	emitActorDomainRowForTest(e, task, ordinal, true, false)
	if closing {
		emitActorDomainOpenForTest(e, relocs, task, ordinal)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20, done)
		emitActorDomainSavePairForTest(e)
		emitActorDomainRowForTest(e, task, ordinal, true, true)
	}
	emitActorDomainMutationAddressForTest(e, mutation, ordinal)
	e.MovRaxFromRdiDisp(0)
	e.MovMem64RspDispRax(88)
	e.MovRaxImm64(mutation.value)
	e.MovMem64RdiDispRax(0)
	if closing {
		emitActorDomainCloseForTest(e, relocs, task, ordinal)
	} else {
		emitActorDomainOpenForTest(e, relocs, task, ordinal)
	}
	if mutation.fatal {
		emitLifecycleFailureForTest(e, 21, done)
		return
	}
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 22, done)
	if !closing {
		e.Emit(0x48, 0x09, 0xca) // or rdx, rcx: failed open must zero both outputs
		e.TestRdxRdx()
		emitChildRequireEqualForTest(e, 23, done)
	}
	emitActorDomainMutationAddressForTest(e, mutation, ordinal)
	e.MovRaxFromRspDisp(88)
	e.MovMem64RdiDispRax(0)
	emitActorDomainPairForTest(e, ordinal, !closing, done)
	emitActorDomainUnlockedForTest(e, done)
	if !closing {
		emitActorDomainOpenForTest(e, relocs, task, ordinal)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 24, done)
		emitActorDomainSavePairForTest(e)
	}
	emitActorDomainCloseForTest(e, relocs, task, ordinal)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 25, done)
	emitActorDomainPairForTest(e, ordinal, true, done)
	emitActorDomainUnlockedForTest(e, done)
}

func emitActorDomainMutationAddressForTest(
	e *x64.Emitter, mutation actorDomainMutationForTest, ordinal uint32,
) {
	switch mutation.target {
	case "actor-row":
		emitActorDomainRowAddressForTest(e, ordinal)
	case "actor-entry":
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset +
			linuxX64MemoryTypedOwnerDirectoryEntriesOffset)
	default:
		emitActorBindMutationAddressForTest(e, &actorBindMutationForTest{
			target: mutation.target, offset: mutation.offset,
		})
		return
	}
	e.AddRdiImm32(mutation.offset)
}

func emitActorDomainUnlockedForTest(e *x64.Emitter, done *[]int) {
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	emitDomainCmpDwordAtRdi(e, linuxX64MemoryRootWorkerRegistryLockOffset, 0)
	emitChildRequireEqualForTest(e, 26, done)
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryControlOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<32|1)
	e.Emit(0x48, 0x39, 0xd0)
	emitChildRequireEqualForTest(e, 27, done)
}
