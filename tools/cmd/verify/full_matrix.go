//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
)

type coldExperimentOptions struct {
	cold, mutants, matrix bool
	maps, allowLong       bool
	memoryEvidence        bool
	maxMutants            int
	mutationTime, budget  time.Duration
}

func parseColdExperiment(args []string) (coldExperimentOptions, error) {
	result := coldExperimentOptions{maxMutants: 20, mutationTime: time.Hour, budget: time.Minute}
	var ordinary []string
	seen := map[string]bool{}
	for _, arg := range args {
		name, value, hasValue := strings.Cut(arg, "=")
		switch name {
		case "--maps", "--allow-long", "--retain-memory-evidence":
			if hasValue || seen[name] {
				return result, fmt.Errorf("invalid or duplicate %s", name)
			}
			seen[name] = true
			switch name {
			case "--maps":
				result.maps = true
			case "--allow-long":
				result.allowLong = true
			case "--retain-memory-evidence":
				result.memoryEvidence = true
			}
		case "--matrix", "--detection-matrix":
			if hasValue || seen["matrix"] {
				return result, errors.New("duplicate or invalid detection matrix option")
			}
			seen["matrix"], result.matrix = true, true
		case "--max-mutants", "--mutation-time", "--new-test-budget":
			if !hasValue || seen[name] {
				return result, fmt.Errorf("invalid or duplicate %s", name)
			}
			seen[name] = true
			if name == "--max-mutants" {
				count, err := strconv.Atoi(value)
				if err != nil || count < 1 || count > 1000000 {
					return result, errors.New("--max-mutants must be between 1 and 1000000")
				}
				result.maxMutants = count
			} else {
				duration, err := time.ParseDuration(value)
				if err != nil || duration < 0 || (name == "--mutation-time" && duration == 0) {
					return result, fmt.Errorf("%s requires a valid nonnegative duration", name)
				}
				if name == "--mutation-time" {
					result.mutationTime = duration
				} else {
					result.budget = duration
				}
			}
		default:
			ordinary = append(ordinary, arg)
		}
	}
	var err error
	result.cold, result.mutants, err = fullOptions(ordinary)
	if err != nil {
		return result, err
	}
	if result.matrix && !result.cold {
		return result, errors.New("--detection-matrix requires --cold")
	}
	if result.allowLong && !result.cold {
		return result, errors.New("--allow-long requires --cold")
	}
	if result.memoryEvidence && (!result.cold || result.mutants || result.matrix) {
		return result, errors.New("--retain-memory-evidence requires an ordinary --cold run")
	}
	if !result.matrix && !result.mutants &&
		(seen["--max-mutants"] || seen["--mutation-time"] || seen["--new-test-budget"]) {
		return result, errors.New("mutation limits require --mutants or --detection-matrix")
	}
	if seen["--new-test-budget"] && !result.matrix {
		return result, errors.New("--new-test-budget requires --detection-matrix")
	}
	return result, nil
}

var errMutationRequest = mutate.ErrPreempted

func coldMutationExperiment(root, request string, executor *admission.Executor,
	settings coldExperimentOptions, output io.Writer) *verifyfull.ExperimentConfig {
	return &verifyfull.ExperimentConfig{
		Run:       coldMutationExperimentWithin(root, request, executor, settings, output, ""),
		TimeLimit: settings.mutationTime,
		RetryMetadataHeadroom: func(ctx context.Context, path string) error {
			return requireImageHeadroom(ctx, root, path)
		},
	}
}

