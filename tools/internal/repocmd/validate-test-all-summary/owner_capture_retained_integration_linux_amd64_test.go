//go:build linux && amd64

package command

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOwnerCaptureSpoolToRetainedWrapperComparison(t *testing.T) {
	key := protectedV3Wrapper
	const logName = "logs/01-repo-test-script.log"
	const terminalName = captureDir + "/01-terminal.json"
	seal := func(f protectedV3Fixture) retainedWriterFixture {
		t.Helper()
		report, owner := t.TempDir(), t.TempDir()
		for _, dir := range []string{report, owner} {
			if err := os.Chmod(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		for _, dir := range []string{captureDir, "logs"} {
			if err := os.Mkdir(filepath.Join(report, dir), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		planPath := filepath.Join(t.TempDir(), "independent-plan.json")
		if err := os.WriteFile(planPath, protectedV3JSON(t, f.plan), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := captureWrite(filepath.Join(report, captureDir), "plan.json", captureState{
			Plan: f.plan.Plan, PlanSHA: f.id.PlanSHA256, Nested: &f.plan.NestedInventory,
		}); err != nil {
			t.Fatal(err)
		}
		wrapper := f.fact(key, "passed", 121)
		log := f.files[wrapper.Artifact]
		wrapper.Artifact = logName
		f.witness.Facts = []protectedV3Fact{wrapper, f.fact(protectedV3Go, "passed", 117)}
		if err := os.WriteFile(filepath.Join(report, logName), log, 0o600); err != nil {
			t.Fatal(err)
		}
		var out, diagnostic bytes.Buffer
		if code := runTestAllCapture([]string{"terminal", report, key.ID, "0", logName}, &out,
			&diagnostic); code != 0 {
			t.Fatalf("SWO-55 terminal writer exited %d: %s", code, &diagnostic)
		}
		args := []string{
			"seal-originals", "--closed-report", report, "--owner-root", owner, "--plan", planPath,
			"--plan-sha256", f.id.PlanSHA256, "--contract-sha256", f.id.ContractSHA256,
			"--candidate-sha", f.id.CandidateSHA, "--candidate-tree", f.id.CandidateTree,
			"--attempt-id", f.id.AttemptID, "--target", f.id.Target,
		}
		if code := runTestAllCapture(args, &out, &diagnostic); code != 0 || diagnostic.Len() != 0 {
			t.Fatalf("owner seal exited %d: %s", code, &diagnostic)
		}
		attempt := filepath.Join(owner, f.id.AttemptID)
		rawIndex := readOwnerCaptureFixture(t, filepath.Join(attempt, retainedIndexName))
		pin := strings.TrimSpace(out.String())
		var index retainedIndexV1
		if err := json.Unmarshal(rawIndex, &index); err != nil || pin != providerWitnessDigest(rawIndex) {
			t.Fatalf("owner seal did not emit the exact index digest: %q, %v", pin, err)
		}
		row := slices.IndexFunc(index.Units,
			func(row retainedIndexUnit) bool { return row.Family == "" && row.ID == key.ID })
		nested := slices.IndexFunc(index.Units, func(row retainedIndexUnit) bool {
			return row.Family == protectedV3Go.FamilyID && row.ID == protectedV3Go.ID
		})
		if row < 0 || nested < 0 {
			t.Fatal("sealed index omitted the wrapper or nested obligation")
		}
		unit := index.Units[row]
		if unit.ExitCode == nil || *unit.ExitCode != 0 || unit.Log == nil || unit.Conflict ||
			index.Units[nested].Terminal != (retainedOriginalRef{Missing: "nested-original-not-supported"}) {
			t.Fatalf("wrong sealed wrapper exit or nested availability: %+v, %+v", unit, index.Units[nested])
		}
		for name, ref := range map[string]retainedOriginalRef{terminalName: unit.Terminal,
			logName: *unit.Log} {
			original := readOwnerCaptureFixture(t, filepath.Join(report, name))
			sum := providerWitnessDigest(original)
			if ref != (retainedOriginalRef{Name: name, SHA256: sum, StoredAs: "sha256-" + sum}) ||
				!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(attempt, ref.StoredAs)), original) {
				t.Fatalf("sealed %s does not retain the producer's exact bytes", name)
			}
		}

		const custodyAt = 175
		arm, attestations := shadowCustodyArmFixture(t, f, custodyAt, nil)
		var statement githubShadowCustodyRecord
		if err := json.Unmarshal(arm.Retained.Statement, &statement); err != nil {
			t.Fatal(err)
		}
		statement.IndexSHA256 = pin
		statementBytes := protectedV3JSON(t, statement)
		custody := shadowCustodyAttestation(t, arm.Expected.Custodian, statementBytes, custodyAt)
		attestations[1] = custody
		root, err := os.OpenRoot(owner)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		return retainedWriterFixture{
			arm: retainedOwnerShadowArm{Owner: root, Expected: arm.Expected,
				Witness: arm.Retained.Evidence.Witness,
				Bundle:  arm.Retained.Evidence.Bundle, CustodyStatement: statementBytes,
				CustodyAttestation: custody.bundle},
			attestations: attestations,
		}
	}
	left := seal(newProtectedV3Fixture(t, "canonical"))
	right := seal(shadowPairCandidateFixture(t))
	result := compareRetainedWriterFixtures(t, left, right)
	if !result.ComparableRuns || result.Parity != "incomplete" || result.Status != "incomplete" ||
		result.Timing == nil || !result.Timing.Partial {
		t.Fatalf("expected comparable wrapper evidence without full parity: %+v", result)
	}
	for _, arm := range []protectedV3ShadowArmReport{result.Current, result.Candidate} {
		if !arm.WitnessVerified || !slices.Equal(arm.Passed, []protectedV3Key{key}) ||
			!slices.Contains(arm.Gaps, "v1 index does not retain nested originals") ||
			!slices.Contains(arm.Unavailable, protectedV3ShadowGap{Key: protectedV3Go, Reason: "missing"}) {
			t.Fatalf("wrapper was not joined or unsupported nested fact qualified: %+v", arm)
		}
	}
}
