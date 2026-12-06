package goshard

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
	"slices"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

// Benchmarks are listed by -test.list but do not run during ordinary go test.
var listedName = regexp.MustCompile(`^(Test|Fuzz|Example)[^[:space:]]*$`)
var skipMessage = regexp.MustCompile(`^\s*[^\n]*\.go:[0-9]+: (.*)\s*$`)

var vetAnalyzers = []string{
	"-atomic", "-bool", "-buildtags", "-directive", "-errorsas", "-ifaceassert",
	"-nilfunc", "-printf", "-slog", "-stringintconv", "-tests",
}

// lookupEnv returns the last value of key in env.
func lookupEnv(env []string, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(env[i], key+"="); ok {
			return value, true
		}
	}
	return "", false
}

func envWith(env []string, changes map[string]string) []string {
	result := make([]string, 0, len(env)+len(changes))
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if _, replaced := changes[name]; !replaced {
			result = append(result, entry)
		}
	}
	keys := make([]string, 0, len(changes))
	for key := range changes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		result = append(result, key+"="+changes[key])
	}
	return result
}

func jobEnv(opts Options) []string {
	if opts.Env != nil {
		return opts.Env
	}
	return os.Environ()
}

// executeWeighted runs one job that holds weight compiler slots; zero holds none.
func executeWeighted(ctx context.Context, opts Options, lane *SealedLane, weight int,
	name, dir string, argv, env []string, memory int, budget float64, stdout, stderr io.Writer,
) (verifyexec.Outcome, error) {
	return executeSubmitted(ctx, opts, lane, verifyexec.Job{
		RunKey: opts.RunKey, Name: name, Argv: argv, Dir: dir, Env: env,
		CompilerWeight: weight, MemoryMiB: memory, CPUBudgetSeconds: budget,
		Stdout: stdout, Stderr: stderr, NoSwap: opts.noSwap,
	}, nil)
}

func executeSubmitted(ctx context.Context, opts Options, lane *SealedLane, job verifyexec.Job,
	launch *exactMemoryLaunch,
) (verifyexec.Outcome, error) {
	executor := opts.Executor
	if (opts.SealedPlacement == nil) != (lane == nil) || lane != nil && executor == nil {
		return verifyexec.Outcome{}, fmt.Errorf("%w: missing executor or lane for %s",
			errSealedPlacement, job.Name)
	}
	if executor == nil {
		executor = verifyexec.Direct{}
	}
	job.Class = opts.Class
	if job.Class == "" {
		job.Class = "interactive"
	}
	if lane != nil {
		job.ExactLane = lane.ID
	}
	outcome, err := executor.Run(ctx, job)
	if launch != nil {
		launch.Invocation = exactInvocation(job, outcome, err)
	} else if capture := opts.exactCapture; capture != nil {
		switch job.Name {
		case "go list", "build " + tetraMemoryPackage, "list " + tetraMemoryPackage:
			capture.Preparation = append(capture.Preparation, exactInvocation(job, outcome, err))
		}
	}
	if lane != nil {
		if err == nil {
			phase := "work"
			if slices.ContainsFunc(opts.SealedPlacement.Quiet, func(q SealedLane) bool {
				return q.ID == lane.ID
			}) {
				phase = "quiet"
			}
			err = checkPlacedReceipt(lane, job, phase, outcome)
		}
		if err != nil {
			return outcome, fmt.Errorf("%w: %s: %w", errSealedPlacement, job.Name, err)
		}
	}
	if err == nil && outcome.CPUBudgetExceeded {
		err = fmt.Errorf("CPU budget exceeded after %.3f seconds", outcome.CPUSeconds)
		if lane != nil {
			return outcome, fmt.Errorf("%w: %s: %w", errSealedPlacement, job.Name, err)
		}
	}
	if err == nil && outcome.ExitCode != 0 {
		err = fmt.Errorf("exit status %d", outcome.ExitCode)
	}
	return outcome, err
}

