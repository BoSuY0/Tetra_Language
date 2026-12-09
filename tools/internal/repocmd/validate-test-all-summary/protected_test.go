package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const protectedV3SharedID = "./compiler/TestRefusal"

var protectedV3CGO = protectedV3Key{"merge.cgo-refusals", protectedV3SharedID}
var protectedV3Go = protectedV3Key{testallplan.GoRosterFamily, protectedV3SharedID}
var protectedV3Wrapper = protectedV3Key{ID: "repo test script"}

type protectedV3Fixture struct {
	expected protectedV3Expected
	id       protectedIdentity
	plan     testallplan.NestedPlan
	scope    protectedV3Scope
	contract []byte
	policy   githubWitnessPolicy
	witness  protectedV3Witness
	files    map[string][]byte
}

func newProtectedV3Fixture(t *testing.T, role string) protectedV3Fixture {
	t.Helper()
	scope := protectedV3Scope{ApprovedCommit: strings.Repeat("b", 40),
		ApprovedTree: strings.Repeat("c", 40), Complete: true,
		Units: make(map[protectedV3Key]protectedV3Policy)}
	id := protectedFixtureIdentity()
	id.Target = testallplan.FullPlatform
	steps := testallplan.FullStepIDs()
	if role == "advisory" {
		id.Mode, id.Profile, id.AttemptID = "advisory", "fixture-advisory", "fixture-advisory-attempt"
		id.JobID++
		steps = []string{protectedV3Wrapper.ID, "ownership production audit"}
	}
	contract := protectedV3JSON(t, map[string]any{
		"schema": "tetra.verify.test-all-contract.v1", "approved_commit": scope.ApprovedCommit,
		"approved_tree": scope.ApprovedTree, "profile": testallplan.FullProfile,
		"platform": id.Target, "obligations": testallplan.FullObligations(),
	})
	id.ContractSHA256 = providerWitnessDigest(contract)
	families := []testallplan.ChildFamily{
		{ID: protectedV3CGO.FamilyID, Protocol: "cgo-prewrite-refusal.v2",
			Required: []testallplan.Child{{ID: protectedV3CGO.ID, ResultMode: testallplan.ChildRejection,
				Target: id.Target}}},
		{ID: protectedV3Go.FamilyID, Protocol: testallplan.GoRosterProtocol,
			Coverage: testallplan.GoRosterSubset, SnapshotSHA256: strings.Repeat("b", 64),
			Required: []testallplan.Child{{ID: protectedV3Go.ID, ResultMode: testallplan.ResultRun,
				Target: id.Target}}},
		{ID: "merge.linux-native-reports", Protocol: "native-suites-only.v1", Pending: []string{"future"},
			Required: []testallplan.Child{{ID: "native/linux-x86/abi", Target: "linux-x86",
				ResultMode: testallplan.ChildNativeReport, Artifact: "x86-abi.json"}}},
	}
	basePolicy := protectedV3Policy{InputSHA256: strings.Repeat("c", 64),
		ApplicabilitySHA256: strings.Repeat("d", 64), InvocationSHA256: strings.Repeat("f", 64)}
	for _, step := range steps {
		scope.Units[protectedV3Key{ID: step}] = basePolicy
	}
	for i := range families {
		family := &families[i]
		family.ParentStep = protectedV3Wrapper.ID
		revision, err := family.Digest()
		if err != nil {
			t.Fatal(err)
		}
		family.RevisionSHA256 = revision
		for _, child := range family.Required {
			unitPolicy := basePolicy
			unitPolicy.InvocationSHA256 = providerWitnessDigest([]byte(family.ID))
			scope.Units[protectedV3Key{family.ID, child.ID}] = unitPolicy
		}
	}
	exception := scope.Units[protectedV3CGO]
	exception.ExceptionSHA256 = strings.Repeat("e", 64)
	scope.Units[protectedV3CGO] = exception
	plan := testallplan.NestedPlan{
		Plan: testallplan.Plan{Schema: testallplan.SchemaV3, Identity: id.shadowIdentity,
			Platform: id.Target, RequiredSteps: steps, ContractSHA256: id.ContractSHA256},
		NestedInventory: testallplan.NestedInventory{Schema: testallplan.NestedInventorySchema,
			ApprovedCommit: scope.ApprovedCommit, ApprovedTree: scope.ApprovedTree, Profile: id.Profile,
			Platform: id.Target, Families: families, Unresolved: []string{testallplan.GoRosterDynamicGap}},
	}
	raw := protectedV3JSON(t, plan)
	id.PlanSHA256 = providerWitnessDigest(raw)
	expected, err := newProtectedV3Expected(id, role, 100, 200, raw, contract, scope)
	if err != nil {
		t.Fatal(err)
	}
	return protectedV3Fixture{
		expected: expected, id: id, plan: plan, scope: scope, contract: contract,
		policy: githubWitnessPolicy{SourceRepositoryURI: "https://github.com/example/observer",
			SourceRef: "refs/heads/observer", SourceSHA: strings.Repeat("a", 40),
			SignerWorkflowURI: "https://github.com/example/observer/" +
				".github/workflows/build.yml@refs/heads/main",
			SignerWorkflowSHA: strings.Repeat("f", 40)},
		witness: protectedV3Witness{Identity: id, RunStartMS: 105}, files: make(map[string][]byte),
	}
}

