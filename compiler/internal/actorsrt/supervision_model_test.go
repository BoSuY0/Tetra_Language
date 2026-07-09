package actorsrt

import (
	"errors"
	"testing"
)

func TestActorCoreSupervisionLocalMonitor(t *testing.T) {
	model := NewLocalSupervisionModel(2)
	monitor, err := model.Monitor("supervisor", "worker")
	if err != nil {
		t.Fatalf("Monitor: %v", err)
	}
	if monitor.ID == 0 || monitor.Owner != "supervisor" || monitor.Target != "worker" {
		t.Fatalf("monitor = %+v", monitor)
	}
	report := model.Report()
	if !report.LocalOnly || report.DistributedClaim {
		t.Fatalf("report = %+v", report)
	}
}

func TestActorCoreSupervisionTerminalReason(t *testing.T) {
	model := NewLocalSupervisionModel(2)
	if _, err := model.Monitor("supervisor", "worker"); err != nil {
		t.Fatalf("Monitor: %v", err)
	}
	event, err := model.RecordTerminalReason("worker", ActorLifecycleExitedError, 42)
	if err != nil {
		t.Fatalf("RecordTerminalReason: %v", err)
	}
	if event.Target != "worker" || event.State != ActorLifecycleExitedError ||
		event.ReasonCode != 42 {
		t.Fatalf("event = %+v", event)
	}
}

func TestActorCoreSupervisionBoundedRestart(t *testing.T) {
	model := NewLocalSupervisionModel(2)
	for i := 0; i < 2; i++ {
		if err := model.RecordRestart("worker"); err != nil {
			t.Fatalf("RecordRestart %d: %v", i, err)
		}
	}
	err := model.RecordRestart("worker")
	if !errors.Is(err, ErrActorSupervisionRestartLimit) {
		t.Fatalf(
			"RecordRestart limit error = %v, want %v",
			err,
			ErrActorSupervisionRestartLimit,
		)
	}
}

func TestActorCoreSupervisionSystemLaneAccounting(t *testing.T) {
	model := NewLocalSupervisionModel(2)
	if _, err := model.Monitor("supervisor", "worker"); err != nil {
		t.Fatalf("Monitor: %v", err)
	}
	if _, err := model.RecordTerminalReason("worker", ActorLifecycleExitedError, 42); err != nil {
		t.Fatalf("RecordTerminalReason: %v", err)
	}
	report := model.Report()
	if report.SystemLaneEvents != 1 || report.SystemLaneBytes != systemEventSize {
		t.Fatalf("system lane report = %+v, want one system event", report)
	}
}

func TestActorCoreSupervisionNoDistributedClaim(t *testing.T) {
	model := NewLocalSupervisionModel(1)
	report := model.Report()
	if report.DistributedClaim {
		t.Fatalf("distributed supervision must remain a non-claim: %+v", report)
	}
	if err := ValidateLocalSupervisionReport(report); err != nil {
		t.Fatalf("ValidateLocalSupervisionReport: %v", err)
	}
}
