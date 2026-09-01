package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
)

const TaskResultHeaderPhysicalABISchemaV1 = "tetra.actor.task-result-header.physical-abi.v1"
const TaskResultHeaderPhysicalABIDigestV1 = "591668f1d210e217c10f75cf769453a8" +
	"b49746b8eceb10d17fc1d10831dcd4aa"

const (
	TaskHandleSizeV1               = 16
	TaskResultHeaderSizeV1         = 32
	TaskAcquireResultHeaderSizeV1  = 48
	TaskResultHeaderAlignmentV1    = 8
	TaskSlotCountV1                = 4096
	TaskResultTransferMaxEntriesV1 = 256
	TaskResultTransferMaxBytesV1   = 8 * 1024 * 1024
)

const TaskResultHeaderPhysicalABIPreimageV1 = `schema=tetra.actor.task-result-header.physical-abi.v1
target=linux-x64-sysv
endian=little
source_api_sha256=0fd516062ea487887cfbf2e5482d90b27158c43478272b373cc4b391edb09bb9
actor_language_physical_sha256=a536a7feab89dfe02984051ad76ac15e546a69f6b219b919dc57c15bede5a211
task_handle|size=16|align=8|task_slot_u32_at0|route_zero_u32_at4|generation_u64_at8
task_result_header|size=32|align=8
task_result_header|0|terminal|u32|4|flags|u32|8|value|i32
task_result_header|12|cancel_cause|u32|16|error_offset|u32|20|total_bytes|u32
task_result_header|24|reserved_zero|bytes8
task_acquire_result_header|size=48|align=8
task_acquire_result_header|0|outcome|u32|4|flags|u32|8|detail|i32
task_acquire_result_header|12|transfer_failure|u32|16|task_handle|bytes16
task_acquire_result_header|32|result_offset|u32|36|total_bytes|u32
task_acquire_result_header|40|reserved_zero|bytes8
TaskTerminalV1|SUCCESS=0|ERROR=1|CANCELED=2
TaskCancelCauseV1|REQUESTED=1|DEADLINE=2|HANDLE_DROPPED=3|PARENT_UNWIND=4
TaskCancelCauseV1|PARENT_CANCELED=5|PARENT_EXIT=6|RUNTIME_SHUTDOWN=7
TaskTransferFailureV1|DESTINATION_BUDGET=1|DESTINATION_BUSY=2
TaskAcquireOutcomeV1|COMPLETED=0|PENDING=1|TIMED_OUT=2|TRANSFER_BLOCKED=3|WAIT_RESOURCE_EXHAUSTED=4
flags|task_result_HAS_ERROR=1
flags|task_acquire_HAS_TASK=1_HAS_RESULT=2_HAS_TRANSFER_FAILURE=4
lowering|completed=outcome0_flags2_task_zero_result_present
lowering|pending=outcome1_flags1_same_Task_result_absent
lowering|timed_out=outcome2_flags1_same_Task_result_absent
lowering|transfer_blocked=outcome3_flags5_same_Task_failure1_or2_result_absent
lowering|wait_resource_exhausted=outcome4_flags1_detail0_failure0_same_Task_result_absent
transfer|BUDGET_EXCEEDED=failure1_detail_logical_bytes_same_Task_no_mutation
transfer|BUSY=failure2_detail_zero_same_Task_no_mutation
transfer|RESOURCE_EXHAUSTED_or_other_non_OK=RawCallStatus_CORRUPT
layout|present_offset=align_up_header_max8_descriptor|checked_total
layout|absent_offset_and_handle_zero|unlisted_status_flags_CORRUPT
ownership|completed_owns_result_only|other_outcomes_own_same_Task_only
`

type TaskResultHeaderPhysicalABIContract struct {
	Schema                      string
	Target                      string
	Preimage                    string
	Digest                      string
	TaskHandleSize              int
	TaskResultHeaderSize        int
	TaskAcquireResultHeaderSize int
}

