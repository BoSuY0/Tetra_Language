package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

const (
	MemrtRemoteRouteCountV1      = 16_384
	MemrtRemoteRouteBytesV1      = 64
	MemrtRemoteRouteTableBytesV1 = MemrtRemoteRouteCountV1 * MemrtRemoteRouteBytesV1

	MemrtRemoteShardBytesV1      = 1_024
	MemrtRemoteShardTableBytesV1 = MemrtRemoteRouteCountV1 * MemrtRemoteShardBytesV1
	MemrtRemoteArenaBytesV1      = MemrtRemoteRouteTableBytesV1 + MemrtRemoteShardTableBytesV1

	MemrtRemoteLaneCountV1 = 9
	MemrtRemoteLaneBytesV1 = 64
)

const (
	memrtRemoteRouteStateMaskV1      uint64 = 0x0000_0000_0000_0003
	memrtRemoteRoutePublisherMaskV1  uint64 = 0x0000_0000_0000_01fc
	memrtRemoteRouteReservedMaskV1   uint64 = 0x0000_0000_ffff_fe00
	memrtRemoteRouteGenerationMaskV1 uint64 = 0xffff_ffff_0000_0000

	memrtRemoteRoutePublisherShiftV1  = 2
	memrtRemoteRouteGenerationShiftV1 = 32
)

type MemrtRemoteRouteStateV1 uint8

const (
	MemrtRemoteRouteEmptyV1 MemrtRemoteRouteStateV1 = iota
	MemrtRemoteRouteOpenV1
	MemrtRemoteRouteClosingV1
	MemrtRemoteRouteRevokedV1
)

type MemrtRemoteLaneClassV1 uint8

const (
	MemrtRemoteLaneEmptyV1 MemrtRemoteLaneClassV1 = iota
	MemrtRemoteLaneGapV1
	MemrtRemoteLaneReclaimableV1
)

func EncodeMemrtRemoteRouteWordV1(
	state MemrtRemoteRouteStateV1,
	publishers uint32,
	generation uint32,
) (uint64, bool) {
	if state > MemrtRemoteRouteRevokedV1 || publishers > 63 || generation == 0 {
		return 0, false
	}
	return uint64(state) |
		uint64(publishers)<<memrtRemoteRoutePublisherShiftV1 |
		uint64(generation)<<memrtRemoteRouteGenerationShiftV1, true
}

func DecodeMemrtRemoteRouteWordV1(
	word uint64,
) (MemrtRemoteRouteStateV1, uint32, uint32, bool) {
	if word&memrtRemoteRouteReservedMaskV1 != 0 {
		return 0, 0, 0, false
	}
	state := MemrtRemoteRouteStateV1(word & memrtRemoteRouteStateMaskV1)
	publishers := uint32(
		(word & memrtRemoteRoutePublisherMaskV1) >> memrtRemoteRoutePublisherShiftV1,
	)
	generation := uint32(
		(word & memrtRemoteRouteGenerationMaskV1) >> memrtRemoteRouteGenerationShiftV1,
	)
	if state > MemrtRemoteRouteRevokedV1 || publishers > 63 || generation == 0 {
		return 0, 0, 0, false
	}
	return state, publishers, generation, true
}

// AcquireMemrtRemotePublisherLeaseV1 models the one permitted full-word route
// transition. The caller must first own a zero local publisher slot and must
// not be the route owner.
func AcquireMemrtRemotePublisherLeaseV1(
	word uint64,
	producerPhysicalID uint64,
	ownerPhysicalID uint64,
	producerSlotZero bool,
) (uint64, MemoryRuntimeV2StatusCode) {
	if producerPhysicalID == 0 || ownerPhysicalID == 0 ||
		producerPhysicalID == ownerPhysicalID {
		return word, MemoryRuntimeV2StatusInvalidArgument
	}
	if !producerSlotZero {
		return word, MemoryRuntimeV2StatusBusy
	}
	state, publishers, generation, ok := DecodeMemrtRemoteRouteWordV1(word)
	if !ok {
		return word, MemoryRuntimeV2StatusInvalidArgument
	}
	if state != MemrtRemoteRouteOpenV1 {
		return word, MemoryRuntimeV2StatusStaleHandle
	}
	if publishers == 63 {
		return word, MemoryRuntimeV2StatusBusy
	}
	after, _ := EncodeMemrtRemoteRouteWordV1(state, publishers+1, generation)
	return after, MemoryRuntimeV2StatusOK
}

func ReleaseMemrtRemotePublisherLeaseV1(
	word uint64,
) (uint64, MemoryRuntimeV2StatusCode) {
	state, publishers, generation, ok := DecodeMemrtRemoteRouteWordV1(word)
	if !ok || state != MemrtRemoteRouteOpenV1 || publishers == 0 {
		return word, MemoryRuntimeV2StatusInvalidArgument
	}
	after, _ := EncodeMemrtRemoteRouteWordV1(state, publishers-1, generation)
	return after, MemoryRuntimeV2StatusOK
}

