package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestTranslationPreservesCanonicalSumGuardV1(t *testing.T) {
	for _, test := range []struct{ name, source string }{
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
			_, before := islandCallLifetimeProgramV2(t, test.source)
			if _, err := ValidateTranslation(before, before); err != nil {
				t.Fatal(err)
			}
			for fi, fn := range before.Funcs {
				if fn.Name != "main" {
					continue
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
					for _, mutation := range []string{"local", "predicate", "target"} {
						t.Run(mutation, func(t *testing.T) {
							after := *before
							after.Funcs = append([]ir.IRFunc(nil), before.Funcs...)
							ops := append([]ir.IRInstr(nil), fn.Instrs...)
							after.Funcs[fi].Instrs = ops
							switch mutation {
							case "local":
								ops[start].Local++
							case "predicate":
								if test.name == "enum" {
									ops[i-4].Imm = 0
								} else {
									ops[start] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 1}
								}
							case "target":
								// Keep the target valid but skip the function's return setup too.
								ops = append(ops, ir.IRInstr{Kind: ir.IRLabel, Label: 900001},
									ir.IRInstr{Kind: ir.IRConstI32, Imm: 0}, ir.IRInstr{Kind: ir.IRReturn})
								ops[i-2].Label = 900001
								after.Funcs[fi].Instrs = ops
							}
							_, err := ValidateTranslation(before, &after)
							if err == nil || !strings.Contains(err.Error(), "release guard changed") {
								t.Fatalf("altered guard: %v", err)
							}
						})
					}
					return
				}
			}
			t.Fatal("missing guarded release")
		})
	}
}

func TestReleaseGuardPredicatesPreserveBitsetAndRawV1(t *testing.T) {
	for _, raw := range []bool{false, true} {
		before := ir.IRFunc{Name: "guarded", LocalSlots: 8, Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRTestBitI64, Imm: 63},
			{Kind: ir.IRJmpIfZero, Label: 9},
		}}
		loads := 1
		kind := ir.IRDropOwned
		if raw {
			loads, kind = 5, ir.IRMemoryRawDropV1
		}
		for i := 0; i < loads; i++ {
			before.Instrs = append(before.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: i + 1})
		}
		before.Instrs = append(before.Instrs, ir.IRInstr{
			Kind: kind, ReleaseLeafPath: "value", ReleasePlan: ir.IRReleasePlanRefV1{PlanID: "drop"},
		})
		if !raw {
			before.Instrs = append(before.Instrs, ir.IRInstr{Kind: ir.IRReleaseAllocation})
		}
		before.Instrs = append(before.Instrs, ir.IRInstr{Kind: ir.IRLabel, Label: 9})
		if err := validateReleaseGuardPredicatesV1(before, before); err != nil {
			t.Fatal(err)
		}
		after := before
		after.Instrs = append([]ir.IRInstr(nil), before.Instrs...)
		after.Instrs[1].Imm = 62
		if err := validateReleaseGuardPredicatesV1(before, after); err == nil {
			t.Fatalf("raw=%v: accepted changed bit", raw)
		}
		after.Instrs = append([]ir.IRInstr(nil), before.Instrs...)
		after.Instrs[2].Label = 10
		after.Instrs[len(after.Instrs)-1].Label = 10
		if err := validateReleaseGuardPredicatesV1(before, after); err != nil {
			t.Fatalf("raw=%v: label renumber rejected: %v", raw, err)
		}
		after.Instrs = append([]ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 7}, {Kind: ir.IRStoreLocal, Local: 7},
		}, after.Instrs...)
		if err := validateReleaseGuardPredicatesV1(before, after); err != nil {
			t.Fatalf("raw=%v: unrelated scalar work rejected: %v", raw, err)
		}
	}
}
