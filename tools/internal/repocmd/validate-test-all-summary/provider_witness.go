package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

const githubWitnessIssuer = "https://token.actions.githubusercontent.com"
const githubWitnessPredicate = "https://slsa.dev/provenance/v1"

var githubWitnessRepository = regexp.MustCompile(
	`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`,
)
var githubWitnessSigner = regexp.MustCompile(
	`^https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/` +
		`\.github/workflows/[A-Za-z0-9_.-]+\.ya?ml@\S+$`,
)

type githubWitnessPolicy struct {
	SourceRepositoryURI, SourceRef, SourceSHA string
	SignerWorkflowURI, SignerWorkflowSHA      string
}

type githubWitnessCertificate struct {
	Issuer, PredicateType, SubjectSHA256                string
	SourceRepositoryURI, SourceRef, SourceSHA           string
	SignerWorkflowURI, SignerWorkflowSHA, InvocationURI string
	SourceRepositoryID                                  uint64
	VerifiedAtMS                                        int64
}

type githubWitnessCustody struct {
	RepositoryID, RunID, RunAttempt, JobID   uint64
	ObserverSHA, SubjectSHA256, BundleSHA256 string
}

// githubWitnessVerifier must verify the supplied bytes with a standard attestation verifier
// and obtain the exact job-to-bytes link independently of the workflow's signed predicate.
type githubWitnessVerifier interface {
	verifyGitHubWitness(ctx context.Context, subject, bundle []byte) (
		githubWitnessCertificate, githubWitnessCustody, error,
	)
}

type providerWitness struct {
	identity        protectedIdentity
	events          []protectedEvent
	retainedFailure *protectedEvent
}

func providerWitnessDigest(raw []byte) string { return fmt.Sprintf("%x", sha256.Sum256(raw)) }

func (p protectedExpected) reconcileGitHubWitness(
	ctx context.Context, policy githubWitnessPolicy, verifier githubWitnessVerifier,
	subject, bundle []byte, decode func([]byte) (providerWitness, error),
	artifacts map[string][]byte, validateArtifact func(protectedUnit, []byte) error,
) (protectedAttemptReport, error) {
	incomplete := protectedAttemptReport{identity: p.identity, Status: "incomplete"}
	if len(p.units) == 0 || verifier == nil || decode == nil {
		return incomplete, fmt.Errorf("independent GitHub witness verification is unavailable")
	}
	limit := 8 << 20
	if len(subject) == 0 || len(bundle) == 0 || len(subject) > limit || len(bundle) > limit {
		return incomplete, fmt.Errorf("signed witness or attestation bundle is missing or unbounded")
	}
	if !githubWitnessRepository.MatchString(policy.SourceRepositoryURI) ||
		!strings.HasPrefix(policy.SourceRef, "refs/") || len(policy.SourceRef) == len("refs/") ||
		!gitObjectID.MatchString(policy.SourceSHA) ||
		!githubWitnessSigner.MatchString(policy.SignerWorkflowURI) ||
		!gitObjectID.MatchString(policy.SignerWorkflowSHA) {
		return incomplete, fmt.Errorf("independently pinned GitHub workflow/source policy is invalid")
	}
	subject, bundle = bytes.Clone(subject), bytes.Clone(bundle)
	subjectSHA, bundleSHA := providerWitnessDigest(subject), providerWitnessDigest(bundle)
	certificate, custody, err := verifier.verifyGitHubWitness(ctx, subject, bundle)
	if err != nil {
		return incomplete, fmt.Errorf("independent GitHub attestation or custody not verified")
	}
	if providerWitnessDigest(subject) != subjectSHA || providerWitnessDigest(bundle) != bundleSHA {
		return incomplete, fmt.Errorf("attestation input changed during verification")
	}
	id := p.identity
	invocation := fmt.Sprintf("%s/actions/runs/%d/attempts/%d",
		policy.SourceRepositoryURI, id.RunID, id.RunAttempt)
	if certificate.SubjectSHA256 != subjectSHA || certificate.Issuer != githubWitnessIssuer ||
		certificate.PredicateType != githubWitnessPredicate ||
		certificate.SourceRepositoryID != id.RepositoryID ||
		certificate.SourceRepositoryURI != policy.SourceRepositoryURI ||
		certificate.SourceRef != policy.SourceRef || certificate.SourceSHA != policy.SourceSHA ||
		certificate.SignerWorkflowURI != policy.SignerWorkflowURI ||
		certificate.SignerWorkflowSHA != policy.SignerWorkflowSHA ||
		certificate.InvocationURI != invocation ||
		certificate.VerifiedAtMS < p.startMS || certificate.VerifiedAtMS > p.cutoffMS {
		return incomplete, fmt.Errorf("verified GitHub signer, source, subject or invocation mismatch")
	}
	if custody.RepositoryID != id.RepositoryID || custody.RunID != id.RunID ||
		custody.RunAttempt != id.RunAttempt || custody.JobID != id.JobID ||
		custody.ObserverSHA != id.ObserverSHA ||
		custody.SubjectSHA256 != subjectSHA || custody.BundleSHA256 != bundleSHA {
		return incomplete, fmt.Errorf("verified job custody does not bind these exact witness bytes")
	}
	witness, err := decode(subject)
	if err != nil || witness.identity != id {
		return incomplete, fmt.Errorf("verified witness does not match the protected run context")
	}
	boundTime := func(event protectedEvent) protectedEvent {
		if event.EndMS > certificate.VerifiedAtMS {
			event.Fresh = false
		}
		return event
	}
	events := make([]protectedEvent, 0, len(witness.events))
	for _, event := range witness.events {
		events = append(events, boundTime(event))
	}
	var failure *protectedEvent
	if witness.retainedFailure != nil {
		event := boundTime(*witness.retainedFailure)
		failure = &event
	}
	return p.reconcile(witness.identity, events, failure, func(event protectedEvent) error {
		raw, present := artifacts[event.ArtifactName]
		if !fs.ValidPath(event.ArtifactName) || event.ArtifactName == "." ||
			strings.Contains(event.ArtifactName, "\\") || !present || len(raw) > limit ||
			validateArtifact == nil {
			return fmt.Errorf("witnessed artifact or independent interpretation unavailable")
		}
		raw = bytes.Clone(raw)
		if providerWitnessDigest(raw) != event.ArtifactSHA256 {
			return fmt.Errorf("witnessed artifact bytes differ")
		}
		return validateArtifact(p.units[event.ID], raw)
	}), nil
}
