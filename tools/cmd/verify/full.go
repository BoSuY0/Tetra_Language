//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

const machineLocks = "/home/tetra/Desktop/Projects/Tetra_Language/.cache/" +
	"memory-w3-20261011/locks"

const coldRecordingMinimumSeconds = 10.0
const maxColdRecordings = 4

func fullOptions(args []string) (cold, mutants bool, err error) {
	for _, arg := range args {
		switch arg {
		case "--cold":
			if cold {
				return false, false, errors.New("duplicate --cold")
			}
			cold = true
		case "--mutants":
			if mutants {
				return false, false, errors.New("duplicate --mutants")
			}
			mutants = true
		default:
			return false, false, fmt.Errorf("unknown full option: %s", arg)
		}
	}
	if mutants && !cold {
		return false, false, errors.New("--mutants requires --cold")
	}
	return cold, mutants, nil
}

func runFull(root string, args []string) int {
	settings, err := parseColdExperiment(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full:", err)
		return 4
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	opts := verifyfull.Options{Root: root, Cold: settings.cold, Mutants: settings.mutants,
		Matrix: settings.matrix, Output: os.Stdout, SkipMaps: !settings.maps,
		AllowLong: settings.allowLong, RetainMemoryEvidence: settings.memoryEvidence}
	// A missing or corrupt anchor is rejected before any slot, scope, or job is acquired.
	if !settings.cold {
		if _, err := verifyfull.LoadAnchor(root, ""); err != nil {
			code, runErr := verifyfull.Run(ctx, opts, verify.Services{})
			if runErr != nil {
				fmt.Fprintln(os.Stderr, "verify full:", runErr)
			}
			return code
		}
	}
	if !readyJobHome(root) {
		return 2
	}
	sealed, err := canUseSlot(root)
	if err != nil || !sealed {
		fmt.Fprintln(os.Stderr, "verify full needs Btrfs slots:", err)
		return 2
	}
	manifest, err := slot.ReadManifest(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full:", err)
		return 2
	}
	executor, err := admission.New(admission.Config{
		ForceLegacy: os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy",
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full admission:", err)
		return 2
	}
	if executor.Limitation() != "" {
		fmt.Fprintln(os.Stderr, "verify full requires CPU-budgeted admission:", executor.Limitation())
		return 4
	}
	base := jobEnvironment(root, 1)
	goRoot, module, err := fullGoInputs(ctx, root, base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full:", err)
		return 2
	}
	id, err := newID()
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full:", err)
		return 2
	}
	request, err := executor.RegisterRealRequest(id)
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full request:", err)
		return 2
	}
	defer request.Close()
	tracked := &fullExecutor{inner: executor}
	preSeal := slotTrust{root: root, goBinary: filepath.Join(goRoot, "bin/go"),
		executor: executor, class: "cold", runKey: id}
	provider := &fullSlots{root: root, moduleSource: module, goRoot: goRoot,
		trustLock: filepath.Join(machineLocks, "trust.lock"), manifest: manifest,
		preSeal: preSeal, executor: tracked}
	opts.Slots, opts.VerifyImage = provider, provider.verifyImage
	opts.Maps = &fullMaps{root: root, executor: tracked}
	opts.Proofs = fullProofBinder{root: root, executor: tracked}
	opts.BaseEnvironment, opts.LeaseEnvironment = base, fullLeaseEnvironment
	opts.EnvironmentDigest = func(_ verifyfull.SlotLease, env []string) (string, error) {
		return verifyfull.DigestEnvironment(env)
	}
	opts.ColdLockDir = filepath.Join(machineLocks, "verify-admission")
	opts.AuditDir = filepath.Join(root, ".cache/verify/full-audit")
	if settings.mutants || settings.matrix {
		opts.Experiment = coldMutationExperiment(root, id, executor, settings, os.Stdout)
	}
	code, err := verifyfull.Run(ctx, opts, verify.Services{Executor: tracked, PreSeal: preSeal})
	if err != nil {
		fmt.Fprintln(os.Stderr, "verify full:", err)
	}
	return code
}