func TaskResultHeaderPhysicalABIContractV1() TaskResultHeaderPhysicalABIContract {
	sum := sha256.Sum256([]byte(TaskResultHeaderPhysicalABIPreimageV1))
	digest := hex.EncodeToString(sum[:])
	if digest != TaskResultHeaderPhysicalABIDigestV1 {
		panic("runtime ABI: Task-result-header v1 preimage digest mismatch")
	}
	return TaskResultHeaderPhysicalABIContract{
		Schema:                      TaskResultHeaderPhysicalABISchemaV1,
		Target:                      "linux-x64-sysv",
		Preimage:                    TaskResultHeaderPhysicalABIPreimageV1,
		Digest:                      digest,
		TaskHandleSize:              TaskHandleSizeV1,
		TaskResultHeaderSize:        TaskResultHeaderSizeV1,
		TaskAcquireResultHeaderSize: TaskAcquireResultHeaderSizeV1,
	}
}

type RawCallStatusV1 uint32

const (
	RawCallStatusOKV1 RawCallStatusV1 = iota
	RawCallStatusABIMismatchV1
	RawCallStatusCorruptV1
	RawCallStatusResultTooSmallV1
	RawCallStatusInternalV1
)

type TaskTerminalV1 uint32

const (
	TaskTerminalSuccessV1 TaskTerminalV1 = iota
	TaskTerminalErrorV1
	TaskTerminalCanceledV1
)

type TaskCancelCauseV1 uint32

const (
	TaskCancelNoneV1 TaskCancelCauseV1 = iota
	TaskCancelRequestedV1
	TaskCancelDeadlineV1
	TaskCancelHandleDroppedV1
	TaskCancelParentUnwindV1
	TaskCancelParentCanceledV1
	TaskCancelParentExitV1
	TaskCancelRuntimeShutdownV1
)

type TaskTransferFailureV1 uint32

const (
	TaskTransferNoneV1 TaskTransferFailureV1 = iota
	TaskTransferDestinationBudgetV1
	TaskTransferDestinationBusyV1
)

type TaskAcquireOutcomeV1 uint32

const (
	TaskAcquireCompletedV1 TaskAcquireOutcomeV1 = iota
	TaskAcquirePendingV1
	TaskAcquireTimedOutV1
	TaskAcquireTransferBlockedV1
	TaskAcquireWaitResourceExhaustedV1
)

type TaskAcquireOperationV1 uint32

const (
	TaskAcquireJoinV1 TaskAcquireOperationV1 = iota + 1
	TaskAcquireJoinUntilV1
	TaskAcquirePollV1
	TaskAcquireCancelV1
)

const (
	TaskResultHasErrorV1          uint32 = 1
	TaskAcquireHasTaskV1          uint32 = 1
	TaskAcquireHasResultV1        uint32 = 2
	TaskAcquireHasTransferFailure uint32 = 4
)

type TaskHandleV1 struct {
	TaskSlot   uint32
	RouteZero  uint32
	Generation uint64
}

func EncodeTaskHandleV1(handle TaskHandleV1) ([]byte, error) {
	if err := validateTaskHandleV1(handle, false); err != nil {
		return nil, err
	}
	out := make([]byte, TaskHandleSizeV1)
	binary.LittleEndian.PutUint32(out[0:4], handle.TaskSlot)
	binary.LittleEndian.PutUint32(out[4:8], handle.RouteZero)
	binary.LittleEndian.PutUint64(out[8:16], handle.Generation)
	return out, nil
}

func DecodeTaskHandleV1(raw []byte) (TaskHandleV1, error) {
	if len(raw) != TaskHandleSizeV1 {
		return TaskHandleV1{}, fmt.Errorf(
			"task ABI: TaskHandleV1 size %d, want %d",
			len(raw),
			TaskHandleSizeV1,
		)
	}
	handle := TaskHandleV1{
		TaskSlot:   binary.LittleEndian.Uint32(raw[0:4]),
		RouteZero:  binary.LittleEndian.Uint32(raw[4:8]),
		Generation: binary.LittleEndian.Uint64(raw[8:16]),
	}
	if err := validateTaskHandleV1(handle, false); err != nil {
		return TaskHandleV1{}, err
	}
	return handle, nil
}

func validateTaskHandleV1(handle TaskHandleV1, allowZero bool) error {
	if handle == (TaskHandleV1{}) && allowZero {
		return nil
	}
	if handle.TaskSlot == 0 || handle.TaskSlot > TaskSlotCountV1 ||
		handle.Generation == 0 || handle.RouteZero != 0 {
		return fmt.Errorf("task ABI: malformed full-generation TaskHandleV1")
	}
	return nil
}

