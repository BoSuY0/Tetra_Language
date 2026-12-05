package memory_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
)

const ownedSliceThrowingPreludeV2 = `enum SliceError:
    case failed
enum SlicePick:
    case left
    case right
func fill() -> []u8 uses alloc, mem:
    var xs: []u8 = core.make_u8(1048576)
    var offset: Int = 0
    while offset < xs.len:
        xs[offset] = 7
        offset = offset + 4096
    return xs
func make(fail: Bool) -> []u8 throws SliceError uses alloc, mem:
    if fail:
        throw SliceError.failed
    return fill()
func choose(flag: Bool) -> SlicePick:
    if flag:
        return SlicePick.left
    return SlicePick.right
`

const ownedSliceThrowingCatchStepV2 = `func step(i: Int) -> Int uses alloc, mem:
    return catch run(i % 3 == 0):
    case SliceError.failed:
        0
`

var ownedSliceThrowingCasesV2 = []struct{ name, body string }{
	{"T04_try_overwrite", `func run(fail: Bool) -> Int throws SliceError uses alloc, mem:
    var xs: []u8 = try make(false)
    xs = try make(fail)
    return xs.len - 1048576 + xs[0] - 7
` + ownedSliceThrowingCatchStepV2},
	{"T05_catch_birth", `func step(i: Int) -> Int uses alloc, mem:
    let xs: []u8 = catch make(i % 3 == 0):
    case SliceError.failed:
        fill()
    return xs.len - 1048576 + xs[0] - 7
`},
	{
		"T07_return_try_in_branch",
		`func pick(fail: Bool, alt: Bool) -> []u8 throws SliceError uses alloc, mem:
    if alt:
        return try make(fail)
    return fill()
func step(i: Int) -> Int uses alloc, mem:
    let xs: []u8 = catch pick(i % 3 == 0, true):
    case SliceError.failed:
        fill()
    return xs.len - 1048576 + xs[0] - 7
`},
	{"T10_try_before_if", `func run(fail: Bool) -> Int throws SliceError uses alloc, mem:
    let xs: []u8 = try make(fail)
    if xs.len > 0:
        return xs.len - 1048576 + xs[0] - 7
    return 1
` + ownedSliceThrowingCatchStepV2},
	{"L33_match_birth", `func step(i: Int) -> Int uses alloc, mem:
    let pick: SlicePick = choose(i % 3 == 0)
    let xs: []u8 = match pick:
    case SlicePick.left:
        fill()
    case SlicePick.right:
        fill()
    return xs.len - 1048576 + xs[0] - 7
`},
}

