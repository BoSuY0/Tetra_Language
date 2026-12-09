package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/reportdecode"
	"tetra_language/tools/internal/verify/testallplan"
)

const shadowObservationSchema = "tetra.test-all.shadow-observation.v1"

var gitObjectID = regexp.MustCompile(`^([a-f0-9]{40}|[a-f0-9]{64})$`)
var shadowAttemptID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
var shadowContractSHA = regexp.MustCompile(`^[a-f0-9]{64}$`)

type shadowIdentity = testallplan.Identity

type shadowObservation struct {
	Schema string `json:"schema"`
	shadowIdentity
	PlanSHA256      string            `json:"plan_sha256"`
	Artifacts       map[string]string `json:"artifacts"`
	RequiredFailure *shadowFailure    `json:"required_failure,omitempty"`
}

type shadowFailure struct {
	Step     string `json:"step"`
	ExitCode int    `json:"exit_code"`
}

type shadowAttempt struct {
	observation shadowObservation
	required    map[string]bool
}

func (f *shadowFailure) Error() string {
	return fmt.Sprintf("observed required step %q exit %d", f.Step, f.ExitCode)
}

func runShadowCheck(
	planPath, observationPath, contractSHA, summaryPath, reportDir, format string, failureJSON bool,
	out, diagnostic io.Writer,
) int {
	attempt, err := loadShadowAttempt(planPath, observationPath, contractSHA)
	if err == nil {
		err = attempt.validate(summaryPath, reportDir, format)
	}
	var failure *shadowFailure
	switch {
	case err == nil:
		if !failureJSON {
			fmt.Fprintln(out, "SHADOW PASS")
		}
		return 0
	case errors.As(err, &failure):
		fmt.Fprintln(diagnostic, "SHADOW FAIL:", failure)
		if failureJSON {
			if err := attempt.writeFailure(out, *failure, summaryPath, reportDir, format); err != nil {
				fmt.Fprintln(diagnostic, "shadow failure diagnostic unavailable:", err)
			}
		}
		return 1
	default:
		fmt.Fprintln(diagnostic, "SHADOW INCOMPLETE:", err)
		return 2
	}
}

func loadShadowAttempt(planPath, observationPath, contractSHA string) (shadowAttempt, error) {
	if planPath == "" || observationPath == "" {
		return shadowAttempt{}, fmt.Errorf("--shadow-plan and --shadow-observation are both required")
	}
	var plan testallplan.Plan
	planSHA, err := readShadowJSON(planPath, &plan)
	if err != nil {
		return shadowAttempt{}, fmt.Errorf("expected plan: %w", err)
	}
	if !gitObjectID.MatchString(plan.CandidateSHA) || !gitObjectID.MatchString(plan.CandidateTree) ||
		len(plan.CandidateSHA) != len(plan.CandidateTree) ||
		!shadowAttemptID.MatchString(plan.AttemptID) {
		return shadowAttempt{}, fmt.Errorf("invalid expected plan schema or candidate/attempt identity")
	}
	switch plan.Mode {
	case "quick", "full", "stabilization":
		if plan.Profile != "separate.test-all-"+plan.Mode {
			return shadowAttempt{}, fmt.Errorf("expected plan profile does not match its mode")
		}
	default:
		return shadowAttempt{}, fmt.Errorf("invalid expected plan mode %q", plan.Mode)
	}
	switch plan.Schema {
	case testallplan.SchemaV1:
		if contractSHA != "" || plan.Platform != "" || plan.ContractSHA256 != "" {
			return shadowAttempt{}, fmt.Errorf("legacy plan cannot provide contract binding")
		}
	case testallplan.SchemaV2:
		if plan.Profile != testallplan.FullProfile || plan.Platform != testallplan.FullPlatform ||
			!shadowContractSHA.MatchString(plan.ContractSHA256) || !plan.HasFullStepIDs() {
			return shadowAttempt{}, fmt.Errorf("invalid contract-bound full plan")
		}
		if plan.ContractSHA256 != contractSHA {
			return shadowAttempt{}, fmt.Errorf("plan does not match independently expected contract")
		}
	default:
		return shadowAttempt{}, fmt.Errorf("invalid expected plan schema")
	}
	required := make(map[string]bool, len(plan.RequiredSteps))
	for _, step := range plan.RequiredSteps {
		if strings.TrimSpace(step) == "" || required[step] {
			return shadowAttempt{}, fmt.Errorf("empty or duplicate expected step %q", step)
		}
		required[step] = true
	}
	if err := validateRequiredPassingSteps(plan.Mode, required, true); err != nil {
		return shadowAttempt{}, fmt.Errorf("invalid expected plan: %w", err)
	}
	var observation shadowObservation
	if _, err := readShadowJSON(observationPath, &observation); err != nil {
		return shadowAttempt{}, fmt.Errorf("attempt observation: %w", err)
	}
	if observation.Schema != shadowObservationSchema ||
		observation.shadowIdentity != plan.Identity || observation.PlanSHA256 != planSHA {
		return shadowAttempt{},
			fmt.Errorf("observation does not match expected candidate or attempt binding")
	}
	if failure := observation.RequiredFailure; failure != nil {
		if !required[failure.Step] || failure.ExitCode < 1 || failure.ExitCode > 255 {
			return shadowAttempt{}, fmt.Errorf("invalid retained required failure")
		}
	}
	return shadowAttempt{observation: observation, required: required}, nil
}

