package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

type protectedV3Key struct{ FamilyID, ID string }

type protectedV3Policy struct {
	InputSHA256, ApplicabilitySHA256, InvocationSHA256, ExceptionSHA256 string
}

type protectedV3Scope struct {
	ApprovedCommit, ApprovedTree string
	Complete                     bool
	Units                        map[protectedV3Key]protectedV3Policy
}

type protectedV3Unit struct {
	protectedV3Policy
	Revision, Mode, Target, Artifact, Terminal string
}

type protectedV3Expected struct {
	gate       protectedExpected
	role       string
	units      map[protectedV3Key]protectedV3Unit
	gaps       []string
	projection protectedV3Projection
}

type protectedV3Fact struct {
	Key                                                        protectedV3Key
	Revision, InputSHA256, ApplicabilitySHA256, Mode, Target   string
	InvocationSHA256                                           string
	Outcome, Action, Artifact, ArtifactSHA256, ExceptionSHA256 string
	Exit                                                       *int
	StartMS, EndMS                                             int64
}

type protectedV3Witness struct {
	Identity        protectedIdentity
	RunStartMS      int64
	Facts           []protectedV3Fact
	RetainedFailure *protectedV3Fact
	clockBasis      string
}

type protectedV3UnitReport struct {
	unit  protectedV3Unit
	state string
	endMS int64
}

type protectedV3TerminalFailure struct {
	Key      protectedV3Key
	ExitCode int
}

type protectedV3Report struct {
	identity                protectedIdentity
	role                    string
	startMS                 int64
	clockBasis              string
	Bound                   bool
	Complete                bool
	Status                  string
	Units                   map[protectedV3Key]protectedV3UnitReport
	Gaps                    []string
	TerminalFailures        []protectedV3TerminalFailure
	StandaloneNamedFailures []protectedV3Key
	cgoNamedObservations    *protectedCGONamedObservations
}

