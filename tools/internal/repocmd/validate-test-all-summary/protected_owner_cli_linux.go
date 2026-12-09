//go:build linux

package command

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const protectedOwnerPolicySchema = "tetra.test-all.protected-owner-policy.v1"
const protectedOwnerReportSchema = "tetra.test-all.protected-owner-comparison.v1"

type protectedOwnerPolicy struct {
	Schema    string                 `json:"schema"`
	Verifier  protectedOwnerVerifier `json:"verifier"`
	Current   protectedOwnerArm      `json:"current"`
	Candidate protectedOwnerArm      `json:"candidate"`
	NamedGo   *protectedOwnerNamedGo `json:"named_go,omitempty"`
}

type protectedOwnerVerifier struct {
	ExecutableSHA256  string `json:"executable_sha256"`
	TrustedRootSHA256 string `json:"trusted_root_sha256"`
	ScratchRoot       string `json:"scratch_root"`
}

type protectedOwnerArm struct {
	OwnerRoot  string                  `json:"owner_root"`
	Identity   protectedV3WireIdentity `json:"identity"`
	Projection protectedV3Projection   `json:"projection"`
	StartMS    int64                   `json:"start_ms"`
	CutoffMS   int64                   `json:"cutoff_ms"`
	Observer   protectedOwnerWorkflow  `json:"observer"`
	Custodian  protectedOwnerCustodian `json:"custodian"`
	Scope      protectedOwnerScope     `json:"scope"`
}

type protectedOwnerWorkflow struct {
	SourceRepositoryURI string `json:"source_repository_uri"`
	SourceRef           string `json:"source_ref"`
	SourceSHA           string `json:"source_sha"`
	SourceWorkflowURI   string `json:"source_workflow_uri"`
	SourceWorkflowSHA   string `json:"source_workflow_sha"`
	SignerWorkflowURI   string `json:"signer_workflow_uri"`
	SignerWorkflowSHA   string `json:"signer_workflow_sha"`
}

type protectedOwnerCustodian struct {
	protectedOwnerWorkflow
	RepositoryID uint64 `json:"repository_id"`
	RunID        uint64 `json:"run_id"`
	RunAttempt   uint64 `json:"run_attempt"`
	StartMS      int64  `json:"start_ms"`
	CutoffMS     int64  `json:"cutoff_ms"`
}

type protectedOwnerScope struct {
	ApprovedCommit string               `json:"approved_commit"`
	ApprovedTree   string               `json:"approved_tree"`
	Complete       bool                 `json:"complete"`
	Units          []protectedOwnerUnit `json:"units"`
}

type protectedOwnerUnit struct {
	FamilyID            string `json:"family_id,omitempty"`
	ID                  string `json:"id"`
	InputSHA256         string `json:"input_sha256"`
	InvocationSHA256    string `json:"invocation_sha256"`
	ApplicabilitySHA256 string `json:"applicability_sha256"`
	ExceptionSHA256     string `json:"exception_sha256,omitempty"`
}

type protectedOwnerCommandReport struct {
	Schema       string                  `json:"schema"`
	PolicySHA256 string                  `json:"policy_sha256,omitempty"`
	Comparison   protectedV3ShadowReport `json:"comparison"`
}

type protectedOwnerCompare func(context.Context, protectedV3ShadowRolePins,
	retainedOwnerShadowArm, retainedOwnerShadowArm,
	githubCLIAttestationVerifier, func(protectedV3Key, protectedV3Fact,
		[]byte) error) protectedV3ShadowReport

func runProtectedOwnerComparison(args []string, out, diagnostic io.Writer) int {
	return runProtectedOwnerCommand(args, out, diagnostic, verifyOwnerRetainedGitHubShadowPair)
}

