package semantics

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

const ownedStringConcatSourceV12 = `func main() -> Int uses alloc, mem:
    let first: String = "abc".copy()
    let second: String = "def".copy()
    let joined: String = first + second
    return joined.len - 6
`

func checkOwnedStringConcatSourceV12(
	t *testing.T,
	source string,
	explicit bool,
) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "owned-string-concat-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	return CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
}

func TestOwnedStringConcatAdmissionV12(t *testing.T) {
	checked, err := checkOwnedStringConcatSourceV12(t, ownedStringConcatSourceV12, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(checked.Funcs) != 1 || len(checked.Funcs[0].StringConcatExprsV12) != 1 {
		t.Fatalf("checked concatenation facts = %#v", checked.Funcs)
	}
	_, err = checkOwnedStringConcatSourceV12(t, ownedStringConcatSourceV12, false)
	if err == nil || !strings.Contains(err.Error(), "arithmetic operators require i32/u8") {
		t.Fatalf("default lane check = %v", err)
	}

	sameOwner := strings.Replace(ownedStringConcatSourceV12, "first + second", "first + first", 1)
	_, err = checkOwnedStringConcatSourceV12(t, sameOwner, true)
	if err == nil || !strings.Contains(err.Error(), "arithmetic operators require i32/u8") {
		t.Fatalf("unproved same-owner concatenation check = %v", err)
	}

	borrowed := strings.Replace(
		ownedStringConcatSourceV12,
		"let first: String = \"abc\".copy()",
		"let first: String = \"abc\"",
		1,
	)
	_, err = checkOwnedStringConcatSourceV12(t, borrowed, true)
	if err == nil || !strings.Contains(err.Error(), "arithmetic operators require i32/u8") {
		t.Fatalf("unproved borrowed concatenation check = %v", err)
	}
}

const ownedStringConcatPreludeV15 = `func mk() -> String uses alloc, mem:
    return "wxyz".copy()
func eat(s: consume String) -> Int uses alloc, mem:
    return s.len
`

func TestOwnedStringConcatOperandFormsV15(t *testing.T) {
	cases := map[string]string{
		"literal": `func main() -> Int uses alloc, mem:
    let s: String = "ab" + "cd"
    return s.len - 4
`,
		"call": `func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + mk()
    return s.len - 6
`,
		"chain": `func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + mk() + "q" + mk()
    return s.len - 11
`,
		"return": `func join(a: consume String) -> String uses alloc, mem:
    return a + mk() + "!"
func main() -> Int uses alloc, mem:
    let s: String = join("ab".copy())
    return s.len - 7
`,
		"borrowed params": `func join(a: String, b: String) -> Int uses alloc, mem:
    let t: String = a + b + "!"
    return t.len
func main() -> Int uses alloc, mem:
    let x: String = "ab".copy()
    return join(x, "cde") - 6
`,
	}
	for name, body := range cases {
		source := ownedStringConcatPreludeV15 + body
		checked, err := checkOwnedStringConcatSourceV12(t, source, true)
		if err != nil {
			t.Fatalf("%s: v2 check = %v", name, err)
		}
		facts := 0
		for _, fn := range checked.Funcs {
			facts += len(fn.StringConcatExprsV12)
		}
		if facts == 0 {
			t.Fatalf("%s: no checked concatenation facts", name)
		}
		if _, err := checkOwnedStringConcatSourceV12(t, source, false); err == nil {
			t.Fatalf("%s: default lane admitted String +", name)
		}
	}
}

func TestOwnedStringConcatKeptRefusalsV15(t *testing.T) {
	cases := map[string]struct{ body, want string }{
		"moved operand": {`func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let n: Int = eat(a)
    let s: String = a + "x"
    return s.len + n - 6
`, "is used after release"},
		"same owner": {`func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + mk() + a
    return s.len - 8
`, "owned String rvalue requires an ownership target"},
		"call reads a leaf": {`func pick(s: String) -> String uses alloc, mem:
    return s.copy()
func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + pick(a)
    return s.len - 4
`, "owned String rvalue requires an ownership target"},
		"shadowed target": {`func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    if a.len == 2:
        let a: String = a + mk()
        return a.len - 6
    return 1
`, "duplicate local 'a'"},
		"pair of one owner": {`func main() -> Int uses alloc, mem:
    let a: String = "ab".copy()
    let s: String = a + a
    return s.len - 4
`, "arithmetic operators require i32/u8"},
		"inout operand": {`func grow(s: inout String) -> Int uses alloc, mem:
    let t: String = s + "x"
    return t.len
func main() -> Int uses alloc, mem:
    var a: String = "ab".copy()
    return grow(a) - 3
`, "arithmetic operators require i32/u8"},
	}
	for name, item := range cases {
		_, err := checkOwnedStringConcatSourceV12(t, ownedStringConcatPreludeV15+item.body, true)
		if err == nil || !strings.Contains(err.Error(), item.want) {
			t.Errorf("%s: v2 check = %v", name, err)
		}
	}
}

func TestConsumeArgTemporaryStringV15(t *testing.T) {
	source := ownedStringConcatPreludeV15 + `func main() -> Int uses alloc, mem:
    let n: Int = eat("abc".copy()) + eat(mk())
    return n - 7
`
	if _, err := checkOwnedStringConcatSourceV12(t, source, true); err != nil {
		t.Fatalf("v2 consume String temporaries = %v", err)
	}
	_, err := checkOwnedStringConcatSourceV12(t, source, false)
	// The default lane keeps the base refusal: the unbound operand scan runs first.
	if err == nil || !strings.Contains(err.Error(), "requires an ownership target") {
		t.Fatalf("default lane consume String temporary = %v", err)
	}
	dynamic := ownedStringConcatPreludeV15 + `
func apply(f: fn(consume String) -> Int) -> Int uses alloc, mem:
    return f("abc".copy())
func main() -> Int uses alloc, mem:
    return apply(eat) - 3
`
	_, err = checkOwnedStringConcatSourceV12(t, dynamic, true)
	if err == nil ||
		!strings.Contains(err.Error(), "consume argument for callback 'f' must be a local") {
		t.Fatalf("dynamic callee consume String temporary = %v", err)
	}
}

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
