package model

import (
	"fmt"
	"sort"
)

const (
	StructuredMappingBytesV1 = 46153728
	BindingMappingBytesV1    = 2113536
	DeadlineServiceBytesV1   = 548864
	OwnerCountV1             = 4097
	ScopeRowsV1              = 131104
)

type MembershipStateV1 uint8

const (
	MembershipLiveV1 MembershipStateV1 = iota
	MembershipTerminalPublishingV1
	MembershipEventReadyV1
	MembershipEventObservedV1
	MembershipEmptyV1
)

type ResultStateV1 uint8

const (
	ResultEmptyV1 ResultStateV1 = iota
	ResultBuildingV1
	ResultReadyV1
	ResultJoinClaimedV1
	ResultDropClaimedV1
	ResultConsumedV1
)

type LifecycleStateV1 uint8

const (
	LifecycleRunningV1 LifecycleStateV1 = iota
	LifecycleFinalizeReadyV1
	LifecycleFinalizingV1
	LifecycleClosedV1
)

type WaitStateV1 uint8

const (
	WaitIdleV1 WaitStateV1 = iota
	WaitArmingV1
	WaitParkedV1
	WaitNotifiedV1
)

type BindingStateV1 uint8

const (
	BindingFreeV1 BindingStateV1 = iota
	BindingBoundV1
	BindingCompletionReadyV1
	BindingConsumingV1
)

type DeadlineStateV1 uint8

const (
	DeadlineDisarmedV1 DeadlineStateV1 = iota
	DeadlineArmedV1
	DeadlineFiredV1
	DeadlineConsumedV1
)

type StateV1 struct {
	Membership        MembershipStateV1
	Result            ResultStateV1
	Lifecycle         LifecycleStateV1
	Wait              WaitStateV1
	Binding           BindingStateV1
	Deadline          DeadlineStateV1
	ModeLive          bool
	AutoDrop          bool
	TaskBit           bool
	EventPublished    bool
	PendingEvents     uint8
	LiveTasks         uint8
	ResultReserved    uint8
	ResultClaims      uint8
	DomainRequested   bool
	DomainClosed      bool
	BindingIndex      bool
	InflightScopeIO   uint8
	DeadlineCandidate bool
}

type TransitionV1 struct {
	Action string
	State  StateV1
}

type ExplorationV1 struct {
	StateCount       int
	TransitionCount  int
	TerminalCount    int
	FixedPoint       bool
	MaxPendingEvents uint8
	MaxResultClaims  uint8
	MaxInflightIO    uint8
	Witnesses        map[string]bool
}

func InitialStateV1() StateV1 {
	return StateV1{
		Membership:     MembershipLiveV1,
		Result:         ResultEmptyV1,
		Lifecycle:      LifecycleRunningV1,
		Wait:           WaitIdleV1,
		Binding:        BindingFreeV1,
		Deadline:       DeadlineDisarmedV1,
		ModeLive:       true,
		LiveTasks:      1,
		ResultReserved: 1,
	}
}

func ExploreTaskScopeV1() (ExplorationV1, error) {
	initial := InitialStateV1()
	if err := ValidateStateV1(initial); err != nil {
		return ExplorationV1{}, err
	}
	seen := map[StateV1]struct{}{initial: {}}
	queue := []StateV1{initial}
	report := ExplorationV1{Witnesses: make(map[string]bool)}
	for cursor := 0; cursor < len(queue); cursor++ {
		state := queue[cursor]
		observeWitnessesV1(report.Witnesses, state)
		if state.PendingEvents > report.MaxPendingEvents {
			report.MaxPendingEvents = state.PendingEvents
		}
		if state.ResultClaims > report.MaxResultClaims {
			report.MaxResultClaims = state.ResultClaims
		}
		if state.InflightScopeIO > report.MaxInflightIO {
			report.MaxInflightIO = state.InflightScopeIO
		}
		successors := SuccessorsV1(state)
		if len(successors) == 0 {
			report.TerminalCount++
		}
		for _, transition := range successors {
			report.TransitionCount++
			if err := ValidateStateV1(transition.State); err != nil {
				return ExplorationV1{}, fmt.Errorf(
					"%s: %w",
					transition.Action,
					err,
				)
			}
			if _, ok := seen[transition.State]; ok {
				continue
			}
			seen[transition.State] = struct{}{}
			queue = append(queue, transition.State)
		}
	}
	report.StateCount = len(seen)
	report.FixedPoint = true
	for _, witness := range requiredWitnessesV1() {
		if !report.Witnesses[witness] {
			return ExplorationV1{}, fmt.Errorf("missing model witness %s", witness)
		}
	}
	return report, nil
}

