//go:build linux

package command

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/answer"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/testallplan"
)

const captureDir = "shadow-capture"
const captureObservation = "shadow-observation.json"
const captureTerminalSchema = "tetra.test-all.capture-terminal.v1"

var captureContractSHA = regexp.MustCompile(`^[a-f0-9]{64}$`)

type captureState struct {
	Plan         testallplan.Plan             `json:"plan"`
	PlanSHA      string                       `json:"plan_sha256"`
	AuditToolSHA string                       `json:"audit_tool_sha256,omitempty"`
	Nested       *testallplan.NestedInventory `json:"nested_inventory,omitempty"`
}

type captureStep struct {
	Schema string `json:"schema"`
	captureIdentity
	Step            string              `json:"step"`
	ExitCode        int                 `json:"exit_code"`
	Kind            string              `json:"kind"`
	ResultMode      string              `json:"result_mode"`
	Disposition     string              `json:"disposition"`
	Log             diagnosticEvidence  `json:"log"`
	Smoke           *diagnosticEvidence `json:"smoke,omitempty"`
	Target          string              `json:"target,omitempty"`
	ExpectedRuntime *bool               `json:"expected_runtime,omitempty"`
}

type captureIdentity struct {
	testallplan.Identity
	PlanSHA string `json:"plan_sha256"`
}

type captureFailure struct {
	captureIdentity
	shadowFailure
}

func (s captureState) identity() captureIdentity {
	return captureIdentity{Identity: s.Plan.Identity, PlanSHA: s.PlanSHA}
}

type capturedAudit struct {
	Binding  answer.TestAllAuditBinding `json:"invocation"`
	ExitCode int                        `json:"exit_code"`
}

func runTestAllCapture(args []string, out, diagnostic io.Writer) int {
	if len(args) > 0 && args[0] == "seal-originals" {
		return runOwnerCaptureSeal(args[1:], out, diagnostic)
	}
	if len(args) > 0 && strings.HasPrefix(args[0], "nested-") {
		return runNestedCapture(args, out, diagnostic)
	}
	counts := map[string]int{"start": 8, "terminal": 5, "audit": 4, "finish": 2}
	if len(args) < 2 || counts[args[0]] != len(args) {
		fmt.Fprintln(diagnostic, "invalid test-all capture operation")
		return 2
	}
	var err error
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	report := args[1]
	switch args[0] {
	case "start":
		err = startCapture(ctx, report, args[2], args[3], args[4], args[5], args[6], args[7])
	case "terminal":
		err = captureTerminal(report, args[2], args[3], args[4])
	case "audit":
		code, err := captureAudit(ctx, report, args[2], args[3], out, diagnostic)
		if err != nil {
			fmt.Fprintln(diagnostic, "test-all audit capture unavailable:", err)
			return 2
		}
		return code
	case "finish":
		err = finishCapture(report)
	}
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all capture unavailable:", err)
		return 2
	}
	return 0
}

func captureGit(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_OPTIONAL_LOCKS=0",
		"GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	return cmd.Output()
}

