package semantics

import (
	"maps"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestThrowingAggregateTryUsesDataflowV1(t *testing.T) {
	program, err := frontend.Parse([]byte(`enum Failure:
    case failed
struct Pair:
    first: []u8
    second: []i32
func make(fail: Bool) -> Pair throws Failure uses alloc, mem:
    let first: []u8 = core.make_u8(2)
    let second: []i32 = core.make_i32(2)
    if fail:
        throw Failure.failed
    return Pair(first: first, second: second)
func inspect(fail: Bool) -> Int throws Failure uses alloc, mem:
    let guard: []u8 = core.make_u8(3)
    let pair: Pair = try make(fail)
    return pair.first.len + pair.second.len + guard.len - 7
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := checkReleaseDataflowLaneV1(program, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"make", "inspect"} {
		sig := checked.FuncSigs[name]
		if sig.ReleaseLifecycleUnsupported != "" {
			t.Fatalf("%s release quarantine = %q", name, sig.ReleaseLifecycleUnsupported)
		}
	}
	remoteFuncs := maps.Clone(checked.FuncSigs)
	remote := remoteFuncs["make"]
	remote.ReleaseContractLocal = false
	remote.ReturnReleaseDescriptor = nil
	remoteFuncs["make"] = remote
	for _, fn := range checked.Funcs {
		if fn.Name == "inspect" && CheckedFunctionCanUseReleaseDataflowV1(
			fn, remoteFuncs, checked.Types,
		) {
			t.Fatal("imported throwing aggregate without descriptor entered dataflow")
		}
	}
}

func TestThrowingAggregateTryKeepsUnprovedShapesQuarantinedV1(t *testing.T) {
	for _, test := range []struct {
		name, source string
	}{
		{
			name: "nested return expression",
			source: `enum Failure:
    case failed
struct Pair:
    first: []u8
struct Outer:
    pair: Pair
func make(fail: Bool) -> Pair throws Failure uses alloc, mem:
    if fail:
        throw Failure.failed
    return Pair(first: core.make_u8(2))
func inspect(fail: Bool) -> Outer throws Failure uses alloc, mem:
    return Outer(pair: try make(fail))
func main() -> Int:
    return 0
`,
		},
		{
			name: "owned overwrite",
			source: `enum Failure:
    case failed
struct Pair:
    first: []u8
func make(fail: Bool) -> Pair throws Failure uses alloc, mem:
    if fail:
        throw Failure.failed
    return Pair(first: core.make_u8(2))
func inspect(fail: Bool) -> Int throws Failure uses alloc, mem:
    var pair: Pair = Pair(first: core.make_u8(1))
    pair = try make(fail)
    return pair.first.len
func main() -> Int:
    return 0
`,
		},
		{
			name: "consumed owner argument",
			source: `enum Failure:
    case failed
struct Pair:
    first: []u8
func make(seed: consume []u8, fail: Bool) -> Pair throws Failure uses mem:
    if fail:
        throw Failure.failed
    return Pair(first: seed)
func inspect(fail: Bool) -> Int throws Failure uses alloc, mem:
    let seed: []u8 = core.make_u8(2)
    let pair: Pair = try make(seed, fail)
    return pair.first.len
func main() -> Int:
    return 0
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			program, err := frontend.Parse([]byte(test.source))
			if err != nil {
				t.Fatal(err)
			}
			checked, err := checkReleaseDataflowLaneV1(program, true)
			if err != nil {
				t.Fatal(err)
			}
			if checked.FuncSigs["inspect"].ReleaseLifecycleUnsupported == "" {
				t.Fatal("unproved try shape escaped release quarantine")
			}
		})
	}
}
