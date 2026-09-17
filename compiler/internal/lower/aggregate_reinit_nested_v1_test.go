package lower

import (
	"strings"
	"testing"
)

func AggregateReinitNestedSourceForTest(prior string) string {
	source := "struct Wrapper:\n    value: Pair\n" + AggregateLocalReinitSourceForTest(prior)
	if strings.Contains(prior, "dispose_pair") {
		source = strings.Replace(source, "func exercise()",
			"func dispose_pair(value: consume Pair) -> Int uses mem:\n"+
				"    return value.first.len + value.second.len\nfunc exercise()", 1)
	}
	return strings.Replace(source, "    return pair.first.len + pair.second.len - 24",
		"    let wrapper = Wrapper(value: pair)\n"+
			"    return wrapper.value.first.len + wrapper.value.second.len - 24", 1)
}

func TestAggregateReinitNestedSourceHasNoLeaks(t *testing.T) {
	for name, prior := range map[string]string{
		"live": "", "partial": "    drop(pair.first)\n", "dropped": "    drop(pair)\n",
		"consumed": "    let before: Int = dispose_pair(pair)\n",
	} {
		t.Run(name, func(t *testing.T) {
			source := AggregateReinitNestedSourceForTest(prior)
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}

func AggregateReinitNestedCasesForTest() map[string]string {
	source := AggregateReinitNestedSourceForTest("    drop(pair.first)\n")
	const tail = "    return wrapper.value.first.len + wrapper.value.second.len - 24"
	deep := "struct Envelope:\n    value: Wrapper\n" + strings.Replace(source, tail,
		"    let envelope = Envelope(value: wrapper)\n"+
			"    return envelope.value.value.first.len + envelope.value.value.second.len - 24", 1)
	consumed := strings.Replace(source, "func exercise()",
		"func dispose(value: consume Wrapper) -> Int uses mem:\n"+
			"    return value.value.first.len + value.value.second.len\nfunc exercise()", 1)
	consumed = strings.Replace(consumed, tail, "    return dispose(wrapper) - 24", 1)
	sibling := strings.Replace(source, "    value: Pair\n", "    value: Pair\n    tail: []u8\n", 1)
	sibling = strings.Replace(sibling, "    let wrapper = Wrapper(value: pair)",
		"    let tail: []u8 = core.make_u8(7)\n    let wrapper = Wrapper(value: pair, tail: tail)", 1)
	sibling = strings.Replace(sibling, tail,
		"    return wrapper.value.first.len + wrapper.value.second.len + wrapper.tail.len - 31", 1)
	wide := "struct WideWrapper:\n    value: Wide\n" + AggregateLocalWideReinitSourceForTest()
	wide = strings.Replace(wide, "    drop(wide.f64)\n    return wide.f63.len - 2",
		"    let wrapper = WideWrapper(value: wide)\n"+
			"    drop(wrapper.value.f64)\n    return wrapper.value.f63.len - 2", 1)
	repeated := "struct Wrapper:\n    value: Pair\n" + AggregateLocalRepeatedReinitSourceForTest()
	repeated = strings.Replace(repeated, "    drop(pair.first)\n    return pair.second.len - 7",
		"    let wrapper = Wrapper(value: pair)\n"+
			"    return wrapper.value.first.len + wrapper.value.second.len - 12", 1)
	return map[string]string{
		"deep": deep, "consumed-parent": consumed, "sibling": sibling, "wide": wide,
		"repeated": repeated,
		"partial-parent": strings.Replace(source, tail,
			"    drop(wrapper.value.first)\n    return wrapper.value.second.len - 13", 1),
		"whole-parent": strings.Replace(source, tail, "    drop(wrapper)\n    return 0", 1),
	}
}

func TestAggregateReinitNestedParentLifecyclesHaveNoLeaks(t *testing.T) {
	for name, source := range AggregateReinitNestedCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}
