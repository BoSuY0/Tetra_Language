//go:build linux

package command

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

const protectedOwnerPolicyV2Schema = "tetra.test-all.protected-owner-policy.v2"
const protectedOwnerNamedGoValidator = "canonical-go-named-terminal.v1"

type protectedOwnerNamedGo struct {
	Validator       string   `json:"validator"`
	ValidatorSHA256 string   `json:"validator_sha256"`
	IDs             []string `json:"ids"`
}

type ownerNamedGoCase struct {
	Package, Test, FamilyRevision, AssertionOID string
	Scope                                       protectedV3Policy
}

type ownerNamedGoValidator map[string]ownerNamedGoCase

func loadProtectedOwnerNamedGo(root *os.Root, policy protectedOwnerNamedGo,
	current, candidate protectedV3ShadowPlan,
) (ownerNamedGoValidator, error) {
	if policy.Validator != protectedOwnerNamedGoValidator || !protectedSHA256(
		policy.ValidatorSHA256) ||
		len(policy.IDs) == 0 || len(policy.IDs) > 16000 {
		return nil, fmt.Errorf("explicit named Go validator and case policy are required")
	}
	if digest, err := ownerNamedGoExecutableDigest(); err != nil || digest != policy.ValidatorSHA256 {
		return nil, fmt.Errorf("running named Go validator does not match its independent executable pin")
	}
	var cases [2]ownerNamedGoValidator
	for i, role := range []string{"current", "candidate"} {
		raw, err := readRetainedOriginal(root, role+"-go-roster.json")
		if err != nil {
			return nil, fmt.Errorf("%s approved Go roster is unavailable", role)
		}
		cases[i], err = ownerNamedGoApprovals([]protectedV3ShadowPlan{current, candidate}[i], raw,
			policy.IDs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", role, err)
		}
	}
	if !maps.Equal(cases[0], cases[1]) {
		return nil, fmt.Errorf("named Go approvals differ between the two protected roles")
	}
	return cases[0], nil
}

