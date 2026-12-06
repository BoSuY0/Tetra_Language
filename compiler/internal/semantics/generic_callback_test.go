package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestGenericCallbackBindingPreservesOwnership(t *testing.T) {
	item := frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: "T"}
	callback := frontend.TypeRef{
		Kind:            frontend.TypeRefFunction,
		Params:          []frontend.TypeRef{item},
		ParamOwnership:  []string{"borrow"},
		Return:          &item,
		ReturnOwnership: "borrow",
	}
	for _, actual := range []string{"fn(borrow []u8)->borrow []u8", "fn(borrow []u8)->[]u8"} {
		t.Run(actual, func(t *testing.T) {
			bound := map[string]string{}
			if err := bindGenericType(callback, actual, []string{"T"}, bound); err != nil ||
				bound["T"] != "[]u8" {
				t.Fatalf("T = %q, error = %v", bound["T"], err)
			}
			got := substituteTypeRef(callback, bound)
			if got.ParamOwnership[0] != "borrow" || got.ReturnOwnership != "borrow" {
				t.Fatal("substitution changed the callback's ownership annotations")
			}
		})
	}
}

func TestGenericCallbackRejectsOwnershipMismatch(t *testing.T) {
	program, err := frontend.Parse([]byte(`
func compare<T>(value: borrow T, equivalent: fn(borrow T) -> Bool) -> Bool:
    return equivalent(value)
func by_value(value: Int) -> Bool:
    return value == 1
func main() -> Int:
    if compare<Int>(1, by_value):
        return 1
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Check(program); err == nil ||
		!strings.Contains(err.Error(), "parameter 1 ownership mismatch") {
		t.Fatalf("expected callback ownership mismatch after specialization, got %v", err)
	}
}