func CloseMemrtRemoteRouteV1(
	word uint64,
) (uint64, MemoryRuntimeV2StatusCode) {
	state, publishers, generation, ok := DecodeMemrtRemoteRouteWordV1(word)
	if !ok {
		return word, MemoryRuntimeV2StatusInvalidArgument
	}
	if state != MemrtRemoteRouteOpenV1 {
		return word, MemoryRuntimeV2StatusStaleHandle
	}
	if publishers != 0 {
		return word, MemoryRuntimeV2StatusBusy
	}
	after, _ := EncodeMemrtRemoteRouteWordV1(MemrtRemoteRouteClosingV1, 0, generation)
	return after, MemoryRuntimeV2StatusOK
}

func ClassifyMemrtRemoteLaneV1(
	head uint64,
	tail uint64,
	permanentStub uint64,
	headNext uint64,
	count uint64,
	logicalBytes uint64,
) (MemrtRemoteLaneClassV1, bool) {
	if head == 0 || tail == 0 || permanentStub == 0 {
		return 0, false
	}
	if head == permanentStub && tail == permanentStub && headNext == 0 {
		if count != 0 || logicalBytes != 0 {
			return 0, false
		}
		return MemrtRemoteLaneEmptyV1, true
	}
	if headNext == 0 && head != tail {
		return MemrtRemoteLaneGapV1, true
	}
	if headNext != 0 || head == tail && head != permanentStub {
		if count == 0 || logicalBytes == 0 {
			return 0, false
		}
		return MemrtRemoteLaneReclaimableV1, true
	}
	return 0, false
}

func MemrtRemoteRouteLayoutProjectionV1() []byte {
	return append([]byte(nil), memrtRemoteRouteLayoutProjectionV1...)
}

func MemoryRuntimeRemoteRouteLayoutDigestV1() [32]byte {
	return sha256.Sum256(memrtRemoteRouteLayoutProjectionV1)
}

func ValidateMemrtRemoteRouteLayoutProjectionV1(projection []byte) error {
	if !bytes.Equal(projection, memrtRemoteRouteLayoutProjectionV1) {
		return fmt.Errorf("memrt remote-route layout projection is not canonical")
	}
	digest := sha256.Sum256(projection)
	if hex.EncodeToString(digest[:]) != MemoryRuntimeRemoteRouteLayoutDigestV1Hex {
		return fmt.Errorf("memrt remote-route layout projection digest is invalid")
	}
	return nil
}

