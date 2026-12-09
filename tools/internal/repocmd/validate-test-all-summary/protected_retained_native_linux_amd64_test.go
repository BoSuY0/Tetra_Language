//go:build linux && amd64

package command

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

func TestRetainedV3VerifiesOwnerSealedNativeX64ABIWithoutPassCredit(t *testing.T) {
	rawReport := []byte(" { \"target\":\"linux-x64\",\"total\":1,\"passed\":1,\"failed\":0," +
		"\"files\":[{\"filename\":\"suite\"}],\"results\":[{\"name\":\"x64 " +
		"ABI fixture\",\"filename\":\"suite\",\"passed\":true,\"exit_code\":0" +
		"}]}\n")
	reportSHA := providerWitnessDigest(rawReport)
	seal := func(f protectedV3Fixture) retainedWriterFixture {
		t.Helper()
		for i := range f.plan.NestedInventory.Families {
			family := &f.plan.NestedInventory.Families[i]
			if family.ID != retainedNativeABIKey.FamilyID {
				continue
			}
			family.Required = append(family.Required, testallplan.Child{ID: retainedNativeABIKey.ID,
				ResultMode: testallplan.ChildNativeReport, Target: testallplan.FullPlatform,
				Artifact: retainedNativeABILeaf})
			var err error
			family.RevisionSHA256, err = family.Digest()
			if err != nil {
				t.Fatal(err)
			}
			f.scope.Units[retainedNativeABIKey] = f.scope.Units[protectedV3Key{FamilyID: family.ID,
				ID: "native/linux-x86/abi"}]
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
		ref := nestedArtifact{Path: retainedNativeABIReport, SHA256: reportSHA}
		var record retainedNativeABIRecord
		if err := strictjson.Decode([]byte(`{"native_launch":{"status":"observed",
			"argv":["/fixture/tetra","test","--target","x64","--abi","--report=json"],
			"executable":{"path":"/fixture/tetra","size":128,
			"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"observation":"opened-before-launch-hashed-after-wait"}}}`), &record,
			strictjson.DefaultLimits()); err != nil {
			t.Fatal(err)
		}
		record.nestedRecord = nestedRecord{
			captureIdentity: captureIdentity{Identity: f.plan.Identity, PlanSHA: owner.pin},
			nestedTerminal: nestedTerminal{FamilyID: retainedNativeABIKey.FamilyID,
				ID:             retainedNativeABIKey.ID,
				RevisionSHA256: f.expected.units[retainedNativeABIKey].Revision,
				ResultMode:     testallplan.ChildNativeReport,
				Target:         testallplan.FullPlatform, Environment: map[string]string{},
				Status:   "incomplete",
				ExitCode: new(int), Artifact: &ref, Reason: nativeAwaitingValidation},
			NativePayload: &ref,
		}
		rawTerminal := append(protectedV3JSON(t, record), '\n')
		if err := os.Mkdir(filepath.Join(owner.report, captureDir, nestedArtifacts), 0o700); err != nil {
			t.Fatal(err)
		}
		owner.write(t, retainedNativeABITerminal, rawTerminal)
		owner.write(t, retainedNativeABIReport, rawReport)
		owner.capture(t, "finish", owner.report)
		var output, diagnostic bytes.Buffer
		if code := runTestAllCapture(append(owner.args(), "--native-x64-abi-originals"), &output,
			&diagnostic); code != 0 ||
			diagnostic.Len() != 0 {
			t.Fatalf("accepted owner sealer did not retain the ABI originals: %d: %s", code, &diagnostic)
		}
		delivery := filepath.Join(owner.owner, f.id.AttemptID)
		index := readOwnerCaptureFixture(t, filepath.Join(delivery, retainedIndexName))
		if strings.TrimSpace(output.String()) != providerWitnessDigest(index) ||
			!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(delivery, "sha256-"+
				providerWitnessDigest(rawTerminal))), rawTerminal) ||
			!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(delivery, "sha256-"+reportSHA)),
				rawReport) {
			t.Fatal("owner seal did not keep exact retained index and original bytes")
		}
		t.Logf("owner seal attempt=%s index=%s terminal=%s report=%s", f.id.AttemptID,
			providerWitnessDigest(index), providerWitnessDigest(rawTerminal), reportSHA)
		fact := f.fact(retainedNativeABIKey, "passed", 121)
		fact.ArtifactSHA256 = reportSHA
		f.witness.Facts = []protectedV3Fact{fact}
		f.files = nil
		arm, attestations := shadowCustodyArmFixture(t, f, 175, func(s *githubShadowCustodyRecord) {
			s.IndexSHA256 = providerWitnessDigest(index)
		})
		root, err := os.OpenRoot(owner.owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		return retainedWriterFixture{arm: retainedOwnerShadowArm{Owner: root, Expected: arm.Expected,
			Witness: arm.Retained.Evidence.Witness, Bundle: arm.Retained.Evidence.Bundle,
			CustodyStatement: arm.Retained.Statement, CustodyAttestation: arm.Retained.Attestation},
			attestations: attestations}
	}
	left, right := seal(newProtectedV3Fixture(t, "canonical")), seal(shadowPairCandidateFixture(t))
	pins := shadowPairTestPins(left.arm.Expected.Plan, right.arm.Expected.Plan)
	result := verifyOwnerRetainedPair(t.Context(), pins, left.arm, right.arm,
		func(a, b githubShadowCustodyArm) protectedV3ShadowReport {
			return verifyRetainedGitHubShadowPairWithAttester(t.Context(), pins, a, b,
				append(slices.Clone(left.attestations), right.attestations...),
				func(protectedV3Key, protectedV3Fact, []byte) error {
					t.Fatal("an observed ABI original was offered as a qualified terminal artifact")
					return nil
				})
		})
	if !result.ComparableRuns || result.Status != "incomplete" || result.Parity != "incomplete" ||
		result.Timing != nil {
		t.Fatalf(
			"ordinary native originals changed parity, timing or protected "+
				"verdict: status=%q parity=%q timing=%+v, gap=%q",
			result.Status, result.Parity, result.Timing, result.ComparisonGap)
	}
	for _, arm := range []protectedV3ShadowArmReport{result.Current, result.Candidate} {
		if !arm.WitnessVerified || arm.Status != "incomplete" || len(arm.Passed) != 0 || len(
			arm.TerminalFailures) != 0 ||
			!slices.Contains(arm.Unavailable, protectedV3ShadowGap{retainedNativeABIKey, "missing"}) ||
			!slices.Contains(arm.Gaps, retainedNativeABIObserved) || !slices.Contains(arm.Gaps,
			"suites-only-validator-unbound") {
			t.Fatalf(
				"verified exact original or missing validator was not represented without PASS credit: %+v",
				arm)
		}
	}
}