func runProtectedOwnerCommand(args []string, out, diagnostic io.Writer,
	compare protectedOwnerCompare) int {
	flags := flag.NewFlagSet("compare-protected", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	policyRoot := flags.String("policy-root", "",
		"absolute private directory holding the independently approved policy and verifier inputs")
	pin := flags.String("policy-sha256", "",
		"independently obtained SHA-256 of exact policy.json bytes")
	flags.Usage = func() {
		fmt.Fprintln(diagnostic, "Usage: compare-protected --policy-root DIR --policy-sha256 SHA256")
		fmt.Fprintln(diagnostic,
			"Offline observation only. The policy and pin must come from the "+
				"protected operator, outside the evidence.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil || flags.NArg() != 0 {
		return writeProtectedOwnerReport(out, diagnostic, "", protectedV3ShadowReport{
			Status: "incomplete", Parity: "incomplete",
			ComparisonGap: "invalid protected comparison arguments"})
	}

	result, verifiedPin := compareProtectedOwner(context.Background(), *policyRoot, *pin, compare)
	return writeProtectedOwnerReport(out, diagnostic, verifiedPin, result)
}

func writeProtectedOwnerReport(out, diagnostic io.Writer, pin string,
	result protectedV3ShadowReport) int {
	report := protectedOwnerCommandReport{protectedOwnerReportSchema, pin, result}
	if err := json.NewEncoder(out).Encode(report); err != nil {
		fmt.Fprintln(diagnostic, "write protected observation:", err)
		return 2
	}
	if result.Status == "failed" {
		return 1
	}
	return 2
}

func compareProtectedOwner(ctx context.Context, policyPath, pin string,
	compare protectedOwnerCompare) (protectedV3ShadowReport, string) {
	verifiedPin := ""
	incomplete := func(reason string) (protectedV3ShadowReport, string) {
		return protectedV3ShadowReport{Status: "incomplete", Parity: "incomplete",
			ComparisonGap: reason}, verifiedPin
	}
	if !protectedSHA256(pin) {
		return incomplete("an independent lowercase policy SHA-256 pin is required")
	}
	root, err := openProtectedOwnerRoot(policyPath)
	if err != nil {
		return incomplete("independently scoped private policy root is unavailable")
	}
	defer root.Close()
	raw, err := readRetainedOriginal(root, "policy.json")
	if err != nil || providerWitnessDigest(raw) != pin {
		return incomplete("policy bytes are absent or do not match the independent pin")
	}
	verifiedPin = pin
	var policy protectedOwnerPolicy
	if !decodeProtectedOwnerPolicy(raw, &policy) {
		return incomplete("unsupported or invalid protected owner policy")
	}
	paths := []string{policyPath, policy.Verifier.ScratchRoot, policy.Current.OwnerRoot,
		policy.Candidate.OwnerRoot}
	for i, current := range paths {
		if !validProtectedOwnerPath(current) {
			return incomplete("policy, scratch and owner scopes require canonical absolute directories")
		}
		for _, previous := range paths[:i] {
			if protectedOwnerContains(current, previous) || protectedOwnerContains(previous, current) {
				return incomplete("policy, scratch and both owner scopes must be disjoint")
			}
		}
	}
	scratch, err := openProtectedOwnerRoot(policy.Verifier.ScratchRoot)
	if err != nil {
		return incomplete("independently scoped private verifier scratch is unavailable")
	}
	defer scratch.Close()

	verifier, err := loadProtectedOwnerVerifier(root, policy.Verifier)
	if err != nil {
		return incomplete(err.Error())
	}
	var arms [2]retainedOwnerShadowArm
	var armGaps [2][]string
	for i, scope := range []protectedOwnerArm{policy.Current, policy.Candidate} {
		role := []string{"current", "candidate"}[i]
		arms[i].Expected, err = loadProtectedOwnerExpectation(root, role, scope)
		if err != nil {
			return incomplete(role + " approved expectation: " + err.Error())
		}
	}
	pins := protectedV3ShadowRolePins{
		Current: protectedV3ShadowRolePin{arms[0].Expected.Plan.Identity,
			arms[0].Expected.Plan.ProviderPolicy},
		Candidate: protectedV3ShadowRolePin{arms[1].Expected.Plan.Identity,
			arms[1].Expected.Plan.ProviderPolicy},
	}
	a, b := pins.Current.Identity, pins.Candidate.Identity
	if a.JobID == b.JobID || a.AttemptID == b.AttemptID || a.PlanSHA256 == b.PlanSHA256 {
		return incomplete("approved role pins must identify distinct attempts")
	}
	validator := validateProtectedOwnerArtifact
	if policy.NamedGo != nil {
		named, err := loadProtectedOwnerNamedGo(root, *policy.NamedGo, arms[0].Expected.Plan,
			arms[1].Expected.Plan)
		if err != nil {
			return incomplete("independent named Go approval: " + err.Error())
		}
		validator = named.validate
	}

	opened := []*os.Root{root, scratch}
	for i, name := range paths[2:] {
		arms[i].Owner, err = openProtectedOwnerRoot(name)
		if err != nil {
			armGaps[i] = append(armGaps[i], "independently scoped private owner root is unavailable")
			continue
		}
		defer arms[i].Owner.Close()
		opened = append(opened, arms[i].Owner)
	}
	for i, dir := range opened {
		info, err := dir.Stat(".")
		if err != nil {
			return incomplete("an opened protected scope is unavailable")
		}
		for _, previous := range opened[:i] {
			other, err := previous.Stat(".")
			if err != nil || os.SameFile(info, other) {
				return incomplete("opened protected scopes are unavailable or share a directory")
			}
		}
	}
	for i := range arms {
		if arms[i].Owner != nil {
			armGaps[i] = append(armGaps[i], loadProtectedOwnerDelivery(&arms[i])...)
		}
	}
	result := compare(ctx, pins, arms[0], arms[1], verifier, validator)
	result.Current.Gaps = append(result.Current.Gaps, armGaps[0]...)
	result.Candidate.Gaps = append(result.Candidate.Gaps, armGaps[1]...)
	return result, verifiedPin
}

func decodeProtectedOwnerPolicy(raw []byte, policy *protectedOwnerPolicy) bool {
	if !decodeProtectedOwnerConfig(raw, policy) ||
		!(policy.Schema == protectedOwnerPolicySchema && policy.NamedGo == nil ||
			policy.Schema == protectedOwnerPolicyV2Schema && policy.NamedGo != nil) ||
		policy.Current.Scope.Units == nil || policy.Candidate.Scope.Units == nil {
		return false
	}
	return protectedOwnerExactConfig(raw, policy)
}

func loadProtectedOwnerVerifier(root *os.Root, pins protectedOwnerVerifier) (
	githubCLIAttestationVerifier, error) {
	verifier := githubCLIAttestationVerifier{Scratch: pins.ScratchRoot,
		ExecutableSHA256: pins.ExecutableSHA256, TrustedRootSHA256: pins.TrustedRootSHA256}
	var err error
	verifier.Executable, err = readBoundedRetainedOriginal(root, "gh", githubCLIVerifierLimit)
	if err != nil || len(verifier.Executable) == 0 || providerWitnessDigest(verifier.Executable) !=
		verifier.ExecutableSHA256 {
		return verifier, errors.New(
			"offline verifier bytes are absent or do not match the independent policy")
	}
	verifier.TrustedRoot, err = readRetainedOriginal(root, "trusted_root.jsonl")
	if err != nil || providerWitnessDigest(verifier.TrustedRoot) != verifier.TrustedRootSHA256 ||
		!validGitHubCLITrustedRoot(verifier.TrustedRoot) {
		return verifier, errors.New(
			"trusted root bytes are absent, unsupported or do not match the independent policy")
	}
	return verifier, nil
}

func decodeProtectedOwnerConfig(raw []byte, dst any) bool {
	limits := strictjson.Limits{MaxInputBytes: retainedOriginalLimit, MaxDepth: 12,
		MaxArrayItems: 16_000,
		MaxObjectKeys: 32, MaxValues: 400_000, MaxStringBytes: 4096}
	return strictjson.Decode(raw, dst, limits) == nil
}

func protectedOwnerExactConfig(raw []byte, value any) bool {
	canonical, err := json.Marshal(value)
	if err != nil {
		return false
	}
	var actual, expected any
	for _, entry := range []struct {
		bytes []byte
		dest  *any
	}{{raw, &actual}, {canonical, &expected}} {
		if strictjson.DecodeUseNumber(entry.bytes, entry.dest, strictjson.DefaultLimits()) != nil {
			return false
		}
	}
	return reflect.DeepEqual(actual, expected)
}

func validProtectedOwnerPath(path string) bool {
	return filepath.IsAbs(path) && filepath.Clean(path) == path && path != string(filepath.Separator)
}

func protectedOwnerContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && filepath.IsLocal(rel)
}

func openProtectedOwnerRoot(path string) (*os.Root, error) {
	if !validProtectedOwnerPath(path) {
		return nil, fmt.Errorf("expected a canonical absolute root")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return nil, fmt.Errorf("protected root is unavailable or redirected")
	}
	before, err := os.Lstat(path)
	if err != nil || !before.IsDir() {
		return nil, fmt.Errorf("protected root is not a directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) || !privateRetainedDirectory(root) {
		root.Close()
		return nil, fmt.Errorf("protected root is not a private owner directory")
	}
	return root, nil
}

func loadProtectedOwnerExpectation(root *os.Root, role string, cfg protectedOwnerArm) (
	githubShadowCustodyExpectation, error) {
	out := githubShadowCustodyExpectation{SourceWorkflowURI: cfg.Observer.SourceWorkflowURI,
		SourceWorkflowSHA: cfg.Observer.SourceWorkflowSHA}
	custodian := cfg.Custodian
	out.Custodian = githubCLIAttestationPolicy{
		githubWitnessPolicy: custodian.witnessPolicy(), SourceWorkflowURI: custodian.SourceWorkflowURI,
		SourceWorkflowSHA: custodian.SourceWorkflowSHA, RepositoryID: custodian.RepositoryID,
		RunID: custodian.RunID, RunAttempt: custodian.RunAttempt, StartMS: custodian.StartMS,
		CutoffMS: custodian.CutoffMS,
	}
	p := &out.Plan
	p.Identity, p.Projection, p.StartMS, p.CutoffMS = cfg.Identity.protectedIdentity(),
		cfg.Projection, cfg.StartMS, cfg.CutoffMS
	p.ProviderPolicy = cfg.Observer.witnessPolicy()
	if !p.Projection.validFor(p.Identity) {
		return out, fmt.Errorf("invalid independently selected Git projection")
	}
	var err error
	p.Plan, err = readRetainedOriginal(root, role+"-plan.json")
	if err != nil {
		return out, fmt.Errorf("approved plan bytes unavailable")
	}
	p.Contract, err = readRetainedOriginal(root, role+"-contract.json")
	if err != nil {
		return out, fmt.Errorf("approved contract bytes unavailable")
	}
	p.Scope = protectedV3Scope{ApprovedCommit: cfg.Scope.ApprovedCommit,
		ApprovedTree: cfg.Scope.ApprovedTree,
		Complete:     cfg.Scope.Complete, Units: make(map[protectedV3Key]protectedV3Policy)}
	for _, row := range cfg.Scope.Units {
		key := protectedV3Key{FamilyID: row.FamilyID, ID: row.ID}
		if _, exists := p.Scope.Units[key]; exists || !protectedSHA256(row.InputSHA256) ||
			!protectedSHA256(row.InvocationSHA256) || !protectedSHA256(row.ApplicabilitySHA256) ||
			(row.ExceptionSHA256 != "" && !protectedSHA256(row.ExceptionSHA256)) {
			return out, fmt.Errorf("duplicate or invalid independently selected unit policy")
		}
		p.Scope.Units[key] = protectedV3Policy{
			InputSHA256: row.InputSHA256, InvocationSHA256: row.InvocationSHA256,
			ApplicabilitySHA256: row.ApplicabilitySHA256, ExceptionSHA256: row.ExceptionSHA256,
		}
	}
	if _, err := newProtectedV3Expected(p.Identity, "canonical", p.StartMS, p.CutoffMS, p.Plan,
		p.Contract, p.Scope); err != nil {
		return out, err
	}
	return out, nil
}

func (w protectedOwnerWorkflow) witnessPolicy() githubWitnessPolicy {
	return githubWitnessPolicy{SourceRepositoryURI: w.SourceRepositoryURI, SourceRef: w.SourceRef,
		SourceSHA: w.SourceSHA, SignerWorkflowURI: w.SignerWorkflowURI,
		SignerWorkflowSHA: w.SignerWorkflowSHA}
}

func loadProtectedOwnerDelivery(arm *retainedOwnerShadowArm) []string {
	dir, err := openNestedDir(arm.Owner, arm.Expected.Plan.Identity.AttemptID)
	if err != nil {
		return []string{"expected retained delivery directory is unavailable"}
	}
	defer dir.Close()
	if !privateRetainedDirectory(dir) {
		return []string{"expected retained delivery directory is not private"}
	}
	var gaps []string
	for _, file := range []struct {
		name string
		into *[]byte
		max  int64
	}{
		{"witness.json", &arm.Witness, githubCLIInputLimit},
		{"bundle.json", &arm.Bundle, githubCLIInputLimit},
		{"custody.json", &arm.CustodyStatement, 16 << 10},
		{"custody.bundle.json", &arm.CustodyAttestation, githubCLIInputLimit},
	} {
		raw, err := readBoundedRetainedOriginal(dir, file.name, file.max)
		if err != nil || len(raw) == 0 {
			gaps = append(gaps, "retained "+file.name+" is absent or unavailable")
			continue
		}
		*file.into = raw
	}
	return gaps
}

func validateProtectedOwnerArtifact(key protectedV3Key, fact protectedV3Fact, raw []byte) error {
	for _, obligation := range testallplan.FullObligations() {
		if key.FamilyID == "" && obligation.ID == key.ID && obligation.Artifact != "" &&
			fact.Artifact == obligation.Artifact && fact.Target == obligation.Target &&
			fact.Mode == obligation.ResultMode && fact.Outcome == "passed" {
			return validateSmokeEvidence([]smokeEvidence{{target: obligation.Target,
				file:    obligation.Artifact,
				runtime: obligation.ResultMode == testallplan.ResultRun}}, func(_ string, into any) error {
				return strictjson.DecodeExtensible(raw, into, strictjson.DefaultLimits())
			})
		}
	}
	return fmt.Errorf("no independent v1 command artifact validator for this observation")
}