type TaskResultHeaderV1 struct {
	Terminal     TaskTerminalV1
	Flags        uint32
	Value        int32
	CancelCause  TaskCancelCauseV1
	ErrorOffset  uint32
	TotalBytes   uint32
	ReservedZero [8]byte
}

func ValidateTaskResultHeaderV1(
	header TaskResultHeaderV1,
	errorPayloadBytes uint32,
) error {
	if header.ReservedZero != ([8]byte{}) {
		return fmt.Errorf("task ABI: TaskResultHeaderV1 reserved bytes are nonzero")
	}
	if header.Terminal > TaskTerminalCanceledV1 {
		return fmt.Errorf("task ABI: TaskResultHeaderV1 has unknown terminal tag")
	}
	switch header.Terminal {
	case TaskTerminalSuccessV1:
		if header.Flags != 0 || header.CancelCause != TaskCancelNoneV1 ||
			header.ErrorOffset != 0 || header.TotalBytes != TaskResultHeaderSizeV1 ||
			errorPayloadBytes != 0 {
			return fmt.Errorf("task ABI: malformed successful Task result")
		}
	case TaskTerminalErrorV1:
		if errorPayloadBytes > ^uint32(0)-TaskResultHeaderSizeV1 ||
			header.Flags != TaskResultHasErrorV1 ||
			header.CancelCause != TaskCancelNoneV1 ||
			header.ErrorOffset != TaskResultHeaderSizeV1 ||
			header.TotalBytes != TaskResultHeaderSizeV1+errorPayloadBytes {
			return fmt.Errorf("task ABI: malformed error Task result")
		}
	case TaskTerminalCanceledV1:
		if header.Flags != 0 || header.Value != 0 ||
			header.CancelCause < TaskCancelRequestedV1 ||
			header.CancelCause > TaskCancelRuntimeShutdownV1 ||
			header.ErrorOffset != 0 || header.TotalBytes != TaskResultHeaderSizeV1 ||
			errorPayloadBytes != 0 {
			return fmt.Errorf("task ABI: malformed canceled Task result")
		}
	}
	return nil
}

func EncodeTaskResultHeaderV1(
	header TaskResultHeaderV1,
	errorPayloadBytes uint32,
) ([]byte, error) {
	if err := ValidateTaskResultHeaderV1(header, errorPayloadBytes); err != nil {
		return nil, err
	}
	out := make([]byte, TaskResultHeaderSizeV1)
	binary.LittleEndian.PutUint32(out[0:4], uint32(header.Terminal))
	binary.LittleEndian.PutUint32(out[4:8], header.Flags)
	binary.LittleEndian.PutUint32(out[8:12], uint32(header.Value))
	binary.LittleEndian.PutUint32(out[12:16], uint32(header.CancelCause))
	binary.LittleEndian.PutUint32(out[16:20], header.ErrorOffset)
	binary.LittleEndian.PutUint32(out[20:24], header.TotalBytes)
	return out, nil
}

func DecodeTaskResultHeaderV1(
	raw []byte,
	errorPayloadBytes uint32,
) (TaskResultHeaderV1, error) {
	if len(raw) != TaskResultHeaderSizeV1 {
		return TaskResultHeaderV1{}, fmt.Errorf(
			"task ABI: TaskResultHeaderV1 size %d, want %d",
			len(raw),
			TaskResultHeaderSizeV1,
		)
	}
	header := TaskResultHeaderV1{
		Terminal:    TaskTerminalV1(binary.LittleEndian.Uint32(raw[0:4])),
		Flags:       binary.LittleEndian.Uint32(raw[4:8]),
		Value:       int32(binary.LittleEndian.Uint32(raw[8:12])),
		CancelCause: TaskCancelCauseV1(binary.LittleEndian.Uint32(raw[12:16])),
		ErrorOffset: binary.LittleEndian.Uint32(raw[16:20]),
		TotalBytes:  binary.LittleEndian.Uint32(raw[20:24]),
	}
	copy(header.ReservedZero[:], raw[24:32])
	if err := ValidateTaskResultHeaderV1(header, errorPayloadBytes); err != nil {
		return TaskResultHeaderV1{}, err
	}
	return header, nil
}

type TaskAcquireResultHeaderV1 struct {
	Outcome         TaskAcquireOutcomeV1
	Flags           uint32
	Detail          int32
	TransferFailure TaskTransferFailureV1
	Task            TaskHandleV1
	ResultOffset    uint32
	TotalBytes      uint32
	ReservedZero    [8]byte
}

