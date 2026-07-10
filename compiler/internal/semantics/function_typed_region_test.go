package semantics

import "testing"

func TestFunctionTypedBorrowReturnPreservesScopedIslandRegion(t *testing.T) {
	const scopedIslandRegion = 7
	got := functionTypedBorrowReturnRegion(
		"borrow",
		[]string{"borrow"},
		[]int{scopedIslandRegion},
		&regionState{},
	)
	if got != scopedIslandRegion {
		t.Fatalf("borrowed callback region = %d, want %d", got, scopedIslandRegion)
	}
}
