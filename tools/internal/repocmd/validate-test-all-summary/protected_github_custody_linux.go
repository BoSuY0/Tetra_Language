//go:build linux

package command

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/internal/strictjson"
)

const githubShadowCustodySchema = "tetra.test-all.github-job-custody.v1"

type githubShadowCustodyRecord struct {
	Schema            string `json:"schema"`
	RepositoryID      uint64 `json:"repository_id"`
	RunID             uint64 `json:"run_id"`
	JobID             uint64 `json:"job_id"`
	RunAttempt        uint64 `json:"run_attempt"`
	ObserverSHA       string `json:"observer_sha"`
	SourceRepo        string `json:"source_repository_uri"`
	SourceRef         string `json:"source_ref"`
	SourceSHA         string `json:"source_sha"`
	SourceWorkflow    string `json:"source_workflow_uri"`
	SourceWorkflowSHA string `json:"source_workflow_sha"`
	SignerWorkflow    string `json:"signer_workflow_uri"`
	SignerWorkflowSHA string `json:"signer_workflow_sha"`
	WitnessSHA256     string `json:"witness_sha256"`
	BundleSHA256      string `json:"bundle_sha256"`
	IndexSHA256       string `json:"index_sha256"`
}

type githubShadowCustodyExpectation struct {
	Plan                                 protectedV3ShadowPlan
	SourceWorkflowURI, SourceWorkflowSHA string
	Custodian                            githubCLIAttestationPolicy
}

type githubShadowCustodyInput struct {
	Evidence                      protectedV3ShadowEvidence
	Index, Statement, Attestation []byte
}

type githubShadowCustodyArm struct {
	Expected githubShadowCustodyExpectation
	Retained githubShadowCustodyInput
}

type githubOfflineAttester interface {
	verifyAttestation(context.Context, githubCLIAttestationPolicy, []byte, []byte) (
		githubWitnessCertificate, error)
}

type githubShadowCustodyVerifier struct {
	attester githubOfflineAttester
	arm      githubShadowCustodyArm
}

func verifyRetainedGitHubShadowPair(ctx context.Context, pins protectedV3ShadowRolePins,
	current, candidate githubShadowCustodyArm, verifier githubCLIAttestationVerifier,
	validate func(protectedV3Key, protectedV3Fact, []byte) error,
) protectedV3ShadowReport {
	return verifyRetainedGitHubShadowPairWithAttester(ctx, pins, current, candidate, verifier,
		validate)
}

func verifyRetainedGitHubShadowPairWithAttester(ctx context.Context, pins protectedV3ShadowRolePins,
	current, candidate githubShadowCustodyArm, attester githubOfflineAttester,
	validate func(protectedV3Key, protectedV3Fact, []byte) error,
) protectedV3ShadowReport {
	return verifyProtectedV3ShadowPairWithVerifiers(ctx, pins, current.Expected.Plan,
		candidate.Expected.Plan,
		current.Retained.Evidence, candidate.Retained.Evidence, githubShadowCustodyVerifier{attester,
			current},
		githubShadowCustodyVerifier{attester, candidate}, validate)
}

