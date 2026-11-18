package mutate

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/slot"
)

// Test is an exact selector that already passed against Source. Estimate and
// New are used only for the optional cost ratchet.
type Test struct {
	Package, Name string
	Estimate      time.Duration
	New           bool
}

func (t Test) ID() string { return t.Package + "/" + t.Name }

// Options are explicit inputs. Preempt must close when any real request queues,
// including requests from other processes. Its owner must register it before
// calling Run or Matrix and keep the source reserved until this call returns.
type Options struct {
	Source   Source
	LiveRoot string
	WorkDir  string
	Changes  []Change
	Tests    []Test
	Passed   map[string]bool
	Services verify.Services
	// PreSeal derives trust after the mutation and before the image is sealed.
	PreSeal verify.PreSeal
	// SlotDir, when set, is the checkout's .cache/v directory. It supports
	// preparers that require a direct child of that directory.
	SlotDir string
	// SampleSeed selects the image-wide sample instead of changed-line mutations.
	SampleSeed string
	// SamplePackage optionally restricts an explicitly scoped measurement.
	SamplePackage string
	// TestsByDir maps an image-relative package directory to exact test IDs.
	TestsByDir map[string][]string
	// RetainFailures protects images where a mutant causes a failure.
	RetainFailures bool
	// RetryMetadataHeadroom may run retention after a measured shortage.
	RetryMetadataHeadroom func(context.Context, string) error
	Env                   []string
	Preempt               <-chan struct{}
	RunKey                string
	TimeLimit             time.Duration
	MemoryMiB             int
}

// MatrixOptions explicitly caps the experiment and reports the budget first.
type MatrixOptions struct {
	Options
	MaxMutants    int
	NewTestBudget time.Duration
	Announce      func(string)
}

// SampleOptions caps a cold mutation experiment without requesting a matrix.
type SampleOptions struct {
	Options
	MaxMutants int
	Announce   func(string)
}

// Trial never contributes to a pass or to a failing exit code.
type Trial struct {
	Mutant         Mutant
	Status         string // caught, survived, invalid, incomplete, or abandoned
	Screen         string // the current oracle provides no authoritative verdict
	CaughtBy       []string
	TestsRun       []string
	Detail         string
	RetainedAt     string
	ScopeUncertain bool
	trialTime      time.Duration
	cleanupTime    time.Duration
	headroomError  error
}

// Timing reports wall time. The cap cancels work but does not limit filesystem cleanup.
type Timing struct {
	SetupSeconds   float64 `json:"setup_seconds"`
	TrialSeconds   float64 `json:"trial_seconds"`
	CleanupSeconds float64 `json:"cleanup_seconds"`
	CapSeconds     float64 `json:"cap_seconds"`
	CapKnown       bool    `json:"cap_known"`
	OverrunSeconds float64 `json:"overrun_seconds"`
}

// Report is informational and belongs beside, not inside, proof evidence.
type Report struct {
	Trials      []Trial
	Unsupported []string
	Cost        string
	Elapsed     time.Duration
	CapReached  bool
	Abandoned   bool
	TimedOut    bool
	Budget      string
	NoUnique    []string
	UniqueScope string
	Timing      *Timing `json:",omitempty"`
}

// TrustDiagnosticError means a generator or test reported invalid trust.
type TrustDiagnosticError struct{ Code string }

func (e *TrustDiagnosticError) Error() string {
	return "runtime object trust diagnostic " + e.Code
}

// ErrPreempted identifies a real request across experiment setup and trials.
var ErrPreempted = errors.New("real request queued")

var errPreempted = ErrPreempted
var packagePattern = regexp.MustCompile(`^\./[a-zA-Z0-9_./-]+$`)
var testPattern = regexp.MustCompile(`^(Test|Example|Fuzz)[^/\s]*(/[^/\r\n]+)*$`)

// Run tries at most three mutants. Integration calls it only for --mutate,
// after the named tests passed against the same reserved source image.
func Run(ctx context.Context, options Options) (Report, error) {
	return experiment(ctx, options, 3, false, 0, nil)
}

// Sampled runs the explicit cold experiment without calculating uniqueness.
func Sampled(ctx context.Context, options SampleOptions) (Report, error) {
	if options.SampleSeed == "" || options.MaxMutants < 1 ||
		options.MaxMutants > 1000000 || options.TimeLimit <= 0 || options.Announce == nil {
		return Report{}, errors.New("sample needs a seed, mutant and time caps and a cost reporter")
	}
	return experiment(ctx, options.Options, options.MaxMutants, false, 0, options.Announce)
}

