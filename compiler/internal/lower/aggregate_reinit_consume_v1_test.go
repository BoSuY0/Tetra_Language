package lower

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

func AggregateReinitConsumeSourceForTest(prior string) string {
	source := AggregateLocalReinitSourceForTest(prior)
	source = strings.Replace(source, "func exercise()",
		"func dispose(value: consume Pair) -> Int uses mem:\n"+
			"    return value.first.len + value.second.len\nfunc exercise()", 1)
	return strings.Replace(source, "return pair.first.len + pair.second.len - 24",
		"return dispose(pair) - 24", 1)
}

func TestAggregateReinitConsumeRequiresExactGenerationTerminals(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, AggregateReinitRepeatedConsumeSourceForTest())
	original, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"valid", "generation", "missing-terminal", "duplicate-terminal", "input", "kind",
	} {
		t.Run(change, func(t *testing.T) {
			candidate := *original
			candidate.Funcs = append([]plir.Function(nil), original.Funcs...)
			changed := false
			for i := range candidate.Funcs {
				fn := &candidate.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				data, err := json.Marshal(fn.Ops)
				if err != nil {
					t.Fatal(err)
				}
				fn.Ops = nil
				if err := json.Unmarshal(data, &fn.Ops); err != nil {
					t.Fatal(err)
				}
				var consumes []int
				for j, op := range fn.Ops {
					if op.Kind == plir.OpCall && op.CallTarget == "dispose" {
						consumes = append(consumes, j)
					}
				}
				if len(consumes) != 3 {
					t.Fatalf("expected three consuming generations, got %d", len(consumes))
				}
				first := &fn.Ops[consumes[0]]
				switch change {
				case "generation":
					fn.Ops[consumes[2]].ReleaseUses = append([]plir.ReleaseUseV1(nil), first.ReleaseUses...)
				case "missing-terminal":
					first.ReleaseUses = nil
				case "duplicate-terminal":
					fn.Ops = append(fn.Ops, *first)
				case "input":
					first.Inputs[0] = "unrelated"
				case "kind":
					first.Kind = plir.OpAssign
				}
				changed = true
			}
			if !changed {
				t.Fatal("no source function found")
			}
			err := plir.VerifyProgram(&candidate)
			if (err == nil) != (change == "valid") {
				t.Fatalf("%s generation proof: %v", change, err)
			}
		})
	}
}

func TestAggregateReinitConsumeSourceHasNoLeaks(t *testing.T) {
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
		"consumed": "    let before: Int = dispose(pair)\n",
	} {
		t.Run(name, func(t *testing.T) {
			source := AggregateReinitConsumeSourceForTest(prior)
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}

func AggregateReinitRepeatedConsumeSourceForTest() string {
	source := AggregateReinitConsumeSourceForTest("    let before: Int = dispose(pair)\n")
	return strings.Replace(source,
		"    return dispose(pair) - 24",
		"    let middle: Int = dispose(pair)\n"+
			"    let fifth: []u8 = core.make_u8(5)\n    let sixth: []u8 = core.make_u8(7)\n"+
			"    pair = Pair(first: fifth, second: sixth)\n    return dispose(pair) - 12", 1)
}

func AggregateReinitConsumeScalarArgsSourceForTest() string {
	source := strings.Replace(AggregateReinitConsumeSourceForTest(""),
		"dispose(value: consume Pair)", "dispose(left: Int, value: consume Pair, right: Int)", 1)
	source = strings.Replace(source, "return value.first.len + value.second.len",
		"return value.first.len + value.second.len + left + right", 1)
	return strings.Replace(source, "return dispose(pair) - 24", "return dispose(3, pair, 5) - 32", 1)
}

func TestAggregateReinitConsumeGenerationsAndCallSlotsHaveNoLeaks(t *testing.T) {
	for name, source := range map[string]string{
		"repeated":         AggregateReinitRepeatedConsumeSourceForTest(),
		"scalar-arguments": AggregateReinitConsumeScalarArgsSourceForTest(),
	} {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}