func listPackages(ctx context.Context, root string, patterns []string,
	opts Options) ([]goPackage, error) {
	args := append([]string{"list", "-json"}, patterns...)
	var stdout, stderr bytes.Buffer
	var lane *SealedLane
	if opts.SealedPlacement != nil {
		lane = &opts.SealedPlacement.Setup
	}
	_, err := executeWeighted(ctx, opts, lane, 1, "go list", root, append([]string{"go"}, args...),
		jobEnv(opts), 1024, 0, &stdout, &stderr)
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	frames, err := goListFrames(stdout.Bytes())
	if err != nil {
		return nil, fmt.Errorf("parse go list: %w", err)
	}
	var packages []goPackage
	for _, frame := range frames {
		var pkg goPackage
		if err := strictjson.DecodeExtensible(frame, &pkg,
			strictjson.UnlimitedLimits()); err != nil {
			return nil, fmt.Errorf("parse go list: %w", err)
		}
		packages = append(packages, pkg)
	}
	if len(packages) == 0 {
		return nil, fmt.Errorf("go list found no packages")
	}
	sort.Slice(packages, func(i, j int) bool {
		return packages[i].ImportPath < packages[j].ImportPath
	})
	markRuntimeTrustUsers(packages)
	return packages, nil
}

const runtimeObjectTrustPkg = "tetra_language/compiler/internal/runtimeobjecttrust"

// markRuntimeTrustUsers flags packages whose production or test build can reach
// runtimeobjecttrust, which validates exact debug.BuildInfo settings (no -ldflags).
func markRuntimeTrustUsers(packages []goPackage) {
	known := make(map[string]bool, len(packages))
	usesTrust := make(map[string]bool, len(packages))
	for _, pkg := range packages {
		known[pkg.ImportPath] = true
		if pkg.ImportPath == runtimeObjectTrustPkg ||
			slices.Contains(pkg.Deps, runtimeObjectTrustPkg) {
			usesTrust[pkg.ImportPath] = true
		}
	}
	for i := range packages {
		pkg := &packages[i]
		if usesTrust[pkg.ImportPath] {
			pkg.UsesRuntimeTrust = true
			continue
		}
		for _, imp := range append(slices.Clone(pkg.TestImports), pkg.XTestImports...) {
			if imp == runtimeObjectTrustPkg || usesTrust[imp] ||
				(strings.HasPrefix(imp, "tetra_language/") && !known[imp]) {
				pkg.UsesRuntimeTrust = true
				break
			}
		}
	}
}

func canStripTestSymbols(opts Options, pkg goPackage) bool {
	if opts.PerTestCover || opts.ExactMemorySlots > 0 || opts.exactCapture != nil {
		return false
	}
	if pkg.UsesRuntimeTrust || pkg.ImportPath == runtimeObjectTrustPkg {
		return false
	}
	if slices.Contains(pkg.Deps, runtimeObjectTrustPkg) {
		return false
	}
	return true
}

// go list -json emits a stream of pretty-printed objects, not a JSON array.
// Framing only finds object boundaries; strictjson validates each object.
func goListFrames(data []byte) ([][]byte, error) {
	var frames [][]byte
	for index := 0; index < len(data); {
		switch data[index] {
		case ' ', '\t', '\r', '\n':
			index++
			continue
		case '{':
		default:
			return nil, fmt.Errorf("expected a package object at byte %d", index)
		}
		start, depth := index, 0
		quoted, escaped := false, false
		for ; index < len(data); index++ {
			current := data[index]
			if quoted {
				if escaped {
					escaped = false
				} else if current == '\\' {
					escaped = true
				} else if current == '"' {
					quoted = false
				}
				continue
			}
			switch current {
			case '"':
				quoted = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					index++
					frames = append(frames, data[start:index])
					goto nextObject
				}
			}
		}
		return nil, fmt.Errorf("unfinished package object at byte %d", start)
	nextObject:
	}
	return frames, nil
}

