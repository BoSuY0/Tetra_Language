package trustedunits

import (
	"bytes"
	"slices"
	"sync"

	"tetra_language/compiler/internal/format/tobj"
)

// standaloneStaticUnitsShareEntriesV2 bounds the provider wires one process
// keeps. The constructor accepts one pinned provider payload; only its two
// codegen-attestation strings differ between links.
const standaloneStaticUnitsShareEntriesV2 = 8

// standaloneStaticUnitsV2 serves every standalone static V2 unit set built in
// this process.
var standaloneStaticUnitsV2 = newStandaloneStaticUnitsShareV2(
	standaloneStaticUnitsShareEntriesV2,
)

// A standaloneStaticUnitsShareV2 keeps the unit sets the standalone static V2
// constructor built, by the complete wire of the provider it built them from.
//
// The constructor reads the provider only through that wire, and everything
// else it reads is fixed for the process: pinned tables, and the instruction
// decoder, which is installed once and never removed. So a provider with the
// same wire gets the same units. A lookup compares the whole wire. A provider
// the constructor refused is not kept, so it is checked in full every time and
// gets the constructor's own error.
//
// Kept wires and units are private copies that never change, and a caller gets
// a copy of its own. A full share keeps what it has and still answers. A nil
// share keeps nothing. The share is safe for concurrent use.
type standaloneStaticUnitsShareV2 struct {
	limit int

	mu   sync.Mutex
	kept []standaloneStaticUnitsEntryV2 // only ever appended to
}

// A standaloneStaticUnitsEntryV2 never changes after it is kept.
type standaloneStaticUnitsEntryV2 struct {
	wire  []byte
	units []RuntimeTrustedUnitV1
}

func newStandaloneStaticUnitsShareV2(limit int) *standaloneStaticUnitsShareV2 {
	return &standaloneStaticUnitsShareV2{
		limit: limit,
		kept:  make([]standaloneStaticUnitsEntryV2, 0, limit),
	}
}

// find returns a copy of the units kept for a provider with exactly this wire.
func (s *standaloneStaticUnitsShareV2) find(wire []byte) ([]RuntimeTrustedUnitV1, bool) {
	if s == nil {
		return nil, false
	}
	s.mu.Lock()
	kept := s.kept
	s.mu.Unlock()
	for index := range kept {
		if bytes.Equal(kept[index].wire, wire) {
			return cloneRuntimeTrustedUnitsV1(kept[index].units), true
		}
	}
	return nil, false
}

// keep stores copies of wire and of the units the constructor built from it.
func (s *standaloneStaticUnitsShareV2) keep(wire []byte, units []RuntimeTrustedUnitV1) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.kept) >= s.limit {
		return
	}
	for index := range s.kept {
		if bytes.Equal(s.kept[index].wire, wire) {
			return
		}
	}
	s.kept = append(s.kept, standaloneStaticUnitsEntryV2{
		wire:  bytes.Clone(wire),
		units: cloneRuntimeTrustedUnitsV1(units),
	})
}

// cloneRuntimeTrustedUnitsV1 returns an exact copy of units that shares no
// writable memory with it. Closed targets and sites hold no slice, map or
// pointer, so an element copy is a deep copy.
func cloneRuntimeTrustedUnitsV1(units []RuntimeTrustedUnitV1) []RuntimeTrustedUnitV1 {
	clone := slices.Clone(units)
	for index := range clone {
		clone[index].Object = tobj.CloneObject(clone[index].Object)
		clone[index].ClosedTargets = slices.Clone(clone[index].ClosedTargets)
		clone[index].Sites = slices.Clone(clone[index].Sites)
	}
	return clone
}
