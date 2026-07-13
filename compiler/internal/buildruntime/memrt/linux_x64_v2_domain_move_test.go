package memrt

import (
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxX64TelemetryCandidateIsMissingOnlyDomainMove(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	present := make(map[string]struct{}, len(candidate.Symbols))
	for _, symbol := range candidate.Symbols {
		present[symbol.Name] = struct{}{}
	}
	var missing []string
	for _, name := range runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols() {
		if _, ok := present[name]; !ok {
			missing = append(missing, name)
		}
	}
	want := []string{runtimeabi.MemoryRuntimeDomainMoveV2Symbol}
	if len(missing) != len(want) || missing[0] != want[0] {
		t.Fatalf("missing full-provider symbols = %v, want %v", missing, want)
	}
}

func TestLinuxX64DomainMoveCandidateProvidesExactFullV2Symbol(t *testing.T) {
	candidate, err := buildLinuxX64DomainMoveCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64DomainMoveCandidateObject: %v", err)
	}
	profile, err := ValidateProviderObject(candidate)
	if err != nil {
		t.Fatalf("ValidateProviderObject: %v", err)
	}
	if profile != MemoryRuntimeProviderProfileV2Full {
		t.Fatalf("provider profile = %v, want V2Full", profile)
	}
	if linuxX64MemoryDomainMoveMaxEntries != 256 {
		t.Fatalf("domain move max entries = %d", linuxX64MemoryDomainMoveMaxEntries)
	}
}
