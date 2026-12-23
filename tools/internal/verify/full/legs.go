package full

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify/envpolicy"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/skips"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type unapprovedSkip struct{ id string }

func (s *unapprovedSkip) Error() string { return "unapproved skip: " + s.id }

func validatePlan(inventory tierInventory) error {
	if err := skips.Validate(inventory.ApprovedSkips); err != nil {
		return err
	}
	if inventory.State != "complete" || len(inventory.Unresolved) != 0 || len(inventory.Legs) == 0 {
		return errors.New("the executable inventory is incomplete")
	}
	for name := range inventory.Environment {
		if !envName.MatchString(name) || !envpolicy.EnvironmentAllowed(name) ||
			name == "GOCACHE" || name == "GOTMPDIR" ||
			name == "GOMODCACHE" {
			return fmt.Errorf("invalid inventory environment key %q", name)
		}
	}
	seen := map[string]bool{}
	maps := 0
	shards := 0
	liveLegs := 0
	unboundedGo := false
	for _, leg := range inventory.Legs {
		if leg.ID == "" || seen[leg.ID] {
			return fmt.Errorf("empty or duplicate leg %q", leg.ID)
		}
		seen[leg.ID] = true
		switch leg.Kind {
		case "command", "go", "sharded", "maps", "live":
		default:
			return fmt.Errorf("leg %s has unknown kind %q", leg.ID, leg.Kind)
		}
		if leg.Class != "merge" && leg.Class != "cold" && leg.Class != "separate" {
			return fmt.Errorf("leg %s has unknown class %q", leg.ID, leg.Class)
		}
		if leg.Class == "separate" {
			continue
		}
		if leg.Kind == "maps" {
			if !positiveFinite(leg.CPUSeconds) || !positiveFinite(leg.WallSeconds) ||
				leg.WallSeconds > float64((7*24*time.Hour).Seconds()) {
				return fmt.Errorf("leg %s has no finite CPU budget or wall deadline", leg.ID)
			}
			maps++
			continue
		}
		if leg.Kind == "live" {
			liveLegs++
			if leg.ID != "cold.live-only" || leg.Class != "cold" || len(inventory.LiveOnly) == 0 {
				return fmt.Errorf("leg %s has no live-only inventory", leg.ID)
			}
			leg.LiveOnly = inventory.LiveOnly
		}
		if leg.MemoryMiB < 0 || !positiveFinite(leg.CPUSeconds) || !positiveFinite(leg.WallSeconds) ||
			leg.WallSeconds > float64((7*24*time.Hour).Seconds()) {
			return fmt.Errorf("leg %s has no finite CPU budget or wall deadline", leg.ID)
		}
		// Admission keeps one of the four compiler slots for interactive jobs, so a
		// leg may hold at most three.
		if leg.CompilerWeight < 0 || leg.CompilerWeight > 3 ||
			(leg.CompilerWeight != 0 && leg.ID != "merge.go" && leg.ID != "cold.unsharded") {
			return fmt.Errorf("leg %s has an invalid compiler weight", leg.ID)
		}
		if leg.Kind == "sharded" {
			shards++
			if leg.ShardLimits == nil || len(leg.Patterns) == 0 ||
				!positiveFinite(leg.ShardLimits.WallSeconds) ||
				leg.ShardLimits.WallSeconds > float64((7*24*time.Hour).Seconds()) ||
				!positiveFinite(leg.ShardLimits.DefaultCPUSeconds) {
				return fmt.Errorf("leg %s has no shard plan or package budgets", leg.ID)
			}
			for _, budget := range leg.ShardLimits.PackageCPUSeconds {
				if !positiveFinite(budget) {
					return fmt.Errorf("leg %s has an invalid shard budget", leg.ID)
				}
			}
			// The compiler-slot bound keeps one of the four slots for interactive
			// jobs. More jobs than slots run only when the others are light.
			limits := leg.ShardLimits
			if limits.MaxJobs < 0 || limits.MaxJobs > 16 || limits.CompilerSlots < 0 ||
				limits.CompilerSlots > 3 || limits.LightRSSMiB < 0 ||
				(limits.CompilerSlots == 0 && (limits.MaxJobs > 3 || limits.LightRSSMiB != 0)) ||
				(limits.MaxJobs != 0 && limits.CompilerSlots > limits.MaxJobs) {
				return fmt.Errorf("leg %s has invalid shard parallelism", leg.ID)
			}
			continue
		}
		if leg.Kind == "go" && len(leg.Cases) == 0 {
			unboundedGo = true
		}
		if len(leg.CommandLines) == 0 {
			return fmt.Errorf("leg %s has no command", leg.ID)
		}
		for _, line := range leg.CommandLines {
			if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "not implemented:") {
				return fmt.Errorf("leg %s has an incomplete command", leg.ID)
			}
		}
		command := strings.Join(leg.CommandLines, "\n")
		if _, err := shellTokens(command, tokenValues("/safe", leg)); err != nil {
			return fmt.Errorf("leg %s: %w", leg.ID, err)
		}
		if leg.Validator != "none" && leg.Validator != "empty-output" &&
			leg.Validator != "native-reports" && !strings.HasPrefix(leg.Validator, "file:") &&
			!strings.HasPrefix(leg.Validator, "json:") {
			return fmt.Errorf("leg %s has unknown validator %q", leg.ID, leg.Validator)
		}
		if strings.HasPrefix(leg.Validator, "file:") || strings.HasPrefix(leg.Validator, "json:") {
			_, path, _ := strings.Cut(leg.Validator, ":")
			if _, err := resolveTokens(path, tokenValues("/safe", leg)); err != nil {
				return fmt.Errorf("leg %s validator: %w", leg.ID, err)
			}
		}
	}
	if maps != 1 {
		return errors.New("the full plan must name exactly one map collection leg")
	}
	if len(inventory.LiveOnly) != 0 && liveLegs != 1 {
		return errors.New("the full plan must name exactly one live-only leg")
	}
	if unboundedGo && shards == 0 {
		return errors.New("whole-package Go legs require an independently enumerated shard inventory")
	}
	return nil
}