func EncodeTaskAcquireResultHeaderV1(header TaskAcquireResultHeaderV1) ([]byte, error) {
	if header.ReservedZero != ([8]byte{}) {
		return nil, fmt.Errorf("task ABI: TaskAcquireResultHeaderV1 reserved bytes are nonzero")
	}
	if header.Outcome > TaskAcquireWaitResourceExhaustedV1 ||
		header.TransferFailure > TaskTransferDestinationBusyV1 {
		return nil, fmt.Errorf("task ABI: TaskAcquireResultHeaderV1 has unknown tag")
	}
	if header.Task != (TaskHandleV1{}) {
		if err := validateTaskHandleV1(header.Task, false); err != nil {
			return nil, err
		}
	}
	out := make([]byte, TaskAcquireResultHeaderSizeV1)
	binary.LittleEndian.PutUint32(out[0:4], uint32(header.Outcome))
	binary.LittleEndian.PutUint32(out[4:8], header.Flags)
	binary.LittleEndian.PutUint32(out[8:12], uint32(header.Detail))
	binary.LittleEndian.PutUint32(out[12:16], uint32(header.TransferFailure))
	binary.LittleEndian.PutUint32(out[16:20], header.Task.TaskSlot)
	binary.LittleEndian.PutUint32(out[20:24], header.Task.RouteZero)
	binary.LittleEndian.PutUint64(out[24:32], header.Task.Generation)
	binary.LittleEndian.PutUint32(out[32:36], header.ResultOffset)
	binary.LittleEndian.PutUint32(out[36:40], header.TotalBytes)
	return out, nil
}

func DecodeTaskAcquireResultHeaderV1(raw []byte) (TaskAcquireResultHeaderV1, error) {
	if len(raw) != TaskAcquireResultHeaderSizeV1 {
		return TaskAcquireResultHeaderV1{}, fmt.Errorf(
			"task ABI: TaskAcquireResultHeaderV1 size %d, want %d",
			len(raw), TaskAcquireResultHeaderSizeV1,
		)
	}
	header := TaskAcquireResultHeaderV1{
		Outcome:         TaskAcquireOutcomeV1(binary.LittleEndian.Uint32(raw[0:4])),
		Flags:           binary.LittleEndian.Uint32(raw[4:8]),
		Detail:          int32(binary.LittleEndian.Uint32(raw[8:12])),
		TransferFailure: TaskTransferFailureV1(binary.LittleEndian.Uint32(raw[12:16])),
		Task: TaskHandleV1{
			TaskSlot:   binary.LittleEndian.Uint32(raw[16:20]),
			RouteZero:  binary.LittleEndian.Uint32(raw[20:24]),
			Generation: binary.LittleEndian.Uint64(raw[24:32]),
		},
		ResultOffset: binary.LittleEndian.Uint32(raw[32:36]),
		TotalBytes:   binary.LittleEndian.Uint32(raw[36:40]),
	}
	copy(header.ReservedZero[:], raw[40:48])
	if header.ReservedZero != ([8]byte{}) {
		return TaskAcquireResultHeaderV1{}, fmt.Errorf(
			"task ABI: TaskAcquireResultHeaderV1 reserved bytes are nonzero",
		)
	}
	if header.Outcome > TaskAcquireWaitResourceExhaustedV1 ||
		header.TransferFailure > TaskTransferDestinationBusyV1 {
		return TaskAcquireResultHeaderV1{}, fmt.Errorf(
			"task ABI: TaskAcquireResultHeaderV1 has unknown tag",
		)
	}
	return header, nil
}

func NewTaskRecoverableAcquireResultV1(
	operation TaskAcquireOperationV1,
	outcome TaskAcquireOutcomeV1,
	failure TaskTransferFailureV1,
	detail int32,
	expectedLogicalBytes uint64,
	original TaskHandleV1,
) (TaskAcquireResultHeaderV1, error) {
	header := TaskAcquireResultHeaderV1{
		Outcome:         outcome,
		Flags:           TaskAcquireHasTaskV1,
		Detail:          detail,
		TransferFailure: failure,
		Task:            original,
		TotalBytes:      TaskAcquireResultHeaderSizeV1,
	}
	if outcome == TaskAcquireTransferBlockedV1 {
		header.Flags |= TaskAcquireHasTransferFailure
	}
	if err := ValidateTaskAcquireResultV1(
		operation,
		original,
		expectedLogicalBytes,
		header,
	); err != nil {
		return TaskAcquireResultHeaderV1{}, err
	}
	return header, nil
}

