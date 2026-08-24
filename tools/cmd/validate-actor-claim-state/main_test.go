package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
)

func TestCanonicalActorClaimGuardIsExactAndCurrentlyBlocked(t *testing.T) {
	root := actorClaimRepoRoot(t)
	contract, err := loadAndValidateClaimGuard(root, canonicalClaimGuardPath)
	if err != nil {
		t.Fatalf("canonical claim guard rejected: %v", err)
	}

	state, err := evaluateClaimState(contract, claimSnapshot{})
	if err != nil {
		t.Fatalf("evaluate empty current state: %v", err)
	}
	if state.PromotionEligible || state.State != claimStateBlocked {
		t.Fatalf("empty current state = %#v, want blocked", state)
	}
	if len(state.Blockers) != len(contract.RequiredReports)+1 {
		t.Fatalf(
			"blocker count = %d, want %d",
			len(state.Blockers),
			len(contract.RequiredReports)+1,
		)
	}
	for index, report := range contract.RequiredReports {
		want := "FINAL_REPORT_MISSING:" + report.Locator
		if state.Blockers[index] != want {
			t.Fatalf("blocker[%d] = %q, want %q", index, state.Blockers[index], want)
		}
	}
	if got := state.Blockers[len(state.Blockers)-1]; got != "FINAL_VERDICT_ABSENT" {
		t.Fatalf("last blocker = %q, want FINAL_VERDICT_ABSENT", got)
	}
}

func TestActorClaimGuardAcceptsOnlyCompleteCurrentAcceptedState(t *testing.T) {
	contract := expectedClaimGuard()
	snapshot := completeActorClaimSnapshot(t, contract)

	state, err := evaluateClaimState(contract, snapshot)
	if err != nil {
		t.Fatalf("complete current state rejected: %v", err)
	}
	if !state.PromotionEligible || state.State != claimStateReady || len(state.Blockers) != 0 {
		t.Fatalf("complete current state = %#v, want ready", state)
	}
}

func TestActorClaimGuardRejectsMissingReport(t *testing.T) {
	contract := expectedClaimGuard()
	snapshot := completeActorClaimSnapshot(t, contract)
	missing := contract.RequiredReports[4].Locator
	delete(snapshot.Reports, missing)
	delete(snapshot.Accepted, missing)

	assertActorClaimBlocked(t, contract, snapshot, "FINAL_REPORT_MISSING:"+missing)
}

func TestActorClaimGuardRejectsForgedOwnerAndFoundationSubstitution(t *testing.T) {
	contract := expectedClaimGuard()
	for _, taskID := range []string{"V1-060", "V1-000"} {
		t.Run(taskID, func(t *testing.T) {
			snapshot := completeActorClaimSnapshot(t, contract)
			locator := contract.RequiredReports[0].Locator
			observation := snapshot.Reports[locator]
			observation.Envelope.TaskID = taskID
			observation.Raw = sealActorEnvelope(t, observation.Envelope)
			snapshot.Reports[locator] = observation
			snapshot.Accepted[locator] = acceptedClaimReport{
				EnvelopeSHA256:      digestActorBytes(observation.Raw),
				DomainVerdictSHA256: strings.Repeat("d", 64),
				SealVerdictSHA256:   strings.Repeat("e", 64),
				Status:              acceptedEvidenceStatus,
			}
			assertActorClaimBlocked(t, contract, snapshot, "FINAL_REPORT_OWNER_MISMATCH:"+locator)
		})
	}
}

func TestActorClaimGuardRejectsStaleReport(t *testing.T) {
	contract := expectedClaimGuard()
	snapshot := completeActorClaimSnapshot(t, contract)
	locator := contract.RequiredReports[1].Locator
	observation := snapshot.Reports[locator]
	observation.Envelope.SourceCommit = strings.Repeat("9", 40)
	observation.Raw = sealActorEnvelope(t, observation.Envelope)
	snapshot.Reports[locator] = observation
	snapshot.Accepted[locator] = acceptedClaimReport{
		EnvelopeSHA256:      digestActorBytes(observation.Raw),
		DomainVerdictSHA256: strings.Repeat("d", 64),
		SealVerdictSHA256:   strings.Repeat("e", 64),
		Status:              acceptedEvidenceStatus,
	}
	assertActorClaimBlocked(t, contract, snapshot, "FINAL_REPORT_STALE:"+locator)
}

