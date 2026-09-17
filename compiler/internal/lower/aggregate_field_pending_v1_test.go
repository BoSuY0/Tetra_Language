package lower

import (
	"strings"
	"testing"
)

func AggregateFieldPendingSourceForTest() string {
	source := strings.Replace(AggregateLocalSourceForTest, "let pair =", "var pair =", 1)
	return strings.Replace(source, "    return pair.first.len + pair.second.len - 56",
		"    let replacement: []u8 = core.make_u8(7)\n"+
			"    pair.first = replacement\n"+
			"    return pair.first.len + pair.second.len - 44", 1)
}

func TestAggregateFieldPendingSourceNative(t *testing.T) {
	source := AggregateFieldPendingSourceForTest()
	result, _ := AggregateLocalSourcePipelineForTest(t, source)
	AssertAggregateSourceNativeForTest(t, result)
	AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
}

func AggregateFieldPendingCasesForTest() map[string]string {
	base := AggregateFieldPendingSourceForTest()
	ending := "    return pair.first.len + pair.second.len - 44"
	nested := "struct Wrapper:\n    value: Pair\n" + base
	nested = strings.Replace(nested, "var pair = Pair(first: first, second: second)",
		"var wrapper = Wrapper(value: Pair(first: first, second: second))", 1)
	nested = strings.ReplaceAll(nested, "pair.", "wrapper.value.")
	wide := strings.Replace(AggregateLocalWideSourceForTest(), "let wide =", "var wide =", 1)
	wide = strings.Replace(wide, "    drop(wide.f63)\n    return wide.f64.len - 1",
		"    let replacement: []u8 = core.make_u8(2)\n    wide.f63 = replacement\n"+
			"    drop(wide.f64)\n    return wide.f63.len - 2", 1)
	cases := map[string]string{
		"live": base, "nested-field": nested, "wide-65": wide,
		"empty-old": strings.Replace(base, "core.make_u8(19)", "core.make_u8(0)", 1),
		"empty-new": strings.Replace(strings.Replace(base,
			"core.make_u8(7)", "core.make_u8(0)", 1), "len - 44", "len - 37", 1),
		"whole-drop": strings.Replace(base, ending, "    drop(pair)\n    return 0", 1),
		"partial-drop": strings.Replace(base, ending,
			"    drop(pair.first)\n    return pair.second.len - 37", 1),
		"sibling-drop": strings.Replace(base, ending,
			"    drop(pair.second)\n    return pair.first.len - 7", 1),
		"both-drop": strings.Replace(base, ending,
			"    drop(pair.second)\n    drop(pair.first)\n    return 0", 1),
		"repeat": strings.Replace(base, ending,
			"    let last: []u8 = core.make_u8(11)\n    pair.first = last\n"+
				"    return pair.first.len + pair.second.len - 48", 1),
		"both-replaced": strings.Replace(base, ending,
			"    let last: []u8 = core.make_u8(11)\n    pair.second = last\n"+
				"    return pair.first.len + pair.second.len - 18", 1),
		"whole-after-field": strings.Replace(base, ending,
			"    let third: []u8 = core.make_u8(3)\n    let fourth: []u8 = core.make_u8(4)\n"+
				"    pair = Pair(first: third, second: fourth)\n"+
				"    return pair.first.len + pair.second.len - 7", 1),
		"field-after-whole": strings.Replace(AggregateLocalReinitSourceForTest(""),
			"    return pair.first.len + pair.second.len - 24",
			"    let last: []u8 = core.make_u8(7)\n    pair.first = last\n"+
				"    return pair.first.len + pair.second.len - 20", 1),
	}
	consume := strings.Replace(base, "func exercise()",
		"func dispose(value: consume Pair) -> Int uses mem:\n"+
			"    return value.first.len + value.second.len - 44\nfunc exercise()", 1)
	cases["consume"] = strings.Replace(consume, ending, "    return dispose(pair)", 1)
	for _, elem := range []string{"u16", "i32"} {
		cases[elem] = strings.ReplaceAll(base, "u8", elem)
	}
	return cases
}

func TestAggregateFieldPendingGenerationsNative(t *testing.T) {
	for name, source := range AggregateFieldPendingCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t,
				AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}