func protectedV3JSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (f *protectedV3Fixture) fact(key protectedV3Key, outcome string, end int64) protectedV3Fact {
	unit := f.expected.units[key]
	name := unit.Artifact
	if name == "" {
		name = fmt.Sprintf("synthetic/%x", []byte(key.FamilyID+":"+key.ID))
	}
	raw := []byte(fmt.Sprintf("%s:%s:%s", key.FamilyID, key.ID, outcome))
	f.files[name] = raw
	actual := protectedV3Fact{Key: key, Mode: unit.Mode, Target: unit.Target, Revision: unit.Revision,
		InputSHA256: unit.InputSHA256, ApplicabilitySHA256: unit.ApplicabilitySHA256, Outcome: outcome,
		InvocationSHA256: unit.InvocationSHA256, Artifact: name,
		ArtifactSHA256: providerWitnessDigest(raw), StartMS: 110, EndMS: end}
	switch {
	case outcome == "exception":
		actual.ExceptionSHA256 = unit.ExceptionSHA256
	case unit.Terminal == "named":
		actual.Action = strings.TrimSuffix(outcome, "ed")
	default:
		code := 0
		if outcome == "failed" {
			code = 11
		}
		actual.Exit = &code
	}
	return actual
}

func (f protectedV3Fixture) authority(t *testing.T) fixtureGitHubAuthority {
	t.Helper()
	id, policy := f.id, f.policy
	raw := protectedV3JSON(t, f.witness)
	bundle := []byte("synthetic bundle, not a real attestation")
	return fixtureGitHubAuthority{
		subject: raw, bundle: bundle,
		certificate: githubWitnessCertificate{
			Issuer: githubWitnessIssuer, PredicateType: githubWitnessPredicate,
			SubjectSHA256: providerWitnessDigest(raw), SourceRepositoryID: id.RepositoryID,
			SourceRepositoryURI: policy.SourceRepositoryURI, SourceRef: policy.SourceRef,
			SourceSHA: policy.SourceSHA, SignerWorkflowURI: policy.SignerWorkflowURI,
			SignerWorkflowSHA: policy.SignerWorkflowSHA,
			InvocationURI: fmt.Sprintf("%s/actions/runs/%d/attempts/%d",
				policy.SourceRepositoryURI, id.RunID, id.RunAttempt),
			VerifiedAtMS: 160,
		},
		custody: githubWitnessCustody{RepositoryID: id.RepositoryID, JobID: id.JobID,
			RunID: id.RunID, RunAttempt: id.RunAttempt, ObserverSHA: id.ObserverSHA,
			SubjectSHA256: providerWitnessDigest(raw), BundleSHA256: providerWitnessDigest(bundle)},
	}
}

func decodeProtectedV3Fixture(raw []byte) (protectedV3Witness, error) {
	var witness protectedV3Witness
	err := strictjson.Decode(raw, &witness, strictjson.DefaultLimits())
	return witness, err
}

func validateV3Fixture(key protectedV3Key, actual protectedV3Fact, raw []byte) error {
	if string(raw) != fmt.Sprintf("%s:%s:%s", key.FamilyID, key.ID, actual.Outcome) {
		return fmt.Errorf("synthetic evidence did not bind the specific terminal")
	}
	return nil
}

