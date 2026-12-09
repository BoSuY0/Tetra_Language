package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"tetra_language/internal/strictjson"
)

type fixtureGitHubAuthority struct {
	subject, bundle []byte
	certificate     githubWitnessCertificate
	custody         githubWitnessCustody
}

func (f fixtureGitHubAuthority) verifyGitHubWitness(_ context.Context, subject, bundle []byte) (
	githubWitnessCertificate, githubWitnessCustody, error,
) {
	if !bytes.Equal(subject, f.subject) || !bytes.Equal(bundle, f.bundle) {
		return githubWitnessCertificate{}, githubWitnessCustody{}, errors.New("fixture not signed")
	}
	return f.certificate, f.custody, nil
}

type fixtureWitnessDocument struct {
	Identity        protectedIdentity
	Events          []protectedEvent
	RetainedFailure *protectedEvent
}

type gitHubWitnessFixture struct {
	expected  protectedExpected
	policy    githubWitnessPolicy
	authority fixtureGitHubAuthority
	document  fixtureWitnessDocument
	subject   []byte
	bundle    []byte
	artifacts map[string][]byte
}

func newGitHubWitnessFixture(t *testing.T, units ...protectedUnit) gitHubWitnessFixture {
	t.Helper()
	id := protectedFixtureIdentity()
	f := gitHubWitnessFixture{
		expected: newProtectedFixture(t, id, units...),
		policy: githubWitnessPolicy{
			SourceRepositoryURI: "https://github.com/example/observer",
			SourceRef:           "refs/heads/protected",
			SourceSHA:           strings.Repeat("f", 40),
			SignerWorkflowURI: "https://github.com/example/authority/" +
				".github/workflows/observer.yml@refs/heads/protected",
			SignerWorkflowSHA: strings.Repeat("e", 40),
		},
		document:  fixtureWitnessDocument{Identity: id},
		bundle:    []byte("synthetic fixture token, not a Sigstore bundle"),
		artifacts: make(map[string][]byte),
	}
	for _, unit := range units {
		e := protectedFixtureEvent(unit)
		e.ArtifactName = "logs/" + unit.ID + ".txt"
		raw := []byte("observed " + unit.ID)
		e.ArtifactSHA256 = providerWitnessDigest(raw)
		f.artifacts[e.ArtifactName] = raw
		f.document.Events = append(f.document.Events, e)
	}
	f.setFixtureProof(t)
	return f
}

func (f *gitHubWitnessFixture) setFixtureProof(t *testing.T) {
	t.Helper()
	raw, err := json.Marshal(f.document)
	if err != nil {
		t.Fatal(err)
	}
	f.subject = raw
	id := f.expected.identity
	f.authority = fixtureGitHubAuthority{
		subject: bytes.Clone(raw), bundle: bytes.Clone(f.bundle),
		certificate: githubWitnessCertificate{
			Issuer: githubWitnessIssuer, PredicateType: githubWitnessPredicate,
			SubjectSHA256: providerWitnessDigest(raw), SourceRepositoryID: id.RepositoryID,
			SourceRepositoryURI: f.policy.SourceRepositoryURI,
			SourceRef:           f.policy.SourceRef, SourceSHA: f.policy.SourceSHA,
			SignerWorkflowURI: f.policy.SignerWorkflowURI,
			SignerWorkflowSHA: f.policy.SignerWorkflowSHA,
			InvocationURI: fmt.Sprintf("%s/actions/runs/%d/attempts/%d",
				f.policy.SourceRepositoryURI, id.RunID, id.RunAttempt),
			VerifiedAtMS: 160,
		},
		custody: githubWitnessCustody{
			RepositoryID: id.RepositoryID, RunID: id.RunID, RunAttempt: id.RunAttempt, JobID: id.JobID,
			ObserverSHA: id.ObserverSHA, SubjectSHA256: providerWitnessDigest(raw),
			BundleSHA256: providerWitnessDigest(f.bundle),
		},
	}
}

func decodeFixtureWitness(raw []byte) (providerWitness, error) {
	var doc fixtureWitnessDocument
	err := strictjson.Decode(raw, &doc, strictjson.DefaultLimits())
	return providerWitness{doc.Identity, doc.Events, doc.RetainedFailure}, err
}