func fullGoInputs(ctx context.Context, root string, env []string) (string, string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", "-json", "GOROOT", "GOMODCACHE")
	cmd.Dir, cmd.Env = root, env
	data, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("resolve Go inputs: %w", err)
	}
	var values struct{ GOROOT, GOMODCACHE string }
	if err := decodeJSON(data, &values); err != nil {
		return "", "", fmt.Errorf("decode Go inputs: %w", err)
	}
	for _, path := range []string{values.GOROOT, values.GOMODCACHE} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return "", "", errors.New("Go inputs must have clean absolute paths")
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return "", "", errors.Join(fmt.Errorf("Go input directory unavailable: %s", path), err)
		}
	}
	return values.GOROOT, values.GOMODCACHE, nil
}

// fullMaps records only the top-level tests that just passed in this lease.
type fullMaps struct {
	root, run, runDir, imagePath, imageDigest string
	executor                                  verifyexec.Executor
	mapExecutor                               verifyexec.Executor
	env                                       []string
	fresh                                     map[string]ledger.Result
	classify                                  func(string) proof.TestClassification
}

// BindMapExecutor installs the full leg's aggregate-budget executor exactly once.
func (m *fullMaps) BindMapExecutor(executor verifyexec.Executor) error {
	if executor == nil || m.mapExecutor != nil {
		return errors.New("map collection requires one budgeted executor")
	}
	m.mapExecutor = executor
	return nil
}

// SetFreshResults binds recording selection to the fresh results of this run.
func (m *fullMaps) SetFreshResults(results map[string]ledger.Result) {
	m.fresh = make(map[string]ledger.Result, len(results))
	for id, result := range results {
		m.fresh[id] = result
	}
}

func (m *fullMaps) BindMapRun(ctx context.Context, lease verifyfull.SlotLease,
	run, runDir string, env []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.root == "" || m.executor == nil || lease == nil || lease.Image().RequireFull() != nil ||
		run == "" || runDir != filepath.Join(m.root, ".cache/verify/runs", run) ||
		!filepath.IsAbs(lease.Path()) || len(env) == 0 || m.run != "" {
		return errors.New("map collection requires one bound full run and lease")
	}
	if _, err := runDirForMap(m.root, run); err != nil {
		return err
	}
	cache := filepath.Join(m.root, ".cache")
	rel, err := filepath.Rel(cache, lease.Path())
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return errors.New("map lease is outside the repository cache")
	}
	resolved, err := filepath.EvalSymlinks(lease.Path())
	if err != nil || resolved != lease.Path() {
		return errors.New("map lease path is unavailable or symbolic")
	}
	m.run, m.runDir, m.imagePath, m.imageDigest = run, runDir, lease.Path(), lease.Image().Digest
	m.env = append([]string(nil), env...)
	return nil
}

func runDirForMap(root, run string) (string, error) { return runDir(root, run) }

func (m *fullMaps) Collect(ctx context.Context, lease verifyfull.SlotLease,
	tests []string,
) ([]verifyfull.MapResult, error) {
	return m.CollectFresh(ctx, lease, tests)
}

