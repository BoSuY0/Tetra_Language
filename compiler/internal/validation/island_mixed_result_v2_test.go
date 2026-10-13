package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestTranslationPreservesMixedConditionalHeapDropV2(t *testing.T) {
	for _, mutation := range []string{"local", "ordinal", "target"} {
		t.Run(mutation, func(t *testing.T) {
			_, before := islandCallLifetimeProgramV2(t, `enum Owner:
    case empty
    case held(island, []u8)
func create(flag: Bool) -> Owner
uses alloc, islands, mem:
    unsafe:
        if flag:
            return Owner.held(core.island_new(64), make_u8(8))
        return Owner.empty
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Owner = create(true)
        drop(value)
        return 0
`)
			if _, err := ValidateTranslation(before, before); err != nil {
				t.Fatal(err)
			}
			after := *before
			after.Funcs = append([]ir.IRFunc(nil), before.Funcs...)
			changed := false
			for f, fn := range before.Funcs {
				if fn.Name != "main" {
					continue
				}
				ops := append([]ir.IRInstr(nil), fn.Instrs...)
				after.Funcs[f].Instrs = ops
				for i, instr := range ops {
					if instr.Kind != ir.IRDropOwned || instr.OwnershipDomain != ir.IROwnershipDomainHeap || i < 5 {
						continue
					}
					if instr.ReleaseLeafPath != "" {
						t.Fatal("test must cover a non-composite heap leaf")
					}
					switch mutation {
					case "local":
						ops[i-5].Local++
					case "ordinal":
						ops[i-4].Imm = 0
					case "target":
						ops[i-2].Label = 900001
						after.Funcs[f].Instrs = append(ops, ir.IRInstr{Kind: ir.IRLabel, Label: 900001},
							ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn})
					}
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("no guarded mixed heap drop")
			}
			if _, err := ValidateTranslation(before, &after); err == nil ||
				!strings.Contains(err.Error(), "release guard changed") {
				t.Fatalf("mixed heap guard translation = %v", err)
			}
		})
	}
}
