package surface2performance

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"time"
)

const actionTraceSchemaV1 = "tetra.surface2.performance.action-trace.v1"
const targetActionAckSchemaV1 = "tetra.surface2.performance.target-action-ack.v1"
const targetActionAckSchemaV2 = "tetra.surface2.performance.target-action-ack.v2"
const maxActionTraceBytes = 1 << 20
const maxActionTraceSteps = 4096
const maxTargetActionAckBytes = 4096

type actionTraceStep struct {
	Sequence int    `json:"sequence"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Value    string `json:"value"`
}

type actionTrace struct {
	Schema     string            `json:"schema"`
	WorkloadID string            `json:"workload_id"`
	Steps      []actionTraceStep `json:"steps"`
}

type targetActionAcknowledgement struct {
	Schema            string                `json:"schema"`
	ActionTraceSHA256 string                `json:"action_trace_sha256"`
	WorkloadID        string                `json:"workload_id"`
	CompletedSteps    int                   `json:"completed_steps"`
	Driver            string                `json:"driver"`
	Receipts          []targetActionReceipt `json:"receipts,omitempty"`
}

type targetActionReceipt struct {
	Sequence              int    `json:"sequence"`
	Kind                  string `json:"kind"`
	Target                string `json:"target"`
	ValueSHA256           string `json:"value_sha256"`
	Completion            string `json:"completion"`
	Generation            uint64 `json:"generation"`
	TargetMonotonicMicros uint64 `json:"target_monotonic_micros"`
}

func readCanonicalActionTrace(path string) (actionTrace, string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return actionTrace{}, "", err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 1 || info.Size() > maxActionTraceBytes {
		return actionTrace{}, "", errors.New("action trace is not a bounded regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return actionTrace{}, "", err
	}
	if len(raw) < 1 || len(raw) > maxActionTraceBytes {
		return actionTrace{}, "", errors.New("action trace is not a bounded regular file")
	}
	var trace actionTrace
	if err := decodePerformanceStrict(raw, &trace); err != nil {
		return actionTrace{}, "", err
	}
	if err := validateActionTrace(trace); err != nil {
		return actionTrace{}, "", err
	}
	canonical, err := canonicalActionTraceBytes(trace)
	if err != nil {
		return actionTrace{}, "", err
	}
	if !bytes.Equal(raw, canonical) {
		return actionTrace{}, "", errors.New("action trace is not canonical JSON")
	}
	return trace, shaBytes(raw), nil
}

func canonicalActionTraceBytes(trace actionTrace) ([]byte, error) {
	if err := validateActionTrace(trace); err != nil {
		return nil, err
	}
	canonical, err := json.MarshalIndent(trace, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(canonical, '\n'), nil
}

func readTargetActionAcknowledgement(path string, trace actionTrace, traceSHA string) (targetActionAcknowledgement, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return targetActionAcknowledgement{}, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() < 1 || info.Size() > maxTargetActionAckBytes {
		return targetActionAcknowledgement{}, errors.New("target action acknowledgement is not a bounded regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return targetActionAcknowledgement{}, err
	}
	var ack targetActionAcknowledgement
	if err := decodePerformanceStrict(raw, &ack); err != nil {
		return targetActionAcknowledgement{}, err
	}
	canonical, err := json.MarshalIndent(ack, "", "  ")
	if err != nil {
		return targetActionAcknowledgement{}, err
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(raw, canonical) {
		return targetActionAcknowledgement{}, errors.New("target action acknowledgement is not canonical JSON")
	}
	if ack.Schema != targetActionAckSchemaV1 || ack.ActionTraceSHA256 != traceSHA || !validRawSHA256(ack.ActionTraceSHA256) || ack.WorkloadID != trace.WorkloadID || !validPerformanceIdentity(ack.WorkloadID) {
		return targetActionAcknowledgement{}, errors.New("target action acknowledgement identity mismatch")
	}
	if len(trace.Steps) < 2 || trace.Steps[0].Kind != "launch" || trace.Steps[1].Kind != "wait-ready" || ack.CompletedSteps != 2 {
		return targetActionAcknowledgement{}, errors.New("target action acknowledgement does not prove launch and ready")
	}
	if !validPerformanceIdentity(ack.Driver) || strings.HasPrefix(ack.Driver, "runner-") {
		return targetActionAcknowledgement{}, errors.New("target action acknowledgement driver is invalid")
	}
	return ack, nil
}

func validateActionTrace(trace actionTrace) error {
	if trace.Schema != actionTraceSchemaV1 || !validPerformanceIdentity(trace.WorkloadID) || len(trace.Steps) == 0 || len(trace.Steps) > maxActionTraceSteps {
		return errors.New("invalid action trace identity")
	}
	for index, step := range trace.Steps {
		if step.Sequence != index+1 || !validActionTraceKind(step.Kind) || !validPerformanceIdentity(step.Target) || len(step.Value) > 4096 || strings.ContainsRune(step.Value, 0) {
			return errors.New("invalid action trace step")
		}
	}
	return nil
}

func validActionTraceKind(kind string) bool {
	switch kind {
	case "launch", "wait-ready", "focus", "key", "text", "composition", "wait-idle", "close":
		return true
	default:
		return false
	}
}

func runnerActionTraceExecution(trace actionTrace, workload rawPerformanceWorkload, warmupDuration time.Duration, stopAfterDuration bool, targetAck *targetActionAcknowledgement) (rawActionTraceExecution, error) {
	evidence := rawActionTraceExecution{SHA256: workload.ActionTraceSHA256, StepCount: len(trace.Steps), Steps: append([]actionTraceStep(nil), trace.Steps...), CompletedSteps: 1, Driver: "runner-process-v1"}
	if workload.Phase == "interaction" {
		if warmupDuration != 0 || stopAfterDuration {
			return rawActionTraceExecution{}, errors.New("interactive action trace requires target-owned natural completion without warmup")
		}
		if err := validateInteractiveTargetAcknowledgement(trace, workload, targetAck); err != nil {
			return rawActionTraceExecution{}, err
		}
		evidence.CompletedSteps = evidence.StepCount
		evidence.Driver = "runner-action-channel+target-present-v1"
		evidence.TargetCompletedSteps = targetAck.CompletedSteps
		evidence.TargetDriver = targetAck.Driver
		evidence.TargetReceipts = append([]targetActionReceipt(nil), targetAck.Receipts...)
		return evidence, nil
	}
	if !requiresTargetReady(workload.Phase) {
		return evidence, nil
	}
	if !stopAfterDuration || warmupDuration < time.Second || len(trace.Steps) != 3 ||
		trace.Steps[0].Kind != "launch" || trace.Steps[1].Kind != "wait-ready" || trace.Steps[2].Kind != "wait-idle" {
		return rawActionTraceExecution{}, errors.New("idle action trace does not match the runner lifecycle")
	}
	wantIdle, err := time.ParseDuration(trace.Steps[2].Value)
	if err != nil || wantIdle != warmupDuration {
		return rawActionTraceExecution{}, errors.New("idle action trace duration does not match warmup")
	}
	if targetAck == nil || targetAck.CompletedSteps != 2 {
		return rawActionTraceExecution{}, errors.New("idle action trace lacks target action acknowledgement")
	}
	evidence.CompletedSteps = evidence.StepCount
	evidence.Driver = "runner-process+target-ready-v1"
	evidence.TargetCompletedSteps = targetAck.CompletedSteps
	evidence.TargetDriver = targetAck.Driver
	return evidence, nil
}

func validateInteractiveTargetAcknowledgement(trace actionTrace, workload rawPerformanceWorkload, ack *targetActionAcknowledgement) error {
	if err := validateInteractiveActionTraceLifecycle(trace); err != nil {
		return err
	}
	if ack == nil || ack.Schema != targetActionAckSchemaV2 || ack.ActionTraceSHA256 != workload.ActionTraceSHA256 ||
		!validRawSHA256(ack.ActionTraceSHA256) || ack.WorkloadID != workload.WorkloadID || ack.WorkloadID != trace.WorkloadID ||
		ack.CompletedSteps != len(trace.Steps) || len(ack.Receipts) != len(trace.Steps)-1 ||
		!validPerformanceIdentity(ack.Driver) || strings.HasPrefix(ack.Driver, "runner-") {
		return errors.New("interactive action trace lacks exact target acknowledgement")
	}
	var previousGeneration uint64
	var previousMonotonicMicros uint64
	for index, receipt := range ack.Receipts {
		step := trace.Steps[index+1]
		wantCompletion := "presented"
		if step.Kind == "wait-ready" {
			wantCompletion = "ready"
		} else if step.Kind == "close" {
			wantCompletion = "closed"
		}
		if receipt.Sequence != step.Sequence || receipt.Kind != step.Kind || receipt.Target != step.Target ||
			receipt.ValueSHA256 != shaBytes([]byte(step.Value)) || receipt.Completion != wantCompletion ||
			receipt.Generation == 0 || receipt.TargetMonotonicMicros == 0 || receipt.TargetMonotonicMicros <= previousMonotonicMicros {
			return errors.New("interactive action trace target receipt mismatch")
		}
		if wantCompletion == "closed" {
			if receipt.Generation != previousGeneration {
				return errors.New("interactive close acknowledgement changed presentation generation")
			}
		} else if receipt.Generation <= previousGeneration {
			return errors.New("interactive action acknowledgement did not advance presentation generation")
		}
		previousGeneration = receipt.Generation
		previousMonotonicMicros = receipt.TargetMonotonicMicros
	}
	return nil
}

func validateInteractiveActionTraceLifecycle(trace actionTrace) error {
	if len(trace.Steps) < 3 || trace.Steps[0].Kind != "launch" || trace.Steps[1].Kind != "wait-ready" || trace.Steps[len(trace.Steps)-1].Kind != "close" {
		return errors.New("interactive action trace does not match the target lifecycle")
	}
	for index := 2; index < len(trace.Steps)-1; index++ {
		if trace.Steps[index].Kind == "launch" || trace.Steps[index].Kind == "wait-ready" || trace.Steps[index].Kind == "wait-idle" || trace.Steps[index].Kind == "close" {
			return errors.New("interactive action trace contains a non-interactive middle step")
		}
	}
	return nil
}

func requiresTargetReady(phase string) bool {
	return phase == "idle" || phase == "soak"
}
