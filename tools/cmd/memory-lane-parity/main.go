//go:build linux

// memory-lane-parity measures linux-x64 examples on auto, v2 and legacy lanes.
// It has no gate hook. Bubblewrap confines build writes and program side effects.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"tetra_language/internal/strictjson"
)

const schemaVersion = 1

var lanes = []string{"auto", "v2", "legacy"}
var mainDeclaration = regexp.MustCompile(`(?m)^[\t ]*func[\t ]+main[\t ]*\(`)

type processResult struct {
	ExitCode      int     `json:"exit_code"`
	TimedOut      bool    `json:"timed_out"`
	Signal        int     `json:"signal,omitempty"`
	Error         string  `json:"error,omitempty"`
	Seconds       float64 `json:"seconds"`
	Stdout        string  `json:"stdout"`
	StdoutBase64  string  `json:"stdout_base64,omitempty"`
	StdoutSHA256  string  `json:"stdout_sha256"`
	Stderr        string  `json:"stderr"`
	StderrBase64  string  `json:"stderr_base64,omitempty"`
	ResumeSignals int     `json:"resume_signals"`
}

type laneResult struct {
	Built        bool           `json:"built"`
	Command      []string       `json:"command"`
	CacheDir     string         `json:"cache_dir"`
	BinarySHA256 string         `json:"binary_sha256,omitempty"`
	Build        processResult  `json:"build"`
	Run          *processResult `json:"run,omitempty"`
}

type exampleResult struct {
	Path         string                `json:"path"`
	SourceSHA256 string                `json:"source_sha256"`
	Bucket       string                `json:"bucket"`
	Lanes        map[string]laneResult `json:"lanes"`
}

type laneDifference struct {
	Path               string        `json:"path"`
	LeftLane           string        `json:"left_lane"`
	RightLane          string        `json:"right_lane"`
	ExitCodeDifference bool          `json:"exit_code_difference"`
	StdoutDifference   bool          `json:"stdout_difference"`
	StatusDifference   bool          `json:"status_difference"`
	Left               processResult `json:"left"`
	Right              processResult `json:"right"`
}

type laneReference struct {
	Path string `json:"path"`
	Lane string `json:"lane"`
}

type measurement struct {
	SchemaVersion      int                 `json:"schema_version"`
	Tetra              string              `json:"tetra"`
	TetraSHA256        string              `json:"tetra_sha256"`
	Root               string              `json:"root"`
	ExamplesDir        string              `json:"examples_dir"`
	WorkDir            string              `json:"work_dir"`
	Target             string              `json:"target"`
	Jobs               int                 `json:"jobs"`
	BuildTimeout       string              `json:"build_timeout"`
	RunTimeout         string              `json:"run_timeout"`
	MemoryLimitKiB     uint64              `json:"memory_limit_kib"`
	StartedUTC         string              `json:"started_utc"`
	FinishedUTC        string              `json:"finished_utc"`
	Buckets            map[string][]string `json:"buckets"`
	BucketCounts       map[string]int      `json:"bucket_counts"`
	RuntimeDifferences []laneDifference    `json:"runtime_differences"`
	BuildTimeouts      []laneReference     `json:"build_timeouts"`
	RunTimeouts        []laneReference     `json:"run_timeouts"`
	ProcessErrors      []laneReference     `json:"process_errors"`
	ArtifactPolicy     string              `json:"artifact_policy"`
	Examples           []exampleResult     `json:"examples"`
}

type scanOptions struct {
	root, examples, tetra, out, work string
	jobs                             int
	buildTimeout, runTimeout         time.Duration
	memoryLimitKiB                   uint64
	bwrap, prlimit                   string
}

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "memory-lane-parity:", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("Usage: memory-lane-parity run --tetra PATH --out JSON --work DIR [options]")
		fmt.Println("       memory-lane-parity diff --before JSON --after JSON --out JSON")
		return nil
	}
	switch args[0] {
	case "run":
		return scanCLI(args[1:])
	case "diff":
		return diffCLI(args[1:])
	default:
		return fmt.Errorf("unknown command %q (use run or diff)", args[0])
	}
}

