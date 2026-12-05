package memory_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const borrowReturnFramePreludeV2 = `
struct FrameBox:
    bytes: []u8
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
`

func TestBorrowReturnFrameBirthRefusesAtCheckV2(t *testing.T) {
	t.Parallel()
	for _, canonical := range []bool{false, true} {
		for _, test := range []struct {
			name, body string
		}{
			{"direct_birth", `func view(seed: borrow []u8) -> borrow []u8 uses alloc, mem:
    return fill()
`},
			{"local_birth", `func view(seed: borrow []u8) -> borrow []u8 uses alloc, mem:
    let xs: []u8 = fill()
    return xs
`},
			{"aggregate_local_birth", `func view(seed: borrow FrameBox) -> borrow FrameBox uses alloc, mem:
    let xs: []u8 = fill()
    let box: FrameBox = FrameBox(bytes: xs)
    return box
`},
			{"branch_birth", `func view(seed: borrow []u8, flag: Bool) -> borrow []u8 uses alloc, mem:
    if flag:
        let xs: []u8 = fill()
        return xs
    return seed
`},
			{"consume_parameter", `func view(seed: consume []u8) -> borrow []u8:
    return seed
`},
		} {
			lane := "default"
			if canonical {
				lane = "v2"
			}
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				_, err := checkBorrowReturnSourceV2(borrowReturnFramePreludeV2+test.body, canonical)
				if err == nil || !strings.Contains(err.Error(),
					"borrow result requires caller storage from a borrow or inout parameter") {
					t.Fatalf("check = %v, want frame-born borrow refusal", err)
				}
			})
		}
	}
}

func TestBorrowReturnParameterPathsRemainValidV2(t *testing.T) {
	t.Parallel()
	for _, canonical := range []bool{false, true} {
		for _, body := range []string{
			`func view(seed: borrow []u8) -> borrow []u8:
    return seed
`,
			`func view(seed: borrow FrameBox) -> borrow []u8:
    return seed.bytes
`,
			`func view(seed: borrow []u8) -> borrow []u8:
    let alias: []u8 = seed.borrow()
    return alias
`,
			`func view(seed: borrow []u8) -> borrow []u8 uses alloc, mem:
    let local: []u8 = fill()
    drop(local)
    return seed
`,
		} {
			checked, err := checkBorrowReturnSourceV2(borrowReturnFramePreludeV2+body, canonical)
			if err != nil {
				t.Fatalf("borrow parameter check: %v", err)
			}
			prog, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(prog); err != nil {
				t.Fatalf("borrow parameter PLIR: %v", err)
			}
		}
	}
}

func TestBorrowReturnCollectionParameterAuthoritiesV2(t *testing.T) {
	t.Parallel()
	const declarations = "struct Bag:\n    items: [][]u8\nstruct Outer:\n    inner: Bag\n"
	for _, explicit := range []bool{false, true} {
		lane := "auto"
		if explicit {
			lane = "v2"
		}
		for _, test := range []struct {
			name, body string
			refuse     bool
		}{
			{"parameter", "func first(b: borrow Bag) -> borrow Bag:\n    return b\n", false},
			{"collection_field", "func items(b: borrow Bag) -> borrow [][]u8:\n    return b.items\n", false},
			{"nested_field", "func inner(o: borrow Outer) -> borrow Bag:\n    return o.inner\n", false},
			{
				"borrowed_literal_fields",
				"func wrap(xs: borrow [][]u8) -> borrow Bag:\n    return Bag(items: xs)\n",
				false,
			},
			{
				"forward",
				"func first(b: borrow Bag) -> borrow Bag:\n    return b\n" +
					"func again(b: borrow Bag) -> borrow Bag:\n    return first(b)\n",
				false,
			},
			{"inout_caller_storage", "func view(b: inout Bag) -> borrow Bag:\n    return b\n", false},
			{
				"consumed_is_not_borrowed_authority",
				"func mk(seed: borrow Bag, xs: consume [][]u8) -> borrow [][]u8:\n" +
					"    return xs\n",
				true,
			},
		} {
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				file, err := frontend.ParseFile(
					[]byte(declarations+test.body+"func main() -> Int:\n    return 0\n"),
					"collection-borrow-source.tetra",
				)
				if err != nil {
					t.Fatal(err)
				}
				world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file}}
				_, err = semantics.CheckWorldOpt(world, semantics.CheckOptions{
					RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
				})
				if test.refuse {
					want := "borrow result requires caller storage from a borrow or inout parameter"
					if explicit && test.name == "consumed_is_not_borrowed_authority" {
						want = "borrowed return of a collection must borrow from a parameter"
					}
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Fatalf("check = %v, want parameter-authority refusal", err)
					}
				} else if err != nil {
					t.Fatalf("borrowed parameter storage = %v", err)
				}
			})
		}
	}
}