func startCapture(
	ctx context.Context, report, mode, path, pin, contractPin, tool, toolPin string,
) error {
	var expected struct {
		testallplan.Plan
		Nested *testallplan.NestedInventory `json:"nested_inventory,omitempty"`
	}
	digest, err := readShadowJSON(path, &expected)
	plan := expected.Plan
	if err != nil || pin != digest || mode != "full" || plan.Mode != mode ||
		runtime.GOARCH != "amd64" ||
		plan.Profile != testallplan.FullProfile ||
		plan.Platform != testallplan.FullPlatform || !plan.HasFullStepIDs() ||
		!captureContractSHA.MatchString(contractPin) || plan.ContractSHA256 != contractPin ||
		!shadowAttemptID.MatchString(plan.AttemptID) ||
		!gitObjectID.MatchString(plan.CandidateSHA) || !gitObjectID.MatchString(plan.CandidateTree) {
		return errors.New("expected Linux full plan does not match its independent pins or mode")
	}
	switch {
	case plan.Schema == testallplan.SchemaV2 && expected.Nested == nil:
	case plan.Schema == testallplan.SchemaV3 && expected.Nested != nil:
		if err := validateNestedCapturePlan(ctx, plan, *expected.Nested); err != nil {
			return err
		}
	default:
		return errors.New("unsupported capture plan schema or missing nested inventory")
	}
	for _, pair := range [][2]string{
		{"HEAD^{commit}", plan.CandidateSHA}, {"HEAD^{tree}", plan.CandidateTree},
	} {
		got, err := captureGit(ctx, "rev-parse", "--verify", pair[0])
		if err != nil || strings.TrimSpace(string(got)) != pair[1] {
			return errors.New("candidate checkout does not match the expected plan")
		}
	}
	status, err := captureGit(ctx, "status", "--porcelain=v1", "--untracked-files=no",
		"--ignore-submodules=none")
	if err != nil || len(status) != 0 {
		return errors.New("expected tracked checkout is not clean")
	}
	if tool != "" || toolPin != "" {
		if _, err := captureAuditTool(tool, toolPin); err != nil {
			return err
		}
	}
	if info, err := os.Lstat(".cache"); err != nil && !os.IsNotExist(err) ||
		err == nil && !info.IsDir() {
		return errors.New("capture cache path is not a real directory")
	}
	claims := ".cache/test-all-capture"
	if err := os.MkdirAll(claims, 0o700); err != nil {
		return errors.New("cannot create capture claims")
	}
	if info, err := os.Lstat(claims); err != nil || !info.IsDir() {
		return errors.New("capture claims path is not a real directory")
	}
	claim := fmt.Sprintf("%x", sha256.Sum256([]byte(plan.AttemptID)))
	if err := os.Mkdir(filepath.Join(claims, claim), 0o700); err != nil {
		return errors.New("attempt already claimed locally or is inaccessible")
	}
	dir := filepath.Join(report, captureDir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return errors.New("capture report is not fresh or is inaccessible")
	}
	return captureWrite(dir, "plan.json", captureState{
		Plan: plan, PlanSHA: digest, AuditToolSHA: toolPin, Nested: expected.Nested,
	})
}

func readCaptureState(report string) (captureState, error) {
	var state captureState
	_, err := readShadowJSON(filepath.Join(report, captureDir, "plan.json"), &state)
	return state, err
}

func captureTerminal(report, name, exit, log string) error {
	state, err := readCaptureState(report)
	code, parseErr := strconv.Atoi(exit)
	if err != nil || parseErr != nil || code < 0 || code > 255 ||
		!slices.Contains(state.Plan.RequiredSteps, name) {
		return errors.New("terminal result is not a known required step for the captured plan")
	}
	var obligation testallplan.Obligation
	for _, o := range testallplan.FullObligations() {
		if o.ID == name {
			obligation = o
			break
		}
	}
	if obligation.ID == "" {
		return errors.New("terminal result is outside the full obligation model")
	}
	dir := filepath.Join(report, captureDir)
	if code > 0 && obligation.Disposition == testallplan.Required {
		sticky := captureFailure{state.identity(), shadowFailure{Step: name, ExitCode: code}}
		err := captureWrite(dir, "primary-failure.json", sticky)
		if err != nil && !os.IsExist(err) {
			return err
		}
	}
	base := filepath.Base(log)
	if len(base) < 4 || validateLogOrdinal(log, ordinal(base)) != nil ||
		ordinal(base) < 1 || checkShadowLogPath(report, log) != nil {
		return errors.New("invalid capture step log path or ordinal")
	}
	result := captureStep{Schema: captureTerminalSchema, captureIdentity: state.identity(),
		Step: name, ExitCode: code, Kind: "terminal",
		ResultMode: obligation.ResultMode, Disposition: obligation.Disposition,
		Log: diagnosticEvidence{Status: "unavailable", Reason: "step log missing or unreadable"}}
	if sum, err := readShadowFile(filepath.Join(report, log), io.Discard); err == nil {
		result.Log = diagnosticEvidence{Status: "bound", Path: log, SHA256: sum}
	}
	if name == "repo test script" {
		result.Kind = "go-suite-terminal"
	}
	if name == answer.TestAllAuditStep {
		result.Kind = "audit-terminal"
	}
	if obligation.Artifact != "" && obligation.Target != "" {
		ran := obligation.ResultMode == testallplan.ResultRun
		smoke := smokeEvidence{target: obligation.Target, file: obligation.Artifact, runtime: ran}
		result.Kind, result.Target = "smoke-terminal", obligation.Target
		result.ExpectedRuntime = &ran
		ref := diagnosticEvidence{Status: "unavailable", Reason: "smoke JSON missing or invalid"}
		var raw bytes.Buffer
		sum, err := readShadowFile(filepath.Join(report, smoke.file), &raw)
		if err == nil && diagnosticSmokeMatches(raw.Bytes(), smoke) {
			ref = diagnosticEvidence{Status: "bound", Path: smoke.file, SHA256: sum}
		}
		result.Smoke = &ref
	}
	return captureWrite(dir, base[:2]+"-terminal.json", result)
}