// vetAll vets every pattern in one job that holds slots compiler slots. It also
// compiles the packages, so the per-package builds that follow only link. A
// failure is not attributed here: the caller then vets package by package.
func vetAll(ctx context.Context, root, out string, opts Options, patterns []string,
	slots int, mask []int, lane *SealedLane,
) error {
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	log, err := os.Create(filepath.Join(out, "build", "vet-all.log"))
	if err != nil {
		return err
	}
	defer log.Close()
	args := append([]string{"go", "vet", fmt.Sprintf("-p=%d", slots)}, vetAnalyzers...)
	argv := maskedCommand(mask, append(args, patterns...))
	_, err = executeWeighted(ctx, opts, lane, slots, "vet all", root, argv,
		jobEnv(opts), 2048*slots, 0, log, log)
	return err
}

func prepareAll(ctx context.Context, root, out, binaryDir string, opts Options, jobs []shard,
	budget uint64, memory func() (memoryState, error),
) ([]jobResult, error) {
	// Vet the selected packages together so shared dependencies are loaded once.
	// On failure, vet each package again to retain package-specific diagnostics.
	vetted, buildSlots := false, 0
	// With only one exact-memory package, compile and vet in the same Go invocation.
	if opts.ExactMemorySlots > 0 && len(jobs) == 1 {
		buildSlots = min(opts.MaxHeavy, 3, max(1, int(budget/(2048<<20))))
		if opts.MaxSlots > 0 {
			buildSlots = min(buildSlots, opts.MaxSlots)
		}
		jobs[0].RSSMiB = max(jobs[0].RSSMiB, 2048*buildSlots)
	}
	if buildSlots == 0 && (len(jobs) > 1 || opts.MaxSlots > 0 && len(jobs) > 0) {
		slots := opts.MaxSlots
		if slots == 0 {
			slots = opts.MaxHeavy
			if opts.Class == "merge" || opts.Class == "cold" {
				slots = min(slots, 3)
			}
		}
		slots = min(slots, int(budget/(2048<<20)))
		if slots > 0 {
			var packages []string
			for _, job := range jobs {
				packages = append(packages, job.Package.ImportPath)
			}
			vetted = vetAll(ctx, root, out, opts, packages, slots, nil, nil) == nil
		}
	}
	// After the shared vet, a preparation job is one Go build of a test binary.
	// It starts no Tetra compiler, so with a light limit it holds no slot.
	for i := range jobs {
		jobs[i].Light = vetted && opts.LightRSSMiB > 0
	}
	return scheduleSlots(ctx, jobs, opts.MaxHeavy, opts.MaxSlots, budget, memory,
		func(ctx context.Context, job shard) jobResult {
			return prepare(ctx, root, out, binaryDir, opts, job, vetted, buildSlots)
		}, 0)
}

