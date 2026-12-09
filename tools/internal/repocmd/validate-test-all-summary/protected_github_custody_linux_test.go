//go:build linux

package command

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type shadowCustodyAttestationFixture struct {
	policy          githubCLIAttestationPolicy
	subject, bundle []byte
	bundleObject    githubCLIObject
	verifiedResult  []byte
}

type shadowCustodyAttestationFixtures []shadowCustodyAttestationFixture

func (fixtures shadowCustodyAttestationFixtures) verifyAttestation(_ context.Context,
	policy githubCLIAttestationPolicy, subject, bundle []byte,
) (githubWitnessCertificate, error) {
	for _, f := range fixtures {
		if f.policy == policy && bytes.Equal(subject, f.subject) && bytes.Equal(bundle, f.bundle) {
			return normalizeGitHubCLIResult(f.verifiedResult, f.bundleObject, policy,
				providerWitnessDigest(subject))
		}
	}
	return githubWitnessCertificate{}, fmt.Errorf("no matching offline verifier test result")
}

func shadowCustodyAttestation(t *testing.T, policy githubCLIAttestationPolicy,
	subject []byte, verifiedAtMS int64,
) shadowCustodyAttestationFixture {
	t.Helper()
	_, _, bundle, result := githubCLIFixture(t)
	verified := result.object("verificationResult")
	cert := verified.object("signature").object("certificate")
	cert["sourceRepositoryIdentifier"] = strconv.FormatUint(policy.RepositoryID, 10)
	cert["sourceRepositoryURI"], cert["sourceRepositoryRef"], cert["sourceRepositoryDigest"] =
		policy.SourceRepositoryURI, policy.SourceRef, policy.SourceSHA
	cert["buildConfigURI"], cert["buildConfigDigest"] = policy.SourceWorkflowURI,
		policy.SourceWorkflowSHA
	cert["subjectAlternativeName"], cert["buildSignerURI"], cert["buildSignerDigest"] =
		policy.SignerWorkflowURI, policy.SignerWorkflowURI, policy.SignerWorkflowSHA
	cert["runInvocationURI"] = fmt.Sprintf("%s/actions/runs/%d/attempts/%d",
		policy.SourceRepositoryURI, policy.RunID, policy.RunAttempt)
	verified.object("statement")["subject"] = []any{map[string]any{"name": "retained",
		"digest": map[string]any{"sha256": providerWitnessDigest(subject)}}}
	verified["verifiedTimestamps"] = []any{map[string]any{"type": "Tlog",
		"uri":       "https://tlog.example.test",
		"timestamp": time.UnixMilli(verifiedAtMS).UTC().Format(time.RFC3339Nano)}}
	return shadowCustodyAttestationFixture{policy, bytes.Clone(subject), protectedV3JSON(t, bundle),
		bundle,
		protectedV3JSON(t, []githubCLIObject{result})}
}

