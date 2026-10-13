//go:build linux && amd64

package memrt

import (
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

func actorQueryMutationsV1(task bool) []actorQueryMutationForTest {
	stale := runtimeabi.MemoryRuntimeV2StatusStaleHandle
	invalid := runtimeabi.MemoryRuntimeV2StatusInvalidArgument
	variant := uint64(1)
	if task {
		variant = 0
	}
	tests := []actorQueryMutationForTest{
		{"null-domain", "argument", 0, 0, invalid},
		{"null-authority", "argument", 1, 0, invalid},
		{"foreign-owner-kind", "argument", 2, 6, invalid},
		{"zero-owner", "argument", 3, 0, invalid},
		{"past-owner", "argument", 3, 4097, invalid},
		{"remote-owner", "argument", 3, uint64(1)<<32 | 128, invalid},
		{"zero-generation", "argument", 4, 0, invalid},
		{"truncated-generation", "argument", 4, 11, stale},
		{"null-slot", "argument", 5, 0, invalid},
		{"foreign-slot", "argument", 5, 64, stale},
		{"zero-mapping-generation", "argument", 6, 0, invalid},
		{"retired-mapping-generation", "argument", 6, ^uint64(0), invalid},
		{"truncated-mapping-generation", "argument", 6, 7, stale},
		{"process-domain", "argument", 0, runtimeabi.MemoryProcessRootDomainHandleV2, stale},
		{"process-authority", "argument", 1, linuxX64MemoryProcessAllocatorAuthorityHandle, stale},
		{"root-abi", "root", 0, uint64(linuxX64MemoryRootBytes) << 32, stale},
		{"root-generation", "root", linuxX64MemoryRootGenerationOffset, 0, stale},
		{"null-domain-arena", "root", linuxX64MemoryRootDomainArenaOffset, 0, stale},
		{"null-authority-arena", "root", linuxX64MemoryRootAllocatorAuthorityArenaOffset, 0, stale},
		{"domain-arena-overflow", "root", linuxX64MemoryRootDomainArenaOffset, ^uint64(4095), stale},
		{"authority-arena-alignment", "root", linuxX64MemoryRootAllocatorAuthorityArenaOffset, 1, stale},
		{"domain-arena-generation", "root", linuxX64MemoryRootDomainArenaGenerationOffset, 2, stale},
		{"authority-arena-generation", "root",
			linuxX64MemoryRootAllocatorAuthorityArenaGenerationOffset, 2, stale},
		{"directory-abi", "directory", 0, uint64(704) << 32, stale},
		{"directory-generation", "directory", 8, uint64(2)<<32 | 1, stale},
		{"directory-reserved", "directory", 8, uint64(1)<<32 | 1025, stale},
		{"directory-saturated", "directory", 8, uint64(1)<<32 | 1021,
			runtimeabi.MemoryRuntimeV2StatusBusy},
		{"directory-unknown-class", "directory", 24, 73, stale},
		{"directory-tail", "directory", 32, 1, stale},
		{"directory-actor-unbound", "directory", 24, 8, stale},
		{"directory-runtime-unbound", "directory", 24, 1, stale},
		{"actor-entry-state", "actor-entry", 0, uint64(1)<<32 | 1, stale},
		{"actor-entry-generation", "actor-entry", 0, uint64(2)<<32 | 2, stale},
		{"actor-entry-null", "actor-entry", 16, 0, stale},
		{"actor-entry-interior", "actor-entry", 16, 1, stale},
		{"actor-entry-overflow", "actor-entry", 16, ^uint64(63), stale},
		{"actor-entry-mapping-generation", "actor-entry", 24, 7, stale},
		{"actor-entry-stride", "actor-entry", 32, uint64(512)<<32 | 3670016, stale},
		{"actor-entry-count", "actor-entry", 40, uint64(8)<<32 | 4095, stale},
		{"actor-entry-pair-offset", "actor-entry", 48, uint64(16) << 32, stale},
		{"runtime-quiescing", "row", 0, uint64(2)<<32 | 3, stale},
		{"runtime-generation", "row", 8, 7, stale},
		{"runtime-domain-closing", "domain", 0, uint64(2)<<32 | 3, stale},
		{"runtime-authority-state", "authority", 0, uint64(2)<<32 | 3, stale},
		{"runtime-authority-domain", "authority", 8, 0, stale},
		{"slot-generation", "actor-row", 0, 11, stale},
		{"slot-kind", "actor-row", 280, variant, stale},
		{"slot-flags", "actor-row", 280, 2, stale},
		{"slot-domain", "actor-row", 464, 0, stale},
		{"slot-authority", "actor-row", 472, 0, stale},
		{"domain-header-version", "domain-header", 0, uint64(4096)<<32 | 1, stale},
		{"domain-header-stride", "domain-header", 8, uint64(65536)<<32 | 64, stale},
		{"domain-header-generation", "domain-header", 48, 2, stale},
		{"child-kind", "child-domain", 32, uint64(6)<<32 | 3, stale},
		{"child-owner", "child-domain", 40, 127, stale},
		{"child-generation", "child-domain", 48, 11, stale},
		{"child-budget", "child-domain", 56, 1, stale},
		{"child-parent", "child-domain", 16, 0, stale},
		{"child-parent-authority", "child-domain", 24, 0, stale},
		{"child-authority-state", "child-authority", 0, uint64(1)<<32 | 3, stale},
		{"child-authority-domain", "child-authority", 8, 0, stale},
		{"child-authority-provider", "child-authority", 16, 0, stale},
		{"child-authority-epoch", "child-authority", 24, 0, stale},
	}
	for word := int32(0); word < 4; word++ {
		for _, field := range []struct {
			target string
			offset int32
		}{
			{"actor-entry", 64}, {"row", 32}, {"child-authority", 32}, {"domain-header", 56},
		} {
			tests = append(tests, actorQueryMutationForTest{
				name:   fmt.Sprintf("%s-digest-%d", field.target, word),
				target: field.target, offset: field.offset + word*8, value: 0, status: stale,
			})
		}
	}
	return tests
}