func TestActorClaimGuardRejectsUnacceptedAndForgedAcceptance(t *testing.T) {
	contract := expectedClaimGuard()
	locator := contract.RequiredReports[2].Locator

	snapshot := completeActorClaimSnapshot(t, contract)
	delete(snapshot.Accepted, locator)
	assertActorClaimBlocked(t, contract, snapshot, "FINAL_REPORT_NOT_EVIDENCE_ACCEPTED:"+locator)

	snapshot = completeActorClaimSnapshot(t, contract)
	entry := snapshot.Accepted[locator]
	entry.EnvelopeSHA256 = strings.Repeat("f", 64)
	snapshot.Accepted[locator] = entry
	assertActorClaimBlocked(
		t,
		contract,
		snapshot,
		"FINAL_REPORT_ACCEPTANCE_DIGEST_MISMATCH:"+locator,
	)
}

func TestActorClaimGuardRejectsWrongOrManifestForgedVerdict(t *testing.T) {
	contract := expectedClaimGuard()
	snapshot := completeActorClaimSnapshot(t, contract)
	snapshot.ObservedFinalVerdict = "NEAR_READY_WITH_BLOCKERS"
	assertActorClaimBlocked(t, contract, snapshot, "FINAL_VERDICT_MISMATCH")

	contract.RequiredFinalVerdict = "NEAR_READY_WITH_BLOCKERS"
	if err := validateClaimGuardShape(contract); err == nil ||
		!strings.Contains(err.Error(), "required_final_verdict") {
		t.Fatalf("forged expected verdict error = %v", err)
	}
}

func TestActorClaimGuardIgnoresManifestStatusAsPromotionEvidence(t *testing.T) {
	contract := expectedClaimGuard()
	state, err := evaluateClaimState(contract, claimSnapshot{
		ManifestStatusHints: map[string]string{
			"production_multithreaded_scheduler": "current_scoped",
			"strict_aggregate_release_gate":      "current_scoped",
		},
		ObservedFinalVerdict: contract.RequiredFinalVerdict,
	})
	if err != nil {
		t.Fatal(err)
	}
	if state.PromotionEligible {
		t.Fatalf("manifest status hints promoted an evidence-free Actor state")
	}
	if !containsActorString(
		state.Blockers,
		"FINAL_REPORT_MISSING:"+contract.RequiredReports[0].Locator,
	) {
		t.Fatalf("missing report blocker absent: %#v", state.Blockers)
	}
}

func TestActorClaimGuardRejectsArtifactHashSubstitution(t *testing.T) {
	contract := expectedClaimGuard()
	snapshot := completeActorClaimSnapshot(t, contract)
	locator := actorArtifactHashesLocator
	artifact := snapshot.Reports[locator]
	artifact.Raw = []byte(`{"schema":"forged"}`)
	snapshot.Reports[locator] = artifact
	entry := snapshot.Accepted[locator]
	entry.EnvelopeSHA256 = digestActorBytes(artifact.Raw)
	snapshot.Accepted[locator] = entry

	assertActorClaimBlocked(
		t,
		contract,
		snapshot,
		"FINAL_REPORT_ARTIFACT_HASH_BINDING_MISMATCH:"+locator,
	)
}

func TestActorClaimGuardRejectsExtraReportAndAcceptanceRows(t *testing.T) {
	contract := expectedClaimGuard()
	snapshot := completeActorClaimSnapshot(t, contract)
	snapshot.Reports["reports/v1_0/actors/actor-runtime-foundation.json"] = claimReportObservation{
		Raw: []byte(`{}`),
	}
	assertActorClaimBlocked(
		t,
		contract,
		snapshot,
		"UNDECLARED_FINAL_REPORT:reports/v1_0/actors/actor-runtime-foundation.json",
	)

	snapshot = completeActorClaimSnapshot(t, contract)
	snapshot.Accepted["reports/v1_0/actors/extra.json"] = acceptedClaimReport{
		EnvelopeSHA256: strings.Repeat("a", 64), DomainVerdictSHA256: strings.Repeat("b", 64),
		SealVerdictSHA256: strings.Repeat("c", 64), Status: acceptedEvidenceStatus,
	}
	assertActorClaimBlocked(
		t,
		contract,
		snapshot,
		"UNDECLARED_ACCEPTANCE:reports/v1_0/actors/extra.json",
	)
}

func TestActorClaimGuardNegativeCorpusIsClosed(t *testing.T) {
	count, err := runClaimNegativeFixtures(expectedClaimGuard())
	if err != nil {
		t.Fatalf("negative fixture corpus failed: %v", err)
	}
	if count != claimNegativeFixtureCount {
		t.Fatalf("negative fixture count = %d, want %d", count, claimNegativeFixtureCount)
	}
}