func (m *fullMaps) CollectFresh(ctx context.Context, lease verifyfull.SlotLease,
	tests []string,
) ([]verifyfull.MapResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m.mapExecutor == nil || m.run == "" || lease == nil || lease.Path() != m.imagePath ||
		lease.Image().Digest != m.imageDigest || lease.Image().RequireFull() != nil {
		return nil, errors.New("map collection does not match its bound full lease")
	}
	seen := map[string]bool{}
	for _, id := range tests {
		if seen[id] {
			return nil, fmt.Errorf("duplicate map test %q", id)
		}
		seen[id] = true
	}
	selectedTests, results := selectColdRecordings(tests, m.fresh)
	if len(selectedTests) == 0 {
		return results, nil
	}
	tmp, hasTmp := recordingEnvironmentValue(m.env, "TMPDIR")
	goTmp, hasGoTmp := recordingEnvironmentValue(m.env, "GOTMPDIR")
	bound := &mapSubmissionExecutor{inner: m.mapExecutor}
	executor := coldMapExecutor{inner: bound, tmp: tmp, hasTmp: hasTmp,
		goTmp: goTmp, hasGoTmp: hasGoTmp}
	unchanged, err := mapProcessAttributes(ctx, executor, m.run, lease.Path(), m.env)
	if err != nil {
		return nil, err
	}
	if !unchanged {
		for _, id := range selectedTests {
			results = append(results, verifyfull.MapResult{Test: id,
				Reason: "full job process attributes or namespaces differ; recording refused"})
		}
		return results, nil
	}
	selected, err := selector.Index(lease.Path())
	if err != nil {
		return nil, fmt.Errorf("index tests in the leased image: %w", err)
	}
	index := make(map[string]selector.Test, len(selected))
	for _, test := range selected {
		index[test.ID()] = test
	}
	manifestFile, err := os.Open(filepath.Join(lease.Path(), "scripts/ci/test-exec-inputs.json"))
	if err != nil {
		return nil, fmt.Errorf("open test input manifest: %w", err)
	}
	manifest, err := maps.ReadScriptManifest(manifestFile)
	closeErr := manifestFile.Close()
	if err != nil || closeErr != nil {
		return nil, errors.Join(err, closeErr)
	}
	store, err := evidence.NewStore(m.root)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(lease.Path(), ".cache/verify-full/map-recording", m.run)
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(base)
	if err != nil || resolved != base {
		return nil, errors.New("map recording path is unavailable or symbolic")
	}
	// Use the fresh job's environment. Its private HOME disables Go telemetry.
	env := append([]string(nil), m.env...)
	trace := filepath.Join(base, "verify-trace")
	traceOutcome, traceErr := mapBuild(ctx, executor, m.run, lease.Path(), env,
		[]string{"go", "build", "-p=1", "-mod=readonly", "-o", trace + ".bin",
			"./tools/internal/verify/evidence/cmd/verify-trace"})
	if err := bound.Err(); err != nil {
		return nil, err
	}
	if errors.Is(traceErr, admission.ErrScopeUncertain) || ctx.Err() != nil {
		return nil, errors.Join(traceErr, ctx.Err())
	}
	traceAvailable := traceErr == nil && traceOutcome.ExitCode == 0 && !traceOutcome.CPUBudgetExceeded
	if traceAvailable {
		if trace, err = writePlainTraceLauncher(base, lease.Path(), env); err != nil {
			return nil, err
		}
	}
	log, err := ledger.Open(filepath.Join(m.runDir, "ledger.jsonl"))
	if err != nil {
		return nil, err
	}
	defer log.Close()
	if err := os.MkdirAll(filepath.Join(m.runDir, "replay"), 0o700); err != nil {
		return nil, err
	}
	replay := replayRecorder{run: m.run, runDir: m.runDir, imagePath: lease.Path(),
		class: "cold", image: lease.Image(), env: env, executor: executor, log: log}
	binaries := map[string]string{}
	buildFailures := map[string]string{}
	classifiers := map[string]*proof.TypedProcessClassifier{}
	classFailures := map[string]string{}
	packageListings := map[string][]byte{}
	type recordTask struct {
		id     string
		test   selector.Test
		binary string
	}
	var tasks []recordTask
	for _, id := range selectedTests {
		test, found := index[id]
		if !found || strings.Contains(test.Name, "/") {
			results = append(results, verifyfull.MapResult{Test: id,
				Reason: "test is not an independently indexed top-level test"})
			continue
		}
		var classification proof.TestClassification
		if m.classify != nil {
			classification = m.classify(id)
		} else {
			classifier := classifiers[test.Package]
			if classifier == nil && classFailures[test.Package] == "" {
				listing, listErr := listClosure(ctx, executor, m.run, lease.Path(), "cold", env,
					"-export", "-test", test.Package)
				if err := bound.Err(); err != nil {
					return nil, err
				}
				if listErr == nil {
					classifier, listErr = proof.NewTypedProcessClassifier(lease.Path(), listing)
				}
				if errors.Is(listErr, admission.ErrScopeUncertain) {
					return nil, listErr
				}
				if listErr != nil {
					classFailures[test.Package] = listErr.Error()
				} else {
					classifiers[test.Package] = classifier
					packageListings[test.Package] = listing
				}
			}
			if classifier != nil {
				classification = classifier.Classify(id)
			} else {
				classification.Reason = classFailures[test.Package]
			}
		}
		if reason := coldClassificationReason(classification); reason != "" {
			results = append(results, verifyfull.MapResult{Test: id, Reason: reason})
			continue
		}
		binary := binaries[test.Package]
		if binary == "" && buildFailures[test.Package] == "" {
			binary = filepath.Join(base, "binary-"+shortDigest(test.Package)+".test")
			outcome, err := mapBuild(ctx, executor, m.run, lease.Path(), env,
				[]string{"go", "test", "-c", "-p=1", "-mod=readonly", "-o", binary, test.Package})
			if err := bound.Err(); err != nil {
				return nil, err
			}
			if errors.Is(err, admission.ErrScopeUncertain) {
				return nil, err
			}
			if err != nil || outcome.ExitCode != 0 || outcome.CPUBudgetExceeded {
				buildFailures[test.Package] = "cannot build the recorded test binary"
			} else {
				binaries[test.Package] = binary
			}
		}
		if reason := buildFailures[test.Package]; reason != "" {
			results = append(results, verifyfull.MapResult{Test: id, Reason: reason})
			continue
		}
		tasks = append(tasks, recordTask{id: id, test: test, binary: binary})
	}
	closures := map[string]replayArtifact{}
	if len(tasks) != 0 && len(packageListings) != 0 {
		workerPackages, listErr := listClosure(ctx, executor, m.run, lease.Path(), "cold", env,
			"./compiler/cmd/test-build-replay")
		if err := bound.Err(); err != nil {
			return nil, err
		}
		if errors.Is(listErr, admission.ErrScopeUncertain) {
			return nil, listErr
		}
		if listErr == nil {
			for pkg, listing := range packageListings {
				closure, closureErr := closureDigest(lease.Path(), pkg, listing, workerPackages)
				if closureErr != nil {
					continue
				}
				closure.Image = lease.Image().Digest
				data, _ := json.Marshal(closure)
				path := filepath.Join(m.runDir, "replay", "closure-"+shortDigest(pkg)+".json")
				file, openErr := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
				if openErr != nil {
					continue
				}
				_, writeErr := file.Write(data)
				if errors.Join(writeErr, file.Close()) != nil {
					continue
				}
				artifact, artifactErr := replay.artifact(path, evidence.Digest(data), "")
				if artifactErr == nil {
					closures[pkg] = artifact
				}
			}
		}
	}
	var replayMu, fatalMu sync.Mutex
	var fatalErr error
	recorded := parallelMapRecordings(len(tasks), func(i int) verifyfull.MapResult {
		task := tasks[i]
		id, test, binary := task.id, task.test, task.binary
		failure := func(err error) verifyfull.MapResult {
			if errors.Is(err, admission.ErrScopeUncertain) {
				fatalMu.Lock()
				fatalErr = errors.Join(fatalErr, err)
				fatalMu.Unlock()
			}
			return verifyfull.MapResult{Test: id, Reason: "recording failed: " + err.Error()}
		}
		recordDir := filepath.Join(base, "test-"+shortDigest(id))
		if err := os.Mkdir(recordDir, 0o700); err != nil {
			return failure(err)
		}
		replayDir := filepath.Join(m.runDir, "replay", shortDigest(id))
		if err := os.Mkdir(replayDir, 0o700); err != nil {
			return failure(err)
		}
		recordEnv, err := goTestEnvironment(env, filepath.Join(lease.Path(),
			strings.TrimPrefix(test.Package, "./")))
		if err != nil {
			return failure(err)
		}
		configuration := fullRecordConfiguration()
		request := evidence.RecordRequest{RunID: m.run, ImageRoot: lease.Path(), Image: lease.Image(),
			Test: test, Binary: binary, TraceBinary: trace,
			LedgerPath:  filepath.Join(recordDir, "entry.jsonl"),
			TestLogPath: filepath.Join(recordDir, "test.log"),
			TracePath:   filepath.Join(recordDir, "trace.json"),
			Environment: recordEnv, BuildConfiguration: configuration, Manifest: manifest,
			Class: "cold", Untraced: !traceAvailable}
		recorder := &measuredExecutor{inner: executor, tmp: tmp, hasTmp: hasTmp,
			goTmp: goTmp, hasGoTmp: hasGoTmp, binary: binary, tracer: trace,
			tracePath: request.TracePath,
			capture: func(job verifyexec.Job) error {
				return captureReplayEnvironments(job, lease.Path(), replayDir)
			}}
		pass, err := evidence.Record(ctx, recorder, store, request)
		if err != nil {
			return failure(err)
		}
		if pass.Pass == nil || !pass.Fresh.Completed || !pass.Fresh.Passed {
			return verifyfull.MapResult{Test: id,
				Reason: "the recording rerun did not produce a fresh pass"}
		}
		if err := retainMapLedger(recordDir, filepath.Join(m.runDir, "recorded", shortDigest(id)),
			pass.Pass.LedgerDigest); err != nil {
			return failure(err)
		}
		binding, err := json.Marshal(pass.Pass.Binding)
		if err != nil {
			return failure(err)
		}
		if err := log.Append(ledger.Event{Time: time.Now(), Kind: "recorded_pass", Test: id,
			Detail: string(binding), Seconds: pass.Pass.Seconds}); err != nil {
			return failure(err)
		}
		if err := recordEnvironmentContract(log, *pass.Pass); err != nil {
			return failure(err)
		}
		if artifact, ok := closures[test.Package]; ok &&
			proof.InputsEligible(pass.Pass.Inputs, proof.EqualOutput) {
			detail, _ := json.Marshal(artifact)
			if err := log.Append(ledger.Event{Time: time.Now(), Kind: "record_context", Test: id,
				Detail: string(detail)}); err != nil {
				return failure(err)
			}
		}
		replayErr := recorder.captureErr
		if replayErr == nil {
			replayMu.Lock()
			replayErr = replay.saveBaseline(ctx, id, request.LedgerPath, pass.Pass.LedgerDigest)
			replayMu.Unlock()
		}
		if replayErr != nil {
			if errors.Is(replayErr, admission.ErrScopeUncertain) {
				return failure(replayErr)
			}
			if err := log.Append(ledger.Event{Time: time.Now(), Kind: "replay_refusal", Test: id,
				Detail: replayErr.Error()}); err != nil {
				return failure(err)
			}
			pass.LedgerReason = strings.Trim(pass.LedgerReason+"; replay baseline: "+replayErr.Error(), "; ")
		}
		return recordedMapResult(id, pass)
	})
	results = append(results, recorded...)
	if err := bound.Err(); err != nil {
		return nil, err
	}
	if fatalErr != nil {
		return nil, fatalErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func coldClassificationReason(classification proof.TestClassification) string {
	if !classification.Complete {
		return "recording skipped: classification is unknown: " + classification.Reason
	}
	if classification.Class == "always" {
		return "recording skipped: always-run test"
	}
	if classification.Class != "ordinary" && classification.Class != "rss" &&
		classification.Class != "soak" {
		return "recording skipped: classification is unknown"
	}
	return ""
}

func fullRecordConfiguration() []byte {
	configuration, _ := json.Marshal(struct{ Version, Mode string }{"go1.26.5", "full-cold-map"})
	return configuration
}

func selectColdRecordings(tests []string, fresh map[string]ledger.Result) (
	[]string, []verifyfull.MapResult) {
	selected := make([]string, 0, len(tests))
	var skipped []verifyfull.MapResult
	all := make([]ledger.Result, 0, len(fresh))
	for id, result := range fresh {
		result.ID = id
		all = append(all, result)
	}
	blocked := approvedSkipBranches(all)
	for _, id := range tests {
		result, ok := fresh[id]
		if blocked[id] {
			skipped = append(skipped, verifyfull.MapResult{Test: id,
				Reason: "recording skipped: test or subtest has an approved skip"})
			continue
		}
		if !ok || result.Status != "passed" || result.Proof != "" ||
			math.IsNaN(result.Seconds) || math.IsInf(result.Seconds, 0) ||
			result.Seconds < coldRecordingMinimumSeconds {
			skipped = append(skipped, verifyfull.MapResult{Test: id,
				Reason: "recording skipped: fresh top-level duration is below 10 seconds or unknown"})
			continue
		}
		selected = append(selected, id)
	}
	return selected, skipped
}

func parallelMapRecordings(count int, run func(int) verifyfull.MapResult) []verifyfull.MapResult {
	results := make([]verifyfull.MapResult, count)
	var workers sync.WaitGroup
	jobs := make(chan int)
	for i := 0; i < min(count, maxColdRecordings); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for index := range jobs {
				results[index] = run(index)
			}
		}()
	}
	for i := 0; i < count; i++ {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	return results
}

func recordedMapResult(id string, recorded evidence.RecordResult) verifyfull.MapResult {
	result := verifyfull.MapResult{Test: id, LedgerReason: recorded.LedgerReason,
		Recorded: recorded.Pass != nil}
	if recorded.Pass != nil && recorded.Pass.Inputs.Complete {
		result.Complete = true
		return result
	}
	if recorded.Pass != nil && recorded.Pass.Inputs.CompleteExceptDetached {
		result.Partial = true
		result.Reason = "partial: detached child; free-run syscalls and CLONE_UNTRACED are unobserved"
		return result
	}
	result.Reason = strings.Join(recorded.Refusals, "; ")
	if result.Reason == "" {
		result.Reason = "input observation and coverage are not complete"
	}
	return result
}

func mapProcessAttributes(ctx context.Context, executor verifyexec.Executor, run, image string,
	env []string) (bool, error) {
	parentStatus, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false, err
	}
	parent, err := mapAttributeFields(parentStatus)
	if err != nil {
		return false, err
	}
	for _, name := range []string{"user", "mnt", "pid"} {
		value, err := os.Readlink("/proc/self/ns/" + name)
		if err != nil {
			return false, err
		}
		parent["NS_"+name] = value
	}
	var output bytes.Buffer
	job := verifyexec.Job{RunKey: run, Name: "map process attributes", Class: "cold", Dir: image,
		Env: env, Argv: []string{"/bin/sh", "-c",
			"grep -E '^(Uid|Gid|Groups|CapInh|CapPrm|CapEff|CapBnd|CapAmb|NoNewPrivs):' " +
				"/proc/self/status; for n in user mnt pid; do " +
				"printf 'NS_%s: ' \"$n\"; readlink /proc/self/ns/\"$n\"; done"},
		CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60, Stdout: &output, Stderr: &output}
	outcome, err := executor.Run(ctx, job)
	if err != nil || outcome.ExitCode != 0 {
		return false, errors.Join(errors.New("cannot inspect map job process attributes"), err)
	}
	child, err := mapAttributeFields(output.Bytes())
	if err != nil {
		return false, err
	}
	for _, name := range []string{"user", "mnt", "pid"} {
		key := "NS_" + name
		if child[key] == "" {
			return false, errors.New("map job namespace identity is unavailable")
		}
	}
	for key, value := range parent {
		if child[key] != value {
			return false, nil
		}
	}
	return true, nil
}

