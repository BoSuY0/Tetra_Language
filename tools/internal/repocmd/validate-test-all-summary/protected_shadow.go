package command

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"slices"
	"strings"

	"tetra_language/tools/internal/verify/testallplan"
)

type protectedIdentity struct {
	shadowIdentity
	BaseSHA, Target, ObserverSHA                  string
	ContractSHA256, PlanSHA256, EnvironmentSHA256 string
	RepositoryID, RunID, JobID, RunAttempt        uint64
}

type protectedUnit struct {
	ID, Kind, Target, ArtifactName               string
	RevisionSHA256, InputSHA256, ExceptionSHA256 string
	ExitCode                                     int
}

type protectedExpected struct {
	identity          protectedIdentity
	startMS, cutoffMS int64
	units             map[string]protectedUnit
}

type protectedEvent struct {
	ID, Kind, Target, ArtifactName                               string
	RevisionSHA256, InputSHA256, ArtifactSHA256, ExceptionSHA256 string
	Outcome                                                      string
	Fresh, HasExit                                               bool
	ExitCode                                                     int
	StartMS, EndMS                                               int64
}

type protectedAttemptReport struct {
	identity   protectedIdentity
	Bound      bool
	Status     string
	Units      map[string]protectedUnitReport
	Unexpected []string
	FirstMS    *int64
}

type protectedUnitReport struct {
	State    string
	Observed bool
	Conflict bool
	Unit     protectedUnit
}

func protectedSHA256(sum string) bool {
	return len(sum) == 64 && gitObjectID.MatchString(sum)
}

func newProtectedExpected(identity protectedIdentity, startMS, cutoffMS int64, contract []byte,
	derive func([]byte, string, string) ([]protectedUnit, error),
) (protectedExpected, error) {
	if identity.RepositoryID == 0 || identity.RunID == 0 || identity.JobID == 0 ||
		identity.RunAttempt == 0 || identity.Profile == "" || identity.Mode == "" ||
		!shadowAttemptID.MatchString(identity.Target) ||
		!shadowAttemptID.MatchString(identity.AttemptID) ||
		!gitObjectID.MatchString(identity.CandidateSHA) ||
		!gitObjectID.MatchString(identity.CandidateTree) ||
		!gitObjectID.MatchString(identity.BaseSHA) || !gitObjectID.MatchString(identity.ObserverSHA) ||
		len(identity.CandidateSHA) != len(identity.CandidateTree) ||
		len(identity.CandidateSHA) != len(identity.BaseSHA) ||
		!protectedSHA256(identity.PlanSHA256) || !protectedSHA256(identity.EnvironmentSHA256) ||
		startMS <= 0 || cutoffMS <= startMS {
		return protectedExpected{}, fmt.Errorf("protected run identity or observation window is invalid")
	}
	if identity.ContractSHA256 != fmt.Sprintf("%x", sha256.Sum256(contract)) || derive == nil {
		return protectedExpected{}, fmt.Errorf("approved contract bytes do not match the protected pin")
	}
	units, err := derive(contract, identity.Profile, identity.Target)
	if err != nil {
		return protectedExpected{}, err
	}
	if len(units) == 0 {
		return protectedExpected{}, fmt.Errorf("protected contract selected no required obligations")
	}
	expected := protectedExpected{identity, startMS, cutoffMS, make(map[string]protectedUnit)}
	for _, unit := range units {
		if strings.TrimSpace(unit.ID) != unit.ID || unit.ID == "" ||
			expected.units[unit.ID].ID != "" || !shadowAttemptID.MatchString(unit.Target) ||
			!protectedSHA256(unit.RevisionSHA256) || !protectedSHA256(unit.InputSHA256) ||
			(unit.ExceptionSHA256 != "" && !protectedSHA256(unit.ExceptionSHA256)) ||
			(unit.Kind != testallplan.ResultRun && unit.Kind != testallplan.ResultBuild &&
				unit.Kind != testallplan.ResultGate && unit.Kind != "rejection") ||
			unit.ExitCode < 0 || unit.ExitCode > 255 ||
			(unit.Kind == "rejection") != (unit.ExitCode != 0) {
			return protectedExpected{}, fmt.Errorf("invalid or duplicate required obligation %q", unit.ID)
		}
		expected.units[unit.ID] = unit
	}
	return expected, nil
}

