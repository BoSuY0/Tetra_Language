package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

var inoutOwnedSliceReassignCasesV2 = []struct{ name, body string }{
	{"L26_one_replacement", `func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = fill()
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var xs: []u8 = fill()
    let result: Int = refresh(xs)
    return result + xs.len - 1048576 + xs[0] - 7
`},
	{"two_callee_replacements", `func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = fill()
    xs = fill()
    return xs.len - 1048576 + xs[0] - 7
func step(i: Int) -> Int uses alloc, mem:
    var xs: []u8 = fill()
    let result: Int = refresh(xs)
    return result + xs.len - 1048576 + xs[0] - 7
`},
	{"two_caller_calls", `func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = fill()
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var xs: []u8 = fill()
    let first: Int = refresh(xs)
    let second: Int = refresh(xs)
    return first + second + xs.len - 1048576 + xs[0] - 7
`},
}

func TestInoutOwnedSliceReassignPLIRV2(t *testing.T) {
	t.Parallel()
	for _, test := range inoutOwnedSliceReassignCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			checked, err := checkBorrowReturnSourceV2(ownedSliceThrowingPreludeV2+test.body, true)
			if err != nil {
				t.Fatal(err)
			}
			if !checked.Funcs[0].ExplicitMemoryRuntimeV2 {
				t.Fatal("explicit lane fact is absent")
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Logf("refresh inout summary=%v descriptors=%v",
					checked.FuncSigs["refresh"].InoutSliceOwnerSummary,
					checked.FuncSigs["refresh"].ParamReleaseDescriptors)
				for _, fn := range checked.Funcs {
					if fn.Name == "refresh" {
						t.Logf("refresh proof=%v canonical=%v explicit=%v quarantine=%v",
							fn.InoutOwnedSlicesV2, fn.CanonicalAggregateReleaseV1,
							fn.ExplicitMemoryRuntimeV2, checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported)
					}
				}
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInoutOwnedSliceReassignRunsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range inoutOwnedSliceReassignCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(
				t, "inout-slice", ownedSliceThrowingSourceV2(test.body, 3000),
			)
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestInoutOwnedSliceReassignBoundariesV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, body, diagnostic string }{
		{
			"T15_throw_before_commit",
			`func refresh(xs: inout []u8, fail: Bool) -> Int throws SliceError uses alloc, mem:
    if fail:
        throw SliceError.failed
    xs = fill()
    return 0
`, "success-only value/token writeback"},
		{
			"throw_after_commit",
			`func refresh(xs: inout []u8, fail: Bool) -> Int throws SliceError uses alloc, mem:
    xs = fill()
    if fail:
        throw SliceError.failed
    return 0
`, "success-only value/token writeback"},
		{"borrowed_replacement", `func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = xs.borrow()
    return 0
`, "direct fresh slice producer"},
		{
			"callee_borrowed_sibling",
			`func refresh(xs: inout []u8, seed: borrow []u8) -> Int uses alloc, mem:
    xs = fill()
    return seed[0]
`, "scalar sibling parameters"},
		{"global_store", `var global: []u8
func refresh() -> Int uses alloc, mem:
    global = fill()
    return 0
`, ""},
		{"borrowed_call_argument", `func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = fill()
    return 0
func caller(xs: borrow []u8) -> Int uses alloc, mem:
    return refresh(xs)
`, "named local owner"},
		{"global_inout_argument", `var global: []u8
func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = fill()
    return 0
func caller() -> Int uses alloc, mem:
    return refresh(global)
`, ""},
		{"live_view_after_writeback", `func refresh(xs: inout []u8) -> Int uses alloc, mem:
    xs = fill()
    return 0
func caller() -> Int uses alloc, mem:
    var xs: []u8 = fill()
    let view: []u8 = xs.borrow()
    let result: Int = refresh(xs)
    return result + view[0]
`, "borrow"},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := ownedSliceThrowingPreludeV2 + test.body
			if strings.HasPrefix(test.name, "global_") {
				body = strings.Replace(ownedSliceThrowingPreludeV2,
					"func fill()", "var global: []u8\nfunc fill()", 1) +
					strings.TrimPrefix(test.body, "var global: []u8\n")
			}
			checked, err := checkBorrowReturnSourceV2(body, true)
			if test.diagnostic == "" {
				if err != nil {
					t.Fatalf("admitted process-global store: %v", err)
				}
				program, err := plir.FromCheckedProgram(checked)
				if err != nil {
					t.Fatal(err)
				}
				if err := plir.VerifyProgram(program); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}
