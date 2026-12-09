package command

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var protectedTestPolicy = []byte("independently pinned synthetic policy")

func protectedFixtureUnit(id, kind string, exit int) protectedUnit {
	return protectedUnit{ID: id, Kind: kind, Target: "linux-amd64", ExitCode: exit,
		RevisionSHA256: strings.Repeat("b", 64), InputSHA256: strings.Repeat("c", 64)}
}

func protectedFixtureIdentity() protectedIdentity {
	return protectedIdentity{
		shadowIdentity: shadowIdentity{
			CandidateSHA: strings.Repeat("a", 40), CandidateTree: strings.Repeat("b", 40),
			AttemptID: "live-01", Profile: "separate.test-all-full", Mode: "full",
		},
		BaseSHA: strings.Repeat("c", 40), ObserverSHA: strings.Repeat("d", 40),
		Target: "linux-amd64", ContractSHA256: fmt.Sprintf("%x", sha256.Sum256(protectedTestPolicy)),
		EnvironmentSHA256: strings.Repeat("e", 64), PlanSHA256: strings.Repeat("f", 64),
		RepositoryID: 1, RunID: 2, JobID: 3, RunAttempt: 1,
	}
}

func newProtectedFixture(
	t *testing.T, id protectedIdentity, units ...protectedUnit,
) protectedExpected {
	t.Helper()
	expected, err := newProtectedExpected(id, 100, 200, protectedTestPolicy,
		func(raw []byte, profile, target string) ([]protectedUnit, error) {
			if !bytes.Equal(raw, protectedTestPolicy) || profile != id.Profile || target != id.Target {
				t.Fatalf("the wrong source, profile or target reached the protected policy reader")
			}
			return units, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return expected
}

func protectedFixtureEvent(u protectedUnit) protectedEvent {
	return protectedEvent{ID: u.ID, Kind: u.Kind, Target: u.Target, Outcome: "passed",
		ArtifactName:   u.ArtifactName,
		RevisionSHA256: u.RevisionSHA256, InputSHA256: u.InputSHA256,
		ArtifactSHA256: strings.Repeat("a", 64), Fresh: true,
		HasExit: true, ExitCode: u.ExitCode, StartMS: 110, EndMS: 120}
}

func protectedFixtureArtifact(protectedEvent) error { return nil }

func TestProtectedShadowPinsPolicyBeforeDerivingObligations(t *testing.T) {
	id := protectedFixtureIdentity()
	derive := func([]byte, string, string) ([]protectedUnit, error) {
		t.Fatal("unapproved policy bytes reached the decoder")
		return nil, nil
	}
	_, err := newProtectedExpected(id, 100, 200, []byte("candidate policy"), derive)
	if err == nil || !strings.Contains(err.Error(), "protected pin") {
		t.Fatalf("unpinned policy: %v", err)
	}
	u := protectedFixtureUnit("case", "run", 0)
	for _, units := range [][]protectedUnit{nil, {u, u}, {{ID: "runtime", Kind: "build"}}} {
		derive := func([]byte, string, string) ([]protectedUnit, error) { return units, nil }
		if _, err := newProtectedExpected(id, 100, 200, protectedTestPolicy, derive); err == nil {
			t.Fatalf("invalid obligations were accepted: %+v", units)
		}
	}
}

func TestProtectedShadowBindsProviderContextBeforeConsideringFailures(t *testing.T) {
	id := protectedFixtureIdentity()
	unit := protectedFixtureUnit("runtime", "run", 0)
	p := newProtectedFixture(t, id, unit)
	failure := protectedFixtureEvent(unit)
	failure.Outcome, failure.ExitCode = "failed", 1
	for _, tc := range []struct {
		name   string
		change func(*protectedIdentity)
	}{
		{"repository", func(id *protectedIdentity) { id.RepositoryID++ }},
		{"run", func(id *protectedIdentity) { id.RunID++ }},
		{"job", func(id *protectedIdentity) { id.JobID++ }},
		{"provider attempt", func(id *protectedIdentity) { id.RunAttempt++ }},
		{"attempt", func(id *protectedIdentity) { id.AttemptID = "old-01" }},
		{"tree", func(id *protectedIdentity) { id.CandidateTree = strings.Repeat("a", 40) }},
		{"base", func(id *protectedIdentity) { id.BaseSHA = strings.Repeat("a", 40) }},
		{"candidate", func(id *protectedIdentity) { id.CandidateSHA = strings.Repeat("b", 40) }},
		{"target", func(id *protectedIdentity) { id.Target = "windows-amd64" }},
		{"profile", func(id *protectedIdentity) { id.Profile = "separate.test-all-quick" }},
		{"observer", func(id *protectedIdentity) { id.ObserverSHA = strings.Repeat("b", 40) }},
		{"contract", func(id *protectedIdentity) { id.ContractSHA256 = strings.Repeat("b", 64) }},
		{"plan", func(id *protectedIdentity) { id.PlanSHA256 = strings.Repeat("b", 64) }},
		{"environment", func(id *protectedIdentity) { id.EnvironmentSHA256 = strings.Repeat("a", 64) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := id
			tc.change(&got)
			r := p.reconcile(got, nil, &failure, protectedFixtureArtifact)
			if r.Bound || r.Status != "incomplete" || len(r.Units) != 0 || r.FirstMS != nil {
				t.Fatalf("mismatched evidence received a verdict: %+v", r)
			}
		})
	}
}

func TestProtectedShadowEvidenceDoesNotPromoteExceptionsOrMissingRecords(t *testing.T) {
	id := protectedFixtureIdentity()
	u := protectedFixtureUnit("runtime", "run", 0)
	u.ExceptionSHA256 = strings.Repeat("d", 64)
	p := newProtectedFixture(t, id, u)
	for _, tc := range []struct {
		name, status, state string
		change              func(*protectedEvent)
	}{
		{"fresh", "passed", "passed", func(_ *protectedEvent) {}},
		{"absent", "incomplete", "missing", nil},
		{"fixture replaced", "incomplete", "wrong_revision",
			func(e *protectedEvent) { e.InputSHA256 = strings.Repeat("d", 64) }},
		{"assertion revision changed", "incomplete", "wrong_revision",
			func(e *protectedEvent) { e.RevisionSHA256 = strings.Repeat("d", 64) }},
		{"stale", "incomplete", "stale_or_unobserved", func(e *protectedEvent) { e.StartMS = 99 }},
		{"late", "incomplete", "stale_or_unobserved", func(e *protectedEvent) { e.EndMS = 201 }},
		{"cached", "incomplete", "stale_or_unobserved", func(e *protectedEvent) { e.Fresh = false }},
		{"build only", "incomplete", "build_only", func(e *protectedEvent) { e.Kind = "build" }},
		{"missing exit", "incomplete", "missing_exit", func(e *protectedEvent) { e.HasExit = false }},
		{"wrong exit despite pass label", "failed", "failed",
			func(e *protectedEvent) { e.ExitCode = 1 }},
		{"no proof bytes", "incomplete", "missing_evidence",
			func(e *protectedEvent) { e.ArtifactSHA256 = "" }},
		{"skip", "incomplete", "not_covered", func(e *protectedEvent) { e.Outcome = "skipped" }},
		{"unselected", "incomplete", "not_covered", func(e *protectedEvent) {
			e.Outcome, e.HasExit, e.Fresh, e.ArtifactSHA256 = "uncovered", false, false, ""
		}},
		{"approved exception", "with_exceptions", "approved_exception", func(e *protectedEvent) {
			e.Outcome, e.HasExit, e.ExceptionSHA256 = "exception", false, u.ExceptionSHA256
		}},
		{"new exception", "incomplete", "unapproved_exception", func(e *protectedEvent) {
			e.Outcome, e.HasExit, e.ExceptionSHA256 = "exception", false, e.ArtifactSHA256
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events []protectedEvent
			if tc.change != nil {
				e := protectedFixtureEvent(u)
				tc.change(&e)
				events = append(events, e)
			}
			r := p.reconcile(id, events, nil, protectedFixtureArtifact)
			if r.Status != tc.status || r.Units[u.ID].State != tc.state ||
				(r.FirstMS != nil) != (tc.status == "passed" || tc.status == "failed") {
				t.Fatalf("unexpected evidence result: %+v", r)
			}
		})
	}
	rejection := protectedFixtureUnit("reject", "rejection", 2)
	rp := newProtectedFixture(t, id, rejection)
	event := protectedFixtureEvent(rejection)
	r := rp.reconcile(id, []protectedEvent{event}, nil, protectedFixtureArtifact)
	if r.Status != "passed" {
		t.Fatalf("expected rejection was not recognized: %+v", r)
	}
	refuse := func(protectedEvent) error { return errors.New("artifact digest mismatch") }
	if r := rp.reconcile(id, []protectedEvent{event}, nil, refuse); r.Status != "incomplete" {
		t.Fatalf("unverified artifact counted: %+v", r)
	}
}

func TestProtectedShadowRetainsRequiredFailureDespiteLossAndDuplicates(t *testing.T) {
	id := protectedFixtureIdentity()
	a, b := protectedFixtureUnit("a", "run", 0), protectedFixtureUnit("b", "run", 0)
	p := newProtectedFixture(t, id, a, b)
	failure := protectedFixtureEvent(a)
	failure.Outcome, failure.ExitCode, failure.ArtifactSHA256 = "failed", 1, ""
	pass := protectedFixtureEvent(a)
	pass.EndMS = 150
	lost := p.reconcile(id, nil, &failure, nil)
	if lost.Status != "failed" || lost.Units[b.ID].State != "missing" ||
		lost.FirstMS == nil || *lost.FirstMS != 20 {
		t.Fatalf("required failure lost with missing artifacts: %+v", lost)
	}
	events := []protectedEvent{pass, pass, failure}
	r := p.reconcile(id, events, nil, protectedFixtureArtifact)
	slices.Reverse(events)
	reversed := p.reconcile(id, events, nil, protectedFixtureArtifact)
	if r.Status != "failed" || !r.Units[a.ID].Conflict || !reflect.DeepEqual(r, reversed) {
		t.Fatalf("delivery order rewrote a required failure: %+v vs %+v", r, reversed)
	}
	otherPass := protectedFixtureEvent(b)
	redelivery := []protectedEvent{pass, pass, otherPass}
	idempotent := p.reconcile(id, redelivery, nil, protectedFixtureArtifact)
	if idempotent.Status != "passed" || idempotent.Units[a.ID].Conflict {
		t.Fatalf("identical redelivery was not idempotent: %+v", idempotent)
	}
	for _, unknown := range []string{"extra-b", "extra-a"} {
		event := protectedFixtureEvent(a)
		event.ID = unknown
		events = append(events, event)
	}
	extra := p.reconcile(id, events, nil, protectedFixtureArtifact)
	if !slices.Equal(extra.Unexpected, []string{"extra-a", "extra-b"}) || extra.Status != "failed" {
		t.Fatalf("unknown units changed a known result: %+v", extra)
	}
}

func TestProtectedShadowComparesSameTreeRostersAndMissedSignals(t *testing.T) {
	id := protectedFixtureIdentity()
	a, b := protectedFixtureUnit("a", "run", 0), protectedFixtureUnit("b", "run", 0)
	c := protectedFixtureUnit("c", "build", 0)
	aFail, bPass := protectedFixtureEvent(a), protectedFixtureEvent(b)
	aFail.Outcome, aFail.ExitCode = "failed", 1
	base := newProtectedFixture(t, id, b, a)
	control := base.reconcile(id, []protectedEvent{bPass, aFail}, nil, protectedFixtureArtifact)
	nextID := id
	nextID.AttemptID, nextID.Profile, nextID.Mode = "other", "advisory-quick", "advisory"
	nextID.JobID++
	next := newProtectedFixture(t, nextID, a, c)
	cPass := protectedFixtureEvent(c)
	cPass.EndMS = 112
	candidate := next.reconcile(nextID, []protectedEvent{cPass}, nil, protectedFixtureArtifact)
	r := compareProtectedRuns(control, candidate)
	if !r.Comparable || !slices.Equal(r.Missing, []string{"a", "b"}) ||
		!slices.Equal(r.Added, []string{"c"}) || !slices.Equal(r.Different, []string{"a"}) ||
		!slices.Equal(r.MissedFailures, []string{"a"}) || r.ControlFirstMS == nil ||
		*r.ControlFirstMS != 20 || r.CandidateFirstMS == nil || *r.CandidateFirstMS != 12 {
		t.Fatalf("unexpected comparison: %+v", r)
	}
	for _, change := range []func(*protectedIdentity){
		func(i *protectedIdentity) { i.CandidateTree = strings.Repeat("c", 40) },
		func(i *protectedIdentity) { i.Target = "macos-arm64" },
		func(i *protectedIdentity) { i.EnvironmentSHA256 = strings.Repeat("c", 64) },
	} {
		other := nextID
		change(&other)
		p := newProtectedFixture(t, other, c)
		otherRun := p.reconcile(other, []protectedEvent{cPass}, nil, protectedFixtureArtifact)
		if r := compareProtectedRuns(control, otherRun); r.Comparable {
			t.Fatalf("unlike contexts were compared: %+v", r)
		}
	}
}