func TestBorrowReturnCallerStorageAuthoritiesV2(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		lane := "default"
		if explicit {
			lane = "v2"
		}
		for _, test := range []struct {
			name, body string
			refuse     bool
		}{
			{"inout_root", "func view(seed: inout []u8) -> borrow []u8:\n    return seed\n", false},
			{
				"inout_field",
				"func view(seed: inout FrameBox) -> borrow []u8:\n    return seed.bytes\n",
				false,
			},
			{
				"inout_forwarded_call",
				"func first(seed: borrow []u8) -> borrow []u8:\n    return seed\n" +
					"func view(seed: inout FrameBox) -> borrow []u8:\n" +
					"    return first(seed.bytes)\n",
				false,
			},
			{"consumed_parameter", "func view(seed: consume []u8) -> borrow []u8:\n    return seed\n", true},
			{
				"consumed_field",
				"func view(seed: consume FrameBox) -> borrow []u8:\n    return seed.bytes\n",
				true,
			},
			{
				"frame_born",
				"func view(seed: inout []u8) -> borrow []u8 uses alloc, mem:\n" +
					"    return fill()\n",
				true,
			},
		} {
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				checked, err := checkBorrowReturnSourceV2(borrowReturnFramePreludeV2+test.body, explicit)
				if test.refuse {
					if err == nil || !strings.Contains(err.Error(),
						"borrow result requires caller storage from a borrow or inout parameter") {
						t.Fatalf("check = %v, want caller-storage refusal", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				prog, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				if err := plir.VerifyProgram(prog); err != nil {
					t.Fatalf("caller-storage PLIR = %v", err)
				}
			})
		}
	}
}