func ordinal(log string) int {
	n, _ := strconv.Atoi(log[:2])
	return n
}

func captureAuditTool(path, pin string) ([]byte, error) {
	var raw bytes.Buffer
	sum, err := readShadowFile(path, &raw)
	if err != nil || sum != pin ||
		!answer.TestAllAuditBinaryMatches(raw.Bytes(), answer.TestAllAuditToolchain) {
		return nil, errors.New("independently pinned local audit binary is unavailable or changed")
	}
	return raw.Bytes(), nil
}

func captureAudit(ctx context.Context, report, tool, scratch string, out, diagnostic io.Writer,
) (int, error) {
	state, err := readCaptureState(report)
	if err != nil || state.AuditToolSHA == "" ||
		runtime.GOOS+"/"+runtime.GOARCH != answer.TestAllAuditTarget {
		return 2, errors.New("audit capture was not enabled at start")
	}
	binary, err := captureAuditTool(tool, state.AuditToolSHA)
	if err != nil {
		return 2, err
	}
	path := answer.TestAllAuditPath
	tree := state.Plan.CandidateTree
	if !gitObjectID.MatchString(tree) {
		return 2, errors.New("invalid captured candidate tree")
	}
	entry, err := captureGit(ctx, "ls-tree", tree, "--", path)
	if err != nil || !strings.HasPrefix(string(entry), "100644 blob ") {
		return 2, errors.New("audit input is not a tracked regular blob")
	}
	var input bytes.Buffer
	inputSHA, err := readShadowFile(path, &input)
	if err != nil || input.Len() == 0 || input.Len() > 1<<20 {
		return 2, errors.New("audit input is unavailable")
	}
	size, err := captureGit(ctx, "cat-file", "-s", tree+":"+path)
	if err != nil || strings.TrimSpace(string(size)) != strconv.Itoa(input.Len()) {
		return 2, errors.New("audit input size differs from expected Git tree")
	}
	gitInput, err := captureGit(ctx, "cat-file", "blob", tree+":"+path)
	if err != nil || !bytes.Equal(gitInput, input.Bytes()) {
		return 2, errors.New("audit input differs from expected Git tree")
	}
	root, err := os.MkdirTemp(scratch, "audit-")
	if err != nil {
		return 2, errors.New("cannot stage captured audit")
	}
	defer os.RemoveAll(root)
	staged := filepath.Join(root, path)
	if os.MkdirAll(filepath.Dir(staged), 0o700) != nil ||
		os.WriteFile(staged, input.Bytes(), 0o400) != nil ||
		os.WriteFile(filepath.Join(root, answer.TestAllAuditExecutable), binary, 0o500) != nil {
		return 2, errors.New("cannot stage captured audit bytes")
	}
	argv, env := answer.TestAllAuditArgv(), answer.TestAllAuditEnv()
	hash := sha256.New()
	output := io.MultiWriter(out, hash)
	result, err := (verifyexec.Direct{}).Run(ctx, verifyexec.Job{
		Name: answer.TestAllAuditStep, Argv: argv, Env: env, Dir: root,
		Stdout: output, Stderr: output,
	})
	if err != nil || result.ExitCode < 0 {
		return 2, errors.New("audit did not record a terminal process exit")
	}
	id := state.Plan.Identity
	observed := capturedAudit{ExitCode: result.ExitCode, Binding: answer.TestAllAuditBinding{
		Schema: answer.TestAllAuditBindingSchema, Target: answer.TestAllAuditTarget,
		Toolchain: answer.TestAllAuditToolchain, ExecutableSHA256: state.AuditToolSHA,
		InputSHA256: inputSHA, OriginalSHA256: fmt.Sprintf("%x", hash.Sum(nil)), Argv: argv, Env: env,
		TestAllIdentity: answer.TestAllIdentity{CandidateSHA: id.CandidateSHA,
			CandidateTree: id.CandidateTree, AttemptID: id.AttemptID, Mode: id.Mode,
			Profile: id.Profile, PlanSHA256: state.PlanSHA},
	}}
	if err := captureWrite(filepath.Join(report, captureDir), "audit-invocation.json",
		observed); err != nil {
		fmt.Fprintln(diagnostic, "warning: could not retain observed audit invocation")
	}
	return result.ExitCode, nil
}

