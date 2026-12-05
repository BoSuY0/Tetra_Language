package memory_test

import (
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/plir"
)

var ownedTemporaryBorrowCasesV2 = []struct{ name, body string }{
	{"L31_return", `func look(xs: borrow []u8) -> Int uses mem:
    return xs.len - 1048576 + xs[0] - 7
func step(i: Int) -> Int uses alloc, mem:
    return look(fill())
`},
	{"T02_throwing_producer", `func look(xs: borrow []u8) -> Int uses mem:
    return xs.len - 1048576 + xs[0] - 7
func run(fail: Bool) -> Int throws SliceError uses alloc, mem:
    return look(try make(fail))
` + ownedSliceThrowingCatchStepV2},
	{"let_statement", `func look(xs: borrow []u8) -> Int uses mem:
    return xs.len - 1048576 + xs[0] - 7
func step(i: Int) -> Int uses alloc, mem:
    let n: Int = look(fill())
    return n
`},
	{"assign_statement", `func look(xs: borrow []u8) -> Int uses mem:
    return xs.len - 1048576 + xs[0] - 7
func step(i: Int) -> Int uses alloc, mem:
    var n: Int = 1
    n = look(fill())
    return n
`},
	{
		"throwing_borrow_callee",
		`func look(xs: borrow []u8, fail: Bool) -> Int throws SliceError uses mem:
    if fail:
        throw SliceError.failed
    return xs.len - 1048576 + xs[0] - 7
func run(fail: Bool) -> Int throws SliceError uses alloc, mem:
    return try look(fill(), fail)
` + ownedSliceThrowingCatchStepV2},
}

func TestOwnedTemporaryBorrowArgPLIRV2(t *testing.T) {
	t.Parallel()
	for _, test := range ownedTemporaryBorrowCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			checked, err := checkBorrowReturnSourceV2(ownedSliceThrowingPreludeV2+test.body, true)
			if err != nil {
				t.Fatal(err)
			}
			facts := 0
			for _, fn := range checked.Funcs {
				facts += len(fn.BorrowArgTemporariesV2)
				if len(fn.ConsumeArgTemporariesV2) != 0 {
					t.Fatal("borrow storage changed the checked consume argument facts")
				}
			}
			if facts != 1 {
				t.Fatalf("borrow argument facts = %d, want 1", facts)
			}
			program, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			if err := plir.VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestOwnedTemporaryBorrowArgRunsV2(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, test := range ownedTemporaryBorrowCasesV2 {
		t.Run(test.name, func(t *testing.T) {
			binary, err := buildBlockLocalSource(
				t, "borrow-argument", ownedSliceThrowingSourceV2(test.body, 3000),
			)
			if err != nil {
				t.Fatal(err)
			}
			runIsolatedNativeRSSV1(t, test.name, binary, 1600000, 73728)
		})
	}
}

func TestOwnedTemporaryBorrowArgRefusalsV2(t *testing.T) {
	t.Parallel()
	for _, test := range []struct{ name, body, diagnostic string }{
		{"async_caller", `func look(xs: borrow []u8) -> Int uses mem:
    return xs.len
async func step(i: Int) -> Int uses alloc, mem:
    return look(fill())
`, "synchronous caller frame"},
		{"borrow_escape", `func view(xs: borrow []u8) -> borrow []u8:
    return xs
func step(i: Int) -> Int uses alloc, mem:
    let xs: []u8 = view(fill())
    return xs.len
`, "scalar borrow callee"},
		{"multiple_owners", `func look(xs: borrow []u8, ys: borrow []u8) -> Int uses mem:
    return xs.len - ys.len
func step(i: Int) -> Int uses alloc, mem:
    return look(fill(), fill())
`, "read-only sibling arguments"},
		{"nested_expression", `func look(xs: borrow []u8) -> Int uses mem:
    return xs.len
func step(i: Int) -> Int uses alloc, mem:
    return look(fill()) + 1
`, "requires an ownership target"},
		{"nested_string_temporary", `func text(xs: borrow String) -> Int:
    return xs.len
func step(i: Int) -> Int uses alloc, mem:
    return text("value".copy()) + 1
`, "owned String borrow temporary requires a direct scalar statement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := checkBorrowReturnSourceV2(ownedSliceThrowingPreludeV2+test.body, true)
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
	for _, test := range ownedTemporaryBorrowCasesV2[:2] {
		t.Run("default_"+test.name, func(t *testing.T) {
			_, err := checkBorrowReturnSourceV2(ownedSliceThrowingPreludeV2+test.body, false)
			if err == nil || !strings.Contains(err.Error(), "requires an ownership target") {
				t.Fatalf("default check = %v", err)
			}
		})
	}
}
