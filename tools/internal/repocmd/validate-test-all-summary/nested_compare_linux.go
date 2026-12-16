//go:build linux

package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"syscall"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

type nestedChildKey struct {
	FamilyID string `json:"family_id"`
	ID       string `json:"id"`
}

type nestedChildComparison struct {
	nestedChildKey
	RevisionSHA256 string `json:"family_revision_sha256"`
	ResultMode     string `json:"result_mode,omitempty"`
	Target         string `json:"target,omitempty"`
	Status         string `json:"status"`
	ExitCode       *int   `json:"exit_code,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

type nestedComparison struct {
	Schema string `json:"schema"`
	captureIdentity
	Bound           bool                    `json:"capture_bound"`
	LocalStatus     string                  `json:"local_status"`
	ProtectedStatus string                  `json:"protected_status"`
	ProtectedReason string                  `json:"protected_reason"`
	CGOGroupExit    *int                    `json:"cgo_group_exit_code,omitempty"`
	CanonicalGo     *canonicalGoComparison  `json:"canonical_go,omitempty"`
	NativeGroupExit *int                    `json:"native_group_exit_code,omitempty"`
	Children        []nestedChildComparison `json:"children"`
	Gaps            []string                `json:"gaps"`
}

func runNestedComparison(args []string, out, diagnostic io.Writer) int {
	flags := flag.NewFlagSet("compare-nested", flag.ContinueOnError)
	flags.SetOutput(diagnostic)
	report := flags.String("report-dir", "", "exact attempt REPORT root")
	plan := flags.String("plan", "", "independently retained raw v3 plan")
	planPin := flags.String("plan-sha256", "", "independently expected raw v3 plan digest")
	contract := flags.String("contract", "", "independently retained raw approved contract")
	contractPin := flags.String("contract-sha256", "", "independently expected raw contract digest")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *report == "" || *plan == "" || *contract == "" ||
		!protectedSHA256(*planPin) || !protectedSHA256(*contractPin) {
		flags.Usage()
		return 2
	}
	expected, err := loadNestedExpectation(*plan, *planPin, *contract, *contractPin)
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all nested comparison incomplete:", err)
		return 2
	}
	result := compareNestedCapture(*report, expected)
	if err := json.NewEncoder(out).Encode(result); err != nil {
		fmt.Fprintln(diagnostic, "write nested comparison:", err)
		return 2
	}
	if result.LocalStatus == "fail" {
		return 1
	}
	return 2
}

func loadNestedExpectation(
	planPath, planPin, contractPath, contractPin string,
) (captureState, error) {
	var plan testallplan.NestedPlan
	digest, err := readShadowJSON(planPath, &plan)
	if err != nil || digest != planPin || plan.Schema != testallplan.SchemaV3 ||
		plan.ContractSHA256 != contractPin || plan.Mode != "full" ||
		plan.Profile != testallplan.FullProfile || plan.Platform != testallplan.FullPlatform ||
		!plan.HasFullStepIDs() || !shadowAttemptID.MatchString(plan.AttemptID) ||
		!gitObjectID.MatchString(plan.CandidateSHA) || !gitObjectID.MatchString(plan.CandidateTree) ||
		len(plan.CandidateSHA) != len(plan.CandidateTree) {
		return captureState{}, errors.New("plan does not match the pinned v3 Linux full attempt")
	}
	var raw bytes.Buffer
	digest, err = readShadowFile(contractPath, &raw)
	if err != nil || digest != contractPin {
		return captureState{}, errors.New("contract bytes do not match the independent pin")
	}
	var contract struct {
		Schema         string                   `json:"schema"`
		ApprovedCommit string                   `json:"approved_commit"`
		ApprovedTree   string                   `json:"approved_tree"`
		Profile        string                   `json:"profile"`
		Platform       string                   `json:"platform"`
		Obligations    []testallplan.Obligation `json:"obligations"`
		NativePending  []string                 `json:"native_suite_pending"`
	}
	inv := plan.NestedInventory
	err = strictjson.DecodeExtensible(raw.Bytes(), &contract, strictjson.DefaultLimits())
	if err != nil || contract.Schema != "tetra.verify.test-all-contract.v1" ||
		inv.Schema != testallplan.NestedInventorySchema || inv.Profile != plan.Profile ||
		inv.Platform != plan.Platform || contract.Profile != inv.Profile ||
		contract.Platform != inv.Platform || contract.ApprovedCommit != inv.ApprovedCommit ||
		contract.ApprovedTree != inv.ApprovedTree || !gitObjectID.MatchString(inv.ApprovedCommit) ||
		!gitObjectID.MatchString(inv.ApprovedTree) || len(inv.ApprovedTree) != len(plan.CandidateTree) ||
		len(inv.ApprovedCommit) != len(inv.ApprovedTree) ||
		!slices.Equal(contract.Obligations, testallplan.FullObligations()) {
		return captureState{}, errors.New("pinned inventory does not match the approved full contract")
	}
	families := make(map[string]bool)
	for _, family := range inv.Families {
		if families[family.ID] || !validExpectedNestedFamily(family, contract.NativePending) {
			return captureState{}, fmt.Errorf("invalid or duplicate nested family %q", family.ID)
		}
		families[family.ID] = true
	}
	if !families[nestedNativeFamily] || !families[nestedCGOFamily] {
		return captureState{}, errors.New("pinned v3 plan lacks required native or cgo families")
	}
	return captureState{Plan: plan.Plan, PlanSHA: planPin, Nested: &inv}, nil
}

func validExpectedNestedFamily(f testallplan.ChildFamily, nativePending []string) bool {
	digest, err := f.Digest()
	if err != nil || digest != f.RevisionSHA256 || f.ID == "" ||
		f.ParentStep != "repo test script" || f.Protocol == "" || len(f.Inputs) == 0 ||
		len(f.Required) == 0 {
		return false
	}
	paths := make(map[string]bool)
	for _, input := range f.Inputs {
		if !fs.ValidPath(input.Path) || input.Path == "." || paths[input.Path] ||
			!gitObjectID.MatchString(input.OID) {
			return false
		}
		paths[input.Path] = true
	}
	ids := make(map[string]bool)
	for _, child := range f.Required {
		if child.ID == "" || ids[child.ID] || child.ResultMode == "" || child.Target == "" {
			return false
		}
		ids[child.ID] = true
	}
	for _, id := range f.Pending {
		if strings.TrimSpace(id) == "" || ids[id] {
			return false
		}
		ids[id] = true
	}
	switch f.ID {
	case nestedNativeFamily, nestedCGOFamily:
		if f.Coverage != "" || f.SnapshotSHA256 != "" || !supportedCaptureFamily(f) {
			return false
		}
		for _, child := range f.Required {
			if child.Assertion != "" || child.SkipReason != "" {
				return false
			}
		}
		if f.ID == nestedNativeFamily {
			return len(f.Pending) == 0 && slices.Equal(f.Pending, nativePending)
		}
		return len(f.Pending) == 0
	case testallplan.GoRosterFamily:
		return f.Protocol == testallplan.GoRosterProtocol && protectedSHA256(f.SnapshotSHA256) &&
			(f.Coverage == testallplan.GoRosterSubset || f.Coverage == testallplan.GoRosterActive)
	default:
		return true
	}
}

func compareNestedCapture(path string, expected captureState) nestedComparison {
	result := nestedComparison{
		Schema: "tetra.test-all.nested-comparison.v1", captureIdentity: expected.identity(),
		LocalStatus: "incomplete", ProtectedStatus: "incomplete",
		ProtectedReason: "no independently authenticated executed revision or provider custody",
		Children:        []nestedChildComparison{},
		Gaps:            append([]string{}, expected.Nested.Unresolved...),
	}
	dir, err := openNestedCapture(path)
	if err != nil {
		result.Gaps = append(result.Gaps, "exact report capture directory unavailable")
	}
	var evidence nestedComparisonEvidence
	if dir != nil {
		defer dir.Close()
		evidence = loadNestedComparisonEvidence(dir, expected, &result)
		if evidence.artifacts != nil {
			defer evidence.artifacts.Close()
		}
	}
	seen := make(map[nestedChildKey]bool)
	result.CGOGroupExit = evidence.cgo.ExitCode
	result.NativeGroupExit = evidence.native.exit
	if result.NativeGroupExit != nil && *result.NativeGroupExit != 0 {
		result.LocalStatus = "fail"
		result.Gaps = append(result.Gaps, "native suites-only command returned nonzero; not a child exit")
	}
	var nativeReports []int
	for _, family := range expected.Nested.Families {
		if family.ID == testallplan.GoRosterFamily {
			appendCanonicalGoComparison(dir, expected, family, &result)
			continue
		}
		supported := family.ID == nestedNativeFamily || family.ID == nestedCGOFamily
		if !supported {
			result.Gaps = append(result.Gaps, "no supported local collector for "+family.ID)
		}
		if family.Coverage == testallplan.GoRosterSubset {
			result.Gaps = append(result.Gaps, family.ID+" covers only a known subset")
		}
		for _, child := range family.Required {
			key := nestedChildKey{FamilyID: family.ID, ID: child.ID}
			seen[key] = true
			row := nestedChildComparison{nestedChildKey: key, RevisionSHA256: family.RevisionSHA256,
				ResultMode: child.ResultMode, Target: child.Target, Status: "incomplete"}
			switch terminals := evidence.rows[key]; {
			case len(terminals) > 1:
				row.Reason = "duplicate terminals"
				if family.ID == nestedNativeFamily {
					for _, terminal := range terminals {
						status, reason, exit := evidence.reconcile(terminal, family, child)
						if status == "fail" {
							row.Status, row.Reason, row.ExitCode = status, reason, exit
							break
						}
					}
				}
			case !supported:
				row.Reason = "no supported terminal protocol"
			case len(terminals) == 0:
				row.Reason = "no bound terminal"
			default:
				row.Status, row.Reason, row.ExitCode = evidence.reconcile(terminals[0], family, child)
			}
			if row.Status == "fail" {
				result.LocalStatus = "fail"
			}
			if family.ID == nestedNativeFamily && row.Status == "pass" {
				nativeReports = append(nativeReports, len(result.Children))
			}
			result.Children = append(result.Children, row)
		}
		for _, id := range family.Pending {
			key := nestedChildKey{FamilyID: family.ID, ID: id}
			seen[key] = true
			result.Children = append(result.Children, nestedChildComparison{
				nestedChildKey: key, RevisionSHA256: family.RevisionSHA256, Status: "pending",
				Reason: "approved source disposition; any reported terminal is non-qualifying",
			})
		}
	}
	if len(nativeReports) != len(nestedFamily(expected, nestedNativeFamily).Required) {
		for _, i := range nativeReports {
			row := &result.Children[i]
			row.Status, row.ExitCode = "incomplete", nil
			row.Reason = "suites-only confirmation does not bind all nine retained companion reports"
		}
	}
	var unknown []string
	for key := range evidence.rows {
		if !seen[key] {
			unknown = append(unknown, fmt.Sprintf("unexpected terminal (%q, %q)", key.FamilyID, key.ID))
		}
	}
	slices.Sort(unknown)
	result.Gaps = append(result.Gaps, unknown...)
	return result
}

type nestedComparisonEvidence struct {
	rows      map[nestedChildKey][]json.RawMessage
	artifacts *os.Root
	native    nativeValidationEvidence
	cgo       struct {
		captureIdentity
		Argv        []string          `json:"argv"`
		Environment map[string]string `json:"environment"`
		Target      string            `json:"target"`
		ExitCode    *int              `json:"exit_code"`
	}
}

func loadNestedComparisonEvidence(
	dir *os.Root, expected captureState, result *nestedComparison,
) nestedComparisonEvidence {
	var evidence nestedComparisonEvidence
	var state captureState
	if readNestedJSON(dir, "plan.json", &state) != nil || state.PlanSHA != expected.PlanSHA ||
		!reflect.DeepEqual(state.Plan, expected.Plan) ||
		!reflect.DeepEqual(state.Nested, expected.Nested) {
		result.Gaps = append(result.Gaps, "capture state does not match the independently pinned plan")
		return evidence
	}
	var observed struct {
		Schema string `json:"schema"`
		captureIdentity
		Terminals []json.RawMessage `json:"terminals"`
	}
	if readNestedJSON(dir, "nested-observation.json", &observed) != nil ||
		observed.Schema != nestedObservationSchema || observed.captureIdentity != expected.identity() ||
		observed.Terminals == nil {
		result.Gaps = append(result.Gaps, "nested observation does not bind this exact attempt")
		return evidence
	}
	result.Bound = true
	evidence.rows = make(map[nestedChildKey][]json.RawMessage)
	for _, raw := range observed.Terminals {
		var key nestedChildKey
		err := strictjson.DecodeExtensible(raw, &key, strictjson.DefaultLimits())
		if err != nil || key.FamilyID == "" || key.ID == "" {
			result.Gaps = append(result.Gaps, "malformed terminal identity")
			continue
		}
		evidence.rows[key] = append(evidence.rows[key], raw)
	}
	evidence.artifacts, _ = openNestedDir(dir, nestedArtifacts)
	evidence.native = readNativeValidation(dir, evidence.artifacts, expected)
	if !evidence.native.ready {
		result.Gaps = append(result.Gaps, "same-attempt native suites-only confirmation unavailable")
	}
	cgo := nestedFamily(expected, nestedCGOFamily)
	if readNestedJSON(dir, "nested-cgo-invocation.json", &evidence.cgo) != nil ||
		evidence.cgo.captureIdentity != expected.identity() ||
		!slices.Equal(evidence.cgo.Argv, cgoCaptureArgv(cgo)) ||
		evidence.cgo.Target != testallplan.FullPlatform ||
		!maps.Equal(evidence.cgo.Environment, cgo.Environment) ||
		!nestedCommandExit(evidence.cgo.ExitCode) {
		evidence.cgo.ExitCode = nil
		result.Gaps = append(result.Gaps, "same-attempt cgo invocation unavailable or does not match")
	} else if *evidence.cgo.ExitCode != 0 {
		result.Gaps = append(result.Gaps, "cgo group command returned nonzero; not a child exit")
	}
	return evidence
}

func nestedCommandExit(code *int) bool {
	return code != nil && *code >= 0 && *code <= 255 && *code != 126 && *code != 127
}

func (e nestedComparisonEvidence) reconcile(
	raw []byte, family testallplan.ChildFamily, child testallplan.Child,
) (string, string, *int) {
	var row nestedTerminal
	if strictjson.Decode(raw, &row, strictjson.DefaultLimits()) != nil ||
		row.RevisionSHA256 != family.RevisionSHA256 || row.ResultMode != child.ResultMode ||
		row.Target != child.Target || row.Environment == nil ||
		!maps.Equal(row.Environment, family.Environment) {
		return "incomplete", "terminal revision, mode, target or environment does not match", nil
	}
	if row.Status != "pass" && row.Status != "fail" {
		return "incomplete", "no qualifying pass or fail terminal", nil
	}
	if family.ID == nestedNativeFamily {
		if !nestedCommandExit(row.ExitCode) {
			return "incomplete", "no established native suite command exit", nil
		}
		if *row.ExitCode != 0 {
			if row.Status == "fail" {
				return "fail", "bound native suite command returned nonzero", row.ExitCode
			}
			return "incomplete", "native terminal conflicts with command exit", nil
		}
		artifact := e.artifact(child.Artifact, row.Artifact)
		switch outcome := nativeReportOutcome(artifact, child.Target); {
		case row.Status == "fail" && outcome == "fail":
			return "fail", "bound native report contains a failing result", row.ExitCode
		case row.Status == "pass" && outcome == "pass" && e.native.ready &&
			e.native.payloads[child.ID] == *row.Artifact:
			return "pass", "", row.ExitCode
		}
		return "incomplete", "no matching native suites-only report and confirmation", nil
	}
	if e.cgo.ExitCode == nil || row.ExitCode != nil {
		return "incomplete", "no matching cgo invocation or terminal asserts a leaf exit", nil
	}
	var events []cgoStreamEvent
	artifact := e.artifact(cgoEventFile(child), row.Artifact)
	err := strictjson.Decode(artifact, &events, strictjson.DefaultLimits())
	pkg, name, _ := cgoChildName(child)
	if err != nil || len(events) != 2 || events[0] != (cgoStreamEvent{"run", pkg, name}) ||
		events[1] != (cgoStreamEvent{row.Status, pkg, name}) ||
		(row.Status == "fail" && *e.cgo.ExitCode == 0) {
		return "incomplete", "no matching exact cgo run and terminal events", nil
	}
	if row.Status == "fail" {
		return "fail", "bound named cgo test emitted a fail event", nil
	}
	return "pass", "", nil
}

func (e nestedComparisonEvidence) artifact(name string, ref *nestedArtifact) []byte {
	if e.artifacts == nil || ref == nil || !protectedSHA256(ref.SHA256) ||
		ref.Path != captureDir+"/"+nestedArtifacts+"/"+name {
		return nil
	}
	raw, err := readNestedBytes(e.artifacts, name)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != ref.SHA256 {
		return nil
	}
	return raw
}

func openNestedCapture(path string) (*os.Root, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil || resolved != absolute {
		return nil, errors.New("report root has a symlink or is unavailable")
	}
	parent, err := os.OpenRoot(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	report, err := openNestedDir(parent, filepath.Base(absolute))
	if err != nil {
		return nil, err
	}
	defer report.Close()
	return openNestedDir(report, captureDir)
}

func openNestedDir(dir *os.Root, name string) (*os.Root, error) {
	before, err := dir.Lstat(name)
	if err != nil || !before.IsDir() {
		return nil, errors.New("capture directory is not a real directory")
	}
	child, err := dir.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	after, err := child.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		child.Close()
		return nil, errors.New("capture directory changed before open")
	}
	return child, nil
}

func readNestedJSON(dir *os.Root, name string, into any) error {
	raw, err := readNestedBytes(dir, name)
	if err != nil {
		return err
	}
	return strictjson.Decode(raw, into, strictjson.DefaultLimits())
}

func readNestedBytes(dir *os.Root, name string) ([]byte, error) {
	limit := int64(strictjson.DefaultLimits().MaxInputBytes)
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return nil, errors.New("invalid nested filename")
	}
	before, err := dir.Lstat(name)
	if err != nil || !before.Mode().IsRegular() || before.Size() > limit {
		return nil, errors.New("nested file is not a bounded regular file")
	}
	file, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	after, err := file.Stat()
	if err != nil || !os.SameFile(before, after) {
		return nil, errors.New("nested file changed before open")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("nested file is unavailable or exceeds read limit")
	}
	return raw, nil
}
