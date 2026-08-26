// Command actorterminalabi generates the Actor terminal proof contract.
//
//go:generate go run ./generate.go -root ../../..
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"reflect"

	"tetra_language/internal/strictjson"
)

const (
	actorTerminalContractSchemaV1 = "tetra.actor.terminal-proof.v1"
	actorTerminalTargetV1         = "linux-x64"
	zeroDigestV1                  = "00000000000000000000000000000000" +
		"00000000000000000000000000000000"
)

type actorTerminalFieldV1 struct {
	Name   string `json:"name"`
	Offset uint64 `json:"offset_bytes"`
	Size   uint64 `json:"size_bytes"`
	Type   string `json:"type"`
}

type actorTerminalRecordV1 struct {
	Align  uint64                 `json:"align_bytes"`
	Fields []actorTerminalFieldV1 `json:"fields"`
	Name   string                 `json:"name"`
	Size   uint64                 `json:"size_bytes"`
}

type actorTerminalTransitionV1 struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type actorTerminalTaskJoinContractV1 struct {
	Bytes                       uint64                      `json:"bytes"`
	CleanupAttempts             uint64                      `json:"cleanup_attempts"`
	CompatibleLosses            uint64                      `json:"compatible_losses"`
	CompatibleResultTransitions []actorTerminalTransitionV1 `json:"compatible_result_transitions"`
	DirectTerminalToIdle        bool                        `json:"direct_terminal_to_idle"`
	GenerationOffset            uint64                      `json:"generation_offset"`
	GenerationPreserved         bool                        `json:"generation_preserved"`
	PayloadClearBytes           uint64                      `json:"payload_clear_bytes"`
	PayloadClearOffset          uint64                      `json:"payload_clear_offset"`
	ReleaseIdleLast             bool                        `json:"release_idle_last"`
	SoleClearingCAS             bool                        `json:"sole_clearing_cas"`
	TerminalSourceWaitStates    []string                    `json:"terminal_source_wait_states"`
	WaitStates                  []string                    `json:"wait_states"`
	ZeroGenerationForbidden     bool                        `json:"zero_generation_forbidden"`
	GenerationReuseForbidden    bool                        `json:"generation_reuse_forbidden"`
}

type actorTerminalScratchContractV1 struct {
	Alignment              uint64 `json:"alignment"`
	Bytes                  uint64 `json:"bytes"`
	CensusScratchOffset    uint64 `json:"census_scratch_offset"`
	GroupReceiptsOffset    uint64 `json:"group_receipts_offset"`
	HashWorkingOffset      uint64 `json:"hash_working_offset"`
	InventoryOffset        uint64 `json:"inventory_offset"`
	ProofOffset            uint64 `json:"proof_offset"`
	RawReceiptOffset       uint64 `json:"raw_receipt_offset"`
	RequiredZeroTailBytes  uint64 `json:"required_zero_tail_bytes"`
	RequiredZeroTailOffset uint64 `json:"required_zero_tail_offset"`
	SidecarControlBytes    uint64 `json:"sidecar_control_bytes"`
	SidecarControlOffset   uint64 `json:"sidecar_control_offset"`
	SourceRowScratchOffset uint64 `json:"source_row_scratch_offset"`
	UnmapReceiptsOffset    uint64 `json:"unmap_receipts_offset"`
}

type actorTerminalSidecarContractV1 struct {
	ExtentBytes         uint64   `json:"extent_bytes"`
	Generation          uint64   `json:"generation"`
	MainPhysicalID      uint64   `json:"main_physical_id"`
	RawMunmapOwnerCount uint64   `json:"raw_munmap_owner_count"`
	SingleUse           bool     `json:"single_use"`
	States              []string `json:"states"`
	UnmapRetry          bool     `json:"unmap_retry"`
}

type actorTerminalInventoryContractV1 struct {
	GroupCensusRecords []uint64 `json:"group_census_records"`
	GroupEntryCounts   []uint64 `json:"group_entry_counts"`
	GroupRanks         []uint64 `json:"group_ranks"`
	TotalCensusRecords uint64   `json:"total_census_records"`
	TotalEntries       uint64   `json:"total_entries"`
}

type actorTerminalResourceContractV1 struct {
	BinaryPayloadMax  uint64 `json:"binary_payload_max"`
	CensusBytes       uint64 `json:"census_bytes"`
	FixedRecordBytes  uint64 `json:"fixed_record_bytes"`
	GroupReceipts     uint64 `json:"group_receipts"`
	InventoryEntries  uint64 `json:"inventory_entries"`
	ManifestMax       uint64 `json:"manifest_max"`
	ProofBytes        uint64 `json:"proof_bytes"`
	RawFrozenBytes    uint64 `json:"raw_frozen_bytes"`
	RawReceiptBytes   uint64 `json:"raw_receipt_bytes"`
	RuntimeReceipts   uint64 `json:"runtime_receipts"`
	SupplementalBytes uint64 `json:"supplemental_bytes"`
	UnmapReceipts     uint64 `json:"unmap_receipts"`
}