func TestBorrowReturnEffectiveParameterAuthoritiesV2(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		lane := "default"
		if explicit {
			lane = "v2"
		}
		for _, test := range []struct {
			name, body string
			refuse     bool
		}{
			{"default_slice", "func view(seed: []u8) -> borrow []u8:\n    return seed\n", false},
			{"default_field", "func view(seed: FrameBox) -> borrow []u8:\n    return seed.bytes\n", false},
			{
				"default_alias",
				"func view(seed: []u8) -> borrow []u8:\n    let alias: []u8 = seed\n" +
					"    return alias\n",
				false,
			},
			{
				"default_forward",
				"func first(seed: []u8) -> borrow []u8:\n    return seed\n" +
					"func view(seed: []u8) -> borrow []u8:\n    return first(seed)\n",
				false,
			},
			{"default_island", "func view(owner: island) -> borrow island:\n    return owner\n", false},
			{
				"borrow_island",
				"func view(owner: borrow island) -> borrow island:\n    return owner\n",
				false,
			},
			{
				"default_island_u8",
				"func view(owner: island) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    return core.island_make_u8(owner, 2)\n",
				false,
			},
			{
				"default_island_u16",
				"func view(owner: island) -> borrow []u16 uses alloc, islands, mem:\n" +
					"    return core.island_make_u16(owner, 2)\n",
				false,
			},
			{
				"default_island_i32",
				"func view(owner: island) -> borrow []i32 uses alloc, islands, mem:\n" +
					"    return core.island_make_i32(owner, 2)\n",
				false,
			},
			{
				"default_island_bool",
				"func view(owner: island) -> borrow []bool uses alloc, islands, mem:\n" +
					"    return core.island_make_bool(owner, 2)\n",
				false,
			},
			// Default keeps this call gate; explicit v2 follows the Wave 7 successor.
			{
				"borrow_island_allocation_call_gate",
				"func view(owner: borrow island) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    return core.island_make_u8(owner, 2)\n",
				true,
			},
			{
				"default_island_allocation_alias",
				"func view(owner: island) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    let bytes: []u8 = core.island_make_u8(owner, 2)\n    return bytes\n",
				false,
			},
			{
				"default_island_allocation_forward",
				"func first(owner: island) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    return core.island_make_u8(owner, 2)\n" +
					"func view(owner: island) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    return first(owner)\n",
				false,
			},
			{"consumed_slice", "func view(seed: consume []u8) -> borrow []u8:\n    return seed\n", true},
			{
				"frame_born_slice",
				"func view(seed: []u8) -> borrow []u8 uses alloc, mem:\n    return fill()\n",
				true,
			},
			{
				"consumed_island",
				"func view(owner: consume island) -> borrow island:\n    return owner\n",
				true,
			},
			{
				"consumed_island_allocation",
				"func view(owner: consume island) -> borrow []u8 uses alloc, islands, mem:" +
					"\n    return core.island_make_u8(owner, 2)\n",
				true,
			},
			{
				"consumed_island_allocation_alias",
				"func view(owner: consume island) -> borrow []u8 uses alloc, islands, mem:" +
					"\n    let bytes: []u8 = core.island_make_u8(owner, 2)\n    return bytes\n",
				true,
			},
			{
				"local_island",
				"func view(seed: island) -> borrow island uses alloc, islands, mem:\n" +
					"    island(64) as owner:\n        return owner\n    return seed\n",
				true,
			},
			{
				"local_island_allocation",
				"func view(seed: []u8) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    island(64) as owner:\n        return core.island_make_u8(owner, 2)\n" +
					"    return seed\n",
				true,
			},
			{
				"local_island_allocation_alias",
				"func view(seed: []u8) -> borrow []u8 uses alloc, islands, mem:\n" +
					"    island(64) as owner:\n" +
					"        let bytes: []u8 = core.island_make_u8(owner, 2)\n" +
					"        return bytes\n    return seed\n",
				true,
			},
		} {
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				checked, err := checkBorrowReturnSourceV2(borrowReturnFramePreludeV2+test.body, explicit)
				if test.name == "borrow_island_allocation_call_gate" {
					if requireIslandBorrowedMakeSuccessorV7(t, explicit, err) {
						return
					}
					if err == nil || !strings.Contains(err.Error(),
						"borrowed value derived from 'owner' cannot be passed to non-borrow parameter") {
						t.Fatalf("check = %v, want the predecessor Island call refusal", err)
					}
					return
				}
				if test.refuse {
					if diagnostic, ok := frontend.DiagnosticForError(err); !ok || diagnostic.Code != "TETRA2102" {
						t.Fatalf("check = %v, want borrowed-source TETRA2102 refusal", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				prog, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				if err := plir.VerifyProgram(prog); err != nil {
					t.Fatalf("effective parameter authority PLIR = %v", err)
				}
			})
		}
	}
}