func prepare(ctx context.Context, root, out, binaryDir string, opts Options,
	job shard, vetted bool, buildSlots int,
) (result jobResult) {
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	started := time.Now()
	result = jobResult{Job: job}
	defer func() { result.Seconds = time.Since(started).Seconds() }()
	logPath := filepath.Join(out, "build", slug(job.Package.ImportPath)+".log")
	log, err := os.Create(logPath)
	if err != nil {
		result.Err = err
		return result
	}
	defer log.Close()
	binary := filepath.Join(binaryDir, slug(job.Package.ImportPath)+".test")
	weight := slotNeed(job)
	listWeight := weight
	var mask []int
	if opts.PipelineExact {
		mask = job.Mask
		listWeight = min(listWeight, 1)
	} else if opts.Development {
		mask = job.Mask
	}
	vetFlag, parallel := "-vet=off", 1
	if buildSlots > 0 {
		weight, parallel = buildSlots, buildSlots
		analyzers := make([]string, 0, len(vetAnalyzers))
		for _, analyzer := range vetAnalyzers {
			analyzers = append(analyzers, strings.TrimPrefix(analyzer, "-"))
		}
		vetFlag = "-vet=" + strings.Join(analyzers, ",")
	}
	args := []string{"test", "-c", vetFlag, fmt.Sprintf("-p=%d", parallel), "-o", binary}
	if canStripTestSymbols(opts, job.Package) {
		args = append(args, "-ldflags=-s -w")
	}
	if opts.PerTestCover {
		cover := "./..."
		if strings.HasPrefix(job.Package.ImportPath, "tetra_language/") {
			cover = "tetra_language/compiler/...,tetra_language/cli/...,tetra_language/tools/..."
		}
		args = append(args, "-cover", "-coverpkg="+cover)
	}
	args = append(args, job.Package.ImportPath)
	_, buildErr := executeWeighted(ctx, opts, job.lane, weight, "build "+job.Package.ImportPath, root,
		maskedCommand(mask, append([]string{"go"}, args...)), jobEnv(opts), job.RSSMiB, 0, log, log)
	var vetErr error
	if !vetted && buildSlots == 0 && !errors.Is(buildErr, errSealedPlacement) {
		vetArgs := append([]string{"vet", "-p=1"}, vetAnalyzers...)
		vetArgs = append(vetArgs, job.Package.ImportPath)
		argv := maskedCommand(mask, append([]string{"go"}, vetArgs...))
		_, vetErr = executeWeighted(ctx, opts, job.lane, slotNeed(job),
			"vet "+job.Package.ImportPath, root, argv, jobEnv(opts), job.RSSMiB, 0, log, log)
	}
	if buildErr != nil || vetErr != nil {
		if errors.Is(buildErr, errSealedPlacement) || errors.Is(vetErr, errSealedPlacement) {
			result.Err = errors.Join(buildErr, vetErr)
		} else {
			result.Err = fmt.Errorf("build=%v vet=%v (see %s)", buildErr, vetErr, logPath)
		}
		return result
	}
	if len(job.Package.TestGoFiles)+len(job.Package.XTestGoFiles) == 0 {
		return result
	}
	changes := map[string]string{"TETRA_MEMORY_SOAK_SLOTS": "1"}
	for key, value := range job.Env {
		changes[key] = value
	}
	if _, set := lookupEnv(jobEnv(opts), readyMemoryEnv); set || changes[readyMemoryEnv] != "" {
		changes[readyMemoryEnv] = ""
	}
	var output bytes.Buffer
	listArgs := maskedCommand(mask, []string{binary, "-test.list=."})
	_, listErr := executeWeighted(ctx, opts, job.lane, listWeight, "list "+job.Package.ImportPath,
		job.Package.Dir, listArgs, envWith(jobEnv(opts), changes),
		job.RSSMiB, 0, &output, &output)
	if listErr != nil {
		_, _ = log.Write(output.Bytes())
		result.Err = fmt.Errorf("test list: %w (see %s)", listErr, logPath)
		return result
	}
	scanner := bufio.NewScanner(&output)
	for scanner.Scan() {
		name := strings.TrimSpace(scanner.Text())
		if listedName.MatchString(name) {
			result.Listed = append(result.Listed, name)
		}
	}
	if err := scanner.Err(); err != nil {
		result.Err = err
	}
	result.Job.Binary = binary
	return result
}

func maskedCommand(mask []int, argv []string) []string {
	if len(mask) == 0 {
		return argv
	}
	return append([]string{"taskset", "-c", maskKey(mask)}, argv...)
}

type testEvent struct {
	Action  string  `json:"Action"`
	Test    string  `json:"Test"`
	Elapsed float64 `json:"Elapsed"`
	Output  string  `json:"Output"`
}

func shardTestParallel(opts Options, job shard) int {
	if job.Quiet && len(job.Names) > 1 {
		return 1
	}
	if job.Light {
		return 0
	}
	if job.Quiet || job.Soak {
		return min(opts.TestParallel, max(1, len(job.Mask)))
	}
	return opts.TestParallel
}

