//go:build linux && amd64

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestProtectedOwnerNamedGoUsesIndependentApproval(t *testing.T) {
	f := protectedCommandFixture(t)
	key := protectedV3Go
	const pkg = "tetra_language/compiler"
	const source = "compiler/refusal_test.go"
	const fixture = "compiler/testdata/refusal.dat"
	oid := strings.Repeat("a", 40)
	binary, err := ownerNamedGoExecutableDigest()
	if err != nil {
		t.Fatal(err)
	}
	f.policy.Schema = protectedOwnerPolicyV2Schema
	f.policy.NamedGo = &protectedOwnerNamedGo{
		Validator: protectedOwnerNamedGoValidator, ValidatorSHA256: binary, IDs: []string{key.ID},
	}
	var revision string
	for i, role := range []string{"current", "candidate"} {
		stored := []retainedWriterFixture{f.left, f.right}[i]
		cfg := []*protectedOwnerArm{&f.policy.Current, &f.policy.Candidate}[i]
		p := stored.arm.Expected.Plan
		var plan testallplan.NestedPlan
		if err := json.Unmarshal(p.Plan, &plan); err != nil {
			t.Fatal(err)
		}
		pin := func(path string) testallplan.GoRosterInput {
			return testallplan.GoRosterInput{Revision: testallplan.Revision{Path: path, OID: oid},
				Mode: "100644"}
		}
		roster := testallplan.GoRoster{
			Schema: testallplan.GoRosterSchema, Protocol: testallplan.GoRosterProtocol,
			Coverage:     testallplan.GoRosterSubset,
			ApprovedTree: p.Scope.ApprovedTree, Tree: p.Identity.CandidateTree, Profile: p.Identity.Profile,
			Platform: p.Identity.Target, Patterns: []string{"./...", "./compiler/...", "./cli/...",
				"./tools/..."},
			Environment: maps.Clone(canonicalGoEnv), Assertions: []testallplan.GoRosterInput{pin(fixture)},
			Packages: []testallplan.GoRosterPackage{{ImportPath: pkg, Directory: "compiler",
				Files: []testallplan.GoRosterInput{pin(source)}, Cases: []testallplan.GoRosterCase{{
					Name: "TestRefusal", Assertion: source}}}},
		}
		rawRoster := protectedV3JSON(t, roster)
		for j := range plan.NestedInventory.Families {
			family := &plan.NestedInventory.Families[j]
			if family.ID != canonicalGoFamily {
				continue
			}
			family.Environment = roster.Environment
			family.SnapshotSHA256 = providerWitnessDigest(rawRoster)
			family.Inputs = []testallplan.Revision{pin(fixture).Revision, pin(source).Revision}
			family.Required[0].Assertion = source
			family.Required = append(family.Required, testallplan.Child{ID: "go-package/" + pkg,
				ResultMode: testallplan.GoPackageTerminal, Target: p.Identity.Target})
			family.RevisionSHA256, err = family.Digest()
			if err != nil {
				t.Fatal(err)
			}
			revision = family.RevisionSHA256
		}
		var contract map[string]any
		if err := json.Unmarshal(p.Contract, &contract); err != nil {
			t.Fatal(err)
		}
		var revisions []map[string]string
		for _, binding := range [][2]string{
			{source, "oracle"}, {fixture, "fixture"}, {"go.work", "discovery"}, {"scripts/ci/test.sh",
				"adapter"},
			{"tools/internal/repocmd/validate-test-all-summary/capture_go.go", "adapter"},
			{"tools/internal/repocmd/validate-test-all-summary/capture_go_events.go", "adapter"},
		} {
			revisions = append(revisions, map[string]string{"path": binding[0], "role": binding[1],
				"git_mode": "100644", "git_oid": oid})
		}
		contract["revisions"] = revisions
		rawContract := protectedV3JSON(t, contract)
		plan.ContractSHA256 = providerWitnessDigest(rawContract)
		rawPlan := protectedV3JSON(t, plan)
		cfg.Identity.PlanSHA256, cfg.Identity.ContractSHA256 = providerWitnessDigest(rawPlan),
			plan.ContractSHA256
		for name, raw := range map[string][]byte{"plan.json": rawPlan, "contract.json": rawContract,
			"go-roster.json": rawRoster} {
			if err := os.WriteFile(filepath.Join(f.root, role+"-"+name), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}

	calls := 0
	fixtures := append(slices.Clone(f.left.attestations), f.right.attestations...)
	check := func(ctx context.Context, pins protectedV3ShadowRolePins, left,
		right retainedOwnerShadowArm,
		_ githubCLIAttestationVerifier, validate func(protectedV3Key, protectedV3Fact, []byte) error,
	) protectedV3ShadowReport {
		calls++
		raw := []byte(
			" { \"Action\":\"pass\", \"Package\":\"tetra_language/compiler\", \"Test\":\"TestRefusal\" }\n")
		policy := left.Expected.Plan.Scope.Units[key]
		fact := protectedV3Fact{Key: key, Mode: testallplan.ResultRun, Target: testallplan.FullPlatform,
			Revision: revision, InputSHA256: policy.InputSHA256, InvocationSHA256: policy.InvocationSHA256,
			ApplicabilitySHA256: policy.ApplicabilitySHA256, Action: "pass", Outcome: "passed",
			Artifact: captureDir + "/canonical-go-terminals/" + providerWitnessDigest([]byte(
				canonicalGoFamily+"\x00"+key.ID)) + ".jsonl",
			ArtifactSHA256: providerWitnessDigest(raw)}
		if err := validate(key, fact, raw); err != nil {
			t.Fatalf("explicit independent fixture did not reach the named semantic check: %v", err)
		}
		if err := validate(protectedV3Key{FamilyID: canonicalGoFamily, ID: "./compiler/TestOther"},
			fact, raw); err == nil {
			t.Fatal("named action substituted for a different case")
		}
		return verifyOwnerRetainedPair(ctx, pins, left, right, func(a,
			b githubShadowCustodyArm) protectedV3ShadowReport {
			return verifyRetainedGitHubShadowPairWithAttester(ctx, pins, a, b, fixtures, validate)
		})
	}
	run := func() protectedOwnerCommandReport {
		t.Helper()
		var output, diagnostic bytes.Buffer
		var report protectedOwnerCommandReport
		if code := runProtectedOwnerCommand(f.args(t), &output, &diagnostic, check); code != 2 ||
			json.Unmarshal(output.Bytes(), &report) != nil || report.Comparison.Status != "incomplete" {
			t.Fatalf("command without matching retained v2 evidence did not stay incomplete: %s %s",
				&output, &diagnostic)
		}
		return report
	}
	if result := run(); calls != 1 || result.Comparison.Current.WitnessVerified ||
		result.Comparison.Candidate.WitnessVerified {
		t.Fatalf("approved policy or raw named line was treated as retained proof: %+v", result)
	}
	f.policy.NamedGo.ValidatorSHA256 = providerWitnessDigest([]byte("different validator"))
	if result := run(); calls != 1 || !strings.Contains(result.Comparison.ComparisonGap,
		"independent executable pin") {
		t.Fatalf("named approval accepted a different running validator: %+v", result)
	}
	f.policy.NamedGo.ValidatorSHA256 = binary
	if err := os.Remove(filepath.Join(f.root, "candidate-go-roster.json")); err != nil {
		t.Fatal(err)
	}
	if result := run(); calls != 1 || !strings.Contains(result.Comparison.ComparisonGap,
		"candidate approved Go roster is unavailable") {
		t.Fatalf("candidate evidence substituted for a missing independent roster: %+v", result)
	}
}