type actorTerminalGovernorContractV1 struct {
	ActorRuntimeRootBytes uint64 `json:"actor_runtime_root_bytes"`
	CommittedParentBytes  uint64 `json:"committed_parent_bytes"`
	ReservedParentBytes   uint64 `json:"reserved_parent_bytes"`
	RetainedMappingCount  uint64 `json:"retained_mapping_count"`
	StateTaskCharge       uint64 `json:"state_task_charge"`
}

type actorTerminalEvidenceContractV1 struct {
	ActualHandleMask      uint32 `json:"actual_handle_mask"`
	DevelopmentVerdict    string `json:"development_verdict"`
	PromotionVerdict      bool   `json:"promotion_verdict"`
	SyntheticBoundaryMask uint32 `json:"synthetic_boundary_mask"`
}

type actorTerminalDigestContractV1 struct {
	ActorRuntimeIntegrated string   `json:"actor_runtime_integrated"`
	ActorShadowLayout      string   `json:"actor_shadow_layout"`
	GroupContracts         []string `json:"group_contracts"`
	InventorySchema        string   `json:"inventory_schema"`
	RuntimeHandleReceipt   string   `json:"runtime_handle_receipt"`
}

type actorTerminalContractV1 struct {
	Digests   actorTerminalDigestContractV1    `json:"digests"`
	Evidence  actorTerminalEvidenceContractV1  `json:"evidence"`
	Governor  actorTerminalGovernorContractV1  `json:"governor"`
	Inventory actorTerminalInventoryContractV1 `json:"inventory"`
	Records   []actorTerminalRecordV1          `json:"records"`
	Resources actorTerminalResourceContractV1  `json:"resources"`
	Schema    string                           `json:"schema"`
	Scratch   actorTerminalScratchContractV1   `json:"scratch"`
	Sidecar   actorTerminalSidecarContractV1   `json:"sidecar"`
	Target    string                           `json:"target"`
	TaskJoin  actorTerminalTaskJoinContractV1  `json:"task_join"`
	Version   uint64                           `json:"version"`
}

func canonicalActorTerminalContractV1() actorTerminalContractV1 {
	return actorTerminalContractV1{
		Schema:  actorTerminalContractSchemaV1,
		Target:  actorTerminalTargetV1,
		Version: 1,
		Records: canonicalActorTerminalRecordsV1(),
		TaskJoin: actorTerminalTaskJoinContractV1{
			Bytes: 128, CleanupAttempts: 3, CompatibleLosses: 2,
			CompatibleResultTransitions: []actorTerminalTransitionV1{
				{From: "EMPTY", To: "BUILDING"},
				{From: "BUILDING", To: "RESULT_READY"},
			},
			DirectTerminalToIdle: false, GenerationOffset: 0,
			GenerationPreserved: true, PayloadClearBytes: 120,
			PayloadClearOffset: 8, ReleaseIdleLast: true, SoleClearingCAS: true,
			TerminalSourceWaitStates: []string{
				"ARMING", "NOTIFIED", "TIMED_OUT", "CANCELED",
			},
			WaitStates: []string{
				"IDLE", "ARMING", "PARKED", "NOTIFIED", "TIMED_OUT",
				"CANCELED", "SNAPSHOTTING", "CLEARING",
			},
			ZeroGenerationForbidden: true, GenerationReuseForbidden: true,
		},
		Scratch: actorTerminalScratchContractV1{
			Alignment: 64, Bytes: 16_384, InventoryOffset: 0,
			UnmapReceiptsOffset: 4_736,
			GroupReceiptsOffset: 5_504, ProofOffset: 6_272,
			RawReceiptOffset: 6_464, SourceRowScratchOffset: 6_592,
			CensusScratchOffset: 10_688, HashWorkingOffset: 10_816,
			SidecarControlOffset: 13_504, SidecarControlBytes: 64,
			RequiredZeroTailOffset: 13_568, RequiredZeroTailBytes: 2_816,
		},
		Sidecar: actorTerminalSidecarContractV1{
			ExtentBytes: 262_144, Generation: 1, MainPhysicalID: 1,
			RawMunmapOwnerCount: 1, SingleUse: true,
			States: []string{
				"EMPTY", "PREPARED", "SYSCALL_INFLIGHT", "UNMAPPED",
				"RECEIPT_FINALIZED", "CHARGE_RELEASED",
			},
			UnmapRetry: false,
		},
		Inventory: actorTerminalInventoryContractV1{
			GroupRanks:       []uint64{1, 2, 3, 4, 5, 6},
			GroupEntryCounts: []uint64{7, 5, 10, 6, 6, 3},
			GroupCensusRecords: []uint64{
				16_385, 143_394, 794_624, 73_857, 41_234, 5_120,
			},
			TotalEntries: 37, TotalCensusRecords: 1_074_614,
		},
		Resources: actorTerminalResourceContractV1{
			RawFrozenBytes: 136_634_368, SupplementalBytes: 1_388_800,
			CensusBytes: 137_550_592, InventoryEntries: 37,
			UnmapReceipts: 6, GroupReceipts: 6, RuntimeReceipts: 5,
			ProofBytes: 192, RawReceiptBytes: 128, FixedRecordBytes: 7_232,
			BinaryPayloadMax: 275_580_992, ManifestMax: 1_048_576,
		},
		Governor: actorTerminalGovernorContractV1{
			CommittedParentBytes: 3_670_016, ReservedParentBytes: 3_670_016,
			ActorRuntimeRootBytes: 2_621_440, StateTaskCharge: 1_048_576,
			RetainedMappingCount: 1,
		},
		Evidence: actorTerminalEvidenceContractV1{
			ActualHandleMask: 0x15, SyntheticBoundaryMask: 0x1f,
			DevelopmentVerdict: "DEVELOPMENT_NONPROMOTABLE", PromotionVerdict: false,
		},
		Digests: actorTerminalDigestContractV1{
			ActorRuntimeIntegrated: "b6c761cb61a5201f11af220e77338631" +
				"1123b77c2d05512e68e62a6535b85048",
			ActorShadowLayout: "89ca6d4fb28f06094bbe4d51ae0c21ee" +
				"d412d39953e4368e719189de1cbffba8",
			InventorySchema: "61ea9f8bd140ec2d5f10ddda82f087f9" +
				"b74f853338fcd38d1f390b1518fb5e30",
			GroupContracts: []string{
				"d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66",
				"0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51",
				"ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227",
				"8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361",
				"a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce",
				"c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84",
			},
			RuntimeHandleReceipt: "54591d015f5b7ba943a5c1a2c04d2449" +
				"280788978f6f954263eaade450c04c96",
		},
	}
}