func runShard(ctx context.Context, out string, opts Options, job shard) jobResult {
	started := time.Now()
	result := jobResult{Job: job}
	streamPath := filepath.Join(out, "shards", fmt.Sprintf("%s-%d.jsonl",
		slug(job.Package.ImportPath), job.Index))
	defaultStreamPath := streamPath
	capture := opts.MemoryEvidence
	if job.Package.ImportPath != tetraMemoryPackage {
		capture = nil
	}
	openFlags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	mode := os.FileMode(0o666)
	if capture != nil {
		streamPath = filepath.Join(capture.Directory, fmt.Sprintf("shard-%d.jsonl", job.Index))
		openFlags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
		mode = 0o600
	}
	stream, err := os.OpenFile(streamPath, openFlags, mode)
	if err != nil && capture != nil {
		capture, streamPath = nil, defaultStreamPath
		stream, err = os.Create(streamPath)
	}
	if err != nil {
		result.Err = err
		return result
	}
	args := []string{"tool", "test2json", "-t", "-p", job.Package.ImportPath}
	if len(job.Mask) > 0 {
		if _, err := exec.LookPath("taskset"); err != nil {
			_ = stream.Close()
			result.Err = fmt.Errorf("taskset is required for soak CPU masks: %w", err)
			return result
		}
		if !opts.PipelineExact {
			args = append(args, "taskset", "-c", maskKey(job.Mask))
		}
	}
	args = append(args, job.Binary, "-test.v=test2json", "-test.paniconexit0",
		"-test.timeout="+opts.Timeout.String())
	var escaped []string
	for _, name := range job.Names {
		escaped = append(escaped, regexp.QuoteMeta(name))
	}
	pattern := "^$"
	if len(escaped) > 0 {
		pattern = "^(" + strings.Join(escaped, "|") + ")$"
	}
	args = append(args, "-test.run="+pattern)
	parallel := shardTestParallel(opts, job)
	if parallel > 0 {
		args = append(args, fmt.Sprintf("-test.parallel=%d", parallel))
	}
	if len(job.Omit)+len(job.External) != 0 {
		var omitted []string
		for _, name := range job.Omit {
			omitted = append(omitted, regexp.QuoteMeta(name))
		}
		for _, name := range job.External {
			omitted = append(omitted, regexp.QuoteMeta(name))
		}
		args = append(args, "-test.skip=^("+strings.Join(omitted, "|")+")$")
	}
	if opts.TestLog {
		path := filepath.Join(out, "testlog", fmt.Sprintf("%s-%d.log",
			slug(job.Package.ImportPath), job.Index))
		args = append(args, "-test.testlogfile="+path)
	}
	changes := make(map[string]string)
	for key, value := range job.Env {
		changes[key] = value
	}
	if job.Package.ImportPath == tetraMemoryPackage {
		if _, set := lookupEnv(jobEnv(opts), readyMemoryEnv); set || changes[readyMemoryEnv] != "" {
			changes[readyMemoryEnv] = ""
		}
		changes["TETRA_MEMORY_SOAK_SLOTS"] = "1"
		if job.Soak {
			native := job.Mask
			if job.lane != nil {
				native = job.lane.CPUs
				args = append(args, fmt.Sprintf("-test.parallel=%d", len(native)))
			}
			changes["TETRA_MEMORY_SOAK_SLOTS"] = fmt.Sprint(len(native))
			if opts.PipelineExact {
				changes["TETRA_MEMORY_SOAK_CPU_MASK"] = maskKey(native)
			}
			if opts.ExactMemoryMask != "" {
				changes["TETRA_MEMORY_SOAK_REPORT_CPU"] = "1"
			}
			if len(job.readyLeaves) != 0 {
				estimates := make(map[string]int, len(job.readyLeaves))
				for name, evidence := range job.readyLeaves {
					estimates[name] = evidence.millis
				}
				data, err := json.Marshal(estimates)
				if err != nil {
					_ = stream.Close()
					result.Err = err
					return result
				}
				changes[readyMemoryEnv] = string(data)
				args = append(args, fmt.Sprintf("-test.parallel=%d", len(job.readyLeaves)+3))
			} else if opts.ExactMemoryMask != "" {
				args = append(args, fmt.Sprintf("-test.parallel=%d", len(job.Mask)))
			}
		}
	}
	if opts.PerTestCover && len(job.Names) == 1 {
		coverDir := filepath.Join(out, "cover", slug(job.Package.ImportPath), job.Names[0])
		if err := os.MkdirAll(coverDir, 0o755); err != nil {
			_ = stream.Close()
			result.Err = err
			return result
		}
		entries, err := os.ReadDir(coverDir)
		if err != nil || len(entries) != 0 {
			_ = stream.Close()
			result.Err = fmt.Errorf("coverage directory is not empty: %s", coverDir)
			return result
		}
		changes["GOCOVERDIR"] = coverDir
		args = append(args, "-test.gocoverdir="+coverDir)
	}
	shardCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	output := opts.Stream
	if output == nil {
		output = os.Stdout
	}
	readSwap := opts.swapState
	if readSwap == nil {
		readSwap = readSwapCounters
	}
	localSoak := job.Soak && opts.Executor == nil && opts.soakExecutor != nil
	if localSoak {
		opts.Executor, opts.Class = opts.soakExecutor, "cold"
	}
	var before, after swapCounters
	var beforeErr, afterErr error
	if job.Soak && opts.Executor == nil {
		before, beforeErr = readSwap()
	}
	shardEnv := envWith(jobEnv(opts), changes)
	// A soak measures resident memory; pages moved to swap would hide growth.
	opts.noSwap = job.Soak
	weight := 1
	// A prebuilt development soak runs on its reserved CPUs and stays
	// under the scope's RAM and swap checks. It does not launch a Go build.
	tier, _ := lookupEnv(shardEnv, "TETRA_MEMORY_SOAK_TIER")
	lightSoak := localSoak && opts.Development && (tier == "" || tier == "light")
	if job.Light || lightSoak && !opts.CacheResults {
		weight = 0
	}
	argv := append([]string{"go"}, args...)
	if opts.CacheResults {
		// The Go command owns its result cache. These test flags are cacheable;
		// the standalone restriction keeps cached results out of evidence.
		argv = []string{"go", "test", "-json", "-p=1", "-vet=off",
			"-timeout=" + opts.Timeout.String(), "-run=" + pattern, "."}
		if parallel > 0 {
			argv = append(argv, fmt.Sprintf("-parallel=%d", parallel))
		}
		argv = maskedCommand(job.Mask, argv)
	} else if opts.PipelineExact {
		argv = maskedCommand(job.Mask, argv)
	}
	if opts.exactCapture != nil && len(job.ExactMemory) != 0 {
		result.exactLaunch = new(exactMemoryLaunch)
	}
	outcome, err := executeSubmitted(shardCtx, opts, job.lane, verifyexec.Job{
		RunKey: opts.RunKey, Name: fmt.Sprintf("shard %s:%d", job.Package.ImportPath, job.Index),
		Argv: argv, Dir: job.Package.Dir, Env: shardEnv, CompilerWeight: weight,
		MemoryMiB: job.RSSMiB, CPUBudgetSeconds: job.CPUBudgetSeconds,
		Stdout: io.MultiWriter(stream, output), Stderr: stream, NoSwap: opts.noSwap,
	}, result.exactLaunch)
	result.CPUSeconds = outcome.CPUSeconds
	result.MemoryPeak = outcome.MemoryPeakBytes
	if job.Soak && opts.Executor == nil {
		after, afterErr = readSwap()
	}
	if result.exactLaunch != nil {
		result.exactLaunch.stream, _ = stream.Stat()
	}
	closeErr := stream.Close()
	result.Seconds = time.Since(started).Seconds()
	if closeErr != nil && result.exactLaunch != nil {
		result.exactLaunch.stream = nil
	}
	if capture != nil {
		result.memoryLaunch = capture.launch(streamPath, job, argv, shardEnv, outcome, err, closeErr)
	}
	if err != nil {
		result.Err = fmt.Errorf("shard %d: %w (see %s)", job.Index, err, streamPath)
	} else if closeErr != nil {
		result.Err = closeErr
	}
	file, openErr := os.Open(streamPath)
	if openErr != nil {
		result.Err = openErr
		return result
	}
	defer file.Close()
	parseShardTests(file, opts, job, shardEnv, &result)
	if job.Soak {
		var measurementErr error
		if opts.Executor == nil {
			measurementErr = invalidateSwappedSoak(&result, before, after, beforeErr, afterErr)
		} else {
			measurementErr = invalidateScopeSwap(&result, outcome)
		}
		if measurementErr != nil {
			_, _ = fmt.Fprintf(output, "%s: %v\n", job.Package.ImportPath, measurementErr)
		}
	}
	sort.Strings(result.Failures)
	return result
}

