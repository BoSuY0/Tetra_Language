package full

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
)

// AuditOptions binds a sample to its receipt, anchor, image and executor.
// Candidates must be decided proofs for tests covered by that cold anchor.
type AuditOptions struct {
	RunID, AnchorID string
	ImageDir        string
	Candidates      []AuditCandidate
	Weights         ReachWeights
	Budget          time.Duration
	Executor        verifyexec.Executor
	Environment     []string
	Store           AuditStore
}

// RunAudit registers all proof use before running a random sample. A test
// failure disables its rule; incomplete execution never validates the proofs.
func RunAudit(ctx context.Context, opts AuditOptions) (AuditSample, error) {
	var sample AuditSample
	if opts.RunID == "" || opts.AnchorID == "" || !filepath.IsAbs(opts.ImageDir) ||
		opts.Executor == nil || opts.Budget <= 0 || opts.Budget > 30*time.Second ||
		len(opts.Candidates) == 0 {
		return sample, errors.New("audit needs an image, executor, proofs and a deadline up to 30s")
	}
	rules := make([]proof.Rule, 0, len(opts.Candidates))
	for _, candidate := range opts.Candidates {
		rule := proof.Rule(candidate.Rule)
		if !maps.CanonicalTestID(candidate.TestID) || !validAuditRule(rule) {
			return sample, fmt.Errorf("invalid audit test or proof rule: %s", candidate.TestID)
		}
		rules = append(rules, rule)
	}
	var err error
	sample, err = DrawAuditSample(opts.Candidates, opts.Weights, opts.Budget.Seconds())
	if err != nil {
		return sample, err
	}
	if err = opts.Store.RegisterUse(opts.RunID, rules); err != nil {
		return sample, err
	}
	deadline, cancel := context.WithTimeout(ctx, opts.Budget)
	defer cancel()
	env := opts.Environment
	if env == nil {
		env = os.Environ()
	}
	for _, candidate := range sample.Tests {
		index := strings.LastIndexByte(candidate.TestID, '/')
		pkg, name := candidate.TestID[:index], candidate.TestID[index+1:]
		var output bytes.Buffer
		job := verifyexec.Job{RunKey: opts.RunID, Name: "audit " + candidate.TestID,
			Class: "merge", Dir: opts.ImageDir, Env: env, CompilerWeight: 1,
			Argv: []string{"go", "test", "-json", "-p=1", "-count=1",
				"-run", "^" + regexp.QuoteMeta(name) + "$", pkg},
			Stdout: &output, Stderr: &output}
		outcome, runErr := opts.Executor.Run(deadline, job)
		if runErr != nil || deadline.Err() != nil || outcome.CPUBudgetExceeded {
			if outcome.CPUBudgetExceeded {
				runErr = errors.Join(runErr, errors.New("audit CPU budget exceeded"))
			}
			return sample, fmt.Errorf("audit incomplete for %s: %w", candidate.TestID,
				errors.Join(runErr, deadline.Err()))
		}
		action, terminalErr := auditTerminal(output.Bytes(), name)
		if terminalErr != nil {
			message := strings.TrimSpace(output.String())
			if len(message) > 2048 {
				message = message[:2048]
			}
			return sample, fmt.Errorf("audit incomplete for %s: %w: %s",
				candidate.TestID, terminalErr, message)
		}
		if (action == "fail" && outcome.ExitCode != 0) ||
			(action == "skip" && outcome.ExitCode == 0) {
			err := opts.Store.Disable(AuditRegression{Rule: proof.Rule(candidate.Rule),
				RunID: opts.RunID, AnchorID: opts.AnchorID, TestID: candidate.TestID,
				Seed: sample.Seed, Detail: "the audit test failed or skipped after proof reuse"})
			if err != nil {
				return sample, err
			}
			return sample, fmt.Errorf("audit mismatch: %s failed or skipped; rule %s disabled",
				candidate.TestID, candidate.Rule)
		}
		if action != "pass" || outcome.ExitCode != 0 {
			return sample, fmt.Errorf("audit incomplete for %s: action=%s exit=%d",
				candidate.TestID, action, outcome.ExitCode)
		}
	}
	affected, err := opts.Store.Affected(opts.RunID)
	if err != nil {
		return sample, err
	}
	if len(affected) != 0 {
		return sample, fmt.Errorf("audit receipt is affected by disabled rules: %v", affected)
	}
	return sample, nil
}

func auditTerminal(data []byte, name string) (string, error) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	var action, explicit string
	subtestSkipped := false
	for scanner.Scan() {
		var event struct{ Action, Test, Output string }
		if strictjson.DecodeExtensible(scanner.Bytes(), &event, strictjson.UnlimitedLimits()) != nil {
			continue
		}
		if strings.HasPrefix(event.Test, name+"/") && event.Action == "skip" {
			subtestSkipped = true
		}
		if event.Test != name {
			continue
		}
		if event.Action == "pass" || event.Action == "fail" || event.Action == "skip" {
			if action != "" {
				return "", errors.New("duplicate test terminal result")
			}
			action = event.Action
		}
		if event.Action == "output" {
			for _, outcome := range []string{"pass", "fail", "skip"} {
				marker := "--- " + strings.ToUpper(outcome) + ": " + name + " ("
				if strings.HasPrefix(strings.TrimSpace(event.Output), marker) {
					explicit = outcome
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	if action == "" || explicit != action {
		return "", errors.New("test terminal result or explicit test output missing")
	}
	if action == "pass" && subtestSkipped {
		return "skip", nil
	}
	return action, nil
}