func scanCLI(args []string) error {
	var opt scanOptions
	flags := flag.NewFlagSet("run", flag.ContinueOnError)
	flags.StringVar(&opt.root, "root", ".", "repository root")
	flags.StringVar(&opt.examples, "examples", "examples", "examples directory relative to root")
	flags.StringVar(&opt.tetra, "tetra", "", "Tetra CLI to measure")
	flags.StringVar(&opt.out, "out", "", "new JSON result file (must not exist)")
	flags.StringVar(&opt.work, "work", "", "parent for a fresh, disposable work directory")
	flags.IntVar(&opt.jobs, "jobs", 2, "concurrent builds and runs (1..4)")
	flags.DurationVar(&opt.buildTimeout, "build-timeout", 10*time.Minute, "timeout per build")
	flags.DurationVar(&opt.runTimeout, "run-timeout", 20*time.Second, "timeout per program")
	flags.Uint64Var(&opt.memoryLimitKiB, "memory-limit-kib", 1600000, "program address-space cap")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || opt.tetra == "" || opt.out == "" || opt.work == "" {
		return errors.New("run requires --tetra, --out and --work, with no positional arguments")
	}
	if opt.jobs < 1 || opt.jobs > 4 {
		return errors.New("--jobs must be 1..4; more than four builds are forbidden")
	}
	if opt.buildTimeout <= 0 || opt.runTimeout <= 0 || opt.memoryLimitKiB == 0 {
		return errors.New("timeouts and memory limit must be positive")
	}
	for _, path := range []*string{&opt.root, &opt.tetra, &opt.out, &opt.work} {
		absolute, err := filepath.Abs(*path)
		if err != nil {
			return err
		}
		*path = absolute
	}
	if filepath.IsAbs(opt.examples) || !filepath.IsLocal(opt.examples) {
		return errors.New("--examples must stay inside the repository root")
	}
	var err error
	opt.bwrap, err = exec.LookPath("bwrap")
	if err != nil {
		return fmt.Errorf("bubblewrap is required to isolate builds and runs: %w", err)
	}
	opt.prlimit, err = exec.LookPath("prlimit")
	if err != nil {
		return fmt.Errorf("prlimit is required for the program memory cap: %w", err)
	}
	if err := requireNewFile(opt.out); err != nil {
		return err
	}
	report, err := scan(opt)
	if err != nil {
		return err
	}
	if err := writeJSON(opt.out, report); err != nil {
		return err
	}
	fmt.Printf("examples=%d buckets=%v runtime_differences=%d build_timeouts=%d run_timeouts=%d\n",
		len(report.Examples), report.BucketCounts, len(report.RuntimeDifferences),
		len(report.BuildTimeouts), len(report.RunTimeouts))
	return nil
}

func enumerateMains(root, examples string) ([]string, error) {
	paths := []string{}
	err := filepath.WalkDir(filepath.Join(root, examples), func(
		path string, entry fs.DirEntry, err error,
	) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		// Do not follow symlinks into another checkout or generated source tree.
		if !entry.Type().IsRegular() || (filepath.Ext(path) != ".tetra" && filepath.Ext(path) != ".t4") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if mainDeclaration.Match(data) {
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			paths = append(paths, filepath.ToSlash(relative))
		}
		return nil
	})
	sort.Strings(paths)
	return paths, err
}

// Preserve unexpected lane combinations instead of hiding them in a named bucket.
func classify(auto, v2, legacy bool) string {
	switch {
	case auto && v2 && legacy:
		return "all3"
	case !auto && v2 && !legacy:
		return "v2-only"
	case auto && !v2:
		return "auto-not-v2"
	case !auto && !v2 && !legacy:
		return "none"
	default:
		return "other"
	}
}

