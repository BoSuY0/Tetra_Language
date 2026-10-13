package runtimeabi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// These entries are private to the unselected Actor/Task trusted-provider
// successor. They do not extend the frozen Memory full-provider V3 symbol set.
const (
	MemoryActorChildRootSlotV1Symbol        = "__rtm_memrt_data_00000000"
	MemoryActorChildCreateV1Symbol          = "__rtm_actor_child_create_v1"
	MemoryActorChildMarkInitializedV1Symbol = "__rtm_actor_child_mark_initialized_v1"
	MemoryActorChildrenCommitV1Symbol       = "__rtm_actor_children_commit_exposure_v1"
	MemoryActorChildAbortV1Symbol           = "__rtm_actor_child_abort_unpublished_v1"
	MemoryActorChildPrepareV1Symbol         = "__rtm_actor_child_prepare_v1"
	MemoryActorChildUnmapOnceV1Symbol       = "__rtm_actor_child_unmap_once_v1"
	MemoryActorChildReleaseChargeV1Symbol   = "__rtm_actor_child_release_charge_v1"
)

type MemoryActorChildKindV1 uint32

const (
	MemoryActorChildSidecarV1 MemoryActorChildKindV1 = iota + 1
	MemoryActorChildStructuredV1
	MemoryActorChildRelationsV1
	MemoryActorChildSystemEventV1
	MemoryActorChildKernelScopeV1
	MemoryActorChildDeadlineV1
	MemoryActorChildCountV1 = 6
)

// The header and rows reside in one private, 64-aligned provider Data window.
// A row becomes Actor-visible only when the one global exposure latch commits.
const (
	MemoryActorChildHeaderBytesV1 = 128
	MemoryActorChildRowBytesV1    = 192
	MemoryActorChildLedgerBytesV1 = MemoryActorChildHeaderBytesV1 +
		MemoryActorChildCountV1*MemoryActorChildRowBytesV1
	MemoryActorChildRequiredMaskV1 = (1 << MemoryActorChildCountV1) - 1
	MemoryActorChildOutBytesV1     = 64
	MemoryActorChildTupleBytesV1   = 64
	MemoryActorChildReceiptBytesV1 = 128
)

const (
	MemoryActorChildHeaderStateOffsetV1         = 0
	MemoryActorChildHeaderDomainOffsetV1        = 8
	MemoryActorChildHeaderAuthorityOffsetV1     = 16
	MemoryActorChildHeaderOwnerGenerationV1     = 24
	MemoryActorChildHeaderNextGenerationV1      = 32
	MemoryActorChildHeaderCreatedMaskOffsetV1   = 40
	MemoryActorChildHeaderInitializedMaskV1     = 48
	MemoryActorChildHeaderAbortedMaskOffsetV1   = 56
	MemoryActorChildHeaderChargedBytesOffsetV1  = 64
	MemoryActorChildHeaderChargedBlocksOffsetV1 = 72
	MemoryActorChildHeaderRootGenerationV1      = 80
)

const (
	MemoryActorChildRowStateOffsetV1         = 0
	MemoryActorChildRowDomainOffsetV1        = 8
	MemoryActorChildRowAuthorityOffsetV1     = 16
	MemoryActorChildRowOwnerGenerationV1     = 24
	MemoryActorChildRowMappingGenerationV1   = 32
	MemoryActorChildRowBaseOffsetV1          = 40
	MemoryActorChildRowExtentOffsetV1        = 48
	MemoryActorChildRowTokenOffsetV1         = 56
	MemoryActorChildRowKindOffsetV1          = 64
	MemoryActorChildRowRankOffsetV1          = 68
	MemoryActorChildRowEntryKindOffsetV1     = 72
	MemoryActorChildRowLayoutDigestOffsetV1  = 80
	MemoryActorChildRowContentDigestOffsetV1 = 112
	MemoryActorChildRowLifecycleGenerationV1 = 144
	MemoryActorChildRowReceiptDigestOffsetV1 = 152
)

const (
	MemoryActorChildOutBaseOffsetV1        = 0
	MemoryActorChildOutExtentOffsetV1      = 8
	MemoryActorChildOutMappingGenerationV1 = 16
	MemoryActorChildOutTokenOffsetV1       = 24
	MemoryActorChildOutDomainOffsetV1      = 32
	MemoryActorChildOutAuthorityOffsetV1   = 40
	MemoryActorChildOutKindOffsetV1        = 48
	MemoryActorChildOutRankOffsetV1        = 52
	MemoryActorChildOutEntryKindOffsetV1   = 56
	MemoryActorChildOutReservedOffsetV1    = 60
)

type MemoryActorChildLedgerStateV1 uint64