// Matrix runs only on an explicitly requested cold run. It reports redundancy
// against the mutants actually tried; it never removes or schedules tests.
func Matrix(ctx context.Context, options MatrixOptions) (Report, error) {
	if options.MaxMutants < 1 || options.MaxMutants > 1000000 ||
		options.TimeLimit <= 0 || options.NewTestBudget < 0 ||
		options.Announce == nil {
		return Report{}, errors.New("matrix needs mutant, time and budget caps and a cost reporter")
	}
	return experiment(ctx, options.Options, options.MaxMutants, true,
		options.NewTestBudget, options.Announce)
}

func validate(options Options) error {
	if options.Services.Executor == nil || options.PreSeal == nil ||
		options.Preempt == nil || options.RunKey == "" {
		return errors.New("executor, pre-seal trust, real-request notification and run key are required")
	}
	if len(options.Tests) == 0 {
		return errors.New("at least one named, passing test is required")
	}
	if err := validateTests(options.Tests, options.Passed, true); err != nil {
		return err
	}
	if options.MemoryMiB < 0 || options.TimeLimit < 0 {
		return errors.New("invalid resource limit")
	}
	if err := checkWorkDir(options.LiveRoot, options.WorkDir); err != nil {
		return err
	}
	if options.SlotDir != "" {
		want := filepath.Join(options.LiveRoot, ".cache", "v")
		resolved, err := filepath.EvalSymlinks(want)
		if err != nil || resolved != want || options.SlotDir != want {
			return errors.New("mutant slot directory must be the checkout's real .cache/v")
		}
	}
	return checkEnvironment(options.LiveRoot, options.Env)
}

func validateTests(tests []Test, passed map[string]bool, requirePass bool) error {
	if len(tests) == 0 {
		return errors.New("at least one named test is required")
	}
	seen := make(map[string]bool)
	for _, test := range tests {
		clean := strings.TrimPrefix(test.Package, "./")
		validPackage := test.Package == "." ||
			(packagePattern.MatchString(test.Package) && safeRelative(clean))
		if !validPackage ||
			!testPattern.MatchString(test.Name) || seen[test.ID()] ||
			(requirePass && !passed[test.ID()]) {
			return fmt.Errorf("invalid, duplicate or unpassed named test: %s", test.ID())
		}
		seen[test.ID()] = true
	}
	return nil
}

func checkEnvironment(liveRoot string, env []string) error {
	values := make(map[string]string)
	for _, item := range env {
		key, value, ok := strings.Cut(item, "=")
		if !ok || key == "" {
			return fmt.Errorf("invalid environment entry")
		}
		if _, duplicate := values[key]; duplicate {
			return fmt.Errorf("duplicate environment key %s", key)
		}
		values[key] = value
	}
	cache, err := filepath.EvalSymlinks(filepath.Join(liveRoot, ".cache"))
	if err != nil {
		return err
	}
	for _, key := range []string{"GOCACHE", "GOTMPDIR"} {
		path := values[key]
		if !filepath.IsAbs(path) {
			return fmt.Errorf("%s must be an absolute directory in the checkout .cache", key)
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		rel, err := filepath.Rel(cache, resolved)
		if err != nil || !safeRelative(rel) {
			return fmt.Errorf("%s must be below the checkout .cache", key)
		}
		if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
			return fmt.Errorf("%s must be a directory", key)
		}
	}
	return nil
}

