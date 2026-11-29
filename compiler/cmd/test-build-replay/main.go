// test-build-replay compares recorded builds in shadow mode. It never grants a skip.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"time"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/internal/compilergate"
	"tetra_language/internal/strictjson"
)

type result struct {
	Index        int    `json:"index"`
	Entry        string `json:"entry"`
	Status       string `json:"status"`
	Unrecordable bool   `json:"unrecordable"`
	Reason       string `json:"reason"`
	IRDiff       string `json:"ir_diff,omitempty"`
	ElapsedNS    int64  `json:"replay_elapsed_ns,omitempty"`
}

type testResult struct {
	Test         string   `json:"test"`
	InsideRecord bool     `json:"inside_record"`
	Reason       string   `json:"reason"`
	Entries      []result `json:"entries"`
}

type report struct {
	Schema string       `json:"schema"`
	Mode   string       `json:"mode"`
	Tests  []testResult `json:"tests"`
}

type job struct {
	index     int
	entry     entryledger.Entry
	imageRoot string
	ledger    string
	worker    string
	isolated  bool
	traced    bool
}

type observation struct {
	job
	output string
	stats  *compiler.BuildStats
	err    error
	dir    string
	took   time.Duration
	entry  *entryledger.Entry
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "-internal-tracer-fd" ||
		os.Args[1] == compilergate.ReplayTracerArgument) {
		if err := traceWorkerDescriptor(os.Args[1] == compilergate.ReplayTracerArgument); err != nil {
			fmt.Fprintln(os.Stderr, "test-build-replay tracer:", err)
			os.Exit(1)
		}
		return
	}
	if handled, err := runWorkerDescriptor(); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, "test-build-replay worker:", err)
			os.Exit(1)
		}
		return
	}
	ledgerPath := flag.String("ledger", "", "input JSONL ledger")
	workDir := flag.String("work-dir", "", "existing directory under .cache")
	workers := flag.Int("workers", 1, "concurrent builds (1-4)")
	imageRoot := flag.String("image-root", "", "current sealed image root")
	testsFile := flag.String("tests-file", "", "newline-separated requested test IDs")
	replayDir := flag.String("replay-dir", "", "new fixed replay directory inside work-dir")
	validate := flag.Bool("validate", false, "validate recorded builds in shadow mode")
	validatedReplay := flag.Bool("replay-validated", false, "trace a changed compiler in shadow mode")
	validationPath := flag.String("validation-record", "", "validation record under .cache")
	imageID := flag.String("image-id", "", "sealed-image identity for this invocation")
	baselineImageID := flag.String("baseline-image-id", "", "original sealed-image identity")
	validatorID := flag.String("validator-id", "", "original validation executable digest")
	verdictPath := flag.String("verdict-record", "", "new build verdict record under .cache")
	workerBinary := flag.String("worker-binary", "", "runner-built replay worker under .cache")
	workerDigest := flag.String("worker-digest", "", "recorded worker SHA-256")
	builderDigest := flag.String("go-builder-digest", "", "recorded Go builder SHA-256")
	timings := flag.Bool("timings", false, "print validated replay phase durations to stderr")
	flag.Parse()
	if *ledgerPath == "" || *workDir == "" || *workers < 1 || *workers > 4 {
		fmt.Fprintln(os.Stderr,
			"usage: test-build-replay -ledger FILE -work-dir CACHE_DIR [-workers 1-4]")
		os.Exit(2)
	}
	if *validate {
		if *validatedReplay || *timings || *baselineImageID != "" || *validatorID != "" ||
			*workerBinary != "" || *workerDigest != "" || *builderDigest != "" ||
			*verdictPath != "" {
			fmt.Fprintln(os.Stderr, "test-build-replay: conflicting validation options")
			os.Exit(2)
		}
		if err := validateRecording(
			*ledgerPath, *workDir, *imageRoot, *imageID, *validationPath,
		); err != nil {
			fmt.Fprintln(os.Stderr, "test-build-replay:", err)
			os.Exit(1)
		}
		return
	}
	if *validatedReplay {
		var expected []string
		var err error
		if *testsFile != "" {
			expected, err = readRequestedTests(*testsFile)
			if err != nil {
				fmt.Fprintln(os.Stderr, "test-build-replay:", err)
				os.Exit(1)
			}
		}
		var phases replayPhaseTimings
		err = replayValidated(*ledgerPath, *workDir, *imageRoot, *imageID,
			*baselineImageID, *validatorID, *validationPath, *verdictPath, *replayDir,
			*workers, expected, externalWorker{*workerBinary, *workerDigest, *builderDigest}, &phases)
		if err != nil {
			fmt.Fprintln(os.Stderr, "test-build-replay:", err)
			os.Exit(1)
		}
		if *timings {
			_ = json.NewEncoder(os.Stderr).Encode(phases)
		}
		return
	}
	if *timings {
		fmt.Fprintln(os.Stderr, "test-build-replay: timings require validated replay")
		os.Exit(2)
	}
	if *workerBinary != "" || *workerDigest != "" || *builderDigest != "" {
		fmt.Fprintln(os.Stderr, "test-build-replay: a runner-built worker requires validated replay")
		os.Exit(2)
	}
	if *validationPath != "" || *imageID != "" || *baselineImageID != "" ||
		*validatorID != "" || *verdictPath != "" {
		fmt.Fprintln(os.Stderr, "test-build-replay: validation options require a validation mode")
		os.Exit(2)
	}
	var expected []string
	var err error
	if *testsFile != "" {
		expected, err = readRequestedTests(*testsFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "test-build-replay:", err)
			os.Exit(1)
		}
	}
	err = runWithOptions(*ledgerPath, *workDir, *imageRoot, *workers, expected, *replayDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "test-build-replay:", err)
		os.Exit(1)
	}
}

