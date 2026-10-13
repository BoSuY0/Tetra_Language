//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
)

func TestLinuxX64IslandOperationMakeDiagnostic(t *testing.T) {
	for _, test := range []struct {
		name       string
		size       uint64
		alignment  uint64
		gate       uint64
		diagnostic string
	}{
		{"capacity", 65, 1, 0, "island_resource_exhausted"},
		{"size-overflow", ^uint64(0), 16, 0, "island_resource_exhausted"},
		{"pin-limit", 1, 1, 65535, "island_resource_exhausted"},
		{"alignment", 1, 3, 0, "island_make_invalid"},
		{"corrupt-pin", 1, 1, 65536, "island_internal_invalid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newIslandLifecycleFixtureForTest(t)
			output := f.run(func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
				f.attach(e, relocs, done)
				islandLifecycleNewForTest(e, relocs, 64, false)
				// Make one byte live so MAX+alignment must overflow. Refusal
				// must keep this byte and its bump, not partially allocate.
				islandOperationCallForTest(e, relocs, false, 1<<16, 1, 1)
				e.MovRdiRax()
				e.Emit(0xc6, 0x07, 0x5a) // mov byte [rdi], 0x5a
				emitIslandDomainRowAddressForTest(e, 0)
				e.MovRaxImm64(test.gate)
				e.MovMem64RdiDispRax(80)
				islandOperationFatalChildForTest(e, relocs, done, func() {
					islandOperationCallForTest(e, relocs, false, 1<<16, test.size, test.alignment)
				})
				islandOperationRowCheckForTest(e, done, 0, 72, 1)
				islandOperationRowCheckForTest(e, done, 0, 80, test.gate)
				emitIslandDomainRowAddressForTest(e, 0)
				e.MovRaxFromRdiDisp(48)
				e.MovRdiRax()
				e.Emit(0x80, 0x7f, 32, 0x5a)
				ok := e.JzRel32()
				emitLifecycleFailureForTest(e, 59, done)
				patchRuntimeJumpForTest(e, ok)
				// A corruption fatal deliberately leaves the directory pin.
				// Do not repair that state or pretend normal cleanup is safe.
				if test.gate <= 65535 {
					emitIslandDomainRowAddressForTest(e, 0)
					e.XorEaxEax()
					e.MovMem64RdiDispRax(80)
					islandLifecycleDropForTest(e, relocs, 1<<16)
					f.detach(e, relocs, done)
				}
			})
			if output != test.diagnostic+"\n" {
				t.Fatalf("diagnostic = %q, want %q", output, test.diagnostic+"\n")
			}
		})
	}
}