func canonicalActorTerminalRecordsV1() []actorTerminalRecordV1 {
	field := func(name string, offset, size uint64, kind string) actorTerminalFieldV1 {
		return actorTerminalFieldV1{Name: name, Offset: offset, Size: size, Type: kind}
	}
	return []actorTerminalRecordV1{
		{Name: "TaskJoinWaiterV1", Size: 128, Align: 64, Fields: []actorTerminalFieldV1{
			field("join_generation", 0, 8, "atomic_u64"),
			field("task_slot_ptr", 8, 8, "u64"),
			field("task_generation", 16, 8, "u64"),
			field("completion_epoch", 24, 8, "u64"),
			field("deadline_ns", 32, 8, "u64"),
			field("owner_actor_slot_ptr", 40, 8, "u64"),
			field("owner_actor_generation", 48, 8, "u64"),
			field("owner_worker_handle", 56, 8, "u64"),
			field("result_ptr", 64, 8, "u64"),
			field("result_bytes", 72, 8, "u64"),
			field("reserved_zero", 80, 48, "bytes48"),
		}},
		{Name: "ActorTerminalInventoryEntryV1", Size: 128, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("entry_bytes", 4, 4, "u32=128"),
			field("group_rank", 8, 4, "u32=1_to6"), field("entry_kind", 12, 4, "u32"),
			field("ordinal", 16, 4, "u32"), field("flags", 20, 4, "u32"),
			field("generation", 24, 8, "u64"), field("base", 32, 8, "u64"),
			field("extent", 40, 8, "u64"), field("layout_digest", 48, 32, "bytes32"),
			field("terminal_census_digest", 80, 32, "bytes32"),
			field("live_count", 112, 4, "u32=0"), field("pending_count", 116, 4, "u32=0"),
			field("nonzero_pair_count", 120, 4, "u32=0"),
			field("terminal_state", 124, 4, "u32=FROZEN1"),
		}},
		{Name: "ActorTerminalCensusRecordV1", Size: 128, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("record_bytes", 4, 4, "u32=128"),
			field("group_rank", 8, 4, "u32=1_to6"), field("entry_kind", 12, 4, "u32"),
			field("source_ordinal", 16, 8, "u64"), field("source_record_bytes", 24, 4, "u32"),
			field("terminal_variant", 28, 4, "u32"),
			field("source_layout_digest", 32, 32, "bytes32"),
			field("source_record_digest", 64, 32, "bytes32"),
			field("snapshot_generation", 96, 8, "u64"), field("live_count", 104, 8, "u64=0"),
			field("pending_count", 112, 8, "u64=0"), field("nonzero_pair_count", 120, 8, "u64=0"),
		}},
		{Name: "ActorTerminalUnmapReceiptV1", Size: 128, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("receipt_bytes", 4, 4, "u32=128"),
			field("group_rank", 8, 4, "u32=1_to6"), field("entry_kind", 12, 4, "u32"),
			field("lifecycle_generation", 16, 8, "u64"), field("mapping_generation", 24, 8, "u64"),
			field("original_base", 32, 8, "u64"), field("original_extent", 40, 8, "u64"),
			field("layout_digest", 48, 32, "bytes32"),
			field("terminal_content_digest", 80, 32, "bytes32"),
			field("live_count", 112, 4, "u32=0"), field("pending_count", 116, 4, "u32=0"),
			field("nonzero_pair_count", 120, 4, "u32=0"),
			field("terminal_state", 124, 4, "u32=UNMAPPED2"),
		}},
		{Name: "ExternalOwnerTerminalGroupReceiptV1", Size: 128, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("receipt_bytes", 4, 4, "u32=128"),
			field("owner_class", 8, 4, "u32=ACTOR_TASK2"), field("group_rank", 12, 4, "u32=1_to6"),
			field("lifecycle_generation", 16, 8, "u64"), field("mapping_generation", 24, 8, "u64"),
			field("scanned_record_count", 32, 4, "u32"), field("terminal_state", 36, 4, "u32=FROZEN1"),
			field("live_count", 40, 8, "u64=0"), field("pending_count", 48, 8, "u64=0"),
			field("nonzero_pair_count", 56, 8, "u64=0"), field("inventory_root", 64, 32, "bytes32"),
			field("group_contract_digest", 96, 32, "bytes32"),
		}},
		{Name: "RuntimeHandleTerminalReceiptV1", Size: 128, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("receipt_bytes", 4, 4, "u32=128"),
			field("handle_ordinal", 8, 4, "u32=1_to5"), field("object_kind", 12, 4, "u32"),
			field("lifecycle_generation", 16, 8, "u64"), field("runtime_mapping_generation", 24, 8, "u64"),
			field("slot_generation", 32, 8, "u64"), field("state", 40, 4, "u32=QUIESCING3"),
			field("flags", 44, 4, "u32=0"), field("domain_handle", 48, 8, "u64=0"),
			field("allocator_authority", 56, 8, "u64=0"),
			field("subsystem_contract_digest", 64, 32, "bytes32"),
			field("terminal_proof_digest", 96, 32, "bytes32"),
		}},
		{Name: "MemrtExternalOwnerTerminalProofV1", Size: 192, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("proof_bytes", 4, 4, "u32=192"),
			field("owner_class", 8, 4, "u32=ACTOR_TASK2"), field("flags", 12, 4, "u32=READ_ONLY_SEALED1"),
			field("lifecycle_generation", 16, 8, "u64"), field("mapping_generation", 24, 8, "u64"),
			field("mapping_base", 32, 8, "u64"), field("mapping_bytes", 40, 8, "u64=3670016"),
			field("layout_digest", 48, 32, "bytes32"), field("mapping_content_digest", 80, 32, "bytes32"),
			field("child_receipt_merkle_root", 112, 32, "bytes32"),
			field("semantic_contract_digest", 144, 32, "bytes32"),
			field("live_count", 176, 4, "u32=0"), field("pending_count", 180, 4, "u32=0"),
			field("nonzero_pair_count", 184, 4, "u32=0"), field("child_receipt_count", 188, 4, "u32=6"),
		}},
		{Name: "ActorTerminalRawReceiptV1", Size: 128, Align: 8, Fields: []actorTerminalFieldV1{
			field("abi_version", 0, 4, "u32=1"), field("receipt_bytes", 4, 4, "u32=128"),
			field("owner_class", 8, 4, "u32=ACTOR_TASK2"), field("terminal_state", 12, 4, "u32=FROZEN1"),
			field("receipt_generation", 16, 8, "u64"), field("mapping_generation", 24, 8, "u64"),
			field("base", 32, 8, "u64"), field("bytes", 40, 8, "u64=3670016"),
			field("layout_digest", 48, 32, "bytes32"), field("terminal_proof_digest", 80, 32, "bytes32"),
			field("live_count", 112, 4, "u32=0"), field("pending_count", 116, 4, "u32=0"),
			field("nonzero_pair_count", 120, 4, "u32=0"), field("flags", 124, 4, "u32=READ_ONLY_SEALED1"),
		}},
		{Name: "ActorSidecarTeardownControlV1", Size: 64, Align: 64, Fields: []actorTerminalFieldV1{
			field("control", 0, 8, "atomic_u64"), field("sidecar_base", 8, 8, "u64"),
			field("sidecar_extent", 16, 8, "u64=262144"), field("mapping_generation", 24, 8, "u64"),
			field("layout_digest", 32, 32, "bytes32"),
		}},
	}
}

