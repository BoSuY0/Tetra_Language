package semantics

import (
	"strings"
	"testing"
)

const islandCollectionTransportSourceV12 = `struct Box:
    value: island
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var boxes: []Box = core.collection_new<Box>(1)
        boxes[0] = Box(value: owner)
        let box: Box = boxes[0]
        drop(box.value)
        return 0
`

func TestIslandCollectionTransportAdmissionV12(t *testing.T) {
	checked, err := checkIslandAggregateRebaseV12(
		t, islandCollectionTransportSourceV12, true,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(checked.Funcs) != 1 || len(checked.Funcs[0].IslandCollectionStoresV12) != 1 ||
		len(checked.Funcs[0].IslandCollectionTakesV12) != 1 {
		t.Fatal("Island collection transport facts were not retained")
	}
	_, err = checkIslandAggregateRebaseV12(
		t, islandCollectionTransportSourceV12, false,
	)
	if err == nil || !strings.Contains(err.Error(),
		"collection element type 'island' is not supported") {
		t.Fatalf("default lane check = %v", err)
	}
}

func TestIslandCollectionTransportRejectsSecondCycleV12(t *testing.T) {
	const source = `struct Box:
    value: island
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var boxes: []Box = core.collection_new<Box>(1)
        boxes[0] = Box(value: owner)
        let first: Box = boxes[0]
        boxes[0] = Box(value: first.value)
        let second: Box = boxes[0]
        drop(second.value)
        return 0
`
	_, err := checkIslandAggregateRebaseV12(t, source, true)
	if err == nil || !strings.Contains(err.Error(), islandCollectionTransportDiagnosticV12) {
		t.Fatalf("second transport cycle check = %v", err)
	}
}