func newProtectedV3Expected(id protectedIdentity, role string, start, cutoff int64,
	planBytes, contractBytes []byte, scope protectedV3Scope,
) (protectedV3Expected, error) {
	var plan testallplan.NestedPlan
	var contract struct {
		Schema, Profile, Platform string
		ApprovedCommit            string `json:"approved_commit"`
		ApprovedTree              string `json:"approved_tree"`
		Obligations               []testallplan.Obligation
	}
	limits := strictjson.DefaultLimits()
	if id.PlanSHA256 != providerWitnessDigest(planBytes) ||
		strictjson.Decode(planBytes, &plan, limits) != nil ||
		strictjson.DecodeExtensible(contractBytes, &contract, limits) != nil ||
		plan.Schema != testallplan.SchemaV3 || plan.Identity != id.shadowIdentity ||
		plan.Platform != testallplan.FullPlatform || plan.Platform != id.Target ||
		plan.ContractSHA256 != id.ContractSHA256 ||
		contract.Schema != "tetra.verify.test-all-contract.v1" ||
		contract.Profile != testallplan.FullProfile || contract.Platform != id.Target ||
		!gitObjectID.MatchString(scope.ApprovedCommit) ||
		!gitObjectID.MatchString(scope.ApprovedTree) ||
		len(scope.ApprovedCommit) != len(scope.ApprovedTree) ||
		contract.ApprovedCommit != scope.ApprovedCommit || contract.ApprovedTree != scope.ApprovedTree ||
		!slices.Equal(contract.Obligations, testallplan.FullObligations()) {
		return protectedV3Expected{}, fmt.Errorf("protected v3 plan or approved contract mismatch")
	}
	switch role {
	case "canonical":
		if plan.Mode != "full" || plan.Profile != testallplan.FullProfile || !plan.HasFullStepIDs() {
			return protectedV3Expected{}, fmt.Errorf("canonical role needs the full v3 wrapper plan")
		}
	case "advisory":
		if plan.Mode != "advisory" || plan.Profile == testallplan.FullProfile {
			return protectedV3Expected{}, fmt.Errorf("advisory role needs a separately scoped v3 plan")
		}
	default:
		return protectedV3Expected{}, fmt.Errorf("unknown protected v3 role")
	}
	inv := plan.NestedInventory
	if inv.Schema != testallplan.NestedInventorySchema || inv.Profile != plan.Profile ||
		inv.Platform != id.Target || inv.ApprovedCommit != scope.ApprovedCommit ||
		inv.ApprovedTree != scope.ApprovedTree {
		return protectedV3Expected{}, fmt.Errorf("protected v3 inventory does not match its approval")
	}
	wrapper := make(map[string]testallplan.Obligation)
	for _, obligation := range contract.Obligations {
		wrapper[obligation.ID] = obligation
	}
	p := protectedV3Expected{
		role: role, units: make(map[protectedV3Key]protectedV3Unit),
		gaps: slices.Clone(inv.Unresolved),
	}
	if !scope.Complete {
		p.gaps = append(p.gaps, "profile coverage is not independently complete")
	}
	add := func(key protectedV3Key, unit protectedV3Unit) bool {
		if key.ID == "" || strings.TrimSpace(key.ID) != key.ID || p.units[key].Revision != "" ||
			!shadowAttemptID.MatchString(unit.Target) {
			return false
		}
		unit.protectedV3Policy = scope.Units[key]
		if !completeV3Unit(unit) {
			p.gaps = append(p.gaps, fmt.Sprintf("no complete execution policy for %q/%q",
				key.FamilyID, key.ID))
		}
		p.units[key] = unit
		return true
	}
	var wrapperGate []protectedUnit
	for _, step := range plan.RequiredSteps {
		obligation := wrapper[step]
		if obligation.ID == "" {
			return protectedV3Expected{}, fmt.Errorf("unapproved wrapper step %q", step)
		}
		raw, err := json.Marshal(obligation)
		if err != nil {
			return protectedV3Expected{}, err
		}
		target := obligation.Target
		if target == "" {
			target = id.Target
		}
		revision := providerWitnessDigest(raw)
		if !add(protectedV3Key{ID: step}, protectedV3Unit{Revision: revision,
			Mode: obligation.ResultMode, Target: target, Artifact: obligation.Artifact,
			Terminal: "process"}) {
			return protectedV3Expected{}, fmt.Errorf("duplicate or invalid wrapper step %q", step)
		}
		wrapperGate = append(wrapperGate, protectedUnit{ID: step, Kind: obligation.ResultMode,
			Target: target, RevisionSHA256: revision, InputSHA256: id.ContractSHA256})
	}
	families := make(map[string]bool)
	for _, f := range inv.Families {
		digest, err := f.Digest()
		if err != nil || f.RevisionSHA256 != digest || !shadowAttemptID.MatchString(f.ID) ||
			families[f.ID] || p.units[protectedV3Key{ID: f.ParentStep}].Revision == "" ||
			len(f.Required) == 0 {
			return protectedV3Expected{}, fmt.Errorf("invalid or duplicate protected v3 family %q", f.ID)
		}
		families[f.ID] = true
		if len(f.Pending) != 0 || f.Coverage == testallplan.GoRosterSubset ||
			f.Coverage == testallplan.GoRosterActive {
			p.gaps = append(p.gaps, "pending or unresolved coverage in "+f.ID)
		}
		for _, child := range f.Required {
			if slices.Contains(f.Pending, child.ID) || !add(protectedV3Key{f.ID, child.ID}, protectedV3Unit{
				Revision: digest, Mode: child.ResultMode, Target: child.Target,
				Artifact: child.Artifact, Terminal: protectedV3Terminal(f, child),
			}) {
				return protectedV3Expected{}, fmt.Errorf("invalid or duplicate child %q/%q", f.ID, child.ID)
			}
		}
	}
	if role == "canonical" &&
		(!families["merge.linux-native-reports"] || !families["merge.cgo-refusals"] ||
			!families[testallplan.GoRosterFamily]) {
		p.gaps = append(p.gaps, "canonical nested inventory is incomplete")
	}
	for key := range scope.Units {
		if _, ok := p.units[key]; !ok {
			return protectedV3Expected{}, fmt.Errorf("execution policy mentions an unapproved unit")
		}
	}
	var err error
	p.gate, err = newProtectedExpected(id, start, cutoff, contractBytes,
		func([]byte, string, string) ([]protectedUnit, error) { return wrapperGate, nil })
	return p, err
}