func (v githubShadowCustodyVerifier) verifyGitHubWitness(ctx context.Context, witness,
	bundle []byte) (
	githubWitnessCertificate, githubWitnessCustody, error,
) {
	emptyCert, emptyCustody := githubWitnessCertificate{}, githubWitnessCustody{}
	expected, retained := v.arm.Expected, v.arm.Retained
	if v.attester == nil {
		return emptyCert, emptyCustody, fmt.Errorf("independent custody verifier unavailable")
	}
	if len(retained.Index) == 0 || len(retained.Index) > githubCLIInputLimit ||
		len(retained.Statement) == 0 || len(retained.Statement) > 16<<10 ||
		len(retained.Attestation) == 0 || len(retained.Attestation) > githubCLIInputLimit {
		return emptyCert, emptyCustody, fmt.Errorf(
			"custody statement, attestation or final index is absent or unbounded")
	}
	p, id := expected.Plan, expected.Plan.Identity
	custodian := expected.Custodian
	custodianRepo := strings.ToLower(custodian.SourceRepositoryURI)
	if !githubWitnessRepository.MatchString(custodian.SourceRepositoryURI) ||
		custodian.RepositoryID == id.RepositoryID ||
		strings.EqualFold(custodian.SourceRepositoryURI, p.ProviderPolicy.SourceRepositoryURI) ||
		!strings.HasPrefix(strings.ToLower(custodian.SignerWorkflowURI), custodianRepo+
			"/.github/workflows/") ||
		strings.HasPrefix(strings.ToLower(p.ProviderPolicy.SignerWorkflowURI), custodianRepo+
			"/.github/workflows/") {
		return emptyCert, emptyCustody, fmt.Errorf(
			"custodian must be pinned to a separate signing repository")
	}

	statement := bytes.Clone(retained.Statement)
	custodyCert, err := v.attester.verifyAttestation(ctx, custodian, statement, retained.Attestation)
	if err != nil || custodyCert.SubjectSHA256 != providerWitnessDigest(statement) {
		return emptyCert, emptyCustody, fmt.Errorf("independent custodian attestation not verified")
	}
	want := githubShadowCustodyRecord{
		Schema: githubShadowCustodySchema, RepositoryID: id.RepositoryID, RunID: id.RunID,
		JobID: id.JobID, RunAttempt: id.RunAttempt, ObserverSHA: id.ObserverSHA,
		SourceRepo: p.ProviderPolicy.SourceRepositoryURI, SourceRef: p.ProviderPolicy.SourceRef,
		SourceSHA: p.ProviderPolicy.SourceSHA, SourceWorkflow: expected.SourceWorkflowURI,
		SourceWorkflowSHA: expected.SourceWorkflowSHA, SignerWorkflow: p.ProviderPolicy.SignerWorkflowURI,
		SignerWorkflowSHA: p.ProviderPolicy.SignerWorkflowSHA, WitnessSHA256: providerWitnessDigest(
			witness),
		BundleSHA256: providerWitnessDigest(bundle), IndexSHA256: providerWitnessDigest(retained.Index),
	}
	var fields map[string]json.RawMessage
	var observed githubShadowCustodyRecord
	limits := strictjson.DefaultLimits()
	if strictjson.Decode(statement, &fields, limits) != nil ||
		!protectedV3WireKeys(fields, []string{"schema", "repository_id", "run_id", "job_id",
			"run_attempt",
			"observer_sha", "source_repository_uri", "source_ref", "source_sha", "source_workflow_uri",
			"source_workflow_sha", "signer_workflow_uri", "signer_workflow_sha", "witness_sha256",
			"bundle_sha256", "index_sha256"}) ||
		strictjson.Decode(statement, &observed, limits) != nil || observed != want {
		return emptyCert, emptyCustody, fmt.Errorf(
			"authenticated custody does not bind the expected job and exact retained bytes")
	}

	cert, err := v.attester.verifyAttestation(ctx, githubCLIAttestationPolicy{
		githubWitnessPolicy: p.ProviderPolicy, SourceWorkflowURI: expected.SourceWorkflowURI,
		SourceWorkflowSHA: expected.SourceWorkflowSHA, RepositoryID: id.RepositoryID,
		RunID: id.RunID, RunAttempt: id.RunAttempt, StartMS: p.StartMS, CutoffMS: p.CutoffMS,
	}, witness, bundle)
	if err != nil || cert.SubjectSHA256 != observed.WitnessSHA256 || custodyCert.VerifiedAtMS <
		cert.VerifiedAtMS {
		return emptyCert, emptyCustody, fmt.Errorf(
			"observer attestation is unavailable or not covered by subsequent custody")
	}
	return cert, githubWitnessCustody{
		RepositoryID: observed.RepositoryID, RunID: observed.RunID, RunAttempt: observed.RunAttempt,
		JobID: observed.JobID, ObserverSHA: observed.ObserverSHA, SubjectSHA256: observed.WitnessSHA256,
		BundleSHA256: observed.BundleSHA256,
	}, nil
}