func mapAttributeFields(status []byte) (map[string]string, error) {
	wanted := map[string]bool{"Uid": true, "Gid": true, "Groups": true, "CapInh": true,
		"CapPrm": true, "CapEff": true, "CapBnd": true, "CapAmb": true, "NoNewPrivs": true}
	values := map[string]string{}
	for _, line := range strings.Split(string(status), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if ok && (wanted[key] || strings.HasPrefix(key, "NS_")) {
			values[key] = strings.Join(strings.Fields(value), " ")
		}
	}
	for key := range wanted {
		if _, ok := values[key]; !ok {
			return nil, fmt.Errorf("process attribute %s is unavailable", key)
		}
	}
	return values, nil
}

func parseNoNewPrivs(status []byte) (string, error) {
	for _, line := range strings.Split(string(status), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "NoNewPrivs:" &&
			(fields[1] == "0" || fields[1] == "1") {
			return fields[1], nil
		}
	}
	return "", errors.New("NoNewPrivs state is unavailable")
}

type coldMapExecutor struct {
	inner    verifyexec.Executor
	tmp      string
	hasTmp   bool
	goTmp    string
	hasGoTmp bool
}

// mapSubmissionExecutor stops submitting jobs after the first executor refusal.
// Calls already submitted remain synchronous and are joined by the collector.
type mapSubmissionExecutor struct {
	inner verifyexec.Executor
	mu    sync.Mutex
	err   error
}