func TestBorrowReturnInoutReplacementRefusesAtCheckV2(t *testing.T) {
	t.Parallel()
	const declarations = "struct FramePair:\n    left: []u8\n    right: []u8\n" +
		"struct FrameSized:\n    bytes: []u8\n    size: Int\n"
	const borrowview = "func borrowview(xs: borrow []u8) -> borrow []u8:\n    return xs\n"
	for _, explicit := range []bool{false, true} {
		lane := "default"
		if explicit {
			lane = "v2"
		}
		for _, test := range []struct {
			name, body string
			refuse     bool
		}{
			{
				"replaced_field",
				"func bad(seed: inout FrameBox) -> borrow []u8 uses alloc, mem:\n" +
					"    seed.bytes = fill()\n    return seed.bytes\n",
				true,
			},
			{
				"consumed_replacement",
				"func bad(seed: inout FrameBox, xs: consume []u8) -> borrow []u8:\n" +
					"    seed.bytes = xs\n    return seed.bytes\n",
				true,
			},
			{
				"replaced_aggregate",
				"func bad(seed: inout FrameBox) -> borrow FrameBox uses alloc, mem:\n" +
					"    seed.bytes = fill()\n    return seed\n",
				true,
			},
			{
				"saved_view",
				"func bad(seed: inout FrameBox) -> borrow []u8 uses alloc, mem:\n" +
					"    let old: []u8 = borrowview(seed.bytes)\n    seed.bytes = fill()\n" +
					"    return old\n",
				true,
			},
			{
				"saved_literal",
				"func bad(seed: inout FrameBox) -> borrow FrameBox uses alloc, mem:\n" +
					"    let old: FrameBox = FrameBox(bytes: seed.bytes)\n" +
					"    seed.bytes = fill()\n    return old\n",
				true,
			},
			{
				"unmodified_sibling",
				"func view(seed: inout FramePair) -> borrow []u8 uses alloc, mem:\n" +
					"    seed.left = fill()\n    return seed.right\n",
				false,
			},
			{
				"scalar_write",
				"func view(seed: inout FrameSized) -> borrow []u8:\n    seed.size = 2\n" +
					"    return seed.bytes\n",
				false,
			},
			{
				"unrelated_parameter",
				"func view(seed: inout FrameBox, other: inout FrameBox) -> borrow []u8 uses" +
					" alloc, mem:\n    other.bytes = fill()\n    return seed.bytes\n",
				false,
			},
		} {
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				file, err := frontend.ParseFile([]byte(declarations+borrowReturnFramePreludeV2+borrowview+
					test.body+"func main() -> Int:\n    return 0\n"), "inout-borrow-generation.tetra")
				if err != nil {
					t.Fatal(err)
				}
				world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
					ByModule: map[string]*frontend.FileAST{file.Module: file}}
				checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
					RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: explicit,
				})
				if test.refuse {
					if diagnostic, ok := frontend.DiagnosticForError(err); !ok || diagnostic.Code != "TETRA2102" ||
						!strings.Contains(diagnostic.Message, "live incoming owner generation") {
						t.Fatalf("check = %v, want inout owner-generation refusal", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				prog, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				if test.name == "unmodified_sibling" || test.name == "unrelated_parameter" {
					// The separate inout writeback still carries release authority
					// at the borrow terminal. Keep that PLIR boundary closed.
					err := plir.VerifyProgram(prog)
					if err == nil || !strings.Contains(err.Error(),
						"borrow-return terminal carries live release binding") {
						t.Fatalf("inout writeback PLIR = %v, want the unchanged release-binding guard", err)
					}
					return
				}
				if err := plir.VerifyProgram(prog); err != nil {
					t.Fatalf("unchanged caller-storage PLIR = %v", err)
				}
			})
		}
	}
}

