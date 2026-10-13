package plir

import "testing"

func TestIslandResetReturnMaterializesSuccessorValue(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func advance(owner: consume island) -> island
uses islands, mem:
    unsafe:
        return core.island_reset(owner)

func main() -> Int:
    return 0
`)
	fn := findPLIRFunction(t, prog, "advance")
	input := releaseBindingForValue(t, fn, valueID(ValueParam, "owner"))
	output := releaseBindingForValue(t, fn, valueID(ValueLocal, "$return"))
	if input.ID == output.ID {
		t.Fatal("reset reused its predecessor release binding")
	}
	requireReleaseRoleForBinding(t, fn, input.ID, ReleaseUseConsume)
	requireReleaseRoleForBinding(t, fn, output.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, fn, output.ID, ReleaseUseTransfer)
	if err := VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	for i := range prog.Funcs {
		if prog.Funcs[i].Name != "advance" {
			continue
		}
		for j, value := range prog.Funcs[i].Values {
			if value.ID == output.ValueID {
				prog.Funcs[i].Values = append(prog.Funcs[i].Values[:j], prog.Funcs[i].Values[j+1:]...)
				if err := VerifyProgram(prog); err == nil {
					t.Fatal("reset return without its successor value was accepted")
				}
				return
			}
		}
	}
	t.Fatal("reset return value was not materialized")
}
