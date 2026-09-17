package runtimeabi_test

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

var actorSignatureSink runtimeabi.Signature

func TestActorStaticABISignatureLookupDoesNotAllocate(t *testing.T) {
	for _, name := range []string{"__tetra_actor_send_typed_v1", "__tetra_actor_spawn", "unknown"} {
		allocations := testing.AllocsPerRun(100, func() {
			actorSignatureSink, _ = runtimeabi.SignatureForSymbol(name)
		})
		if allocations != 0 {
			t.Fatalf("symbol lookup %s allocated %.0f times", name, allocations)
		}
	}
}