func protectedV3Terminal(f testallplan.ChildFamily, child testallplan.Child) string {
	switch {
	case f.ID == "merge.linux-native-reports" && f.Protocol == "native-suites-only.v1" &&
		child.ResultMode == testallplan.ChildNativeReport:
		return "process"
	case f.ID == "merge.cgo-refusals" && f.Protocol == "cgo-prewrite-refusal.v2" &&
		child.ResultMode == testallplan.ChildRejection && child.Target == testallplan.FullPlatform:
		return "named"
	case f.ID == testallplan.GoRosterFamily && f.Protocol == testallplan.GoRosterProtocol &&
		protectedSHA256(f.SnapshotSHA256) && child.Target == testallplan.FullPlatform &&
		(f.Coverage == testallplan.GoRosterSubset || f.Coverage == testallplan.GoRosterActive):
		switch child.ResultMode {
		case testallplan.ResultRun, testallplan.GoPackageTerminal:
			return "named"
		case testallplan.ResultBuild:
			return "process"
		}
	}
	return ""
}

func completeV3Unit(u protectedV3Unit) bool {
	return u.Terminal != "" && protectedSHA256(u.InputSHA256) &&
		protectedSHA256(u.ApplicabilitySHA256) && protectedSHA256(u.InvocationSHA256) &&
		(u.ExceptionSHA256 == "" || protectedSHA256(u.ExceptionSHA256))
}

type protectedV3VerifiedClock struct {
	githubWitnessVerifier
	at int64
}

func (v *protectedV3VerifiedClock) verifyGitHubWitness(
	ctx context.Context, subject, bundle []byte,
) (githubWitnessCertificate, githubWitnessCustody, error) {
	cert, custody, err := v.githubWitnessVerifier.verifyGitHubWitness(ctx, subject, bundle)
	v.at = cert.VerifiedAtMS
	return cert, custody, err
}

func (p protectedV3Expected) reconcileGitHubV3(
	ctx context.Context, policy githubWitnessPolicy, verifier githubWitnessVerifier,
	subject, bundle []byte, decode func([]byte) (protectedV3Witness, error),
	artifacts map[string][]byte, validate func(protectedV3Key, protectedV3Fact, []byte) error,
) (protectedV3Report, error) {
	report := protectedV3Report{identity: p.gate.identity, role: p.role,
		Status: "incomplete", Gaps: slices.Clone(p.gaps)}
	if verifier == nil || decode == nil || len(p.units) == 0 {
		return report, fmt.Errorf("protected v3 observer and exact job custody are unavailable")
	}
	clock := &protectedV3VerifiedClock{githubWitnessVerifier: verifier}
	var witness protectedV3Witness
	auth, err := p.gate.reconcileGitHubWitness(ctx, policy, clock, subject, bundle,
		func(raw []byte) (providerWitness, error) {
			var err error
			witness, err = decode(raw)
			if len(witness.Facts) > 100_000 {
				return providerWitness{}, fmt.Errorf("protected v3 witness terminals are unbounded")
			}
			return providerWitness{identity: witness.Identity}, err
		}, nil, nil)
	if err != nil || !auth.Bound {
		return report, fmt.Errorf("protected v3 witness is not authenticated: %v", err)
	}
	report.Bound = true
	if witness.RunStartMS < p.gate.startMS || witness.RunStartMS > clock.at {
		report.Gaps = append(report.Gaps, "authenticated run start unavailable or inconsistent")
	} else {
		report.startMS = witness.RunStartMS
		report.clockBasis = witness.clockBasis
	}
	classify := func(u protectedV3Unit, f protectedV3Fact) string {
		if report.startMS != 0 && f.StartMS < report.startMS {
			return "unbound_execution"
		}
		return p.classifyV3(u, f, clock.at, artifacts, validate)
	}
	report.Units = make(map[protectedV3Key]protectedV3UnitReport, len(p.units))
	for key, unit := range p.units {
		report.Units[key] = protectedV3UnitReport{unit: unit, state: "missing"}
	}
	seen := make(map[protectedV3Key]bool)
	for _, fact := range witness.Facts {
		row, known := report.Units[fact.Key]
		if !known {
			report.Gaps = append(report.Gaps, fmt.Sprintf("unexpected terminal %q/%q",
				fact.Key.FamilyID, fact.Key.ID))
			continue
		}
		if seen[fact.Key] {
			row.state, row.endMS = "duplicate", 0
		} else {
			seen[fact.Key] = true
			row.state = classify(row.unit, fact)
			row.endMS = fact.EndMS
		}
		report.Units[fact.Key] = row
	}
	if f := witness.RetainedFailure; f != nil {
		row, ok := report.Units[f.Key]
		if ok && classify(row.unit, *f) == "failed" {
			if row.state != "failed" || f.EndMS < row.endMS {
				row.state, row.endMS = "failed", f.EndMS
				report.Units[f.Key] = row
			}
		} else {
			report.Gaps = append(report.Gaps, "unbound retained failure")
		}
	}
	report.Complete = len(report.Gaps) == 0
	failed, exception := false, false
	for _, row := range report.Units {
		failed = failed || row.state == "failed"
		exception = exception || row.state == "approved_exception"
		report.Complete = report.Complete && comparableV3State(row.state)
	}
	switch {
	case failed:
		report.Status = "failed"
	case report.Complete && exception:
		report.Status = "with_exceptions"
	case report.Complete:
		report.Status = "passed"
	}
	return report, nil
}

