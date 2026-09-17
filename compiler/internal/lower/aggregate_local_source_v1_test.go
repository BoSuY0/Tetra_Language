package lower

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const AggregateLocalSourceForTest = `
struct Pair:
    first: []u8
    second: []u8
func exercise() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(19)
    let second: []u8 = core.make_u8(37)
    let pair = Pair(first: first, second: second)
    return pair.first.len + pair.second.len - 56
func main() -> Int:
    return 0
`

func aggregateLocalSourceInputV1(
	t *testing.T, source string,
) (*semantics.CheckedProgram, *memorypipeline.State) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "local.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	return checked, state
}

func AggregateLocalSourcePipelineForTest(
	t *testing.T, source string,
) (*ProgramResult, *memorypipeline.State) {
	t.Helper()
	checked, state := aggregateLocalSourceInputV1(t, source)
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return result, state
}

func AggregateLocalSourceIncrementalForTest(
	t *testing.T, source string, previous *ProgramResult,
) *ProgramResult {
	t.Helper()
	checked, state := aggregateLocalSourceInputV1(t, source)
	result, err := LowerPlannedProgramIncrementalFunctions(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, previous, map[string]bool{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestAggregateLocalSourceCleanupOwnsOriginalTokens(t *testing.T) {
	result, _ := AggregateLocalSourcePipelineForTest(t, AggregateLocalSourceForTest)
	var drops []string
	transfers := 0
	for _, fn := range result.Program.Funcs {
		if fn.Name != "exercise" {
			continue
		}
		for _, instr := range fn.Instrs {
			if instr.ReleaseTransferPlan.PlanID != "" {
				transfers++
			}
			if instr.Kind == ir.IRDropOwned {
				drops = append(drops, instr.ReleaseLeafPath)
			}
		}
	}
	if transfers != 2 || !reflect.DeepEqual(drops, []string{"second", "first"}) {
		t.Fatalf("local cleanup transfer/order mismatch: transfers=%d drops=%v", transfers, drops)
	}
	AssertAggregateSourceNativeForTest(t, result)
	reused := AggregateLocalSourceIncrementalForTest(t, AggregateLocalSourceForTest, result)
	AssertAggregateSourceNativeForTest(t, reused)
}

func TestAggregateLocalSourceRejectsMissingCleanupAuthority(t *testing.T) {
	for _, change := range []string{"missing-return", "missing-origin", "nil-descriptor"} {
		t.Run(change, func(t *testing.T) {
			checked, _ := aggregateLocalSourceInputV1(t, AggregateLocalSourceForTest)
			for i := range checked.Funcs {
				fn := &checked.Funcs[i]
				if fn.Name != "exercise" {
					continue
				}
				switch change {
				case "missing-return":
					fn.Decl.Body = fn.Decl.Body[:len(fn.Decl.Body)-1]
				case "missing-origin":
					fn.LocalReleaseDescriptors["first"] = fn.LocalReleaseDescriptors["pair"]
				case "nil-descriptor":
					fn.LocalReleaseDescriptors["pair"] = nil
				}
			}
			_, err := plir.FromCheckedProgram(checked)
			if err == nil || !strings.Contains(err.Error(), "local aggregate") {
				t.Fatalf("accepted unsupported local cleanup authority: %v", err)
			}
		})
	}
}

func TestAggregateLocalSourceCannotEnterLegacyLowering(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, AggregateLocalSourceForTest)
	if err := semantics.ValidateActorExecutableABIV1(checked); err == nil ||
		!strings.Contains(err.Error(), "ACTV1098") {
		t.Fatalf("legacy lowering accepted local aggregate cleanup: %v", err)
	}
}

func TestAggregateLocalSourcePartialDropCleanupHasNoLeaks(t *testing.T) {
	for name, body := range map[string]string{
		"first":   "    drop(pair.first)\n    return pair.second.len - 37",
		"second":  "    drop(pair.second)\n    return pair.first.len - 19",
		"both":    "    drop(pair.first)\n    drop(pair.second)\n    return 0",
		"reverse": "    drop(pair.second)\n    drop(pair.first)\n    return 0",
		"nested": "    let wrapper = Wrapper(value: pair)\n" +
			"    drop(wrapper.value.first)\n    return wrapper.value.second.len - 37",
		"independent-roots": "    let third: []u8 = core.make_u8(11)\n" +
			"    let fourth: []u8 = core.make_u8(13)\n" +
			"    let other = Pair(first: third, second: fourth)\n" +
			"    drop(pair.first)\n    return pair.second.len + other.first.len - 48",
	} {
		t.Run(name, func(t *testing.T) {
			source := "struct Wrapper:\n    value: Pair\n" + AggregateLocalSourceForTest
			source = strings.Replace(source,
				"    return pair.first.len + pair.second.len - 56", body, 1)
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			reused := AggregateLocalSourceIncrementalForTest(t, source, result)
			AssertAggregateSourceNativeForTest(t, reused)
		})
	}
}

func TestAggregateLocalSourceRejectsChangedInitialState(t *testing.T) {
	result, _ := AggregateLocalSourcePipelineForTest(t, AggregateLocalSourceForTest)
	changed := false
	for i := range result.Program.Funcs {
		fn := &result.Program.Funcs[i]
		for j := 1; j < len(fn.Instrs); j++ {
			if fn.Instrs[j].ReleaseProducePlan.PlanID != "" &&
				fn.Instrs[j-1].Kind == ir.IRConstU64 {
				fn.Instrs[j-1].ImmU64 = 0
				changed = true
			}
		}
	}
	if !changed {
		t.Fatal("fixture did not materialize a mutable local drop state")
	}
	if err := result.VerifyCanonicalReleaseV1(); err == nil {
		t.Fatal("final verifier accepted missing initialized local ownership")
	}
}

func AggregateLocalWideSourceForTest() string {
	var source strings.Builder
	source.WriteString("struct Wide:\n")
	for index := 0; index < 65; index++ {
		fmt.Fprintf(&source, "    f%02d: []u8\n", index)
	}
	source.WriteString("func exercise() -> Int uses alloc, mem:\n")
	for index := 0; index < 65; index++ {
		fmt.Fprintf(&source, "    let b%02d: []u8 = core.make_u8(1)\n", index)
	}
	source.WriteString("    let wide = Wide(")
	for index := 0; index < 65; index++ {
		if index != 0 {
			source.WriteString(", ")
		}
		fmt.Fprintf(&source, "f%02d: b%02d", index, index)
	}
	source.WriteString(")\n    drop(wide.f63)\n    return wide.f64.len - 1\n")
	source.WriteString("func main() -> Int:\n    return 0\n")
	return source.String()
}

func TestAggregateLocalSourceWideDropStateHasNoLeaks(t *testing.T) {
	result, _ := AggregateLocalSourcePipelineForTest(t, AggregateLocalWideSourceForTest())
	AssertAggregateSourceNativeForTest(t, result)
}

func TestAggregateLocalSourceWholeDropHasNoLeaks(t *testing.T) {
	for name, source := range map[string]string{
		"simple": strings.Replace(AggregateLocalSourceForTest,
			"    return pair.first.len + pair.second.len - 56", "    drop(pair)\n    return 0", 1),
		"wide": strings.Replace(AggregateLocalWideSourceForTest(),
			"    drop(wide.f63)\n    return wide.f64.len - 1", "    drop(wide)\n    return 0", 1),
		"nested": "struct Wrapper:\n    value: Pair\n" +
			strings.Replace(AggregateLocalSourceForTest,
				"    return pair.first.len + pair.second.len - 56",
				"    let wrapper = Wrapper(value: pair)\n    drop(wrapper)\n    return 0", 1),
	} {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			reused := AggregateLocalSourceIncrementalForTest(t, source, result)
			AssertAggregateSourceNativeForTest(t, reused)
		})
	}
}

