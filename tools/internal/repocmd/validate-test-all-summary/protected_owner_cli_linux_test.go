//go:build linux && amd64

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestProtectedOwnerCommandDispatchRefusesMissingPin(t *testing.T) {
	if split := slices.Index(os.Args, "--"); split != -1 {
		os.Args = append([]string{os.Args[0]}, os.Args[split+1:]...)
		main()
		t.Fatal("validator dispatcher returned instead of exiting")
	}
	cmd := exec.Command(os.Args[0],
		"-test.run=^TestProtectedOwnerCommandDispatchRefusesMissingPin$", "--",
		"compare-protected", "--policy-root", t.TempDir())
	raw, err := cmd.Output()
	var exit *exec.ExitError
	var result protectedOwnerCommandReport
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || json.Unmarshal(raw, &result) != nil ||
		result.Schema != protectedOwnerReportSchema || result.PolicySHA256 != "" ||
		result.Comparison.Status != "incomplete" || !strings.Contains(result.Comparison.ComparisonGap,
		"independent") {
		t.Fatalf("validator dispatch did not fail closed without independent policy: %v %s", err, raw)
	}
}

type ownerCommandFixture struct {
	root        string
	policy      protectedOwnerPolicy
	left, right retainedWriterFixture
}

func protectedCommandFixture(t *testing.T) ownerCommandFixture {
	t.Helper()
	owner := func() string {
		dir := t.TempDir()
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	left := makeRetainedWriterFixture(t, newProtectedV3Fixture(t, "canonical"),
		retainedFixtureOptions{primary: true})
	right := makeRetainedWriterFixture(t, shadowPairCandidateFixture(t), retainedFixtureOptions{})
	root := owner()
	put := func(directory, name string, raw []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(directory, name), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	arm := func(role string, r retainedWriterFixture) protectedOwnerArm {
		t.Helper()
		p, c := r.arm.Expected.Plan, r.arm.Expected.Custodian
		id := p.Identity
		observer := p.ProviderPolicy
		cfg := protectedOwnerArm{
			OwnerRoot: r.arm.Owner.Name(),
			Identity: protectedV3WireIdentity{
				RepositoryID: id.RepositoryID, RunID: id.RunID, RunAttempt: id.RunAttempt, JobID: id.JobID,
				ObserverSHA: id.ObserverSHA, CandidateSHA: id.CandidateSHA, CandidateTree: id.CandidateTree,
				BaseSHA: id.BaseSHA, AttemptID: id.AttemptID, Profile: id.Profile, Mode: id.Mode,
				Target:     id.Target,
				PlanSHA256: id.PlanSHA256, ContractSHA256: id.ContractSHA256,
				EnvironmentSHA256: id.EnvironmentSHA256,
			},
			Projection: p.Projection, StartMS: p.StartMS, CutoffMS: p.CutoffMS,
			Observer: protectedOwnerWorkflow{
				SourceRepositoryURI: observer.SourceRepositoryURI, SourceRef: observer.SourceRef,
				SourceSHA:         observer.SourceSHA,
				SourceWorkflowURI: r.arm.Expected.SourceWorkflowURI,
				SourceWorkflowSHA: r.arm.Expected.SourceWorkflowSHA,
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
				ApprovedTree: p.Scope.ApprovedTree,
				Complete:     p.Scope.Complete, Units: make([]protectedOwnerUnit, 0, len(p.Scope.Units))},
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
		put(root, role+"-plan.json", p.Plan)
		put(root, role+"-contract.json", p.Contract)
		delivery := filepath.Dir(r.index)
		put(delivery, "witness.json", r.arm.Witness)
		put(delivery, "bundle.json", r.arm.Bundle)
		put(delivery, "custody.json", r.arm.CustodyStatement)
		put(delivery, "custody.bundle.json", r.arm.CustodyAttestation)
		return cfg
	}

	tool := []byte("inert test fixture, not a verifier")
	trusted := []byte("{\"mediaType\":\"" + githubCLIRootMediaType + "\"}\n")
	put(root, "gh", tool)
	put(root, "trusted_root.jsonl", trusted)
	return ownerCommandFixture{root: root, left: left, right: right, policy: protectedOwnerPolicy{
		Schema: protectedOwnerPolicySchema,
		Verifier: protectedOwnerVerifier{ExecutableSHA256: providerWitnessDigest(tool),
			TrustedRootSHA256: providerWitnessDigest(trusted), ScratchRoot: owner()},
		Current: arm("current", left), Candidate: arm("candidate", right),
	}}
}

func (f ownerCommandFixture) args(t *testing.T) []string {
	t.Helper()
	raw := protectedV3JSON(t, f.policy)
	if err := os.WriteFile(filepath.Join(f.root, "policy.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{"--policy-root", f.root, "--policy-sha256", providerWitnessDigest(raw)}
}

func TestProtectedOwnerCommandLoadsScopedComparisonAndFailsClosed(t *testing.T) {
	f := protectedCommandFixture(t)
	selected := append(slices.Clone(f.left.attestations), f.right.attestations...)
	calls := 0
	compare := func(ctx context.Context, pins protectedV3ShadowRolePins, left,
		right retainedOwnerShadowArm,
		verifier githubCLIAttestationVerifier, validate func(protectedV3Key, protectedV3Fact,
			[]byte) error,
	) protectedV3ShadowReport {
		calls++
		if pins.Current.Identity != f.left.arm.Expected.Plan.Identity ||
			pins.Candidate.Identity != f.right.arm.Expected.Plan.Identity ||
			verifier.Scratch != f.policy.Verifier.ScratchRoot {
			t.Fatal("wrong independent role pins or verifier inputs")
		}
		return verifyOwnerRetainedPair(ctx, pins, left, right, func(a,
			b githubShadowCustodyArm) protectedV3ShadowReport {
			return verifyRetainedGitHubShadowPairWithAttester(ctx, pins, a, b, selected, validate)
		})
	}
	read := func(args []string, want int, compare protectedOwnerCompare) protectedOwnerCommandReport {
		t.Helper()
		var out, diagnostic bytes.Buffer
		rc := runProtectedOwnerCommand(args, &out, &diagnostic, compare)
		var r protectedOwnerCommandReport
		if rc != want || json.Unmarshal(out.Bytes(), &r) != nil || r.Schema !=
			protectedOwnerReportSchema {
			t.Fatalf("unexpected command result: exit %d stdout %s stderr %s", rc, &out, &diagnostic)
		}
		return r
	}

	args := f.args(t)
	r := read(args, 1, compare)
	if calls != 1 || r.PolicySHA256 != args[3] || r.Comparison.Status != "failed" ||
		r.Comparison.Parity != "incomplete" || !r.Comparison.ComparableRuns ||
		!slices.Equal(r.Comparison.Current.Failures, []protectedV3Key{protectedV3Wrapper}) ||
		!r.Comparison.Candidate.WitnessVerified || len(r.Comparison.Candidate.Passed) != 0 {
		t.Fatalf("scoped owner observation did not preserve failure or overclaimed log proof: %+v", r)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(f.right.index), "custody.bundle.json")); err !=
		nil {
		t.Fatal(err)
	}
	r = read(args, 1, compare)
	if calls != 2 || r.Comparison.Candidate.WitnessVerified || r.Comparison.Status != "failed" ||
		!slices.Contains(r.Comparison.Candidate.Gaps,
			"retained custody.bundle.json is absent or unavailable") {
		t.Fatalf("lost peer evidence rewrote verified failure: %+v", r)
	}
	if err := os.Remove(filepath.Join(filepath.Dir(f.left.index), "custody.bundle.json")); err != nil {
		t.Fatal(err)
	}
	r = read(args, 2, verifyOwnerRetainedGitHubShadowPair)
	if r.Comparison.Current.WitnessVerified || r.Comparison.Candidate.WitnessVerified ||
		r.Comparison.Status != "incomplete" ||
		!slices.Contains(r.Comparison.Current.Gaps,
			"retained custody.bundle.json is absent or unavailable") {
		t.Fatalf("the concrete path did not hold without custody inputs: %+v", r)
	}

	badPin := slices.Clone(args)
	badPin[3] = strings.Repeat("0", 64)
	if r := read(badPin, 2, compare); r.PolicySHA256 != "" || calls != 2 {
		t.Fatalf("wrong policy bytes reached evidence: %+v", r)
	}
	if err := os.Remove(filepath.Join(f.root, "gh")); err != nil {
		t.Fatal(err)
	}
	if r := read(args, 2, compare); !strings.Contains(r.Comparison.ComparisonGap,
		"offline verifier bytes") || calls != 2 {
		t.Fatalf("unavailable pinned verifier reached evidence: %+v", r)
	}
	f.policy.Candidate.OwnerRoot = f.policy.Current.OwnerRoot
	if r := read(f.args(t), 2, compare); !strings.Contains(r.Comparison.ComparisonGap,
		"disjoint") || calls != 2 {
		t.Fatalf("overlapping owner scopes reached evidence: %+v", r)
	}
}

func TestProtectedOwnerCommandValidatesOnlySupportedSmokeProof(t *testing.T) {
	key := protectedV3Key{ID: "host smoke linux-x64"}
	fact := protectedV3Fact{Artifact: "host-smoke.json", Target: "linux-x64", Mode: "run",
		Outcome: "passed"}
	valid := []byte(
		"{\"target\":\"linux-x64\",\"host\":\"linux-x64\",\"cases\":[{\"name" +
			"\":\"hello\",\"pass\":true,\"ran\":true,\"actual_exit\":0}]}")
	if err := validateProtectedOwnerArtifact(key, fact, valid); err != nil {
		t.Fatal(err)
	}
	if err := validateProtectedOwnerArtifact(protectedV3Key{ID: "bootstrap"}, fact, valid); err ==
		nil {
		t.Fatal("smoke bytes qualified as an unrelated wrapper log")
	}
	if err := validateProtectedOwnerArtifact(key, fact, []byte(
		`{"target":"linux-x64","host":"linux-x64","cases":[{"ran":true}]}`)); err == nil {
		t.Fatal("structurally bound smoke bytes substituted for approved case outcomes")
	}
}