func parseShardTests(input io.Reader, opts Options, job shard, shardEnv []string,
	result *jobResult,
) {
	byTest := make(map[string]testResult)
	messages := make(map[string]string)
	terminalCount := make(map[string]int)
	explicit := make(map[string]string)
	var readyAdmissions map[string]int
	if len(job.readyLeaves) != 0 {
		readyAdmissions = make(map[string]int)
	}
	unexpectedLive := make(map[string]bool)
	var proofs map[string]*exactMemoryProof
	if opts.ExactMemorySlots > 0 && job.Package.ImportPath == tetraMemoryPackage {
		proofs = make(map[string]*exactMemoryProof, len(job.ExactMemory))
		for _, name := range job.ExactMemory {
			proofs[name] = new(exactMemoryProof)
		}
	}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 16*1024*1024)
	for scanner.Scan() {
		var event testEvent
		if strictjson.DecodeExtensible(scanner.Bytes(), &event, strictjson.UnlimitedLimits()) != nil ||
			event.Test == "" {
			continue
		}
		if len(job.External) != 0 {
			parent, _, _ := strings.Cut(event.Test, "/")
			if containsName(job.External, parent) {
				unexpectedLive[parent] = true
				continue
			}
		}
		if event.Action == "output" {
			line := strings.TrimSpace(event.Output)
			if readyAdmissions != nil && strings.HasSuffix(line, readyMemoryAdmitted) {
				readyAdmissions[event.Test]++
			}
			if proofs != nil {
				if err := observeExactMemory(proofs, event.Test, line); err != nil {
					result.Failures = append(result.Failures, err.Error())
				}
			}
			if match := skipMessage.FindStringSubmatch(event.Output); len(match) == 2 {
				messages[event.Test] = match[1]
			}
			for _, outcome := range []string{"pass", "fail", "skip"} {
				marker := "--- " + strings.ToUpper(outcome) + ": " + event.Test + " ("
				if strings.HasPrefix(line, marker) {
					explicit[event.Test] = outcome
				}
			}
		}
		if event.Action == "pass" || event.Action == "fail" || event.Action == "skip" {
			terminalCount[event.Test]++
			byTest[event.Test] = testResult{Name: event.Test, Outcome: event.Action,
				Seconds: event.Elapsed}
		}
	}
	if scanErr := scanner.Err(); scanErr != nil {
		result.Err = scanErr
	}
	for name := range unexpectedLive {
		result.Failures = append(result.Failures,
			"live-only test unexpectedly ran in sealed shard: "+name)
	}
	for name, proof := range proofs {
		test := byTest[name]
		if !proof.passed(test.Outcome) {
			result.Failures = append(result.Failures,
				"missing or inconsistent two-million-round memory evidence: "+name)
			continue
		}
		test.ExactMemorySamples = proof.samples
		byTest[name] = test
	}
	for name, evidence := range job.readyLeaves {
		test := byTest[name]
		if readyAdmissions[name] != 1 || terminalCount[name] != 1 || test.Outcome != "pass" ||
			test.ExactMemorySamples != evidence.samples {
			result.Failures = append(result.Failures, "missing or invalid exact ready-first leaf: "+name)
		}
	}
	for name := range readyAdmissions {
		if _, ok := job.readyLeaves[name]; !ok {
			result.Failures = append(result.Failures, "unexpected exact ready-first leaf: "+name)
		}
	}
	for _, test := range byTest {
		if test.Outcome == "skip" && opts.ApproveSkip != nil {
			test.Detail = opts.ApproveSkip(job.Package.ImportPath, test.Name,
				messages[test.Name], shardEnv)
		}
		result.Tests = append(result.Tests, test)
		if test.Outcome == "fail" {
			result.Failures = append(result.Failures, test.Name)
		}
		if terminalCount[test.Name] != 1 {
			result.Failures = append(result.Failures, "duplicate terminal result: "+test.Name)
		}
		// test2json can synthesize a pass if a test process exits without finishing.
		if test.Outcome != "fail" && explicit[test.Name] != test.Outcome {
			result.Failures = append(result.Failures, "missing terminal output: "+test.Name)
		}
		approved := opts.ApproveSkip == nil && containsName(job.ApprovedSkips, test.Name)
		if test.Outcome == "skip" && !approved && test.Detail == "" {
			result.Failures = append(result.Failures, "unapproved skip: "+test.Name)
		}
	}
	for _, name := range job.Names {
		if containsName(job.External, name) {
			continue
		}
		if containsName(job.Omit, name) {
			if terminalCount[name] != 0 {
				result.Failures = append(result.Failures, "omitted test unexpectedly ran: "+name)
			}
		} else if terminalCount[name] != 1 {
			result.Failures = append(result.Failures, "missing terminal result: "+name)
		}
	}
	sort.Slice(result.Tests, func(i, j int) bool {
		return result.Tests[i].Name < result.Tests[j].Name
	})
}