func shadowCustodyArmFixture(t *testing.T, f protectedV3Fixture, custodyAt int64,
	change func(*githubShadowCustodyRecord),
) (githubShadowCustodyArm, shadowCustodyAttestationFixtures) {
	t.Helper()
	plan, evidence, _ := shadowPairArmFixture(t, f, protectedV3Projection{Kind: "commit"}, nil)
	id := plan.Identity
	sourceWorkflow := plan.ProviderPolicy.SourceRepositoryURI +
		"/.github/workflows/full.yml@refs/heads/main"
	sourceWorkflowSHA := strings.Repeat("1", 40)
	witness := shadowCustodyAttestation(t, githubCLIAttestationPolicy{
		githubWitnessPolicy: plan.ProviderPolicy, SourceWorkflowURI: sourceWorkflow,
		SourceWorkflowSHA: sourceWorkflowSHA, RepositoryID: id.RepositoryID, RunID: id.RunID,
		RunAttempt: id.RunAttempt, StartMS: plan.StartMS, CutoffMS: plan.CutoffMS,
	}, evidence.Witness, 160)
	evidence.Bundle = witness.bundle

	custodyRepo := "https://github.com/example/retained-custody"
	custodyWorkflow := custodyRepo + "/.github/workflows/custody.yml@refs/heads/main"
	custodian := githubCLIAttestationPolicy{
		githubWitnessPolicy: githubWitnessPolicy{
			SourceRepositoryURI: custodyRepo, SourceRef: "refs/heads/main", SourceSHA: strings.Repeat("2",
				40),
			SignerWorkflowURI: custodyWorkflow, SignerWorkflowSHA: strings.Repeat("3", 40),
		},
		SourceWorkflowURI: custodyWorkflow, SourceWorkflowSHA: strings.Repeat("3", 40),
		RepositoryID: id.RepositoryID + 10, RunID: id.RunID + 11, RunAttempt: 1, StartMS: 140,
		CutoffMS: 300,
	}
	index := []byte("retained final index for " + id.AttemptID + "\n")
	observation := githubShadowCustodyRecord{
		Schema: githubShadowCustodySchema, RepositoryID: id.RepositoryID, RunID: id.RunID,
		JobID: id.JobID, RunAttempt: id.RunAttempt, ObserverSHA: id.ObserverSHA,
		SourceRepo: plan.ProviderPolicy.SourceRepositoryURI, SourceRef: plan.ProviderPolicy.SourceRef,
		SourceSHA: plan.ProviderPolicy.SourceSHA, SourceWorkflow: sourceWorkflow,
		SourceWorkflowSHA: sourceWorkflowSHA,
		SignerWorkflow:    plan.ProviderPolicy.SignerWorkflowURI,
		SignerWorkflowSHA: plan.ProviderPolicy.SignerWorkflowSHA,
		WitnessSHA256:     providerWitnessDigest(evidence.Witness),
		BundleSHA256:      providerWitnessDigest(evidence.Bundle),
		IndexSHA256:       providerWitnessDigest(index),
	}
	if change != nil {
		change(&observation)
	}
	statement := protectedV3JSON(t, observation)
	custody := shadowCustodyAttestation(t, custodian, statement, custodyAt)
	return githubShadowCustodyArm{
		Expected: githubShadowCustodyExpectation{plan, sourceWorkflow, sourceWorkflowSHA, custodian},
		Retained: githubShadowCustodyInput{evidence, index, statement, custody.bundle},
	}, shadowCustodyAttestationFixtures{witness, custody}
}

func TestRetainedGitHubShadowPairJoinsExactCustodyAndWitnesses(t *testing.T) {
	current, candidate := newProtectedV3Fixture(t, "canonical"), shadowPairCandidateFixture(t)
	current.witness.Facts = []protectedV3Fact{current.fact(protectedV3Go, "passed", 121)}
	candidate.witness.Facts = []protectedV3Fact{candidate.fact(protectedV3Go, "passed", 118)}
	left, leftAttestations := shadowCustodyArmFixture(t, current, 170, nil)
	right, rightAttestations := shadowCustodyArmFixture(t, candidate, 174, nil)
	pins := shadowPairTestPins(left.Expected.Plan, right.Expected.Plan)
	result := verifyRetainedGitHubShadowPairWithAttester(t.Context(), pins, left, right,
		append(leftAttestations, rightAttestations...), validateV3Fixture)
	if !result.ComparableRuns || !result.Current.WitnessVerified ||
		!result.Candidate.WitnessVerified ||
		!slices.Equal(result.Current.Passed, []protectedV3Key{protectedV3Go}) ||
		!slices.Equal(result.Candidate.Passed, []protectedV3Key{protectedV3Go}) ||
		result.Timing == nil || result.Parity != "incomplete" || result.Status != "incomplete" {
		t.Fatalf("exact per-job attestations did not feed the pair: %+v", result)
	}
	result = verifyRetainedGitHubShadowPair(t.Context(), pins, left, right,
		githubCLIAttestationVerifier{}, validateV3Fixture)
	if result.ComparableRuns || result.Current.WitnessVerified || result.Candidate.WitnessVerified ||
		result.Status != "incomplete" || result.Timing != nil {
		t.Fatalf("retained bytes alone bypassed the concrete pinned offline verifier: %+v", result)
	}
}