const (
	MemoryActorChildLedgerEmptyV1 MemoryActorChildLedgerStateV1 = iota
	MemoryActorChildLedgerOpenV1
	MemoryActorChildLedgerAbortingV1
	MemoryActorChildLedgerAbortedV1
	MemoryActorChildLedgerCommittedV1
)

type MemoryActorChildRowStateV1 uint64

const (
	MemoryActorChildRowEmptyV1 MemoryActorChildRowStateV1 = iota
	MemoryActorChildRowConstructingV1
	MemoryActorChildRowInitializedV1
	MemoryActorChildRowAbortInflightV1
	MemoryActorChildRowAbortedV1
	MemoryActorChildRowPreparingV1
	MemoryActorChildRowPreparedV1
	MemoryActorChildRowSyscallInflightV1
	MemoryActorChildRowUnmappedChargedV1
	MemoryActorChildRowChargeReleasedV1
)

type MemoryActorChildDescriptorV1 struct {
	Kind         MemoryActorChildKindV1
	GroupRank    uint32
	EntryKind    uint32
	Extent       uint64
	LayoutDigest [32]byte
}

// These mapping layouts and extents are fixed by the six checked terminal
// group contracts in actor_runtime_integrated_v1.md sections 7.1-7.5.
var memoryActorChildDescriptorsV1 = [MemoryActorChildCountV1]MemoryActorChildDescriptorV1{
	{
		MemoryActorChildSidecarV1,
		1,
		2,
		262_144,
		memoryActorChildDigestV1("89ca6d4fb28f06094bbe4d51ae0c21eed412d39953e4368e719189de1cbffba8"),
	},
	{
		MemoryActorChildStructuredV1,
		2,
		1,
		46_153_728,
		memoryActorChildDigestV1("bbe8a09823bb2b0d4588099fd72329bf375210347451774498629809eeace462"),
	},
	{
		MemoryActorChildRelationsV1,
		3,
		1,
		67_108_864,
		memoryActorChildDigestV1("f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee"),
	},
	{
		MemoryActorChildSystemEventV1,
		3,
		2,
		16_777_216,
		memoryActorChildDigestV1("f6cf13a0bfaa446e13209be0f9312269723dd025b1cf4cc77a17e9a20bcf16ee"),
	},
	{
		MemoryActorChildKernelScopeV1,
		5,
		1,
		2_113_536,
		memoryActorChildDigestV1("377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af"),
	},
	{
		MemoryActorChildDeadlineV1,
		5,
		2,
		548_864,
		memoryActorChildDigestV1("377b5544bbb6d24e6ff783af57a438a0f72bd1795239c4cffea7d0d2bb5f03af"),
	},
}

func memoryActorChildDigestV1(value string) [32]byte {
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("invalid closed Actor child mapping digest")
	}
	var digest [32]byte
	copy(digest[:], raw)
	return digest
}

func MemoryActorChildDescriptorForKindV1(
	kind MemoryActorChildKindV1,
) (MemoryActorChildDescriptorV1, bool) {
	if kind < 1 || kind > MemoryActorChildCountV1 {
		return MemoryActorChildDescriptorV1{}, false
	}
	return memoryActorChildDescriptorsV1[kind-1], true
}

type MemoryActorChildPrivateSymbolV1 struct {
	Name        string
	ParamSlots  int
	ReturnSlots int
	Digest      [32]byte
}

func MemoryActorChildPrivateSymbolsV1() []MemoryActorChildPrivateSymbolV1 {
	rows := []MemoryActorChildPrivateSymbolV1{
		{Name: MemoryActorChildCreateV1Symbol, ParamSlots: 5, ReturnSlots: 1},
		{Name: MemoryActorChildMarkInitializedV1Symbol, ParamSlots: 1, ReturnSlots: 1},
		{Name: MemoryActorChildrenCommitV1Symbol, ParamSlots: 3, ReturnSlots: 1},
		{Name: MemoryActorChildAbortV1Symbol, ParamSlots: 1, ReturnSlots: 1},
		{Name: MemoryActorChildPrepareV1Symbol, ParamSlots: 4, ReturnSlots: 1},
		{Name: MemoryActorChildUnmapOnceV1Symbol, ParamSlots: 1, ReturnSlots: 1},
		{Name: MemoryActorChildReleaseChargeV1Symbol, ParamSlots: 3, ReturnSlots: 1},
	}
	for index := range rows {
		rows[index].Digest = sha256.Sum256([]byte(fmt.Sprintf(
			"tetra.memrt.actor-child-private.v1\nname=%s\nparams=%d\nreturns=%d\n",
			rows[index].Name, rows[index].ParamSlots, rows[index].ReturnSlots,
		)))
	}
	return rows
}
