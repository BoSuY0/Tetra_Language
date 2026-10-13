package lower

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestCanonicalReleaseIRRejectsAlteredSumGuardV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{"enum", `enum Owner:
    case empty
    case bytes([]u8)
func make() -> Owner uses alloc, mem:
    return Owner.bytes(core.make_u8(3))
func main() -> Int uses alloc, mem:
    let value: Owner = make()
    drop(value)
    return 0
`},
		{"optional", `func make() -> []u8? uses alloc, mem:
    return core.make_u8(3)
func main() -> Int uses alloc, mem:
    let value: []u8? = make()
    drop(value)
    return 0
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, test.source, true)
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			for _, fn := range result.Program.Funcs {
				if fn.Name != "main" {
					continue
				}
				proof := schedule.function(fn.Name)
				if err := proof.validateIR(fn); err != nil {
					t.Fatal(err)
				}
				for i, instr := range fn.Instrs {
					if i < 5 || instr.Kind != ir.IRDropOwned || instr.ReleaseLeafPath == "" {
						continue
					}
					start := i - 3
					if test.name == "enum" {
						start = i - 5
					}
					if fn.Instrs[start].Kind != ir.IRLoadLocal ||
						fn.Instrs[i-2].Kind != ir.IRJmpIfZero {
						t.Fatal("unexpected guard shape")
					}
					for _, mutation := range []string{"local", "branch", "predicate"} {
						t.Run(mutation, func(t *testing.T) {
							bad := fn
							bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
							switch mutation {
							case "local":
								bad.Instrs[start].Local++
							case "branch":
								bad.Instrs[i-2].Label++
							case "predicate":
								if test.name == "enum" {
									bad.Instrs[i-4].Imm = 0
								} else {
									bad.Instrs[start] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 1}
								}
							}
							if err := proof.validateIR(bad); err == nil {
								t.Fatal("altered guard accepted by physical release proof")
							}
						})
					}
					return
				}
				t.Fatal("no guarded release found")
			}
			t.Fatal("missing main")
		})
	}
}