func ValidateTaskAcquireResultV1(
	operation TaskAcquireOperationV1,
	original TaskHandleV1,
	expectedLogicalBytes uint64,
	header TaskAcquireResultHeaderV1,
) error {
	if operation < TaskAcquireJoinV1 || operation > TaskAcquireCancelV1 {
		return fmt.Errorf("task ABI: unknown acquire operation %d", operation)
	}
	if err := validateTaskHandleV1(original, false); err != nil {
		return err
	}
	if header.ReservedZero != ([8]byte{}) {
		return fmt.Errorf("task ABI: acquire result reserved bytes are nonzero")
	}
	if header.Outcome > TaskAcquireWaitResourceExhaustedV1 {
		return fmt.Errorf("task ABI: unknown acquire outcome %d", header.Outcome)
	}
	if header.Outcome == TaskAcquireCompletedV1 {
		if header.Flags != TaskAcquireHasResultV1 || header.Task != (TaskHandleV1{}) ||
			header.Detail != 0 || header.TransferFailure != TaskTransferNoneV1 ||
			header.ResultOffset < TaskAcquireResultHeaderSizeV1 ||
			header.ResultOffset%TaskResultHeaderAlignmentV1 != 0 ||
			header.ResultOffset > ^uint32(0)-TaskResultHeaderSizeV1 ||
			header.TotalBytes < header.ResultOffset+TaskResultHeaderSizeV1 {
			return fmt.Errorf("task ABI: malformed completed acquire result")
		}
		return nil
	}
	if header.Task != original {
		return fmt.Errorf("task ABI: recoverable acquire result changed the affine Task owner")
	}
	if header.ResultOffset != 0 || header.TotalBytes != TaskAcquireResultHeaderSizeV1 {
		return fmt.Errorf("task ABI: recoverable acquire result has a dynamic result payload")
	}
	switch header.Outcome {
	case TaskAcquirePendingV1:
		if operation != TaskAcquirePollV1 || header.Flags != TaskAcquireHasTaskV1 ||
			header.Detail != 0 || header.TransferFailure != TaskTransferNoneV1 {
			return fmt.Errorf("task ABI: malformed pending acquire result")
		}
	case TaskAcquireTimedOutV1:
		if operation != TaskAcquireJoinUntilV1 || header.Flags != TaskAcquireHasTaskV1 ||
			header.Detail != 0 || header.TransferFailure != TaskTransferNoneV1 {
			return fmt.Errorf("task ABI: malformed timed-out acquire result")
		}
	case TaskAcquireTransferBlockedV1:
		if header.Flags != TaskAcquireHasTaskV1|TaskAcquireHasTransferFailure {
			return fmt.Errorf("task ABI: malformed transfer-blocked flags")
		}
		switch header.TransferFailure {
		case TaskTransferDestinationBudgetV1:
			if expectedLogicalBytes > math.MaxInt32 || header.Detail < 0 ||
				uint64(header.Detail) != expectedLogicalBytes {
				return fmt.Errorf("task ABI: destination_budget detail does not equal logical bytes")
			}
		case TaskTransferDestinationBusyV1:
			if header.Detail != 0 {
				return fmt.Errorf("task ABI: destination_busy detail must be zero")
			}
		default:
			return fmt.Errorf("task ABI: transfer-blocked result has unknown failure")
		}
	case TaskAcquireWaitResourceExhaustedV1:
		if operation != TaskAcquireJoinUntilV1 || header.Flags != TaskAcquireHasTaskV1 ||
			header.Detail != 0 || header.TransferFailure != TaskTransferNoneV1 {
			return fmt.Errorf("task ABI: malformed wait-resource-exhausted result")
		}
	default:
		return fmt.Errorf("task ABI: unsupported recoverable outcome %d", header.Outcome)
	}
	return nil
}

