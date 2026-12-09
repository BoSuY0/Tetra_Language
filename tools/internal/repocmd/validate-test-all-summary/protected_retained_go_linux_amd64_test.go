//go:build linux && amd64

package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallcapture"
	"tetra_language/tools/internal/verify/testallplan"
)

func TestRetainedV2JoinsClearedNamedGoOriginals(t *testing.T) {
	const pkg = "tetra_language/compiler"
	const name = "TestRefusal"
	key := protectedV3Go
	lines := make(map[string][]byte)
	for _, action := range []string{"pass", "fail"} {
		lines[action] = []byte(fmt.Sprintf(" { \"Test\": %q, \"Package\": %q, \"Action\": %q } \n",
			name, pkg, action))
	}
	seal := func(f protectedV3Fixture, action, exit string) (retainedWriterFixture, string) {
		t.Helper()
		for i := range f.plan.NestedInventory.Families {
			family := &f.plan.NestedInventory.Families[i]
			if family.ID != key.FamilyID {
				continue
			}
			family.Environment = maps.Clone(canonicalGoEnv)
			family.Required = append(family.Required, testallplan.Child{ID: "go-package/" + pkg,
				ResultMode: testallplan.GoPackageTerminal, Target: f.id.Target})
			var err error
			family.RevisionSHA256, err = family.Digest()
			if err != nil {
				t.Fatal(err)
			}
			f.scope.Units[protectedV3Key{FamilyID: key.FamilyID, ID: "go-package/" + pkg}] =
				f.scope.Units[key]
		}
		rawPlan := protectedV3JSON(t, f.plan)
		f.id.PlanSHA256 = providerWitnessDigest(rawPlan)
		f.witness.Identity = f.id
		var err error
		f.expected, err = newProtectedV3Expected(f.id, "canonical", 100, 200, rawPlan, f.contract,
			f.scope)
		if err != nil {
			t.Fatal(err)
		}

		owner := newOwnerCaptureFixture(t)
		owner.plan, owner.pin = f.plan, f.id.PlanSHA256
		if err := os.WriteFile(owner.planPath, rawPlan, 0o600); err != nil {
			t.Fatal(err)
		}
		owner.writeProducerPlan(t, f.plan)
		scratch := t.TempDir()
		t.Setenv("TETRA_TEST_ALL_NESTED_SCRATCH", scratch)
		t.Setenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS", "1")
		for k, v := range canonicalGoEnv {
			if strings.HasPrefix(k, "TETRA_") || k == "GOWORK" || k == "GOENV" {
				t.Setenv(k, v)
			}
		}
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		spool := filepath.Join(scratch, "canonical-go")
		if err := os.Mkdir(spool, 0o700); err != nil {
			t.Fatal(err)
		}
		env := maps.Clone(canonicalGoEnv)
		env["GOVERSION"], env["GOWORK"], env["GOENV"] = "go1.26.5", filepath.Join(cwd, "go.work"), ""
		if err := captureWrite(spool, "environment.json", env); err != nil {
			t.Fatal(err)
		}
		stream := goFixtureEvent("start", pkg, "") + goFixtureEvent("run", pkg, name) +
			string(lines[action]) + goFixtureEvent(action, pkg, "")
		if err := os.WriteFile(filepath.Join(spool, "stdout.jsonl"), []byte(stream), 0o600); err != nil {
			t.Fatal(err)
		}
		owner.capture(t, append([]string{"nested-go", owner.report, exit}, canonicalGoArgv...)...)
		owner.capture(t, "finish", owner.report)
		var diagnostic bytes.Buffer
		index, rawIndex := sealOwnerGoFixture(t, owner, true, &diagnostic)
		if index.Schema != retainedIndexV2Schema || diagnostic.Len() != 0 {
			t.Fatalf("cleared writer did not seal v2 evidence: %s", &diagnostic)
		}
		fact := f.fact(key, action+"ed", 121)
		fact.Artifact, fact.ArtifactSHA256 = testallcapture.CanonicalGoTerminalName(key.ID),
			providerWitnessDigest(lines[action])
		if action == "fail" {
			f.witness.RetainedFailure = &fact
		} else {
			f.witness.Facts = []protectedV3Fact{fact}
		}
		f.files = nil
		arm, attestations := shadowCustodyArmFixture(t, f, 175, nil)
		var statement githubShadowCustodyRecord
		if err := json.Unmarshal(arm.Retained.Statement, &statement); err != nil {
			t.Fatal(err)
		}
		statement.IndexSHA256 = providerWitnessDigest(rawIndex)
		custody := shadowCustodyAttestation(t, arm.Expected.Custodian, protectedV3JSON(t, statement), 175)
		attestations[1] = custody
		root, err := os.OpenRoot(owner.owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		return retainedWriterFixture{arm: retainedOwnerShadowArm{Owner: root, Expected: arm.Expected,
				Witness: arm.Retained.Evidence.Witness, Bundle: arm.Retained.Evidence.Bundle,
				CustodyStatement: custody.subject, CustodyAttestation: custody.bundle},
				attestations: attestations},
			filepath.Join(owner.owner, f.id.AttemptID, "sha256-"+fact.ArtifactSHA256)
	}
	left, terminal := seal(newProtectedV3Fixture(t, "canonical"), "fail", "1")
	right, _ := seal(shadowPairCandidateFixture(t), "pass", "0")
	if !bytes.Equal(readOwnerCaptureFixture(t, terminal), lines["fail"]) {
		t.Fatal("writer did not retain original named line including its newline")
	}
	pins := shadowPairTestPins(left.arm.Expected.Plan, right.arm.Expected.Plan)
	compare := func() protectedV3ShadowReport {
		return verifyOwnerRetainedPair(t.Context(), pins, left.arm, right.arm,
			func(a, b githubShadowCustodyArm) protectedV3ShadowReport {
				return verifyRetainedGitHubShadowPairWithAttester(t.Context(), pins, a, b,
					append(slices.Clone(left.attestations), right.attestations...),
					func(got protectedV3Key, fact protectedV3Fact, raw []byte) error {
						if got != key || fact.Exit != nil || !bytes.Equal(raw, lines[fact.Action]) {
							return fmt.Errorf("not the exact named action and line")
						}
						return nil
					})
			})
	}
	result := compare()
	if !result.ComparableRuns || !result.Current.WitnessVerified ||
		!result.Candidate.WitnessVerified ||
		result.Status != "failed" || result.Parity != "incomplete" ||
		!slices.Equal(result.Current.StandaloneNamedFailures, []protectedV3Key{key}) ||
		len(result.Current.Failures) != 0 || !slices.Equal(result.Candidate.Passed, []protectedV3Key{
		key}) ||
		slices.Contains(result.Common, key) || slices.Contains(result.Added, key) ||
		slices.Contains(result.Different, key) || result.Timing != nil {
		t.Fatalf("named originals did not join exactly or standalone failure became paired: %+v", result)
	}
	if err := os.Remove(terminal); err != nil {
		t.Fatal(err)
	}
	result = compare()
	if result.Status != "incomplete" || len(result.Current.StandaloneNamedFailures) != 0 ||
		!slices.Equal(result.Candidate.Passed, []protectedV3Key{key}) ||
		!slices.ContainsFunc(result.Current.Gaps,
			func(g string) bool { return strings.Contains(g, "no exact indexed original") }) {
		t.Fatalf("the replayed stream substituted for a missing indexed original: %+v", result)
	}
}
