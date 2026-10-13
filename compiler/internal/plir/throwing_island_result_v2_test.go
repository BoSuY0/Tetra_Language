package plir

import (
	"strings"
	"testing"
)

const throwingIslandTryPLIRSourceV2 = `
struct Box:
    owner: island
func make(fail: Bool) -> Box throws Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        if fail:
            throw 1
        return box
func inspect(fail: Bool) -> Int throws Int
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let box: Box = try make(fail)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        return bytes[0]
func main() -> Int:
    return 0
`

func TestThrowingIslandTryReleaseEdgesV2(t *testing.T) {
	for _, mutation := range []string{"none", "error-birth", "error-use", "guard-cleanup"} {
		t.Run(mutation, func(t *testing.T) {
			program := cleanupPlanCanonicalProgram(t, throwingIslandTryPLIRSourceV2)
			fn := findFunction(t, program, "inspect")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("quarantined Island try: %+v", fn.ReleaseUnsupported)
			}
			call, failure, _ := tryOutcomeBlocksV1(t, &fn)
			callID := fn.Blocks[call].Ops[len(fn.Blocks[call].Ops)-1]
			throwID := fn.Blocks[failure].Ops[0]
			var birth ReleaseUseV1
			for _, op := range fn.Ops {
				if op.ID == callID {
					for _, use := range op.ReleaseUses {
						if use.Role == ReleaseUseProduce {
							birth = use
						}
					}
				}
			}
			if birth.BindingID == "" {
				t.Fatal("missing success owner birth")
			}
			guard := -1
			for index, action := range fn.CleanupPlan {
				if action.Block != fn.Blocks[failure].ID {
					continue
				}
				if strings.HasPrefix(action.OwnerPath, "box.") {
					t.Fatal("failed call owns its success result")
				}
				if action.OwnerPath == "guard" {
					guard = index
				}
			}
			if guard < 0 {
				t.Fatal("failed call does not release its preexisting Island")
			}
			for index := range fn.Ops {
				if fn.Ops[index].ID != throwID {
					continue
				}
				switch mutation {
				case "error-birth":
					fn.Ops[index].ReleaseUses = append(fn.Ops[index].ReleaseUses, birth)
				case "error-use":
					fn.Ops[index].Inputs = append(fn.Ops[index].Inputs, "box.owner")
				}
			}
			if mutation == "guard-cleanup" {
				fn.CleanupPlan = append(fn.CleanupPlan[:guard], fn.CleanupPlan[guard+1:]...)
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn,
				releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("Island try release verification: %v", err)
			}
		})
	}
}