func scan(opt scanOptions) (measurement, error) {
	paths, err := enumerateMains(opt.root, opt.examples)
	if err != nil {
		return measurement{}, err
	}
	if len(paths) == 0 {
		return measurement{}, errors.New("no example mains found")
	}
	cliHash, err := fileSHA256(opt.tetra)
	if err != nil {
		return measurement{}, err
	}
	if err := os.MkdirAll(opt.work, 0755); err != nil {
		return measurement{}, err
	}
	work, err := os.MkdirTemp(opt.work, "memory-lane-parity-")
	if err != nil {
		return measurement{}, err
	}
	opt.work = work
	report := measurement{
		SchemaVersion: schemaVersion, Tetra: opt.tetra, TetraSHA256: cliHash,
		Root: opt.root, ExamplesDir: opt.examples, WorkDir: work, Target: "linux-x64", Jobs: opt.jobs,
		BuildTimeout: opt.buildTimeout.String(), RunTimeout: opt.runTimeout.String(),
		MemoryLimitKiB: opt.memoryLimitKiB, StartedUTC: time.Now().UTC().Format(time.RFC3339Nano),
		ArtifactPolicy: "per-example JSON retained; build and run directories removed after recording",
		Examples:       make([]exampleResult, len(paths)),
	}
	// Each worker launches only one build at a time. No nested compiler jobs are requested.
	queue := make(chan int)
	var workers sync.WaitGroup
	var firstError error
	var progress sync.Mutex
	completed := 0
	for worker := 0; worker < opt.jobs; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range queue {
				row, err := measureExample(opt, index, paths[index])
				progress.Lock()
				if err != nil && firstError == nil {
					firstError = err
				}
				report.Examples[index] = row
				completed++
				fmt.Printf("%d/%d %s %s\n", completed, len(paths), paths[index], row.Bucket)
				progress.Unlock()
			}
		}()
	}
	for index := range paths {
		queue <- index
	}
	close(queue)
	workers.Wait()
	if firstError != nil {
		return report, firstError
	}
	// A changed CLI invalidates the measurement instead of silently mixing two binaries.
	finalHash, err := fileSHA256(opt.tetra)
	if err != nil || finalHash != cliHash {
		return report, errors.New("Tetra CLI changed during the measurement")
	}
	report.FinishedUTC = time.Now().UTC().Format(time.RFC3339Nano)
	summarize(&report)
	return report, nil
}

func measureExample(opt scanOptions, index int, path string) (exampleResult, error) {
	source := filepath.Join(opt.root, filepath.FromSlash(path))
	hash, err := fileSHA256(source)
	if err != nil {
		return exampleResult{}, err
	}
	row := exampleResult{Path: path, SourceSHA256: hash, Lanes: make(map[string]laneResult)}
	for _, lane := range lanes {
		work := filepath.Join(opt.work, fmt.Sprintf("%04d", index), lane)
		for _, dir := range []string{work, filepath.Join(work, "cache"), filepath.Join(work, "tmp")} {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return row, err
			}
		}
		binary := filepath.Join(work, "program")
		args := []string{"build", "--target", "linux-x64", "--jobs", "1"}
		switch lane {
		case "v2":
			args = append(args, "--memory-runtime-v2")
		case "legacy":
			args = append(args, "--legacy-memory-runtime")
		}
		args = append(args, "-o", binary, path)
		result := laneResult{
			Command: append([]string{opt.tetra}, args...), CacheDir: filepath.Join(work, "cache"),
		}
		cmd, err := buildCommand(opt, source, work, args)
		if err != nil {
			return row, err
		}
		result.Build = runProcess(cmd, opt.buildTimeout, false)
		result.Built = result.Build.ExitCode == 0 && result.Build.Error == "" && !result.Build.TimedOut
		if result.Built {
			result.BinarySHA256, err = fileSHA256(binary)
			if err != nil {
				result.Built = false
				result.Build.Error = "build returned success without a readable executable: " + err.Error()
			} else {
				cmd, err := programCommand(opt, work, binary)
				if err != nil {
					return row, err
				}
				run := runProcess(cmd, opt.runTimeout, true)
				result.Run = &run
			}
		}
		row.Lanes[lane] = result
	}
	finalHash, err := fileSHA256(source)
	if err != nil || finalHash != hash {
		return row, fmt.Errorf("example %s changed during its three-lane measurement", path)
	}
	row.Bucket = classify(row.Lanes["auto"].Built, row.Lanes["v2"].Built, row.Lanes["legacy"].Built)
	// Record the complete result before removing only directories this invocation created.
	if err := writeJSON(
		filepath.Join(opt.work, fmt.Sprintf("%04d", index), "result.json"), row,
	); err != nil {
		return row, err
	}
	for _, lane := range lanes {
		if err := os.RemoveAll(filepath.Join(opt.work, fmt.Sprintf("%04d", index), lane)); err != nil {
			return row, err
		}
	}
	return row, nil
}

