package lower

import (
	"strings"
	"testing"
)

func AggregateFieldsRestoreSourceForTest() string {
	base := AggregateFieldRestoreSourceForTest()
	base = strings.Replace(base, "    drop(pair.first)",
		"    drop(pair.first)\n    drop(pair.second)", 1)
	return strings.Replace(base, "    return pair.first.len + pair.second.len - 44",
		"    let observed: Int = pair.first.len\n"+
			"    let last: []u8 = core.make_u8(11)\n    pair.second = last\n"+
			"    return observed + pair.first.len + pair.second.len - 25", 1)
}

func TestAggregateFieldsRestoreNative(t *testing.T) {
	source := AggregateFieldsRestoreSourceForTest()
	result, _ := AggregateLocalSourcePipelineForTest(t, source)
	AssertAggregateSourceNativeForTest(t, result)
	AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
}

func TestAggregateFieldsRestoreDistinctConsumeParameters(t *testing.T) {
	const source = `
struct Pair:
    first: []u8
    second: []u8
func restore(left: consume []u8, right: consume []u8) -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    let second: []u8 = core.make_u8(5)
    var pair = Pair(first: first, second: second)
    drop(pair.first)
    drop(pair.second)
    pair.first = left
    pair.second = right
    return pair.first.len + pair.second.len
func main() -> Int:
    return 0
`
	// This verifies the callee's inherited ownership, without claiming support
	// for a native call that supplies multiple consume slice arguments.
	result, _ := AggregateLocalSourcePipelineForTest(t, source)
	if err := result.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
	cached := AggregateLocalSourceIncrementalForTest(t, source, result)
	if err := cached.VerifyCanonicalReleaseV1(); err != nil {
		t.Fatal(err)
	}
}

func AggregateFieldsRestoreCasesForTest() map[string]string {
	base := AggregateFieldsRestoreSourceForTest()
	ending := "    return observed + pair.first.len + pair.second.len - 25"
	nested := "struct Wrapper:\n    value: Pair\n" + base
	nested = strings.Replace(nested, "var pair = Pair(first: first, second: second)",
		"var wrapper = Wrapper(value: Pair(first: first, second: second))", 1)
	nested = strings.ReplaceAll(nested, "pair.", "wrapper.value.")
	wide := strings.Replace(AggregateLocalWideSourceForTest(), "let wide =", "var wide =", 1)
	wide = strings.Replace(wide, "    drop(wide.f63)\n    return wide.f64.len - 1",
		"    drop(wide.f00)\n    drop(wide.f63)\n    drop(wide.f64)\n"+
			"    let r00: []u8 = core.make_u8(2)\n    let r63: []u8 = core.make_u8(3)\n"+
			"    let r64: []u8 = core.make_u8(4)\n    wide.f63 = r63\n"+
			"    let observed: Int = wide.f63.len\n    wide.f00 = r00\n    wide.f64 = r64\n"+
			"    drop(wide.f00)\n    return observed + wide.f63.len + wide.f64.len - 10", 1)
	cases := map[string]string{
		"both": base, "nested": nested, "wide-65": wide,
		"whole-drop": strings.Replace(base, ending, "    drop(pair)\n    return observed - 7", 1),
		"partial-drop": strings.Replace(base, ending,
			"    drop(pair.first)\n    return pair.second.len - 11", 1),
		"repeat": strings.Replace(base, ending,
			"    drop(pair.first)\n    drop(pair.second)\n"+
				"    let r1: []u8 = core.make_u8(3)\n    let r2: []u8 = core.make_u8(5)\n"+
				"    pair.second = r2\n    pair.first = r1\n"+
				"    return pair.first.len + pair.second.len - 8", 1),
	}
	consume := strings.Replace(base, "func exercise()",
		"func dispose(value: consume Pair) -> Int uses mem:\n"+
			"    return value.first.len + value.second.len - 18\nfunc exercise()", 1)
	cases["consume"] = strings.Replace(consume, ending, "    return dispose(pair)", 1)
	for _, elem := range []string{"u16", "i32"} {
		cases[elem] = strings.ReplaceAll(base, "u8", elem)
	}
	return cases
}

func TestAggregateFieldsRestoreGenerationsNative(t *testing.T) {
	for name, source := range AggregateFieldsRestoreCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t,
				AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}
