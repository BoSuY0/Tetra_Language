package semantics

import "testing"

// TestOwnedStringRecursionReturnContractV16 proves the checker gives a
// terminating self-recursive String producer the owned String return
// descriptor, and keeps a recursion without a base return unowned.
func TestOwnedStringRecursionReturnContractV16(t *testing.T) {
	checked, err := checkOwnedStringConcatSourceV12(t, ownedStringRecursionSourceV16, true)
	if err != nil {
		t.Fatal(err)
	}
	if checked.FuncSigs["rep"].ReturnReleaseDescriptor == nil {
		t.Fatalf("recursive String producer has no owned return descriptor: %+v",
			checked.FuncSigs["rep"])
	}
	checked, err = checkOwnedStringConcatSourceV12(
		t, ownedStringRecursionNonTerminatingSourceV16, true,
	)
	if err == nil && checked.FuncSigs["rep"].ReturnReleaseDescriptor != nil {
		t.Fatal("recursion without a base return got an owned String return contract")
	}
}

const ownedStringBorrowParamsSourceV16 = `func join(a: String, b: String) -> String uses alloc, mem:
    return a + b + "!"
func step(i: Int) -> Int uses alloc, mem:
    let x: String = "ab".copy()
    let y: String = "cde".copy()
    let s: String = join(x, y)
    return s.len - 6
func main() -> Int uses alloc, mem:
    return step(0)
`

// TestOwnedStringBorrowParamsReturnNoAggregateTransferV16 proves a caller of a
// borrowed-param String concatenation keeps its release lifecycle: the fresh
// return is no alias of the caller's String arguments.
func TestOwnedStringBorrowParamsReturnNoAggregateTransferV16(t *testing.T) {
	checked, err := checkOwnedStringConcatSourceV12(t, ownedStringBorrowParamsSourceV16, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := checked.FuncSigs["step"].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("borrowed-param String return quarantined the caller: %q", got)
	}
}
