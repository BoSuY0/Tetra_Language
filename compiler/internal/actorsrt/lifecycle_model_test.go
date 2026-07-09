package actorsrt

import (
	"errors"
	"reflect"
	"testing"
)

func TestActorCoreLifecycleSpawnReadyRunExit(t *testing.T) {
	lifecycle := NewActorLifecycleModel(1, 7)
	if lifecycle.State != ActorLifecycleStarting {
		t.Fatalf("initial state = %q", lifecycle.State)
	}
	if err := lifecycle.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if err := lifecycle.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := lifecycle.ExitNormal(); err != nil {
		t.Fatalf("ExitNormal: %v", err)
	}
	if lifecycle.State != ActorLifecycleExitedNormal {
		t.Fatalf("state = %q", lifecycle.State)
	}
}

func TestActorCoreLifecycleErrorExit(t *testing.T) {
	lifecycle := NewActorLifecycleModel(1, 7)
	if err := lifecycle.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if err := lifecycle.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := lifecycle.ExitError(42); err != nil {
		t.Fatalf("ExitError: %v", err)
	}
	if lifecycle.State != ActorLifecycleExitedError || lifecycle.TerminalReason != 42 {
		t.Fatalf("lifecycle = %+v", lifecycle)
	}
}

func TestActorCoreLifecycleCancel(t *testing.T) {
	lifecycle := NewActorLifecycleModel(1, 7)
	if err := lifecycle.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if err := lifecycle.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if lifecycle.State != ActorLifecycleCanceled {
		t.Fatalf("state = %q", lifecycle.State)
	}
}

func TestActorCoreLifecycleClosedActorSendReject(t *testing.T) {
	lifecycle := NewActorLifecycleModel(1, 7)
	if err := lifecycle.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if err := lifecycle.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := lifecycle.ExitNormal(); err != nil {
		t.Fatalf("ExitNormal: %v", err)
	}
	err := lifecycle.ValidateNormalSend(7)
	if !errors.Is(err, ErrActorLifecycleClosed) {
		t.Fatalf(
			"ValidateNormalSend closed error = %v, want %v",
			err,
			ErrActorLifecycleClosed,
		)
	}
}

func TestActorCoreLifecycleStaleGenerationReject(t *testing.T) {
	lifecycle := NewActorLifecycleModel(1, 7)
	if err := lifecycle.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	err := lifecycle.ValidateNormalSend(6)
	if !errors.Is(err, ErrActorLifecycleStaleGeneration) {
		t.Fatalf(
			"ValidateNormalSend stale error = %v, want %v",
			err,
			ErrActorLifecycleStaleGeneration,
		)
	}
}

func TestActorCoreLifecycleDeterministicTrace(t *testing.T) {
	left := actorCoreLifecycleTrace(t)
	right := actorCoreLifecycleTrace(t)
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("traces differ:\nleft=%v\nright=%v", left, right)
	}
	want := []ActorLifecycleState{
		ActorLifecycleStarting,
		ActorLifecycleReady,
		ActorLifecycleRunning,
		ActorLifecycleExitedNormal,
	}
	if !reflect.DeepEqual(left, want) {
		t.Fatalf("trace = %v, want %v", left, want)
	}
}

func actorCoreLifecycleTrace(t *testing.T) []ActorLifecycleState {
	t.Helper()
	lifecycle := NewActorLifecycleModel(1, 7)
	if err := lifecycle.Ready(); err != nil {
		t.Fatalf("Ready: %v", err)
	}
	if err := lifecycle.Run(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := lifecycle.ExitNormal(); err != nil {
		t.Fatalf("ExitNormal: %v", err)
	}
	return lifecycle.Trace()
}
