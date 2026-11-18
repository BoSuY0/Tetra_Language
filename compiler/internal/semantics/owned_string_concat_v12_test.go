package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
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
