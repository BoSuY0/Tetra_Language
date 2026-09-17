package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

const aggregateStageCleanupSourceV1 = `
struct Fields:
    first: []u8
    second: []u8
    third: []u8
    fourth: []u8
func exercise() -> Int uses alloc, mem:
    let a: []u8 = core.make_u8(3)
    let b: []u8 = core.make_u8(5)
    let c: []u8 = core.make_u8(7)
    let d: []u8 = core.make_u8(11)
    var value = Fields(first: a, second: b, third: c, fourth: d)
    drop(value.first)
    drop(value.third)
    drop(value.fourth)
    let outside: []u8 = core.make_u8(13)
    let first: []u8 = core.make_u8(17)
    let last: []u8 = core.make_u8(19)
    value.first = first
    value.fourth = last
    return value.first.len + value.second.len + value.fourth.len + outside.len - 54
func main() -> Int:
    return 0
`

func TestAggregateStageCleanupNative(t *testing.T) {
	result, _ := AggregateLocalSourcePipelineForTest(t, aggregateStageCleanupSourceV1)
	AssertAggregateSourceNativeForTest(t, result)
	AssertAggregateSourceNativeForTest(t,
		AggregateLocalSourceIncrementalForTest(t, aggregateStageCleanupSourceV1, result))
}

func AggregateStageCleanupCasesForTest() map[string]string {
	base := aggregateStageCleanupSourceV1
	nested := "struct Wrapper:\n    fields: Fields\n" + base
	nested = strings.Replace(nested, "var value = Fields(first: a, second: b, third: c, fourth: d)",
		"var outer = Wrapper(fields: Fields(first: a, second: b, third: c, fourth: d))", 1)
	nested = strings.ReplaceAll(nested, "value.", "outer.fields.")
	all := AggregateFieldsRestoreSourceForTest()
	all = strings.Replace(all, "    let last: []u8 = core.make_u8(11)\n    pair.second = last\n"+
		"    return observed + pair.first.len + pair.second.len - 25", "    return observed - 7", 1)
	wide := strings.Replace(AggregateLocalWideSourceForTest(), "let wide =", "var wide =", 1)
	wide = strings.Replace(wide, "    drop(wide.f63)\n    return wide.f64.len - 1",
		"    drop(wide.f00)\n    drop(wide.f63)\n    drop(wide.f64)\n"+
			"    let r63: []u8 = core.make_u8(3)\n    let r64: []u8 = core.make_u8(4)\n"+
			"    wide.f63 = r63\n    wide.f64 = r64\n"+
			"    return wide.f01.len + wide.f63.len + wide.f64.len - 8", 1)
	cases := map[string]string{
		"mixed": base, "nested": nested, "wide-65": wide, "all-old-retired": all,
		"one-stage": strings.Replace(base, "    value.fourth = last\n"+
			"    return value.first.len + value.second.len + value.fourth.len + outside.len - 54",
			"    return value.first.len + value.second.len + outside.len + last.len - 54", 1),
		"empty-stage": strings.Replace(strings.Replace(base,
			"core.make_u8(17)", "core.make_u8(0)", 1), "len - 54", "len - 37", 1),
	}
	two := "struct Pair:\n    first: []u8\n    second: []u8\n" + base
	cases["two-roots"] = strings.Replace(two,
		"    return value.first.len + value.second.len + value.fourth.len + outside.len - 54",
		"    let x: []u8 = core.make_u8(2)\n    let y: []u8 = core.make_u8(3)\n"+
			"    var other = Pair(first: x, second: y)\n"+
			"    drop(other.first)\n    drop(other.second)\n"+
			"    let z: []u8 = core.make_u8(5)\n    other.first = z\n"+
			"    return value.first.len + value.second.len + value.fourth.len + outside.len - 54", 1)
	for _, elem := range []string{"u16", "i32"} {
		cases[elem] = strings.ReplaceAll(base, "u8", elem)
	}
	return cases
}

func TestAggregateStageCleanupGenerationsNative(t *testing.T) {
	for name, source := range AggregateStageCleanupCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
			AssertAggregateSourceNativeForTest(t,
				AggregateLocalSourceIncrementalForTest(t, source, result))
		})
	}
}

func TestAggregateStageCleanupExactReverseOrder(t *testing.T) {
	checked, _ := aggregateLocalSourceInputV1(t, aggregateStageCleanupSourceV1)
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range program.Funcs {
		if fn.Name != "exercise" {
			continue
		}
		var order []string
		for _, action := range fn.CleanupPlan {
			order = append(order, action.OwnerPath+":"+action.LeafPath)
		}
		want := []string{"outside:", "last:", "value:second", "first:", "value:"}
		if !reflect.DeepEqual(order, want) || len(fn.CleanupPlan[4].AggregateFieldCleanup) != 2 {
			t.Fatalf("staged cleanup order = %v, want %v", order, want)
		}
		return
	}
	t.Fatal("fixture lacks exercise")
}