func run(path, workDir string, workers int) error {
	return runWithOptions(path, workDir, "", workers, nil, "")
}

func runWithOptions(
	path, workDir, imageRoot string,
	workers int,
	expected []string,
	replayDir string,
) error {
	entries, err := readLedger(path)
	if err != nil {
		return err
	}
	if len(entries) == 0 && expected == nil {
		return fmt.Errorf("empty entry ledger cannot establish replay coverage")
	}
	if imageRoot == "" {
		imageRoot, _ = os.Getwd()
		for imageRoot != "" {
			if _, err := os.Stat(filepath.Join(imageRoot, "go.work")); err == nil {
				break
			}
			parent := filepath.Dir(imageRoot)
			if parent == imageRoot {
				imageRoot = ""
				break
			}
			imageRoot = parent
		}
	}
	if imageRoot != "" {
		imageRoot, err = filepath.EvalSymlinks(imageRoot)
		if err != nil {
			return err
		}
		imageRoot, err = filepath.Abs(imageRoot)
		if err != nil {
			return err
		}
	}
	resolved, err := filepath.EvalSymlinks(workDir)
	if err != nil {
		return err
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil || !insideWorkspaceCache(resolved) {
		return fmt.Errorf("work directory must be inside a workspace .cache")
	}
	root, err := makeReplayRoot(resolved, replayDir)
	if err != nil {
		return err
	}
	replayLedger := filepath.Join(root, "replay.jsonl")
	oldLedger, hadLedger := os.LookupEnv("TETRA_TEST_ENTRY_LEDGER")
	if err := os.Setenv("TETRA_TEST_ENTRY_LEDGER", replayLedger); err != nil {
		return err
	}
	defer func() {
		if hadLedger {
			_ = os.Setenv("TETRA_TEST_ENTRY_LEDGER", oldLedger)
		} else {
			_ = os.Unsetenv("TETRA_TEST_ENTRY_LEDGER")
		}
	}()
	results := make([]result, len(entries))
	jobs := make(chan job)
	observations := make(chan observation, len(entries))
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				observations <- replay(root, item)
			}
		}()
	}
	for index, entry := range entries {
		results[index] = result{Index: index, Entry: entry.Entry, Status: "unrecordable",
			Unrecordable: true, Reason: entry.Reason}
		if reason := replayRefusal(entry); reason != "" {
			results[index].Reason = joinReason(entry.Reason, reason)
			continue
		}
		jobs <- job{index: index, entry: entry, imageRoot: imageRoot, ledger: path, isolated: true}
	}
	close(jobs)
	wg.Wait()
	close(observations)
	replayed := map[string]entryledger.Entry{}
	if _, err := os.Stat(replayLedger); err == nil {
		rows, err := readLedger(replayLedger)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Build != nil {
				replayed[row.Build.Output] = row
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	for observation := range observations {
		if errors.Is(observation.err, compilergate.ErrAdmission) {
			return observation.err
		}
		item := observation.job
		results[item.index].ElapsedNS = observation.took.Nanoseconds()
		got, ok := replayed[observation.output]
		if observation.entry != nil {
			got, ok = *observation.entry, true
		}
		if !ok {
			var changed *changedInputError
			if errors.As(observation.err, &changed) {
				results[item.index].Status = "changed"
				diffPath := filepath.Join(root, fmt.Sprintf("entry-%06d.ir.diff", item.index))
				if err := writeIRDiff(diffPath, item.entry, entryledger.Entry{}); err != nil {
					return err
				}
				results[item.index].IRDiff = diffPath
			}
			results[item.index].Reason = joinReason(item.entry.Reason, "replay observation missing")
			if observation.err != nil {
				results[item.index].Reason = joinReason(results[item.index].Reason, observation.err.Error())
			}
			continue
		}
		results[item.index].Reason = joinReason(item.entry.Reason, "shadow replay only")
		if got.Unrecordable {
			results[item.index].Reason = joinReason(results[item.index].Reason,
				"replay input closure is unrecordable")
		}
		envChanged := !reflect.DeepEqual(item.entry.Build.EnvironmentReads,
			got.Build.EnvironmentReads)
		if envChanged {
			results[item.index].Reason = joinReason(results[item.index].Reason,
				"observed environment reads differ")
		}
		if item.entry.EnvDigest != got.EnvDigest {
			results[item.index].Reason = joinReason(results[item.index].Reason, "environment differs")
		}
		if item.entry.RuntimeDigest == "" {
			results[item.index].Reason = joinReason(results[item.index].Reason, "runtime identity missing")
		} else if item.entry.RuntimeDigest != entryledger.RuntimeDigest() {
			results[item.index].Reason = joinReason(results[item.index].Reason, "runtime identity differs")
		}
		if !envChanged && replayOutputsEqual(item.entry, got, observation.dir) {
			results[item.index].Status = "shadow_equal"
			continue
		}
		results[item.index].Status = "changed"
		diffPath := filepath.Join(root, fmt.Sprintf("entry-%06d.ir.diff", item.index))
		if err := writeIRDiff(diffPath, item.entry, got); err != nil {
			return err
		}
		results[item.index].IRDiff = diffPath
	}
	out := report{Schema: "tetra.test.build-replay.v1", Mode: "shadow",
		Tests: perTestVerdicts(entries, results, expected)}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(out)
}

func replayRefusal(entry entryledger.Entry) string {
	if entry.Schema != entryledger.Schema {
		return "unknown entry schema"
	}
	if entry.Build == nil {
		return "entry has no build snapshot"
	}
	if entry.Entry == "NewIncrementalBuildSession" {
		if !validDigest(entry.OutputDigests["incremental_session"]) || !hasCompilerIdentity(entry.Build) {
			return "incremental session state is unavailable"
		}
		return ""
	}
	if entry.Entry != "BuildFileWithStatsOpt" &&
		entry.Entry != "IncrementalBuildSession.BuildFileWithStatsOpt" {
		return "unknown replay entry"
	}
	if entry.Build.Explicit || (len(entry.Build.Files) == 0 && entry.Build.Source == nil) {
		return "explicit codegen selection or source snapshot is unavailable"
	}
	opt := entry.Build.Options
	if opt.SurfaceHostSocketPath != "" {
		return "live host socket cannot be replayed"
	}
	if len(entry.Build.Files) == 0 {
		if opt.RuntimeObjectPath != "" || len(opt.LinkObjectPaths) != 0 || opt.RAMContractFile != "" {
			return "external input files are not captured"
		}
		file, err := frontend.ParseFile(entry.Build.Source, entry.Build.InputPath)
		if err == nil && (file.Module != "" || len(file.Imports) != 0) {
			return "legacy module snapshot has no imported files"
		}
	}
	return ""
}

func replay(root string, item job) (result observation) {
	start := time.Now()
	result = observation{job: item}
	defer func() { result.took = time.Since(start) }()
	dir := filepath.Join(root, fmt.Sprintf("build-%06d", item.index))
	result.dir = dir
	if err := os.Mkdir(dir, 0o700); err != nil {
		result.err = err
		return result
	}
	paths := replayPaths{root: dir, imageRoot: item.imageRoot, ledger: item.ledger,
		worker: item.worker, build: item.entry.Build, traced: item.traced}
	if err := paths.materialize(); err != nil {
		result.err = err
		return result
	}
	if item.isolated && hasCompilerIdentity(item.entry.Build) {
		result.entry, result.err = replayIsolated(paths, item.entry)
		result.dir = ""
		if result.err != nil && !errors.Is(result.err, compilergate.ErrAdmission) {
			result.err = &changedInputError{reason: "exact-path replay failed: " + result.err.Error()}
		}
		return result
	}
	input := paths.mapPath(item.entry.Build.InputPath)
	result.output = paths.mapPath(item.entry.Build.Output)
	if item.entry.Build.Output == "" {
		result.output = filepath.Join(dir, "program.out")
	}
	if input == result.output {
		result.err = fmt.Errorf("input and output overlap")
		return result
	}
	if err := os.MkdirAll(filepath.Dir(result.output), 0o700); err != nil {
		result.err = err
		return result
	}
	opt, err := paths.options()
	if err != nil {
		result.err = err
		return result
	}
	if item.entry.Entry == "IncrementalBuildSession.BuildFileWithStatsOpt" {
		result.stats, result.err = compiler.NewIncrementalBuildSession().BuildFileWithStatsOpt(
			input, result.output, item.entry.Build.Target, opt,
		)
	} else {
		result.stats, result.err = compiler.BuildFileWithStatsOpt(
			input, result.output, item.entry.Build.Target, opt,
		)
	}
	return result
}

func outputsEqual(a, b entryledger.Entry) bool {
	return a.Error == b.Error && reflect.DeepEqual(a.OutputDigests, b.OutputDigests)
}

func replayOutputsEqual(a, b entryledger.Entry, replayRoot string) bool {
	if normalizeDiagnostic(a.Error, a.Build, "") != normalizeDiagnostic(b.Error, a.Build, replayRoot) {
		return false
	}
	left, right := make(map[string]string), make(map[string]string)
	for key, digest := range a.OutputDigests {
		if key != "error" {
			left[key] = digest
		}
	}
	for key, digest := range b.OutputDigests {
		if key != "error" {
			right[key] = digest
		}
	}
	return reflect.DeepEqual(left, right)
}

func writeIRDiff(path string, old, current entryledger.Entry) error {
	var diff bytes.Buffer
	if len(old.IR) == 0 || len(current.IR) == 0 {
		diff.WriteString("IR unavailable for one or both builds; no IR comparison is possible.\n")
	} else if bytes.Equal(old.IR, current.IR) && len(old.IRDigests) > 0 &&
		reflect.DeepEqual(old.IRDigests, current.IRDigests) {
		diff.WriteString("Canonical lowering digests and serialized IR are unchanged.\n")
	} else if bytes.Equal(old.IR, current.IR) {
		diff.WriteString("Serialized IR is unchanged; canonical lowering digests are unavailable.\n")
	} else {
		diff.WriteString("--- baseline IR\n+++ replay IR\n")
		for _, item := range []struct {
			prefix string
			raw    json.RawMessage
		}{{"-", old.IR}, {"+", current.IR}} {
			var formatted bytes.Buffer
			if err := json.Indent(&formatted, item.raw, "", "  "); err != nil {
				return err
			}
			for _, line := range strings.Split(formatted.String(), "\n") {
				diff.WriteString(item.prefix + line + "\n")
			}
		}
	}
	return os.WriteFile(path, diff.Bytes(), 0o600)
}

func readLedger(path string) ([]entryledger.Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 64*1024*1024)
	var entries []entryledger.Entry
	for scanner.Scan() {
		var entry entryledger.Entry
		if err := strictjson.DecodeExtensible(
			scanner.Bytes(), &entry, strictjson.UnlimitedLimits(),
		); err != nil {
			return nil, fmt.Errorf("invalid ledger line %d: %w", len(entries)+1, err)
		}
		entries = append(entries, entry)
	}
	return entries, scanner.Err()
}

func insideWorkspaceCache(path string) bool {
	dir, err := os.Getwd()
	if err != nil {
		return false
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.work")); err == nil && info.Mode().IsRegular() {
			cache, err := filepath.EvalSymlinks(filepath.Join(dir, ".cache"))
			if err == nil {
				rel, err := filepath.Rel(cache, path)
				if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) &&
					!filepath.IsAbs(rel) {
					return true
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func joinReason(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
