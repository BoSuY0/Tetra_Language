package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

// This must run before notice replay and preflight output in the CLI entry point.
// The main command belongs to integration, so the warning is installed here.
func init() {
	writeMutationScopeWarning(os.Stderr, os.Args[1:])
}

func writeMutationScopeWarning(output io.Writer, args []string) {
	if len(args) == 0 || args[0] != "run" {
		return
	}
	mutateRequested, own := false, false
	for i := 1; i < len(args); i++ {
		switch {
		case args[i] == "--mutate":
			mutateRequested = true
		case args[i] == "--own":
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				own = true
				i++
			}
		case strings.HasPrefix(args[i], "--own="):
			own = strings.TrimPrefix(args[i], "--own=") != "" || own
		}
	}
	if !mutateRequested {
		return
	}
	if own {
		fmt.Fprintln(output, "Mutation is limited to --own paths; "+
			"shared edits in those paths may be mutated.")
		return
	}
	fmt.Fprintln(output, "Warning: --mutate may include other agents' uncommitted changes; "+
		"use --own PATH to restrict paths.")
}

func runMutation(ctx context.Context, req spec, dir string, s *reservedSlot, image slot.Image,
	selected []selector.Test, results []ledger.Result, log *ledger.Writer) (string, bool, error) {
	executor, ok := services.Executor.(*admission.Executor)
	if !ok || executor.Limitation() != "" {
		return "", false, errors.New("mutation requires scope-aware admission and preemption")
	}
	signalCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	preempt, err := executor.RealRequestSignal(signalCtx, req.ID)
	if err != nil {
		return "", false, fmt.Errorf("arm real-request preemption: %w", err)
	}
	changes, err := mutationChanges(ctx, s.path, req.Options.OwnPaths)
	if err != nil {
		return "", false, err
	}
	passed := make(map[string]bool, len(results))
	for _, result := range results {
		passed[result.ID] = result.Status == "passed"
	}
	tests := make([]mutate.Test, 0, len(selected))
	for _, test := range selected {
		tests = append(tests, mutate.Test{Package: test.Package, Name: test.Name})
	}
	work := filepath.Join(req.Root, ".cache/verify/mutations", req.ID)
	if err := os.MkdirAll(work, 0o700); err != nil {
		return "", false, err
	}
	goBinary, err := pinnedGo(ctx)
	if err != nil {
		return "", false, err
	}
	preSeal, err := mutantTrust(req.Root, work, goBinary, req.ID, executor)
	if err != nil {
		return "", false, err
	}
	started := time.Now()
	_ = log.Append(ledger.Event{Time: started, Kind: "mutation_start",
		Detail: "changed lines in the sealed image against its captured HEAD"})
	report, runErr := mutate.Run(ctx, mutate.Options{Source: mutate.Source{Root: s.path, Image: image},
		LiveRoot: req.Root, WorkDir: work, Changes: changes, Tests: tests, Passed: passed,
		Services: services, PreSeal: preSeal, SlotDir: filepath.Join(req.Root, ".cache/v"),
		RetryMetadataHeadroom: func(ctx context.Context, path string) error {
			return requireImageHeadroom(ctx, req.Root, path)
		},
		Env: jobEnvironment(req.Root, s.number), Preempt: preempt,
		RunKey: req.ID, TimeLimit: 30 * time.Second})
	uncertain := false
	for _, trial := range report.Trials {
		uncertain = uncertain || trial.ScopeUncertain
	}
	payload := struct {
		Scope   string          `json:"scope"`
		Changes []mutate.Change `json:"changes"`
		Report  mutate.Report   `json:"report"`
	}{"sealed image changes against its captured HEAD; restricted to owned paths if supplied",
		changes, report}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "mutation.json"), append(raw, '\n'), 0o600)
	}
	if err != nil {
		runErr = errors.Join(runErr, fmt.Errorf("write mutation report: %w", err))
	}
	summary := report.Strength()
	_ = log.Append(ledger.TimedEvent{Time: time.Now(), Kind: "mutation_end", Detail: summary,
		Seconds: time.Since(started).Seconds()})
	return summary, uncertain, runErr
}

// mutantTrust uses the same generators as slot trust, but never reuses stamps.
// The shared Go build cache remains warm; temporary files are private to this run.
func mutantTrust(root, work, goBinary, run string,
	executor verifyexec.Executor) (*trust.Deriver, error) {
	cache := filepath.Join(root, ".cache/verify/trust/gocache")
	tmp := filepath.Join(work, "trust-gotmp")
	for _, path := range []string{cache, tmp} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return nil, err
		}
	}
	return &trust.Deriver{LiveRoot: root, GoBinary: goBinary, GoCache: cache, GoTmp: tmp,
		NoCache: true, Executor: trustDiagnosticExecutor{inner: executor},
		Class: "cold", RunKey: run, Output: os.Stderr}, nil
}

type trustDiagnosticExecutor struct{ inner verifyexec.Executor }

