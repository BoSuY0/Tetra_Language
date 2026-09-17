package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

const aggregateInoutSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func exercise() -> Int uses alloc, mem:
    let src = Pair(first: make_u8(19), second: make_u8(37))
    var out = Pair(first: make_u8(7), second: make_u8(11))
    move(src, out)
    return out.first.len + out.second.len - 56
func main() -> Int:
    return 0
`

func AggregateInoutCasesForTest() map[string]string {
	cases := map[string]string{
		"move": aggregateInoutSourceV1,
		"scalar-result": strings.ReplaceAll(strings.Replace(aggregateInoutSourceV1,
			"    move(src, out)", "    let status = move(src, out)", 1),
			"out.second.len - 56", "out.second.len + status - 56"),
		"repeat": strings.Replace(aggregateInoutSourceV1, "    move(src, out)",
			"    let next = Pair(first: make_u8(19), second: make_u8(37))\n"+
				"    move(src, out)\n    move(next, out)", 1),
		"explicit-drop": strings.Replace(aggregateInoutSourceV1,
			"    return out.first.len + out.second.len - 56", "    drop(out)\n    return 0", 1),
		"partial-caller-drop": strings.Replace(aggregateInoutSourceV1,
			"    return out.first.len + out.second.len - 56",
			"    drop(out.first)\n    return out.second.len - 37", 1),
		"empty-source": strings.ReplaceAll(strings.Replace(aggregateInoutSourceV1,
			"make_u8(19)", "make_u8(0)", 1), " - 56", " - 37"),
		"indexed-reads": strings.Replace(aggregateInoutSourceV1,
			"out.first.len + out.second.len - 56", "out.first[18] + out.second[36]", 1),
		"empty-destination": strings.ReplaceAll(strings.ReplaceAll(aggregateInoutSourceV1,
			"make_u8(7)", "make_u8(0)"), "make_u8(11)", "make_u8(0)"),
		"callee-forward": strings.Replace(aggregateInoutSourceV1,
			"func move(src: consume Pair, out: inout Pair) -> Int:",
			"func move(src: consume Pair, out: inout Pair) -> Int:\n"+
				"    return relay(src, out)\n"+
				"func relay(src: consume Pair, out: inout Pair) -> Int:", 1),
		"two-destinations": `
struct Pair:
    first: []u8
    second: []u8
func move_two(a: consume Pair, b: consume Pair, x: inout Pair, y: inout Pair) -> Int:
    x = a
    y = b
    return 0
func exercise() -> Int uses alloc, mem:
    let a = Pair(first: make_u8(19), second: make_u8(37))
    let b = Pair(first: make_u8(7), second: make_u8(11))
    var x = Pair(first: make_u8(3), second: make_u8(5))
    var y = Pair(first: make_u8(13), second: make_u8(17))
    move_two(a, b, x, y)
    return x.first.len + x.second.len + y.first.len + y.second.len - 74
func main() -> Int:
    return 0
`,
	}
	for _, element := range []string{"u16", "i32", "bool"} {
		cases[element] = strings.ReplaceAll(strings.ReplaceAll(aggregateInoutSourceV1,
			"[]u8", "[]"+element), "make_u8", "make_"+element)
	}
	cases["sret-three-leaves"] = aggregateWideInoutSourceV2(3)
	cases["sret-two-live-words"] = aggregateWideInoutSourceV2(65)
	cases["sret-forward"] = strings.Replace(cases["sret-three-leaves"],
		"func move(src: consume Wide, out: inout Wide) -> Int:",
		"func move(src: consume Wide, out: inout Wide) -> Int:\n"+
			"    return relay(src, out)\n"+
			"func relay(src: consume Wide, out: inout Wide) -> Int:", 1)
	cases["sret-repeat"] = strings.Replace(cases["two-destinations"], "    move_two(a, b, x, y)",
		"    let c = Pair(first: make_u8(19), second: make_u8(37))\n"+
			"    let d = Pair(first: make_u8(7), second: make_u8(11))\n"+
			"    move_two(a, b, x, y)\n    move_two(c, d, x, y)", 1)
	return cases
}

func TestAggregateInoutRejectsMutatedNativeLifecycleGroups(t *testing.T) {
	for _, tc := range []struct {
		name, function, prefix string
		kind                   ir.IRInstrKind
	}{
		{"move-header", "move", "move:", ir.IRStoreLocal},
		{"move-token", "move", "move:", ir.IRLoadLocal},
		{"return-state", "move", "inout-return:", ir.IRLoadLocal},
		{"caller-state", "exercise", "inout-call:", ir.IRStoreLocal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, aggregateInoutSourceV1)
			for fi := range result.Program.Funcs {
				fn := &result.Program.Funcs[fi]
				if fn.Name != tc.function {
					continue
				}
				for i := len(fn.Instrs) - 1; i >= 0; i-- {
					instr := &fn.Instrs[i]
					if !strings.HasPrefix(instr.ReleaseInstallSource, tc.prefix) || instr.Kind != tc.kind {
						continue
					}
					if tc.name == "move-token" && !instr.HasOwnerToken {
						continue
					}
					if tc.name == "caller-state" && (i == 0 || fn.Instrs[i-1].Kind != ir.IRCall) {
						continue
					}
					instr.Local++
					if err := result.releaseVerifier.function(fn.Name).validateIR(*fn); err == nil {
						t.Fatal("native lifecycle verifier accepted changed header/token/state storage")
					}
					if err := result.VerifyCanonicalReleaseV1(); err == nil {
						t.Fatal("source-bound verifier accepted changed inout lifecycle")
					}
					return
				}
			}
			t.Fatal("target native lifecycle instruction not found")
		})
	}
}

func TestAggregateInoutCopiesLiveWordsWithoutMintingFlags(t *testing.T) {
	result, _ := AggregateLocalSourcePipelineForTest(t, aggregateInoutSourceV1)
	f := result.releaseVerifier.function("move")
	var source, target canonicalReleaseBinding
	for _, binding := range f.bindings {
		if binding.localName == "src" && binding.entry {
			source = binding
		}
		if binding.localName == "out" && !binding.entry {
			target = binding
		}
	}
	if len(source.binding.DropFlags) != 2 || len(target.binding.DropFlags) != 2 {
		t.Fatal("missing source and replacement live-state bindings")
	}
	from := f.dropStateLocals[source.binding.DropFlags[0].StateValueID]
	to := f.dropStateLocals[target.binding.DropFlags[0].StateValueID]
	for fi := range result.Program.Funcs {
		fn := &result.Program.Funcs[fi]
		if fn.Name != "move" {
			continue
		}
		for i, instr := range fn.Instrs {
			if instr.Kind != ir.IRStoreLocal || instr.Local != to {
				continue
			}
			if from == to || i == 0 || fn.Instrs[i-1].Kind != ir.IRLoadLocal ||
				fn.Instrs[i-1].Local != from {
				t.Fatal("replacement does not copy the exact incoming live-state word")
			}
			fn.Instrs[i-1].Kind, fn.Instrs[i-1].Imm = ir.IRConstI32, 3
			if err := f.validateIR(*fn); err == nil {
				t.Fatal("all-live constant replaced authenticated incoming state")
			}
			return
		}
	}
	t.Fatal("live-state copy not found")
}

func TestAggregateInoutCopiesAuthorityStateAndHeaders(t *testing.T) {
	for name, source := range AggregateInoutCasesForTest() {
		t.Run(name, func(t *testing.T) {
			result, _ := AggregateLocalSourcePipelineForTest(t, source)
			AssertAggregateSourceNativeForTest(t, result)
		})
	}
}
