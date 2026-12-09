package command

import (
	"context"
	"fmt"
	"maps"
	"slices"
)

type protectedV3Projection struct {
	Kind     string `json:"kind"`
	HeadSHA  string `json:"head_sha,omitempty"`
	MergeSHA string `json:"merge_sha,omitempty"`
}

func (p protectedV3Projection) validFor(id protectedIdentity) bool {
	switch p.Kind {
	case "commit":
		return p.HeadSHA == "" && p.MergeSHA == ""
	case "pull-request-head":
		return p.HeadSHA == id.CandidateSHA && p.MergeSHA == ""
	case "pull-request-merge":
		return p.MergeSHA == id.CandidateSHA && p.HeadSHA != p.MergeSHA &&
			len(p.HeadSHA) == len(id.CandidateSHA) && gitObjectID.MatchString(p.HeadSHA)
	default:
		return false
	}
}

type protectedV3ShadowPlan struct {
	Identity          protectedIdentity
	Projection        protectedV3Projection
	StartMS, CutoffMS int64
	Plan, Contract    []byte
	Scope             protectedV3Scope
	ProviderPolicy    githubWitnessPolicy
}

type protectedV3ShadowEvidence struct {
	Witness, Bundle []byte
	Artifacts       map[string][]byte
	joinOriginals   protectedV3OriginalJoin
}

type protectedV3ShadowRolePin struct {
	Identity       protectedIdentity
	ProviderPolicy githubWitnessPolicy
}

type protectedV3ShadowRolePins struct {
	Current, Candidate protectedV3ShadowRolePin
}

type protectedV3ShadowArmReport struct {
	Identity                     protectedIdentity
	Projection                   protectedV3Projection
	Status                       string
	WitnessVerified              bool
	Passed, Failures, Exceptions []protectedV3Key
	TerminalFailures             []protectedV3TerminalFailure
	StandaloneNamedFailures      []protectedV3Key
	Unavailable                  []protectedV3ShadowGap
	Gaps                         []string
}

type protectedV3ShadowGap struct {
	Key    protectedV3Key
	Reason string
}

type protectedV3ShadowFailure struct {
	Identity   protectedIdentity
	Projection protectedV3Projection
	Key        protectedV3Key
}

type protectedV3ShadowSignal struct {
	ElapsedMS int64
	Keys      []protectedV3Key
}

type protectedV3ShadowTiming struct {
	Basis              string
	Partial            bool
	Current, Candidate protectedV3ShadowSignal
}

type protectedV3ShadowReport struct {
	Status, Parity                    string
	ComparableRuns                    bool
	Current, Candidate                protectedV3ShadowArmReport
	Common, Missing, Added, Different []protectedV3Key
	MissedFailures                    []protectedV3Key
	UnassignedFailures                []protectedV3ShadowFailure
	Timing                            *protectedV3ShadowTiming
	ComparisonGap                     string
}

func verifyProtectedV3ShadowPair(ctx context.Context, pins protectedV3ShadowRolePins,
	current, candidate protectedV3ShadowPlan, currentEvidence,
	candidateEvidence protectedV3ShadowEvidence,
	verifier githubWitnessVerifier, validate func(protectedV3Key, protectedV3Fact, []byte) error,
) protectedV3ShadowReport {
	return verifyProtectedV3ShadowPairWithVerifiers(ctx, pins, current, candidate,
		currentEvidence, candidateEvidence, verifier, verifier, validate)
}