func (e trustDiagnosticExecutor) Run(ctx context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	stdout := &trustDiagnosticWriter{output: job.Stdout}
	stderr := &trustDiagnosticWriter{output: job.Stderr}
	job.Stdout, job.Stderr = stdout, stderr
	out, err := e.inner.Run(ctx, job)
	for _, stream := range []*trustDiagnosticWriter{stdout, stderr} {
		if stream.code != "" {
			return out, errors.Join(err, &mutate.TrustDiagnosticError{Code: stream.code})
		}
	}
	return out, err
}

type trustDiagnosticWriter struct {
	output io.Writer
	tail   string
	code   string
}

func (w *trustDiagnosticWriter) Write(data []byte) (int, error) {
	chunk := w.tail + string(data)
	for _, code := range []string{"RTM1011", "RTM2008"} {
		if w.code == "" && strings.Contains(chunk, code) {
			w.code = code
		}
	}
	const tailSize = len("RTM1011") - 1
	if len(chunk) > tailSize {
		chunk = chunk[len(chunk)-tailSize:]
	}
	w.tail = chunk
	if w.output == nil {
		return len(data), nil
	}
	return w.output.Write(data)
}

var changedHunk = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,([0-9]+))? @@`)

func mutationChanges(ctx context.Context, root string, own []string) ([]mutate.Change, error) {
	for _, path := range own {
		if !filepath.IsLocal(path) || path == "." || filepath.Clean(path) != path {
			return nil, fmt.Errorf("unsafe owned path %q", path)
		}
	}
	tracked, err := mutationGit(ctx, root, "diff", "--name-only", "-z", "--no-ext-diff",
		"--no-textconv", "--no-renames", "HEAD", "--")
	if err != nil {
		return nil, err
	}
	untracked, err := mutationGit(ctx, root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	names := make(map[string]bool)
	untrackedNames := make(map[string]bool)
	for _, raw := range bytes.Split(tracked, []byte{0}) {
		if len(raw) != 0 {
			names[string(raw)] = true
		}
	}
	for _, raw := range bytes.Split(untracked, []byte{0}) {
		if len(raw) != 0 {
			names[string(raw)] = true
			untrackedNames[string(raw)] = true
		}
	}
	var paths []string
	for name := range names {
		if !filepath.IsLocal(name) || filepath.Clean(name) != name {
			return nil, fmt.Errorf("unsafe changed path %q", name)
		}
		include := len(own) == 0
		for _, prefix := range own {
			include = include || name == prefix || strings.HasPrefix(name, prefix+"/")
		}
		if include {
			paths = append(paths, name)
		}
	}
	sort.Strings(paths)
	changes := make([]mutate.Change, 0, len(paths))
	for _, path := range paths {
		change := mutate.Change{Path: path}
		if filepath.Ext(path) == ".go" {
			if untrackedNames[path] {
				info, err := os.Lstat(filepath.Join(root, path))
				if err != nil {
					return nil, err
				}
				if !info.Mode().IsRegular() {
					return nil, fmt.Errorf("untracked Go file is not regular: %s", path)
				}
				raw, err := os.ReadFile(filepath.Join(root, path))
				if err != nil {
					return nil, err
				}
				count := bytes.Count(raw, []byte{'\n'})
				if len(raw) != 0 && raw[len(raw)-1] != '\n' {
					count++
				}
				for line := 1; line <= count; line++ {
					change.Lines = append(change.Lines, line)
				}
			} else {
				diff, err := mutationGit(ctx, root, "diff", "--unified=0", "--no-color",
					"--no-ext-diff", "--no-textconv", "--no-renames", "HEAD", "--", path)
				if err != nil {
					return nil, err
				}
				change.Lines, err = changedLines(diff)
				if err != nil {
					return nil, err
				}
			}
		}
		changes = append(changes, change)
	}
	return changes, nil
}

func changedLines(diff []byte) ([]int, error) {
	var lines []int
	scanner := bufio.NewScanner(bytes.NewReader(diff))
	scanner.Buffer(make([]byte, 4096), 16<<20)
	for scanner.Scan() {
		match := changedHunk.FindStringSubmatch(scanner.Text())
		if match == nil {
			continue
		}
		start, err := strconv.Atoi(match[1])
		if err != nil {
			return nil, err
		}
		count := 1
		if match[2] != "" {
			count, err = strconv.Atoi(match[2])
			if err != nil {
				return nil, err
			}
		}
		for i := 0; i < count; i++ {
			lines = append(lines, start+i)
		}
	}
	return lines, scanner.Err()
}

func mutationGit(ctx context.Context, root string, args ...string) ([]byte, error) {
	args = append([]string{"--no-optional-locks", "--literal-pathspecs", "-c",
		"core.fsmonitor=false", "-c", "core.untrackedCache=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = root
	for _, item := range os.Environ() {
		if !strings.HasPrefix(item, "GIT_") {
			cmd.Env = append(cmd.Env, item)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("inspect sealed changes: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return out, nil
}