func validateFixtureEvidence(unit protectedUnit, raw []byte) error {
	if string(raw) != "observed "+unit.ID {
		return errors.New("fixture evidence did not satisfy the unit")
	}
	return nil
}

func TestGitHubWitnessChecksVerificationBeforeReadingAnyClaims(t *testing.T) {
	for _, name := range []string{
		"missing verifier", "unsigned", "foreign bundle", "tampered subject", "bad policy",
	} {
		t.Run(name, func(t *testing.T) {
			f := newGitHubWitnessFixture(t, protectedFixtureUnit("runtime", "run", 0))
			var verifier githubWitnessVerifier = f.authority
			switch name {
			case "missing verifier":
				verifier = nil
			case "unsigned":
				f.bundle = nil
			case "foreign bundle":
				f.bundle = []byte("a different fixture token")
			case "tampered subject":
				f.subject = []byte("{}")
			case "bad policy":
				f.policy.SignerWorkflowURI = ""
			}
			decode := func([]byte) (providerWitness, error) {
				t.Fatal("unverified bytes reached the witness decoder")
				return providerWitness{}, nil
			}
			r, err := f.expected.reconcileGitHubWitness(t.Context(), f.policy, verifier,
				f.subject, f.bundle, decode, f.artifacts, validateFixtureEvidence)
			if err == nil || r.Bound || r.Status != "incomplete" {
				t.Fatalf("unverified input received a result: %+v, %v", r, err)
			}
		})
	}
}

func TestGitHubWitnessRequiresExactSignerAndJobCustody(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*fixtureGitHubAuthority)
	}{
		{"wrong issuer", func(f *fixtureGitHubAuthority) { f.certificate.Issuer = "other" }},
		{"foreign repo", func(f *fixtureGitHubAuthority) { f.certificate.SourceRepositoryID++ }},
		{"foreign URL", func(f *fixtureGitHubAuthority) {
			f.certificate.SourceRepositoryURI = "https://github.com/example/other"
		}},
		{"wrong source revision", func(f *fixtureGitHubAuthority) {
			f.certificate.SourceSHA = strings.Repeat("b", 40)
		}},
		{"foreign workflow", func(f *fixtureGitHubAuthority) {
			f.certificate.SignerWorkflowURI += "-other"
		}},
		{"wrong workflow revision", func(f *fixtureGitHubAuthority) {
			f.certificate.SignerWorkflowSHA = strings.Repeat("a", 40)
		}},
		{"stale attempt", func(f *fixtureGitHubAuthority) { f.certificate.InvocationURI += "0" }},
		{"missing invocation", func(f *fixtureGitHubAuthority) { f.certificate.InvocationURI = "" }},
		{"stale timestamp", func(f *fixtureGitHubAuthority) { f.certificate.VerifiedAtMS = 99 }},
		{"foreign job", func(f *fixtureGitHubAuthority) { f.custody.JobID++ }},
		{"wrong observer revision", func(f *fixtureGitHubAuthority) { f.custody.ObserverSHA = "" }},
		{"wrong bundle custody", func(f *fixtureGitHubAuthority) { f.custody.BundleSHA256 = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGitHubWitnessFixture(t, protectedFixtureUnit("runtime", "run", 0))
			tc.change(&f.authority)
			r, err := f.expected.reconcileGitHubWitness(t.Context(), f.policy, f.authority,
				f.subject, f.bundle, decodeFixtureWitness, f.artifacts, validateFixtureEvidence)
			if err == nil || r.Bound || r.Status != "incomplete" {
				t.Fatalf("foreign or stale input received a result: %+v, %v", r, err)
			}
		})
	}
}

