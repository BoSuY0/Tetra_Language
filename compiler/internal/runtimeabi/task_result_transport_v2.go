package runtimeabi

import "fmt"

// Owned task-result transport v2 (linux-x64 --memory-runtime-v2, owner-memory
// runtime only). The contract note is
// docs/architecture/task_owned_result_successor_v2.md; the spec lines are
// docs/architecture/actor_runtime_v1.md:429-470. The legacy 32-bit
// __tetra_task_result_begin/slot/get symbols are unchanged.
const (
	TaskResultBeginV2Symbol     = "__tetra_task_result_begin_v2"
	TaskResultEntryV2Symbol     = "__tetra_task_result_entry_v2"
	TaskResultPublishV2Symbol   = "__tetra_task_result_publish_v2"
	TaskResultJoinV2Symbol      = "__tetra_task_result_join_v2"
	TaskResultDropV2Symbol      = "__tetra_task_result_drop_v2"
	TaskSpawnOwnerSizedV2Symbol = "__tetra_task_spawn_owner_sized_v2"
)

// The transport lives in the Task's preallocated result envelope (the
// MemoryRawAllocationV1 at owned-region offset 88): a fixed header, then
// entry_count transfer entries, then the result value bytes.
const (
	TaskResultTransportV2HeaderBytes = 64
	TaskResultTransportV2EntryBytes  = 48
	TaskResultTransportV2MaxEntries  = TaskResultTransferMaxEntriesV1
	TaskResultTransportV2MaxBytes    = TaskResultTransferMaxBytesV1

	// Header fields.
	TaskResultTransportV2StateOffset      = 0  // u32: 0 absent, 1 OPEN, 2 PUBLISHED
	TaskResultTransportV2CountOffset      = 4  // u32 entry_count
	TaskResultTransportV2NextOffset       = 8  // u32 next entry index
	TaskResultTransportV2ReservedOffset   = 12 // u32 zero
	TaskResultTransportV2ResultOffset     = 16 // u64 result_bytes
	TaskResultTransportV2LogicalOffset    = 24 // u64 sum of entry logical bytes
	TaskResultTransportV2GenerationOffset = 32 // u64 Task generation
	TaskResultTransportV2SpanOffset       = 40 // u64 result span offset
	// Bytes 48..63 of the header are zero.

	// Entry fields (TaskResultTransferEntryV1 with 64-bit fields).
	TaskResultTransportV2EntryTokenOffset     = 0
	TaskResultTransportV2EntryPointerOffset   = 8
	TaskResultTransportV2EntryDomainOffset    = 16
	TaskResultTransportV2EntryAuthorityOffset = 24
	TaskResultTransportV2EntryLogicalOffset   = 32
	TaskResultTransportV2EntryFlagsOffset     = 40 // bit0 interior, bit1 envelope

	TaskResultTransportV2StateOpen      = 1
	TaskResultTransportV2StatePublished = 2
)

// TaskResultTransportV2SpanOffsetFor returns the result span offset inside the
// result envelope for entry_count entries.
func TaskResultTransportV2SpanOffsetFor(entryCount uint64) uint64 {
	return TaskResultTransportV2HeaderBytes + entryCount*TaskResultTransportV2EntryBytes
}

// TaskResultEnvelopeBytesV2 bounds the complete private result envelope before
// activation changes any owner state. It grants no source or runtime admission.
func TaskResultEnvelopeBytesV2(entryCount, resultBytes uint64) (uint32, error) {
	if entryCount > TaskResultTransportV2MaxEntries {
		return 0, fmt.Errorf("task result v2: transfer plan exceeds 256 entries")
	}
	if resultBytes > TaskResultTransportV2MaxBytes {
		return 0, fmt.Errorf("task result v2: result exceeds 8388608 bytes")
	}
	return uint32(TaskResultTransportV2SpanOffsetFor(entryCount) + resultBytes), nil
}