func completeActorClaimSnapshot(t *testing.T, contract claimGuardContract) claimSnapshot {
	t.Helper()
	commit := strings.Repeat("a", 40)
	tree := strings.Repeat("b", 64)
	snapshot := claimSnapshot{
		CandidateCommit:      commit,
		CandidateTreeSHA256:  tree,
		ObservedFinalVerdict: contract.RequiredFinalVerdict,
		Reports: make(
			map[string]claimReportObservation,
			len(contract.RequiredReports),
		),
		Accepted: make(map[string]acceptedClaimReport, len(contract.RequiredReports)),
	}
	for _, report := range contract.RequiredReports {
		if report.ContentKind == claimContentArtifactHashManifest {
			raw := []byte(
				`{"artifacts":[],"root":"reports/v1_0/actors","schema":"tetra.release-artifact-hashes.v1alpha1"}`,
			)
			snapshot.Reports[report.Locator] = claimReportObservation{Raw: raw}
			snapshot.Accepted[report.Locator] = acceptedClaimReport{
				EnvelopeSHA256:      digestActorBytes(raw),
				DomainVerdictSHA256: strings.Repeat("d", 64),
				SealVerdictSHA256:   strings.Repeat("e", 64),
				Status:              acceptedEvidenceStatus,
			}
			continue
		}
		document := envelope.Document{
			Schema: envelope.SchemaID, TaskID: report.OwnerTaskID,
			RunID:        strings.ToLower(report.OwnerTaskID) + "-fixture",
			SourceCommit: commit, SourceTreeSHA256: tree, SourceWorktreeClean: true,
			ScopedInputRootSHA256: strings.Repeat("1", 64),
			ProducerIdentity:      report.ProducerIdentity,
			Argv:                  []string{"capture-task-evidence", "--task", report.OwnerTaskID},
			EnvironmentBindings: []envelope.DigestBinding{
				{ID: "raw-evidence-root", SHA256: strings.Repeat("2", 64)},
			},
			DecisionBindings: []envelope.DigestBinding{
				{ID: "task-semantic-sha256", SHA256: strings.Repeat("3", 64)},
			},
			ABIBindings: []envelope.DigestBinding{
				{ID: "proof-contract-sha256", SHA256: strings.Repeat("4", 64)},
			},
			SchemaBindings: []envelope.DigestBinding{
				{ID: "evidence-contract-registry", SHA256: strings.Repeat("5", 64)},
			},
			ToolchainBindings: []envelope.DigestBinding{
				{ID: "capture-task-evidence-executable", SHA256: strings.Repeat("6", 64)},
			},
			ProfileBindings: []envelope.DigestBinding{
				{ID: "evidence-class:technical", SHA256: strings.Repeat("7", 64)},
			},
			Outputs: []envelope.OutputDigest{
				{
					Locator:  "fixture/" + strings.ToLower(report.ID) + ".json",
					Kind:     "FILE",
					BytesU64: "1",
					SHA256:   strings.Repeat("8", 64),
				},
			},
			ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: strings.Repeat("9", 64),
			Verdict: "PASS", Nonclaims: []string{"NO_RELEASE_OR_PROMOTION_AUTHORITY"},
			EnvelopeRootSHA256: strings.Repeat("0", 64),
		}
		if report.Locator == actorFinalReadinessLocator {
			artifact := snapshot.Reports[actorArtifactHashesLocator]
			document.Outputs = []envelope.OutputDigest{{
				Locator: actorArtifactHashesLocator, Kind: "FILE",
				BytesU64: strconv.Itoa(len(artifact.Raw)), SHA256: digestActorBytes(artifact.Raw),
			}}
		}
		raw := sealActorEnvelope(t, document)
		snapshot.Reports[report.Locator] = claimReportObservation{Envelope: document, Raw: raw}
		snapshot.Accepted[report.Locator] = acceptedClaimReport{
			EnvelopeSHA256:      digestActorBytes(raw),
			DomainVerdictSHA256: strings.Repeat("d", 64),
			SealVerdictSHA256:   strings.Repeat("e", 64),
			Status:              acceptedEvidenceStatus,
		}
	}
	return snapshot
}

func sealActorEnvelope(t *testing.T, document envelope.Document) []byte {
	t.Helper()
	raw, err := envelope.SealRoot(document)
	if err != nil {
		t.Fatalf("seal fixture envelope: %v", err)
	}
	return raw
}

func assertActorClaimBlocked(
	t *testing.T,
	contract claimGuardContract,
	snapshot claimSnapshot,
	want string,
) {
	t.Helper()
	state, err := evaluateClaimState(contract, snapshot)
	if err != nil {
		t.Fatalf("evaluate claim state: %v", err)
	}
	if state.PromotionEligible || state.State != claimStateBlocked {
		t.Fatalf("state = %#v, want blocked", state)
	}
	if !containsActorString(state.Blockers, want) {
		t.Fatalf("blockers = %#v, want %q", state.Blockers, want)
	}
}

func actorClaimRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("repository root not found")
		}
		dir = parent
	}
}

func digestActorBytes(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func containsActorString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
