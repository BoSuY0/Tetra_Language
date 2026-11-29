package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const islandAggregateRebaseSourceV12 = `struct Inner:
    marker: Int
    value: island
struct Box:
    inner: Inner
func view(box: borrow Box) -> borrow []u8 uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(box.inner.value, 4)
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let inner: Inner = Inner(marker: 3, value: owner)
        let box: Box = Box(inner: inner)
        var bytes: []u8 = view(box)
        bytes[0] = 13
        let result: Int = bytes[0] + box.inner.marker - 16
        drop(box.inner.value)
        return result
`

func checkIslandAggregateRebaseV12(
	t *testing.T,
	source string,
	explicit bool,
) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "island-aggregate-rebase-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     explicit,
	})
	return checked, err
}

func TestIslandAggregateRebaseAdmissionV12(t *testing.T) {
	if _, err := checkIslandAggregateRebaseV12(t, islandAggregateRebaseSourceV12, true); err != nil {
		t.Fatal(err)
	}
	if _, err := checkIslandAggregateRebaseV12(t, islandAggregateRebaseSourceV12, false); err == nil ||
		!strings.Contains(err.Error(), "borrowed value derived from 'box'") {
		t.Fatalf("default lane check = %v", err)
	}

	stale := strings.Replace(
		islandAggregateRebaseSourceV12,
		"var bytes: []u8 = view(box)",
		"let stale: Int = inner.marker\n        var bytes: []u8 = view(box)",
		1,
	)
	if _, err := checkIslandAggregateRebaseV12(t, stale, true); err == nil ||
		!strings.Contains(err.Error(), "cannot use consumed value 'inner.marker'") {
		t.Fatalf("stale source check = %v", err)
	}
}