func SuccessorsV1(state StateV1) []TransitionV1 {
	transitions := make([]TransitionV1, 0, 12)
	add := func(action string, next StateV1) {
		transitions = append(transitions, TransitionV1{Action: action, State: next})
	}
	if state.Membership == MembershipLiveV1 && !state.TaskBit {
		next := state
		next.TaskBit = true
		add("publish_task_bit", next)
	}
	if state.Membership == MembershipLiveV1 && state.TaskBit &&
		state.Lifecycle == LifecycleRunningV1 {
		next := state
		next.Lifecycle = LifecycleFinalizeReadyV1
		add("publish_finalize_ready", next)
	}
	if state.Membership == MembershipLiveV1 &&
		state.Lifecycle == LifecycleFinalizeReadyV1 {
		next := state
		next.Membership = MembershipTerminalPublishingV1
		next.Lifecycle = LifecycleFinalizingV1
		next.Result = ResultBuildingV1
		add("begin_terminal", next)
	}
	if state.Membership == MembershipTerminalPublishingV1 &&
		state.EventPublished == false && state.PendingEvents == 0 {
		next := state
		next.Membership = MembershipEventReadyV1
		next.EventPublished = true
		next.PendingEvents = 1
		add("publish_event", next)
	}
	if state.Result == ResultBuildingV1 {
		next := state
		next.Result = ResultReadyV1
		if next.Wait == WaitArmingV1 || next.Wait == WaitParkedV1 {
			next.Wait = WaitNotifiedV1
		}
		add("publish_result", next)
	}
	if state.Lifecycle == LifecycleFinalizingV1 && state.EventPublished &&
		state.Result == ResultReadyV1 {
		next := state
		next.Lifecycle = LifecycleClosedV1
		add("close_lifecycle", next)
	}
	if state.Wait == WaitIdleV1 && state.Result != ResultReadyV1 &&
		state.Result != ResultConsumedV1 {
		next := state
		next.Wait = WaitArmingV1
		add("arm_wait", next)
	}
	if state.Wait == WaitArmingV1 && state.Result != ResultReadyV1 {
		next := state
		next.Wait = WaitParkedV1
		add("park_wait", next)
	}
	if state.Wait == WaitNotifiedV1 {
		next := state
		next.Wait = WaitIdleV1
		add("clear_wait", next)
	}
	if state.Membership == MembershipEventReadyV1 && state.TaskBit &&
		resultAllowsEventV1(state.Result) {
		next := state
		next.Membership = MembershipEventObservedV1
		next.TaskBit = false
		next.PendingEvents = 0
		next.LiveTasks = 0
		add("observe_event", next)
	}
	if state.Result == ResultReadyV1 && state.Lifecycle == LifecycleClosedV1 &&
		state.ResultClaims == 0 && state.ResultReserved == 1 && state.ModeLive {
		next := state
		next.Result = ResultJoinClaimedV1
		next.ModeLive = false
		next.ResultReserved = 0
		next.ResultClaims = 1
		add("claim_join", next)
	}
	if state.Result == ResultReadyV1 && state.Lifecycle == LifecycleClosedV1 &&
		state.ResultClaims == 0 && state.ResultReserved == 1 && state.AutoDrop {
		next := state
		next.Result = ResultDropClaimedV1
		next.AutoDrop = false
		next.ResultReserved = 0
		next.ResultClaims = 1
		add("claim_drop", next)
	}
	if state.Result == ResultJoinClaimedV1 || state.Result == ResultDropClaimedV1 {
		next := state
		next.Result = ResultConsumedV1
		next.DomainRequested = true
		add("publish_consumed", next)
	}
	if state.DomainRequested && !state.DomainClosed {
		next := state
		next.DomainRequested = false
		next.DomainClosed = true
		add("close_domain", next)
	}
	if state.Membership == MembershipEventObservedV1 &&
		state.Result == ResultConsumedV1 && state.DomainClosed &&
		!state.ModeLive && !state.AutoDrop && !state.TaskBit {
		next := state
		next.Membership = MembershipEmptyV1
		add("unlink_membership", next)
	}
	if state.Membership == MembershipLiveV1 && state.ModeLive {
		next := state
		next.ModeLive = false
		next.AutoDrop = true
		add("convert_auto_drop", next)
	}
	if state.Binding == BindingFreeV1 && state.Membership != MembershipEmptyV1 {
		next := state
		next.Binding = BindingBoundV1
		next.BindingIndex = true
		next.InflightScopeIO = 1
		add("submit_scope_io", next)
	}
	if state.Binding == BindingBoundV1 {
		next := state
		next.Binding = BindingCompletionReadyV1
		add("publish_scope_io_completion", next)
	}
	if state.Binding == BindingCompletionReadyV1 {
		next := state
		next.Binding = BindingConsumingV1
		next.BindingIndex = false
		add("claim_scope_io_completion", next)
	}
	if state.Binding == BindingConsumingV1 {
		next := state
		next.Binding = BindingFreeV1
		next.InflightScopeIO = 0
		add("release_scope_io", next)
	}
	if state.Deadline == DeadlineDisarmedV1 && state.Membership != MembershipEmptyV1 {
		next := state
		next.Deadline = DeadlineArmedV1
		next.DeadlineCandidate = true
		add("arm_deadline", next)
	}
	if state.Deadline == DeadlineArmedV1 {
		next := state
		next.Deadline = DeadlineFiredV1
		next.DeadlineCandidate = false
		add("fire_deadline", next)
	}
	if state.Deadline == DeadlineFiredV1 {
		next := state
		next.Deadline = DeadlineConsumedV1
		add("consume_deadline", next)
	}
	if state.Deadline == DeadlineConsumedV1 {
		next := state
		next.Deadline = DeadlineDisarmedV1
		add("ack_deadline", next)
	}
	sort.Slice(transitions, func(left, right int) bool {
		return transitions[left].Action < transitions[right].Action
	})
	return transitions
}

