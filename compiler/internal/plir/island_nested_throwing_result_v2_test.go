package plir

import (
	"strings"
	"testing"
)

const nestedThrowingIslandTryPLIRSourceV2 = `enum Inner:
    case empty
    case held(island)
enum Failure:
    case failed
func make(which: Int, fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail && which == 0:
            throw Failure.failed
        if which == 0:
            return none
        let value: Inner? = Inner.held(core.island_new(64))
        if fail:
            throw Failure.failed
        return value
func inspect(which: Int, fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let prior: island = core.island_new(32)
        let value: Inner? = try make(which, fail)
        drop(value)
        drop(prior)
        return 0
func main() -> Int:
    return 0
`

func TestNestedThrowingIslandTryReleaseEdgesV2(t *testing.T) {
	for _, mutation := range []string{
		"none", "error-birth", "error-read", "missing-call-birth", "missing-prior-cleanup",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := cleanupPlanCanonicalProgram(t, nestedThrowingIslandTryPLIRSourceV2)
			fn := findFunction(t, program, "inspect")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("nested throwing result quarantined: %+v", fn.ReleaseUnsupported)
			}
			call, failure, _ := tryOutcomeBlocksV1(t, &fn)
			callID := fn.Blocks[call].Ops[len(fn.Blocks[call].Ops)-1]
			throwID := fn.Blocks[failure].Ops[0]
			results := map[string]bool{}
			for _, binding := range fn.ReleaseBindings {
				if strings.HasPrefix(binding.ValueID, "local:value.") {
					results[binding.ID] = true
				}
			}
			if len(results) != 1 {
				t.Fatalf("nested try result bindings = %+v", fn.ReleaseBindings)
			}
			var birth ReleaseUseV1
			for _, op := range fn.Ops {
				if op.ID == callID {
					for _, use := range op.ReleaseUses {
						if results[use.BindingID] && use.Role == ReleaseUseProduce {
							birth = use
						}
					}
				}
				if op.ID == throwID {
					for _, use := range op.ReleaseUses {
						if results[use.BindingID] {
							t.Fatal("failed call published its nested success result")
						}
					}
				}
			}
			if birth.BindingID == "" {
				t.Fatal("nested result lacks success-edge birth")
			}
			priorCleanup := -1
			for index, action := range fn.CleanupPlan {
				if action.Block != fn.Blocks[failure].ID {
					continue
				}
				if strings.HasPrefix(action.OwnerPath, "value.") {
					t.Fatal("failed call releases an unpublished nested result")
				}
				if action.OwnerPath == "prior" {
					priorCleanup = index
				}
			}
			if priorCleanup < 0 {
				t.Fatal("failed call lacks prior-owner cleanup")
			}
			for index := range fn.Ops {
				op := &fn.Ops[index]
				if mutation == "error-birth" && op.ID == throwID {
					op.ReleaseUses = append(op.ReleaseUses, birth)
				}
				if mutation == "error-read" && op.ID == throwID {
					op.Inputs = append(op.Inputs, "local:value.value.held.0")
				}
				if mutation == "missing-call-birth" && op.ID == callID {
					for useIndex, use := range op.ReleaseUses {
						if use.BindingID == birth.BindingID && use.Role == birth.Role {
							op.ReleaseUses = append(op.ReleaseUses[:useIndex], op.ReleaseUses[useIndex+1:]...)
							break
						}
					}
				}
			}
			if mutation == "missing-prior-cleanup" {
				fn.CleanupPlan = append(fn.CleanupPlan[:priorCleanup], fn.CleanupPlan[priorCleanup+1:]...)
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				fn, releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("nested throwing try proof = %v", err)
			}
		})
	}
}
