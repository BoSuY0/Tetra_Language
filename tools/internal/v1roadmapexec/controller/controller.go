// Package controller owns the ordered bootstrap lifecycle.
package controller

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/model"
)

type State string

const (
	Uninitialized       State = "UNINITIALIZED"
	SourceCaptured      State = "SOURCE_CAPTURED"
	BundleVerified      State = "BUNDLE_VERIFIED"
	IntegrationImported State = "INTEGRATION_IMPORTED"
	BaselineValidated   State = "BASELINE_VALIDATED"
	BaselineCommitted   State = "BASELINE_COMMITTED"
	TaskMode            State = "TASK_MODE"
)

var orderedStates = [...]State{Uninitialized, SourceCaptured, BundleVerified, IntegrationImported, BaselineValidated, BaselineCommitted, TaskMode}

type codedError struct{ code, message string }

func (err *codedError) Error() string { return err.code + ": " + err.message }
func (err *codedError) Code() string  { return err.code }

func ErrorCode(err error) string {
	var coded interface{ Code() string }
	if errors.As(err, &coded) {
		return coded.Code()
	}
	return ""
}

type Receipt struct {
	Schema                     string            `json:"schema"`
	Edge                       string            `json:"edge"`
	PreviousReceiptSHA256      *string           `json:"previous_receipt_sha256"`
	StateInputSHA256           string            `json:"state_input_sha256"`
	ResultSHA256               string            `json:"result_sha256"`
	ControllerGenerationSHA256 string            `json:"controller_generation_sha256"`
	TransitionSequence         model.SemanticU64 `json:"transition_sequence_u64"`
	Digest                     [32]byte          `json:"-"`
	Canonical                  []byte            `json:"-"`
}

type Machine struct {
	mu         sync.Mutex
	generation [32]byte
	state      State
	last       [32]byte
	sequence   uint64
	receipts   map[State]Receipt
}

func NewMachine(generation [32]byte) *Machine {
	return &Machine{generation: generation, state: Uninitialized, receipts: make(map[State]Receipt)}
}

func States() []State { return append([]State(nil), orderedStates[:]...) }

func Transitions() []string {
	result := make([]string, 0, len(orderedStates)-1)
	for i := 1; i < len(orderedStates); i++ {
		result = append(result, string(orderedStates[i-1])+"->"+string(orderedStates[i]))
	}
	return result
}

func (machine *Machine) State() State {
	machine.mu.Lock()
	defer machine.mu.Unlock()
	return machine.state
}

type CapacityDispatchContext struct {
	BootID                   string
	ControllerIdentitySHA256 string
	CapacitySnapshotSHA256   string
	MonotonicNS              uint64
}

// ValidateCapacityLease is the controller's sole active dispatch boundary.
// It opens only after the seven-state bootstrap reaches TASK_MODE and accepts
// current CapacityLeaseV2 documents; historical V1 replay never dispatches.
func (machine *Machine) ValidateCapacityLease(input []byte, selectedTaskAttemptIDs []string, bound model.ResourceVectorV1, current CapacityDispatchContext) (model.CapacityLeaseV2Document, error) {
	machine.mu.Lock()
	defer machine.mu.Unlock()
	if machine.state != TaskMode {
		return model.CapacityLeaseV2Document{}, &codedError{"BOOTSTRAP_STATE_EDGE_INVALID", "capacity dispatch requires TASK_MODE"}
	}
	receipt, err := model.DecodeCapacityLeaseV2(input)
	if err != nil {
		return model.CapacityLeaseV2Document{}, err
	}
	if err := model.ValidateCapacityLeaseV2(receipt, selectedTaskAttemptIDs, bound); err != nil {
		return model.CapacityLeaseV2Document{}, err
	}
	if receipt.BootID != current.BootID {
		return model.CapacityLeaseV2Document{}, &codedError{"BOOT_ID_MISMATCH", "capacity lease belongs to another boot"}
	}
	if receipt.ControllerIdentitySHA256 != current.ControllerIdentitySHA256 {
		return model.CapacityLeaseV2Document{}, &codedError{"CONTROLLER_IDENTITY_MISMATCH", "capacity lease belongs to another controller"}
	}
	if receipt.CapacitySnapshotSHA256 != current.CapacitySnapshotSHA256 {
		return model.CapacityLeaseV2Document{}, &codedError{"CAPACITY_SNAPSHOT_INVALID", "capacity lease does not bind the current round snapshot"}
	}
	if current.MonotonicNS < uint64(receipt.IssuedMonotonicNS) || current.MonotonicNS >= uint64(receipt.ExpiresMonotonicNS) {
		return model.CapacityLeaseV2Document{}, &codedError{"CAPACITY_LEASE_EXPIRED", "capacity lease is not live at dispatch"}
	}
	return receipt, nil
}

func (machine *Machine) Advance(next State, input, result [32]byte) (Receipt, error) {
	machine.mu.Lock()
	defer machine.mu.Unlock()
	if prior, exists := machine.receipts[next]; exists {
		if prior.StateInputSHA256 == hex.EncodeToString(input[:]) && prior.ResultSHA256 == hex.EncodeToString(result[:]) {
			return prior, nil
		}
		return Receipt{}, &codedError{"BOOTSTRAP_RECEIPT_CHAIN_MISMATCH", "replayed transition bytes differ"}
	}
	currentIndex := stateIndex(machine.state)
	if currentIndex < 0 || currentIndex+1 >= len(orderedStates) || orderedStates[currentIndex+1] != next {
		return Receipt{}, &codedError{"BOOTSTRAP_STATE_EDGE_INVALID", fmt.Sprintf("transition %s->%s is not adjacent", machine.state, next)}
	}
	var previous *string
	if machine.sequence != 0 {
		value := hex.EncodeToString(machine.last[:])
		previous = &value
	}
	nextSequence := machine.sequence + 1
	receipt := Receipt{
		Schema: "tetra.v1.bootstrap-transition.v2", Edge: string(machine.state) + "->" + string(next),
		PreviousReceiptSHA256: previous, StateInputSHA256: hex.EncodeToString(input[:]), ResultSHA256: hex.EncodeToString(result[:]),
		ControllerGenerationSHA256: hex.EncodeToString(machine.generation[:]), TransitionSequence: model.SemanticU64(nextSequence),
	}
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return Receipt{}, err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return Receipt{}, err
	}
	receipt.Digest = sha256.Sum256(append([]byte("tetra-bootstrap-transition-v2\x00"), jcs...))
	receipt.Canonical = append([]byte(nil), jcs...)
	machine.state = next
	machine.last = receipt.Digest
	machine.sequence = nextSequence
	machine.receipts[next] = receipt
	return receipt, nil
}

func stateIndex(state State) int {
	for index, candidate := range orderedStates {
		if candidate == state {
			return index
		}
	}
	return -1
}
