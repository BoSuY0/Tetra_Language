package lower

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

const aggregateInoutViewSourceV1 = `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func replace_view(view: []u8) -> Int uses alloc, mem:
    let src = Pair(left: make_u8(19), right: make_u8(37))
    var out = Pair(left: view, right: view)
    move(src, out)
    return out.left.len + out.right.len - 56
func exercise() -> Int uses alloc, mem:
    let view = make_u8(5)
    let result = replace_view(view)
    return result + view.len - 5
func main() -> Int:
    return 0
`

func TestAggregateInoutReplacesBorrowedDestination(t *testing.T) {
	for name, source := range AggregateInoutViewCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

func TestAggregateInoutReplacesMixedDestination(t *testing.T) {
	for name, source := range AggregateInoutMixedCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

func TestAggregateInoutReplacesBorrowedAliasDestination(t *testing.T) {
	for name, source := range AggregateInoutAliasCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

const aggregateInoutRegionSourceV1 = `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func exercise() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(128)
        let view = core.island_make_u8(owner, 5)
        let src = Pair(left: make_u8(19), right: make_u8(37))
        var out = Pair(left: view, right: view)
        move(src, out)
        let result = out.left.len + out.right.len + view.len - 61
        drop(out)
        drop(owner)
        return result
func main() -> Int:
    return 0
`

func TestAggregateInoutReplacesLocalRegionDestination(t *testing.T) {
	for name, source := range AggregateInoutRegionCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}

func AggregateInoutRegionCasesForTest() map[string]string {
	cases := map[string]string{"region": aggregateInoutRegionSourceV1}
	cases["empty"] = strings.NewReplacer("owner, 5", "owner, 0", "view.len - 61", "view.len - 56").
		Replace(aggregateInoutRegionSourceV1)
	cases["mixed"] = strings.Replace(aggregateInoutRegionSourceV1,
		"left: view", "left: make_u8(7)", 1)
	cases["read-after-owned-drop"] = strings.NewReplacer(
		"let view =", "var view =",
		"        let src =", "        view[0] = 13\n        let src =",
		"        let result = out.left.len + out.right.len + view.len - 61\n        drop(out)",
		"        drop(out)\n        let result = view[0] + view.len - 18",
	).Replace(aggregateInoutRegionSourceV1)
	cases["owner-drop-before-owned-read"] = strings.NewReplacer(
		"        drop(owner)\n", "",
		"        let result = out.left.len + out.right.len + view.len - 61",
		"        drop(owner)\n        let result = out.left.len + out.right.len - 56",
	).Replace(aggregateInoutRegionSourceV1)
	cases["two-regions"] = strings.NewReplacer(
		"        let src =", "        let second: island = core.island_new(128)\n"+
			"        let second_view = core.island_make_u8(second, 7)\n        let src =",
		"right: view", "right: second_view",
		"        drop(owner)\n", "        drop(owner)\n        drop(second)\n",
	).Replace(aggregateInoutRegionSourceV1)
	cases["implicit-owner-drop"] = strings.Replace(aggregateInoutRegionSourceV1,
		"        drop(owner)\n", "", 1)
	for _, element := range []string{"u16", "i32", "bool"} {
		cases[element] = strings.NewReplacer("[]u8", "[]"+element,
			"make_u8", "make_"+element).Replace(aggregateInoutRegionSourceV1)
	}
	return cases
}

func AggregateInoutAliasCasesForTest() map[string]string {
	views, mixed := AggregateInoutViewCasesForTest(), AggregateInoutMixedCasesForTest()
	cases := map[string]string{}
	for name, source := range map[string]string{
		"borrowed": views["borrowed"], "partial-drop": views["partial-drop"],
		"sret": views["sret"], "mixed-left": mixed["borrowed-left"],
		"mixed-right": mixed["borrowed-right"], "two-owned": mixed["two-owned"],
		"wide-63": mixed["wide-owned-63"], "wide-64": mixed["wide-owned-64"],
	} {
		for _, chain := range []bool{false, true} {
			prefix := "    let alias = view\n"
			if chain {
				prefix = "    let first = view\n    let alias = first\n"
			}
			variant := strings.ReplaceAll(source, ": view", ": alias")
			variant = strings.Replace(variant, "    var out =", prefix+"    var out =", 1)
			if name == "partial-drop" {
				variant = strings.Replace(variant, "out.right.len + view.len",
					"out.right.len + alias.len", 1)
			}
			cases[fmt.Sprintf("%s-chain-%t", name, chain)] = variant
		}
	}
	return cases
}

func AggregateInoutMixedCasesForTest() map[string]string {
	cases := map[string]string{}
	for name, source := range AggregateInoutViewCasesForTest() {
		maker := "make_u8"
		if name == "u16" || name == "i32" || name == "bool" {
			maker = "make_" + name
		}
		for _, field := range []string{"left", "right"} {
			cases[name+"-"+field] = strings.Replace(source, field+": view",
				field+": "+maker+"(7)", 1)
		}
	}
	cases["named-leaf"] = strings.Replace(cases["borrowed-left"],
		"    var out = Pair(left: make_u8(7)",
		"    let old = make_u8(7)\n    var out = Pair(left: old", 1)
	cases["empty-owned"] = strings.Replace(cases["borrowed-left"], "make_u8(7)", "make_u8(0)", 1)
	cases["two-owned"] = strings.Replace(cases["sret-left"], "right: view", "right: make_u8(11)", 1)
	cases["scalar-argument"] = strings.NewReplacer(
		"func move(src: consume Pair, out: inout Pair)",
		"func move(src: consume Pair, offset: Int, out: inout Pair)",
		"    out = src\n    return 0", "    out = src\n    return offset",
		"    move(src, out)", "    let offset = move(src, 11, out)",
		"out.right.len - 56", "out.right.len + offset - 67",
	).Replace(cases["borrowed-left"])
	for _, owned := range []int{0, 1, 63, 64} {
		const leaves = 65
		source := aggregateWideInoutSourceV2(leaves)
		source = strings.Replace(source, "func exercise() -> Int uses alloc, mem:",
			"func replace_view(view: []u8) -> Int uses alloc, mem:", 1)
		for i := 0; i < leaves; i++ {
			if i != owned {
				source = strings.Replace(source, fmt.Sprintf("field%d: make_u8(%d)", i, i+1+leaves),
					fmt.Sprintf("field%d: view", i), 1)
			}
		}
		// Numeric field order must equal canonical lexical flag order so
		// cases 63 and 64 exercise the word boundary and the high u64 bit.
		for i := 0; i < 10; i++ {
			source = strings.NewReplacer(fmt.Sprintf("field%d:", i),
				fmt.Sprintf("field%02d:", i), fmt.Sprintf(".field%d.", i),
				fmt.Sprintf(".field%02d.", i)).Replace(source)
		}
		source = strings.Replace(source, "func main() -> Int:",
			"func exercise() -> Int uses alloc, mem:\n    let view = make_u8(5)\n"+
				"    let result = replace_view(view)\n    return result + view.len - 5\n"+
				"func main() -> Int:", 1)
		cases[fmt.Sprintf("wide-owned-%d", owned)] = source
	}
	return cases
}

func AggregateInoutViewCasesForTest() map[string]string {
	cases := map[string]string{
		"borrowed": aggregateInoutViewSourceV1,
		"empty-view": strings.ReplaceAll(strings.Replace(aggregateInoutViewSourceV1,
			"make_u8(5)", "make_u8(0)", 1), "view.len - 5", "view.len"),
		"partial-drop": strings.Replace(aggregateInoutViewSourceV1,
			"    return out.left.len + out.right.len - 56",
			"    drop(out.left)\n    return out.right.len + view.len - 42", 1),
		"whole-drop": strings.Replace(aggregateInoutViewSourceV1,
			"    return out.left.len + out.right.len - 56",
			"    drop(out)\n    return view.len - 5", 1),
		"repeated": strings.Replace(aggregateInoutViewSourceV1, "    move(src, out)",
			"    let next = Pair(left: make_u8(19), right: make_u8(37))\n"+
				"    move(src, out)\n    move(next, out)", 1),
	}
	cases["consume-returned"] = strings.Replace(strings.Replace(aggregateInoutViewSourceV1,
		"func replace_view", "func dispose(value: consume Pair) -> Int uses mem:\n"+
			"    drop(value)\n    return 0\nfunc replace_view", 1),
		"    return out.left.len + out.right.len - 56", "    return dispose(out) + view.len - 5", 1)
	cases["sret"] = strings.NewReplacer(
		"    right: []u8", "    right: []u8\n    third: []u8",
		"right: make_u8(37))", "right: make_u8(37), third: make_u8(43))",
		"right: view)", "right: view, third: view)",
		"out.right.len - 56", "out.right.len + out.third.len - 99",
	).Replace(aggregateInoutViewSourceV1)
	for _, element := range []string{"u16", "i32", "bool"} {
		cases[element] = strings.NewReplacer("[]u8", "[]"+element,
			"make_u8", "make_"+element).Replace(aggregateInoutViewSourceV1)
	}
	return cases
}

func TestAggregateInoutRejectsChangedInactiveMetadata(t *testing.T) {
	for _, lane := range []int{0, 1, 2} {
		result, _ := AggregateLocalSourcePipelineForTest(t, aggregateInoutViewSourceV1)
		changed := false
		for fi := range result.Program.Funcs {
			fn := &result.Program.Funcs[fi]
			if fn.Name != "replace_view" {
				continue
			}
			for index, instr := range fn.Instrs {
				if instr.Kind != ir.IRCall || instr.Name != "move" {
					continue
				}
				at := index - 3 + lane
				if at < 0 || fn.Instrs[at].Kind != ir.IRConstI32 || fn.Instrs[at].Imm != 0 {
					t.Fatal("inactive metadata is not three exact zero-valued slots")
				}
				fn.Instrs[at].Imm = 1
				changed = true
			}
		}
		if !changed || result.VerifyCanonicalReleaseV1() == nil {
			t.Fatal("native source proof accepted changed inactive token/live state")
		}
	}
}

func TestAggregateInoutRejectsChangedMixedMetadata(t *testing.T) {
	for _, change := range []string{"owned-token", "borrowed-token", "live-mask", "consume"} {
		t.Run(change, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t,
				AggregateInoutMixedCasesForTest()["borrowed-left"])
			changed := false
			for fi := range result.Program.Funcs {
				fn := &result.Program.Funcs[fi]
				if fn.Name != "replace_view" {
					continue
				}
				for index, instr := range fn.Instrs {
					if instr.Kind != ir.IRCall || instr.Name != "move" {
						continue
					}
					if change == "consume" {
						if len(instr.ReleaseConsumePlans) != 2 {
							t.Fatal("missing aggregate and scalar consume plans")
						}
						fn.Instrs[index].ReleaseConsumePlans = instr.ReleaseConsumePlans[:1]
					} else {
						offset := map[string]int{"owned-token": 2, "borrowed-token": 3, "live-mask": 1}
						metadata := &fn.Instrs[index-offset[change]]
						if change == "owned-token" {
							if metadata.Kind != ir.IRLoadLocal {
								t.Fatal("owned token must come from its exact allocation local")
							}
							metadata.Local++
						} else {
							if metadata.Kind != ir.IRConstI32 {
								t.Fatal("borrowed token and mixed live mask must be exact constants")
							}
							metadata.Imm ^= 1
						}
					}
					changed = true
				}
			}
			if !changed || result.VerifyCanonicalReleaseV1() == nil {
				t.Fatal("native source proof accepted changed mixed token/live state or consume plan")
			}
		})
	}
}

func TestAggregateInoutInactiveProofRequiresCheckedInoutContract(t *testing.T) {
	checked, state := aggregateLocalSourceInputV1(t, aggregateInoutViewSourceV1)
	var fn plir.Function
	for _, candidate := range state.PLIR.Funcs {
		if candidate.Name == "replace_view" {
			fn = candidate
		}
	}
	if fn.Name == "" {
		t.Fatal("missing caller PLIR")
	}
	f := &canonicalReleaseFunction{}
	if err := f.prepareInactiveInoutV1(fn, state.PLIR.ReleaseDescriptorPool,
		checked.FuncSigs); err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["move"]
	sig.ParamOwnership = append([]string(nil), sig.ParamOwnership...)
	sig.ParamOwnership[1] = "consume"
	checked.FuncSigs["move"] = sig
	if err := (&canonicalReleaseFunction{}).prepareInactiveInoutV1(fn,
		state.PLIR.ReleaseDescriptorPool, checked.FuncSigs); err == nil {
		t.Fatal("borrowed headers became allocation authority at an ordinary consume boundary")
	}
}