func experiment(ctx context.Context, options Options, max int, matrix bool, budget time.Duration,
	announce func(string)) (report Report, err error) {
	started := time.Now()
	report.Timing = &Timing{CapSeconds: options.TimeLimit.Seconds(), CapKnown: true}
	var setup, trials, cleanup time.Duration
	defer func() {
		report.Elapsed = time.Since(started)
		setup = report.Elapsed - trials - cleanup
		if setup < 0 {
			setup = 0
		}
		report.Timing.SetupSeconds = setup.Seconds()
		report.Timing.TrialSeconds = trials.Seconds()
		report.Timing.CleanupSeconds = cleanup.Seconds()
		if options.TimeLimit > 0 && report.Elapsed > options.TimeLimit {
			report.Timing.OverrunSeconds = (report.Elapsed - options.TimeLimit).Seconds()
		}
		if matrix {
			report.NoUnique = noUnique(report.Trials, options.Tests)
			report.UniqueScope = fmt.Sprintf("against the %d mutants actually tried", len(report.Trials))
			if report.Abandoned || report.TimedOut || len(report.Trials) == 0 {
				report.NoUnique = nil
				report.UniqueScope += "; unknown because the experiment did not finish"
			} else {
				for _, trial := range report.Trials {
					if trial.Status != "caught" && trial.Status != "survived" {
						report.UniqueScope += "; unknown because a trial was incomplete or invalid"
						break
					}
				}
			}
		}
	}()
	if err = validate(options); err != nil {
		return report, err
	}
	if announce != nil {
		report.Cost = fmt.Sprintf("up to %d mutants, %s total; new-test budget %s",
			max, options.TimeLimit, budget)
		var estimate time.Duration
		known := true
		for _, test := range options.Tests {
			if test.Estimate <= 0 {
				known = false
			} else if test.Estimate <= time.Duration((1<<63-1)/int64(max))-estimate {
				estimate += test.Estimate
			} else {
				known = false
			}
		}
		if known {
			report.Cost += fmt.Sprintf("; estimated test time at most %s", estimate*time.Duration(max))
		} else {
			report.Cost += "; estimated test time unknown"
		}
		announce(report.Cost)
	}
	if matrix {
		report.Budget = budgetStatus(options.Tests, budget)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		select {
		case <-options.Preempt:
			cancel(errPreempted)
		case <-ctx.Done():
		}
	}()
	if options.TimeLimit > 0 {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, started.Add(options.TimeLimit))
		defer stop()
	}
	if err = checkSource(ctx, options.Source); err != nil {
		if ctx.Err() != nil {
			return interrupted(report, ctx), nil
		}
		return report, err
	}
	var mutants []Mutant
	var unsupported []string
	if options.SampleSeed != "" {
		mutants, report.CapReached, err = sample(ctx, options.Source.Root, options.SampleSeed,
			options.SamplePackage, max)
	} else {
		mutants, unsupported, err = Candidates(options.Source.Root, options.Changes, max+1)
	}
	if err != nil {
		if ctx.Err() != nil {
			return interrupted(report, ctx), nil
		}
		return report, err
	}
	report.Unsupported = unsupported
	if len(mutants) > max {
		mutants = mutants[:max]
		report.CapReached = true
	}
	for _, mutant := range mutants {
		if ctx.Err() != nil {
			return interrupted(report, ctx), nil
		}
		trial := try(ctx, options, mutant, matrix)
		trials += trial.trialTime
		cleanup += trial.cleanupTime
		if ctx.Err() != nil && trial.Status != "invalid" {
			trial.Status = "incomplete"
			if errors.Is(context.Cause(ctx), errPreempted) {
				trial.Status = "abandoned"
			}
		}
		report.Trials = append(report.Trials, trial)
		if trial.headroomError != nil {
			return report, trial.headroomError
		}
		if ctx.Err() != nil {
			return interrupted(report, ctx), nil
		}
	}
	return report, nil
}

func interrupted(report Report, ctx context.Context) Report {
	if errors.Is(context.Cause(ctx), errPreempted) {
		report.Abandoned = true
	} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		report.TimedOut = true
	}
	return report
}