func buildCommand(opt scanOptions, source, work string, cliArgs []string) (*exec.Cmd, error) {
	// The CLI has no cache-dir flag: cache.cacheDir uses <project-root>/.tetra_cache.
	// A fresh overlay holds new cache locations. Existing ancestor caches each get
	// a fresh bind mount under this build's cache directory, including the repo root.
	args := []string{"--ro-bind", "/", "/", "--overlay-src", opt.root, "--tmp-overlay", opt.root}
	for dir, index := filepath.Dir(source), 0; ; dir, index = filepath.Dir(dir), index+1 {
		cache := filepath.Join(dir, ".tetra_cache")
		info, err := os.Lstat(cache)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err == nil && !info.IsDir() {
			return nil, fmt.Errorf("cache path is not a directory: %s", cache)
		}
		if err == nil || dir == opt.root {
			fresh := filepath.Join(work, "cache", fmt.Sprint(index))
			if err := os.Mkdir(fresh, 0755); err != nil {
				return nil, err
			}
			args = append(args, "--bind", fresh, cache)
		}
		if dir == opt.root {
			break
		}
	}
	args = append(args, "--bind", work, work, "--unshare-net", "--unshare-pid", "--die-with-parent",
		"--proc", "/proc", "--dev", "/dev", "--chdir", opt.root, "--", opt.tetra)
	args = append(args, cliArgs...)
	cmd := exec.Command(opt.bwrap, args...)
	cmd.Env = sandboxEnvironment(filepath.Join(work, "tmp"))
	return cmd, nil
}

func programCommand(opt scanOptions, work, binary string) (*exec.Cmd, error) {
	cwd := filepath.Join(work, "run")
	if err := os.Mkdir(cwd, 0755); err != nil {
		return nil, err
	}
	if err := os.Mkdir(filepath.Join(cwd, "tmp"), 0755); err != nil {
		return nil, err
	}
	args := []string{"--ro-bind", "/", "/", "--bind", cwd, cwd, "--unshare-net", "--die-with-parent",
		"--proc", "/proc", "--dev", "/dev", "--chdir", cwd, "--", opt.prlimit,
		fmt.Sprintf("--as=%d", opt.memoryLimitKiB*1024), "--", binary}
	cmd := exec.Command(opt.bwrap, args...)
	cmd.Env = sandboxEnvironment(filepath.Join(cwd, "tmp"))
	return cmd, nil
}

func sandboxEnvironment(tmp string) []string {
	env := []string{}
	for _, value := range os.Environ() {
		name, _, _ := strings.Cut(value, "=")
		switch name {
		case "TMPDIR", "LC_ALL", "NO_COLOR", "DISPLAY", "WAYLAND_DISPLAY":
			continue
		}
		env = append(env, value)
	}
	return append(env, "TMPDIR="+tmp, "LC_ALL=C", "NO_COLOR=1", "DISPLAY=", "WAYLAND_DISPLAY=")
}

