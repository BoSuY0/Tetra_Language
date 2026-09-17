package plir

import (
	"strings"
	"testing"
)

const rawFreedSourceV1 = `
func worker() -> Int:
    let result = raw.FreeResult.freed
    drop(result)
    return 0
func main() -> Int:
    return 0
`

func TestRawFreedV1HasExplicitInactiveOwnerBirth(t *testing.T) {
	program, err := FromCheckedProgram(checkedProgram(t, rawFreedSourceV1))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	fn := findPLIRFunction(t, program, "worker")
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("freed wrapper has no explicit lifetime: %+v", fn)
	}
	if ReleaseLifecycleIsStraightLineV1(fn) ||
		!ReleaseLifecycleHasCanonicalRawTryV1(fn, program.ReleaseDescriptorPool) {
		t.Fatal("inactive wrapper bypassed the closed raw ownership proof")
	}
}

func TestRawFreedV1RejectsForgedConstructor(t *testing.T) {
	for _, mutation := range []string{"input", "type", "output", "call", "no-produce", "no-drop"} {
		t.Run(mutation, func(t *testing.T) {
			program, err := FromCheckedProgram(checkedProgram(t, rawFreedSourceV1))
			if err != nil {
				t.Fatal(err)
			}
			for index := range program.Funcs {
				fn := &program.Funcs[index]
				if fn.Name != "worker" {
					continue
				}
				for i := range fn.Ops {
					op := &fn.Ops[i]
					if op.Kind == OpRawFreed {
						switch mutation {
						case "input":
							op.Inputs = []string{"forged_owner"}
						case "type":
							fn.ReleaseBindings[0].TypeName = "raw.Allocation"
						case "output":
							op.Outputs[0] = "local:other"
						case "call":
							op.CallTarget = "untrusted"
						case "no-produce":
							op.ReleaseUses = nil
						}
					}
					if mutation == "no-drop" && op.Kind == OpRelease {
						op.ReleaseUses = nil
					}
				}
				if verifyCanonicalRawTryReleaseV1(*fn, program.ReleaseDescriptorPool) == nil ||
					VerifyProgram(program) == nil {
					t.Fatal("forged inactive wrapper escaped ownership proof")
				}
			}
		})
	}
}

func TestRawFreedV1ParticipatesInLaterFailureCleanup(t *testing.T) {
	source := strings.Replace(rawTrySequenceSourceV1, "        let first =",
		"        let inactive = raw.FreeResult.freed\n        let first =", 1)
	program, index := rawTryProgramV1(t, source)
	fn := program.Funcs[index]
	if len(fn.CleanupPlan) == 0 || fn.CleanupPlan[0].OwnerPath != "inactive" {
		t.Fatal("inactive wrapper lifetime disappeared on the first allocation failure")
	}
}
