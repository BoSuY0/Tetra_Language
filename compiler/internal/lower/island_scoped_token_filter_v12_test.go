package lower

import "testing"

func TestIslandScopedSliceTokenV12(t *testing.T) {
	l := &lowerer{
		islandSliceLocals: map[string]string{
			"view": "owner",
		},
		islandSliceOwnerTokens: map[string]int{
			"view": 4,
			"heap": 5,
		},
	}
	if !l.islandScopedSliceTokenV12("view", l.islandSliceOwnerTokens["view"]) {
		t.Fatal("Island-scoped slice token was not selected")
	}
	if l.islandScopedSliceTokenV12("heap", l.islandSliceOwnerTokens["heap"]) {
		t.Fatal("heap allocation token was selected as an Island-scoped slice")
	}
}
