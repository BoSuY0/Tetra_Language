package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func checkCollectionWideScalarSourceV12(t *testing.T, element string, explicit bool) error {
	t.Helper()
	source := `func main() -> Int uses alloc, mem:
    let values: []` + element + ` = core.collection_new<` + element + `>(4)
    return values.len - 4
`
	file, err := frontend.ParseFile([]byte(source), "collection-wide-scalar-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: explicit,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	return err
}

func TestCollectionWideScalarAdmissionsV12(t *testing.T) {
	for _, element := range []string{"u32", "i64"} {
		t.Run(element, func(t *testing.T) {
			if err := checkCollectionWideScalarSourceV12(t, element, true); err != nil {
				t.Fatal(err)
			}
			if err := checkCollectionWideScalarSourceV12(t, element, false); err == nil ||
				!strings.Contains(err.Error(), "slice element type '"+element+"' is not supported") {
				t.Fatalf("default lane check = %v", err)
			}
		})
	}
	if err := checkCollectionWideScalarSourceV12(t, "u64", true); err == nil ||
		!strings.Contains(err.Error(), "not supported") {
		t.Fatalf("u64 check = %v", err)
	}
}
