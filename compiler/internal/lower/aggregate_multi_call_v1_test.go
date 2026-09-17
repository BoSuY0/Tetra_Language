package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const aggregateMultiCallSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func dispose(a: consume Pair, b: consume Pair) -> Int:
    return a.second.len + b.first.len + b.second.len
func forward(a: consume Pair, b: consume Pair) -> Int:
    return dispose(a, b)
func exercise() -> Int uses alloc, mem:
    let a = Pair(first: make_u8(19), second: make_u8(37))
    let b = Pair(first: make_u8(7), second: make_u8(11))
    return forward(a, b) - 55
func main() -> Int:
    return 0
`

func AggregateMultiCallCasesForTest() map[string]string {
	return map[string]string{
		"forward": aggregateMultiCallSourceV1,
		"direct": strings.Replace(aggregateMultiCallSourceV1,
			"return forward(a, b)", "return dispose(a, b)", 1),
		"callee-partial-drop": strings.Replace(aggregateMultiCallSourceV1,
			"    return a.second.len", "    drop(a.first)\n    return a.second.len", 1),
		"empty-leaf": strings.Replace(aggregateMultiCallSourceV1, "make_u8(19)", "make_u8(0)", 1),
		"scalar-between": strings.ReplaceAll(strings.Replace(aggregateMultiCallSourceV1,
			"func dispose(a: consume Pair, b: consume Pair)",
			"func dispose(a: consume Pair, marker: Int, b: consume Pair)", 1),
			"dispose(a, b)", "dispose(a, 23, b)"),
	}
}

func TestAggregateMultiCallPreservesDistinctClaimsAndEntryState(t *testing.T) {
	for name, source := range AggregateMultiCallCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			calls := 0
			for _, fn := range result.Program.Funcs {
				for _, instr := range fn.Instrs {
					if len(instr.ReleaseConsumePlans) == 0 {
						continue
					}
					calls++
					if instr.Kind != ir.IRCall || len(instr.ReleaseConsumePlans) != 2 ||
						instr.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) ||
						instr.ReleaseConsumePlans[0].BindingID == instr.ReleaseConsumePlans[1].BindingID {
						t.Fatal("multiple arguments lack separate ownership plans")
					}
				}
			}
			if calls != 2 {
				t.Fatalf("expected two multiple-aggregate calls, got %d", calls)
			}
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

func TestAggregateMultiCallRejectsChangedPlanGroups(t *testing.T) {
	for _, change := range []string{
		"missing", "duplicate", "reordered", "singular", "digest", "callee", "state", "claim",
		"result-slots", "not-call",
	} {
		t.Run(change, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, aggregateMultiCallSourceV1)
			for fi := range result.Program.Funcs {
				fn := &result.Program.Funcs[fi]
				if fn.Name != "exercise" {
					continue
				}
				for i := range fn.Instrs {
					instr := &fn.Instrs[i]
					if len(instr.ReleaseConsumePlans) != 2 {
						continue
					}
					switch change {
					case "missing":
						instr.ReleaseConsumePlans = instr.ReleaseConsumePlans[:1]
					case "duplicate":
						instr.ReleaseConsumePlans[1] = instr.ReleaseConsumePlans[0]
					case "reordered":
						refs := instr.ReleaseConsumePlans
						refs[0], refs[1] = refs[1], refs[0]
					case "singular":
						instr.ReleaseConsumePlan = instr.ReleaseConsumePlans[0]
					case "digest":
						instr.ReleaseConsumePlans[1].PlanDigest = "forged"
					case "callee":
						instr.Name = "dispose"
					case "result-slots":
						instr.RetSlots++
					case "not-call":
						instr.Kind = ir.IRReturn
					case "state":
						fn.Instrs[i-1].Local++
					case "claim":
						for j := 0; j < i; j++ {
							if fn.Instrs[j].ReleaseProducePlan.PlanID != "" {
								fn.Instrs[j].Local++
								break
							}
						}
					}
					if result.releaseVerifier.function(fn.Name).validateIR(*fn) == nil {
						t.Fatal("final function verifier accepted changed ownership group")
					}
					if result.VerifyCanonicalReleaseV1() == nil {
						t.Fatal("source-bound verifier accepted changed ownership group")
					}
					return
				}
			}
			t.Fatal("multiple-aggregate call not found")
		})
	}
}

func TestAggregateMultiCallShapeOwnsPlanSnapshot(t *testing.T) {
	fn := ir.IRFunc{Name: "snapshot", Instrs: []ir.IRInstr{{
		Kind: ir.IRCall, Name: "dispose",
		ReleaseConsumePlans: []ir.IRReleasePlanRefV1{{PlanID: "first"}, {PlanID: "second"}},
	}}}
	shape := canonicalReleaseShapeV1(fn)
	fn.Instrs[0].ReleaseConsumePlans[1].PlanID = "forged"
	if err := shape.validate(fn); err == nil {
		t.Fatal("source-bound shape aliases mutable plan storage")
	}
}
