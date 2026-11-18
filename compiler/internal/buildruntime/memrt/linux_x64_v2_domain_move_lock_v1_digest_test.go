package memrt

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

// TestLinuxX64DomainMoveLockEmittedCodeDigest logs the SHA-256 of the
// emitted domain_move code range so a review can bind the trust restamp
// to the exact bytes this lane produced.
func TestLinuxX64DomainMoveLockEmittedCodeDigest(t *testing.T) {
	object, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatal(err)
	}
	offsets := make([]int, 0, len(object.Symbols))
	start := -1
	for _, symbol := range object.Symbols {
		offsets = append(offsets, int(symbol.Offset))
		if symbol.Name == runtimeabi.MemoryRuntimeDomainMoveV2Symbol {
			start = int(symbol.Offset)
		}
	}
	if start < 0 {
		t.Fatal("domain_move symbol missing")
	}
	sort.Ints(offsets)
	end := len(object.Code)
	for _, offset := range offsets {
		if offset > start {
			end = offset
			break
		}
	}
	sum := sha256.Sum256(object.Code[start:end])
	t.Logf("domain_move code bytes=%d sha256=%s", end-start, hex.EncodeToString(sum[:]))
}