func TestRetainedGitHubShadowPairRefusesMissingOrWrongCustody(t *testing.T) {
	current := newProtectedV3Fixture(t, "canonical")
	failure := current.fact(protectedV3Wrapper, "failed", 118)
	failure.Artifact, failure.ArtifactSHA256 = "", ""
	current.witness.RetainedFailure = &failure
	left, leftAttestations := shadowCustodyArmFixture(t, current, 170, nil)
	for _, tc := range []struct {
		name   string
		change func(*githubShadowCustodyArm)
		wrong  func(*githubShadowCustodyRecord)
		at     int64
	}{
		{name: "missing statement",
			change: func(a *githubShadowCustodyArm) { a.Retained.Statement = nil }},
		{name: "unattested statement",
			change: func(a *githubShadowCustodyArm) { a.Retained.Attestation = nil }},
		{name: "missing index", change: func(a *githubShadowCustodyArm) { a.Retained.Index = nil }},
		{name: "wrong index bytes",
			change: func(a *githubShadowCustodyArm) { a.Retained.Index = left.Retained.Index }},
		{name: "wrong witness bytes", change: func(a *githubShadowCustodyArm) {
			a.Retained.Evidence.Witness = left.Retained.Evidence.Witness
		}},
		{name: "wrong bundle bytes", change: func(a *githubShadowCustodyArm) {
			a.Retained.Evidence.Bundle = append(bytes.Clone(a.Retained.Evidence.Bundle), '\n')
		}},
		{name: "different repository", wrong: func(r *githubShadowCustodyRecord) { r.RepositoryID++ }},
		{name: "different run", wrong: func(r *githubShadowCustodyRecord) { r.RunID++ }},
		{name: "different job", wrong: func(r *githubShadowCustodyRecord) { r.JobID-- }},
		{name: "different provider attempt",
			wrong: func(r *githubShadowCustodyRecord) { r.RunAttempt++ }},
		{name: "different observer",
			wrong: func(r *githubShadowCustodyRecord) { r.ObserverSHA = strings.Repeat("4", 40) }},
		{name: "different workflow", wrong: func(r *githubShadowCustodyRecord) {
			r.SourceWorkflowSHA = strings.Repeat("4", 40)
		}},
		{name: "not the pinned custodian signer", change: func(a *githubShadowCustodyArm) {
			a.Expected.Custodian.SignerWorkflowSHA = strings.Repeat("4", 40)
		}},
		{name: "same source repository as observer", change: func(a *githubShadowCustodyArm) {
			a.Expected.Custodian.githubWitnessPolicy = a.Expected.Plan.ProviderPolicy
		}},
		{name: "custody predates observer attestation", at: 150},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := shadowPairCandidateFixture(t)
			candidate.witness.Facts = []protectedV3Fact{candidate.fact(protectedV3Go, "passed", 118)}
			at := tc.at
			if at == 0 {
				at = 174
			}
			right, rightAttestations := shadowCustodyArmFixture(t, candidate, at, tc.wrong)
			pins := shadowPairTestPins(left.Expected.Plan, right.Expected.Plan)
			if tc.change != nil {
				tc.change(&right)
			}
			result := verifyRetainedGitHubShadowPairWithAttester(t.Context(), pins, left, right,
				append(slices.Clone(leftAttestations), rightAttestations...), validateV3Fixture)
			if result.ComparableRuns || !result.Current.WitnessVerified ||
				result.Candidate.WitnessVerified ||
				!slices.Equal(result.Current.Failures, []protectedV3Key{protectedV3Wrapper}) ||
				len(result.Candidate.Passed) != 0 || result.Parity != "incomplete" ||
				result.Status != "failed" || result.Timing != nil {
				t.Fatalf("unsafe custody input qualified or erased independent failure: %+v", result)
			}
		})
	}
}