var memrtRemoteRouteLayoutProjectionV1 = []byte("schema=tetra.memrt.remote-route-layout.v1\n" +
	"target=linux-x64\n" +
	"endian=little\n" +
	"arena_bytes=17825792\n" +
	"route_count=16384\n" +
	"MemrtRemoteRouteV1|size=64|align=64\n" +
	"route|0|route_word|atomic_u64\n" +
	"route|8|owner_tls_base|u64\n" +
	"route|16|physical_id|u64\n" +
	"route|24|remote_shard_ptr|u64\n" +
	"route|32|owner_live_count|atomic_u64\n" +
	"route|40|owner_live_logical_bytes|atomic_u64\n" +
	"route|48|remote_count|atomic_u64\n" +
	"route|56|remote_logical_bytes|atomic_u64\n" +
	"route_word|state|bits=0..1|EMPTY=0|OPEN=1|CLOSING=2|REVOKED=3\n" +
	"route_word|publisher_count|bits=2..8|valid=0..63|64..127_corrupt\n" +
	"route_word|reserved_zero|bits=9..31\n" +
	"route_word|generation|bits=32..63|nonzero_nonwrapping\n" +
	"route_word|publisher_acquire|producer_physical_id_not_owner|" +
	"producer_slot_zero|" +
	"full_word_CAS_OPEN_generation_p_to_OPEN_same_generation_p_plus_1_only|" +
	"p_less_than_63\n" +
	"route_word|publisher_release|" +
	"full_word_CAS_OPEN_generation_p_to_OPEN_same_generation_p_minus_1_only|" +
	"p_1_to_63\n" +
	"route_word|close|full_word_CAS_OPEN_generation_0_to_CLOSING_generation_0_only\n" +
	"publisher_precommit|local_slot_CAS_zero_to_exact_route_before_lease|" +
	"lease_failure_release_clear_exact_route_to_zero\n" +
	"publisher_precommit|post_lease_revalidate_failure_release_lease_then_clear_local_slot|" +
	"allocation_remains_LIVE\n" +
	"publisher_credit_order|root_count_then_root_bytes_then_route_count_then_route_bytes\n" +
	"publisher_credit_rollback|" +
	"reverse_exact_acquired_prefix_route_bytes_then_route_count_then_" +
	"root_bytes_then_root_count\n" +
	"publisher_credit_failure|" +
	"reverse_prefix_then_release_lease_then_clear_local_slot|" +
	"bound_or_overflow_fatal70\n" +
	"publisher_ownership_CAS_loss|" +
	"reverse_all_four_credits_then_release_lease_then_clear_local_slot_then_fatal70\n" +
	"publisher_post_commit|" +
	"after_LIVE_to_DROPPING_REMOTE_LEASED_no_rollback_or_recoverable_return|" +
	"finish_or_fatal70\n" +
	"publisher_slot_clear|full_word_CAS_exact_route_to_zero_only|mismatch_fatal70\n" +
	"route_handle|generation:u32<<32|slot_plus_one:u32\n" +
	"MemrtRemoteShardV1|size=1024|align=64\n" +
	"shard|0|route_handle|u64\n" +
	"shard|8|physical_id|u64\n" +
	"shard|16|route_layout_digest|u8[32]\n" +
	"shard|48|drain_cursor|u32|next_lane_0_to_8|initial=0|owner_written\n" +
	"shard|52|reserved_zero0|u32\n" +
	"shard|56|drain_epoch|u64|initial=0|increment_after_each_successful_reclamation|nonwrapping\n" +
	"shard|64|lanes|MemrtRemoteLaneV1[9]\n" +
	"shard|640|span_cache_counts|u32[45]\n" +
	"shard|820|padding_zero|u8[4]\n" +
	"shard|824|span_cache_bytes|u64\n" +
	"shard|832|large_cache_count|u64\n" +
	"shard|840|large_cache_bytes|u64\n" +
	"shard|848|reserved_zero1|u8[176]\n" +
	"MemrtRemoteLaneV1|size=64|align=64\n" +
	"lane|0|head|atomic_u64\n" +
	"lane|8|tail|atomic_u64\n" +
	"lane|16|count|atomic_u64\n" +
	"lane|24|logical_bytes|atomic_u64\n" +
	"lane|32|stub_next|atomic_u64\n" +
	"lane|40|stub_reserved_zero|u8[24]\n" +
	"drain_validation|drain_cursor_0_to_8|reserved_zero0_zero|otherwise_fatal_before_lane_access\n" +
	"drain_classification|EMPTY=head_equals_tail_equals_permanent_stub_and_head_next_null\n" +
	"drain_classification|GAP=head_next_null_and_head_not_equal_tail\n" +
	"drain_classification|RECLAIMABLE=" +
	"head_next_nonzero_or_head_equals_tail_and_head_not_equal_permanent_stub\n" +
	"enqueue_order|after_LIVE_to_DROPPING_REMOTE_LEASED_initialize_node_then_acq_rel_tail_exchange\n" +
	"enqueue_order|" +
	"checked_nonfailing_lane_count_fetch_add_then_lane_logical_bytes_fetch_add_then_" +
	"release_predecessor_next\n" +
	"enqueue_visibility|nonnull_successor_implies_lane_count_positive_and_lane_bytes_cover_node\n" +
	"enqueue_gap|" +
	"after_tail_exchange_before_link_may_have_pre_counter_partial_counter_or_" +
	"complete_counter_state\n" +
	"lane_counter|data_nodes_only|permanent_stub_never_counted\n" +
	"lane_empty|EMPTY_requires_count_zero_and_logical_bytes_zero|otherwise_fatal\n" +
	"lane_reclaim|" +
	"before_payload_require_RECLAIMABLE_count_positive_bytes_at_least_" +
	"node_logical_bytes\n" +
	"lane_reclaim|" +
	"after_reclaim_decrement_lane_bytes_count_then_route_pending_bytes_count_then_" +
	"root_pending_bytes_count\n" +
	"lane_reclaim|" +
	"then_route_owner_live_bytes_count_and_root_live_bytes_count_then_" +
	"increment_drain_epoch\n" +
	"drain_policy|persistent_round_robin_9_lanes|one_reclamation_max_per_lane_per_round\n" +
	"drain_cursor|" +
	"classify_current_then_advance_modulo_9_after_every_inspection_including_" +
	"EMPTY_GAP_RECLAIMABLE\n" +
	"drain_gap|skip_without_wait_and_continue_other_lanes\n" +
	"drain_round|at_most_9_classifications|productive_iff_at_least_one_reclamation\n" +
	"drain_cap|max_items_1_to_64_per_call|stop_reclamation_at_exact_cap\n" +
	"drain_final_sweep|zero_reclamation_round_is_final|" +
	"after_cap_exactly_9_nonreclaiming_classifications\n" +
	"drain_bound|classifications_at_most_9_times_max_items_plus_9|max_585\n" +
	"drain_epoch|returned_drained_equals_end_minus_start|" +
	"increment_after_complete_state_and_counter_reclamation|" +
	"would_wrap_fatal\n" +
	"drain_more|" +
	"one_if_final_sweep_observes_RECLAIMABLE_or_GAP_or_route_remote_counters_" +
	"nonzero_or_park_epoch_changed\n" +
	"drain_complete|" +
	"more_zero_only_if_final_sweep_all_9_EMPTY_and_route_remote_count_zero_and_" +
	"remote_logical_bytes_zero_and_park_epoch_unchanged\n" +
	"allocation_metadata|56|owner_route_handle|u64\n" +
	"span_cache_lane|block_size|lane=((block_size/16)-1)&7\n" +
	"direct_large_cache_lane|lane=8\n")