func ownedSliceThrowingSourceV2(body string, iterations int) string {
	return ownedSliceThrowingPreludeV2 + body + fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
        bad = bad + step(i)
        i = i + 1
    return bad
`, iterations)
}

func TestOwnedSliceThrowingControlFlowRunsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range ownedSliceThrowingCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(
				t, "owned-slice-throwing", ownedSliceThrowingSourceV2(test.body, 3000),
			)
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
			wrong := strings.ReplaceAll(test.body, "xs.len - 1048576", "xs.len - 1048575")
			binary, err = buildBlockLocalSource(
				t, "owned-slice-throwing-wrong", ownedSliceThrowingSourceV2(wrong, 3),
			)
			if err != nil {
				t.Fatal(err)
			}
			if aggregateExitCodeV1(binary) == 0 {
				t.Fatal("wrong-length assertion exited zero")
			}
		})
	}
}

func TestOwnedSliceThrowingControlFlowPLIRV2(t *testing.T) {
	t.Parallel()
	for _, test := range ownedSliceThrowingCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkBorrowReturnSourceV2(ownedSliceThrowingPreludeV2+test.body, true)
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

func TestOwnedSliceThrowingControlFlowRefusalsV2(t *testing.T) {
	t.Parallel()
	const types = `struct SliceBox:
    bytes: []u8
struct SlicePair:
    left: []u8
    right: []u8
`
	for _, test := range []struct{ name, body, diagnostic string }{
		{"catch_view_in_returned_aggregate", `func escape(fail: Bool) -> SliceBox uses alloc, mem:
    let xs: []u8 = catch make(fail):
    case SliceError.failed:
        fill()
    let view: []u8 = xs.borrow()
    return SliceBox(bytes: view)
`, "branch-born owned slice cannot leave its frame"},
		{"match_view_in_returned_aggregate", `func escape(flag: Bool) -> SliceBox uses alloc, mem:
    let pick: SlicePick = choose(flag)
    let xs: []u8 = match pick:
    case SlicePick.left:
        fill()
    case SlicePick.right:
        fill()
    return SliceBox(bytes: xs.borrow())
`, "branch-born owned slice cannot leave its frame"},
		{"nested_try_in_literal", `func run(fail: Bool) -> Int throws SliceError uses alloc, mem:
    let pair: SlicePair = SlicePair(left: fill(), right: try make(fail))
    return pair.left.len - pair.right.len
`, "owned slice try inside an aggregate literal requires partial-owner cleanup on throw"},
		{"try_in_consume_argument", `func sink(xs: consume []u8) -> Int uses mem:
    return xs.len
func run(fail: Bool) -> Int throws SliceError uses alloc, mem:
    return sink(try make(fail))
`, ""},
		{"guard_consumes_owner", `func sink(xs: consume []u8) -> Int uses mem:
    return xs.len
func step(i: Int) -> Int uses alloc, mem:
    let keep: []u8 = fill()
    let pick: SlicePick = choose(i % 3 == 0)
    let xs: []u8 = match pick:
    case SlicePick.left if sink(keep) > 0:
        fill()
    case _:
        fill()
    return xs.len
`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := types + ownedSliceThrowingPreludeV2 + test.body
			if test.name == "try_in_consume_argument" {
				t.Run("default", func(t *testing.T) {
					_, err := checkBorrowReturnSourceV2(source, false)
					if err == nil || !strings.Contains(err.Error(),
						"consume argument for 'sink' must be a local value") {
						t.Fatalf("default check = %v, want predecessor local-value refusal", err)
					}
				})
				t.Run("explicit_v2", func(t *testing.T) {
					checked, err := checkBorrowReturnSourceV2(source, true)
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
					if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
						t.Skip("linux/amd64 native run only")
					}
					body := test.body + `func step(i: Int) -> Int uses alloc, mem:
    let n: Int = catch run(i % 3 == 0):
    case SliceError.failed:
        1048576
    return n - 1048576
`
					binary, err := buildBlockLocalSource(
						t, "try-consume-argument", ownedSliceThrowingSourceV2(body, 3000),
					)
					if err != nil {
						t.Fatal(err)
					}
					runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
				})
				return
			}
			checked, err := checkBorrowReturnSourceV2(source, true)
			if test.diagnostic != "" {
				if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
					t.Fatalf("check = %v", err)
				}
				return
			}
			if err != nil {
				return
			}
			for _, fn := range checked.Funcs {
				if (fn.Name == "run" || fn.Name == "step") &&
					checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported != "" {
					return
				}
			}
			t.Fatal("unsupported shape escaped semantic quarantine")
		})
	}
}

func TestOwnedSliceTryLiteralRefusesAtCheckV2(t *testing.T) {
	t.Parallel()
	const declarations = `struct SliceBox:
    bytes: []u8
struct SlicePair:
    left: []u8
    right: []u8
struct SliceOuter:
    box: SliceBox
struct SizedSlice:
    bytes: []u8
    size: Int
`
	for _, test := range []struct {
		name, body string
		refuse     bool
	}{
		{
			"nested_try_literal",
			"func run() -> Int throws SliceError uses alloc, mem:\n" +
				"    let box: SliceBox = SliceBox(bytes: try make(false))\n" +
				"    return box.bytes.len\n",
			true,
		},
		{
			"partially_born_try_literal",
			"func run(fail: Bool) -> Int throws SliceError uses alloc, mem:\n" +
				"    let pair: SlicePair = SlicePair(left: fill(), right: try make(fail))\n" +
				"    return pair.left.len - pair.right.len\n",
			true,
		},
		{
			"nested_field_literal",
			"func run(fail: Bool) -> Int throws SliceError uses alloc, mem:\n" +
				"    let outer: SliceOuter = SliceOuter(box: SliceBox(bytes: try make(fail)" +
				"))\n    return outer.box.bytes.len\n",
			true,
		},
		{
			"scalar_try_is_not_a_slice_birth",
			"func size(fail: Bool) -> Int throws SliceError:\n    if fail:\n" +
				"        throw SliceError.failed\n    return 7\n" +
				"func run(xs: borrow []u8, fail: Bool) -> Int throws SliceError:\n" +
				"    let box: SizedSlice = SizedSlice(bytes: xs, size: try size(fail))\n" +
				"    return box.size\n",
			false,
		},
	} {
		for _, explicit := range []bool{false, true} {
			lane := "default"
			if explicit {
				lane = "v2"
			}
			t.Run(test.name+"/"+lane, func(t *testing.T) {
				_, err := checkBorrowReturnSourceV2(
					declarations+ownedSliceThrowingPreludeV2+test.body, explicit,
				)
				if explicit && test.refuse {
					if err == nil || !strings.Contains(err.Error(),
						"owned slice try inside an aggregate literal requires "+
							"partial-owner cleanup on throw") {
						t.Fatalf("check = %v, want partial-owner cleanup refusal", err)
					}
					if diagnostic, ok := frontend.DiagnosticForError(err); !ok ||
						diagnostic.Code != "TETRA2101" || diagnostic.Line == 0 ||
						diagnostic.Column == 0 {
						t.Fatalf("diagnostic = %+v, want positioned TETRA2101", diagnostic)
					}
					return
				}
				if err != nil {
					t.Fatalf("predecessor check = %v", err)
				}
			})
		}
	}
}

func TestOwnedSliceCatchResultForgeriesRefuseV2(t *testing.T) {
	t.Parallel()
	for _, forge := range []struct {
		name   string
		change func(*plir.Function, *plir.Operation)
	}{
		{"wrong_input", func(_ *plir.Function, op *plir.Operation) { op.Inputs = []string{"param:i"} }},
		{"wrong_block", func(fn *plir.Function, op *plir.Operation) { op.Block = fn.Blocks[0].ID }},
		{"no_birth", func(_ *plir.Function, op *plir.Operation) { op.ReleaseUses = nil }},
	} {
		t.Run(forge.name, func(t *testing.T) {
			checked, err := checkBorrowReturnSourceV2(
				ownedSliceThrowingPreludeV2+ownedSliceThrowingCasesV2[1].body, true,
			)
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
			found := false
			for index := range prog.Funcs {
				fn := &prog.Funcs[index]
				for index := range fn.Ops {
					if fn.Ops[index].Kind == plir.OpCatchResult {
						forge.change(fn, &fn.Ops[index])
						found = true
					}
				}
			}
			if !found {
				t.Fatal("no catch success birth to forge")
			}
			if err := plir.VerifyProgram(prog); err == nil {
				t.Fatal("forged catch result verified")
			}
		})
	}
}