func (e *mapSubmissionExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	e.mu.Lock()
	if e.err != nil {
		err := e.err
		e.mu.Unlock()
		return verifyexec.Outcome{}, err
	}
	if err := ctx.Err(); err != nil {
		e.err = err
		e.mu.Unlock()
		return verifyexec.Outcome{}, err
	}
	e.mu.Unlock()
	outcome, err := e.inner.Run(ctx, job)
	if err == nil && outcome.CPUBudgetExceeded {
		err = errors.New("map collection exceeded its CPU budget")
	}
	if err != nil {
		e.mu.Lock()
		if e.err == nil {
			e.err = err
		}
		e.mu.Unlock()
	}
	return outcome, err
}

func (e *mapSubmissionExecutor) Err() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.err
}

func (e coldMapExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if job.Class != "cold" {
		return verifyexec.Outcome{}, errors.New("map collection job is not cold")
	}
	if err := checkRecordingTMPDIR(job.Env, e.tmp, e.hasTmp); err != nil {
		return verifyexec.Outcome{}, err
	}
	if err := checkRecordingGoTMPDIR(job.Env, e.goTmp, e.hasGoTmp); err != nil {
		return verifyexec.Outcome{}, err
	}
	if job.CPUBudgetSeconds == 0 {
		job.CPUBudgetSeconds = 7200
	}
	if job.MemoryMiB == 0 {
		job.MemoryMiB = 2048
	}
	outcome, err := e.inner.Run(ctx, job)
	if err == nil && outcome.CPUBudgetExceeded {
		return outcome, errors.New("map collection exceeded its CPU budget")
	}
	return outcome, err
}

