package physicalabi

import (
	"crypto/sha256"
	"encoding/hex"
)

const ActorLanguagePhysicalABISchemaV1 = "tetra.actor.language.physical-abi.v1"
const ActorLanguagePhysicalABITargetV1 = "linux-x64-sysv"
const ActorLanguagePhysicalABIDigestV1 = "e070852f92905ade5bfc98712c18fa64" +
	"1eec2ebafd4d55c34d3255726428eb24"

const ActorLanguagePhysicalABIPreimageV1 = `schema=tetra.actor.language.physical-abi.v1
target=linux-x64-sysv
endian=little
source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
scalar_physical_sha256=8211f85401d37de51375a81e1bfcd9b936f566b25660af352f804f1e8e234521
actor_ref|size=16|align=8|actor_slot_u32_at0|route_index_u32_at4|generation_u64_at8
actor_entry|size=8|align=8|entry_id_u32_at0|reserved_zero_u32_at4
task_scope_ref|size=16|align=8|row_plus_one_u32_at0|reserved_zero_u32_at4|generation_u64_at8
task_handle|size=16|align=8|task_slot_u32_at0|route_zero_u32_at4|generation_u64_at8
task_entry|size=8|align=8|entry_id_u32_at0|reserved_zero_u32_at4
instant|size=8|align=8|monotonic_nanoseconds_u64_at0
actor_spawn_result_header|size=40|align=8
actor_spawn_result_header|0|status|u32|4|flags|u32|8|detail|i32
actor_spawn_result_header|12|returned_offset|u32|16|actor_ref|bytes16
actor_spawn_result_header|32|total_bytes|u32|36|reserved_zero|u32
receive_result_header|size=24|align=8
receive_result_header|0|status|u32|4|flags|u32|8|detail|i32
receive_result_header|12|message_offset|u32|16|total_bytes|u32|20|reserved_zero|u32
send_result_header|size=24|align=8
send_result_header|0|status|u32|4|flags|u32|8|detail|i32
send_result_header|12|returned_offset|u32|16|total_bytes|u32|20|reserved_zero|u32
task_scope_open_header|size=32|align=8
task_scope_open_header|0|status|u32|4|flags|u32|8|scope_ref|bytes16
task_scope_open_header|24|reserved_zero|bytes8
task_spawn_result_header|size=40|align=8
task_spawn_result_header|0|status|u32|4|flags|u32|8|detail|i32
task_spawn_result_header|12|returned_offset|u32|16|task_handle|bytes16
task_spawn_result_header|32|total_bytes|u32|36|reserved_zero|u32
task_result_header|size=32|align=8
task_result_header|0|terminal|u32|4|flags|u32|8|value|i32
task_result_header|12|cancel_cause|u32|16|error_offset|u32|20|total_bytes|u32
task_result_header|24|reserved_zero|bytes8
task_acquire_result_header|size=48|align=8
task_acquire_result_header|0|outcome|u32|4|flags|u32|8|detail|i32
task_acquire_result_header|12|transfer_failure|u32|16|task_handle|bytes16
task_acquire_result_header|32|result_offset|u32|36|total_bytes|u32
task_acquire_result_header|40|reserved_zero|bytes8
task_scope_state_header|size=16|align=8
task_scope_state_header|0|outcome|u32|4|cancel_cause|u32|8|reserved_zero|bytes8
ActorSpawnStatusV1|SPAWNED=0|ACTOR_LIMIT=1|STATE_TOO_LARGE=2|INVALID=3
ActorSpawnStatusV1|RESOURCE_EXHAUSTED=4|RUNTIME_ERROR=5
ReceiveStatusV1|RECEIVED=0|CANCELED=1|SHUTDOWN=2|TIMED_OUT=3
SendStatusV1|SENT=0|MAILBOX_FULL=1|MESSAGE_TOO_LARGE=2|TARGET_EXITED=3
SendStatusV1|INVALID=4|STALE=5|PROTOCOL_MISMATCH=6|RESOURCE_EXHAUSTED=7
SendStatusV1|DELIVERY_INDETERMINATE=8|RUNTIME_ERROR=9|CANCELED=10|SHUTDOWN=11
TaskScopeOpenStatusV1|OPENED=0|OWNER_SCOPE_LIMIT=1|SCOPE_CLOSED=2
TaskScopeOpenStatusV1|TREE_DESCENDANT_LIMIT=3|DEPTH_LIMIT=4|DEADLINE_ELAPSED=5
TaskSpawnStatusV1|SPAWNED=0|TASK_LIMIT=1|PAYLOAD_TOO_LARGE=2|RESULT_TOO_LARGE=3
TaskSpawnStatusV1|SCOPE_CLOSED=4|SCOPE_CHILD_LIMIT=5|SCOPE_TREE_LIMIT=6
TaskSpawnStatusV1|SCOPE_DEPTH_LIMIT=7|RESOURCE_EXHAUSTED=8|RUNTIME_ERROR=9
TaskTerminalV1|SUCCESS=0|ERROR=1|CANCELED=2
TaskCancelCauseV1|REQUESTED=1|DEADLINE=2|HANDLE_DROPPED=3|PARENT_UNWIND=4
TaskCancelCauseV1|PARENT_CANCELED=5|PARENT_EXIT=6|RUNTIME_SHUTDOWN=7
TaskTransferFailureV1|DESTINATION_BUDGET=1|DESTINATION_BUSY=2
TaskAcquireOutcomeV1|COMPLETED=0|PENDING=1|TIMED_OUT=2|TRANSFER_BLOCKED=3|WAIT_RESOURCE_EXHAUSTED=4
TaskScopeStateOutcomeV1|ACTIVE_OR_DRAINED=0|CANCELED_OR_ALREADY_REQUESTED=1
TaskScopeStateOutcomeV1|ALREADY_DRAINED=2
RawCallStatusV1|OK=0|ABI_MISMATCH=1|CORRUPT=2|RESULT_TOO_SMALL=3|INTERNAL=4
flags|actor_spawn_HAS_ACTOR=1_HAS_RETURNED=2|receive_HAS_MESSAGE=1
flags|send_HAS_RETURNED=1|task_spawn_HAS_TASK=1_HAS_RETURNED=2
flags|task_result_HAS_ERROR=1
flags|task_acquire_HAS_TASK=1_HAS_RESULT=2_HAS_TRANSFER_FAILURE=4
lowering|TaskResult_success|terminal0_flags0_value_Int_cause0_error_absent
lowering|TaskResult_error|terminal1_flags1_value_Int_cause0_error_present
lowering|TaskResult_canceled|terminal2_flags0_value0_cause1_to_7_error_absent
lowering|TaskAcquire_completed|outcome0_flags2_task_zero_result_present
lowering|TaskAcquire_pending|outcome1_flags1_same_Task_result_absent
lowering|TaskAcquire_timed_out|outcome2_flags1_same_Task_result_absent
lowering|TaskAcquire_transfer_blocked|outcome3_flags5_same_Task_failure1_or2_result_absent
` + "lowering|TaskAcquire_wait_resource_exhausted|" +
	"outcome4_flags1_detail0_transfer_failure0_same_Task_result_absent\n" +
	`task_acquire_allowed|task_join=COMPLETED_or_TRANSFER_BLOCKED|task_cancel=same
task_acquire_allowed|task_join_until=COMPLETED_TIMED_OUT_TRANSFER_BLOCKED_WAIT_RESOURCE_EXHAUSTED
task_acquire_allowed|task_poll=COMPLETED_PENDING_TRANSFER_BLOCKED
transfer_map|BUDGET_EXCEEDED=failure1_detail_logical_bytes
transfer_map|BUSY=failure2_detail_zero
transfer_map|RESOURCE_EXHAUSTED_or_other_non_OK=RawCallStatus_CORRUPT
layout_rule|present_offset=align_up_header_max8_descriptor|checked_total
layout_rule|absent_offset_and_handle_zero|unlisted_status_flags_CORRUPT
limit|slot_count=4096|scope_rows_per_owner=32|task_payload=8388608
limit|task_result=8388608|message=65536|sendable_depth=32|sendable_items=4096
`

type ActorLanguagePhysicalABIContract struct {
	Schema   string
	Target   string
	Preimage string
	Digest   string
}

func ActorLanguagePhysicalABIContractV1() ActorLanguagePhysicalABIContract {
	sum := sha256.Sum256([]byte(ActorLanguagePhysicalABIPreimageV1))
	digest := hex.EncodeToString(sum[:])
	if digest != ActorLanguagePhysicalABIDigestV1 {
		panic("physical ABI: Actor language v1 preimage digest mismatch")
	}
	return ActorLanguagePhysicalABIContract{
		Schema:   ActorLanguagePhysicalABISchemaV1,
		Target:   ActorLanguagePhysicalABITargetV1,
		Preimage: ActorLanguagePhysicalABIPreimageV1,
		Digest:   digest,
	}
}
