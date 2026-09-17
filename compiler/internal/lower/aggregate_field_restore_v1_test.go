package lower

import (
	"strings"
	"testing"
)

func AggregateFieldRestoreSourceForTest() string {
	return strings.Replace(AggregateFieldPendingSourceForTest(),
		"    pair.first = replacement", "    drop(pair.first)\n    pair.first = replacement", 1)
}

func TestAggregateFieldRestoreNative(t *testing.T) {
	source := AggregateFieldRestoreSourceForTest()
	result, _ := AggregateLocalSourcePipelineForTest(t, source)
	AssertAggregateSourceNativeForTest(t, result)
	AssertAggregateSourceNativeForTest(t, AggregateLocalSourceIncrementalForTest(t, source, result))
}

func AggregateFieldRestoreCasesForTest() map[string]string {
	base := AggregateFieldRestoreSourceForTest()
	ending := "    return pair.first.len + pair.second.len - 44"
	nested := "struct Wrapper:\n    value: Pair\n" + base
	nested = strings.Replace(nested, "var pair = Pair(first: first, second: second)",
		"var wrapper = Wrapper(value: Pair(first: first, second: second))", 1)
	nested = strings.ReplaceAll(nested, "pair.", "wrapper.value.")
	wide := strings.Replace(AggregateLocalWideSourceForTest(), "let wide =", "var wide =", 1)
	wide = strings.Replace(wide, "    drop(wide.f63)\n    return wide.f64.len - 1",
		"    drop(wide.f63)\n    let replacement: []u8 = core.make_u8(2)\n"+
			"    wide.f63 = replacement\n    drop(wide.f64)\n    return wide.f63.len - 2", 1)
	cases := map[string]string{
		"restore": base, "nested": nested, "wide-65": wide,
		"single-leaf": `
struct Box:
    bytes: []u8
func exercise() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(3)
    var box = Box(bytes: first)
    drop(box.bytes)
    let next: []u8 = core.make_u8(7)
    box.bytes = next
    return box.bytes.len - 7
func main() -> Int:
    return 0
`,
		"whole-drop": strings.Replace(base, ending, "    drop(pair)\n    return 0", 1),
		"drop-again": strings.Replace(base, ending,
			"    drop(pair.first)\n    return pair.second.len - 37", 1),
		"drop-sibling": strings.Replace(base, ending,
			"    drop(pair.second)\n    return pair.first.len - 7", 1),
		"repeat": strings.Replace(base, ending,
			"    drop(pair.first)\n    let last: []u8 = core.make_u8(11)\n"+
				"    pair.first = last\n    return pair.first.len + pair.second.len - 48", 1),
		"restore-sibling": strings.Replace(base, ending,
			"    drop(pair.second)\n    let last: []u8 = core.make_u8(11)\n"+
				"    pair.second = last\n    return pair.first.len + pair.second.len - 18", 1),
		"empty-new": strings.Replace(strings.Replace(base,
			"core.make_u8(7)", "core.make_u8(0)", 1), "len - 44", "len - 37", 1),
	}
	consume := strings.Replace(base, "func exercise()",
		"func dispose(value: consume Pair) -> Int uses mem:\n"+
			"    return value.first.len + value.second.len - 44\nfunc exercise()", 1)
	cases["consume"] = strings.Replace(consume, ending, "    return dispose(pair)", 1)
	for _, elem := range []string{"u16", "i32"} {
		cases[elem] = strings.ReplaceAll(base, "u8", elem)
	}
	scalar := strings.Replace(base, "struct Pair:", "struct Pair:\n    number: Int", 1)
	scalar = strings.Replace(scalar, "Pair(first: first, second: second)",
		"Pair(number: 23, first: first, second: second)", 1)
	cases["scalar-sibling"] = strings.Replace(scalar, ending,
		"    return pair.first.len + pair.second.len + pair.number - 67", 1)
	return cases
}

func TestAggregateFieldRestoreGenerationsNative(t *testing.T) {
	for name, source := range AggregateFieldRestoreCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t,
				AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}