func TestBorrowReturnActiveEnumCaseAuthoritiesV2(t *testing.T) {
	t.Parallel()
	const choice = "enum ReturnChoice:\n    case first([]u8)\n" +
		"    case second([]u8)\n    case pair([]u8, []u8)\n"
	for _, explicit := range []bool{false, true} {
		lane := "default"
		if explicit {
			lane = "v2"
		}
		for _, test := range []struct {
			name, body string
			refuse     bool
		}{
			{
				"disjoint_borrowed_cases",
				"func choose(flag: Bool, first: borrow []u8, second: borrow []u8) -> borrow" +
					" ReturnChoice:\n    if flag:\n" +
					"        return ReturnChoice.first(first.borrow())\n" +
					"    return ReturnChoice.second(second.borrow())\n",
				false,
			},
			{
				"disjoint_default_cases",
				"func choose(flag: Bool, first: []u8, second: []u8) -> borrow ReturnChoice:" +
					"\n    if flag:\n        return ReturnChoice.first(first)\n" +
					"    return ReturnChoice.second(second)\n",
				false,
			},
			{
				"borrowed_pair",
				"func choose(first: borrow []u8, second: borrow []u8) -> borrow ReturnChoic" +
					"e:\n    return ReturnChoice.pair(first.borrow(), second.borrow())\n",
				false,
			},
			{
				"consumed_payload",
				"func choose(first: consume []u8) -> borrow ReturnChoice:\n" +
					"    return ReturnChoice.first(first)\n",
				true,
			},
			{
				"frame_born_payload",
				"func choose() -> borrow ReturnChoice uses alloc, mem:\n" +
					"    let local: []u8 = fill()\n    return ReturnChoice.first(local)\n",
				true,
			},
			{
				"mixed_borrowed_and_frame_payloads",
				"func choose(first: borrow []u8) -> borrow ReturnChoice uses alloc, mem:\n" +
					"    let local: []u8 = fill()\n" +
					"    return ReturnChoice.pair(first.borrow(), local)\n",
				true,
			},
		} {
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				checked, err := checkBorrowReturnSourceV2(
					choice+borrowReturnFramePreludeV2+test.body, explicit,
				)
				if test.refuse {
					if err == nil || !strings.Contains(err.Error(),
						"borrow result requires caller storage") {
						t.Fatalf("enum payload check = %v, want caller-storage refusal", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				prog, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				if err := plir.VerifyProgram(prog); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestBorrowReturnOwnedConsumeProjectionV2(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		lane := "default"
		if explicit {
			lane = "v2"
		}
		for _, test := range []struct{ name, body string }{
			{"plain", `func wrap(xs: consume []u8) -> []u8:
    return xs
`},
			{"throwing", `func wrap(xs: consume []u8, fail: Bool) -> []u8 throws Failure:
    if fail:
        throw Failure.failed
    return xs
`},
			{"all_return_branches", `func wrap(xs: consume []u8, flag: Bool) -> []u8:
    if flag:
        return xs
    return xs
`},
		} {
			t.Run(lane+"/"+test.name, func(t *testing.T) {
				checked, err := checkBorrowReturnSourceV2("enum Failure:\n    case failed\n"+
					borrowReturnFramePreludeV2+test.body, explicit)
				if err != nil {
					t.Fatal(err)
				}
				if sig := checked.FuncSigs["wrap"]; sig.ReturnOwnership != "owned" {
					t.Fatalf("checked ownership = %q, want owned", sig.ReturnOwnership)
				}
				prog, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				if err := plir.VerifyProgram(prog); err != nil {
					t.Fatal(err)
				}
				for _, fn := range prog.Funcs {
					if fn.Name == "wrap" && (fn.Summary == nil || fn.Summary.ReturnOwnership != "owned") {
						t.Fatal("owned consume return projected a borrowed result")
					}
				}
			})
		}
	}
}

func TestBorrowReturnOwnedProjectionRequiresEveryReturnV2(t *testing.T) {
	t.Parallel()
	for _, explicit := range []bool{false, true} {
		for _, returns := range []struct{ first, last, diagnostic string }{
			{"xs", "ys", "mixes owned allocation and borrowed authority"},
			{"ys", "xs", "borrowed local 'ys' cannot escape via return"},
		} {
			t.Run(returns.first+"_then_"+returns.last, func(t *testing.T) {
				body := "func wrap(xs: consume []u8, ys: borrow []u8, flag: Bool) -> []u8:\n" +
					"    if flag:\n        return " + returns.first + "\n    return " + returns.last + "\n"
				_, err := checkBorrowReturnSourceV2(borrowReturnFramePreludeV2+body, explicit)
				if err == nil || !strings.Contains(err.Error(), returns.diagnostic) {
					t.Fatalf("check = %v, want all-return authority refusal", err)
				}
			})
		}
	}
}

func TestBorrowReturnPLIRRejectsReleaseBindingV2(t *testing.T) {
	t.Parallel()
	checked, err := checkBorrowReturnSourceV2(borrowReturnFramePreludeV2, true)
	if err != nil {
		t.Fatal(err)
	}
	prog, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := plir.VerifyProgram(prog); err != nil {
		t.Fatal(err)
	}
	for index := range prog.Funcs {
		fn := &prog.Funcs[index]
		if fn.Name != "fill" {
			continue
		}
		fn.Summary.ReturnOwnership = "borrow"
		fn.Summary.ReturnReleaseDescriptor = nil
	}
	if err := plir.VerifyProgram(prog); err == nil ||
		!strings.Contains(err.Error(), "borrow-return terminal carries live release binding") {
		t.Fatalf("mutated borrow return = %v, want release binding refusal", err)
	}
}

func checkBorrowReturnSourceV2(source string, canonical bool) (*semantics.CheckedProgram, error) {
	file, err := frontend.ParseFile(
		[]byte(source+"\nfunc main() -> Int:\n    return 0\n"), "borrow-return-frame.tetra",
	)
	if err != nil {
		return nil, err
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	return semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: canonical, ExplicitMemoryRuntimeV2: canonical,
	})
}
