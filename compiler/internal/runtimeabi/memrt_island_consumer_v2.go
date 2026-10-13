package runtimeabi

import "crypto/sha256"

// These are compiler-private consumer entries, not extensions to the frozen
// eighteen-symbol Memory provider or source-callable imports. Their digests
// describe this implementation ABI. They do not grant linker trust or alter
// the frozen TD-004-I consumer-contract leaf.
const (
	MemoryRuntimeIslandNewV2Symbol        = "__tetra_island_new_v2"
	MemoryRuntimeIslandNewDebugV2Symbol   = "__tetra_island_new_debug_v2"
	MemoryRuntimeIslandMakeV2Symbol       = "__tetra_island_make_v2"
	MemoryRuntimeIslandResetV2Symbol      = "__tetra_island_reset_v2"
	MemoryRuntimeIslandDropV2Symbol       = "__tetra_island_drop_v2"
	MemoryRuntimeIslandCloseRetryV2Symbol = "__tetra_island_close_retry_v2"
)

// IsIslandPrivateSymbolV2 identifies the complete generated Island entry set.
// Source declarations and ordinary call/address IR cannot import these entries.
// The backend emits consumer calls only from typed Island operations; trusted
// runtime builders emit the remaining private calls without source declarations.
func IsIslandPrivateSymbolV2(name string) bool {
	switch name {
	case MemoryRuntimeIslandNewV2Symbol, MemoryRuntimeIslandNewDebugV2Symbol,
		MemoryRuntimeIslandMakeV2Symbol, MemoryRuntimeIslandResetV2Symbol,
		MemoryRuntimeIslandDropV2Symbol, MemoryRuntimeIslandCloseRetryV2Symbol,
		MemoryRuntimeIslandBackingOpenV1Symbol, MemoryRuntimeIslandBackingCloseV1Symbol,
		MemoryRuntimeIslandOwnerBindV1Symbol:
		return true
	}
	return false
}

type MemoryRuntimeIslandConsumerSymbolContractV2 struct {
	Name           string
	ParamSlots     int
	ReturnSlots    int
	Digest         [32]byte
	PhysicalDigest [32]byte
}

func MemoryRuntimeIslandConsumerSymbolContractsV2() []MemoryRuntimeIslandConsumerSymbolContractV2 {
	var contracts []MemoryRuntimeIslandConsumerSymbolContractV2
	for _, entry := range []struct {
		name, parameters, result, behavior string
		params, returns                    int
	}{
		{MemoryRuntimeIslandNewV2Symbol, "rdi:caller_domain,rsi:caller_authority,rdx:capacity",
			"rax:capability", "authenticate_caller_claim_owner_open_process_child_" +
				"open_backing_publish_ACTIVE_normal", 3, 1},
		{MemoryRuntimeIslandNewDebugV2Symbol, "rdi:caller_domain,rsi:caller_authority,rdx:capacity",
			"rax:capability", "authenticate_caller_claim_owner_open_process_child_" +
				"open_backing_publish_ACTIVE_debug", 3, 1},
		{MemoryRuntimeIslandMakeV2Symbol, "rdi:capability,rsi:bytes,rdx:alignment",
			"rax:payload_pointer", "pin_authenticate_checked_atomic_bump_release_pin", 3, 1},
		{MemoryRuntimeIslandResetV2Symbol, "rdi:capability",
			"rax:successor_capability", "consume_exclusive_scrub_used_advance_epoch_publish_ACTIVE", 1, 1},
		{MemoryRuntimeIslandDropV2Symbol, "rdi:capability",
			"none", "consume_exclusive_close_backing_publish_FREE_RETIRED_or_RETAINED", 1, 0},
		{MemoryRuntimeIslandCloseRetryV2Symbol, "rdi:consumed_capability,rsi:lifecycle_generation",
			"rax:MemoryRuntimeStatusV2",
			"trusted_cleanup_only_exact_CLOSING_retry_never_resume_source", 2, 1},
	} {
		identity := "target=linux-x64\nmodule=" + MemoryRuntimeIslandConsumerModuleV2 +
			"\nname=" + entry.name + "\n"
		failure := "exit_group_70|never_resume_source_or_return_consumed_owner"
		if entry.name == MemoryRuntimeIslandCloseRetryV2Symbol {
			failure = "status_code_low32_detail_high32|keep_CLOSING_pair_for_retry|" +
				"post_mutation_fault_exit_group_70"
		}
		contract := "schema=tetra.runtime.island.private-entry.v2\n" + identity +
			"consumer_sha256=" + MemoryRuntimeIslandBackingConsumerDigestV1Hex + "\n" +
			"behavior=" + entry.behavior + "\n" +
			"root=private_exact_relocation_only|never_runtime_argument\n" +
			"failure=" + failure + "\n"
		physical := "schema=tetra.runtime.island.private-entry.physical-abi.v2\n" + identity +
			"parameters=" + entry.parameters + "\nresults=" + entry.result + "\n" +
			"slot=u64\ncaller_rsp_mod16=0\ncallee_rsp_mod16=8\nred_zone=forbidden\n" +
			"direction_flag=clear\nfs_base=unchanged\ncallee_saved=rbx,rbp,r12,r13,r14,r15\n"
		contracts = append(contracts, MemoryRuntimeIslandConsumerSymbolContractV2{
			Name: entry.name, ParamSlots: entry.params, ReturnSlots: entry.returns,
			Digest: sha256.Sum256([]byte(contract)), PhysicalDigest: sha256.Sum256([]byte(physical)),
		})
	}
	return contracts
}
