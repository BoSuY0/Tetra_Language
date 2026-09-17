package validation

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestRegionLifetimeAcceptsCanonicalDropMetadataInstructions(t *testing.T) {
	for _, row := range []struct {
		kind ir.IRInstrKind
		pop  int
		push int
	}{{ir.IRConstU64, 0, 1}, {ir.IRTestBitI64, 1, 1}, {ir.IRClearBitI64, 1, 1}} {
		pop, push, known := validationStackEffect(ir.IRInstr{Kind: row.kind})
		if !known || pop != row.pop || push != row.push {
			t.Fatalf("canonical metadata kind %d stack effect = (%d,%d,%t)", row.kind, pop, push, known)
		}
	}
}

func TestRegionLifetimeOwnedDropPreservesIslandIdentity(t *testing.T) {
	fn := ir.IRFunc{Name: "release", Instrs: []ir.IRInstr{
		{Kind: ir.IRDropOwned}, {Kind: ir.IRIslandFree},
	}}
	tag := explicitIslandHandleTag(fn.Name, 0)
	state := islandLifetimeState{stack: []string{tag}, freed: map[string]bool{}}
	next, err := stepExplicitIslandLifetimeState(fn, state, nil, nil, nil)
	if err != nil || len(next) != 1 || len(next[0].stack) != 1 || next[0].stack[0] != tag {
		t.Fatalf("owned drop erased the island identity before physical free: %+v: %v", next, err)
	}
	next, err = stepExplicitIslandLifetimeState(fn, next[0], nil, nil, nil)
	if err != nil || len(next) != 1 || !next[0].freed[tag] {
		t.Fatalf("physical free did not retire the canonical island identity: %+v: %v", next, err)
	}
}
