package actorsrt

import (
	"errors"
	"fmt"
)

type ActorLifecycleState string

const (
	ActorLifecycleStarting     ActorLifecycleState = "starting"
	ActorLifecycleReady        ActorLifecycleState = "ready"
	ActorLifecycleRunning      ActorLifecycleState = "running"
	ActorLifecycleBlocked      ActorLifecycleState = "blocked"
	ActorLifecycleSleeping     ActorLifecycleState = "sleeping"
	ActorLifecycleWaiting      ActorLifecycleState = "waiting"
	ActorLifecycleStopping     ActorLifecycleState = "stopping"
	ActorLifecycleExitedNormal ActorLifecycleState = "exited_normal"
	ActorLifecycleExitedError  ActorLifecycleState = "exited_error"
	ActorLifecycleCanceled     ActorLifecycleState = "canceled"
	ActorLifecycleRestarting   ActorLifecycleState = "restarting"
	ActorLifecycleDead         ActorLifecycleState = "dead"
)

var (
	ErrActorLifecycleClosed          = errors.New("actor lifecycle: actor is closed")
	ErrActorLifecycleStaleGeneration = errors.New(
		"actor lifecycle: stale actor generation",
	)
)

type ActorLifecycleModel struct {
	Slot           uint16
	Generation     uint16
	State          ActorLifecycleState
	TerminalReason int
	trace          []ActorLifecycleState
}

func NewActorLifecycleModel(slot uint16, generation uint16) ActorLifecycleModel {
	model := ActorLifecycleModel{
		Slot:       slot,
		Generation: generation,
		State:      ActorLifecycleStarting,
	}
	model.trace = append(model.trace, model.State)
	return model
}

func (m *ActorLifecycleModel) Ready() error {
	return m.transition(ActorLifecycleReady, 0, ActorLifecycleStarting)
}

func (m *ActorLifecycleModel) Run() error {
	return m.transition(ActorLifecycleRunning, 0, ActorLifecycleReady)
}

func (m *ActorLifecycleModel) ExitNormal() error {
	return m.transition(
		ActorLifecycleExitedNormal,
		0,
		ActorLifecycleRunning,
		ActorLifecycleBlocked,
		ActorLifecycleWaiting,
		ActorLifecycleSleeping,
	)
}

func (m *ActorLifecycleModel) ExitError(reason int) error {
	return m.transition(
		ActorLifecycleExitedError,
		reason,
		ActorLifecycleRunning,
		ActorLifecycleBlocked,
		ActorLifecycleWaiting,
		ActorLifecycleSleeping,
	)
}

func (m *ActorLifecycleModel) Cancel() error {
	return m.transition(
		ActorLifecycleCanceled,
		0,
		ActorLifecycleStarting,
		ActorLifecycleReady,
		ActorLifecycleRunning,
		ActorLifecycleBlocked,
		ActorLifecycleWaiting,
		ActorLifecycleSleeping,
	)
}

func (m ActorLifecycleModel) ValidateNormalSend(generation uint16) error {
	if generation != m.Generation {
		return ErrActorLifecycleStaleGeneration
	}
	if !m.canReceiveNormalMessage() {
		return ErrActorLifecycleClosed
	}
	return nil
}

func (m ActorLifecycleModel) Trace() []ActorLifecycleState {
	return append([]ActorLifecycleState(nil), m.trace...)
}

func (m *ActorLifecycleModel) transition(
	next ActorLifecycleState,
	reason int,
	allowed ...ActorLifecycleState,
) error {
	if m == nil {
		return fmt.Errorf("actor lifecycle: nil model")
	}
	for _, state := range allowed {
		if m.State == state {
			m.State = next
			m.TerminalReason = reason
			m.trace = append(m.trace, next)
			return nil
		}
	}
	return fmt.Errorf("actor lifecycle: cannot transition from %q to %q", m.State, next)
}

func (m ActorLifecycleModel) canReceiveNormalMessage() bool {
	switch m.State {
	case ActorLifecycleStarting,
		ActorLifecycleReady,
		ActorLifecycleRunning,
		ActorLifecycleBlocked,
		ActorLifecycleSleeping,
		ActorLifecycleWaiting:
		return true
	default:
		return false
	}
}
