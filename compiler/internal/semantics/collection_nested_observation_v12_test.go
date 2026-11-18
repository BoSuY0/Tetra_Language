package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const collectionNestedObservationSourceV12 = `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var outer: [][][]u8 = core.collection_new<[][]u8>(2)
    var inner: [][]u8 = core.collection_new<[]u8>(2)
    let bytes: []u8 = fill()
    inner[0] = bytes
    outer[0] = inner
    return outer[0][0].len - 8
`

func checkCollectionNestedObservationV12(
	t *testing.T,
	source string,
	explicit bool,
) error {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "nested-observation-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	return err
}

func TestCollectionNestedObservationAdmissionV12(t *testing.T) {
	if err := checkCollectionNestedObservationV12(
		t, collectionNestedObservationSourceV12, true,
	); err != nil {
		t.Fatal(err)
	}
	if err := checkCollectionNestedObservationV12(
		t, collectionNestedObservationSourceV12, false,
	); err == nil || !strings.Contains(err.Error(), "slice element type '[][]u8' is not supported") {
		t.Fatalf("default lane check = %v", err)
	}

	uninitialized := strings.Replace(
		collectionNestedObservationSourceV12,
		"outer[0][0].len",
		"outer[0][1].len",
		1,
	)
	if err := checkCollectionNestedObservationV12(t, uninitialized, true); err == nil ||
		!strings.Contains(err.Error(), "observation requires a locally initialized stable slot") {
		t.Fatalf("uninitialized nested observation check = %v", err)
	}

	moving := strings.Replace(
		collectionNestedObservationSourceV12,
		"return outer[0][0].len - 8",
		"let leaf: []u8 = outer[0][0]\n    return leaf.len - 8",
		1,
	)
	const moveDiagnostic = "nested collection index requires a locally initialized stable slot"
	if err := checkCollectionNestedObservationV12(t, moving, true); err == nil ||
		!strings.Contains(err.Error(), moveDiagnostic) {
		t.Fatalf("unproved nested move check = %v", err)
	}
}