func ValidateStateV1(state StateV1) error {
	if state.ModeLive && state.AutoDrop {
		return fmt.Errorf("two result ownership modes are live")
	}
	if state.Membership != MembershipEmptyV1 &&
		state.ResultClaims == 0 && state.ResultReserved == 1 &&
		state.ModeLive == state.AutoDrop {
		return fmt.Errorf("preclaim membership has no unique result mode")
	}
	if state.ResultClaims > 1 || state.PendingEvents > 1 || state.LiveTasks > 1 ||
		state.ResultReserved > 1 || state.InflightScopeIO > 1 {
		return fmt.Errorf("bounded conservation counter exceeded")
	}
	if (state.Membership == MembershipEventReadyV1) != (state.PendingEvents == 1) {
		return fmt.Errorf("pending event count does not match EVENT_READY")
	}
	if state.Membership == MembershipEventReadyV1 && !state.TaskBit {
		return fmt.Errorf("EVENT_READY has no Task bit")
	}
	if state.Membership == MembershipEventObservedV1 &&
		(state.TaskBit || state.PendingEvents != 0 || state.LiveTasks != 0) {
		return fmt.Errorf("EVENT_OBSERVED retained structural event authority")
	}
	if state.Result == ResultConsumedV1 &&
		(state.ResultReserved != 0 || state.ResultClaims != 1) {
		return fmt.Errorf("CONSUMED retained result authority")
	}
	if state.Lifecycle == LifecycleClosedV1 &&
		(!state.EventPublished || state.Result < ResultReadyV1) {
		return fmt.Errorf("lifecycle CLOSED preceded terminal publication")
	}
	if state.BindingIndex != (state.Binding == BindingBoundV1 ||
		state.Binding == BindingCompletionReadyV1) {
		return fmt.Errorf("descriptor index does not match binding state")
	}
	if (state.Binding != BindingFreeV1) != (state.InflightScopeIO == 1) {
		return fmt.Errorf("scope I/O counter does not match binding state")
	}
	if state.DeadlineCandidate != (state.Deadline == DeadlineArmedV1) {
		return fmt.Errorf("deadline candidate is duplicated or orphaned")
	}
	if state.Membership == MembershipEmptyV1 &&
		(state.Result != ResultConsumedV1 || !state.DomainClosed || state.TaskBit ||
			state.ResultReserved != 0 || state.ModeLive || state.AutoDrop) {
		return fmt.Errorf("membership EMPTY preceded complete teardown")
	}
	return nil
}

func resultAllowsEventV1(state ResultStateV1) bool {
	return state == ResultReadyV1 || state == ResultJoinClaimedV1 ||
		state == ResultDropClaimedV1 || state == ResultConsumedV1
}

func observeWitnessesV1(witnesses map[string]bool, state StateV1) {
	if state.Membership == MembershipEventReadyV1 && state.Result == ResultBuildingV1 {
		witnesses["event_first"] = true
	}
	if state.Membership == MembershipTerminalPublishingV1 && state.Result == ResultReadyV1 {
		witnesses["result_first"] = true
	}
	if state.Membership == MembershipEventObservedV1 && state.Result == ResultReadyV1 {
		witnesses["event_before_claim"] = true
	}
	if state.Membership == MembershipEventReadyV1 && state.Result == ResultConsumedV1 {
		witnesses["claim_before_event"] = true
	}
	if state.Wait == WaitParkedV1 {
		witnesses["parked_wait"] = true
	}
	if state.Binding == BindingCompletionReadyV1 {
		witnesses["scope_io_completion"] = true
	}
	if state.Deadline == DeadlineFiredV1 {
		witnesses["deadline_fire"] = true
	}
	if state.Membership == MembershipEmptyV1 {
		witnesses["complete_teardown"] = true
	}
}

func requiredWitnessesV1() []string {
	return []string{
		"event_first",
		"result_first",
		"event_before_claim",
		"claim_before_event",
		"parked_wait",
		"scope_io_completion",
		"deadline_fire",
		"complete_teardown",
	}
}