func TestAggregateSourceWholeConsumeParamDropHasNoLeaks(t *testing.T) {
	result, _ := AggregateSourcePipelineForTest(t, "    drop(value)\n")
	AssertAggregateSourceNativeForTest(t, result)
}

func AggregateLocalReinitSourceForTest(prior string) string {
	source := strings.Replace(AggregateLocalSourceForTest, "let pair =", "var pair =", 1)
	source = strings.Replace(source, "    return pair.first.len + pair.second.len - 56",
		prior+"    let third: []u8 = core.make_u8(11)\n"+
			"    let fourth: []u8 = core.make_u8(13)\n"+
			"    pair = Pair(first: third, second: fourth)\n"+
			"    return pair.first.len + pair.second.len - 24", 1)
	return source
}

func TestAggregateLocalSourceReinitializationHasNoLeaks(t *testing.T) {
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
	} {
		t.Run(name, func(t *testing.T) {
			source := AggregateLocalReinitSourceForTest(prior)
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			reused := AggregateLocalSourceIncrementalForTest(t, source, result)
			AssertAggregateSourceNativeForTest(t, reused)
		})
	}
}

func AggregateLocalRepeatedReinitSourceForTest() string {
	return strings.Replace(AggregateLocalReinitSourceForTest("    drop(pair.first)\n"),
		"    return pair.first.len + pair.second.len - 24",
		"    drop(pair.second)\n"+
			"    let fifth: []u8 = core.make_u8(5)\n"+
			"    let sixth: []u8 = core.make_u8(7)\n"+
			"    pair = Pair(first: fifth, second: sixth)\n"+
			"    drop(pair.first)\n    return pair.second.len - 7", 1)
}

