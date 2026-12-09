package command

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type shadowPairFixtureVerifier []fixtureGitHubAuthority

func (v shadowPairFixtureVerifier) verifyGitHubWitness(ctx context.Context, subject,
	bundle []byte) (
	githubWitnessCertificate, githubWitnessCustody, error,
) {
	for _, fixture := range v {
		if cert, custody, err := fixture.verifyGitHubWitness(ctx, subject, bundle); err == nil {
			return cert, custody, nil
		}
	}
	return githubWitnessCertificate{}, githubWitnessCustody{}, fmt.Errorf(
		"no test fixture for these bytes")
}

func shadowPairCandidateFixture(t *testing.T) protectedV3Fixture {
	t.Helper()
	f := newProtectedV3Fixture(t, "canonical")
	f.id.JobID++
	f.id.AttemptID += "-candidate"
	f.plan.Identity = f.id.shadowIdentity
	f.id.PlanSHA256 = providerWitnessDigest(protectedV3JSON(t, f.plan))
	f.witness.Identity = f.id
	return f
}

func shadowPairArmFixture(t *testing.T, f protectedV3Fixture, projection protectedV3Projection,
	change func(map[string]any),
) (protectedV3ShadowPlan, protectedV3ShadowEvidence, fixtureGitHubAuthority) {
	t.Helper()
	plan := protectedV3ShadowPlan{Identity: f.id, Projection: projection,
		StartMS: 100, CutoffMS: 200, Plan: protectedV3JSON(t, f.plan),
		Contract: f.contract, Scope: f.scope, ProviderPolicy: f.policy}
	doc := syntheticV3Wire(t, f)
	doc["schema"], doc["projection"] = protectedV3ShadowWireSchema, projection
	doc["clock_basis"] = protectedV3ShadowClockBasis
	if change != nil {
		change(doc)
	}
	raw := protectedV3JSON(t, doc)
	proof := syntheticV3WireProof(t, f, raw)
	return plan, protectedV3ShadowEvidence{Witness: raw, Bundle: proof.bundle, Artifacts: f.files},
		proof
}

func shadowPairTestPins(left, right protectedV3ShadowPlan) protectedV3ShadowRolePins {
	return protectedV3ShadowRolePins{
		Current:   protectedV3ShadowRolePin{left.Identity, left.ProviderPolicy},
		Candidate: protectedV3ShadowRolePin{right.Identity, right.ProviderPolicy},
	}
}