func mapBuild(ctx context.Context, executor verifyexec.Executor, run, image string,
	env, args []string) (verifyexec.Outcome, error) {
	var output bytes.Buffer
	job := verifyexec.Job{RunKey: run, Name: "map build", Class: "cold", Dir: image,
		Env: env, Argv: args, CompilerWeight: 1, MemoryMiB: 2048,
		CPUBudgetSeconds: 7200, Stdout: &output, Stderr: &output}
	outcome, err := executor.Run(ctx, job)
	if err != nil {
		return outcome, fmt.Errorf("map build: %w", err)
	}
	return outcome, nil
}

func retainMapLedger(source, destination, expected string) error {
	if err := os.MkdirAll(destination, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	found := false
	for _, entry := range entries {
		name := entry.Name()
		if name != "entry.jsonl" && !strings.HasPrefix(name, ".entry.jsonl.environment-") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || entry.Type()&os.ModeSymlink != 0 {
			return errors.New("map entry ledger or environment is not a regular file")
		}
		input, err := os.Open(filepath.Join(source, name))
		if err != nil {
			return err
		}
		output, err := os.OpenFile(filepath.Join(destination, name),
			os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			input.Close()
			return err
		}
		hash := sha256.New()
		_, copyErr := io.Copy(io.MultiWriter(output, hash), input)
		inputErr, outputErr := input.Close(), output.Close()
		if copyErr != nil || inputErr != nil || outputErr != nil {
			return errors.Join(copyErr, inputErr, outputErr)
		}
		if name == "entry.jsonl" {
			found = true
			if hex.EncodeToString(hash.Sum(nil)) != expected {
				return errors.New("recorded entry ledger changed after the passing test")
			}
		}
	}
	if !found {
		return errors.New("recorded entry ledger is missing")
	}
	return nil
}