// Each command owns a process group. Repeated SIGCONT reaches both the program
// and evidence-stop descendants. Timeout and normal teardown kill leftover children.
func runProcess(cmd *exec.Cmd, timeout time.Duration, resume bool) processResult {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = 250 * time.Millisecond
	started := time.Now()
	result := processResult{ExitCode: -1}
	if err := cmd.Start(); err != nil {
		result.Error = err.Error()
		return finishProcess(result, stdout.Bytes(), stderr.Bytes(), started)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	var ticks <-chan time.Time
	if resume {
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		ticks = ticker.C
	}
	var waitErr error
waitLoop:
	for {
		select {
		case waitErr = <-done:
			break waitLoop
		case <-ticks:
			if syscall.Kill(-cmd.Process.Pid, syscall.SIGCONT) == nil {
				result.ResumeSignals++
			}
		case <-timer.C:
			result.TimedOut = true
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Process.Kill()
			waitErr = <-done
			break waitLoop
		}
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
		if status, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			result.Signal = int(status.Signal())
			result.ExitCode = -result.Signal
		}
	}
	if result.TimedOut {
		result.ExitCode = 124
	}
	var exitErr *exec.ExitError
	if waitErr != nil && !errors.As(waitErr, &exitErr) {
		result.Error = waitErr.Error()
	}
	return finishProcess(result, stdout.Bytes(), stderr.Bytes(), started)
}

func finishProcess(result processResult, stdout, stderr []byte, started time.Time) processResult {
	result.Seconds = time.Since(started).Seconds()
	result.Stdout, result.Stderr = string(stdout), string(stderr)
	result.StdoutSHA256 = bytesSHA256(stdout)
	// JSON replaces invalid UTF-8. Preserve the original bytes for exact comparisons.
	if !utf8.Valid(stdout) {
		result.StdoutBase64 = base64.StdEncoding.EncodeToString(stdout)
	}
	if !utf8.Valid(stderr) {
		result.StderrBase64 = base64.StdEncoding.EncodeToString(stderr)
	}
	return result
}

func summarize(report *measurement) {
	report.Buckets = map[string][]string{}
	report.BucketCounts = map[string]int{}
	report.RuntimeDifferences = []laneDifference{}
	report.BuildTimeouts = []laneReference{}
	report.RunTimeouts = []laneReference{}
	report.ProcessErrors = []laneReference{}
	for _, bucket := range []string{"all3", "v2-only", "auto-not-v2", "none", "other"} {
		report.Buckets[bucket] = []string{}
		report.BucketCounts[bucket] = 0
	}
	for _, row := range report.Examples {
		report.Buckets[row.Bucket] = append(report.Buckets[row.Bucket], row.Path)
		report.BucketCounts[row.Bucket]++
		for index, lane := range lanes {
			result := row.Lanes[lane]
			reference := laneReference{Path: row.Path, Lane: lane}
			if result.Build.TimedOut {
				report.BuildTimeouts = append(report.BuildTimeouts, reference)
			}
			if result.Build.Error != "" || (result.Run != nil && result.Run.Error != "") {
				report.ProcessErrors = append(report.ProcessErrors, reference)
			}
			if result.Run == nil {
				continue
			}
			if result.Run.TimedOut {
				report.RunTimeouts = append(report.RunTimeouts, reference)
			}
			for _, other := range lanes[index+1:] {
				right := row.Lanes[other].Run
				if right == nil {
					continue
				}
				left := result.Run
				exitDiff := left.ExitCode != right.ExitCode
				stdoutDiff := stdoutIdentity(*left) != stdoutIdentity(*right)
				statusDiff := left.TimedOut != right.TimedOut || left.Error != right.Error
				if exitDiff || stdoutDiff || statusDiff {
					report.RuntimeDifferences = append(report.RuntimeDifferences, laneDifference{
						Path: row.Path, LeftLane: lane, RightLane: other,
						ExitCodeDifference: exitDiff, StdoutDifference: stdoutDiff,
						StatusDifference: statusDiff, Left: *left, Right: *right,
					})
				}
			}
		}
	}
}