func TestGitHubWitnessCannotReplaceIndependentPlanAndContractPins(t *testing.T) {
	for _, change := range []func(*protectedIdentity){
		func(id *protectedIdentity) { id.PlanSHA256 = strings.Repeat("a", 64) },
		func(id *protectedIdentity) { id.ContractSHA256 = strings.Repeat("a", 64) },
		func(id *protectedIdentity) { id.BaseSHA = strings.Repeat("b", 40) },
		func(id *protectedIdentity) { id.CandidateSHA = strings.Repeat("b", 40) },
		func(id *protectedIdentity) { id.CandidateTree = strings.Repeat("a", 40) },
		func(id *protectedIdentity) { id.Target = "other" },
	} {
		f := newGitHubWitnessFixture(t, protectedFixtureUnit("runtime", "run", 0))
		change(&f.document.Identity)
		f.setFixtureProof(t)
		r, err := f.expected.reconcileGitHubWitness(t.Context(), f.policy, f.authority,
			f.subject, f.bundle, decodeFixtureWitness, f.artifacts, validateFixtureEvidence)
		if err == nil || r.Bound || r.Status != "incomplete" {
			t.Fatalf("a fixture signature replaced independent expectations: %+v, %v", r, err)
		}
	}
}

func TestGitHubWitnessNeedsActualStepFactsAndBoundEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		change      func(*gitHubWitnessFixture)
	}{
		{"expected fixture", "passed", func(_ *gitHubWitnessFixture) {}},
		{"missing input", "unbound_revision", func(f *gitHubWitnessFixture) {
			f.document.Events[0].InputSHA256 = ""
		}},
		{"missing start or end", "stale_or_unobserved", func(f *gitHubWitnessFixture) {
			f.document.Events[0].StartMS, f.document.Events[0].EndMS = 0, 0
		}},
		{"terminal after verified timestamp", "stale_or_unobserved", func(f *gitHubWitnessFixture) {
			f.document.Events[0].EndMS = 180
		}},
		{"missing evidence", "missing_evidence", func(f *gitHubWitnessFixture) { f.artifacts = nil }},
		{"wrong bytes", "missing_evidence", func(f *gitHubWitnessFixture) {
			f.artifacts["logs/runtime.txt"] = []byte("replaced")
		}},
		{"digest match without semantic evidence", "missing_evidence",
			func(f *gitHubWitnessFixture) {
				raw := []byte("not an observed terminal")
				f.artifacts["logs/runtime.txt"] = raw
				f.document.Events[0].ArtifactSHA256 = providerWitnessDigest(raw)
			}},
		{"artifact escapes evidence root", "missing_evidence",
			func(f *gitHubWitnessFixture) {
				f.artifacts["../runtime.txt"] = f.artifacts["logs/runtime.txt"]
				f.document.Events[0].ArtifactName = "../runtime.txt"
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newGitHubWitnessFixture(t, protectedFixtureUnit("runtime", "run", 0))
			tc.change(&f)
			f.setFixtureProof(t)
			r, err := f.expected.reconcileGitHubWitness(t.Context(), f.policy, f.authority,
				f.subject, f.bundle, decodeFixtureWitness, f.artifacts, validateFixtureEvidence)
			if err != nil || r.Units["runtime"].State != tc.state ||
				(r.Status == "passed") != (tc.state == "passed") ||
				(r.FirstMS != nil) != (tc.state == "passed") {
				t.Fatalf("unexpected fixture evidence classification: %+v, %v", r, err)
			}
		})
	}
}

func TestGitHubWitnessPreservesRequiredFailureAfterEvidenceLoss(t *testing.T) {
	a, b := protectedFixtureUnit("first", "run", 0), protectedFixtureUnit("later", "run", 0)
	f := newGitHubWitnessFixture(t, a, b)
	failure := f.document.Events[0]
	failure.Outcome, failure.ExitCode, failure.ArtifactSHA256 = "failed", 7, ""
	f.document.RetainedFailure = &failure
	f.setFixtureProof(t)
	r, err := f.expected.reconcileGitHubWitness(t.Context(), f.policy, f.authority,
		f.subject, f.bundle, decodeFixtureWitness, nil, nil)
	if err != nil || r.Status != "failed" || r.Units[a.ID].State != "failed" ||
		r.Units[b.ID].State != "missing_evidence" {
		t.Fatalf("authenticated fixture failure was overwritten: %+v, %v", r, err)
	}
}