func validateActorTerminalContractV1(contract actorTerminalContractV1) error {
	expected := canonicalActorTerminalContractV1()
	if contract.Schema != actorTerminalContractSchemaV1 || contract.Target != actorTerminalTargetV1 ||
		contract.Version != 1 || len(contract.Records) != len(expected.Records) {
		return errors.New("actorterminalabi: contract header is invalid")
	}
	for index, record := range contract.Records {
		if record.Name == "" || record.Size == 0 || record.Align == 0 ||
			record.Size%record.Align != 0 || len(record.Fields) == 0 {
			return fmt.Errorf("actorterminalabi: record %d header is invalid", index)
		}
		cursor := uint64(0)
		for fieldIndex, field := range record.Fields {
			if field.Name == "" || field.Type == "" || field.Size == 0 || field.Offset != cursor {
				return fmt.Errorf(
					"actorterminalabi: record %d field %d is not contiguous",
					index,
					fieldIndex,
				)
			}
			end, carry := bits.Add64(cursor, field.Size, 0)
			if carry != 0 || end > record.Size {
				return fmt.Errorf("actorterminalabi: record %d overflows", index)
			}
			cursor = end
		}
		if cursor != record.Size || !reflect.DeepEqual(record, expected.Records[index]) {
			return fmt.Errorf("actorterminalabi: record %d differs from the ABI", index)
		}
	}
	if !reflect.DeepEqual(contract.TaskJoin, expected.TaskJoin) {
		return errors.New("actorterminalabi: TaskJoin protocol is invalid")
	}
	if err := validateActorTerminalScratchV1(contract); err != nil {
		return err
	}
	if !reflect.DeepEqual(contract.Sidecar, expected.Sidecar) {
		return errors.New("actorterminalabi: sidecar protocol is invalid")
	}
	if err := validateActorTerminalInventoryV1(contract); err != nil {
		return err
	}
	if err := validateActorTerminalResourcesV1(contract); err != nil {
		return err
	}
	if !reflect.DeepEqual(contract.Governor, expected.Governor) {
		return errors.New("actorterminalabi: governor projection is invalid")
	}
	governorTotal, carry := bits.Add64(
		contract.Governor.ActorRuntimeRootBytes,
		contract.Governor.StateTaskCharge,
		0,
	)
	if carry != 0 || governorTotal != contract.Governor.CommittedParentBytes ||
		contract.Governor.ReservedParentBytes != contract.Governor.CommittedParentBytes {
		return errors.New("actorterminalabi: governor conservation failed")
	}
	if !reflect.DeepEqual(contract.Evidence, expected.Evidence) ||
		contract.Evidence.ActualHandleMask != 0x15 ||
		contract.Evidence.SyntheticBoundaryMask != 0x1f || contract.Evidence.PromotionVerdict {
		return errors.New("actorterminalabi: evidence boundary is invalid")
	}
	if !reflect.DeepEqual(contract.Digests, expected.Digests) {
		return errors.New("actorterminalabi: digest closure is invalid")
	}
	return nil
}

