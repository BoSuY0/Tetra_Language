package trustedunits

import (
	"encoding/binary"
	"runtime"
	"testing"
)

// These are independent terminal endpoint requirements from
// actor_runtime_integrated_v1.md:374,379 and actor_structured_scope_v1.md:330-340.
// The fixture is source bytes. It proves neither lifecycle history nor origin.
func TestW3S24TerminalOwnerContract(t *testing.T) {
	for _, test := range []struct {
		name    string
		ordinal uint64
		control uint64
		wait    uint64
		valid   bool
	}{
		{"ordinary-closed", 0, 3<<16 | 4, 0, true},
		{"ordinary-empty-remains-refused", 0, 3 << 16, 0, false},
		{"ordinary-exhausted-retired", 0, ^uint64(0xffff) | 5, 0, true},
		{"coordinator-closed", 4096, 1<<16 | 4, 3 << 4, true},
		{"coordinator-retired-is-fail-stop", 4096, 1<<16 | 5, ^uint64(15), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			row := actorTerminalScopeFixtureV3(2, test.ordinal, 3)
			binary.LittleEndian.PutUint64(row, test.control)
			binary.LittleEndian.PutUint64(row[168:], test.wait)
			if test.ordinal != 4096 && test.control&0xffff == 5 {
				clear(row[8:32])
				clear(row[40:])
			}
			if got := actorTerminalScopeRowValidV3(2, row, test.ordinal); got != test.valid {
				t.Errorf("Go endpoint admitted=%v; frozen terminal contract requires %v", got, test.valid)
			}
			if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				_, status := actorTerminalLogicalProbeV3(t, "logical_row_scope_2", row, test.ordinal, 13)
				if got := status == 0; got != test.valid {
					t.Errorf("native endpoint admitted=%v (status=%d); frozen terminal contract requires %v",
						got, status, test.valid)
				}
			}
		})
	}
}

func TestW3S24TerminalCoordinatorCensusContract(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native linux-x64 fixture")
	}
	for _, test := range []struct {
		name    string
		retired bool
	}{
		{"closed", false},
		{"retired-must-not-finalize-inventory", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := make([]byte, 4097*256)
			for ordinal := uint64(0); ordinal < 4097; ordinal++ {
				epoch := uint64(3)
				if ordinal == 4096 {
					epoch = 1 // The process-lifetime coordinator binds once.
				}
				copy(source[ordinal*256:], actorTerminalScopeFixtureV3(2, ordinal, epoch))
			}
			if test.retired {
				coordinator := source[4096*256:]
				binary.LittleEndian.PutUint64(coordinator, 1<<16|5)
				binary.LittleEndian.PutUint64(coordinator[168:], ^uint64(15))
			}
			scratch, status := actorTerminalLogicalProbeV3(t, "logical_census_2_2", source,
				0x100000009, 0x20000000b)
			const ownerEntryAt = 8 * 128 // Seven rank-1 entries precede rank-2 entries.
			state := binary.LittleEndian.Uint32(scratch[ownerEntryAt+124:])
			if test.retired {
				if status != 1 || state != 0 {
					t.Fatalf("RETIRED coordinator finalized forbidden census: status=%d, "+
						"inventory terminal_state=%d", status, state)
				}
			} else if status != 0 || state != 1 {
				t.Fatalf("closed endpoint fixture refused: status=%d, terminal_state=%d", status, state)
			}
		})
	}
}

func TestW3S24TerminalChildExtentMutations(t *testing.T) {
	closed, _, _ := actorTerminalTestIdentityV3(t)
	for _, test := range []struct {
		name   string
		kind   int
		extent uint64
	}{
		{"structured", 2, 46153728},
		{"kernel-scope", 5, 2113536},
		{"deadline", 6, 548864},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, delta := range []int64{-4096, 0, 4096} {
				fixture := actorTerminalValidGeometryFixtureV3(closed)
				binary.LittleEndian.PutUint64(
					fixture.sources[test.kind-1][8:], uint64(int64(test.extent)+delta),
				)
				if got := actorTerminalGeometryValidV3(fixture, closed); got != (delta == 0) {
					t.Errorf("extent delta=%d admitted=%v", delta, got)
				}
			}
		})
	}
}
