package actorsrt

import (
	"errors"
	"fmt"
	"strings"
)

const LocalSupervisionReportSchemaV1 = "tetra.actors.local-supervision.v1"

var ErrActorSupervisionRestartLimit = errors.New(
	"actor supervision: restart limit reached",
)

type LocalSupervisionModel struct {
	maxRestarts int
	nextMonitor int
	monitors    []LocalMonitor
	events      []LocalSupervisionEvent
	restarts    map[string]int
}

type LocalMonitor struct {
	ID     int
	Owner  string
	Target string
}

type LocalSupervisionEvent struct {
	Target     string
	State      ActorLifecycleState
	ReasonCode int
}

type LocalSupervisionReport struct {
	Schema           string `json:"schema"`
	LocalOnly        bool   `json:"local_only"`
	DistributedClaim bool   `json:"distributed_claim"`
	MonitorCount     int    `json:"monitor_count"`
	SystemLaneEvents int    `json:"system_lane_events"`
	SystemLaneBytes  int    `json:"system_lane_bytes"`
	MaxRestarts      int    `json:"max_restarts"`
}

func NewLocalSupervisionModel(maxRestarts int) *LocalSupervisionModel {
	if maxRestarts < 0 {
		maxRestarts = 0
	}
	return &LocalSupervisionModel{
		maxRestarts: maxRestarts,
		nextMonitor: 1,
		restarts:    map[string]int{},
	}
}

func (m *LocalSupervisionModel) Monitor(
	owner string,
	target string,
) (LocalMonitor, error) {
	if m == nil {
		return LocalMonitor{}, fmt.Errorf("actor supervision: nil model")
	}
	owner = cleanSupervisionActor(owner)
	target = cleanSupervisionActor(target)
	monitor := LocalMonitor{ID: m.nextMonitor, Owner: owner, Target: target}
	m.nextMonitor++
	m.monitors = append(m.monitors, monitor)
	return monitor, nil
}

func (m *LocalSupervisionModel) RecordTerminalReason(
	target string,
	state ActorLifecycleState,
	reasonCode int,
) (LocalSupervisionEvent, error) {
	if m == nil {
		return LocalSupervisionEvent{}, fmt.Errorf("actor supervision: nil model")
	}
	event := LocalSupervisionEvent{
		Target:     cleanSupervisionActor(target),
		State:      state,
		ReasonCode: reasonCode,
	}
	m.events = append(m.events, event)
	return event, nil
}

func (m *LocalSupervisionModel) RecordRestart(target string) error {
	if m == nil {
		return fmt.Errorf("actor supervision: nil model")
	}
	target = cleanSupervisionActor(target)
	if m.restarts[target] >= m.maxRestarts {
		return ErrActorSupervisionRestartLimit
	}
	m.restarts[target]++
	return nil
}

func (m *LocalSupervisionModel) Report() LocalSupervisionReport {
	if m == nil {
		return LocalSupervisionReport{
			Schema:    LocalSupervisionReportSchemaV1,
			LocalOnly: true,
		}
	}
	return LocalSupervisionReport{
		Schema:           LocalSupervisionReportSchemaV1,
		LocalOnly:        true,
		DistributedClaim: false,
		MonitorCount:     len(m.monitors),
		SystemLaneEvents: len(m.events),
		SystemLaneBytes:  len(m.events) * systemEventSize,
		MaxRestarts:      m.maxRestarts,
	}
}

func ValidateLocalSupervisionReport(report LocalSupervisionReport) error {
	if report.Schema != LocalSupervisionReportSchemaV1 {
		return fmt.Errorf("actor supervision: schema = %q", report.Schema)
	}
	if !report.LocalOnly {
		return fmt.Errorf("actor supervision: local_only must be true")
	}
	if report.DistributedClaim {
		return fmt.Errorf("actor supervision: distributed claim is forbidden")
	}
	if report.SystemLaneEvents < 0 || report.SystemLaneBytes < 0 {
		return fmt.Errorf("actor supervision: system lane counts must not be negative")
	}
	if report.SystemLaneBytes != report.SystemLaneEvents*systemEventSize {
		return fmt.Errorf(
			"actor supervision: system lane bytes do not match event count",
		)
	}
	return nil
}

func cleanSupervisionActor(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "actor"
	}
	return value
}