func NewTaskCompletedAcquireResultV1(
	operation TaskAcquireOperationV1,
	original TaskHandleV1,
	result TaskResultHeaderV1,
	errorPayloadBytes uint32,
) (TaskAcquireResultHeaderV1, error) {
	if err := ValidateTaskResultHeaderV1(result, errorPayloadBytes); err != nil {
		return TaskAcquireResultHeaderV1{}, err
	}
	if result.TotalBytes > ^uint32(0)-TaskAcquireResultHeaderSizeV1 {
		return TaskAcquireResultHeaderV1{}, fmt.Errorf(
			"task ABI: completed acquire result size overflows u32",
		)
	}
	header := TaskAcquireResultHeaderV1{
		Outcome:      TaskAcquireCompletedV1,
		Flags:        TaskAcquireHasResultV1,
		ResultOffset: TaskAcquireResultHeaderSizeV1,
		TotalBytes:   TaskAcquireResultHeaderSizeV1 + result.TotalBytes,
	}
	if err := ValidateTaskCompletedAcquireResultV1(
		operation,
		original,
		header,
		result,
		errorPayloadBytes,
	); err != nil {
		return TaskAcquireResultHeaderV1{}, err
	}
	return header, nil
}

func ValidateTaskCompletedAcquireResultV1(
	operation TaskAcquireOperationV1,
	original TaskHandleV1,
	header TaskAcquireResultHeaderV1,
	result TaskResultHeaderV1,
	errorPayloadBytes uint32,
) error {
	if err := ValidateTaskResultHeaderV1(result, errorPayloadBytes); err != nil {
		return err
	}
	if err := ValidateTaskAcquireResultV1(operation, original, 0, header); err != nil {
		return err
	}
	if result.TotalBytes > ^uint32(0)-TaskAcquireResultHeaderSizeV1 ||
		header.ResultOffset != TaskAcquireResultHeaderSizeV1 ||
		header.TotalBytes != TaskAcquireResultHeaderSizeV1+result.TotalBytes {
		return fmt.Errorf("task ABI: completed acquire result record has a noncanonical extent")
	}
	return nil
}

type TaskResultContractFaultV1 struct {
	RawStatus RawCallStatusV1
	Reason    string
}

func (fault *TaskResultContractFaultV1) Error() string {
	if fault == nil {
		return "task ABI: internal contract fault"
	}
	return fmt.Sprintf(
		"task ABI: internal contract fault (raw status %d): %s",
		fault.RawStatus,
		fault.Reason,
	)
}

func MapTaskTransferFailureV1(
	status MemoryRuntimeV2StatusCode,
	planEntries uint32,
	logicalBytes uint64,
	original TaskHandleV1,
) (TaskAcquireResultHeaderV1, error) {
	if err := validateTaskHandleV1(original, false); err != nil {
		return TaskAcquireResultHeaderV1{}, err
	}
	if planEntries > TaskResultTransferMaxEntriesV1 ||
		logicalBytes > TaskResultTransferMaxBytesV1 {
		return TaskAcquireResultHeaderV1{}, &TaskResultContractFaultV1{
			RawStatus: RawCallStatusCorruptV1,
			Reason: fmt.Sprintf(
				"generated transfer plan exceeds closed bounds (%d entries, %d logical bytes)",
				planEntries,
				logicalBytes,
			),
		}
	}
	switch status {
	case MemoryRuntimeV2StatusBudgetExceeded:
		if logicalBytes > math.MaxInt32 {
			return TaskAcquireResultHeaderV1{}, &TaskResultContractFaultV1{
				RawStatus: RawCallStatusCorruptV1,
				Reason:    "destination_budget logical bytes exceed the closed i32 detail lane",
			}
		}
		return NewTaskRecoverableAcquireResultV1(
			TaskAcquireJoinV1,
			TaskAcquireTransferBlockedV1,
			TaskTransferDestinationBudgetV1,
			int32(logicalBytes),
			logicalBytes,
			original,
		)
	case MemoryRuntimeV2StatusBusy:
		return NewTaskRecoverableAcquireResultV1(
			TaskAcquireJoinV1,
			TaskAcquireTransferBlockedV1,
			TaskTransferDestinationBusyV1,
			0,
			logicalBytes,
			original,
		)
	default:
		return TaskAcquireResultHeaderV1{}, &TaskResultContractFaultV1{
			RawStatus: RawCallStatusCorruptV1,
			Reason:    fmt.Sprintf("transfer plan returned non-public provider status %d", status),
		}
	}
}