func ownerNamedGoExecutableDigest() (string, error) {
	file, err := os.Open("/proc/self/exe")
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(file, githubCLIVerifierLimit+1))
	if err != nil || n == 0 || n > githubCLIVerifierLimit {
		return "", fmt.Errorf("running validator image unavailable or unbounded")
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func ownerNamedGoApprovals(approved protectedV3ShadowPlan, rawRoster []byte, ids []string) (
	ownerNamedGoValidator, error) {
	limits := strictjson.DefaultLimits()
	var plan testallplan.NestedPlan
	var roster testallplan.GoRoster
	var contract struct {
		Revisions []struct {
			testallplan.Revision
			Mode string `json:"git_mode"`
			Role string `json:"role"`
		} `json:"revisions"`
	}
	if providerWitnessDigest(approved.Plan) != approved.Identity.PlanSHA256 ||
		providerWitnessDigest(approved.Contract) != approved.Identity.ContractSHA256 ||
		strictjson.Decode(approved.Plan, &plan, limits) != nil ||
		strictjson.Decode(rawRoster, &roster, limits) != nil ||
		strictjson.DecodeExtensible(approved.Contract, &contract, limits) != nil {
		return nil, fmt.Errorf("approved plan, Go roster or contract cannot be read")
	}
	expected, _ := canonicalGoRoster(captureState{Plan: plan.Plan,
		PlanSHA: approved.Identity.PlanSHA256,
		Nested:  &plan.NestedInventory})
	if expected == nil {
		return nil, fmt.Errorf("approved plan has no supported canonical Go roster")
	}
	var family testallplan.ChildFamily
	for _, entry := range plan.NestedInventory.Families {
		if entry.ID == canonicalGoFamily {
			family = entry
			break
		}
	}
	if providerWitnessDigest(rawRoster) != family.SnapshotSHA256 || roster.Schema !=
		testallplan.GoRosterSchema ||
		roster.Protocol != family.Protocol || roster.Coverage != family.Coverage ||
		roster.ApprovedTree != approved.Scope.ApprovedTree || roster.Tree !=
		approved.Identity.CandidateTree ||
		roster.Profile != approved.Identity.Profile || roster.Platform != approved.Identity.Target ||
		!maps.Equal(roster.Environment, family.Environment) || roster.Assertions == nil ||
		!slices.Equal(roster.Patterns, []string{"./...", "./compiler/...", "./cli/...", "./tools/..."}) {
		return nil, fmt.Errorf("raw Go roster does not match the independently pinned plan")
	}

	type revision struct{ OID, Mode, Role string }
	revisions := make(map[string]revision, len(contract.Revisions))
	validPin := func(path, oid string) bool {
		return fs.ValidPath(path) && path != "." && !strings.Contains(path, "\\") &&
			gitObjectID.MatchString(oid)
	}
	for _, pin := range contract.Revisions {
		if _, exists := revisions[pin.Path]; exists || !validPin(pin.Path, pin.OID) {
			return nil, fmt.Errorf("invalid or duplicate approved contract revision")
		}
		revisions[pin.Path] = revision{pin.OID, pin.Mode, pin.Role}
	}
	for path, role := range map[string]string{
		"go.work": "discovery", "scripts/ci/test.sh": "adapter",
		"tools/internal/repocmd/validate-test-all-summary/capture_go.go":        "adapter",
		"tools/internal/repocmd/validate-test-all-summary/capture_go_events.go": "adapter",
	} {
		rev := revisions[path]
		if rev.Role != role || (rev.Mode != "100644" && rev.Mode != "100755") {
			return nil, fmt.Errorf("approved %s revision for %s is absent", role, path)
		}
	}
	inputs := make(map[string]string, len(family.Inputs))
	for _, pin := range family.Inputs {
		if !validPin(pin.Path, pin.OID) || inputs[pin.Path] != "" {
			return nil, fmt.Errorf("invalid or duplicate pinned Go family input")
		}
		inputs[pin.Path] = pin.OID
	}
	isApproved := func(pin testallplan.GoRosterInput) bool {
		rev := revisions[pin.Path]
		return (pin.Mode == "100644" || pin.Mode == "100755") &&
			rev.OID == pin.OID && rev.Mode == pin.Mode && inputs[pin.Path] == pin.OID
	}
	for _, pin := range roster.Assertions {
		role := revisions[pin.Path].Role
		if !isApproved(pin) || (role != "fixture" && role != "oracle" && role != "discovery" && role !=
			"adapter") {
			return nil, fmt.Errorf("roster fixture or assertion input is not bound to an approved revision")
		}
	}

	rows := make(map[string]canonicalGoRow, len(expected.Terminals))
	for _, row := range expected.Terminals {
		rows[row.ID] = row
	}
	children := make(map[string]testallplan.Child, len(family.Required))
	for _, child := range family.Required {
		children[child.ID] = child
	}
	packages := make(map[string]testallplan.GoRosterPackage, len(roster.Packages))
	for _, pkg := range roster.Packages {
		if _, exists := packages[pkg.ImportPath]; exists {
			return nil, fmt.Errorf("duplicate approved Go package")
		}
		packages[pkg.ImportPath] = pkg
	}
	result := make(ownerNamedGoValidator, len(ids))
	for _, id := range ids {
		row, child := rows[id], children[id]
		pkg := packages[row.Package]
		dir, known := canonicalGoPackageDir(row.Package)
		_, duplicate := result[id]
		scope, ok := approved.Scope.Units[protectedV3Key{FamilyID: canonicalGoFamily, ID: id}]
		if duplicate || !known || !ok || pkg.ImportPath != row.Package || pkg.Directory !=
			strings.TrimPrefix(dir, "./") ||
			row.ResultMode != testallplan.ResultRun || row.Target != testallplan.FullPlatform ||
			!strings.HasPrefix(row.Test, "Test") || len(row.Test) < 5 || row.Test == "TestMain" ||
			!token.IsIdentifier(row.Test) ||
			!strings.ContainsRune("ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_", rune(row.Test[4])) ||
			path.Dir(child.Assertion) != pkg.Directory || !strings.HasSuffix(child.Assertion, "_test.go") ||
			child.SkipReason != "" || scope.ExceptionSHA256 != "" ||
			!protectedSHA256(scope.InputSHA256) || !protectedSHA256(scope.InvocationSHA256) ||
			!protectedSHA256(scope.ApplicabilitySHA256) {
			return nil, fmt.Errorf("no independently approved ordinary named run for %q", id)
		}
		count := 0
		for _, candidate := range pkg.Cases {
			if candidate.Name == row.Test {
				if candidate.Assertion != child.Assertion || candidate.SkipReason != "" {
					return nil, fmt.Errorf("roster assertion does not match approved case %q", id)
				}
				count++
			}
		}
		pinCount := 0
		for _, pin := range pkg.Files {
			if pin.Path == child.Assertion {
				if revisions[pin.Path].Role != "oracle" || !isApproved(pin) {
					return nil, fmt.Errorf("assertion source is not the approved oracle for %q", id)
				}
				pinCount++
			}
		}
		if count != 1 || pinCount != 1 {
			return nil, fmt.Errorf("case or assertion pin is missing or ambiguous for %q", id)
		}
		result[id] = ownerNamedGoCase{row.Package, row.Test, family.RevisionSHA256,
			inputs[child.Assertion], scope}
	}
	return result, nil
}

func (approved ownerNamedGoValidator) validate(key protectedV3Key, fact protectedV3Fact,
	raw []byte) error {
	if key.FamilyID != canonicalGoFamily {
		return validateProtectedOwnerArtifact(key, fact, raw)
	}
	want, ok := approved[key.ID]
	name := captureDir + "/canonical-go-terminals/" + providerWitnessDigest([]byte(
		canonicalGoFamily+"\x00"+key.ID)) + ".jsonl"
	if !ok || fact.Key != key || fact.Mode != testallplan.ResultRun || fact.Target !=
		testallplan.FullPlatform ||
		fact.Exit != nil || fact.ExceptionSHA256 != "" || fact.Revision != want.FamilyRevision ||
		fact.InputSHA256 != want.Scope.InputSHA256 || fact.InvocationSHA256 !=
		want.Scope.InvocationSHA256 ||
		fact.ApplicabilitySHA256 != want.Scope.ApplicabilitySHA256 || fact.Artifact != name ||
		(fact.Action != "pass" && fact.Action != "fail") || fact.Outcome != fact.Action+"ed" ||
		len(raw) == 0 || len(raw) > 1<<20 || raw[len(raw)-1] != '\n' ||
		bytes.Count(raw, []byte{'\n'}) != 1 || providerWitnessDigest(raw) != fact.ArtifactSHA256 {
		return fmt.Errorf("named Go terminal does not bind the approved case and original")
	}
	var event struct{ Action, Package, Test string }
	if strictjson.DecodeExtensible(raw, &event, strictjson.DefaultLimits()) != nil ||
		event.Action != fact.Action || event.Package != want.Package || event.Test != want.Test {
		return fmt.Errorf("original Go terminal is not the approved named action")
	}
	return nil
}