func (p protectedV3Expected) classifyV3(u protectedV3Unit, f protectedV3Fact, at int64,
	artifacts map[string][]byte, validate func(protectedV3Key, protectedV3Fact, []byte) error,
) string {
	if !completeV3Unit(u) || f.Revision != u.Revision || f.InputSHA256 != u.InputSHA256 ||
		f.ApplicabilitySHA256 != u.ApplicabilitySHA256 || f.Mode != u.Mode || f.Target != u.Target ||
		f.InvocationSHA256 != u.InvocationSHA256 ||
		f.StartMS < p.gate.startMS || f.EndMS < f.StartMS ||
		f.EndMS > p.gate.cutoffMS || f.EndMS > at {
		return "unbound_execution"
	}
	evidence := func() bool {
		raw, ok := artifacts[f.Artifact]
		if !ok || len(raw) == 0 || len(raw) > 8<<20 || validate == nil ||
			!fs.ValidPath(f.Artifact) || f.Artifact == "." || strings.Contains(f.Artifact, "\\") ||
			(u.Artifact != "" && f.Artifact != u.Artifact) ||
			!protectedSHA256(f.ArtifactSHA256) {
			return false
		}
		raw = slices.Clone(raw)
		return providerWitnessDigest(raw) == f.ArtifactSHA256 && validate(f.Key, f, raw) == nil
	}
	if f.Outcome == "exception" {
		if u.ExceptionSHA256 != "" && f.ExceptionSHA256 == u.ExceptionSHA256 &&
			f.Exit == nil && f.Action == "" && evidence() {
			return "approved_exception"
		}
		return "unapproved_exception"
	}
	if f.ExceptionSHA256 != "" {
		return "unbound_execution"
	}
	switch u.Terminal {
	case "process":
		if f.Exit == nil || *f.Exit < 0 || *f.Exit > 255 || *f.Exit == 126 || *f.Exit == 127 ||
			f.Action != "" {
			return "unbound_terminal"
		}
		if f.Outcome == "failed" && (*f.Exit != 0 || evidence()) {
			return "failed"
		}
		if f.Outcome == "passed" && *f.Exit == 0 && evidence() {
			return "passed"
		}
	case "named":
		if f.Exit != nil {
			return "unbound_terminal"
		}
		if f.Outcome == "failed" && f.Action == "fail" && evidence() {
			return "failed"
		}
		if f.Outcome == "passed" && f.Action == "pass" && evidence() {
			return "passed"
		}
	}
	return "unqualified_terminal"
}

type protectedV3Parity struct {
	ComparableRuns                                          bool
	Status, CanonicalStatus, AdvisoryStatus                 string
	Comparable, Missing, Added, Different                   []protectedV3Key
	MissedFailures, CanonicalExceptions, AdvisoryExceptions []protectedV3Key
	CanonicalFirstMS, AdvisoryFirstMS                       *int64
}