func validateActorTerminalScratchV1(contract actorTerminalContractV1) error {
	scratch := contract.Scratch
	offset := uint64(0)
	checks := [8]struct {
		got   uint64
		count uint64
		bytes uint64
	}{
		{scratch.InventoryOffset, contract.Inventory.TotalEntries, 128},
		{scratch.UnmapReceiptsOffset, contract.Resources.UnmapReceipts, 128},
		{scratch.GroupReceiptsOffset, contract.Resources.GroupReceipts, 128},
		{scratch.ProofOffset, 1, contract.Resources.ProofBytes},
		{scratch.RawReceiptOffset, 1, contract.Resources.RawReceiptBytes},
		{scratch.SourceRowScratchOffset, 1, 4_096},
		{scratch.CensusScratchOffset, 1, 128},
		{scratch.HashWorkingOffset, 1, 2_688},
	}
	for _, check := range checks {
		if check.got != offset {
			return errors.New("actorterminalabi: scratch offset is invalid")
		}
		high, size := bits.Mul64(check.count, check.bytes)
		if high != 0 {
			return errors.New("actorterminalabi: scratch multiplication overflow")
		}
		var carry uint64
		offset, carry = bits.Add64(offset, size, 0)
		if carry != 0 {
			return errors.New("actorterminalabi: scratch addition overflow")
		}
	}
	if scratch.Alignment != 64 || scratch.SidecarControlOffset != offset ||
		scratch.SidecarControlOffset%scratch.Alignment != 0 ||
		scratch.SidecarControlBytes != 64 {
		return errors.New("actorterminalabi: sidecar control placement is invalid")
	}
	offset += scratch.SidecarControlBytes
	if scratch.RequiredZeroTailOffset != offset || scratch.RequiredZeroTailBytes != 2_816 ||
		offset+scratch.RequiredZeroTailBytes != scratch.Bytes || scratch.Bytes != 16_384 {
		return errors.New("actorterminalabi: scratch tail is invalid")
	}
	return nil
}

