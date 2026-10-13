package runtimeabi

import "crypto/sha256"

// The linker-owned standalone bootstrap is separate from the six-entry Island
// consumer and the frozen Memory provider. Ordinary objects cannot call it.
const (
	MemoryRuntimeIslandBootstrapModuleV1 = "tetra.runtime.island-bootstrap.v1"
	MemoryRuntimeIslandOwnerBindV1Symbol = "__tetra_island_owner_bind_v1"
)

func MemoryRuntimeIslandOwnerBindContractV1() MemoryRuntimeIslandConsumerSymbolContractV2 {
	return MemoryRuntimeIslandConsumerSymbolContractV2{
		Name: MemoryRuntimeIslandOwnerBindV1Symbol, ParamSlots: 2, ReturnSlots: 1,
		Digest: sha256.Sum256([]byte("tetra.runtime.island-bootstrap.v1\n" +
			"entry=__tetra_island_owner_bind_v1\n" +
			"behavior=canonical_typed_owner_bind_Island_only\n" +
			"caller=linker_owned_standalone_entry_only\n" +
			"root=exact_private_relocation\n")),
		PhysicalDigest: sha256.Sum256([]byte("tetra.runtime.island-bootstrap.physical.v1\n" +
			"target=linux-x64\nparameters=rdi:descriptor96,rsi:bytes96\n" +
			"result=rax:MemoryRuntimeStatusV2\n" +
			"caller_rsp_mod16=0\ncallee_saved=rbx,rbp,r12,r13,r14,r15\n" +
			"fs_base=unchanged\ndirection_flag=clear\nred_zone=forbidden\n")),
	}
}