func invalidateScopeSwap(result *jobResult, outcome verifyexec.Outcome) error {
	reason := "job cgroup swap counters unavailable"
	if outcome.SwapAccounted {
		result.Swap = &scopeSwap{InPages: outcome.SwapInPages, OutPages: outcome.SwapOutPages}
		if outcome.SwapInPages == 0 && outcome.SwapOutPages == 0 {
			return nil
		}
		reason = fmt.Sprintf("job cgroup swap activity: in=%d out=%d pages",
			outcome.SwapInPages, outcome.SwapOutPages)
	}
	for i := range result.Tests {
		if result.Tests[i].Outcome == "pass" {
			result.Tests[i].Outcome = "not_measured"
		}
	}
	err := fmt.Errorf("soak RSS not measured: %s", reason)
	result.Err = errors.Join(result.Err, err)
	return err
}

func invalidateSwappedSoak(result *jobResult, before, after swapCounters,
	beforeErr, afterErr error,
) error {
	var reason string
	switch {
	case beforeErr != nil || afterErr != nil:
		reason = fmt.Sprintf("swap counters unavailable: %v", errors.Join(beforeErr, afterErr))
	case after.In < before.In || after.Out < before.Out:
		reason = "swap counters went backwards"
	case after != before:
		reason = fmt.Sprintf("machine swap activity: pswpin %d -> %d, pswpout %d -> %d",
			before.In, after.In, before.Out, after.Out)
	default:
		return nil
	}
	for i := range result.Tests {
		if result.Tests[i].Outcome == "pass" {
			result.Tests[i].Outcome = "not_measured"
		}
	}
	err := fmt.Errorf("soak RSS not measured: %s", reason)
	result.Err = errors.Join(result.Err, err)
	return err
}

func containsName(names []string, name string) bool {
	for _, candidate := range names {
		if candidate == name {
			return true
		}
	}
	return false
}
