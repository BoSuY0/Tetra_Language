//go:build linux && amd64

package command

import (
	"bytes"
	"context"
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

func TestProtectedOwnerCommandJoinsCapturedNamedGo(t *testing.T) {
	const dir = "compiler/tests/testkit"
	const pkg = "tetra_language/" + dir
	const name = "TestNativeRollupReadsCurrentValuesAndRejectsChangedLayout"
	const assertion = dir + "/native_rollup_layout_v10c_linux_amd64_test.go"
	key := protectedV3Key{FamilyID: canonicalGoFamily, ID: "./" + dir + "/" + name}
	packageKey := protectedV3Key{FamilyID: canonicalGoFamily, ID: "go-package/" + pkg}
	pin := testallplan.GoRosterInput{
		Revision: testallplan.Revision{Path: assertion,
			OID: "73151cba408aa76f148ddb01988728dfd2df383f"}, Mode: "100644",
	}
	private := func() string {
		t.Helper()
		root := t.TempDir()
		if err := os.Chmod(root, 0o700); err != nil {
			t.Fatal(err)
		}
		return root
	}
	put := func(root, name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	policyRoot, scratchRoot := private(), private()
	tool := []byte("inert verifier-result fixture")
	trusted := []byte("{\"mediaType\":\"" + githubCLIRootMediaType + "\"}\n")
	put(policyRoot, "gh", tool)
	put(policyRoot, "trusted_root.jsonl", trusted)
	binary, err := ownerNamedGoExecutableDigest()
	if err != nil {
		t.Fatal(err)
	}
	var fixtures shadowCustodyAttestationFixtures
	seal := func(role string, f protectedV3Fixture, action, exit string) protectedOwnerArm {
		t.Helper()
		roster := testallplan.GoRoster{
			Schema: testallplan.GoRosterSchema, Protocol: testallplan.GoRosterProtocol,
			Coverage:     testallplan.GoRosterSubset,
			ApprovedTree: f.scope.ApprovedTree, Tree: f.id.CandidateTree, Profile: f.id.Profile,
			Platform:    f.id.Target,
			Patterns:    []string{"./...", "./compiler/...", "./cli/...", "./tools/..."},
			Environment: maps.Clone(canonicalGoEnv), Assertions: []testallplan.GoRosterInput{pin},
			Packages: []testallplan.GoRosterPackage{{ImportPath: pkg, Directory: dir,
				Files: []testallplan.GoRosterInput{pin}, Cases: []testallplan.GoRosterCase{{Name: name,
					Assertion: assertion}}}},
		}
		rawRoster := protectedV3JSON(t, roster)
		for i := range f.plan.NestedInventory.Families {
			family := &f.plan.NestedInventory.Families[i]
			if family.ID != canonicalGoFamily {
				continue
			}
			family.Environment, family.SnapshotSHA256 = roster.Environment, providerWitnessDigest(rawRoster)
			family.Inputs = []testallplan.Revision{pin.Revision}
			family.Required = []testallplan.Child{
				{ID: key.ID, Assertion: assertion, ResultMode: testallplan.ResultRun, Target: f.id.Target},
				{ID: packageKey.ID, ResultMode: testallplan.GoPackageTerminal, Target: f.id.Target},
			}
			revision, err := family.Digest()
			if err != nil {
				t.Fatal(err)
			}
			family.RevisionSHA256 = revision
		}
		f.scope.Units[key], f.scope.Units[packageKey] = f.scope.Units[protectedV3Go],
			f.scope.Units[protectedV3Go]
		delete(f.scope.Units, protectedV3Go)
		var contract map[string]any
		if err := json.Unmarshal(f.contract, &contract); err != nil {
			t.Fatal(err)
		}
		var revisions []map[string]string
		for _, item := range [][4]string{
			{assertion, pin.OID, pin.Mode, "oracle"},
			{"go.work", "21689cb2169600ee80c21bebb5a1caff764c4e38", "100644", "discovery"},
			{"scripts/ci/test.sh", "7c0aa1753418211b7239ff6caf29c51da640181d", "100755", "adapter"},
			{"tools/internal/repocmd/validate-test-all-summary/capture_go.go",
				"090d6278ca83bd814f1a44692adf81fd06b9a307", "100644", "adapter"},
			{"tools/internal/repocmd/validate-test-all-summary/capture_go_events.go",
				"692c0e7f566a4994cf2cc51c30c3067db0157e8f", "100644", "adapter"},
		} {
			revisions = append(revisions, map[string]string{
				"path": item[0], "git_oid": item[1], "git_mode": item[2], "role": item[3],
			})
		}
		contract["revisions"] = revisions
		f.contract = protectedV3JSON(t, contract)
		f.id.ContractSHA256 = providerWitnessDigest(f.contract)
		f.plan.ContractSHA256 = f.id.ContractSHA256
		rawPlan := protectedV3JSON(t, f.plan)
		f.id.PlanSHA256 = providerWitnessDigest(rawPlan)
		f.witness.Identity = f.id
		expected, err := newProtectedV3Expected(f.id, "canonical", 100, 200, rawPlan, f.contract, f.scope)
		if err != nil {
			t.Fatal(err)
		}
		f.expected = expected
		put(policyRoot, role+"-plan.json", rawPlan)
		put(policyRoot, role+"-contract.json", f.contract)
		put(policyRoot, role+"-go-roster.json", rawRoster)

		owner := newOwnerCaptureFixture(t)
		owner.plan, owner.pin = f.plan, f.id.PlanSHA256
		put(filepath.Dir(owner.planPath), filepath.Base(owner.planPath), rawPlan)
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
		line := []byte(fmt.Sprintf(" { \"Test\": %q, \"Package\": %q, \"Action\": %q } \n", name, pkg,
			action))
		stream := goFixtureEvent("start", pkg, "") + goFixtureEvent("run", pkg, name) +
			string(line) + goFixtureEvent(action, pkg, "")
		put(spool, "stdout.jsonl", []byte(stream))
		owner.capture(t, append([]string{"nested-go", owner.report, exit}, canonicalGoArgv...)...)
		owner.capture(t, "finish", owner.report)
		var diagnostic bytes.Buffer
		index, rawIndex := sealOwnerGoFixture(t, owner, true, &diagnostic)
		row := slices.IndexFunc(index.Units,
			func(row ownerGoTestUnit) bool { return row.Family == key.FamilyID && row.ID == key.ID })
		if index.Schema != retainedIndexV2Schema || index.CanonicalGo == nil || diagnostic.Len() !=
			0 || row < 0 {
			t.Fatalf("v2 seal did not retain the named Go case: %s", &diagnostic)
		}
		unit := index.Units[row]
		objectName, sum := testallcapture.CanonicalGoTerminalName(key.ID), providerWitnessDigest(line)
		attempt := filepath.Join(owner.owner, f.id.AttemptID)
		if unit.Exit != nil || unit.Action != action || unit.Terminal.Name != objectName ||
			unit.Terminal.SHA256 != sum || unit.Terminal.StoredAs != "sha256-"+sum ||
			!bytes.Equal(readOwnerCaptureFixture(t, filepath.Join(attempt, unit.Terminal.StoredAs)), line) {
			t.Fatalf("v2 seal changed the original named action, raw line or child exit: %+v", unit)
		}
		fact := f.fact(key, action+"ed", 121)
		fact.Artifact, fact.ArtifactSHA256 = objectName, sum
		if fact.Exit != nil {
			t.Fatal("named witness contains a numeric child exit")
		}
		if action == "fail" {
			f.witness.RetainedFailure = &fact
		} else {
			f.witness.Facts = []protectedV3Fact{fact}
		}
		f.files = nil
		const custodyAt = 175
		arm, attestations := shadowCustodyArmFixture(t, f, custodyAt, nil)
		var statement githubShadowCustodyRecord
		if err := json.Unmarshal(arm.Retained.Statement, &statement); err != nil {
			t.Fatal(err)
		}
		statement.IndexSHA256 = providerWitnessDigest(rawIndex)
		custody := shadowCustodyAttestation(t, arm.Expected.Custodian, protectedV3JSON(t, statement),
			custodyAt)
		attestations[1] = custody
		fixtures = append(fixtures, attestations...)
		put(attempt, "witness.json", arm.Retained.Evidence.Witness)
		put(attempt, "bundle.json", arm.Retained.Evidence.Bundle)
		put(attempt, "custody.json", custody.subject)
		put(attempt, "custody.bundle.json", custody.bundle)
		p, c := arm.Expected.Plan, arm.Expected.Custodian
		id, observer := p.Identity, p.ProviderPolicy
		cfg := protectedOwnerArm{
			OwnerRoot: owner.owner, Projection: p.Projection, StartMS: p.StartMS, CutoffMS: p.CutoffMS,
			Identity: protectedV3WireIdentity{
				RepositoryID: id.RepositoryID, RunID: id.RunID, RunAttempt: id.RunAttempt, JobID: id.JobID,
				ObserverSHA: id.ObserverSHA, CandidateSHA: id.CandidateSHA, CandidateTree: id.CandidateTree,
				BaseSHA: id.BaseSHA, AttemptID: id.AttemptID, Profile: id.Profile, Mode: id.Mode,
				Target:     id.Target,
				PlanSHA256: id.PlanSHA256, ContractSHA256: id.ContractSHA256,
				EnvironmentSHA256: id.EnvironmentSHA256,
			},
			Observer: protectedOwnerWorkflow{
				SourceRepositoryURI: observer.SourceRepositoryURI, SourceRef: observer.SourceRef,
				SourceSHA:         observer.SourceSHA,
				SourceWorkflowURI: arm.Expected.SourceWorkflowURI,
				SourceWorkflowSHA: arm.Expected.SourceWorkflowSHA,
				SignerWorkflowURI: observer.SignerWorkflowURI, SignerWorkflowSHA: observer.SignerWorkflowSHA,
			},
			Custodian: protectedOwnerCustodian{
				protectedOwnerWorkflow: protectedOwnerWorkflow{
					SourceRepositoryURI: c.SourceRepositoryURI, SourceRef: c.SourceRef, SourceSHA: c.SourceSHA,
					SourceWorkflowURI: c.SourceWorkflowURI, SourceWorkflowSHA: c.SourceWorkflowSHA,
					SignerWorkflowURI: c.SignerWorkflowURI, SignerWorkflowSHA: c.SignerWorkflowSHA,
				},
				RepositoryID: c.RepositoryID, RunID: c.RunID, RunAttempt: c.RunAttempt, StartMS: c.StartMS,
				CutoffMS: c.CutoffMS,
			},
			Scope: protectedOwnerScope{ApprovedCommit: p.Scope.ApprovedCommit,
				ApprovedTree: p.Scope.ApprovedTree, Complete: p.Scope.Complete},
		}
		for key, unit := range p.Scope.Units {
			cfg.Scope.Units = append(cfg.Scope.Units, protectedOwnerUnit{
				FamilyID: key.FamilyID, ID: key.ID, InputSHA256: unit.InputSHA256,
				InvocationSHA256:    unit.InvocationSHA256,
				ApplicabilitySHA256: unit.ApplicabilitySHA256, ExceptionSHA256: unit.ExceptionSHA256,
			})
		}
		slices.SortFunc(cfg.Scope.Units, func(a, b protectedOwnerUnit) int {
			return compareProtectedV3Keys(protectedV3Key{a.FamilyID, a.ID}, protectedV3Key{b.FamilyID, b.ID})
		})
		return cfg
	}
	policy := ownerCommandFixture{root: policyRoot, policy: protectedOwnerPolicy{
		Schema: protectedOwnerPolicyV2Schema,
		Verifier: protectedOwnerVerifier{ExecutableSHA256: providerWitnessDigest(tool),
			TrustedRootSHA256: providerWitnessDigest(trusted), ScratchRoot: scratchRoot},
		Current:   seal("current", newProtectedV3Fixture(t, "canonical"), "fail", "1"),
		Candidate: seal("candidate", shadowPairCandidateFixture(t), "pass", "0"),
		NamedGo: &protectedOwnerNamedGo{Validator: protectedOwnerNamedGoValidator,
			ValidatorSHA256: binary, IDs: []string{key.ID}},
	}}
	var out, diagnostic bytes.Buffer
	code := runProtectedOwnerCommand(policy.args(t), &out, &diagnostic, func(ctx context.Context,
		pins protectedV3ShadowRolePins,
		left, right retainedOwnerShadowArm, _ githubCLIAttestationVerifier,
		validate func(protectedV3Key, protectedV3Fact, []byte) error,
	) protectedV3ShadowReport {
		return verifyOwnerRetainedPair(ctx, pins, left, right, func(a,
			b githubShadowCustodyArm) protectedV3ShadowReport {
			return verifyRetainedGitHubShadowPairWithAttester(ctx, pins, a, b, fixtures, validate)
		})
	})
	var report protectedOwnerCommandReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("owner command did not emit a structured report: %v: %s", err, &out)
	}
	r := report.Comparison
	if code != 1 || diagnostic.Len() != 0 || report.Schema != protectedOwnerReportSchema ||
		report.PolicySHA256 == "" ||
		r.Status != "failed" || r.Parity != "incomplete" || !r.ComparableRuns ||
		!r.Current.WitnessVerified || !r.Candidate.WitnessVerified || r.Candidate.Status !=
		"incomplete" ||
		!slices.Equal(r.Current.StandaloneNamedFailures, []protectedV3Key{key}) ||
		len(r.Current.Failures) != 0 || !slices.Equal(r.Candidate.Passed, []protectedV3Key{key}) ||
		slices.Contains(r.Common, key) || r.Timing != nil {
		t.Fatalf(
			"expected retained named FAIL and exact named PASS without full parity (exit %d): %s %s",
			code, &out, &diagnostic)
	}
}