func validateActorTerminalInventoryV1(contract actorTerminalContractV1) error {
	inventory := contract.Inventory
	if len(inventory.GroupRanks) != 6 || len(inventory.GroupEntryCounts) != 6 ||
		len(inventory.GroupCensusRecords) != 6 {
		return errors.New("actorterminalabi: inventory group count is invalid")
	}
	entries := uint64(0)
	census := uint64(0)
	for index := range inventory.GroupRanks {
		if inventory.GroupRanks[index] != uint64(index+1) {
			return errors.New("actorterminalabi: inventory group order is invalid")
		}
		var carry uint64
		entries, carry = bits.Add64(entries, inventory.GroupEntryCounts[index], 0)
		if carry != 0 {
			return errors.New("actorterminalabi: inventory entry count overflow")
		}
		census, carry = bits.Add64(census, inventory.GroupCensusRecords[index], 0)
		if carry != 0 {
			return errors.New("actorterminalabi: inventory census count overflow")
		}
	}
	if entries != inventory.TotalEntries || entries != 37 ||
		census != inventory.TotalCensusRecords || census != 1_074_614 {
		return errors.New("actorterminalabi: inventory totals are invalid")
	}
	return nil
}

func validateActorTerminalResourcesV1(contract actorTerminalContractV1) error {
	resources := contract.Resources
	fixedCounts := [4]uint64{
		resources.InventoryEntries,
		resources.UnmapReceipts,
		resources.GroupReceipts,
		resources.RuntimeReceipts,
	}
	fixed := uint64(0)
	for _, count := range fixedCounts {
		high, value := bits.Mul64(count, 128)
		if high != 0 {
			return errors.New("actorterminalabi: fixed record multiplication overflow")
		}
		var carry uint64
		fixed, carry = bits.Add64(fixed, value, 0)
		if carry != 0 {
			return errors.New("actorterminalabi: fixed record addition overflow")
		}
	}
	for _, value := range [2]uint64{resources.ProofBytes, resources.RawReceiptBytes} {
		var carry uint64
		fixed, carry = bits.Add64(fixed, value, 0)
		if carry != 0 {
			return errors.New("actorterminalabi: fixed record addition overflow")
		}
	}
	if fixed != resources.FixedRecordBytes || fixed != 7_232 ||
		resources.InventoryEntries != contract.Inventory.TotalEntries {
		return errors.New("actorterminalabi: fixed record bytes are invalid")
	}
	total := uint64(0)
	for _, value := range [4]uint64{
		resources.RawFrozenBytes,
		resources.SupplementalBytes,
		resources.CensusBytes,
		resources.FixedRecordBytes,
	} {
		var carry uint64
		total, carry = bits.Add64(total, value, 0)
		if carry != 0 {
			return errors.New("actorterminalabi: payload addition overflow")
		}
	}
	if total != resources.BinaryPayloadMax || total != 275_580_992 ||
		resources.ManifestMax != 1_048_576 ||
		resources.CensusBytes != contract.Inventory.TotalCensusRecords*128 {
		return errors.New("actorterminalabi: payload cap is invalid")
	}
	return nil
}

func generateActorTerminalArtifactsV1() ([]byte, []byte, error) {
	contract := canonicalActorTerminalContractV1()
	if err := validateActorTerminalContractV1(contract); err != nil {
		return nil, nil, err
	}
	rawContract, err := json.Marshal(contract)
	if err != nil {
		return nil, nil, err
	}
	canonicalContract, err := strictjson.Canonicalize(rawContract)
	if err != nil {
		return nil, nil, err
	}
	canonicalSchema, err := strictjson.Canonicalize([]byte(actorTerminalProofSchemaV1))
	if err != nil {
		return nil, nil, err
	}
	return append(canonicalContract, '\n'), append(canonicalSchema, '\n'), nil
}

func parseActorTerminalContractV1(raw []byte) (actorTerminalContractV1, error) {
	var contract actorTerminalContractV1
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = 1 << 20
	if err := strictjson.Decode(raw, &contract, limits); err != nil {
		return actorTerminalContractV1{}, err
	}
	return contract, nil
}

