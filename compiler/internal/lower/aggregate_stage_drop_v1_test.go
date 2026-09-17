package lower

import (
	"strings"
	"testing"
)

func AggregateStageDropSourceForTest() string {
	return strings.Replace(aggregateStageCleanupSourceV1,
		"    return value.first.len + value.second.len + value.fourth.len + outside.len - 54",
		"    drop(value.first)\n    drop(value.second)\n"+
			"    return value.fourth.len + outside.len - 32", 1)
}

func TestAggregateStageDropNative(t *testing.T) {
	source := AggregateStageDropSourceForTest()
	result, _ := AggregateLocalSourcePipelineForTest(t, source)
	AssertAggregateSourceNativeForTest(t, result)
	AssertAggregateSourceNativeForTest(t,
		AggregateLocalSourceIncrementalForTest(t, source, result))
}

func AggregateStageDropCasesForTest() map[string]string {
	base := AggregateStageDropSourceForTest()
	ending := "    return value.fourth.len + outside.len - 32"
	complete := strings.Replace(base, ending,
		"    let r1: []u8 = core.make_u8(2)\n    let r2: []u8 = core.make_u8(3)\n"+
			"    let r3: []u8 = core.make_u8(7)\n    value.first = r1\n"+
			"    value.second = r2\n    value.third = r3\n"+
			"    return value.first.len + value.second.len + value.third.len + value.fourth.len - 31", 1)
	cases := map[string]string{
		"mixed": base, "complete-again": complete,
		"empty-stage": strings.Replace(base, "core.make_u8(17)", "core.make_u8(0)", 1),
		"live-only": strings.Replace(base, "    drop(value.first)\n    drop(value.second)\n"+ending,
			"    drop(value.second)\n    return value.first.len + value.fourth.len + outside.len - 49", 1),
		"all-stages-dropped": strings.Replace(base, ending,
			"    drop(value.fourth)\n    return outside.len - 13", 1),
		"repeat": strings.Replace(base, ending,
			"    let next: []u8 = core.make_u8(2)\n    value.first = next\n"+
				"    drop(value.first)\n    let again: []u8 = core.make_u8(3)\n"+
				"    value.first = again\n    return value.first.len + value.fourth.len + outside.len - 35", 1),
	}
	nested := "struct Wrapper:\n    fields: Fields\n" + base
	nested = strings.Replace(nested, "var value = Fields(first: a, second: b, third: c, fourth: d)",
		"var outer = Wrapper(fields: Fields(first: a, second: b, third: c, fourth: d))", 1)
	cases["nested"] = strings.ReplaceAll(nested, "value.", "outer.fields.")
	cases["wide-65"] = strings.Replace(AggregateStageCleanupCasesForTest()["wide-65"],
		"    return wide.f01.len + wide.f63.len + wide.f64.len - 8",
		"    drop(wide.f63)\n    drop(wide.f01)\n    return wide.f02.len + wide.f64.len - 5", 1)
	consume := strings.Replace(complete, "func exercise()",
		"func dispose(value: consume Fields) -> Int uses mem:\n"+
			"    return value.first.len + value.second.len + value.third.len + value.fourth.len - 31\n"+
			"func exercise()", 1)
	pos := strings.LastIndex(consume,
		"    return value.first.len + value.second.len + value.third.len + value.fourth.len - 31")
	if pos >= 0 {
		cases["consume"] = consume[:pos] + strings.Replace(consume[pos:],
			"    return value.first.len + value.second.len + value.third.len + value.fourth.len - 31",
			"    return dispose(value)", 1)
	}
	cases["whole-drop-after-completion"] = strings.Replace(complete,
		"    return value.first.len + value.second.len + value.third.len + value.fourth.len - 31",
		"    drop(value)\n    return outside.len - 13", 1)
	cases["whole-overwrite-after-all-stages-dropped"] = strings.Replace(base, ending,
		"    drop(value.fourth)\n"+
			"    let r1: []u8 = core.make_u8(2)\n    let r2: []u8 = core.make_u8(3)\n"+
			"    let r3: []u8 = core.make_u8(5)\n    let r4: []u8 = core.make_u8(7)\n"+
			"    value = Fields(first: r1, second: r2, third: r3, fourth: r4)\n"+
			"    return value.first.len + value.second.len + value.third.len + value.fourth.len - 17", 1)
	for _, elem := range []string{"u16", "i32"} {
		cases[elem] = strings.ReplaceAll(base, "u8", elem)
	}
	return cases
}

func TestAggregateStageDropTransitionsNative(t *testing.T) {
	for name, source := range AggregateStageDropCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t,
				AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}