func (a shadowAttempt) readSummary(summaryPath, format string) (testAllSummary, error) {
	var summary testAllSummary
	name := filepath.Base(summaryPath)
	switch name {
	case "summary.json", "summary.toon":
		want := strings.TrimPrefix(name, "summary.")
		switch strings.ToLower(strings.TrimSpace(format)) {
		case "", "auto", want:
			format = want
		default:
			return summary, fmt.Errorf("summary format does not match %q", name)
		}
	default:
		return summary, fmt.Errorf("expected summary.json or summary.toon")
	}
	var raw bytes.Buffer
	if err := a.readArtifact(name, summaryPath, &raw); err != nil {
		return summary, err
	}
	if err := reportdecode.DecodeStrictFormat(raw.Bytes(), format, &summary); err != nil {
		return summary, err
	}
	if mode := a.observation.Mode; summary.Mode != mode {
		return summary, fmt.Errorf("summary mode %q does not match expected mode %q", summary.Mode, mode)
	}
	return summary, nil
}

func (a shadowAttempt) firstFailure(summary testAllSummary) (int, *shadowFailure) {
	for i, step := range summary.Steps {
		if a.required[step.Name] && step.Status == "fail" && step.ExitCode != nil &&
			*step.ExitCode > 0 && *step.ExitCode <= 255 {
			return i, &shadowFailure{Step: step.Name, ExitCode: *step.ExitCode}
		}
	}
	return -1, nil
}

func (a shadowAttempt) validate(summaryPath, reportDir, format string) error {
	if failure := a.observation.RequiredFailure; failure != nil {
		return failure
	}
	summary, err := a.readSummary(summaryPath, format)
	if err != nil {
		return err
	}
	if _, failure := a.firstFailure(summary); failure != nil {
		return failure
	}
	if summary.Status != "pass" {
		return fmt.Errorf("summary does not record a pass or a required failure")
	}
	if len(summary.Steps) != len(a.required) {
		return fmt.Errorf("reported step count does not match expected plan")
	}
	for _, step := range summary.Steps {
		if !a.required[step.Name] {
			return fmt.Errorf("unplanned step %q", step.Name)
		}
	}
	checked := 1
	check := func(name, path string, dst io.Writer) error {
		if err := a.readArtifact(name, path, dst); err != nil {
			return err
		}
		checked++
		return nil
	}
	checkLog := func(step testAllStep) error {
		if err := checkShadowLogPath(reportDir, step.Log); err != nil {
			return err
		}
		return check(step.Log, filepath.Join(reportDir, step.Log), io.Discard)
	}
	checkSmoke := func(wants []smokeEvidence) error {
		return validateSmokeEvidence(wants, func(name string, out any) error {
			var raw bytes.Buffer
			if err := check(name, filepath.Join(reportDir, name), &raw); err != nil {
				return err
			}
			return strictjson.DecodeExtensible(raw.Bytes(), out, strictjson.DefaultLimits())
		})
	}
	if err := validateSummary(summary, checkLog, func() error {
		return checkSmoke(fullSmokeEvidence)
	}); err != nil {
		return err
	}
	if summary.Mode == "quick" {
		if err := checkSmoke(fullSmokeEvidence[:1]); err != nil {
			return err
		}
	}
	if checked != len(a.observation.Artifacts) {
		return fmt.Errorf("unexpected artifact in observation")
	}
	return nil
}

func checkShadowLogPath(reportDir, log string) error {
	if filepath.Dir(log) != "logs" || filepath.Clean(log) != log {
		return fmt.Errorf("noncanonical step log %q", log)
	}
	if info, err := os.Lstat(filepath.Join(reportDir, "logs")); err != nil || !info.IsDir() {
		return fmt.Errorf("not a regular logs directory")
	}
	return nil
}

func (a shadowAttempt) readArtifact(name, path string, dst io.Writer) error {
	want, ok := a.observation.Artifacts[name]
	if !ok {
		return fmt.Errorf("missing observed digest for %s", name)
	}
	got, err := readShadowFile(path, dst)
	if err != nil {
		return fmt.Errorf("artifact %s: %w", name, err)
	}
	if got != want {
		return fmt.Errorf("artifact %s digest mismatch", name)
	}
	return nil
}

func readShadowJSON(path string, out any) (string, error) {
	var raw bytes.Buffer
	sum, err := readShadowFile(path, &raw)
	if err != nil {
		return "", err
	}
	return sum, strictjson.Decode(raw.Bytes(), out, strictjson.DefaultLimits())
}

func readShadowFile(path string, dst io.Writer) (string, error) {
	limit := int64(strictjson.DefaultLimits().MaxInputBytes)
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return "", fmt.Errorf("artifact is not a bounded regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, opened) {
		return "", fmt.Errorf("artifact changed before read")
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(hash, dst), io.LimitReader(file, limit+1))
	if err != nil {
		return "", err
	}
	if n > limit {
		return "", fmt.Errorf("artifact exceeds read limit")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
