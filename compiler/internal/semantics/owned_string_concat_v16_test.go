package semantics

import (
	"strings"
	"testing"
)

// ownedStringConcatRefusalsV16 are String `+` forms that stay refused after
// the V16 admissions: a moved operand and two operands that alias one String.
var ownedStringConcatRefusalsV16 = []struct {
	name   string
	source string
	want   string
}{
	{"moved_operand", `func join(a: String, b: String) -> String uses alloc, mem:
    return a + b
func main() -> Int uses alloc, mem:
    let x: String = "ab".copy()
    let y: String = "c".copy()
    let m: String = x
    let s: String = join(x, y)
    return s.len + m.len - 5
`, "consumed value"},
	{"operand_alias", `func main() -> Int uses alloc, mem:
    let x: String = "ab".copy()
    let s: String = x + x
    return s.len - 4
`, "arithmetic operators require"},
}

// TestOwnedStringConcatKeptRefusalsV16 proves the V16 String admissions keep
// refusing the String `+` forms whose release would be unsound.
func TestOwnedStringConcatKeptRefusalsV16(t *testing.T) {
	for _, row := range ownedStringConcatRefusalsV16 {
		t.Run(row.name, func(t *testing.T) {
			_, err := checkOwnedStringConcatSourceV12(t, row.source, true)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("explicit v2 error = %v, want %q", err, row.want)
			}
		})
	}
}

const ownedStringFreshReturnSourceV16 = `func join(a: String, b: String) -> String uses alloc, mem:
    return a + b + "!"
func pick(a: String, b: String) -> String uses alloc, mem:
    return a
func main() -> Int uses alloc, mem:
    var x: String = "ab".copy()
    let y: String = "c".copy()
    x = x + y
    let s: String = join(x, y)
    return s.len - 4
`

// TestOwnedStringProvenFreshReturnV16 proves only a String return with an owned
// return descriptor counts as fresh, so a borrowed-param String concatenation
// is no alias of its params while a returned param still is. The target of
// `x = x + y` stays admitted: the concatenation births before x is replaced.
func TestOwnedStringProvenFreshReturnV16(t *testing.T) {
	checked, err := checkOwnedStringConcatSourceV12(t, ownedStringFreshReturnSourceV16, true)
	if err != nil {
		t.Fatal(err)
	}
	leaf := OwnedAllocationLeafV1{TypeName: "str"}
	if !OwnedStringProvenFreshReturnV16(checked.FuncSigs["join"], leaf) {
		t.Fatalf("String concatenation return is not fresh: %+v", checked.FuncSigs["join"])
	}
	if OwnedStringProvenFreshReturnV16(checked.FuncSigs["pick"], leaf) {
		t.Fatal("returned String param counted as a fresh String")
	}
	if OwnedStringProvenFreshReturnV16(checked.FuncSigs["join"],
		OwnedAllocationLeafV1{Path: "name", TypeName: "str"}) {
		t.Fatal("String field leaf counted as a fresh String return")
	}
}