func (p protectedExpected) reconcile(actual protectedIdentity, events []protectedEvent,
	retainedFailure *protectedEvent, verifyArtifact func(protectedEvent) error,
) protectedAttemptReport {
	report := protectedAttemptReport{identity: p.identity, Status: "incomplete"}
	if actual != p.identity || len(p.units) == 0 {
		return report
	}
	report.Bound = true
	report.Units = make(map[string]protectedUnitReport, len(p.units))
	seen := make(map[string]protectedEvent)
	unexpected := make(map[string]bool)
	failed, incomplete, exception := false, false, false
	for id, unit := range p.units {
		report.Units[id] = protectedUnitReport{State: "missing", Unit: unit}
	}
	first := func(e protectedEvent) {
		if elapsed := e.EndMS - p.startMS; report.FirstMS == nil || elapsed < *report.FirstMS {
			report.FirstMS = &elapsed
		}
	}
	for _, event := range events {
		result, ok := report.Units[event.ID]
		if !ok {
			unexpected[event.ID] = true
			continue
		}
		if previous, ok := seen[event.ID]; ok {
			if previous == event {
				continue
			}
			result.Conflict = true
		} else {
			seen[event.ID] = event
		}
		state := p.classify(result.Unit, event, verifyArtifact)
		result.Observed = true
		switch {
		case state == "failed":
			result.State = state
			first(event)
		case result.State == "failed":
		case result.Conflict:
			result.State = "conflict"
		default:
			result.State = state
		}
		report.Units[event.ID] = result
	}
	if retainedFailure != nil {
		e := *retainedFailure
		r, ok := report.Units[e.ID]
		if ok && p.classify(r.Unit, e, nil) == "failed" {
			r.State, r.Observed = "failed", true
			report.Units[e.ID] = r
			first(e)
		} else {
			incomplete = true
		}
	}
	for id, result := range report.Units {
		switch result.State {
		case "failed":
			failed = true
		case "passed":
			first(seen[id])
		case "approved_exception":
			exception = true
		default:
			incomplete = true
		}
	}
	report.Unexpected = slices.Sorted(maps.Keys(unexpected))
	switch {
	case failed:
		report.Status = "failed"
	case incomplete || len(report.Unexpected) != 0:
	case exception:
		report.Status = "with_exceptions"
	default:
		report.Status = "passed"
	}
	return report
}

func (p protectedExpected) classify(unit protectedUnit, event protectedEvent,
	verifyArtifact func(protectedEvent) error,
) string {
	if event.RevisionSHA256 == "" || event.InputSHA256 == "" {
		return "unbound_revision"
	}
	if event.RevisionSHA256 != unit.RevisionSHA256 || event.InputSHA256 != unit.InputSHA256 {
		return "wrong_revision"
	}
	if event.Target != unit.Target {
		return "wrong_target"
	}
	if event.Outcome == "uncovered" && !event.HasExit && event.ArtifactSHA256 == "" &&
		event.ExceptionSHA256 == "" {
		return "not_covered"
	}
	if !event.Fresh || event.StartMS < p.startMS || event.EndMS < event.StartMS ||
		event.EndMS > p.cutoffMS {
		return "stale_or_unobserved"
	}
	if event.Outcome == "exception" {
		if unit.ExceptionSHA256 != "" && event.ExceptionSHA256 == unit.ExceptionSHA256 &&
			event.Kind == unit.Kind && !event.HasExit {
			return "approved_exception"
		}
		return "unapproved_exception"
	}
	if event.ExceptionSHA256 != "" {
		return "conflict"
	}
	if event.Kind != unit.Kind {
		if event.Kind == testallplan.ResultBuild && unit.Kind == testallplan.ResultRun {
			return "build_only"
		}
		return "wrong_kind"
	}
	if !event.HasExit || event.ExitCode < 0 || event.ExitCode > 255 {
		return "missing_exit"
	}
	switch event.Outcome {
	case "failed":
		return "failed"
	case "passed":
		if event.ExitCode != unit.ExitCode {
			return "failed"
		}
		if (unit.ArtifactName == "" || event.ArtifactName == unit.ArtifactName) &&
			protectedSHA256(event.ArtifactSHA256) && verifyArtifact != nil &&
			verifyArtifact(event) == nil {
			return "passed"
		}
		return "missing_evidence"
	default:
		return "not_covered"
	}
}

type protectedComparison struct {
	Comparable                                bool
	Missing, Added, Different, MissedFailures []string
	ControlFirstMS, CandidateFirstMS          *int64
}

func compareProtectedRuns(control, candidate protectedAttemptReport) protectedComparison {
	a, b := control.identity, candidate.identity
	if !control.Bound || !candidate.Bound || a.RepositoryID != b.RepositoryID ||
		a.CandidateSHA != b.CandidateSHA || a.CandidateTree != b.CandidateTree ||
		a.BaseSHA != b.BaseSHA || a.Target != b.Target || a.ContractSHA256 != b.ContractSHA256 ||
		a.EnvironmentSHA256 != b.EnvironmentSHA256 {
		return protectedComparison{}
	}
	result := protectedComparison{Comparable: true,
		ControlFirstMS: control.FirstMS, CandidateFirstMS: candidate.FirstMS}
	for _, id := range slices.Sorted(maps.Keys(control.Units)) {
		old := control.Units[id]
		next, found := candidate.Units[id]
		if old.Observed && (!found || !next.Observed) {
			result.Missing = append(result.Missing, id)
		}
		if found && (old.Unit != next.Unit || old.State != next.State ||
			old.Conflict != next.Conflict) {
			result.Different = append(result.Different, id)
		}
		if old.State == "failed" && (!found || next.Unit != old.Unit || next.State != "failed") {
			result.MissedFailures = append(result.MissedFailures, id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(candidate.Units)) {
		next := candidate.Units[id]
		if next.Observed && !control.Units[id].Observed {
			result.Added = append(result.Added, id)
		}
	}
	return result
}