func coldMutationExperimentWithin(root, request string, executor *admission.Executor,
	settings coldExperimentOptions, output io.Writer, samplePackage string) verifyfull.ColdExperiment {
	return func(parent context.Context, input verifyfull.ExperimentInput) (
		report mutate.Report, keep bool, returnErr error,
	) {
		started := time.Now()
		var trialStart time.Time
		if settings.matrix {
			report.Budget = "unknown: test measurements are unavailable"
			report.UniqueScope = "unknown: the experiment did not complete"
			if input.Previous == nil {
				report.Budget = unknownPreviousBudget(input.PreviousProblem)
			}
		}
		ctx, cancel := context.WithCancelCause(parent)
		defer cancel(nil)
		ctx, deadline := context.WithTimeout(ctx, settings.mutationTime)
		defer deadline()
		preempt, err := executor.RealRequestSignal(ctx, request)
		if err != nil {
			return report, false, fmt.Errorf("arm real-request preemption: %w", err)
		}
		select {
		case <-preempt:
			cancel(errMutationRequest)
		default:
		}
		go func() {
			select {
			case <-preempt:
				cancel(errMutationRequest)
			case <-ctx.Done():
			}
		}()
		defer func() {
			if errors.Is(context.Cause(ctx), errMutationRequest) {
				report.Abandoned = true
			} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				report.TimedOut = true
			}
			if settings.matrix && input.Previous == nil {
				report.Budget = unknownPreviousBudget(input.PreviousProblem)
			} else if settings.matrix && report.Budget == "" {
				report.Budget = "unknown: test measurements are unavailable"
			}
			if settings.matrix && report.UniqueScope == "" {
				report.UniqueScope = "unknown: the experiment did not complete"
			}
			if settings.matrix && (report.Abandoned || report.TimedOut) {
				report.NoUnique = nil
				if !strings.Contains(report.UniqueScope, "unknown") {
					report.UniqueScope += "; unknown because the experiment did not finish"
				}
			}
			report.Elapsed = time.Since(started)
			if report.Timing == nil {
				report.Timing = &mutate.Timing{SetupSeconds: report.Elapsed.Seconds()}
			} else if !trialStart.IsZero() {
				report.Timing.SetupSeconds += trialStart.Sub(started).Seconds()
			}
			report.Timing.CapSeconds = settings.mutationTime.Seconds()
			report.Timing.CapKnown = true
			if report.Elapsed > settings.mutationTime {
				report.Timing.OverrunSeconds = (report.Elapsed - settings.mutationTime).Seconds()
			}
		}()
		tests, passed, err := mutationTests(input.Receipt, input.Previous)
		if err != nil {
			return report, false, err
		}
		if settings.matrix && input.Previous != nil {
			report.Budget = mutate.NewTestBudgetStatus(tests, settings.budget)
		}
		report.Cost = mutationCost(tests, settings)
		if _, err := fmt.Fprintln(output, "Mutation estimate:", report.Cost); err != nil {
			return report, false, err
		}
		reaching, err := mutationImportClosure(ctx, executor, input.Receipt.Run,
			input.Lease.Path(), input.Env, tests)
		if err != nil {
			return report, errors.Is(err, admission.ErrScopeUncertain), err
		}
		work := filepath.Join(root, ".cache/verify/mutations", input.Receipt.Run)
		if err := os.MkdirAll(work, 0o700); err != nil {
			return report, false, err
		}
		goRoot := environmentValue(input.Env, "GOROOT")
		if !filepath.IsAbs(goRoot) {
			return report, false, errors.New("cold experiment has no pinned Go root")
		}
		module := environmentValue(input.Env, "GOMODCACHE")
		path := environmentValue(input.Env, "PATH")
		if !filepath.IsAbs(module) || path == "" {
			return report, false, errors.New("cold experiment has no pinned Go inputs")
		}
		trustExecutor := coldTrustInputs{inner: executor, goRoot: goRoot, module: module, path: path}
		preSeal, err := mutantTrust(root, work, filepath.Join(goRoot, "bin/go"),
			input.Receipt.Run, trustExecutor)
		if err != nil {
			return report, false, err
		}
		remaining := settings.mutationTime - time.Since(started)
		if remaining <= 0 {
			report.TimedOut = true
			return report, false, errors.New("mutation time cap reached during setup")
		}
		options := mutate.Options{Source: mutate.Source{Root: input.Lease.Path(),
			Image: input.Lease.Image()}, LiveRoot: root, WorkDir: work,
			SlotDir: filepath.Join(root, ".cache/v"), PreSeal: preSeal,
			RetryMetadataHeadroom: func(ctx context.Context, path string) error {
				return requireImageHeadroom(ctx, root, path)
			},
			Services: verify.Services{Executor: executor}, Env: input.Env, Preempt: preempt,
			RunKey: input.Receipt.Run, TimeLimit: remaining, Tests: tests, Passed: passed,
			SampleSeed: input.Receipt.GitTree, SamplePackage: samplePackage,
			TestsByDir: reaching, RetainFailures: true}
		announce := func(string) {}
		trialStart = time.Now()
		if settings.matrix {
			report, err = mutate.Matrix(ctx, mutate.MatrixOptions{Options: options,
				MaxMutants: settings.maxMutants, NewTestBudget: settings.budget, Announce: announce})
		} else {
			report, err = mutate.Sampled(ctx, mutate.SampleOptions{Options: options,
				MaxMutants: settings.maxMutants, Announce: announce})
		}
		report.Cost = mutationCost(tests, settings)
		for _, trial := range report.Trials {
			keep = keep || trial.ScopeUncertain
		}
		return report, keep || errors.Is(err, admission.ErrScopeUncertain), err
	}
}

