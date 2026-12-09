package command

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestProtectedWrapperUsesThePinnedV2Model(t *testing.T) {
	id := protectedFixtureIdentity()
	id.Target = testallplan.FullPlatform
	approved, tree := strings.Repeat("c", 40), strings.Repeat("e", 40)
	contract := struct {
		Schema         string                   `json:"schema"`
		ApprovedCommit string                   `json:"approved_commit"`
		ApprovedTree   string                   `json:"approved_tree"`
		Profile        string                   `json:"profile"`
		Platform       string                   `json:"platform"`
		Obligations    []testallplan.Obligation `json:"obligations"`
		Revisions      []map[string]string      `json:"revisions"`
	}{
		Schema: "tetra.verify.test-all-contract.v1", ApprovedCommit: approved, ApprovedTree: tree,
		Profile: id.Profile, Platform: id.Target, Obligations: testallplan.FullObligations(),
		Revisions: []map[string]string{{"role": "oracle", "git_oid": strings.Repeat("a", 40)}},
	}
	raw := func(v any) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return append(data, '\n')
	}
	contractBytes := raw(contract)
	id.ContractSHA256 = fmt.Sprintf("%x", sha256.Sum256(contractBytes))
	plan := testallplan.Plan{
		Schema: testallplan.SchemaV2, Identity: id.shadowIdentity, Platform: id.Target,
		RequiredSteps: testallplan.FullStepIDs(), ContractSHA256: id.ContractSHA256,
	}
	planBytes := raw(plan)
	id.PlanSHA256 = fmt.Sprintf("%x", sha256.Sum256(planBytes))
	p, err := newProtectedWrapperExpected(id, 100, 200, approved, tree, planBytes, contractBytes)
	if err != nil || len(p.units) != 38 {
		t.Fatalf("expected 38 v2 wrapper units, got %d: %v", len(p.units), err)
	}
	host := p.units["host smoke linux-x64"]
	web := p.units["cross-target build smoke wasm32-web"]
	optional := p.units["performance report schema"]
	if host.Kind != testallplan.ResultRun || host.Target != "linux-x64" ||
		host.ArtifactName != "host-smoke.json" || host.InputSHA256 != plan.ContractSHA256 ||
		web.Kind != testallplan.ResultBuild || web.Target != "wasm32-web" ||
		web.ArtifactName != "wasm32-web-artifact-smoke.json" ||
		web.RevisionSHA256 == host.RevisionSHA256 || optional.ExceptionSHA256 != "" {
		t.Fatalf("incorrect obligation mapping: host=%+v web=%+v optional=%+v", host, web, optional)
	}
	wrongTarget := protectedFixtureEvent(web)
	wrongTarget.Target = "linux-x64"
	wrongArtifact := protectedFixtureEvent(host)
	wrongArtifact.ArtifactName = web.ArtifactName
	skip := protectedFixtureEvent(optional)
	skip.Outcome, skip.HasExit = "exception", false
	events := []protectedEvent{wrongTarget, wrongArtifact, skip}
	r := p.reconcile(id, events, nil, protectedFixtureArtifact)
	if r.Status != "incomplete" || r.Units[web.ID].State != "wrong_target" ||
		r.Units[host.ID].State != "missing_evidence" ||
		r.Units[optional.ID].State != "unapproved_exception" {
		t.Fatalf("invalid evidence satisfied a wrapper unit: %+v", r)
	}
	if _, err := newProtectedWrapperExpected(id, 100, 200, tree, approved,
		planBytes, contractBytes); err == nil {
		t.Fatal("candidate-chosen approved Git context was accepted")
	}
	changed := contract
	changed.Revisions = []map[string]string{{"role": "oracle", "git_oid": strings.Repeat("f", 40)}}
	if _, err := newProtectedWrapperExpected(id, 100, 200, approved, tree,
		planBytes, raw(changed)); err == nil {
		t.Fatal("same wrapper ID with a changed assertion revision was accepted")
	}
	plan.Schema = testallplan.SchemaV1
	legacy := raw(plan)
	legacyID := id
	legacyID.PlanSHA256 = fmt.Sprintf("%x", sha256.Sum256(legacy))
	if _, err := newProtectedWrapperExpected(legacyID, 100, 200, approved, tree,
		legacy, contractBytes); err == nil {
		t.Fatal("legacy plan could satisfy protected v2 wrapper")
	}
}