func tokenValues(scratch string, leg inventoryLeg) map[string]string {
	values := map[string]string{"report-dir": filepath.Join(scratch, "report"),
		"run-dir": scratch, "new-empty-cache": filepath.Join(scratch, "fresh-cache")}
	var names []string
	for _, name := range leg.Cases {
		if !strings.Contains(name, "/") {
			names = append(names, regexp.QuoteMeta(name))
		}
	}
	if len(names) != 0 {
		values["cgo-pattern"] = "^(" + strings.Join(names, "|") + ")$"
	}
	deferred := make(map[string]bool)
	for _, name := range leg.Cases {
		const prefix = "./compiler/tests/memory/"
		if strings.HasPrefix(name, prefix) {
			test, _, _ := strings.Cut(strings.TrimPrefix(name, prefix), "/")
			deferred[test] = true
		}
	}
	names = names[:0]
	for name := range deferred {
		names = append(names, regexp.QuoteMeta(name))
	}
	if len(names) != 0 {
		sort.Strings(names)
		values["deferred-pattern"] = "^(" + strings.Join(names, "|") + ")$"
	}
	names = names[:0]
	for _, entry := range leg.LiveOnly {
		names = append(names, regexp.QuoteMeta(entry.Test))
	}
	if len(names) != 0 {
		sort.Strings(names)
		values["live-pattern"] = "^(" + strings.Join(names, "|") + ")$"
	}
	return values
}

// shellTokens only substitutes unquoted tokens. Quoting each value here keeps
// paths and test names from becoming shell syntax.
func shellTokens(command string, values map[string]string) (string, error) {
	var result strings.Builder
	last := 0
	quote := byte(0)
	escaped := false
	for _, m := range inventoryTokenPattern.FindAllStringSubmatchIndex(command, -1) {
		segment := command[last:m[0]]
		if strings.Contains(segment, "<") {
			return "", errors.New("malformed or unsupported inventory token")
		}
		for i := 0; i < len(segment); i++ {
			c := segment[i]
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' && quote != '\'' {
				escaped = true
				continue
			}
			if (c == '\'' || c == '"') && (quote == 0 || quote == c) {
				if quote == 0 {
					quote = c
				} else {
					quote = 0
				}
			}
		}
		if quote != 0 || escaped {
			return "", errors.New("inventory tokens must occur outside shell quotes")
		}
		name := command[m[2]:m[3]]
		value, ok := values[name]
		if !inventoryTokens[name] || !ok || value == "" || strings.ContainsAny(value, "\x00\n") {
			return "", fmt.Errorf("unresolved inventory token <%s>", name)
		}
		result.WriteString(segment)
		result.WriteString("'" + strings.ReplaceAll(value, "'", "'\\''") + "'")
		last = m[1]
	}
	tail := command[last:]
	if strings.Contains(tail, "<") {
		return "", errors.New("malformed or unsupported inventory token")
	}
	result.WriteString(tail)
	return result.String(), nil
}

func jobEnvironment(values map[string]string, scratch, moduleCache string) []string {
	return jobEnvironmentFrom(os.Environ(), values, scratch, moduleCache)
}