func (f protectedV3Fixture) reconcile(t *testing.T) protectedV3Report {
	t.Helper()
	proof := f.authority(t)
	report, err := f.expected.reconcileGitHubV3(t.Context(), f.policy, proof, proof.subject,
		proof.bundle, decodeProtectedV3Fixture, f.files, validateV3Fixture)
	if err != nil || !report.Bound {
		t.Fatalf("fixture failed the authenticated-interface boundary: %v", err)
	}
	return report
}

func TestProtectedV3ComparesDistinctSameTreeAuthenticatedScopes(t *testing.T) {
	c := newProtectedV3Fixture(t, "canonical")
	a := newProtectedV3Fixture(t, "advisory")
	c.witness.Facts = []protectedV3Fact{
		c.fact(protectedV3CGO, "failed", 124), c.fact(protectedV3Go, "passed", 128),
	}
	a.witness.Facts = []protectedV3Fact{
		a.fact(protectedV3CGO, "exception", 112), a.fact(protectedV3Go, "passed", 116),
		a.fact(protectedV3Wrapper, "passed", 114),
	}
	canonical, advisory := c.reconcile(t), a.reconcile(t)
	result := compareProtectedV3(canonical, advisory)
	if !result.ComparableRuns || result.Status != "incomplete" ||
		result.CanonicalStatus != "failed" || result.AdvisoryStatus != "incomplete" ||
		!slices.Contains(result.Comparable, protectedV3CGO) ||
		!slices.Contains(result.Comparable, protectedV3Go) ||
		!slices.Equal(result.MissedFailures, []protectedV3Key{protectedV3CGO}) ||
		!slices.Equal(result.AdvisoryExceptions, []protectedV3Key{protectedV3CGO}) ||
		!slices.Contains(result.Added, protectedV3Wrapper) ||
		!slices.Contains(result.Different, protectedV3CGO) ||
		result.CanonicalFirstMS == nil || *result.CanonicalFirstMS != 19 ||
		result.AdvisoryFirstMS == nil || *result.AdvisoryFirstMS != 9 {
		t.Fatalf("wrong distinct same-tree parity: %+v", result)
	}
	for name, mutate := range map[string]func(*protectedV3Report){
		"foreign tree": func(r *protectedV3Report) { r.identity.CandidateTree = strings.Repeat("f", 40) },
		"same job":     func(r *protectedV3Report) { r.identity.JobID = canonical.identity.JobID },
		"same attempt": func(r *protectedV3Report) {
			r.identity.AttemptID = canonical.identity.AttemptID
		},
		"unverified": func(r *protectedV3Report) { r.Bound = false },
		"wrong role": func(r *protectedV3Report) { r.role = "canonical" },
	} {
		t.Run(name, func(t *testing.T) {
			other := advisory
			mutate(&other)
			r := compareProtectedV3(canonical, other)
			if r.ComparableRuns || r.CanonicalFirstMS != nil || r.AdvisoryFirstMS != nil ||
				r.Status != "incomplete" || r.CanonicalStatus != "failed" {
				t.Fatalf("incomparable run changed result or invented timing: %+v", r)
			}
		})
	}
	a.witness.RunStartMS = 0
	if r := compareProtectedV3(canonical, a.reconcile(t)); r.AdvisoryFirstMS != nil {
		t.Fatalf("the expected window was substituted for actual run start: %+v", r)
	}
}

