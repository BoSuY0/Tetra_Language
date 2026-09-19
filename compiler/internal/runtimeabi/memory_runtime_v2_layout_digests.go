package runtimeabi

import (
	"encoding/hex"
	"fmt"
)

// Layout digest accessors for the successor Memory runtime contract.
//
// The pre-successor lane carried these digests as hand-written hexadecimal
// constants. The successor lane derives every leaf digest from the frozen
// contract table in memory_runtime_v2_contract_gen.go, which two independent
// generators produce from docs/architecture/execution_kernel_memrt_binding_v1.md.
// These accessors keep the earlier names available while resolving their value
// from the contract table, so a layout change cannot leave a stale constant
// behind. The process root v2 and domain owner v2 digests differ from the
// pre-successor constants exactly because those two layouts changed.
const (
	MemoryRuntimeV2StatusABIDigestHex        = MemrtSuccessorStatusABISHA256V2
	MemoryRuntimeV2LifecycleBindingDigestHex = MemrtSuccessorLifecycleBindingSHA256V1
	MemoryRuntimeV2FullProviderDigestHex     = MemrtSuccessorFullProviderSHA256V3
)

func decodeMemoryRuntimeV2DigestHex(value string) ([32]byte, error) {
	var digest [32]byte
	raw, err := hex.DecodeString(value)
	if err != nil {
		return digest, fmt.Errorf("memory runtime v2 digest is not hexadecimal: %w", err)
	}
	if len(raw) != len(digest) {
		return digest, fmt.Errorf(
			"memory runtime v2 digest has %d bytes, want %d", len(raw), len(digest),
		)
	}
	copy(digest[:], raw)
	return digest, nil
}

func mustMemoryRuntimeV2DigestHex(value string) [32]byte {
	digest, err := decodeMemoryRuntimeV2DigestHex(value)
	if err != nil {
		panic(err)
	}
	return digest
}

// Hexadecimal forms of the same leaf digests, for the digest cascade checks.
// The process root and domain owner values advanced with the successor layouts
// (process root v2, domain owner v2); the other leaves are unchanged.
var (
	MemoryRuntimeProcessRootLayoutDigestHex = memoryRuntimeV2LeafDigestHex(
		MemrtSuccessorProcessRootLayoutSchemaV2,
	)
	MemoryRuntimeDomainOwnerLayoutDigestHex = memoryRuntimeV2LeafDigestHex(
		MemrtSuccessorDomainOwnerLayoutSchemaV1,
	)
	MemoryRuntimeAllocatorAuthorityLayoutDigestHex = memoryRuntimeV2LeafDigestHex(
		MemrtSuccessorAllocatorAuthorityLayoutSchemaV1,
	)
	MemoryRuntimeTypedOwnerDirectoryLayoutDigestHex = memoryRuntimeV2LeafDigestHex(
		MemrtSuccessorTypedOwnerDirectorySchemaV2,
	)
)

// memoryRuntimeV2LeafDigestHex resolves one frozen leaf digest text by schema.
func memoryRuntimeV2LeafDigestHex(schema string) string {
	for _, leaf := range memrtSuccessorContractLeavesV3 {
		if leaf.Schema == schema {
			return leaf.LeafSHA256
		}
	}
	panic(fmt.Errorf("memory runtime v2 contract has no leaf %q", schema))
}

// memoryRuntimeV2LeafDigest resolves one frozen leaf digest by schema.
func memoryRuntimeV2LeafDigest(schema string) [32]byte {
	for _, leaf := range memrtSuccessorContractLeavesV3 {
		if leaf.Schema == schema {
			return mustMemoryRuntimeV2DigestHex(leaf.LeafSHA256)
		}
	}
	panic(fmt.Errorf("memory runtime v2 contract has no leaf %q", schema))
}

func MemoryRuntimeDomainOwnerLayoutDigest() [32]byte {
	return memoryRuntimeV2LeafDigest(MemrtSuccessorDomainOwnerLayoutSchemaV1)
}

func MemoryRuntimeAllocatorAuthorityLayoutDigest() [32]byte {
	return memoryRuntimeV2LeafDigest(MemrtSuccessorAllocatorAuthorityLayoutSchemaV1)
}

func MemoryRuntimeProcessRootLayoutDigest() [32]byte {
	return memoryRuntimeV2LeafDigest(MemrtSuccessorProcessRootLayoutSchemaV2)
}

func MemoryRuntimeTypedOwnerDirectoryLayoutDigest() [32]byte {
	return memoryRuntimeV2LeafDigest(MemrtSuccessorTypedOwnerDirectorySchemaV2)
}

// Domain binding v1 record: the (domain handle, allocator authority) pair the
// process binding object exports. Its layout is frozen by
// tetra.memory.domain-binding.v1.
const (
	MemoryDomainBindingV1DomainOffset    = 0
	MemoryDomainBindingV1AuthorityOffset = 8
	MemoryDomainBindingV1Size            = 16
	MemoryDomainBindingV1Alignment       = 8
)