func verifyProtectedV3ShadowPairWithVerifiers(ctx context.Context, pins protectedV3ShadowRolePins,
	current, candidate protectedV3ShadowPlan, currentEvidence,
	candidateEvidence protectedV3ShadowEvidence,
	currentVerifier, candidateVerifier githubWitnessVerifier,
	validate func(protectedV3Key, protectedV3Fact, []byte) error,
) protectedV3ShadowReport {
	verify := func(plan protectedV3ShadowPlan, evidence protectedV3ShadowEvidence,
		verifier githubWitnessVerifier) (
		protectedV3Report, protectedV3ShadowArmReport,
	) {
		arm := protectedV3ShadowArmReport{Identity: plan.Identity, Projection: plan.Projection,
			Status: "incomplete"}
		invalid := func(err error) (protectedV3Report, protectedV3ShadowArmReport) {
			arm.Gaps = append(arm.Gaps, err.Error())
			return protectedV3Report{Status: arm.Status}, arm
		}
		if !plan.Projection.validFor(plan.Identity) {
			return invalid(fmt.Errorf("independent Git projection does not match the planned run"))
		}
		expected, err := newProtectedV3Expected(plan.Identity, "canonical", plan.StartMS, plan.CutoffMS,
			plan.Plan, plan.Contract, plan.Scope)
		if err != nil {
			return invalid(err)
		}
		expected.projection = plan.Projection
		actual, err := expected.reconcileVersionedGitHubV3WithOriginals(ctx, plan.ProviderPolicy,
			verifier,
			evidence.Witness, evidence.Bundle, evidence.Artifacts, evidence.joinOriginals, validate)
		arm.Status, arm.WitnessVerified, arm.Gaps = actual.Status, actual.Bound, actual.Gaps
		arm.TerminalFailures = actual.TerminalFailures
		arm.StandaloneNamedFailures = actual.StandaloneNamedFailures
		if err != nil {
			arm.Gaps = append(arm.Gaps, err.Error())
		}
		for _, key := range slices.SortedFunc(maps.Keys(expected.units), compareProtectedV3Keys) {
			state := actual.Units[key].state
			switch state {
			case "failed":
				arm.Failures = append(arm.Failures, key)
			case "approved_exception":
				arm.Exceptions = append(arm.Exceptions, key)
			case "passed":
				arm.Passed = append(arm.Passed, key)
			default:
				if state == "" {
					state = "no authenticated witness"
				}
				arm.Unavailable = append(arm.Unavailable, protectedV3ShadowGap{key, state})
			}
		}
		return actual, arm
	}
	left, leftReport := verify(current, currentEvidence, currentVerifier)
	right, rightReport := verify(candidate, candidateEvidence, candidateVerifier)
	result := protectedV3ShadowReport{Status: "incomplete", Parity: "incomplete"}
	if left.Status == "failed" || right.Status == "failed" {
		result.Status = "failed"
	}
	a, b := pins.Current.Identity, pins.Candidate.Identity
	switch {
	case a.RepositoryID == 0 || b.RepositoryID == 0 || a.JobID == 0 || b.JobID == 0:
		result.ComparisonGap = "independent current and candidate role pins are required"
	case a.JobID == b.JobID || a.AttemptID == b.AttemptID || a.PlanSHA256 == b.PlanSHA256:
		result.ComparisonGap = "independent role pins do not identify distinct attempts"
	case pins.Current != (protectedV3ShadowRolePin{current.Identity, current.ProviderPolicy}) ||
		pins.Candidate != (protectedV3ShadowRolePin{candidate.Identity, candidate.ProviderPolicy}):
		result.ComparisonGap = "attempt or provider policy does not match its independent role pin"
	}
	if result.ComparisonGap != "" {
		seen := make(map[protectedV3ShadowFailure]bool)
		for _, arm := range []protectedV3ShadowArmReport{leftReport, rightReport} {
			if !arm.WitnessVerified {
				continue
			}
			keys := slices.Clone(arm.Failures)
			keys = append(keys, arm.StandaloneNamedFailures...)
			for _, failure := range arm.TerminalFailures {
				keys = append(keys, failure.Key)
			}
			for _, key := range keys {
				failure := protectedV3ShadowFailure{arm.Identity, arm.Projection, key}
				if !seen[failure] {
					seen[failure] = true
					result.UnassignedFailures = append(result.UnassignedFailures, failure)
				}
			}
		}
		return result
	}
	result.Current, result.Candidate = leftReport, rightReport
	switch {
	case current.Projection != candidate.Projection:
		result.ComparisonGap = "current and candidate Git projections differ"
	case !left.Bound || !right.Bound:
		result.ComparisonGap = "both arms need independently authenticated evidence"
	case !current.Scope.Complete || !candidate.Scope.Complete ||
		!maps.EqualFunc(left.Units, right.Units, func(x, y protectedV3UnitReport) bool {
			return x.unit == y.unit && completeV3Unit(x.unit)
		}):
		result.ComparisonGap = "both arms need the same complete approved unit and exception policy"
	default:
		pair := compareProtectedV3Reports(left, right, "canonical")
		if !pair.ComparableRuns {
			result.ComparisonGap = "run identities differ or the arms are not distinct"
			break
		}
		result.ComparableRuns = true
		result.Common, result.Missing, result.Added, result.Different =
			pair.Comparable, pair.Missing, pair.Added, pair.Different
		result.MissedFailures = pair.MissedFailures
		if left.startMS != 0 && right.startMS != 0 && left.clockBasis == protectedV3ShadowClockBasis &&
			left.clockBasis == right.clockBasis {
			timing := protectedV3ShadowTiming{Basis: left.clockBasis, Partial: !left.Complete ||
				!right.Complete}
			first := func(signal *protectedV3ShadowSignal, key protectedV3Key, elapsed int64) {
				if len(signal.Keys) == 0 || elapsed < signal.ElapsedMS {
					signal.ElapsedMS, signal.Keys = elapsed, signal.Keys[:0]
				}
				if elapsed == signal.ElapsedMS {
					signal.Keys = append(signal.Keys, key)
				}
			}
			for _, key := range pair.Comparable {
				x, y := left.Units[key], right.Units[key]
				if (x.state != "passed" && x.state != "failed") ||
					(y.state != "passed" && y.state != "failed") {
					timing.Partial = true
					continue
				}
				first(&timing.Current, key, x.endMS-left.startMS)
				first(&timing.Candidate, key, y.endMS-right.startMS)
			}
			if len(timing.Current.Keys) != 0 {
				result.Timing = &timing
			}
		}
		switch {
		case pair.Status == "matched":
			result.Parity = "matched"
			if result.Status != "failed" {
				result.Status = "passed"
				if left.Status == "with_exceptions" || right.Status == "with_exceptions" {
					result.Status = "with_exceptions"
				}
			}
		case left.Complete && right.Complete && len(pair.Different) != 0:
			result.Parity = "different"
			if result.Status != "failed" {
				result.Status = "different"
			}
		}
	}
	return result
}
