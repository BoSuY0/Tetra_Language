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
	"slices"

	"tetra_language/tools/internal/verify/testallplan"
)

const (
	protectedHostSmokePolicySchema = "tetra.test-all.protected-host-smoke-policy.v1"
	protectedHostSmokeReportSchema = "tetra.test-all.protected-host-smoke-observation.v1"
	protectedHostSmokeStep         = "host smoke linux-x64"
	protectedHostSmokeStockCommit  = "4400c33a45eafd29275450533b23bda0db74fcc5"
	protectedHostSmokeStockTree    = "04980a7065af518ee1fa1a8cda8b26266ce8949b"
	protectedHostSmokeContractPin  = "2b4243ba965dc3dfe4e0ac409a973ba613abe7e38fb3d5d53d75d1aa2aa1c91b"
)

type protectedHostSmokePolicy struct {
	Schema   string                 `json:"schema"`
	Verifier protectedOwnerVerifier `json:"verifier"`
	Role     protectedOwnerArm      `json:"role"`
}

type protectedHostSmokeReport struct {
	Schema          string                            `json:"schema"`
	Status          string                            `json:"status"`
	ObservationOnly bool                              `json:"observation_only"`
	Peer            string                            `json:"peer"`
	Parity          string                            `json:"parity"`
	Unit            string                            `json:"unit"`
	Observation     string                            `json:"observation"`
	WitnessVerified bool                              `json:"witness_verified"`
	PolicySHA256    string                            `json:"policy_sha256,omitempty"`
	Gaps            []string                          `json:"gaps,omitempty"`
	FailureHandoff  *protectedHostSmokeFailureHandoff `json:"failure_handoff,omitempty"`
}

type retainedHostSmokeObjectRef struct {
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

type retainedHostSmokeTerminalRef struct {
	retainedHostSmokeObjectRef
	ExitCode int `json:"exit_code"`
}

type retainedHostSmokeFailureRefs struct {
	NumberedTerminal *retainedHostSmokeTerminalRef `json:"numbered_terminal,omitempty"`
	PrimaryFailure   *retainedHostSmokeTerminalRef `json:"primary_failure,omitempty"`
	Log              *retainedHostSmokeObjectRef   `json:"log,omitempty"`
	Report           *retainedHostSmokeObjectRef   `json:"report,omitempty"`
	logIndexed       bool
	reportIndexed    bool
}

type protectedHostSmokeArtifactAvailability struct {
	Log    string `json:"log"`
	Report string `json:"report"`
}

type protectedHostSmokeFailureHandoff struct {
	Schema       string                                  `json:"schema"`
	Role         string                                  `json:"role"`
	Identity     protectedV3WireIdentity                 `json:"identity"`
	Unit         string                                  `json:"unit"`
	IndexSHA256  string                                  `json:"index_sha256"`
	Originals    retainedHostSmokeFailureRefs            `json:"originals"`
	Unverified   []string                                `json:"unverified,omitempty"`
	Availability *protectedHostSmokeArtifactAvailability `json:"availability,omitempty"`
}

func runProtectedHostSmokeObservation(args []string, out, diagnostic io.Writer) int {
	return runProtectedHostSmokeWithAttester(args, out, diagnostic, nil)
}

func runProtectedHostSmokeWithAttester(args []string, out, diagnostic io.Writer,
	attester githubOfflineAttester) int {
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, "Usage: observe-protected-host-smoke --policy-root DIR --policy-sha256 SHA256 "+
			"[--failure-handoff | --failure-handoff-v2]")
		fmt.Fprintln(out,
			"Read one already-retained stock host-smoke role; no workload, peer, parity or passing gate.")
		return 0
	}
	result := protectedHostSmokeReport{
		Schema: protectedHostSmokeReportSchema, Status: "incomplete", ObservationOnly: true,
		Peer: "missing", Parity: "not_evaluated", Unit: protectedHostSmokeStep,
		Observation: "unavailable",
	}
	var policyPath, pin string
	set := func(target *string) func(string) error {
		return func(value string) error {
			if *target != "" || value == "" {
				return errors.New("both options must be supplied exactly once")
			}
			*target = value
			return nil
		}
	}
	flags := flag.NewFlagSet("observe-protected-host-smoke", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.Func("policy-root", "private directory holding the independent role policy", set(
		&policyPath))
	flags.Func("policy-sha256", "independent SHA-256 of policy.json", set(&pin))
	handoff := flags.Bool("failure-handoff", false,
		"include verified references for an already-qualified failure")
	availability := flags.Bool("failure-handoff-v2", false,
		"include closed-index availability for a qualified failure")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || policyPath == "" || pin == "" {
		result.Gaps = []string{"the independent policy root and digest are required"}
	} else if *handoff && *availability {
		result.Gaps = []string{"select only one failure handoff version"}
	} else {
		observeProtectedHostSmoke(context.Background(), policyPath, pin, attester, *handoff,
			*availability, &result)
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		fmt.Fprintln(diagnostic, "write protected host-smoke observation failed")
		return 2
	}
	if result.Status == "failed" {
		return 1
	}
	return 2
}