func TestProtectedV3RejectsUnboundFactsAndRetainsIndependentFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*protectedV3Fixture, *protectedV3Fact)
		want   string
	}{
		{"exact terminal", func(*protectedV3Fixture, *protectedV3Fact) {}, "passed"},
		{"wrong mode", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.Mode = "build"
		}, "unbound_execution"},
		{"wrong target", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.Target = "linux-x32"
		}, "unbound_execution"},
		{"missing actual inputs", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.InputSHA256 = ""
		}, "unbound_execution"},
		{"unobserved condition", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.ApplicabilitySHA256 = ""
		}, "unbound_execution"},
		{"wrong executed revision", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.Revision = ""
		}, "unbound_execution"},
		{"other family invocation", func(x *protectedV3Fixture, f *protectedV3Fact) {
			f.InvocationSHA256 = x.expected.units[protectedV3Go].InvocationSHA256
		}, "unbound_execution"},
		{"after attestation", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.EndMS = 161
		}, "unbound_execution"},
		{"group exit for leaf", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.Exit = new(int)
		}, "unbound_terminal"},
		{"skip", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.Action = "skip"
		}, "unqualified_terminal"},
		{"local reported pass", func(_ *protectedV3Fixture, f *protectedV3Fact) {
			f.Outcome = "reported-pass"
		}, "unqualified_terminal"},
		{"hash only", func(x *protectedV3Fixture, f *protectedV3Fact) {
			delete(x.files, f.Artifact)
		}, "unqualified_terminal"},
		{"conflicting duplicate", func(x *protectedV3Fixture, f *protectedV3Fact) {
			x.witness.Facts = append(x.witness.Facts, *f)
			f.Action = "skip"
		}, "duplicate"},
		{"unobserved exception", func(x *protectedV3Fixture, f *protectedV3Fact) {
			*f = x.fact(protectedV3CGO, "exception", 121)
			delete(x.files, f.Artifact)
		}, "unapproved_exception"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProtectedV3Fixture(t, "canonical")
			term := f.fact(protectedV3CGO, "passed", 121)
			tc.change(&f, &term)
			f.witness.Facts = append(f.witness.Facts, term)
			retained := f.fact(protectedV3Wrapper, "failed", 120)
			delete(f.files, retained.Artifact)
			f.witness.RetainedFailure = &retained
			out := f.reconcile(t)
			if out.Units[protectedV3CGO].state != tc.want ||
				out.Units[protectedV3Wrapper].state != "failed" ||
				out.Status != "failed" || out.Complete {
				t.Fatalf("bad facts qualified or independent failure was erased: %+v", out)
			}
		})
	}
	f := newProtectedV3Fixture(t, "canonical")
	for key := range f.expected.units {
		f.witness.Facts = append(f.witness.Facts, f.fact(key, "passed", 122))
	}
	if report := f.reconcile(t); report.Complete || report.Status != "incomplete" ||
		!slices.Contains(report.Gaps, testallplan.GoRosterDynamicGap) {
		t.Fatalf("known-subset or pending evidence promoted full coverage: %+v", report)
	}
}

func TestProtectedV3RequiresIndependentPlanAndVerifiedCustodyBeforeDecoding(t *testing.T) {
	f := newProtectedV3Fixture(t, "canonical")
	changed := append(protectedV3JSON(t, f.plan), '\n')
	if _, err := newProtectedV3Expected(
		f.id, "canonical", 100, 200, changed, f.contract, f.scope,
	); err == nil {
		t.Fatal("unapproved raw plan bytes were accepted")
	}
	for _, change := range []func(*testallplan.NestedPlan){
		func(p *testallplan.NestedPlan) { p.Schema = testallplan.SchemaV2 },
		func(p *testallplan.NestedPlan) { p.NestedInventory.ApprovedTree = strings.Repeat("f", 40) },
		func(p *testallplan.NestedPlan) {
			p.NestedInventory.Families = append(p.NestedInventory.Families, p.NestedInventory.Families[0])
		},
	} {
		plan := f.plan
		change(&plan)
		raw := protectedV3JSON(t, plan)
		id := f.id
		id.PlanSHA256 = providerWitnessDigest(raw)
		if _, err := newProtectedV3Expected(
			id, "canonical", 100, 200, raw, f.contract, f.scope,
		); err == nil {
			t.Fatal("unapproved v3 scope was accepted")
		}
	}
	for _, scenario := range []string{
		"no custody", "mismatched job", "wrong bundle", "tampered subject",
	} {
		t.Run(scenario, func(t *testing.T) {
			proof := f.authority(t)
			subject, bundle := bytes.Clone(proof.subject), bytes.Clone(proof.bundle)
			var verifier githubWitnessVerifier = proof
			switch scenario {
			case "no custody":
				verifier = nil
			case "mismatched job":
				proof.custody.JobID++
				verifier = proof
			case "wrong bundle":
				bundle = append(bundle, '\n')
			case "tampered subject":
				subject = append(subject, '\n')
			}
			decoded := false
			result, err := f.expected.reconcileGitHubV3(t.Context(), f.policy, verifier, subject, bundle,
				func(raw []byte) (protectedV3Witness, error) {
					decoded = true
					return decodeProtectedV3Fixture(raw)
				}, f.files, validateV3Fixture)
			if err == nil || result.Status != "incomplete" || result.Bound || decoded {
				t.Fatalf("unverified bytes reached the v3 decoder: %+v %v", result, err)
			}
		})
	}
}