func stdoutIdentity(result processResult) string {
	if result.StdoutBase64 != "" {
		return "base64:" + result.StdoutBase64
	}
	return "utf8:" + result.Stdout
}

func bytesSHA256(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

func fileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return bytesSHA256(data), nil
}

type bucketChange struct {
	Path   string `json:"path"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type buildChange struct {
	Path        string        `json:"path"`
	Lane        string        `json:"lane"`
	BeforeBuilt bool          `json:"before_built"`
	AfterBuilt  bool          `json:"after_built"`
	Before      processResult `json:"before"`
	After       processResult `json:"after"`
}

type runChange struct {
	Path   string         `json:"path"`
	Lane   string         `json:"lane"`
	Before *processResult `json:"before"`
	After  *processResult `json:"after"`
}

type measurementDiff struct {
	SchemaVersion  int            `json:"schema_version"`
	BeforeSHA256   string         `json:"before_tetra_sha256"`
	AfterSHA256    string         `json:"after_tetra_sha256"`
	Added          []string       `json:"added"`
	Removed        []string       `json:"removed"`
	SourceChanged  []string       `json:"source_changed"`
	BucketChanges  []bucketChange `json:"bucket_changes"`
	BuildChanges   []buildChange  `json:"build_changes"`
	RuntimeChanges []runChange    `json:"runtime_changes"`
}

func diffCLI(args []string) error {
	flags := flag.NewFlagSet("diff", flag.ContinueOnError)
	beforePath := flags.String("before", "", "earlier measurement JSON")
	afterPath := flags.String("after", "", "later measurement JSON")
	out := flags.String("out", "", "new diff JSON file (must not exist)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 || *beforePath == "" || *afterPath == "" || *out == "" {
		return errors.New("diff requires --before, --after and --out, with no positional arguments")
	}
	before, err := readMeasurement(*beforePath)
	if err != nil {
		return err
	}
	after, err := readMeasurement(*afterPath)
	if err != nil {
		return err
	}
	diff := compareMeasurements(before, after)
	if err := writeJSON(*out, diff); err != nil {
		return err
	}
	fmt.Printf("added=%d removed=%d source_changed=%d "+
		"bucket_changes=%d build_changes=%d runtime_changes=%d\n",
		len(diff.Added), len(diff.Removed), len(diff.SourceChanged), len(diff.BucketChanges),
		len(diff.BuildChanges), len(diff.RuntimeChanges))
	return nil
}

func readMeasurement(path string) (measurement, error) {
	var report measurement
	data, err := os.ReadFile(path)
	if err != nil {
		return report, err
	}
	if err := strictjson.Decode(data, &report, strictjson.DefaultLimits()); err != nil {
		return report, err
	}
	if report.SchemaVersion != schemaVersion {
		return report, fmt.Errorf("%s: unsupported schema_version %d", path, report.SchemaVersion)
	}
	seen := map[string]bool{}
	for _, row := range report.Examples {
		if row.Path == "" || seen[row.Path] {
			return report, fmt.Errorf("%s: empty or duplicate example path %q", path, row.Path)
		}
		seen[row.Path] = true
		for _, lane := range lanes {
			if _, ok := row.Lanes[lane]; !ok {
				return report, fmt.Errorf("%s: example %s is missing lane %s", path, row.Path, lane)
			}
		}
	}
	return report, nil
}

func compareMeasurements(before, after measurement) measurementDiff {
	diff := measurementDiff{
		SchemaVersion: schemaVersion, BeforeSHA256: before.TetraSHA256, AfterSHA256: after.TetraSHA256,
		Added: []string{}, Removed: []string{}, SourceChanged: []string{},
		BucketChanges: []bucketChange{}, BuildChanges: []buildChange{}, RuntimeChanges: []runChange{},
	}
	left, right := map[string]exampleResult{}, map[string]exampleResult{}
	for _, row := range before.Examples {
		left[row.Path] = row
	}
	for _, row := range after.Examples {
		right[row.Path] = row
	}
	paths := []string{}
	for path := range left {
		paths = append(paths, path)
	}
	for path := range right {
		if _, ok := left[path]; !ok {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	for _, path := range paths {
		old, hasOld := left[path]
		current, hasCurrent := right[path]
		if !hasOld {
			diff.Added = append(diff.Added, path)
			continue
		}
		if !hasCurrent {
			diff.Removed = append(diff.Removed, path)
			continue
		}
		if old.SourceSHA256 != current.SourceSHA256 {
			diff.SourceChanged = append(diff.SourceChanged, path)
		}
		oldBucket := classify(old.Lanes["auto"].Built, old.Lanes["v2"].Built, old.Lanes["legacy"].Built)
		newBucket := classify(
			current.Lanes["auto"].Built, current.Lanes["v2"].Built, current.Lanes["legacy"].Built,
		)
		if oldBucket != newBucket {
			diff.BucketChanges = append(diff.BucketChanges, bucketChange{
				Path: path, Before: oldBucket, After: newBucket,
			})
		}
		for _, lane := range lanes {
			oldLane, newLane := old.Lanes[lane], current.Lanes[lane]
			if oldLane.Built != newLane.Built || !sameBuild(oldLane, newLane, before, after) {
				diff.BuildChanges = append(diff.BuildChanges, buildChange{
					Path: path, Lane: lane, BeforeBuilt: oldLane.Built, AfterBuilt: newLane.Built,
					Before: oldLane.Build, After: newLane.Build,
				})
			}
			if !sameRun(oldLane.Run, newLane.Run) {
				diff.RuntimeChanges = append(diff.RuntimeChanges, runChange{
					Path: path, Lane: lane, Before: oldLane.Run, After: newLane.Run,
				})
			}
		}
	}
	return diff
}

func sameRun(left, right *processResult) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.ExitCode == right.ExitCode && left.TimedOut == right.TimedOut &&
		left.Signal == right.Signal && left.Error == right.Error &&
		stdoutIdentity(*left) == stdoutIdentity(*right)
}

func sameBuild(left, right laneResult, before, after measurement) bool {
	if left.Build.ExitCode != right.Build.ExitCode || left.Build.TimedOut != right.Build.TimedOut ||
		left.Build.Signal != right.Build.Signal {
		return false
	}
	normalize := func(value string, report measurement) string {
		if report.WorkDir != "" {
			value = strings.ReplaceAll(value, report.WorkDir, "<WORK>")
		}
		if report.Root != "" {
			value = strings.ReplaceAll(value, report.Root, "<ROOT>")
		}
		return value
	}
	if normalize(left.Build.Error, before) != normalize(right.Build.Error, after) {
		return false
	}
	if left.Built && right.Built {
		// Successful build banners contain random output paths, not runtime behavior.
		return normalize(left.Build.Stderr, before) == normalize(right.Build.Stderr, after)
	}
	return normalize(left.Build.Stdout, before) == normalize(right.Build.Stdout, after) &&
		normalize(left.Build.Stderr, before) == normalize(right.Build.Stderr, after) &&
		left.Build.StdoutBase64 == right.Build.StdoutBase64 &&
		left.Build.StderrBase64 == right.Build.StderrBase64
}

func requireNewFile(path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("output already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func writeJSON(path string, value any) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer file.Close()
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return err
	}
	return file.Close()
}