func observeProtectedHostSmoke(ctx context.Context, path, pin string,
	attester githubOfflineAttester,
	handoff, availability bool, result *protectedHostSmokeReport,
) {
	unavailable := func(reason string) { result.Gaps = append(result.Gaps, reason) }
	if !protectedSHA256(pin) {
		unavailable("an independent lowercase policy SHA-256 pin is required")
		return
	}
	root, err := openProtectedOwnerRoot(path)
	if err != nil {
		unavailable("independently scoped private policy root is unavailable")
		return
	}
	defer root.Close()
	raw, err := readRetainedOriginal(root, "policy.json")
	if err != nil || providerWitnessDigest(raw) != pin {
		unavailable("policy bytes are absent or do not match the independent pin")
		return
	}
	result.PolicySHA256 = pin
	var policy protectedHostSmokePolicy
	key := protectedV3Key{ID: protectedHostSmokeStep}
	if !decodeProtectedOwnerConfig(raw, &policy) || policy.Schema != protectedHostSmokePolicySchema ||
		!protectedOwnerExactConfig(raw, &policy) ||
		!protectedHostSmokeScope(policy.Role) {
		unavailable("policy does not specify the exact independently scoped stock host-smoke role")
		return
	}
	paths := []string{path, policy.Verifier.ScratchRoot, policy.Role.OwnerRoot}
	for i, current := range paths {
		if !validProtectedOwnerPath(current) {
			unavailable("policy, scratch and owner scopes require canonical absolute directories")
			return
		}
		for _, previous := range paths[:i] {
			if protectedOwnerContains(current, previous) || protectedOwnerContains(previous, current) {
				unavailable("policy, scratch and owner scopes must be disjoint")
				return
			}
		}
	}
	scratch, err := openProtectedOwnerRoot(policy.Verifier.ScratchRoot)
	if err != nil {
		unavailable("independently scoped private verifier scratch is unavailable")
		return
	}
	defer scratch.Close()
	owner, err := openProtectedOwnerRoot(policy.Role.OwnerRoot)
	if err != nil {
		unavailable("independently scoped private owner root is unavailable")
		return
	}
	defer owner.Close()
	var opened []os.FileInfo
	for _, dir := range []*os.Root{root, scratch, owner} {
		info, err := dir.Stat(".")
		if err != nil || slices.ContainsFunc(opened,
			func(other os.FileInfo) bool { return os.SameFile(info, other) }) {
			unavailable("opened protected scopes are unavailable or share a directory")
			return
		}
		opened = append(opened, info)
	}
	verifier, err := loadProtectedOwnerVerifier(root, policy.Verifier)
	if err != nil {
		unavailable(err.Error())
		return
	}
	if attester == nil {
		attester = verifier
	}
	expected, err := loadProtectedOwnerExpectation(root, "role", policy.Role)
	if err != nil {
		unavailable("independently scoped stock plan or contract is unavailable")
		return
	}
	p := expected.Plan
	checked, err := newProtectedV3Expected(p.Identity, "canonical", p.StartMS, p.CutoffMS, p.Plan,
		p.Contract, p.Scope)
	if err != nil {
		unavailable("stock role expectation is unavailable")
		return
	}
	checked.projection = p.Projection
	source := retainedOwnerShadowArm{Owner: owner, Expected: expected}
	if gaps := loadProtectedOwnerDelivery(&source); len(gaps) != 0 {
		result.Gaps = append(result.Gaps, gaps...)
		return
	}
	var refs *retainedHostSmokeFailureRefs
	if handoff || availability {
		refs = &retainedHostSmokeFailureRefs{}
	}
	arm, scoped, err := openRetainedShadowArmWithSmokeRefs(ctx, source, refs)
	if err != nil {
		unavailable("bounded retained attempt or final index is unavailable")
		return
	}
	defer scoped.Close()
	evidence := arm.Retained.Evidence
	joinV1 := func(expected protectedV3Expected, witness protectedV3Witness) (
		protectedV3JoinedOriginals, error) {
		var index retainedIndexV1
		if !decodeRetainedOriginal(arm.Retained.Index, &index) || index.Schema != retainedIndexSchema {
			return protectedV3JoinedOriginals{}, errors.New("authenticated stock v1 final index required")
		}
		return evidence.joinOriginals(expected, witness)
	}
	report, err := checked.reconcileVersionedGitHubV3WithOriginals(ctx, p.ProviderPolicy,
		githubShadowCustodyVerifier{attester: attester, arm: arm}, evidence.Witness, evidence.Bundle,
		nil, joinV1, validateProtectedOwnerArtifact)
	if err != nil || !report.Bound {
		unavailable(
			"protected witness, exact index custody or same-attempt originals could not be joined")
		return
	}
	result.WitnessVerified = true
	row := report.Units[key]
	switch {
	case row.state == "failed" || slices.ContainsFunc(report.TerminalFailures,
		func(f protectedV3TerminalFailure) bool { return f.Key == key }):
		result.Status, result.Observation = "failed", "qualified_failure"
		if refs != nil {
			if refs.NumberedTerminal == nil && refs.PrimaryFailure == nil {
				unavailable("qualified failure has no verified handoff terminal reference")
				return
			}
			detail := &protectedHostSmokeFailureHandoff{
				Schema: "tetra.test-all.protected-host-smoke-failure-handoff.v1", Role: "canonical",
				Identity: policy.Role.Identity, Unit: key.ID, IndexSHA256: providerWitnessDigest(
					arm.Retained.Index),
				Originals: *refs,
			}
			if refs.NumberedTerminal == nil {
				detail.Unverified = append(detail.Unverified, "numbered_terminal")
			}
			if refs.PrimaryFailure == nil {
				detail.Unverified = append(detail.Unverified, "primary_failure")
			}
			if refs.Log == nil {
				detail.Unverified = append(detail.Unverified, "log")
			}
			if refs.Report == nil {
				detail.Unverified = append(detail.Unverified, "report")
			}
			if availability {
				detail.Schema = "tetra.test-all.protected-host-smoke-failure-handoff.v2"
				detail.Availability = &protectedHostSmokeArtifactAvailability{
					Log:    hostSmokeArtifactAvailability(refs.Log, refs.logIndexed),
					Report: hostSmokeArtifactAvailability(refs.Report, refs.reportIndexed),
				}
			}
			result.FailureHandoff = detail
		}
	case row.state == "passed":
		result.Observation = "observed"
	default:
		unavailable("no qualified stock host-smoke terminal and report")
	}
}

func hostSmokeArtifactAvailability(verified *retainedHostSmokeObjectRef, indexed bool) string {
	if verified != nil {
		return "verified"
	}
	if indexed {
		return "bound_not_verified"
	}
	return "not_indexed"
}

func protectedHostSmokeScope(cfg protectedOwnerArm) bool {
	id, scope := cfg.Identity, cfg.Scope
	return cfg.Projection == (protectedV3Projection{Kind: "commit"}) &&
		id.CandidateSHA == protectedHostSmokeStockCommit && id.BaseSHA == protectedHostSmokeStockCommit &&
		id.CandidateTree == protectedHostSmokeStockTree && id.ContractSHA256 ==
		protectedHostSmokeContractPin &&
		id.Profile == testallplan.FullProfile && id.Mode == "full" && id.Target ==
		testallplan.FullPlatform &&
		scope.ApprovedCommit == protectedHostSmokeStockCommit && scope.ApprovedTree ==
		protectedHostSmokeStockTree &&
		!scope.Complete && len(scope.Units) == 1 && scope.Units[0].FamilyID == "" &&
		scope.Units[0].ID == protectedHostSmokeStep && scope.Units[0].ExceptionSHA256 == ""
}