func unknownPreviousBudget(problem string) string {
	if problem == "" {
		problem = "no previous anchor"
	}
	return "unknown: " + problem
}

type coldTrustInputs struct {
	inner                verifyexec.Executor
	goRoot, module, path string
}

func (e coldTrustInputs) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if job.Class != "cold" {
		return verifyexec.Outcome{}, errors.New("mutant trust job is not cold")
	}
	job.Env = envWith(job.Env, map[string]string{
		"GOROOT": e.goRoot, "GOMODCACHE": e.module, "PATH": e.path,
	})
	return e.inner.Run(ctx, job)
}

func mutationTests(receipt ledger.Receipt, previous *verifyfull.Anchor) (
	[]mutate.Test, map[string]bool, error,
) {
	var tests []mutate.Test
	passed := make(map[string]bool)
	for _, result := range receipt.Results {
		pkg, name, ok := splitMutationTest(result.ID)
		if !ok || strings.Contains(name, "/") {
			continue
		}
		if result.Status != "passed" || passed[result.ID] {
			return nil, nil, fmt.Errorf("cold test is not a unique pass: %s", result.ID)
		}
		estimate := time.Duration(0)
		if result.Seconds > 0 && result.Seconds < float64((1<<63-1)/int64(time.Second)) {
			estimate = time.Duration(result.Seconds * float64(time.Second))
		}
		isNew := false
		if previous != nil {
			_, existed := previous.Proof.Tests[result.ID]
			isNew = !existed
		}
		tests = append(tests, mutate.Test{Package: pkg, Name: name, Estimate: estimate, New: isNew})
		passed[result.ID] = true
	}
	if len(tests) == 0 {
		return nil, nil, errors.New("the cold receipt contains no named Go tests")
	}
	sort.Slice(tests, func(i, j int) bool { return tests[i].ID() < tests[j].ID() })
	return tests, passed, nil
}

func splitMutationTest(id string) (string, string, bool) {
	position := -1
	for _, prefix := range []string{"/Test", "/Example", "/Fuzz"} {
		if i := strings.Index(id, prefix); i >= 0 && (position < 0 || i < position) {
			position = i
		}
	}
	if position < 1 || !strings.HasPrefix(id, "./") {
		return "", "", false
	}
	return id[:position], id[position+1:], true
}

func environmentValue(env []string, name string) string {
	for _, entry := range env {
		if key, value, ok := strings.Cut(entry, "="); ok && key == name {
			return value
		}
	}
	return ""
}

func mutationCost(tests []mutate.Test, settings coldExperimentOptions) string {
	var total time.Duration
	known := true
	for _, test := range tests {
		limit := time.Duration((1<<63 - 1) / int64(settings.maxMutants))
		if test.Estimate <= 0 || test.Estimate > limit-total {
			known = false
			break
		}
		total += test.Estimate
	}
	estimate := "unknown"
	if known {
		estimate = (total * time.Duration(settings.maxMutants)).String()
	}
	return fmt.Sprintf("up to %d mutants; estimated test time %s; time cap %s",
		settings.maxMutants, estimate, settings.mutationTime)
}

type listedPackage struct {
	ImportPath string
	Dir        string
	ForTest    string
	Deps       []string
	Incomplete bool
	Error      *struct{ Err string }
}

type listBuffer struct {
	bytes.Buffer
	overflow bool
}

func (b *listBuffer) Write(data []byte) (int, error) {
	n := len(data)
	if b.Len()+n > 64<<20 {
		b.overflow = true
		return n, nil
	}
	_, _ = b.Buffer.Write(data)
	return n, nil
}