func try(ctx context.Context, options Options, mutant Mutant, matrix bool) (trial Trial) {
	trial = Trial{Mutant: mutant, Status: "incomplete", Screen: "not screened"}
	tests := options.Tests
	if options.TestsByDir != nil {
		wanted := make(map[string]bool)
		for _, id := range options.TestsByDir[filepath.Dir(mutant.Path)] {
			wanted[id] = true
		}
		tests = nil
		for _, test := range options.Tests {
			if wanted[test.ID()] {
				tests = append(tests, test)
				delete(wanted, test.ID())
			}
		}
		if len(wanted) != 0 || len(tests) == 0 {
			trial.Detail = "no verified test import closure reaches this package"
			return trial
		}
		sort.SliceStable(tests, func(i, j int) bool {
			if tests[i].Estimate <= 0 {
				return false
			}
			return tests[j].Estimate <= 0 || tests[i].Estimate < tests[j].Estimate
		})
	}
	if strings.HasPrefix(mutant.Path, "compiler/") {
		trial.Detail = "replay has shadow verdicts only"
	}
	image, err := cloneImage(ctx, options.Source, options.WorkDir, options.SlotDir,
		&mutant, options.PreSeal, options.RetryMetadataHeadroom)
	if err != nil {
		trial.Detail = err.Error()
		trial.RetainedAt = image.root
		trial.ScopeUncertain = errors.Is(err, admission.ErrScopeUncertain)
		var low *slot.MetadataHeadroomError
		if errors.As(err, &low) {
			trial.headroomError = err
		}
		var diagnostic *TrustDiagnosticError
		if errors.As(err, &diagnostic) {
			trial.Status = "invalid"
		} else if errors.Is(context.Cause(ctx), errPreempted) {
			trial.Status = "abandoned"
		}
		return trial
	}
	clean := true
	defer func() {
		cleanupStarted := time.Now()
		defer func() { trial.cleanupTime += time.Since(cleanupStarted) }()
		if !clean || ctx.Err() != nil {
			if ctx.Err() != nil && trial.Status != "invalid" {
				trial.Status = "incomplete"
				if errors.Is(context.Cause(ctx), errPreempted) {
					trial.Status = "abandoned"
				}
			}
			trial.RetainedAt = image.root
			return
		}
		if err := slot.CheckExceptions(image.root, options.Source.Image.Exceptions); err != nil {
			trial.Status = "invalid"
			trial.Detail = err.Error()
		}
		if trial.Status == "invalid" {
			trial.CaughtBy = nil
		}
		if options.RetainFailures && (trial.Status == "caught" || trial.Status == "invalid") {
			trial.RetainedAt = image.root
			return
		}
		if err := image.discard(ctx); err != nil {
			trial.RetainedAt = image.root
			trial.Detail = strings.TrimSpace(trial.Detail + "; " + err.Error())
		}
	}()
	trialStarted := time.Now()
	defer func() { trial.trialTime += time.Since(trialStarted) }()
	for _, test := range tests {
		status, detail, err := runTest(ctx, options, image.root, test)
		if err != nil {
			// An executor error may mean descendants remain. Keep the image.
			clean = false
			trial.Detail = err.Error()
			trial.ScopeUncertain = errors.Is(err, admission.ErrScopeUncertain)
			if status == "invalid" {
				trial.Status, trial.Detail = status, detail+": "+err.Error()
				trial.CaughtBy = nil
			} else if errors.Is(context.Cause(ctx), errPreempted) {
				trial.Status = "abandoned"
			}
			return trial
		}
		trial.TestsRun = append(trial.TestsRun, test.ID())
		switch status {
		case "failed":
			trial.CaughtBy = append(trial.CaughtBy, test.ID())
			if !matrix {
				trial.Status = "caught"
				return trial
			}
		case "passed":
		default:
			trial.Status, trial.Detail = "invalid", detail
			return trial
		}
	}
	if len(trial.CaughtBy) != 0 {
		trial.Status = "caught"
	} else {
		trial.Status = "survived"
	}
	return trial
}

type limitedBuffer struct {
	buf       bytes.Buffer
	truncated bool
	trustCode string
	tail      string
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	const max = 8 << 20
	n := len(p)
	chunk := b.tail + string(p)
	for _, code := range []string{"RTM1011", "RTM2008"} {
		if strings.Contains(chunk, code) && b.trustCode == "" {
			b.trustCode = code
		}
	}
	const tailSize = len("RTM1011") - 1
	if len(chunk) > tailSize {
		chunk = chunk[len(chunk)-tailSize:]
	}
	b.tail = chunk
	remaining := max - b.buf.Len()
	if len(p) > remaining {
		p, b.truncated = p[:remaining], true
	}
	_, _ = b.buf.Write(p)
	return n, nil
}