func AggregateLocalNestedReinitSourceForTest() string {
	source := "struct Wrapper:\n    value: Pair\n" + AggregateLocalReinitSourceForTest("")
	source = strings.Replace(source, "var pair = Pair(first: first, second: second)",
		"var wrapper = Wrapper(value: Pair(first: first, second: second))\n"+
			"    drop(wrapper.value.first)", 1)
	source = strings.Replace(source, "pair = Pair(first: third, second: fourth)",
		"wrapper = Wrapper(value: Pair(first: third, second: fourth))", 1)
	return strings.Replace(source, "return pair.first.len + pair.second.len - 24",
		"drop(wrapper.value.second)\n    return wrapper.value.first.len - 11", 1)
}

func AggregateLocalWideReinitSourceForTest() string {
	source := strings.Replace(AggregateLocalWideSourceForTest(), "let wide =", "var wide =", 1)
	var replacement strings.Builder
	replacement.WriteString("    drop(wide.f63)\n")
	for index := 0; index < 65; index++ {
		fmt.Fprintf(&replacement, "    let r%02d: []u8 = core.make_u8(2)\n", index)
	}
	replacement.WriteString("    wide = Wide(")
	for index := 0; index < 65; index++ {
		if index != 0 {
			replacement.WriteString(", ")
		}
		fmt.Fprintf(&replacement, "f%02d: r%02d", index, index)
	}
	replacement.WriteString(")\n    drop(wide.f64)\n    return wide.f63.len - 2")
	return strings.Replace(source, "    drop(wide.f63)\n    return wide.f64.len - 1",
		replacement.String(), 1)
}

func TestAggregateLocalSourceReplacementGenerationsHaveNoLeaks(t *testing.T) {
	for name, source := range map[string]string{
		"repeated": AggregateLocalRepeatedReinitSourceForTest(),
		"nested":   AggregateLocalNestedReinitSourceForTest(),
		"wide":     AggregateLocalWideReinitSourceForTest(),
		"replacement-whole-drop": strings.Replace(AggregateLocalReinitSourceForTest(""),
			"    return pair.first.len + pair.second.len - 24", "    drop(pair)\n    return 0", 1),
		"replacement-partial-drop": strings.Replace(AggregateLocalReinitSourceForTest(""),
			"    return pair.first.len + pair.second.len - 24",
			"    drop(pair.first)\n    return pair.second.len - 13", 1),
	} {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}

func TestAggregateLocalSourceNestedAndSiblingCleanupHasNoLeaks(t *testing.T) {
	for name, body := range map[string]string{
		"nested": "    let wrapper = Wrapper(value: pair)\n" +
			"    return wrapper.value.first.len + wrapper.value.second.len - 56",
		"multiple": "    let third: []u8 = core.make_u8(11)\n" +
			"    let fourth: []u8 = core.make_u8(13)\n" +
			"    let other = Pair(first: third, second: fourth)\n" +
			"    return pair.first.len + other.second.len - 32",
		"sibling": "    let tail: []u8 = core.make_u8(7)\n" +
			"    return pair.first.len + tail.len - 26",
	} {
		t.Run(name, func(t *testing.T) {
			source := "struct Wrapper:\n    value: Pair\n" + AggregateLocalSourceForTest
			source = strings.Replace(source,
				"    return pair.first.len + pair.second.len - 56", body, 1)
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}
