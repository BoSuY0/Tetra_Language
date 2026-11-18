package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const ownedSliceAlternativeReturnSourceV12 = `func choose(
    a: consume []u8,
    b: consume []u8,
    flag: Bool
) -> []u8:
    if flag:
        return a
    return b
func main() -> Int uses alloc, mem:
    let a: []u8 = core.make_u8(8)
    let b: []u8 = core.make_u8(8)
    let value: []u8 = choose(a, b, true)
    return value.len - 8
`

func checkOwnedSliceAlternativeReturnV12(
	t *testing.T,
	source string,
	explicit bool,
) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "owned-slice-alternative-return-v12.tetra")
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

func TestOwnedSliceAlternativeReturnV12(t *testing.T) {
	checked, err := checkOwnedSliceAlternativeReturnV12(
		t,
		ownedSliceAlternativeReturnSourceV12,
		true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if summary := checked.FuncSigs["choose"].ReturnRegionSummary; len(summary) != 0 {
		t.Fatalf("owned alternative return exposed borrowed provenance: %#v", summary)
	}
	_, err = checkOwnedSliceAlternativeReturnV12(
		t,
		ownedSliceAlternativeReturnSourceV12,
		false,
	)
	if err == nil || !strings.Contains(err.Error(), "return mixes region provenance") {
		t.Fatalf("default lane check = %v", err)
	}

	closedElse := strings.Replace(
		ownedSliceAlternativeReturnSourceV12,
		"    return b\nfunc main",
		"    else:\n        return b\nfunc main",
		1,
	)
	_, err = checkOwnedSliceAlternativeReturnV12(t, closedElse, true)
	if err == nil || !strings.Contains(err.Error(), "return mixes region provenance") {
		t.Fatalf("unproved closed-else alternative check = %v", err)
	}
}