func TestProtectedV3ShadowPairReportsExactCurrentAndCandidateEvidence(t *testing.T) {
	current := newProtectedV3Fixture(t, "canonical")
	candidate := shadowPairCandidateFixture(t)
	candidate.policy.SignerWorkflowURI = strings.Replace(candidate.policy.SignerWorkflowURI,
		"build.yml", "candidate.yml", 1)
	projection := protectedV3Projection{Kind: "pull-request-merge",
		HeadSHA: strings.Repeat("1", 40), MergeSHA: current.id.CandidateSHA}
	joint := protectedV3Key{ID: "ownership production audit"}
	currentOnly := protectedV3Key{ID: "generated api docs"}
	candidate.witness.RunStartMS = 108
	current.witness.Facts = []protectedV3Fact{
		current.fact(protectedV3CGO, "exception", 111), current.fact(protectedV3Go, "passed", 121),
		current.fact(joint, "passed", 121), current.fact(currentOnly, "passed", 110),
	}
	candidate.witness.Facts = []protectedV3Fact{
		candidate.fact(protectedV3CGO, "exception", 111), candidate.fact(protectedV3Go, "passed", 116),
		candidate.fact(joint, "passed", 119), candidate.fact(protectedV3Wrapper, "passed", 110),
	}
	left, leftEvidence, leftProof := shadowPairArmFixture(t, current, projection, nil)
	right, rightEvidence, rightProof := shadowPairArmFixture(t, candidate, projection, nil)
	pins := shadowPairTestPins(left, right)
	check := func() protectedV3ShadowReport {
		return verifyProtectedV3ShadowPair(t.Context(), pins, left, right, leftEvidence, rightEvidence,
			shadowPairFixtureVerifier{leftProof, rightProof}, validateV3Fixture)
	}
	result := check()
	if !result.ComparableRuns || !result.Current.WitnessVerified ||
		!result.Candidate.WitnessVerified ||
		result.Status != "incomplete" || result.Parity != "incomplete" ||
		!slices.Contains(result.Common, protectedV3Go) ||
		!slices.Equal(result.Added, []protectedV3Key{protectedV3Wrapper}) ||
		!slices.Equal(result.Missing, []protectedV3Key{currentOnly}) || len(result.Different) != 0 ||
		!slices.Contains(result.Current.Passed, protectedV3Go) ||
		!slices.Contains(result.Candidate.Passed, protectedV3Wrapper) ||
		!slices.Equal(result.Current.Exceptions, []protectedV3Key{protectedV3CGO}) ||
		!slices.Equal(result.Candidate.Exceptions, []protectedV3Key{protectedV3CGO}) ||
		result.Timing == nil || !result.Timing.Partial ||
		result.Timing.Current.ElapsedMS != 16 || result.Timing.Candidate.ElapsedMS != 8 ||
		!slices.Equal(result.Timing.Current.Keys, []protectedV3Key{joint, protectedV3Go}) ||
		!slices.Equal(result.Timing.Candidate.Keys, []protectedV3Key{protectedV3Go}) {
		t.Fatalf("wrong same-tree comparison of observed facts: %+v", result)
	}
	for _, basis := range []string{"", "observer-step-start-ms.v1"} {
		right, rightEvidence, rightProof = shadowPairArmFixture(t, candidate, projection, func(
			doc map[string]any) {
			if basis == "" {
				delete(doc, "clock_basis")
			} else {
				doc["clock_basis"] = basis
			}
		})
		result = check()
		if !result.ComparableRuns || result.Timing != nil {
			t.Fatalf("missing or different clock basis produced paired timing: %+v", result)
		}
	}
	candidate.witness.RunStartMS = 0
	right, rightEvidence, rightProof = shadowPairArmFixture(t, candidate, projection, nil)
	result = check()
	if !result.ComparableRuns || result.Timing != nil {
		t.Fatalf("substituted a clock or produced an unpaired timing: %+v", result)
	}
	candidate.witness.RunStartMS = 108
	right, rightEvidence, rightProof = shadowPairArmFixture(t, candidate, projection, nil)
	rightEvidence.Artifacts = nil
	result = check()
	if !result.ComparableRuns || result.Timing != nil || !slices.Contains(result.Missing,
		protectedV3Go) ||
		!slices.Contains(result.Candidate.Unavailable, protectedV3ShadowGap{protectedV3Go,
			"unqualified_terminal"}) {
		t.Fatalf("a claimed artifact without retained bytes qualified: %+v", result)
	}
	right, rightEvidence, rightProof = shadowPairArmFixture(t, candidate, projection, func(
		doc map[string]any) {
		rows := doc["terminals"].([]map[string]any)
		rows[1]["id"] = "not-an-approved-id"
	})
	result = check()
	if !result.ComparableRuns || result.Status != "incomplete" ||
		!slices.Contains(result.Missing, protectedV3Go) ||
		!slices.Contains(result.Candidate.Gaps,
			"unknown or invalid protected v3 terminals were refused") {
		t.Fatalf("unknown input counted as the expected terminal: %+v", result)
	}
}

func TestProtectedV3ShadowPairKeepsRetainedRequiredFailureWithoutPeer(t *testing.T) {
	current := newProtectedV3Fixture(t, "canonical")
	candidate := shadowPairCandidateFixture(t)
	projection := protectedV3Projection{Kind: "commit"}
	failure := current.fact(protectedV3Wrapper, "failed", 118)
	failure.Artifact, failure.ArtifactSHA256 = "", ""
	current.witness.RetainedFailure = &failure
	left, leftEvidence, leftProof := shadowPairArmFixture(t, current, projection, nil)
	leftEvidence.Artifacts = nil
	right, rightEvidence, rightProof := shadowPairArmFixture(t, candidate, projection, nil)
	pins := shadowPairTestPins(left, right)
	for _, peerAvailable := range []bool{true, false} {
		evidence := rightEvidence
		if !peerAvailable {
			evidence = protectedV3ShadowEvidence{}
		}
		result := verifyProtectedV3ShadowPair(t.Context(), pins, left, right, leftEvidence, evidence,
			shadowPairFixtureVerifier{leftProof, rightProof}, validateV3Fixture)
		if result.Status != "failed" || result.Current.Status != "failed" ||
			result.Candidate.Status != "incomplete" || result.Parity != "incomplete" ||
			!slices.Equal(result.Current.Failures, []protectedV3Key{protectedV3Wrapper}) ||
			result.ComparableRuns != peerAvailable || len(result.MissedFailures) != 0 ||
			slices.Contains(result.Missing, protectedV3Wrapper) != peerAvailable {
			t.Fatalf("retained failure changed with peer availability %t: %+v", peerAvailable, result)
		}
	}
	result := verifyProtectedV3ShadowPair(t.Context(), pins, left, right, leftEvidence, rightEvidence,
		nil, validateV3Fixture)
	if result.ComparableRuns || result.Status != "incomplete" || len(result.Current.Failures) != 0 {
		t.Fatalf("unverified failure counted as an independent observation: %+v", result)
	}
}

