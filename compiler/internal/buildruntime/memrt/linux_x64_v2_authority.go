package memrt

import (
	"encoding/binary"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

// emitAllocatorAuthorityIdentityChecks validates the immutable identity of the
// authority record at rdi. The caller has resolved its bounded slot and holds
// the registry lock. It must also prove the complete domain association before
// allocation metadata access. Returned branches target the caller's failure
// path, which owns its status/fatal and lock-release policy.
//
// The check preserves rdi and all callee-saved registers; rax and rdx are scratch.
func emitAllocatorAuthorityIdentityChecks(
	e *x64.Emitter, rootLocal, authorityLocal int32,
) []int {
	var invalid []int
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityControlOffset)
	emitWorkerMovRdxFromRbpDisp(e, authorityLocal)
	e.Emit(0x48, 0xc1, 0xea, 0x20) // shr rdx, 32: issued generation
	e.Emit(0x48, 0x85, 0xd2)       // test rdx, rdx
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x48, 0xc1, 0xe2, 0x20) // shl rdx, 32
	e.Emit(0x48, 0x83, 0xca, byte(linuxX64MemoryAllocatorAuthorityStateActive))
	e.Emit(0x48, 0x39, 0xd0) // cmp rax, rdx: generation, ACTIVE and reserved zero
	invalid = append(invalid, e.JnzRel32())

	// One qword includes provider_id, abi_major and reserved-zero flags.
	e.MovRaxFromRdiDisp(linuxX64MemoryAllocatorAuthorityProviderIDOffset)
	emitAllocateMovRdxImm64(e, uint64(linuxX64MemoryAllocatorAuthorityProviderID)|
		uint64(linuxX64MemoryAllocatorAuthorityABIMajor)<<32)
	e.Emit(0x48, 0x39, 0xd0)
	invalid = append(invalid, e.JnzRel32())

	e.MovRaxFromRbpDisp(rootLocal)
	e.MovRdxFromRdiDisp(linuxX64MemoryAllocatorAuthorityIssuerEpochOffset)
	e.Emit(0x48, 0x85, 0xd2) // test rdx, rdx
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x48, 0x3b, 0x90) // cmp rdx, [rax+root_generation]
	emitWorkerUint32(e, linuxX64MemoryRootGenerationOffset)
	invalid = append(invalid, e.JnzRel32())

	digest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	for word := 0; word < len(digest)/8; word++ {
		e.MovRaxFromRdiDisp(int32(linuxX64MemoryAllocatorAuthorityDigestOffset + word*8))
		emitAllocateMovRdxImm64(e, binary.LittleEndian.Uint64(digest[word*8:]))
		e.Emit(0x48, 0x39, 0xd0)
		invalid = append(invalid, e.JnzRel32())
	}
	return invalid
}