func writeActorTerminalArtifactsV1(root string) error {
	contract, schema, err := generateActorTerminalArtifactsV1()
	if err != nil {
		return err
	}
	outputs := [2]struct {
		path string
		raw  []byte
	}{
		{"docs/contracts/actors/actor-terminal-proof.v1.json", contract},
		{"docs/contracts/actors/actor-terminal-proof.v1.schema.json", schema},
	}
	for _, output := range outputs {
		path := filepath.Join(root, filepath.FromSlash(output.path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, output.raw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func main() {
	root := flag.String("root", ".", "repository root and output root")
	flag.Parse()
	if err := writeActorTerminalArtifactsV1(*root); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

const actorTerminalProofSchemaV1 = `
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "tetra.actor.terminal-proof.v1.schema",
  "type": "object",
  "additionalProperties": false,
  "required": [
    "digests", "evidence", "governor", "inventory", "records", "resources",
    "schema", "scratch", "sidecar", "target", "task_join", "version"
  ],
  "properties": {
    "digests": {"$ref": "#/$defs/digests"},
    "evidence": {"$ref": "#/$defs/evidence"},
    "governor": {"$ref": "#/$defs/governor"},
    "inventory": {"$ref": "#/$defs/inventory"},
    "records": {
      "type": "array", "minItems": 9, "maxItems": 9,
      "items": {"$ref": "#/$defs/record"}
    },
    "resources": {"$ref": "#/$defs/resources"},
    "schema": {"const": "tetra.actor.terminal-proof.v1"},
    "scratch": {"$ref": "#/$defs/scratch"},
    "sidecar": {"$ref": "#/$defs/sidecar"},
    "target": {"const": "linux-x64"},
    "task_join": {"$ref": "#/$defs/task_join"},
    "version": {"const": 1}
  },
  "$defs": {
    "field": {
      "type": "object", "additionalProperties": false,
      "required": ["name", "offset_bytes", "size_bytes", "type"],
      "properties": {
        "name": {"type": "string", "minLength": 1},
        "offset_bytes": {"type": "integer", "minimum": 0},
        "size_bytes": {"type": "integer", "minimum": 1},
        "type": {"type": "string", "minLength": 1}
      }
    },
    "record": {
      "type": "object", "additionalProperties": false,
      "required": ["align_bytes", "fields", "name", "size_bytes"],
      "properties": {
        "align_bytes": {"type": "integer", "minimum": 8},
        "fields": {"type": "array", "minItems": 1, "items": {"$ref": "#/$defs/field"}},
        "name": {"type": "string", "minLength": 1},
        "size_bytes": {"type": "integer", "minimum": 64}
      }
    },
    "transition": {
      "type": "object", "additionalProperties": false,
      "required": ["from", "to"],
      "properties": {"from": {"type": "string"}, "to": {"type": "string"}}
    },
    "task_join": {
      "type": "object", "additionalProperties": false,
      "required": [
        "bytes", "cleanup_attempts", "compatible_losses", "compatible_result_transitions",
        "direct_terminal_to_idle", "generation_offset", "generation_preserved",
        "generation_reuse_forbidden", "payload_clear_bytes", "payload_clear_offset",
        "release_idle_last", "sole_clearing_cas", "terminal_source_wait_states",
        "wait_states", "zero_generation_forbidden"
      ],
      "properties": {
        "bytes": {"const": 128}, "cleanup_attempts": {"const": 3},
        "compatible_losses": {"const": 2},
        "compatible_result_transitions": {
          "type": "array", "minItems": 2, "maxItems": 2,
          "items": {"$ref": "#/$defs/transition"}
        },
        "direct_terminal_to_idle": {"const": false}, "generation_offset": {"const": 0},
        "generation_preserved": {"const": true}, "generation_reuse_forbidden": {"const": true},
        "payload_clear_bytes": {"const": 120}, "payload_clear_offset": {"const": 8},
        "release_idle_last": {"const": true}, "sole_clearing_cas": {"const": true},
        "terminal_source_wait_states": {"type": "array", "minItems": 4, "maxItems": 4},
        "wait_states": {"type": "array", "minItems": 8, "maxItems": 8},
        "zero_generation_forbidden": {"const": true}
      }
    },
    "scratch": {
      "type": "object", "additionalProperties": false,
      "required": [
        "alignment", "bytes", "census_scratch_offset", "group_receipts_offset",
        "hash_working_offset",
        "inventory_offset", "proof_offset", "raw_receipt_offset", "required_zero_tail_bytes",
        "required_zero_tail_offset", "sidecar_control_bytes", "sidecar_control_offset",
        "source_row_scratch_offset", "unmap_receipts_offset"
      ],
      "properties": {
        "alignment": {"const": 64}, "bytes": {"const": 16384},
        "census_scratch_offset": {"const": 10688},
        "group_receipts_offset": {"const": 5504}, "hash_working_offset": {"const": 10816},
        "inventory_offset": {"const": 0}, "proof_offset": {"const": 6272},
        "raw_receipt_offset": {"const": 6464}, "required_zero_tail_bytes": {"const": 2816},
        "required_zero_tail_offset": {"const": 13568}, "sidecar_control_bytes": {"const": 64},
        "sidecar_control_offset": {"const": 13504}, "source_row_scratch_offset": {"const": 6592},
        "unmap_receipts_offset": {"const": 4736}
      }
    },
    "sidecar": {
      "type": "object", "additionalProperties": false,
      "required": [
        "extent_bytes", "generation", "main_physical_id", "raw_munmap_owner_count",
        "single_use", "states", "unmap_retry"
      ],
      "properties": {
        "extent_bytes": {"const": 262144}, "generation": {"const": 1},
        "main_physical_id": {"const": 1}, "raw_munmap_owner_count": {"const": 1},
        "single_use": {"const": true}, "unmap_retry": {"const": false},
        "states": {
          "type": "array", "minItems": 6, "maxItems": 6,
          "prefixItems": [
            {"const": "EMPTY"}, {"const": "PREPARED"}, {"const": "SYSCALL_INFLIGHT"},
            {"const": "UNMAPPED"}, {"const": "RECEIPT_FINALIZED"},
            {"const": "CHARGE_RELEASED"}
          ],
          "items": false
        }
      }
    },
    "inventory": {
      "type": "object", "additionalProperties": false,
      "required": [
        "group_census_records", "group_entry_counts", "group_ranks",
        "total_census_records", "total_entries"
      ],
      "properties": {
        "group_ranks": {
          "type": "array", "minItems": 6, "maxItems": 6,
          "prefixItems": [
            {"const": 1}, {"const": 2}, {"const": 3},
            {"const": 4}, {"const": 5}, {"const": 6}
          ],
          "items": false
        },
        "group_entry_counts": {
          "type": "array", "minItems": 6, "maxItems": 6,
          "prefixItems": [
            {"const": 7}, {"const": 5}, {"const": 10},
            {"const": 6}, {"const": 6}, {"const": 3}
          ],
          "items": false
        },
        "group_census_records": {
          "type": "array", "minItems": 6, "maxItems": 6,
          "prefixItems": [
            {"const": 16385}, {"const": 143394}, {"const": 794624},
            {"const": 73857}, {"const": 41234}, {"const": 5120}
          ],
          "items": false
        },
        "total_census_records": {"const": 1074614}, "total_entries": {"const": 37}
      }
    },
    "resources": {
      "type": "object", "additionalProperties": false,
      "required": [
        "binary_payload_max", "census_bytes", "fixed_record_bytes", "group_receipts",
        "inventory_entries", "manifest_max", "proof_bytes", "raw_frozen_bytes",
        "raw_receipt_bytes", "runtime_receipts", "supplemental_bytes", "unmap_receipts"
      ],
      "properties": {
        "binary_payload_max": {"const": 275580992}, "census_bytes": {"const": 137550592},
        "fixed_record_bytes": {"const": 7232}, "group_receipts": {"const": 6},
        "inventory_entries": {"const": 37}, "manifest_max": {"const": 1048576},
        "proof_bytes": {"const": 192}, "raw_frozen_bytes": {"const": 136634368},
        "raw_receipt_bytes": {"const": 128}, "runtime_receipts": {"const": 5},
        "supplemental_bytes": {"const": 1388800}, "unmap_receipts": {"const": 6}
      }
    },
    "governor": {
      "type": "object", "additionalProperties": false,
      "required": [
        "actor_runtime_root_bytes", "committed_parent_bytes", "reserved_parent_bytes",
        "retained_mapping_count", "state_task_charge"
      ],
      "properties": {
        "actor_runtime_root_bytes": {"const": 2621440},
        "committed_parent_bytes": {"const": 3670016},
        "reserved_parent_bytes": {"const": 3670016},
        "retained_mapping_count": {"const": 1}, "state_task_charge": {"const": 1048576}
      }
    },
    "evidence": {
      "type": "object", "additionalProperties": false,
      "required": [
        "actual_handle_mask", "development_verdict", "promotion_verdict",
        "synthetic_boundary_mask"
      ],
      "properties": {
        "actual_handle_mask": {"const": 21},
        "development_verdict": {"const": "DEVELOPMENT_NONPROMOTABLE"},
        "promotion_verdict": {"const": false}, "synthetic_boundary_mask": {"const": 31}
      }
    },
    "digests": {
      "type": "object", "additionalProperties": false,
      "required": [
        "actor_runtime_integrated", "actor_shadow_layout", "group_contracts",
        "inventory_schema", "runtime_handle_receipt"
      ],
      "properties": {
        "actor_runtime_integrated": {
          "const": "b6c761cb61a5201f11af220e773386311123b77c2d05512e68e62a6535b85048"
        },
        "actor_shadow_layout": {
          "const": "89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8"
        },
        "inventory_schema": {
          "const": "61ea9f8bd140ec2d5f10ddda82f087f9b74f853338fcd38d1f390b1518fb5e30"
        },
        "runtime_handle_receipt": {
          "const": "54591d015f5b7ba943a5c1a2c04d2449280788978f6f954263eaade450c04c96"
        },
        "group_contracts": {
          "type": "array", "minItems": 6, "maxItems": 6,
          "prefixItems": [
            {"const": "d5b0dca3d8dbf32a4bb9514adf1fb0c8f1115f02eba964b2103ad349b4db5a66"},
            {"const": "0a8f824b968890c1940997f07e946b55d5dfe5d6fe4a7cf4e44cb927bee60c51"},
            {"const": "ef171655c76f3b48ba906cf541c6d622bf7b6ee18c2a1d4a41f8235e5c4e9227"},
            {"const": "8a1912413d9fce0891630563e9777f5439818bc8b681f190740f780743493361"},
            {"const": "a6c7b94180961bcdc1662f8f9c547084ec0a1bc5da6874de6f1f1aedfef89dce"},
            {"const": "c071fee43c2ad3d082c319495ef56fbb22222d54b557f3da78b01dbed09a9c84"}
          ],
          "items": false
        }
      }
    }
  }
}
`