func jobEnvironmentFrom(base []string, values map[string]string,
	scratch, moduleCache string) []string {
	merged := make(map[string]string)
	for _, entry := range base {
		if key, value, ok := strings.Cut(entry, "="); ok {
			if strings.HasPrefix(key, "TETRA_") || !envpolicy.EnvironmentAllowed(key) {
				continue
			}
			merged[key] = value
		}
	}
	for key, value := range values {
		if !envpolicy.EnvironmentAllowed(key) {
			continue
		}
		if value == "unset" {
			delete(merged, key)
		} else {
			merged[key] = value
		}
	}
	merged["GOCACHE"] = filepath.Join(scratch, "gocache")
	merged["GOTMPDIR"] = filepath.Join(scratch, "gotmp")
	merged["GOMODCACHE"] = moduleCache
	merged["GIT_OPTIONAL_LOCKS"] = "0"
	merged["GOTELEMETRY"] = "off"
	keys := make([]string, 0, len(merged))
	for key := range merged {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		result = append(result, key+"="+merged[key])
	}
	return result
}

func toolVersions(ctx context.Context, executor verifyexec.Executor, run, image string,
	env []string,
) (map[string]string, error) {
	var output, stderr bytes.Buffer
	deadline, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	command := "go version; bash --version; git --version; printf 'git-head '; " +
		"git rev-parse --verify HEAD 2>/dev/null || printf 'unknown\\n'"
	result, err := executor.Run(deadline, verifyexec.Job{RunKey: run, Name: "tool versions",
		Class: "cold", Argv: []string{"bash", "-euo", "pipefail", "-c", command},
		Dir: image, Env: env, CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60,
		Stdout: &output, Stderr: &stderr})
	if err != nil || deadline.Err() != nil || result.ExitCode != 0 || result.CPUBudgetExceeded {
		return nil, errors.Join(errors.New("tool version collection failed"), err, deadline.Err())
	}
	lines := strings.Split(output.String(), "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "go version ") ||
		!strings.HasPrefix(lines[1], "GNU bash, version ") {
		return nil, fmt.Errorf("tool version output is incomplete: %q", output.String())
	}
	versions := map[string]string{"go": lines[0], "bash": lines[1], "git-head": "unknown"}
	for _, line := range lines[2:] {
		if strings.HasPrefix(line, "git version ") {
			versions["git"] = line
		}
		if strings.HasPrefix(line, "git-head ") {
			versions["git-head"] = strings.TrimPrefix(line, "git-head ")
		}
	}
	if versions["git"] == "" {
		return nil, errors.New("Git version output is incomplete")
	}
	return versions, nil
}

var commitID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func anchorCommitAge(ctx context.Context, executor verifyexec.Executor, run, image string,
	env []string, oldHead, newHead string,
) (string, error) {
	if !commitID.MatchString(oldHead) || !commitID.MatchString(newHead) {
		return "unknown", nil
	}
	var output, stderr bytes.Buffer
	deadline, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	command := `git merge-base --is-ancestor "$1" "$2" && git rev-list --count "$1..$2"`
	outcome, err := executor.Run(deadline, verifyexec.Job{RunKey: run, Name: "anchor age",
		Class: "cold", Dir: image, Env: env, CompilerWeight: 1, MemoryMiB: 256,
		CPUBudgetSeconds: 60,
		Argv:             []string{"bash", "-euo", "pipefail", "-c", command, "age", oldHead, newHead},
		Stdout:           &output, Stderr: &stderr})
	if err != nil || deadline.Err() != nil {
		return "unknown", errors.Join(err, deadline.Err())
	}
	if outcome.ExitCode != 0 || outcome.CPUBudgetExceeded {
		return "unknown", nil
	}
	count := strings.TrimSpace(output.String())
	if _, err := strconv.ParseUint(count, 10, 64); err != nil {
		return "unknown", nil
	}
	return count, nil
}

func runLeg(ctx context.Context, executor verifyexec.Executor, run, image, scratch, runPath string,
	env []string, leg inventoryLeg, proofs ...legProofs,
) (legResult, []ledger.Result, error) {
	start := time.Now()
	result := legResult{ID: leg.ID, Kind: leg.Kind, Status: "incomplete"}
	plan := legProofs{}
	if len(proofs) != 0 {
		plan = proofs[0]
	}
	defer func() { result.Seconds = time.Since(start).Seconds() }()
	// A leg that runs beside another lane may wait for a compiler slot. That wait
	// extends the deadline; the wall ceiling still bounds the leg's own run time.
	deadline, cancel := context.WithTimeout(ctx,
		time.Duration((leg.WallSeconds+leg.queueSeconds)*float64(time.Second)))
	defer cancel()
	if leg.Kind == "sharded" {
		return runSharded(deadline, executor, run, image, scratch, runPath, env, leg, plan)
	}
	command, err := shellTokens(strings.Join(leg.CommandLines, "\n"), tokenValues(scratch, leg))
	if err != nil {
		return result, nil, err
	}
	if len(leg.LiveOnly) != 0 {
		command, err = splitColdSuite(leg)
		if err != nil {
			return result, nil, err
		}
	}
	if leg.Kind == "go" && len(plan.omitted) != 0 {
		if len(leg.LiveOnly) != 0 {
			command, result.OmittedPackages, err = goProofCommandWithLive(leg, plan)
		} else {
			command, result.OmittedPackages, err = goProofCommand(leg, plan)
		}
		if err != nil {
			return result, nil, err
		}
		if command == "" {
			result.Status, result.Detail = "passed", "every package was proven; none was built or run"
			return result, omittedResults(plan), nil
		}
	}
	log, err := os.CreateTemp(runPath, "leg-*.log")
	if err != nil {
		return result, nil, err
	}
	defer log.Close()
	stderr, err := os.CreateTemp(runPath, "stderr-*.log")
	if err != nil {
		return result, nil, err
	}
	defer stderr.Close()
	result.Stdout, result.Stderr = filepath.Base(log.Name()), filepath.Base(stderr.Name())
	weight := leg.CompilerWeight
	if weight == 0 {
		weight = 1
	}
	jobEnv := env
	memory := leg.MemoryMiB
	if leg.exact != nil {
		memory = max(memory, 2048*weight)
	}
	if leg.ID == "merge.go" || leg.ID == "cold.unsharded" {
		jobEnv = make([]string, 0, len(env)+1)
		for _, entry := range env {
			if !strings.HasPrefix(entry, "GOFLAGS=") {
				jobEnv = append(jobEnv, entry)
			}
		}
		jobEnv = append(jobEnv, fmt.Sprintf("GOFLAGS=-p=%d", weight))
	}
	job := verifyexec.Job{RunKey: run, Name: leg.ID, Class: "cold", Dir: image, Env: jobEnv,
		Argv: []string{"bash", "-euo", "pipefail", "-c", command}, CompilerWeight: weight,
		MemoryMiB: memory, CPUBudgetSeconds: leg.CPUSeconds, Stdout: log, Stderr: stderr}
	outcome, err := executor.Run(deadline, job)
	result.Seconds = time.Since(start).Seconds()
	result.ExitCode = outcome.ExitCode
	result.CPU, result.Queue = outcome.CPUSeconds, outcome.QueueWait.Seconds()
	result.Memory, result.Budget = outcome.MemoryPeakBytes, outcome.CPUBudgetExceeded
	// The record shows what this leg alone was given beyond the common environment.
	result.Environment = append([]string(nil), outcome.Bound...)
	if err != nil || deadline.Err() != nil {
		result.Detail = errors.Join(err, deadline.Err()).Error()
		return result, nil, fmt.Errorf("leg %s incomplete: %w", leg.ID, errors.Join(err, deadline.Err()))
	}
	overrun := ""
	if ran := result.Seconds - result.Queue; leg.queueSeconds > 0 && ran > leg.WallSeconds {
		overrun = fmt.Sprintf("ran %.1f seconds, above its wall ceiling of %.1f", ran, leg.WallSeconds)
	}
	if _, err := log.Seek(0, io.SeekStart); err != nil {
		return result, nil, err
	}
	var tests []ledger.Result
	if leg.Kind == "go" {
		var required []string
		for _, item := range leg.Cases {
			if _, omitted := plan.omitted[topLevelID(item)]; !omitted {
				required = append(required, item)
			}
		}
		tests, err = parseGoLogWithPolicy(log, required, leg.exact != nil,
			skipContext{leg.ApprovedSkips, jobEnv})
		for _, test := range tests {
			for _, live := range leg.LiveOnly {
				id := live.Package + "/" + live.Test
				if test.ID == id || strings.HasPrefix(test.ID, id+"/") {
					err = errors.Join(err, fmt.Errorf("live-only test unexpectedly ran in slot: %s", test.ID))
				}
			}
			for id := range plan.omitted {
				if test.ID == id || strings.HasPrefix(test.ID, id+"/") {
					err = errors.Join(err, fmt.Errorf("omitted test unexpectedly ran: %s", test.ID))
				}
			}
		}
		tests = append(tests, omittedResults(plan)...)
		if _, seekErr := log.Seek(0, io.SeekStart); seekErr != nil {
			return result, tests, seekErr
		}
		if copyErr := appendResults(runPath, log); copyErr != nil {
			return result, tests, copyErr
		}
	}
	if err == nil {
		err = validateArtifact(leg.Validator, scratch, leg, log)
	}
	var skip *unapprovedSkip
	if errors.As(err, &skip) {
		result.Detail = err.Error()
		return result, tests, nil
	}
	if outcome.CPUBudgetExceeded || outcome.ExitCode != 0 || err != nil {
		result.Status = "failed"
		result.Detail = fmt.Sprintf("exit %d, CPU limit exceeded=%t, validation=%v",
			outcome.ExitCode, outcome.CPUBudgetExceeded, err)
		return result, tests, nil
	}
	if overrun != "" {
		result.Detail = overrun
		return result, tests, nil
	}
	result.Status = "passed"
	return result, tests, nil
}

func validateArtifact(validator, scratch string, leg inventoryLeg, log *os.File) error {
	switch {
	case validator == "none":
		return nil
	case validator == "empty-output":
		if _, err := log.Seek(0, io.SeekStart); err != nil {
			return err
		}
		data, err := io.ReadAll(io.LimitReader(log, 1))
		if err != nil || len(data) != 0 {
			return errors.Join(errors.New("validator expected no output"), err)
		}
		return nil
	case strings.HasPrefix(validator, "file:"), strings.HasPrefix(validator, "json:"):
		kind, template, _ := strings.Cut(validator, ":")
		path, err := resolveTokens(template, tokenValues(scratch, leg))
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return errors.Join(errors.New("required artifact is missing or empty"), err)
		}
		if kind == "json" {
			return validJSONFile(path)
		}
		return nil
	case validator == "native-reports":
		for _, target := range []string{"x86", "x64", "x32"} {
			for _, suite := range []string{"abi", "atomic", "fuzz"} {
				path := filepath.Join(scratch, "report", target+"-"+suite+".json")
				if err := validJSONFile(path); err != nil {
					return fmt.Errorf("native report %s: %w", path, err)
				}
			}
		}
		return nil
	default:
		return errors.New("unknown artifact validator")
	}
}

func validJSONFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !json.Valid(data) {
		return errors.New("artifact is not complete JSON")
	}
	return nil
}

// resultsMu serializes writers of results.jsonl: two lanes of legs run at once.
var resultsMu sync.Mutex

func appendResults(runPath string, source io.Reader) error {
	resultsMu.Lock()
	defer resultsMu.Unlock()
	file, err := os.OpenFile(filepath.Join(runPath, "results.jsonl"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, source)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func canonicalTest(pkg, name string) (string, error) {
	if pkg == "tetra_language" && name != "" && !strings.ContainsAny(name, "\x00\n") {
		return "./" + name, nil
	}
	if strings.HasPrefix(pkg, "tetra_language/") {
		pkg = "./" + strings.TrimPrefix(pkg, "tetra_language/")
	}
	if !strings.HasPrefix(pkg, "./") || pkg == "./" || name == "" ||
		strings.ContainsAny(pkg+name, "\x00\n") {
		return "", fmt.Errorf("noncanonical test %s/%s", pkg, name)
	}
	return pkg + "/" + name, nil
}

type goEvent struct {
	Action  string  `json:"Action"`
	Package string  `json:"Package"`
	Test    string  `json:"Test"`
	Output  string  `json:"Output"`
	Elapsed float64 `json:"Elapsed"`
}

type skipContext struct {
	entries []skips.Entry
	env     []string
}

func approvedSkipDetail(entries []skips.Entry, pkg, test, message string, env []string) string {
	return skips.Approve(entries, pkg, test, message, env, skips.CurrentHost())
}

func parseGoLog(source io.Reader, required []string,
	contexts ...skipContext,
) ([]ledger.Result, error) {
	return parseGoLogWithPolicy(source, required, false, contexts...)
}

func parseGoLogWithPolicy(source io.Reader, required []string, exact bool,
	contexts ...skipContext,
) ([]ledger.Result, error) {
	type testState struct {
		result   ledger.Result
		explicit string
		pkg      string
		name     string
		message  string
	}
	tests := map[string]*testState{}
	packages := map[string]string{}
	testedPackages := map[string]bool{}
	startedPackages := map[string]bool{}
	noTestFiles := map[string]bool{}
	scanner := bufio.NewScanner(source)
	scanner.Buffer(make([]byte, 4096), 16<<20)
	for scanner.Scan() {
		var event goEvent
		if err := strictjson.DecodeExtensible(scanner.Bytes(), &event,
			strictjson.UnlimitedLimits()); err != nil {
			return nil, fmt.Errorf("invalid Go test event: %w", err)
		}
		if event.Test == "" {
			if event.Package != "" && event.Action == "start" {
				startedPackages[event.Package] = true
			}
			if event.Package != "" && event.Action == "output" &&
				strings.Contains(event.Output, "[no test files]") {
				noTestFiles[event.Package] = true
			}
			if event.Package != "" && (event.Action == "pass" || event.Action == "fail" ||
				event.Action == "skip") {
				if exact && packages[event.Package] != "" {
					return nil, fmt.Errorf("duplicate package terminal result for %s", event.Package)
				}
				if old := packages[event.Package]; old == "fail" || event.Action == "fail" {
					packages[event.Package] = "fail"
				} else {
					packages[event.Package] = event.Action
				}
			}
			continue
		}
		id, err := canonicalTest(event.Package, event.Test)
		if err != nil {
			return nil, err
		}
		testedPackages[event.Package] = true
		state := tests[id]
		if state == nil {
			state = &testState{result: ledger.Result{ID: id}, pkg: event.Package, name: event.Test}
			tests[id] = state
		}
		if event.Action == "output" {
			// The ledger validates the stored receipt with the same extraction.
			if message := ledger.SkipMessage(event.Output); message != "" {
				state.message = message
			}
			for _, action := range []string{"pass", "fail", "skip"} {
				marker := "--- " + strings.ToUpper(action) + ": " + event.Test + " ("
				if strings.HasPrefix(strings.TrimSpace(event.Output), marker) {
					state.explicit = action
				}
			}
		}
		if event.Action == "pass" || event.Action == "fail" || event.Action == "skip" {
			status := map[string]string{"pass": "passed", "fail": "failed", "skip": "skipped"}[event.Action]
			if exact && state.result.Status != "" {
				return nil, fmt.Errorf("duplicate exact terminal result for %s", id)
			}
			if state.result.Status != "" && state.result.Status != status {
				return nil, fmt.Errorf("conflicting terminal results for %s", id)
			}
			state.result.Status, state.result.Seconds = status, event.Elapsed
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(tests) == 0 || len(packages) == 0 {
		return nil, errors.New("Go test did not produce test and package terminal results")
	}
	ids := make([]string, 0, len(tests))
	for id := range tests {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var results []ledger.Result
	var failure error
	for _, id := range ids {
		state := tests[id]
		if state.result.Status == "skipped" {
			if len(contexts) != 0 && state.explicit == "skip" {
				pkg := "./" + strings.TrimPrefix(state.pkg, "tetra_language/")
				state.result.Detail = approvedSkipDetail(contexts[0].entries, pkg, state.name,
					state.message, contexts[0].env)
			}
			if state.result.Detail == "" {
				failure = errors.Join(failure, &unapprovedSkip{id: id})
			} else {
				state.result.Status = "approved-skip"
			}
		} else if state.result.Status != "passed" || state.explicit != "pass" {
			failure = errors.Join(failure, fmt.Errorf("test %s has no explicit fresh pass", id))
		}
		results = append(results, state.result)
	}
	for pkg, status := range packages {
		if status == "fail" {
			failure = errors.Join(failure, fmt.Errorf("package %s failed", pkg))
		}
	}
	for pkg := range testedPackages {
		if packages[pkg] != "pass" {
			failure = errors.Join(failure, fmt.Errorf("package %s has no terminal pass", pkg))
		}
	}
	for pkg := range startedPackages {
		if packages[pkg] != "pass" && !(packages[pkg] == "skip" && noTestFiles[pkg]) {
			failure = errors.Join(failure, fmt.Errorf("package %s did not finish", pkg))
		}
	}
	for _, expected := range required {
		found := false
		for id, state := range tests {
			if (id == expected || (!strings.Contains(expected, "/") &&
				strings.HasSuffix(id, "/"+expected))) &&
				((state.result.Status == "passed" && state.explicit == "pass") ||
					!exact && state.result.Status == "approved-skip") {
				found = true
			}
		}
		if !found {
			failure = errors.Join(failure, fmt.Errorf("required test %s did not pass", expected))
		}
	}
	return results, failure
}

type boundedExecutor struct {
	executor      verifyexec.Executor
	budget        float64
	mu            sync.Mutex
	err           error
	commandFailed bool
	shardCPU      float64
	shardPeak     int64
}

func (e *boundedExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if job.CPUBudgetSeconds == 0 {
		job.CPUBudgetSeconds = e.budget
	}
	outcome, err := e.executor.Run(ctx, job)
	e.mu.Lock()
	e.err = errors.Join(e.err, err)
	e.commandFailed = e.commandFailed || outcome.ExitCode != 0 || outcome.CPUBudgetExceeded
	if strings.HasPrefix(job.Name, "shard ") {
		e.shardCPU += outcome.CPUSeconds
		e.shardPeak = max(e.shardPeak, outcome.MemoryPeakBytes)
	}
	e.mu.Unlock()
	return outcome, err
}

func runSharded(ctx context.Context, executor verifyexec.Executor,
	run, image, scratch, runPath string, env []string, leg inventoryLeg, plan legProofs,
) (result legResult, tests []ledger.Result, runFailure error) {
	started := time.Now()
	result = legResult{ID: leg.ID, Kind: leg.Kind, Status: "incomplete"}
	if capture := leg.memoryEvidence; capture != nil {
		defer func() {
			capture.Finish()
			result.MemoryEvidence = capture.Receipt
			if capture.Err != nil {
				result.MemoryEvidenceError = capture.Err.Error()
			} else if capture.Receipt == nil {
				result.MemoryEvidenceError = "Memory shard capture did not start"
			}
		}()
	}
	omit := map[string][]string{}
	for _, entry := range leg.LiveOnly {
		pkg := "tetra_language/" + strings.TrimPrefix(entry.Package, "./")
		omit[pkg] = append(omit[pkg], entry.Test)
	}
	for _, pkg := range plan.packages {
		all := len(pkg.Tests) > 0
		for _, name := range pkg.Tests {
			id, _ := canonicalTest(pkg.ImportPath, name)
			if _, ok := plan.omitted[id]; ok {
				omit[pkg.ImportPath] = append(omit[pkg.ImportPath], name)
			} else {
				all = false
			}
		}
		if all {
			result.OmittedPackages = append(result.OmittedPackages, pkg.ImportPath)
		}
	}
	out := filepath.Join(scratch, "shards-"+strings.ReplaceAll(leg.ID, "/", "_"))
	bounded := &boundedExecutor{executor: executor, budget: leg.CPUSeconds}
	approve := func(pkg, test, message string, actualEnv []string) string {
		pkg = "./" + strings.TrimPrefix(pkg, "tetra_language/")
		return approvedSkipDetail(leg.ApprovedSkips, pkg, test, message, actualEnv)
	}
	jobs := leg.ShardLimits.MaxJobs
	if jobs == 0 {
		jobs = 3
	}
	options := goshard.Options{Root: image, Out: out, Patterns: leg.Patterns,
		Config: leg.ShardConfig, Durations: leg.Durations, Context: ctx, Env: env,
		Executor: bounded, Omit: omit,
		Class: "cold", RunKey: run, Stream: io.Discard, MaxHeavy: jobs,
		MemoryEvidence: leg.memoryEvidence,
		MaxSlots:       leg.ShardLimits.CompilerSlots, LightRSSMiB: leg.ShardLimits.LightRSSMiB,
		Timeout:                 time.Duration(leg.ShardLimits.WallSeconds * float64(time.Second)),
		PackageCPUBudgets:       leg.ShardLimits.PackageCPUSeconds,
		DefaultCPUBudgetSeconds: leg.ShardLimits.DefaultCPUSeconds, RequireCPUBudget: true,
		TotalCPUBudgetSeconds: leg.CPUSeconds, ApproveSkip: approve}
	var runErr error
	var liveIDs []string
	if leg.exact != nil {
		options.Omit = nil
		options.MaxHeavy, options.MaxSlots, options.LightRSSMiB = 3, 3, 0
		options.ExactMemorySlots, options.PipelineExact = leg.exact.Slots, true
		options.SealedPlacement, options.BeforeSealedQuiet = leg.exact.Placement, leg.exact.quiet.start
		for _, entry := range leg.LiveOnly {
			liveIDs = append(liveIDs, entry.Package+"/"+entry.Test)
		}
		runErr = goshard.RunSealedExact(options, slices.Clone(liveIDs))
		if runErr == nil {
			runErr = leg.exact.quiet.complete()
		}
	} else {
		if source, ok := executor.(interface {
			shardMemory() (uint64, float64, error)
		}); ok {
			options.SetMemoryProbe(source.shardMemory)
		}
		runErr = goshard.Run(options)
	}
	result.Seconds = time.Since(started).Seconds()
	result.CPU, result.Memory = bounded.shardCPU, bounded.shardPeak
	if ctx.Err() != nil {
		return result, nil, ctx.Err()
	}
	if bounded.err != nil {
		return result, nil, fmt.Errorf("shard executor failed: %w", bounded.err)
	}
	data, err := os.ReadFile(filepath.Join(out, "results.json"))
	if err != nil {
		return result, nil, errors.Join(runErr, err)
	}
	var report struct {
		Schema   string              `json:"schema"`
		Outcome  string              `json:"outcome"`
		Shards   []shardTiming       `json:"shards"`
		External []exactExternalTest `json:"external_tests"`
		Packages []struct {
			ImportPath string `json:"import_path"`
			Outcome    string `json:"outcome"`
			Tests      []struct {
				Name    string  `json:"name"`
				Outcome string  `json:"outcome"`
				Seconds float64 `json:"seconds"`
				Detail  string  `json:"detail"`
				Samples uint64  `json:"exact_memory_samples"`
			} `json:"tests"`
		} `json:"packages"`
	}
	if err := strictjson.DecodeExtensible(data, &report, strictjson.UnlimitedLimits()); err != nil ||
		report.Schema != "tetra.test.go-shard.results.v1" {
		return result, nil, errors.Join(errors.New("invalid shard results"), err, runErr)
	}
	result.Shards = report.Shards
	var results []ledger.Result
	var events bytes.Buffer
	allPassed := true
	var skips []string
	packages, terminal := map[string]bool{}, map[string]exactTerminal{}
	for _, pkg := range report.Packages {
		if leg.exact != nil && (pkg.ImportPath == "" || packages[pkg.ImportPath]) {
			return result, nil, fmt.Errorf("duplicate or invalid exact package result: %q", pkg.ImportPath)
		}
		packages[pkg.ImportPath] = true
		if pkg.Outcome != "pass" && pkg.Outcome != "skip" {
			allPassed = false
		}
		for _, test := range pkg.Tests {
			id, err := canonicalTest(pkg.ImportPath, test.Name)
			if err != nil {
				return result, nil, err
			}
			if leg.exact != nil {
				if _, seen := terminal[id]; seen {
					return result, nil, fmt.Errorf("duplicate exact terminal result: %s", id)
				}
				terminal[id] = exactTerminal{test.Outcome, test.Samples}
			}
			status := "failed"
			if test.Outcome == "pass" {
				status = "passed"
			} else if test.Outcome == "skip" {
				if test.Detail == "" {
					status = "skipped"
					skips = append(skips, id)
					allPassed = false
				} else {
					status = "approved-skip"
				}
			} else {
				allPassed = false
			}
			results = append(results, ledger.Result{ID: id, Status: status,
				Seconds: test.Seconds, Detail: test.Detail})
			if leg.exact == nil {
				if err := json.NewEncoder(&events).Encode(goEvent{Action: test.Outcome,
					Package: pkg.ImportPath, Test: test.Name}); err != nil {
					return result, nil, err
				}
			}
		}
	}
	// A named case must itself end as a pass: the pass of its package is not
	// enough, because a renamed or removed case would otherwise go unnoticed.
	ended := make(map[string]string, len(results))
	for _, test := range results {
		ended[test.ID] = test.Status
	}
	var missing []string
	for _, item := range leg.Cases {
		if _, omitted := plan.omitted[topLevelID(item)]; omitted {
			continue
		}
		if status := ended[item]; status != "passed" && status != "approved-skip" {
			missing = append(missing, item)
		}
	}
	results = append(results, omittedResults(plan)...)
	if leg.exact == nil {
		if err := appendResults(runPath, &events); err != nil {
			return result, nil, err
		}
	}
	if math.IsNaN(result.CPU) || math.IsInf(result.CPU, 0) || result.CPU < 0 {
		result.Detail = "invalid aggregate shard CPU accounting"
		return result, results, nil
	}
	if result.CPU >= leg.CPUSeconds {
		result.Detail = fmt.Sprintf("aggregate shard CPU %.3f seconds reached ceiling %.3f",
			result.CPU, leg.CPUSeconds)
		return result, results, nil
	}
	if len(skips) != 0 {
		sort.Strings(skips)
		result.Detail = "unapproved skips: " + strings.Join(skips, ", ")
		return result, results, nil
	}
	if runErr != nil && allPassed && !bounded.commandFailed {
		return result, results, fmt.Errorf("shard plan did not complete: %w", runErr)
	}
	if runErr != nil || report.Outcome != "pass" || len(results) == 0 || !allPassed {
		result.Status, result.ExitCode = "failed", 1
		result.Detail = fmt.Sprintf("sharded run: %v; outcome %s", runErr, report.Outcome)
		return result, results, nil
	}
	if len(missing) != 0 {
		sort.Strings(missing)
		result.Status, result.ExitCode = "failed", 1
		result.Detail = "required cases did not pass: " + strings.Join(missing, ", ")
		return result, results, nil
	}
	if leg.exact != nil {
		if !sameExternalTests(report.External, liveIDs) {
			return result, results, errors.New("external tests differ from the live-only inventory")
		}
		if err := checkExactRoster(out, packages, terminal, omit); err != nil {
			return result, results, err
		}
		if err := leg.exact.profile.reconcile(terminal); err != nil {
			return result, results, err
		}
		soakScopes := 0
		for _, shard := range report.Shards {
			if len(shard.CPUs) == 0 || shard.Light {
				return result, results, errors.New("exact shard lacks an exclusive-resource plan")
			}
			if shard.Swap != nil {
				if shard.Package != "tetra_language/compiler/tests/memory" ||
					shard.Swap.InPages != 0 || shard.Swap.OutPages != 0 ||
					len(shard.CPUs) != leg.exact.Slots {
					return result, results, errors.New("invalid exact memory scope evidence")
				}
				soakScopes++
			}
		}
		if soakScopes == 0 {
			return result, results, errors.New("missing exact memory scope evidence")
		}
		if err := appendExactShardLogs(out, runPath, len(report.Shards)); err != nil {
			return result, results, err
		}
		result.ExpectedMeterJobs = append(result.ExpectedMeterJobs, "go list")
		for _, pkg := range report.Packages {
			result.ExpectedMeterJobs = append(result.ExpectedMeterJobs, "build "+pkg.ImportPath)
			if len(pkg.Tests) != 0 {
				result.ExpectedMeterJobs = append(result.ExpectedMeterJobs, "list "+pkg.ImportPath)
			}
		}
		for _, shard := range report.Shards {
			result.ExpectedMeterJobs = append(result.ExpectedMeterJobs,
				fmt.Sprintf("shard %s:%d", shard.Package, shard.Index))
		}
		slices.Sort(result.ExpectedMeterJobs)
	}
	result.Status = "passed"
	return result, results, nil
}