func compareProtectedV3(canonical, advisory protectedV3Report) protectedV3Parity {
	return compareProtectedV3Reports(canonical, advisory, "advisory")
}

func compareProtectedV3Reports(canonical, advisory protectedV3Report,
	peerRole string) protectedV3Parity {
	result := protectedV3Parity{Status: "incomplete",
		CanonicalStatus: canonical.Status, AdvisoryStatus: advisory.Status}
	fullPair := peerRole == "canonical"
	a, b := canonical.identity, advisory.identity
	if !canonical.Bound || !advisory.Bound || canonical.role != "canonical" ||
		advisory.role != peerRole || a.RepositoryID != b.RepositoryID ||
		a.CandidateSHA != b.CandidateSHA || a.CandidateTree != b.CandidateTree ||
		a.BaseSHA != b.BaseSHA || a.Target != b.Target || a.ContractSHA256 != b.ContractSHA256 ||
		(fullPair && (a.Profile != b.Profile || a.Mode != b.Mode)) ||
		a.EnvironmentSHA256 != b.EnvironmentSHA256 || a.ObserverSHA != b.ObserverSHA ||
		a.JobID == b.JobID ||
		a.AttemptID == b.AttemptID || a.PlanSHA256 == b.PlanSHA256 {
		return result
	}
	result.ComparableRuns = true
	keys := make(map[protectedV3Key]bool)
	for key := range canonical.Units {
		keys[key] = true
	}
	for key := range advisory.Units {
		keys[key] = true
	}
	ordered := slices.SortedFunc(maps.Keys(keys), compareProtectedV3Keys)
	first := func(row protectedV3UnitReport, start int64, into **int64) {
		if start != 0 && (row.state == "passed" || row.state == "failed") {
			elapsed := row.endMS - start
			if *into == nil || elapsed < **into {
				*into = &elapsed
			}
		}
	}
	for _, key := range ordered {
		x, y := canonical.Units[key], advisory.Units[key]
		if fullPair && (diagnosticTerminalOnly(canonical, key) || diagnosticTerminalOnly(advisory, key)) {
			continue
		}
		same := completeV3Unit(x.unit) && x.unit == y.unit
		if same {
			result.Comparable = append(result.Comparable, key)
			if !fullPair {
				first(x, canonical.startMS, &result.CanonicalFirstMS)
				first(y, advisory.startMS, &result.AdvisoryFirstMS)
			}
		}
		leftObserved, rightObserved := comparableV3State(x.state), comparableV3State(y.state)
		if leftObserved && (!same || !rightObserved) {
			result.Missing = append(result.Missing, key)
		}
		if rightObserved && (!same || !leftObserved) {
			result.Added = append(result.Added, key)
		}
		different := x.state != y.state || x.unit != y.unit
		missed := x.state == "failed" && (!same || y.state != "failed")
		if fullPair {
			different = same && leftObserved && rightObserved && x.state != y.state
			missed = same && x.state == "failed" && rightObserved && y.state != "failed"
		}
		if different {
			result.Different = append(result.Different, key)
		}
		if missed {
			result.MissedFailures = append(result.MissedFailures, key)
		}
		if x.state == "approved_exception" {
			result.CanonicalExceptions = append(result.CanonicalExceptions, key)
		}
		if y.state == "approved_exception" {
			result.AdvisoryExceptions = append(result.AdvisoryExceptions, key)
		}
	}
	if canonical.Complete && advisory.Complete && len(result.Comparable) != 0 &&
		len(result.Different) == 0 {
		result.Status = "matched"
	}
	return result
}

func diagnosticTerminalOnly(report protectedV3Report, key protectedV3Key) bool {
	return !comparableV3State(report.Units[key].state) &&
		(slices.Contains(report.StandaloneNamedFailures, key) ||
			slices.ContainsFunc(report.TerminalFailures,
				func(f protectedV3TerminalFailure) bool { return f.Key == key }))
}

func comparableV3State(state string) bool {
	return state == "passed" || state == "failed" || state == "approved_exception"
}

func compareProtectedV3Keys(a, b protectedV3Key) int {
	if family := strings.Compare(a.FamilyID, b.FamilyID); family != 0 {
		return family
	}
	return strings.Compare(a.ID, b.ID)
}