func TestProtectedV3ShadowPairRejectsInexactPairOrUnboundProjection(t *testing.T) {
	current := newProtectedV3Fixture(t, "canonical")
	projection := protectedV3Projection{Kind: "pull-request-merge",
		HeadSHA: strings.Repeat("1", 40), MergeSHA: current.id.CandidateSHA}
	left, leftEvidence, leftProof := shadowPairArmFixture(t, current, projection, nil)
	for _, tc := range []struct {
		name   string
		change func(map[string]any)
	}{
		{"stale base", func(doc map[string]any) {
			doc["identity"].(map[string]any)["base_sha"] = strings.Repeat("2", 40)
		}},
		{"wrong tree", func(doc map[string]any) {
			doc["identity"].(map[string]any)["candidate_tree"] = strings.Repeat("2", 40)
		}},
		{"wrong head", func(doc map[string]any) {
			actual := projection
			actual.HeadSHA = strings.Repeat("2", 40)
			doc["projection"] = actual
		}},
		{"wrong merge", func(doc map[string]any) {
			actual := projection
			actual.MergeSHA = strings.Repeat("2", 40)
			doc["projection"] = actual
		}},
		{"unprojected v1", func(doc map[string]any) {
			delete(doc, "projection")
			delete(doc, "clock_basis")
			doc["schema"] = protectedV3WireSchema
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := shadowPairCandidateFixture(t)
			right, rightEvidence, rightProof := shadowPairArmFixture(t, candidate, projection, tc.change)
			result := verifyProtectedV3ShadowPair(t.Context(), shadowPairTestPins(left, right),
				left, right, leftEvidence, rightEvidence,
				shadowPairFixtureVerifier{leftProof, rightProof}, validateV3Fixture)
			if result.ComparableRuns || !result.Current.WitnessVerified ||
				result.Candidate.WitnessVerified ||
				result.Status != "incomplete" || result.Timing != nil {
				t.Fatalf("mismatched observations qualified: %+v", result)
			}
		})
	}
	candidate := shadowPairCandidateFixture(t)
	otherProjection := projection
	otherProjection.HeadSHA = strings.Repeat("2", 40)
	right, rightEvidence, rightProof := shadowPairArmFixture(t, candidate, otherProjection, nil)
	result := verifyProtectedV3ShadowPair(t.Context(), shadowPairTestPins(left, right), left, right,
		leftEvidence, rightEvidence,
		shadowPairFixtureVerifier{leftProof, rightProof}, validateV3Fixture)
	if result.ComparableRuns || !result.Candidate.WitnessVerified || result.Status != "incomplete" {
		t.Fatalf("separately valid but different projections were compared: %+v", result)
	}
	result = verifyProtectedV3ShadowPair(t.Context(), shadowPairTestPins(left, left), left, left,
		leftEvidence, leftEvidence,
		shadowPairFixtureVerifier{leftProof}, validateV3Fixture)
	if result.ComparableRuns || result.Candidate.WitnessVerified || result.Status != "incomplete" {
		t.Fatalf("one attempt was accepted as two independent arms: %+v", result)
	}
	advisory := newProtectedV3Fixture(t, "advisory")
	right, rightEvidence, rightProof = shadowPairArmFixture(t, advisory, projection, nil)
	result = verifyProtectedV3ShadowPair(t.Context(), shadowPairTestPins(left, right), left, right,
		leftEvidence, rightEvidence,
		shadowPairFixtureVerifier{leftProof, rightProof}, validateV3Fixture)
	if result.ComparableRuns || result.Candidate.WitnessVerified || result.Status != "incomplete" {
		t.Fatalf("advisory evidence entered the full/full comparison: %+v", result)
	}
}