func finishCapture(report string) (err error) {
	state, err := readCaptureState(report)
	if err != nil {
		return err
	}
	dir := filepath.Join(report, captureDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	obs := shadowObservation{Schema: shadowObservationSchema, PlanSHA256: state.PlanSHA,
		shadowIdentity: shadowIdentity(state.Plan.Identity), Artifacts: make(map[string]string)}
	required := make(map[string]bool)
	for _, step := range testallplan.FullObligations() {
		required[step.ID] = step.Disposition == testallplan.Required
	}
	var sticky captureFailure
	_, err = readShadowJSON(filepath.Join(dir, "primary-failure.json"), &sticky)
	if err == nil && sticky.captureIdentity == state.identity() && required[sticky.Step] &&
		sticky.ExitCode > 0 && sticky.ExitCode <= 255 {
		obs.RequiredFailure = &sticky.shadowFailure
	}
	var terminals []captureStep
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "-terminal.json") {
			continue
		}
		var step captureStep
		if _, err := readShadowJSON(filepath.Join(dir, entry.Name()), &step); err != nil ||
			step.Schema != captureTerminalSchema || step.captureIdentity != state.identity() {
			continue
		}
		terminals = append(terminals, step)
		if required[step.Step] && step.ExitCode > 0 && obs.RequiredFailure == nil {
			obs.RequiredFailure = &shadowFailure{Step: step.Step, ExitCode: step.ExitCode}
		}
		if step.Log.Status == "bound" {
			obs.Artifacts[step.Log.Path] = step.Log.SHA256
		}
		if step.Smoke != nil && step.Smoke.Status == "bound" {
			obs.Artifacts[step.Smoke.Path] = step.Smoke.SHA256
		}
	}
	summaryPath := filepath.Join(report, "summary.json")
	var summary testAllSummary
	sum, err := readShadowJSON(summaryPath, &summary)
	if err == nil && captureSummaryMatches(summary, state.Plan.Mode, terminals) {
		obs.Artifacts["summary.json"] = sum
	}
	if err := captureWrite(report, captureObservation, obs); err != nil {
		return err
	}
	if state.Nested != nil {
		if err := finishNestedCapture(dir, state); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, finishCanonicalGo(dir, state)) }()
	}
	a := shadowAttempt{observation: obs, required: required}
	if obs.RequiredFailure == nil {
		return nil
	}
	var diagnostic bytes.Buffer
	if err := a.writeFailure(
		&diagnostic, *obs.RequiredFailure, summaryPath, report, "json",
	); err != nil {
		return err
	}
	var diagnosis failureDiagnostic
	err = strictjson.Decode(diagnostic.Bytes(), &diagnosis, strictjson.DefaultLimits())
	if err != nil {
		return err
	}
	if err := captureWrite(dir, "failure.json", diagnosis); err != nil {
		return err
	}
	if obs.RequiredFailure.Step != answer.TestAllAuditStep || diagnosis.Log.Status != "bound" {
		return nil
	}
	var audit capturedAudit
	if _, err := readShadowJSON(filepath.Join(dir, "audit-invocation.json"), &audit); err != nil ||
		audit.ExitCode != 1 || obs.RequiredFailure.ExitCode != 1 ||
		audit.Binding.OriginalSHA256 != diagnosis.Log.SHA256 {
		return nil
	}
	sum, err = readShadowFile(filepath.Join(dir, "failure.json"), io.Discard)
	if err != nil {
		return err
	}
	audit.Binding.DiagnosticSHA256 = sum
	return captureWrite(dir, "audit-repro-binding.json", audit.Binding)
}

func captureSummaryMatches(s testAllSummary, mode string, terminals []captureStep) bool {
	if s.Mode != mode || len(s.Steps) != len(terminals) {
		return false
	}
	for i, step := range s.Steps {
		t := terminals[i]
		if step.Name != t.Step || step.ExitCode == nil || *step.ExitCode != t.ExitCode ||
			(t.Log.Path != "" && step.Log != t.Log.Path) {
			return false
		}
	}
	return len(terminals) != 0
}

func captureWrite(dir, name string, value any) error {
	return captureWriteFile(dir, name, func(file *os.File) error {
		return json.NewEncoder(file).Encode(value)
	})
}

func captureWriteFile(dir, name string, write func(*os.File) error) error {
	file, err := os.CreateTemp(dir, "capture-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = write(file)
	if err == nil {
		err = file.Sync()
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Link(file.Name(), filepath.Join(dir, name))
}