func runTest(ctx context.Context, options Options, root string, test Test) (string, string, error) {
	parts := strings.Split(test.Name, "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	var stdout, stderr limitedBuffer
	job := verifyexec.Job{RunKey: options.RunKey, Name: "mutation " + test.ID(), Class: "cold",
		Argv: []string{"go", "test", "-json", "-count=1", "-p=1", "-run",
			strings.Join(parts, "/"), test.Package},
		Dir: root, Env: options.Env, CompilerWeight: 1, MemoryMiB: options.MemoryMiB,
		Stdout: &stdout, Stderr: &stderr}
	out, err := options.Services.Executor.Run(ctx, job)
	for _, buffer := range []*limitedBuffer{&stdout, &stderr} {
		if buffer.trustCode != "" {
			return "invalid", "runtime object trust diagnostic " + buffer.trustCode, err
		}
	}
	if err != nil {
		return "", "", err
	}
	if out.CPUBudgetExceeded {
		return "invalid", "executor CPU budget was exceeded", nil
	}
	if stdout.truncated || stderr.truncated {
		return "invalid", "test output exceeded the capture limit", nil
	}
	var terminal string
	childSkipped := false
	scanner := bufio.NewScanner(&stdout.buf)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var event struct{ Action, Test string }
		if strictjson.DecodeExtensible(scanner.Bytes(), &event, strictjson.UnlimitedLimits()) == nil {
			if strings.HasPrefix(event.Test, test.Name+"/") && event.Action == "skip" {
				childSkipped = true
			}
			if event.Test == test.Name {
				switch event.Action {
				case "pass", "fail", "skip":
					terminal = event.Action
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "invalid", err.Error(), nil
	}
	if terminal == "fail" && out.ExitCode != 0 {
		return "failed", "", nil
	}
	if terminal == "pass" && out.ExitCode == 0 && !childSkipped {
		return "passed", "", nil
	}
	return "invalid", fmt.Sprintf("no valid terminal event (exit %d, event %q): %s",
		out.ExitCode, terminal, strings.TrimSpace(stderr.buf.String())), nil
}

// NewTestBudgetStatus compares measured new-test time with the requested limit.
func NewTestBudgetStatus(tests []Test, budget time.Duration) string {
	return budgetStatus(tests, budget)
}

func budgetStatus(tests []Test, budget time.Duration) string {
	var total time.Duration
	for _, test := range tests {
		if test.New {
			if test.Estimate <= 0 {
				return "unknown: a new test has no measured cost"
			}
			if test.Estimate > time.Duration(1<<63-1)-total {
				return "unknown: the new-test cost exceeds the measurable range"
			}
			total += test.Estimate
		}
	}
	if total > budget {
		return fmt.Sprintf("exceeded: %s of %s", total, budget)
	}
	return fmt.Sprintf("within budget: %s of %s", total, budget)
}

func noUnique(trials []Trial, tests []Test) []string {
	if len(trials) == 0 {
		return nil
	}
	// An incomplete trial cannot support a claim about any test's contribution.
	for _, trial := range trials {
		if trial.Status != "caught" && trial.Status != "survived" {
			return nil
		}
	}
	var result []string
	for _, test := range tests {
		unique := false
		for _, trial := range trials {
			if len(trial.CaughtBy) == 1 && trial.CaughtBy[0] == test.ID() {
				unique = true
			}
		}
		if !unique {
			result = append(result, test.ID())
		}
	}
	return result
}

// Strength is a receipt annotation, not a status or an exit code.
func (report Report) Strength() string {
	caught, tested := 0, 0
	unfinished := 0
	var survivors []string
	for _, trial := range report.Trials {
		switch trial.Status {
		case "caught":
			caught++
			tested++
		case "survived":
			tested++
			survivors = append(survivors, fmt.Sprintf("%s at %s:%d", trial.Mutant.Function,
				trial.Mutant.Path, trial.Mutant.Line))
		default:
			unfinished++
		}
	}
	line := fmt.Sprintf("%d of %d tested changes were caught", caught, tested)
	if len(survivors) > 0 {
		line += "; " + strings.Join(survivors, ", ") + " survived"
	}
	if unfinished != 0 {
		line += fmt.Sprintf("; %d invalid or incomplete", unfinished)
	}
	if report.Abandoned {
		line += "; abandoned when a real request queued"
	}
	if report.TimedOut {
		line += "; time cap reached"
	}
	if timing := report.Timing; timing != nil {
		line += fmt.Sprintf("; setup %.3fs, trial %.3fs, cleanup %.3fs", timing.SetupSeconds,
			timing.TrialSeconds, timing.CleanupSeconds)
		switch {
		case !timing.CapKnown:
			line += "; cap and overrun unknown"
		case timing.CapSeconds <= 0:
			line += "; no time cap"
		default:
			line += fmt.Sprintf("; cap %.3fs, overrun %.3fs (cap is not kernel-enforced)",
				timing.CapSeconds, timing.OverrunSeconds)
		}
	}
	return line
}
