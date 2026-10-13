package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestIslandConditionalSourceV2(t *testing.T) {
	for _, test := range []struct{ name, types, result, held, empty string }{
		{"optional", "", "island?", "core.island_new(64)", "none"},
		{"enum", "enum Owner:\n    case empty\n    case held(island)\n",
			"Owner", "Owner.held(core.island_new(64))", "Owner.empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := test.types + `func create(flag: Bool) -> ` + test.result + `
uses alloc, islands, mem:
    unsafe:
        if flag:
            return ` + test.held + `
        return ` + test.empty + `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let held: ` + test.result + ` = create(true)
        let empty: ` + test.result + ` = create(false)
        drop(held)
        drop(empty)
        return 0
`
			checked, state := aggregateDataflowCheckedStateV1(t, source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			calls, returns := 0, 0
			for _, fn := range result.Program.Funcs {
				for _, instr := range fn.Instrs {
					for _, leaf := range instr.IslandResultPlansV2 {
						if len(leaf.Guards) == 0 {
							t.Fatal("conditional result lacks its checked guard")
						}
						if instr.Kind == ir.IRCall {
							calls++
						} else if instr.Kind == ir.IRReturn {
							returns++
						}
					}
				}
			}
			if calls != 2 || returns != 1 {
				t.Fatalf("conditional Island authority: calls=%d, returns=%d", calls, returns)
			}
		})
	}
}
