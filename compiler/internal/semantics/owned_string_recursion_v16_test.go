package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const ownedStringRecursionSourceV16 = `func rep(n: Int) -> String uses alloc, mem:
    if n == 0:
        return "x".copy()
    let rest: String = rep(n - 1)
    let tail: String = "y".copy()
    return rest + tail
func main() -> Int uses alloc, mem:
    let text: String = rep(4)
    return text.len - 5
`

// ownedStringRecursionNonTerminatingSourceV16 recurses with no base return.
const ownedStringRecursionNonTerminatingSourceV16 = `func rep(n: Int) -> String uses alloc, mem:
    let rest: String = rep(n - 1)
    return rest
func main() -> Int uses alloc, mem:
    let text: String = rep(4)
    return text.len - 1
`

func ownedStringRecursionDeclV16(t *testing.T, source string) *frontend.FuncDecl {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "owned-string-recursion-v16.tetra")
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range file.Funcs {
		if fn.Name == "rep" {
			return fn
		}
	}
	t.Fatal("rep missing")
	return nil
}

// TestOwnedStringRecursionContractNeedsBaseReturnV16 proves the provisional
// recursion contract exists only for a self-recursive String producer with a
// copy base return, only on the explicit v2 lane, and never for a borrow.
func TestOwnedStringRecursionContractNeedsBaseReturnV16(t *testing.T) {
	sig := FuncSig{ReturnType: "str", ReleaseContractLocal: true}
	fn := ownedStringRecursionDeclV16(t, ownedStringRecursionSourceV16)
	recursion := newOwnedStringRecursionV16(fn, "rep", sig, true)
	if recursion == nil {
		t.Fatal("terminating String recursion has no provisional contract")
	}
	if !ownedStringRecursiveCallV16(&frontend.CallExpr{Name: "rep"}, recursion) ||
		ownedStringRecursiveCallV16(&frontend.CallExpr{Name: "main"}, recursion) {
		t.Fatal("provisional contract must cover only the recursive call")
	}
	if newOwnedStringRecursionV16(fn, "rep", sig, false) != nil {
		t.Fatal("previous-default lane must not get the provisional contract")
	}
	borrowed := sig
	borrowed.ReturnOwnership = "borrow"
	if newOwnedStringRecursionV16(fn, "rep", borrowed, true) != nil {
		t.Fatal("borrowed String return must not get the provisional contract")
	}
	nonTerminating := ownedStringRecursionDeclV16(t, ownedStringRecursionNonTerminatingSourceV16)
	if newOwnedStringRecursionV16(nonTerminating, "rep", sig, true) != nil {
		t.Fatal("recursion without a base return must keep no owned String contract")
	}
}
