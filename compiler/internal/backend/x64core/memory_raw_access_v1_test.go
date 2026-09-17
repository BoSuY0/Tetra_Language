package x64core

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
)

func TestRawScalarAccessV1EmitterDepthAndNoProviderCall(t *testing.T) {
	for _, kind := range []ir.IRInstrKind{
		ir.IRRawLoadI32V1, ir.IRRawStoreI32V1, ir.IRRawLoadU8V1, ir.IRRawStoreU8V1,
	} {
		inputs := 4
		if kind == ir.IRRawStoreI32V1 || kind == ir.IRRawStoreU8V1 {
			inputs = 5
		}
		for depth := 0; depth < inputs; depth++ {
			emitter := &x64.Emitter{}
			actual := depth
			if emitRawScalarAccessV1(emitter, kind, &actual) == nil ||
				actual != depth || len(emitter.Buf) != 0 {
				t.Fatalf("kind %d emitted a partial access with depth %d", kind, depth)
			}
		}
		depth := inputs + 3
		emitter := &x64.Emitter{}
		// No provider patch sink is available: scalar access must need no call.
		if err := emitRawMemoryV1(emitter, kind, &depth, nil); err != nil {
			t.Fatal(err)
		}
		if depth != 4 || len(emitter.Buf) == 0 {
			t.Fatalf("kind %d has wrong result stack depth %d", kind, depth)
		}
	}
}
