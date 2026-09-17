package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const AggregateInlineSourceForTest = `
struct Pair:
    left: []u8
    right: []u8
func consume_pair(value: consume Pair) -> Int:
    return value.left.len + value.right.len
func exercise() -> Int uses alloc, mem:
    let value: Pair = Pair(left: make_u8(19), right: make_u8(37))
    return consume_pair(value) - 56
func main() -> Int:
    return 0
`

func TestAggregateInlineAllocationSourceNative(t *testing.T) {
	for name, source := range AggregateInlineCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

func TestAggregateInlineRejectsClearedProducerToken(t *testing.T) {
	result, _ := AggregateLocalSourcePipelineForTest(t, AggregateInlineSourceForTest)
	for i := range result.Program.Funcs {
		fn := &result.Program.Funcs[i]
		if fn.Name != "exercise" {
			continue
		}
		for index, instr := range fn.Instrs {
			if instr.ReleaseTransferPlan.PlanID == "" || !instr.HasOwnerToken {
				continue
			}
			// Scalar stack balance still holds, but this erases allocation authority.
			mutated := append([]ir.IRInstr(nil), fn.Instrs[:index]...)
			mutated = append(mutated, ir.IRInstr{Kind: ir.IRConstI32},
				ir.IRInstr{Kind: ir.IRStoreLocal, Local: instr.OwnerTokenLocal})
			fn.Instrs = append(mutated, fn.Instrs[index:]...)
			if err := VerifyFunc(*fn); err != nil {
				t.Fatalf("mutation must preserve scalar stack structure: %v", err)
			}
			if err := result.VerifyCanonicalReleaseV1(); err == nil {
				t.Fatal("explicit write destroyed an immutable inline allocation token")
			}
			return
		}
	}
	t.Fatal("missing inline allocation transfer")
}

func AggregateInlineCasesForTest() map[string]string {
	base := AggregateInlineSourceForTest
	cases := map[string]string{
		"u8":    base,
		"empty": strings.NewReplacer("make_u8(19)", "make_u8(0)", " - 56", " - 37").Replace(base),
		"local-cleanup": strings.Replace(base, "consume_pair(value)",
			"value.left.len + value.right.len", 1),
		"repeated-overwrite": strings.NewReplacer("let value: Pair", "var value: Pair",
			"    return consume_pair(value)",
			"    value = Pair(left: make_u8(7), right: make_u8(9))\n"+
				"    value = Pair(left: make_u8(19), right: make_u8(37))\n"+
				"    return consume_pair(value)").Replace(base),
		"copy": strings.Replace(base,
			"    let value: Pair = Pair(left: make_u8(19)",
			"    let source: []u8 = make_u8(19)\n"+
				"    let value: Pair = Pair(left: core.slice_copy_u8(source)", 1),
		"nested": "struct Box:\n    bytes: []u8\n" + strings.NewReplacer(
			"left: []u8", "left: Box", "value.left.len", "value.left.bytes.len",
			"left: make_u8(19)", "left: Box(bytes: make_u8(19))").Replace(base),
	}
	for _, elem := range []string{"u16", "i32", "bool"} {
		cases[elem] = strings.ReplaceAll(base, "u8", elem)
	}
	return cases
}
