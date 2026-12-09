//go:build linux && amd64

package command

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

type retainedFixtureOptions struct {
	primary, conflict, smoke, failure bool
	changeWitness                     func(*protectedV3Fact)
}

type retainedWriterFixture struct {
	arm                       retainedOwnerShadowArm
	attestations              shadowCustodyAttestationFixtures
	index, original, terminal string
}

func makeRetainedWriterFixture(t *testing.T, f protectedV3Fixture,
	options retainedFixtureOptions) retainedWriterFixture {
	t.Helper()
	parent, reportPath := t.TempDir(), t.TempDir()
	if err := os.Chmod(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(reportPath, "shadow-capture"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(reportPath, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	report, err := os.OpenRoot(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	defer report.Close()

	identity := captureIdentity{Identity: f.id.shadowIdentity, PlanSHA: f.id.PlanSHA256}
	rawPlan := protectedV3JSON(t, f.plan)
	sink, err := testallcapture.Create(root, testallcapture.Binding{
		Identity: identity.Identity, PlanSHA256: identity.PlanSHA, ContractSHA256: f.id.ContractSHA256,
		Target: f.id.Target,
	}, rawPlan)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	put := func(name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(reportPath, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	putJSON := func(name string, value any) string {
		raw := append(protectedV3JSON(t, value), '\n')
		put(name, raw)
		return "sha256-" + providerWitnessDigest(raw)
	}
	record := func(name string) {
		t.Helper()
		if got, err := sink.RecordOriginal(report, name); err != nil || !got {
			t.Fatalf("cleared writer refused original %s: %t (%v)", name, got, err)
		}
	}

	var original, terminalOriginal string
	if options.primary {
		failure := f.fact(protectedV3Wrapper, "failed", 118)
		failure.Artifact, failure.ArtifactSHA256 = "", ""
		f.witness.RetainedFailure = &failure
		terminalOriginal = putJSON(retainedPrimaryName, captureFailure{captureIdentity: identity,
			shadowFailure: shadowFailure{Step: protectedV3Wrapper.ID, ExitCode: *failure.Exit}})
		record(retainedPrimaryName)
	} else {
		key := protectedV3Key{ID: "bootstrap"}
		if options.smoke {
			key.ID = "host smoke linux-x64"
		}
		outcome := "passed"
		if options.failure {
			outcome = "failed"
		}
		fact := f.fact(key, outcome, 122)
		log := f.files[fact.Artifact]
		logName := "logs/01-original.log"
		put(logName, log)
		terminal := captureStep{Schema: captureTerminalSchema, captureIdentity: identity,
			Step: key.ID, Kind: "terminal", ResultMode: fact.Mode, Disposition: testallplan.Required,
			ExitCode: *fact.Exit,
			Log:      diagnosticEvidence{Status: "bound", Path: logName, SHA256: providerWitnessDigest(log)}}
		fact.Artifact, fact.ArtifactSHA256 = logName, terminal.Log.SHA256
		if options.smoke {
			raw := []byte(`{"target":"linux-x64","host":"linux-x64","cases":[{"ran":true}]}`)
			const name = "host-smoke.json"
			put(name, raw)
			ran := true
			terminal.Kind, terminal.Target, terminal.ExpectedRuntime = "smoke-terminal", fact.Target, &ran
			terminal.Smoke = &diagnosticEvidence{Status: "bound", Path: name,
				SHA256: providerWitnessDigest(raw)}
			fact.Artifact, fact.ArtifactSHA256 = name, terminal.Smoke.SHA256
		}
		original = "sha256-" + fact.ArtifactSHA256
		const terminalName = "shadow-capture/01-terminal.json"
		terminalOriginal = putJSON(terminalName, terminal)
		record(terminalName)
		if options.conflict {
			terminal.ExitCode = 1
			putJSON(terminalName, terminal)
			if _, err := sink.RecordOriginal(report, terminalName); !errors.Is(err,
				testallcapture.ErrConflict) {
				t.Fatalf("cleared writer did not retain conflict: %v", err)
			}
		}
		if options.changeWitness != nil {
			options.changeWitness(&fact)
		}
		f.witness.Facts = append(f.witness.Facts, fact)
	}
	f.files = nil
	indexPath := filepath.Join(parent, f.id.AttemptID, retainedIndexName)
	pin, err := sink.Seal()
	if err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(indexPath)
	if err != nil || providerWitnessDigest(index) != pin {
		t.Fatalf("exact r2 sealed index bytes unavailable: %v", err)
	}

	arm, attestations := shadowCustodyArmFixture(t, f, 175, nil)
	var observation githubShadowCustodyRecord
	if err := json.Unmarshal(arm.Retained.Statement, &observation); err != nil {
		t.Fatal(err)
	}
	observation.IndexSHA256 = pin
	statement := protectedV3JSON(t, observation)
	custody := shadowCustodyAttestation(t, arm.Expected.Custodian, statement, 175)
	attestations[1] = custody
	return retainedWriterFixture{
		arm: retainedOwnerShadowArm{Owner: root, Expected: arm.Expected,
			Witness: arm.Retained.Evidence.Witness,
			Bundle:  arm.Retained.Evidence.Bundle, CustodyStatement: statement,
			CustodyAttestation: custody.bundle},
		attestations: attestations, index: indexPath, original: filepath.Join(filepath.Dir(indexPath),
			original),
		terminal: filepath.Join(filepath.Dir(indexPath), terminalOriginal),
	}
}

func compareRetainedWriterFixtures(t *testing.T, left,
	right retainedWriterFixture) protectedV3ShadowReport {
	t.Helper()
	pins := shadowPairTestPins(left.arm.Expected.Plan, right.arm.Expected.Plan)
	return verifyOwnerRetainedPair(t.Context(), pins, left.arm, right.arm,
		func(a, b githubShadowCustodyArm) protectedV3ShadowReport {
			return verifyRetainedGitHubShadowPairWithAttester(t.Context(), pins, a, b,
				append(slices.Clone(left.attestations), right.attestations...),
				func(key protectedV3Key, fact protectedV3Fact, raw []byte) error {
					if key.ID == "host smoke linux-x64" &&
						diagnosticSmokeMatches(raw, smokeEvidence{target: fact.Target, file: fact.Artifact,
							runtime: true}) {
						return nil
					}
					return validateV3Fixture(key, fact, raw)
				})
		})
}

func replaceRetainedFixtureIndex(t *testing.T, fixture *retainedWriterFixture, raw []byte,
	bind bool) {
	t.Helper()
	if err := os.Remove(fixture.index); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixture.index, raw, 0o400); err != nil {
		t.Fatal(err)
	}
	if bind {
		var observation githubShadowCustodyRecord
		if err := json.Unmarshal(fixture.arm.CustodyStatement, &observation); err != nil {
			t.Fatal(err)
		}
		observation.IndexSHA256 = providerWitnessDigest(raw)
		statement := protectedV3JSON(t, observation)
		custody := shadowCustodyAttestation(t, fixture.arm.Expected.Custodian, statement, 175)
		fixture.arm.CustodyStatement, fixture.arm.CustodyAttestation = statement, custody.bundle
		fixture.attestations[1] = custody
	}
}

func TestOwnerRetainedPairReadsClearedWriterWrapperOriginals(t *testing.T) {
	for _, smoke := range []bool{false, true} {
		leftFixture := newProtectedV3Fixture(t, "canonical")
		rightFixture := shadowPairCandidateFixture(t)
		leftFixture.witness.Facts = []protectedV3Fact{leftFixture.fact(protectedV3Go, "passed", 113)}
		rightFixture.witness.Facts = []protectedV3Fact{rightFixture.fact(protectedV3Go, "passed", 116)}
		left := makeRetainedWriterFixture(t, leftFixture, retainedFixtureOptions{smoke: smoke})
		right := makeRetainedWriterFixture(t, rightFixture, retainedFixtureOptions{smoke: smoke})
		want := protectedV3Key{ID: "bootstrap"}
		if smoke {
			want.ID = "host smoke linux-x64"
		}
		result := compareRetainedWriterFixtures(t, left, right)
		if !result.ComparableRuns || !result.Current.WitnessVerified ||
			!result.Candidate.WitnessVerified ||
			result.Status != "incomplete" || result.Parity != "incomplete" ||
			!slices.Equal(result.Current.Passed, []protectedV3Key{want}) ||
			!slices.Equal(result.Candidate.Passed, []protectedV3Key{want}) ||
			!slices.Contains(result.Current.Gaps, "v1 index does not retain nested originals") ||
			result.Timing == nil || !slices.Equal(result.Timing.Current.Keys, []protectedV3Key{want}) {
			t.Fatalf("r2 wrapper originals did not qualify exactly, or nested coverage was inferred: %+v",
				result)
		}
		pins := shadowPairTestPins(left.arm.Expected.Plan, right.arm.Expected.Plan)
		result = verifyOwnerRetainedGitHubShadowPair(t.Context(), pins, left.arm, right.arm,
			githubCLIAttestationVerifier{}, validateV3Fixture)
		if result.ComparableRuns || result.Current.WitnessVerified || result.Candidate.WitnessVerified ||
			result.Status != "incomplete" {
			t.Fatalf("valid owner data substituted for verifier and custody: %+v", result)
		}
	}
}

func TestOwnerRetainedPairRefusesAbsentConflictingAndUnreferencedOriginals(t *testing.T) {
	left := makeRetainedWriterFixture(t, newProtectedV3Fixture(t, "canonical"),
		retainedFixtureOptions{primary: true})
	for _, tc := range []struct {
		name   string
		opts   retainedFixtureOptions
		change func(*testing.T, *retainedWriterFixture)
		gap    string
		bound  bool
	}{
		{name: "missing final index", change: func(t *testing.T, r *retainedWriterFixture) {
			if err := os.Remove(r.index); err != nil {
				t.Fatal(err)
			}
		}, gap: "retained final index unavailable"},
		{name: "not the authenticated index", change: func(t *testing.T, r *retainedWriterFixture) {
			raw, err := os.ReadFile(left.index)
			if err != nil {
				t.Fatal(err)
			}
			replaceRetainedFixtureIndex(t, r, raw, false)
		}, gap: "custody not verified"},
		{name: "wrong authenticated attempt index", change: func(t *testing.T, r *retainedWriterFixture) {
			raw, err := os.ReadFile(left.index)
			if err != nil {
				t.Fatal(err)
			}
			replaceRetainedFixtureIndex(t, r, raw, true)
		}, gap: "does not match the pinned attempt and exact coverage"},
		{name: "missing indexed unit", change: func(t *testing.T, r *retainedWriterFixture) {
			raw, err := os.ReadFile(r.index)
			if err != nil {
				t.Fatal(err)
			}
			var index retainedIndexV1
			if err := json.Unmarshal(raw, &index); err != nil {
				t.Fatal(err)
			}
			index.Units = index.Units[:len(index.Units)-1]
			replaceRetainedFixtureIndex(t, r, append(protectedV3JSON(t, index), '\n'), true)
		}, gap: "does not match the pinned attempt and exact coverage"},
		{name: "lost original", change: func(t *testing.T, r *retainedWriterFixture) {
			if err := os.Remove(r.original); err != nil {
				t.Fatal(err)
			}
		}, gap: "no exact indexed witness artifact", bound: true},
		{name: "conflicting terminal", opts: retainedFixtureOptions{conflict: true},
			gap: "no exact retained terminal", bound: true},
		{name: "unreferenced name", opts: retainedFixtureOptions{changeWitness: func(f *protectedV3Fact) {
			f.Artifact = "logs/01-unrelated.log"
		}}, gap: "no exact indexed witness artifact", bound: true},
		{name: "wrong original exit", opts: retainedFixtureOptions{changeWitness: func(
			f *protectedV3Fact) {
			exit := 1
			f.Exit, f.Outcome = &exit, "failed"
		}}, gap: "no exact retained terminal", bound: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			right := makeRetainedWriterFixture(t, shadowPairCandidateFixture(t), tc.opts)
			if tc.change != nil {
				tc.change(t, &right)
			}
			result := compareRetainedWriterFixtures(t, left, right)
			if !result.Current.WitnessVerified || result.Candidate.WitnessVerified != tc.bound ||
				result.Status != "failed" || result.Parity != "incomplete" ||
				!slices.Equal(result.Current.Failures, []protectedV3Key{protectedV3Wrapper}) ||
				len(result.Candidate.Passed)+len(result.Candidate.Failures) != 0 ||
				!slices.ContainsFunc(result.Candidate.Gaps,
					func(s string) bool { return strings.Contains(s, tc.gap) }) {
				t.Fatalf("wrong input qualified or independently proved peer failure was lost: %+v", result)
			}
		})
	}
}

func TestOwnerRetainedPairKeepsNonPairableTerminalFailure(t *testing.T) {
	key := protectedV3Key{ID: "bootstrap"}
	right := makeRetainedWriterFixture(t, shadowPairCandidateFixture(t), retainedFixtureOptions{})
	for _, tc := range []struct {
		name          string
		changeWitness func(*protectedV3Fact)
		remove        func(retainedWriterFixture) string
	}{
		{name: "lost declared artifact",
			remove: func(f retainedWriterFixture) string { return f.original }},
		{name: "different declared name", changeWitness: func(f *protectedV3Fact) {
			f.Artifact = "logs/01-other.log"
		}},
		{name: "different declared digest", changeWitness: func(f *protectedV3Fact) {
			f.ArtifactSHA256 = providerWitnessDigest([]byte("other retained output"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left := makeRetainedWriterFixture(t, newProtectedV3Fixture(t, "canonical"),
				retainedFixtureOptions{failure: true, changeWitness: tc.changeWitness})
			if tc.remove != nil {
				joined := compareRetainedWriterFixtures(t, left, right)
				if joined.Status != "failed" || len(joined.Current.TerminalFailures) != 0 ||
					!slices.Equal(joined.Current.Failures, []protectedV3Key{key}) ||
					!slices.Equal(joined.Different, []protectedV3Key{key}) ||
					!slices.Equal(joined.MissedFailures, []protectedV3Key{key}) ||
					joined.Timing == nil || !slices.Equal(joined.Timing.Current.Keys, []protectedV3Key{key}) {
					t.Fatalf("a fully joined failure lost its paired result: %+v", joined)
				}
				if err := os.Remove(tc.remove(left)); err != nil {
					t.Fatal(err)
				}
			}
			result := compareRetainedWriterFixtures(t, left, right)
			want := []protectedV3TerminalFailure{{Key: key, ExitCode: 11}}
			if result.Status != "failed" || result.Parity != "incomplete" || !result.ComparableRuns ||
				!result.Current.WitnessVerified || result.Current.Status != "failed" ||
				!slices.Equal(result.Current.TerminalFailures, want) || len(result.Current.Failures) != 0 ||
				!slices.Equal(result.Candidate.Passed, []protectedV3Key{key}) ||
				slices.Contains(result.Common, key) || slices.Contains(result.Missing, key) ||
				slices.Contains(result.Added, key) || slices.Contains(result.Different, key) ||
				slices.Contains(result.MissedFailures, key) || result.Timing != nil ||
				!slices.Contains(result.Current.Gaps,
					"wrapper \"bootstrap\" has no exact indexed witness artifact") {
				t.Fatalf("failure disappeared or qualified without its declared artifact: %+v", result)
			}
			if err := os.Remove(left.terminal); err != nil {
				t.Fatal(err)
			}
			result = compareRetainedWriterFixtures(t, left, right)
			if result.Status != "incomplete" || result.Current.Status != "incomplete" ||
				len(result.Current.TerminalFailures)+len(result.Current.Failures) != 0 ||
				!slices.Contains(result.Current.Gaps, "wrapper \"bootstrap\" has no exact retained terminal") {
				t.Fatalf("an unverified terminal was counted as a failure: %+v", result)
			}
		})
	}
}