// mutationImportClosure derives package reach from the same sealed image and
// named cold inventory. An incomplete Go list cannot justify omitting tests.
func mutationImportClosure(ctx context.Context, executor verifyexec.Executor, run, image string,
	env []string, tests []mutate.Test) (map[string][]string, error) {
	packages := map[string]bool{}
	for _, test := range tests {
		packages[test.Package] = true
	}
	args := []string{"go", "list", "-e", "-deps", "-test", "-json"}
	var names []string
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)
	args = append(args, names...)
	var stdout, stderr listBuffer
	out, err := executor.Run(ctx, verifyexec.Job{RunKey: run, Name: "mutation import closure",
		Class: "cold", Dir: image, Argv: args, Env: env, CompilerWeight: 1,
		MemoryMiB: 2048, Stdout: &stdout, Stderr: &stderr})
	if err != nil {
		return nil, err
	}
	if out.ExitCode != 0 || stdout.overflow || stderr.overflow {
		return nil, fmt.Errorf("mutation import closure failed (exit %d): %s",
			out.ExitCode, stderr.String())
	}
	listed, err := decodeJSONObjects[listedPackage](stdout.Bytes())
	if err != nil {
		return nil, fmt.Errorf("invalid mutation import closure: %w", err)
	}
	for _, pkg := range listed {
		if pkg.Error != nil || pkg.Incomplete {
			return nil, fmt.Errorf("incomplete mutation import closure: %s", pkg.ImportPath)
		}
	}
	byDir := map[string]string{}
	for _, pkg := range listed {
		if pkg.ForTest == "" && pkg.Dir != "" && !strings.Contains(pkg.ImportPath, " [") {
			byDir[pkg.Dir] = pkg.ImportPath
		}
	}
	reaching := map[string]map[string]bool{}
	for _, test := range tests {
		path := filepath.Join(image, strings.TrimPrefix(test.Package, "./"))
		importPath := byDir[path]
		if importPath == "" {
			return nil, fmt.Errorf("cold test package has no import closure: %s", test.Package)
		}
		deps := map[string]bool{importPath: true}
		for _, pkg := range listed {
			if pkg.ImportPath == importPath || pkg.ForTest == importPath {
				for _, dep := range pkg.Deps {
					canonical, _, _ := strings.Cut(dep, " [")
					deps[canonical] = true
				}
			}
		}
		for dir, pkg := range byDir {
			if !deps[pkg] {
				continue
			}
			rel, err := filepath.Rel(image, dir)
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
			if reaching[rel] == nil {
				reaching[rel] = map[string]bool{}
			}
			reaching[rel][test.ID()] = true
		}
	}
	result := map[string][]string{}
	for dir, ids := range reaching {
		for id := range ids {
			result[dir] = append(result[dir], id)
		}
		sort.Strings(result[dir])
	}
	return result, nil
}

func showColdMutationReport(output io.Writer, dir string, jsonl bool) {
	stored, err := verifyfull.ReadMutationReport(dir)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		if jsonl {
			_ = json.NewEncoder(output).Encode(map[string]string{
				"kind": "mutation_report", "error": "damaged mutation report: " + err.Error(),
			})
		} else {
			_, _ = fmt.Fprintln(output, "mutation report damaged:", err)
		}
		return
	}
	if jsonl {
		_ = json.NewEncoder(output).Encode(struct {
			Kind   string                    `json:"kind"`
			Report verifyfull.MutationReport `json:"report"`
		}{"mutation_report", stored})
		return
	}
	report := stored.Report
	_, _ = fmt.Fprintln(output, "mutation experiment:", report.Strength())
	if report.Cost != "" {
		_, _ = fmt.Fprintln(output, "  cost:", report.Cost)
	}
	if stored.Mode == "detection-matrix" {
		_, _ = fmt.Fprintln(output, "  mutant | result | caught by")
	}
	for _, trial := range report.Trials {
		caught := strings.Join(trial.CaughtBy, ", ")
		if caught == "" {
			caught = "none"
			if trial.Status != "survived" && trial.Status != "caught" {
				caught = "unknown"
			}
		}
		_, _ = fmt.Fprintf(output, "  %s:%d %s %q -> %q | %s | %s\n", trial.Mutant.Path,
			trial.Mutant.Line, trial.Mutant.Kind, trial.Mutant.Before, trial.Mutant.After,
			trial.Status, caught)
		if trial.Detail != "" {
			_, _ = fmt.Fprintln(output, "    detail:", trial.Detail)
		}
		if trial.RetainedAt != "" {
			_, _ = fmt.Fprintln(output, "    retained image:", trial.RetainedAt)
		}
	}
	for _, item := range report.Unsupported {
		_, _ = fmt.Fprintln(output, "  unsupported:", item)
	}
	if report.CapReached {
		_, _ = fmt.Fprintln(output, "  mutant cap reached")
	}
	if stored.Mode == "detection-matrix" {
		_, _ = fmt.Fprintln(output, "  unique scope:", report.UniqueScope)
		if strings.Contains(report.UniqueScope, "unknown") {
			_, _ = fmt.Fprintln(output, "  tests catching nothing unique: unknown")
		} else if len(report.NoUnique) == 0 {
			_, _ = fmt.Fprintln(output, "  tests catching nothing unique: none")
		} else {
			_, _ = fmt.Fprintln(output, "  tests catching nothing unique:",
				strings.Join(report.NoUnique, ", "))
		}
		_, _ = fmt.Fprintln(output, "  new-test budget:", report.Budget)
	}
	if stored.Error != "" {
		_, _ = fmt.Fprintln(output, "  experiment incomplete:", stored.Error)
	}
}