func TestProtectedV3ShadowPairRequiresIndependentRolePins(t *testing.T) {
	current, candidate := newProtectedV3Fixture(t, "canonical"), shadowPairCandidateFixture(t)
	projection := protectedV3Projection{Kind: "commit"}
	failure := current.fact(protectedV3Wrapper, "failed", 118)
	current.witness.RetainedFailure = &failure
	candidate.witness.Facts = []protectedV3Fact{candidate.fact(protectedV3Go, "passed", 120)}
	left, leftEvidence, leftProof := shadowPairArmFixture(t, current, projection, nil)
	right, rightEvidence, rightProof := shadowPairArmFixture(t, candidate, projection, nil)
	pins := shadowPairTestPins(left, right)
	verifier := shadowPairFixtureVerifier{leftProof, rightProof}
	for _, tc := range []struct {
		name, gap string
		change    func(*protectedV3ShadowRolePins)
		swap      bool
	}{
		{"missing role", "independent current and candidate role pins are required",
			func(p *protectedV3ShadowRolePins) { p.Candidate = protectedV3ShadowRolePin{} }, false},
		{"reused job", "independent role pins do not identify distinct attempts",
			func(p *protectedV3ShadowRolePins) { p.Candidate.Identity.JobID = p.Current.Identity.JobID },
			false},
		{"different provider attempt",
			"attempt or provider policy does not match its independent role pin",
			func(p *protectedV3ShadowRolePins) { p.Candidate.Identity.RunAttempt++ }, false},
		{"different provider role policy",
			"attempt or provider policy does not match its independent role pin",
			func(p *protectedV3ShadowRolePins) {
				p.Current.ProviderPolicy.SourceRef = "refs/heads/other"
			}, false},
		{"swapped inputs", "attempt or provider policy does not match its independent role pin", nil,
			true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expected := pins
			if tc.change != nil {
				tc.change(&expected)
			}
			x, y, xEvidence, yEvidence := left, right, leftEvidence, rightEvidence
			if tc.swap {
				x, y, xEvidence, yEvidence = y, x, yEvidence, xEvidence
			}
			result := verifyProtectedV3ShadowPair(t.Context(), expected, x, y, xEvidence, yEvidence,
				verifier, validateV3Fixture)
			if result.ComparableRuns || result.ComparisonGap != tc.gap || result.Parity != "incomplete" ||
				result.Status != "failed" || result.Current.WitnessVerified ||
				result.Candidate.WitnessVerified ||
				len(result.Current.Failures)+len(result.Candidate.Passed)+len(result.Common) != 0 ||
				len(result.MissedFailures) != 0 || result.Timing != nil ||
				!slices.Equal(result.UnassignedFailures,
					[]protectedV3ShadowFailure{{left.Identity, projection, protectedV3Wrapper}}) {
				t.Fatalf("an unproven role was assigned or a witnessed failure was lost: %+v", result)
			}
		})
	}
	result := verifyProtectedV3ShadowPair(t.Context(), protectedV3ShadowRolePins{}, left, right,
		protectedV3ShadowEvidence{}, rightEvidence, verifier, validateV3Fixture)
	if result.Status != "incomplete" || len(result.UnassignedFailures) != 0 {
		t.Fatalf("failure without authenticated left bytes was counted: %+v", result)
	}
}

func TestProtectedV3ShadowPairRequiresEqualCompleteApprovedPolicies(t *testing.T) {
	current := newProtectedV3Fixture(t, "canonical")
	projection := protectedV3Projection{Kind: "commit"}
	current.witness.Facts = []protectedV3Fact{current.fact(protectedV3Wrapper, "failed", 118)}
	left, leftEvidence, leftProof := shadowPairArmFixture(t, current, projection, nil)
	for _, tc := range []struct {
		name   string
		change func(*protectedV3Scope)
	}{
		{"same policy", nil},
		{"different invocation", func(s *protectedV3Scope) {
			p := s.Units[protectedV3Go]
			p.InvocationSHA256 = strings.Repeat("1", 64)
			s.Units[protectedV3Go] = p
		}},
		{"different exception", func(s *protectedV3Scope) {
			p := s.Units[protectedV3CGO]
			p.ExceptionSHA256 = ""
			s.Units[protectedV3CGO] = p
		}},
		{"missing unit policy", func(s *protectedV3Scope) {
			delete(s.Units, protectedV3Go)
		}},
		{"incomplete scope", func(s *protectedV3Scope) { s.Complete = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := shadowPairCandidateFixture(t)
			candidate.witness.Facts = []protectedV3Fact{candidate.fact(protectedV3Wrapper, "passed", 121)}
			right, rightEvidence, rightProof := shadowPairArmFixture(t, candidate, projection, nil)
			if tc.change != nil {
				tc.change(&right.Scope)
			}
			result := verifyProtectedV3ShadowPair(t.Context(), shadowPairTestPins(left, right),
				left, right, leftEvidence, rightEvidence, shadowPairFixtureVerifier{leftProof, rightProof},
				validateV3Fixture)
			if !result.Current.WitnessVerified || !result.Candidate.WitnessVerified ||
				result.Status != "failed" || result.Parity != "incomplete" ||
				!slices.Equal(result.Current.Failures, []protectedV3Key{protectedV3Wrapper}) {
				t.Fatalf("policy change erased an independent verdict: %+v", result)
			}
			if tc.change == nil {
				if !result.ComparableRuns || !slices.Equal(result.Different, []protectedV3Key{
					protectedV3Wrapper}) ||
					!slices.Equal(result.MissedFailures, []protectedV3Key{protectedV3Wrapper}) ||
					result.Timing == nil {
					t.Fatalf("an observed difference under identical policy was not reported: %+v", result)
				}
			} else if result.ComparableRuns || len(result.Different)+len(result.MissedFailures)+len(
				result.Common) != 0 ||
				result.Timing != nil || result.ComparisonGap !=
				"both arms need the same complete approved unit and exception policy" {
				t.Fatalf("different or incomplete policy was passed off as observed drift: %+v", result)
			}
		})
	}
}
