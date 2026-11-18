package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

type shadowRun struct {
	run             string
	engine          *proof.Engine
	store           *evidence.Store
	tests           map[string]bool
	passes          map[string]evidence.Pass
	reasons         map[string]string
	log             *ledger.Writer
	bound           map[string]proof.TestEvidence
	replay          *shadowReplay
	replayPlan      sync.Once
	summary         []evidence.RuleSummary
	shadowed        map[string]bool
	disabled        map[proof.Rule]bool
	historyDuration time.Duration
}

func newShadowRun(root, run string, selected []selector.Test, image slot.Image,
	log *ledger.Writer, enforce, disabled map[proof.Rule]bool) (*shadowRun, error) {
	var named []string
	tests := map[string]bool{}
	for _, test := range selected {
		if strings.Contains(test.Name, "/") {
			continue
		}
		named = append(named, test.ID())
		tests[test.ID()] = true
	}
	store, err := evidence.NewStore(root)
	if err != nil {
		return nil, err
	}
	historyStarted := time.Now()
	passes, err := loadRecordedPasses(root, store, tests, "", run)
	historyDuration := time.Since(historyStarted)
	if err != nil {
		return nil, err
	}
	bound, reasons := shadowEvidence(named, passes, image, "")
	engine, err := proof.New(proof.Config{Named: named, Mode: "run", Evidence: bound,
		Enforce: enforce, Disabled: disabled})
	if err != nil {
		return nil, err
	}
	return &shadowRun{run: run, engine: engine, store: store, tests: tests,
		passes: passes, reasons: reasons, log: log, bound: bound, shadowed: map[string]bool{},
		disabled: disabled, historyDuration: historyDuration}, nil
}

// Skip persists each top-level decision before execution. Subtest-only
// requests remain fresh and never enter the top-level proof engine.
func (s *shadowRun) Skip(ctx context.Context, testID string) (string, error) {
	if !s.tests[testID] {
		return "", nil
	}
	started := time.Now()
	var replayDetail string
	forceFresh := false
	if s.replay != nil && !s.disabled[proof.EqualOutput] {
		s.replayPlan.Do(func() {
			s.replay.planWall(s.tests, s.passes, s.bound, s.engine.ProvenWithoutReplay)
		})
		outcome, detail := s.replay.consult(ctx, testID, s.passes[testID], s.bound[testID])
		replayDetail = detail
		if detail != "" {
			s.reasons[testID] = strings.Trim(s.reasons[testID]+"; "+detail, "; ")
		}
		if outcome != nil && outcome.Candidate {
			x := s.bound[testID]
			x.Replay = outcome.Replay
			s.bound[testID] = x
		}
	}
	if s.replay != nil {
		if low := s.replay.metadataShortage(); low != nil {
			forceFresh = true
			if !strings.Contains(s.reasons[testID], low.Error()) {
				s.reasons[testID] = strings.Trim(s.reasons[testID]+"; replay unavailable: "+
					low.Error(), "; ")
			}
		}
	}
	result, err := s.engine.Skip(ctx, testID)
	if err != nil {
		return "", err
	}
	if forceFresh {
		result = ""
	}
	var decisions []proof.Decision
	for _, decision := range s.engine.Decisions() {
		if decision.Test == testID {
			if forceFresh {
				decision.Enforced = false
			}
			if reason := s.reasons[testID]; reason != "" {
				decision.Detail += "; " + reason
			}
			if decision.Rule == proof.EqualOutput {
				if replayDetail == "" {
					decision.Detail += "; replay execution inputs are unavailable"
				}
			}
			decisions = append(decisions, decision)
		}
	}
	if result == "" && len(decisions) != 0 {
		record := evidence.Shadow{Schema: "tetra.verify.shadow.v1", RunID: s.run, TestID: testID,
			PreviousOutput: s.passes[testID].OutputDigest, Decisions: decisions}
		if err := s.store.WriteShadow(record); err != nil {
			return "", err
		}
		s.shadowed[testID] = true
	}
	if s.log != nil {
		raw, err := json.Marshal(decisions)
		if err != nil {
			return "", err
		}
		if err := s.log.Append(measuredShadowDecision(testID, s.passes[testID].RunID,
			string(raw), started)); err != nil {
			return "", err
		}
	}
	return result, nil
}

// loadRecordedPasses uses only terminal receipts and the exact binding saved in
// their run ledger. An evidence file alone cannot choose its own baseline.
func loadRecordedPasses(root string, store *evidence.Store, tests map[string]bool,
	onlyRun, exclude string) (map[string]evidence.Pass, error) {
	passes := make(map[string]evidence.Pass)
	dir := filepath.Join(root, ".cache/verify/runs")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return passes, nil
	}
	if err != nil {
		return nil, err
	}
	var runs []string
	for _, entry := range entries {
		id := entry.Name()
		if entry.IsDir() && id != exclude && (onlyRun == "" || id == onlyRun) {
			if _, err := runDir(root, id); err == nil {
				runs = append(runs, id)
			}
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(runs)))
	for _, run := range runs {
		path := filepath.Join(dir, run)
		summary, err := ledger.ReadSummary(path)
		receipt := summary.Receipt
		if err != nil || receipt.Run != run || receipt.Status != "passed" || !receipt.Sealed ||
			receipt.Image == "" {
			continue
		}
		events, err := summary.Events()
		if err != nil {
			continue
		}
		wanted := false
		for _, event := range events {
			wanted = wanted || (event.Kind == "recorded_pass" && tests[event.Test])
		}
		if !wanted {
			continue
		}
		// Results are needed only for a run that recorded a requested test.
		results, err := summary.Results()
		if err != nil {
			continue
		}
		fresh := map[string]bool{}
		blocked := approvedSkipBranches(results)
		for _, result := range results {
			if result.Status == "passed" && result.Proof == "" && !blocked[result.ID] {
				fresh[result.ID] = true
			}
		}
		type recordedBinding struct {
			binding evidence.Binding
			seconds float64
		}
		bindings := map[string]recordedBinding{}
		duplicates := map[string]bool{}
		environmentContracts := map[string]string{}
		for _, event := range events {
			if !tests[event.Test] || !fresh[event.Test] {
				continue
			}
			if event.Kind == "record_environment_contract" && event.Status == "checked-go-test-argv-v3" {
				if _, exists := environmentContracts[event.Test]; exists {
					duplicates[event.Test] = true
				} else {
					environmentContracts[event.Test] = event.Detail
				}
				continue
			}
			if event.Kind != "recorded_pass" {
				continue
			}
			if _, exists := bindings[event.Test]; exists {
				duplicates[event.Test] = true
				continue
			}
			var binding evidence.Binding
			if decodeJSON([]byte(event.Detail), &binding) == nil &&
				binding.Test.ID() == event.Test && binding.ImageDigest == receipt.Image &&
				binding.ImageLevel == receipt.CaptureLevel {
				bindings[event.Test] = recordedBinding{binding: binding, seconds: event.Seconds}
			}
		}
		for id, recorded := range bindings {
			if _, found := passes[id]; found || duplicates[id] {
				continue
			}
			pass, err := store.ReadPass(run, recorded.binding)
			contract := recorded.binding.Binary + ":" + recorded.binding.Environment
			if err == nil && pass.Seconds == recorded.seconds &&
				(!proof.InputsEligible(pass.Inputs, proof.EqualOutput) ||
					environmentContracts[id] == contract) {
				passes[id] = pass
			}
		}
		if len(passes) == len(tests) {
			break
		}
	}
	return passes, nil
}

func shadowEvidence(named []string, passes map[string]evidence.Pass, image slot.Image,
	anchor string) (map[string]proof.TestEvidence, map[string]string) {
	result := make(map[string]proof.TestEvidence, len(named))
	reasons := make(map[string]string, len(named))
	for _, id := range named {
		x := proof.TestEvidence{Kind: "go", Current: proof.ImageEvidence{Image: image.Digest,
			Sealed: image.Sealed, BoundToImage: image.Sealed}}
		pass, ok := passes[id]
		if !ok {
			reasons[id] = "no authenticated fresh baseline record"
			result[id] = x
			continue
		}
		run := pass.RunID
		if anchor != "" {
			run = anchor
		}
		x.Previous = proof.PreviousPass{TestID: id, RunID: run, Fresh: true, Passed: pass.Passed,
			OutputDigest: pass.OutputDigest, ImageEvidence: proof.ImageEvidence{
				Image: pass.Binding.ImageDigest, Sealed: true, BoundToImage: true,
				Binary: pass.Binding.Binary, Environment: pass.Binding.Environment,
				BuildConfiguration: pass.Binding.BuildConfiguration, Inputs: pass.Inputs}}
		reasons[id] = "baseline " + pass.RunID + ": "
		if !proof.InputsEligible(pass.Inputs, proof.EqualOutput) {
			reasons[id] += "recorded inputs are incomplete"
			if len(pass.Observation.InputReasons) != 0 {
				reasons[id] += " (" + strings.Join(pass.Observation.InputReasons, "; ") + ")"
			}
		} else if pass.Inputs.CompleteExceptDetached {
			reasons[id] += "partial: free-run syscalls and CLONE_UNTRACED are unobserved"
		} else {
			reasons[id] += "current inputs, binary and classification are not attested"
		}
		result[id] = x
	}
	return result, reasons
}

type shadowBinary struct {
	path   string
	digest string
}

// shadowTestExecutor executes the same binary whose digest was used for the
// decision. Other jobs retain their ordinary executor and arguments.
type shadowTestExecutor struct {
	inner     verifyexec.Executor
	imagePath string
	binaries  map[string]shadowBinary
}

func preparedTestArguments(binary, pattern string) []string {
	return []string{binary, "-test.paniconexit0", "-test.v=test2json", "-test.timeout=10m0s",
		"-test.count=1", "-test.run=" + pattern}
}

func (e *shadowTestExecutor) Run(ctx context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	if len(job.Argv) != 8 || job.Argv[0] != "go" || job.Argv[1] != "test" ||
		job.Argv[2] != "-json" || job.Argv[3] != "-count=1" || job.Argv[4] != "-p=1" ||
		job.Argv[5] != "-run" {
		return e.inner.Run(ctx, job)
	}
	pkg := job.Argv[7]
	binary, ok := e.binaries[pkg]
	if !ok {
		return e.inner.Run(ctx, job)
	}
	if digest, err := replayFileDigest(binary.path); err != nil || digest != binary.digest {
		return verifyexec.Outcome{}, errors.New("prepared test binary changed before execution")
	}
	job.Dir = filepath.Join(e.imagePath, strings.TrimPrefix(pkg, "./"))
	env, err := goTestEnvironment(job.Env, job.Dir)
	if err != nil {
		return verifyexec.Outcome{}, err
	}
	job.Env = env
	importPath := "tetra_language/" + strings.TrimPrefix(pkg, "./")
	args := preparedTestArguments(binary.path, job.Argv[6])
	if err := checkSelfExecArguments(args, binary.path); err != nil {
		return verifyexec.Outcome{}, err
	}
	job.Argv = append([]string{"go", "tool", "test2json", "-t", "-p", importPath}, args...)
	out, runErr := e.inner.Run(ctx, job)
	if digest, err := replayFileDigest(binary.path); err != nil || digest != binary.digest {
		return out, errors.Join(runErr, errors.New("prepared test binary changed during execution"))
	}
	return out, runErr
}

// prepare binds current facts while the image is leased. Unknown facts stay
// unknown; they never stop the requested test from running fresh.
func (s *shadowRun) prepare(ctx context.Context, req spec, image slot.Image,
	lease *reservedSlot) (*shadowTestExecutor, error) {
	inner := services.EffectiveExecutor()
	prepared := &shadowTestExecutor{inner: inner, imagePath: lease.path,
		binaries: map[string]shadowBinary{}}
	manifestFile, err := os.Open(filepath.Join(lease.path, "scripts/ci/test-exec-inputs.json"))
	if err != nil {
		return prepared, nil
	}
	manifest, err := maps.ReadScriptManifest(manifestFile)
	_ = manifestFile.Close()
	if err != nil {
		return prepared, nil
	}
	classifiers := map[string]*proof.TypedProcessClassifier{}
	classErrors := map[string]string{}
	packageLists := map[string][]byte{}
	currentClosures := map[string]closureRecord{}
	currentClosureErrors := map[string]error{}
	var workerPackages []byte
	var workerPackagesErr error
	workerPackagesListed := false
	var ids []string
	for id := range s.tests {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	base := filepath.Join(req.Root, ".cache/verify/recording", req.ID, "shadow-binaries")
	for _, id := range ids {
		pass, ok := s.passes[id]
		if !ok || !proof.InputsEligible(pass.Inputs, proof.EqualOutput) {
			continue
		}
		if !compatibleInputFingerprint(pass) {
			s.reasons[id] = "directory-lookup fingerprint predates version 2; record again"
			continue
		}
		x := s.bound[id]
		x.RecorderEnvironmentObserved =
			strings.Contains(string(pass.Observation.TestLog), "\ngetenv TETRA_TEST_ENTRY_LEDGER\n") ||
				strings.Contains(string(pass.Observation.TestLog), "\ngetenv TETRA_TEST_ENTRY_TEST\n")
		test := pass.Binding.Test
		classifier := classifiers[test.Package]
		if classifier == nil && classErrors[test.Package] == "" {
			var stdout, stderr bytes.Buffer
			out, listErr := inner.Run(ctx, verifyexec.Job{RunKey: req.ID,
				Name: test.Package + " source classification", Class: "interactive",
				Dir: lease.path, Env: jobEnvironment(req.Root, lease.number), CompilerWeight: 1,
				Argv: []string{"go", "list", "-p=1", "-deps", "-test", "-export", "-json",
					test.Package}, Stdout: &stdout, Stderr: &stderr})
			if listErr == nil && out.ExitCode == 0 {
				classifier, listErr = proof.NewTypedProcessClassifier(lease.path, stdout.Bytes())
			}
			if listErr != nil || out.ExitCode != 0 {
				classErrors[test.Package] = fmt.Sprintf("package listing: %v: %s", listErr,
					strings.TrimSpace(stderr.String()))
			} else {
				classifiers[test.Package] = classifier
				packageLists[test.Package] = append([]byte(nil), stdout.Bytes()...)
			}
		}
		if classifier == nil {
			s.reasons[id] = "classification: " + classErrors[test.Package]
			continue
		}
		classification := classifier.Classify(id)
		if !classification.Complete {
			s.reasons[id] = "classification: " + classification.Reason
			continue
		}
		x.Class, x.ClassificationKnown = classification.Class, true
		x.Deterministic = x.Class != "always"
		x.ProcessBehavior, x.ProcessClassKnown = classification.ProcessBehavior, true
		x.ProcessScanImage = image.Digest
		var contextReason string
		previousClosure, closureErr := loadRecordedClosure(req.Root, pass)
		if closureErr == nil {
			current, found := currentClosures[test.Package]
			if !found && currentClosureErrors[test.Package] == nil {
				if !workerPackagesListed {
					workerPackages, workerPackagesErr = listClosure(ctx, inner, req.ID, lease.path,
						"interactive", jobEnvironment(req.Root, lease.number),
						"./compiler/cmd/test-build-replay")
					workerPackagesListed = true
				}
				if workerPackagesErr == nil {
					current, closureErr = closureDigest(lease.path, test.Package,
						packageLists[test.Package], workerPackages)
				} else {
					closureErr = workerPackagesErr
				}
				if closureErr == nil {
					currentClosures[test.Package] = current
				} else {
					currentClosureErrors[test.Package] = closureErr
				}
			} else if !found {
				closureErr = currentClosureErrors[test.Package]
			}
			if closureErr == nil {
				x.Previous.NonCompiler, x.Current.NonCompiler = previousClosure.NonCompiler, current.NonCompiler
				x.Previous.CompilerNonGo = previousClosure.CompilerNonGo
				x.Current.CompilerNonGo = current.CompilerNonGo
			}
		}
		if closureErr != nil {
			contextReason = "; import closure: " + closureErr.Error()
		}
		x.Native, x.NativeKnown = nativeFromObservation(pass)
		if !x.NativeKnown {
			s.bound[id] = x
			s.reasons[id] = "native execution is not established by the input observation"
			continue
		}
		binary, exists := prepared.binaries[test.Package]
		if !exists {
			if err := os.MkdirAll(base, 0o700); err != nil {
				return prepared, err
			}
			binary.path = filepath.Join(base, "test-"+shortDigest(test.Package)+".test")
			err = buildRecordedTest(ctx, req, lease, test.Package, binary.path,
				jobEnvironment(req.Root, lease.number), s.log)
			if err == nil {
				binary.digest, err = replayFileDigest(binary.path)
			}
			if err != nil {
				if ctx.Err() != nil {
					return prepared, ctx.Err()
				}
				s.bound[id] = x
				s.reasons[id] = "test binary could not be prepared: " + err.Error()
				continue
			}
			prepared.binaries[test.Package] = binary
		}
		if err := checkSelfExecArguments(preparedTestArguments(binary.path, test.Name),
			binary.path); err != nil {
			s.reasons[id] = "current test invocation: " + err.Error()
			continue
		}
		x.Current.Binary = binary.digest
		env, err := currentRecordingEnvironment(req.Root, lease, test)
		if err != nil {
			s.bound[id] = x
			s.reasons[id] = "current test environment: " + err.Error()
			continue
		}
		x.Current.Environment = recordingEnvironmentDigest(env)
		x.Current.BuildConfiguration = evidence.Digest(quickRecordConfiguration())
		x.Current.Inputs, err = maps.CaptureInputs(lease.path, env, manifest, pass.Observation)
		if err != nil {
			s.reasons[id] = "current input recheck: " + err.Error()
		} else {
			s.reasons[id] = "baseline " + pass.RunID + contextReason
		}
		if pass.Inputs.CompleteExceptDetached {
			s.reasons[id] += "; partial: free-run syscalls and CLONE_UNTRACED are unobserved"
		}
		s.bound[id] = x
	}
	return prepared, nil
}

func currentRecordingEnvironment(root string, lease *reservedSlot,
	test selector.Test) (map[string]string, error) {
	return currentRecordingEnvironmentFrom(jobEnvironment(root, lease.number), lease.path, test)
}

func recordingEnvironmentDigest(env map[string]string) string {
	ordered := make([]string, 0, len(env))
	for name, value := range env {
		ordered = append(ordered, name+"="+value)
	}
	sort.Strings(ordered)
	encoded, _ := json.Marshal(ordered)
	return evidence.Digest(encoded)
}

func currentRecordingEnvironmentFrom(base []string, imagePath string,
	test selector.Test) (map[string]string, error) {
	workDir := filepath.Join(imagePath, strings.TrimPrefix(test.Package, "./"))
	env, err := goTestEnvironment(base, workDir)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(env)+2)
	for _, item := range env {
		name, value, ok := strings.Cut(item, "=")
		if !ok || name == "" {
			return nil, errors.New("invalid job environment")
		}
		if _, exists := values[name]; exists {
			return nil, errors.New("duplicate job environment variable")
		}
		values[name] = value
	}
	key := evidence.Digest([]byte(imagePath + "\x00" + test.ID()))[:12]
	values["TETRA_TEST_ENTRY_LEDGER"] = filepath.Join(imagePath, ".cache", ".r-"+key, "entry.jsonl")
	values["TETRA_TEST_ENTRY_TEST"] = test.ID()
	return values, nil
}

func nativeFromObservation(pass evidence.Pass) (bool, bool) {
	if pass.Inputs.CompleteExceptDetached && !pass.Inputs.Complete &&
		pass.Observation.CompleteExceptDetached && len(pass.Observation.DetachedChildren) != 0 {
		return true, true
	}
	if !pass.Inputs.Complete || !pass.Observation.ProcessesComplete ||
		!pass.Observation.OtherReadsComplete {
		return false, false
	}
	if pass.LedgerDigest != evidence.Digest(nil) {
		return true, true
	}
	var executions, matching int
	for _, input := range pass.Observation.ObservedInputs {
		if input.Operation != "execute" || input.Errno != 0 {
			continue
		}
		executions++
		var snapshot struct {
			Open string `json:"open"`
		}
		if decodeJSON([]byte(input.Snapshot), &snapshot) == nil &&
			strings.HasSuffix(snapshot.Open, ":"+pass.Binding.Binary) {
			matching++
		}
	}
	if matching != 1 {
		return false, false
	}
	return executions != 1, true
}

// A successful old lookup may refer to a directory; do not compare its old
// fingerprint with the current algorithm. New records carry an explicit version.
func compatibleInputFingerprint(pass evidence.Pass) bool {
	if pass.Inputs.FingerprintVersion == maps.InputFingerprintVersion {
		return true
	}
	if pass.Inputs.FingerprintVersion != 0 {
		return false
	}
	for _, input := range pass.Observation.ObservedInputs {
		if input.Operation == "lookup" && input.Errno == 0 {
			return false
		}
	}
	return true
}

type closureRecord struct {
	Schema, Image, Package, NonCompiler, CompilerNonGo string
}

type closurePackage struct {
	Dir, ImportPath, ForTest string
	Standard                 bool
	GoFiles, CgoFiles        []string
	CFiles, CXXFiles, MFiles []string
	HFiles, FFiles, SFiles   []string
	SwigFiles, SwigCXXFiles  []string
	SysoFiles, EmbedFiles    []string
	Module                   *struct{ Path, GoMod string }
}

func listClosure(ctx context.Context, executor verifyexec.Executor, run, image, class string,
	env []string, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	argv := append([]string{"go", "list", "-p=1", "-deps", "-json"}, args...)
	out, err := executor.Run(ctx, verifyexec.Job{RunKey: run, Name: "list test import closure",
		Class: class, Dir: image, Env: env, CompilerWeight: 1, Argv: argv,
		Stdout: &stdout, Stderr: &stderr})
	if err != nil || out.ExitCode != 0 {
		return nil, errors.Join(fmt.Errorf("list import closure failed: %s",
			strings.TrimSpace(stderr.String())), err)
	}
	return stdout.Bytes(), nil
}

func decodeClosure(raw []byte) ([]closurePackage, error) {
	result, err := decodeJSONObjects[closurePackage](raw)
	if err != nil {
		return nil, err
	}
	for _, pkg := range result {
		if pkg.Dir == "" || pkg.ImportPath == "" {
			return nil, errors.New("package closure has an incomplete identity")
		}
	}
	if len(result) == 0 {
		return nil, errors.New("package closure is empty")
	}
	return result, nil
}

func closureDigest(image, packageName string, tests, worker []byte) (closureRecord, error) {
	testPackages, err := decodeClosure(tests)
	if err != nil {
		return closureRecord{}, err
	}
	workerPackages, err := decodeClosure(worker)
	if err != nil {
		return closureRecord{}, err
	}
	compiler := map[string]bool{}
	for _, pkg := range workerPackages {
		name := strings.Split(pkg.ImportPath, " [")[0]
		if name == "tetra_language/compiler" || strings.HasPrefix(name, "tetra_language/compiler/") {
			compiler[name] = true
		}
	}
	nonCompiler, nonGo := map[string]string{}, map[string]string{}
	add := func(items map[string]string, key, file string) error {
		if !filepath.IsAbs(file) || filepath.Clean(file) != file {
			return fmt.Errorf("closure path is invalid: %s", file)
		}
		resolved, err := filepath.EvalSymlinks(file)
		if err != nil || resolved != file {
			return fmt.Errorf("closure path is unavailable or symbolic: %s", file)
		}
		digest, err := replayFileDigest(file)
		if err != nil {
			return err
		}
		if previous, ok := items[key]; ok && previous != digest {
			return fmt.Errorf("closure files disagree: %s", key)
		}
		items[key] = digest
		return nil
	}
	fileLists := func(pkg closurePackage) []string {
		var files []string
		for _, list := range [][]string{pkg.CgoFiles, pkg.CFiles, pkg.CXXFiles, pkg.MFiles,
			pkg.HFiles, pkg.FFiles, pkg.SFiles, pkg.SwigFiles, pkg.SwigCXXFiles,
			pkg.SysoFiles, pkg.EmbedFiles} {
			files = append(files, list...)
		}
		return files
	}
	for _, pkg := range testPackages {
		name := strings.Split(pkg.ImportPath, " [")[0]
		if pkg.Standard || strings.HasSuffix(name, ".test") {
			continue
		}
		for _, file := range pkg.GoFiles {
			if compiler[name] && !(pkg.ForTest != "" && strings.HasSuffix(file, "_test.go")) {
				continue
			}
			if !filepath.IsLocal(file) {
				return closureRecord{}, errors.New("non-local Go file in test closure")
			}
			if err := add(nonCompiler, name+":"+file, filepath.Join(pkg.Dir, file)); err != nil {
				return closureRecord{}, err
			}
		}
		if !compiler[name] {
			for _, file := range fileLists(pkg) {
				if !filepath.IsLocal(file) {
					return closureRecord{}, errors.New("non-local file in test closure")
				}
				if err := add(nonCompiler, name+":"+file, filepath.Join(pkg.Dir, file)); err != nil {
					return closureRecord{}, err
				}
			}
		}
		if pkg.Module != nil && pkg.Module.GoMod != "" {
			if err := add(nonCompiler, "module:"+pkg.Module.Path, pkg.Module.GoMod); err != nil {
				return closureRecord{}, err
			}
		}
	}
	for _, pkg := range workerPackages {
		if pkg.Standard {
			continue
		}
		for _, file := range fileLists(pkg) {
			if !filepath.IsLocal(file) {
				return closureRecord{}, errors.New("non-local compiler input")
			}
			if err := add(nonGo, pkg.ImportPath+":"+file, filepath.Join(pkg.Dir, file)); err != nil {
				return closureRecord{}, err
			}
		}
	}
	for _, file := range []string{"go.work", "go.work.sum", "go.mod", "go.sum",
		"compiler/go.mod", "compiler/go.sum", "cli/go.mod", "cli/go.sum",
		"tools/go.mod", "tools/go.sum"} {
		path := filepath.Join(image, file)
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return closureRecord{}, err
		}
		if err := add(nonCompiler, "workspace:"+file, path); err != nil {
			return closureRecord{}, err
		}
	}
	// A verifier or runner edit disables every rule until a new fresh record.
	for _, dir := range []string{"tools/cmd/verify", "tools/internal/verify"} {
		err := filepath.WalkDir(filepath.Join(image, dir), func(path string, item os.DirEntry,
			walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if item.Type()&os.ModeSymlink != 0 {
				return errors.New("symbolic verifier source is not proof eligible")
			}
			if item.IsDir() {
				return nil
			}
			info, err := item.Info()
			if err != nil || !info.Mode().IsRegular() {
				return errors.New("verifier source is not a regular file")
			}
			rel, err := filepath.Rel(image, path)
			if err != nil || !filepath.IsLocal(rel) {
				return errors.New("verifier source is outside the image")
			}
			return add(nonCompiler, "verifier:"+filepath.ToSlash(rel), path)
		})
		if err != nil {
			return closureRecord{}, err
		}
	}
	launcher := filepath.Join(image, "scripts/ci/verify")
	if err := add(nonCompiler, "verifier:scripts/ci/verify", launcher); err != nil {
		return closureRecord{}, err
	}
	fingerprint := func(items map[string]string) string {
		keys := make([]string, 0, len(items))
		for key := range items {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var output strings.Builder
		for _, key := range keys {
			fmt.Fprintf(&output, "%q %s\n", key, items[key])
		}
		return evidence.Digest([]byte(output.String()))
	}
	if len(nonCompiler) == 0 {
		return closureRecord{}, errors.New("non-compiler test closure is empty")
	}
	return closureRecord{Schema: "tetra.verify.test-closure.v1", Package: packageName,
		NonCompiler: fingerprint(nonCompiler), CompilerNonGo: fingerprint(nonGo)}, nil
}

func loadRecordedClosure(root string, pass evidence.Pass) (closureRecord, error) {
	dir, err := runDir(root, pass.RunID)
	if err != nil {
		return closureRecord{}, err
	}
	file, err := os.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return closureRecord{}, err
	}
	defer file.Close()
	seen := map[replayArtifact]bool{}
	var selected replayArtifact
	found := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var event ledger.Event
		if decodeJSON(scanner.Bytes(), &event) != nil {
			return closureRecord{}, errors.New("closure ledger is invalid")
		}
		if event.Kind == "replay_artifact" {
			var artifact replayArtifact
			if decodeJSON([]byte(event.Detail), &artifact) != nil {
				return closureRecord{}, errors.New("closure artifact record is invalid")
			}
			seen[artifact] = true
		}
		if event.Kind == "record_context" && event.Test == pass.Binding.Test.ID() {
			var artifact replayArtifact
			if found || decodeJSON([]byte(event.Detail), &artifact) != nil || !seen[artifact] {
				return closureRecord{}, errors.New("closure artifact was not recorded before use")
			}
			selected, found = artifact, true
		}
	}
	if err := scanner.Err(); err != nil {
		return closureRecord{}, err
	}
	if !found {
		return closureRecord{}, errors.New("baseline import closure is unavailable")
	}
	path, err := replayArtifactPath(dir, selected)
	if err != nil {
		return closureRecord{}, err
	}
	digest, err := replayFileDigest(path)
	if err != nil || digest != selected.SHA256 {
		return closureRecord{}, errors.New("baseline import closure changed")
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 4096 {
		return closureRecord{}, errors.New("baseline import closure is unavailable or oversized")
	}
	var record closureRecord
	if decodeJSON(raw, &record) != nil || record.Schema != "tetra.verify.test-closure.v1" ||
		record.Image != pass.Binding.ImageDigest || record.Package != pass.Binding.Test.Package ||
		len(record.NonCompiler) != 64 || len(record.CompilerNonGo) != 64 {
		return closureRecord{}, errors.New("baseline import closure is not bound to the pass")
	}
	return record, nil
}

type replayContext struct {
	environment, snapshot, arguments, runtime string
}

func replayLookupSource(image string) string {
	path := filepath.Join(image, "compiler/internal/module/loader.go")
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return ""
	}
	digest, err := replayFileDigest(path)
	if err != nil {
		return ""
	}
	return digest
}

func (r *shadowReplay) currentReplayContext(baseline replayBaseline) (replayContext, error) {
	var result replayContext
	previous, err := runDir(r.root, baseline.Run)
	if err != nil {
		return result, err
	}
	ledgerPath, err := replayArtifactPath(previous, baseline.Ledger)
	if err != nil {
		return result, err
	}
	sep := strings.LastIndex(baseline.Test, "/")
	if sep < 2 {
		return result, errors.New("recorded test package is invalid")
	}
	workDir := filepath.Join(r.imagePath, strings.TrimPrefix(baseline.Test[:sep], "./"))
	env, err := goTestEnvironment(r.env, workDir)
	if err != nil {
		return result, err
	}
	sort.Strings(env)
	encoded, _ := json.Marshal(env)
	result.environment = evidence.Digest(encoded)
	snapshots := map[string]bool{}
	for _, artifact := range baseline.Environments {
		path, err := replayArtifactPath(previous, artifact)
		if err != nil {
			return replayContext{}, err
		}
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) > 4<<20 || evidence.Digest(raw) != artifact.SHA256 {
			return replayContext{}, errors.New("recorded environment snapshot changed")
		}
		var snapshot struct {
			Schema string   `json:"schema"`
			Values []string `json:"values"`
		}
		if decodeJSON(raw, &snapshot) != nil || snapshot.Schema != "tetra.test.environment.v1" {
			return replayContext{}, errors.New("recorded environment snapshot is invalid")
		}
		sort.Strings(snapshot.Values)
		values, _ := json.Marshal(snapshot.Values)
		if !bytes.Equal(values, encoded) {
			return replayContext{}, fmt.Errorf("recorded and current job environments differ: %s",
				strings.Join(replayEnvironmentDifferences(snapshot.Values, env), ", "))
		}
		snapshots[artifact.SHA256] = true
	}
	file, err := os.Open(ledgerPath)
	if err != nil {
		return replayContext{}, err
	}
	defer file.Close()
	found := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 64<<20)
	for scanner.Scan() {
		var entry struct {
			Test        string `json:"test"`
			Environment string `json:"env_digest"`
			Runtime     string `json:"runtime_digest"`
			Build       *struct {
				ProcessArgs []string `json:"process_args"`
				Environment *struct {
					Digest string `json:"digest"`
				} `json:"environment_snapshot"`
			} `json:"build"`
		}
		if decodeJSON(scanner.Bytes(), &entry) != nil || entry.Test != baseline.Test ||
			entry.Environment != result.environment || entry.Build == nil ||
			entry.Build.Environment == nil || !snapshots[entry.Build.Environment.Digest] ||
			entry.Runtime == "" || len(entry.Build.ProcessArgs) == 0 {
			return replayContext{}, errors.New("compiler entry context differs from the current job")
		}
		if err := checkSelfExecArguments(entry.Build.ProcessArgs, ""); err != nil {
			return replayContext{}, fmt.Errorf("replay: %w", err)
		}
		args, _ := json.Marshal(entry.Build.ProcessArgs)
		arguments := evidence.Digest(args)
		if found && (result.arguments != arguments || result.runtime != entry.Runtime ||
			result.snapshot != entry.Build.Environment.Digest) {
			return replayContext{}, errors.New("compiler entries have different process contexts")
		}
		result.arguments, result.runtime, result.snapshot = arguments, entry.Runtime,
			entry.Build.Environment.Digest
		found = true
	}
	if err := scanner.Err(); err != nil {
		return replayContext{}, err
	}
	if !found {
		return replayContext{}, errors.New("compiler entry context is empty")
	}
	return result, nil
}

func replayEnvironmentDifferences(recorded, current []string) []string {
	before := make(map[string]string, len(recorded))
	for _, assignment := range recorded {
		name, value, _ := strings.Cut(assignment, "=")
		before[name] = value
	}
	var changed []string
	for _, assignment := range current {
		name, value, _ := strings.Cut(assignment, "=")
		old, found := before[name]
		if !found || old != value {
			changed = append(changed, name)
		}
		delete(before, name)
	}
	for name := range before {
		changed = append(changed, name)
	}
	sort.Strings(changed)
	if len(changed) == 0 {
		return []string{"duplicate or invalid entries"}
	}
	return changed
}

func (s *shadowRun) compare(results []ledger.Result, complete bool, log *ledger.Writer) error {
	byID := map[string]ledger.Result{}
	blocked := approvedSkipBranches(results)
	for _, result := range results {
		byID[result.ID] = result
	}
	var comparisons []evidence.ShadowComparison
	for id := range s.tests {
		result := byID[id]
		if !s.shadowed[id] || result.Status == "skipped" || blocked[id] {
			continue
		}
		fresh := evidence.FreshResult{Completed: complete &&
			(result.Status == "passed" || result.Status == "failed"),
			Passed: complete && result.Status == "passed", Seconds: result.Seconds}
		if _, err := s.store.CompareShadow(s.run, id, fresh); err != nil {
			return err
		}
		comparison, err := s.store.ReadComparison(s.run, id)
		if err != nil {
			return err
		}
		comparisons = append(comparisons, comparison)
	}
	if len(comparisons) == 0 {
		return nil
	}
	summary, err := evidence.Summarize(comparisons)
	if err != nil {
		return err
	}
	s.summary = summary
	raw, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	event := ledger.Event{Time: time.Now(), Kind: "shadow_comparison", Detail: string(raw)}
	if err := log.Append(event); err != nil {
		return fmt.Errorf("write shadow comparison: %w", err)
	}
	return nil
}

func shadowSummaryLines(summary []evidence.RuleSummary) []string {
	lines := make([]string, 0, len(summary))
	for _, rule := range summary {
		differences := fmt.Sprint(rule.Differences)
		if rule.Compared == 0 {
			differences = "not compared"
		}
		lines = append(lines, fmt.Sprintf("shadow %s: %d candidates, %d compared, differences: %s",
			rule.Rule, rule.Candidates, rule.Compared, differences))
	}
	return lines
}

func shadowComplete(r *ledger.Receipt) bool {
	if r.Status != "passed" && r.Status != "failed" {
		return false
	}
	for _, result := range r.Results {
		if result.Status != "passed" && result.Status != "failed" && result.Status != "approved-skip" &&
			(result.Status != "skipped" || result.Proof == "") {
			return false
		}
	}
	return true
}

// shadowReplay owns only diagnostic replay. It never enables a proof rule.
type shadowReplay struct {
	setupMu                     sync.Mutex
	historyOnce                 sync.Once
	history                     replayHistory
	historyDuration             time.Duration
	historyWalked               bool
	consultDuration             time.Duration
	consultCount                int
	root, run, imagePath, class string
	image                       slot.Image
	env                         []string
	executor                    verifyexec.Executor
	log                         *ledger.Writer
	worker, workerDigest        string
	goBuilder, modules          string
	moduleID, moduleDigest      string
	sandbox, sandboxDigest      string
	moduleErr                   error
	strictCost                  bool
	useLeasedModules            bool
	// declined names the replays that would not shorten the answer, with the reason.
	declined map[string]string
}

func (r *shadowReplay) metadataShortage() *slot.MetadataHeadroomError {
	r.setupMu.Lock()
	defer r.setupMu.Unlock()
	var low *slot.MetadataHeadroomError
	if errors.As(r.moduleErr, &low) {
		return low
	}
	return nil
}

// replayReadiness is what a consult knows before it decides: whether the replay inputs are
// bound, and the last fresh test time and replay time. The cost excludes the worker build.
type replayReadiness struct {
	baseline      replayBaseline
	err           error
	ready         bool
	reason        string
	cost, seconds float64
}

func (r *shadowReplay) readiness(test string, pass evidence.Pass,
	facts proof.TestEvidence) replayReadiness {
	baseline, err := loadReplayBaseline(r.root, pass)
	ready := err == nil && r.log != nil && r.executor != nil && r.image.Sealed
	var inputReason string
	if facts.Previous.NonCompiler == "" || facts.Current.NonCompiler == "" ||
		facts.Previous.CompilerNonGo == "" || facts.Current.CompilerNonGo == "" {
		ready = false
		inputReason = "test import closure is unavailable"
	} else if facts.Previous.NonCompiler != facts.Current.NonCompiler ||
		facts.Previous.CompilerNonGo != facts.Current.CompilerNonGo ||
		!proof.InputsEligible(facts.Previous.Inputs, proof.EqualOutput) ||
		!proof.InputsEligible(facts.Current.Inputs, proof.EqualOutput) ||
		facts.Previous.Inputs.Digest != facts.Current.Inputs.Digest {
		ready = false
		inputReason = "test input or import closure changed or is incomplete"
	}
	if !facts.ProcessClassKnown || facts.ProcessScanImage != r.image.Digest {
		ready = false
		inputReason = strings.Trim(inputReason+"; process classification is unavailable", "; ")
	} else if facts.ProcessBehavior {
		ready = false
		inputReason = strings.Trim(inputReason+"; reached code reads process behavior", "; ")
	}
	state := replayReadiness{baseline: baseline, err: err, ready: ready, reason: inputReason}
	if ready {
		r.historyOnce.Do(func() {
			started := time.Now()
			r.history = readReplayHistory(r.root, r.run)
			r.historyDuration = time.Since(started)
			r.historyWalked = true
			if r.log != nil {
				_ = r.log.Append(ledger.TimedEvent{Time: started, Kind: "replay_history_walk",
					Seconds: r.historyDuration.Seconds()})
			}
		})
		state.cost, state.seconds = r.history.cost[test], r.history.fresh[test]
	}
	return state
}

func (r *shadowReplay) consult(ctx context.Context, test string,
	pass evidence.Pass, facts proof.TestEvidence) (*proof.VerdictOutcome, string) {
	consultStarted := time.Now()
	state := r.readiness(test, pass, facts)
	baseline, err, ready, inputReason := state.baseline, state.err, state.ready, state.reason
	cost, seconds := state.cost, state.seconds
	if ready {
		r.setupMu.Lock()
		needsWorker := r.worker == ""
		r.setupMu.Unlock()
		if cost > 0 && needsWorker {
			cost += r.history.worker
		}
		if r.strictCost && cost <= 0 {
			ready = false
			inputReason = strings.Trim(inputReason+"; expected replay time is not measured", "; ")
		}
	} else {
		inputReason = strings.Trim(
			inputReason+"; replay times were not looked up because replay is not ready", "; ",
		)
	}
	decision := proof.ConsultReplay(seconds, cost, ready)
	if reason := r.declined[test]; reason != "" && decision.Consult {
		decision.Consult, decision.Reason = false, reason
	}
	if err != nil {
		decision.Reason += ": " + err.Error()
	}
	if inputReason != "" {
		decision.Reason += "; " + inputReason
	}
	var logErr error
	if raw, encodeErr := json.Marshal(decision); encodeErr == nil && r.log != nil {
		logErr = r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_consult", Test: test,
			Seconds: time.Since(consultStarted).Seconds(), Detail: string(raw)})
	}
	r.setupMu.Lock()
	r.consultDuration += time.Since(consultStarted)
	r.consultCount++
	r.setupMu.Unlock()
	if logErr != nil {
		return nil, "replay consult ledger failed: " + logErr.Error()
	}
	if !decision.Consult {
		return nil, fmt.Sprintf("replay not consulted: %s (test %.3fs, replay %.3fs)",
			decision.Reason, decision.TestSeconds, decision.ReplaySeconds)
	}
	started := time.Now()
	outcome, replayErr := r.execute(ctx, test, baseline, facts)
	if replayErr != nil {
		return nil, "replay failed: " + replayErr.Error()
	}
	detail := fmt.Sprintf("replay verdict %s (%d builds, %d changed, candidate %t; "+
		"test %.3fs, expected replay %.3fs, actual replay %.3fs): %s", outcome.ReportedStatus,
		outcome.Entries, outcome.Changed, outcome.Candidate, seconds, cost,
		time.Since(started).Seconds(), outcome.Reason)
	if !outcome.Candidate {
		detail += "; " + replayProcessReason(r.image.Digest, facts)
	}
	return &outcome, detail
}

func replayProcessReason(image string, facts proof.TestEvidence) string {
	if !facts.ProcessClassKnown || facts.ProcessScanImage != image {
		return "cache and profile: per-test source classification is unavailable"
	}
	if facts.ProcessBehavior {
		return "cache and profile: reached code reads process behavior"
	}
	return "cache and profile: no reached process-behavior read found"
}

func loadReplayBaseline(root string, pass evidence.Pass) (replayBaseline, error) {
	var baseline replayBaseline
	if pass.RunID == "" || !pass.Passed {
		return baseline, errors.New("no recorded pass")
	}
	dir, err := runDir(root, pass.RunID)
	if err != nil {
		return baseline, err
	}
	f, err := os.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		return baseline, err
	}
	defer f.Close()
	recorded := map[replayArtifact]bool{}
	found := false
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var event ledger.Event
		if decodeJSON(scanner.Bytes(), &event) != nil {
			return replayBaseline{}, errors.New("baseline ledger is invalid")
		}
		if event.Kind == "replay_artifact" {
			var artifact replayArtifact
			if decodeJSON([]byte(event.Detail), &artifact) != nil {
				return replayBaseline{}, errors.New("invalid replay artifact record")
			}
			recorded[artifact] = true
		}
		if event.Kind != "replay_baseline" || event.Test != pass.Binding.Test.ID() {
			continue
		}
		if found || decodeJSON([]byte(event.Detail), &baseline) != nil {
			return replayBaseline{}, errors.New("invalid or duplicate replay baseline")
		}
		if baseline.Schema != "tetra.verify.replay-baseline.v1" || baseline.Run != pass.RunID ||
			baseline.Test != event.Test ||
			baseline.RecordedImage != pass.Binding.ImageDigest ||
			baseline.Ledger.SHA256 != pass.LedgerDigest ||
			!strings.HasPrefix(baseline.Image, "sha256:") {
			return replayBaseline{}, errors.New("replay baseline binding differs from the pass")
		}
		artifacts := append([]replayArtifact{baseline.Ledger, baseline.Validator, baseline.Validation},
			baseline.Environments...)
		for _, artifact := range artifacts {
			if !recorded[artifact] {
				return replayBaseline{}, errors.New("replay artifact was not recorded before use")
			}
			path, err := replayArtifactPath(dir, artifact)
			if err != nil {
				return replayBaseline{}, err
			}
			digest, err := replayFileDigest(path)
			if err != nil || digest != artifact.SHA256 {
				return replayBaseline{}, errors.Join(errors.New("replay artifact changed"), err)
			}
		}
		found = true
	}
	if err := scanner.Err(); err != nil {
		return replayBaseline{}, err
	}
	if !found {
		return replayBaseline{}, errors.New("no validated replay baseline")
	}
	return baseline, nil
}

func replayArtifactPath(runDir string, artifact replayArtifact) (string, error) {
	rel := filepath.FromSlash(artifact.Path)
	if !filepath.IsLocal(rel) || !strings.HasPrefix(rel, "replay"+string(filepath.Separator)) {
		return "", errors.New("replay artifact path is outside the run")
	}
	path := filepath.Join(runDir, rel)
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return "", errors.Join(errors.New("replay artifact path is unavailable or symbolic"), err)
	}
	return path, nil
}

// replayFreshSeconds uses terminal fresh results, never the duration of the
// subsequent traced recording. Unknown durations do not use older values.
func replayFreshSeconds(root, current, test string) float64 {
	dir := filepath.Join(root, ".cache/verify/runs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for i := len(entries) - 1; i >= 0; i-- {
		id := entries[i].Name()
		if !entries[i].IsDir() || id == current {
			continue
		}
		runPath, err := runDir(root, id)
		if err != nil {
			continue
		}
		summary, err := ledger.ReadSummary(runPath)
		receipt := summary.Receipt
		if err != nil || receipt.Run != id || !receipt.Sealed ||
			(receipt.Status != "passed" && receipt.Status != "failed") {
			continue
		}
		if receipt.CheckClass != "quick" && !summary.FullResult {
			continue
		}
		results, err := summary.Results()
		if err != nil {
			continue
		}
		var found bool
		var seconds float64
		for _, result := range results {
			if result.ID != test || result.Proof != "" ||
				(result.Status != "passed" && result.Status != "failed") {
				continue
			}
			if found {
				return 0
			}
			found, seconds = true, result.Seconds
		}
		if found {
			if seconds <= 0 || math.IsNaN(seconds) || math.IsInf(seconds, 0) {
				return 0
			}
			return seconds
		}
	}
	return 0
}

func replayMeasuredCost(root, current, test string) float64 {
	dir := filepath.Join(root, ".cache/verify/runs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for i := len(entries) - 1; i >= 0; i-- {
		id := entries[i].Name()
		if !entries[i].IsDir() || id == current {
			continue
		}
		runPath, err := runDir(root, id)
		if err != nil {
			continue
		}
		summary, err := ledger.ReadSummary(runPath)
		receipt := summary.Receipt
		if err != nil || receipt.Run != id || receipt.Status != "passed" || !receipt.Sealed {
			continue
		}
		events, err := summary.Events()
		if err != nil {
			continue
		}
		cost, estimate := 0.0, 0.0
		for _, event := range events {
			if event.Kind == "replay_measurement" &&
				event.Detail == "worker-excluded-v1" &&
				event.Test == test && event.Status == "passed" && event.Seconds > 0 &&
				!math.IsNaN(event.Seconds) && !math.IsInf(event.Seconds, 0) {
				cost = event.Seconds
			}
			if event.Kind == "replay_estimate" && event.Detail == "baseline-validation-v1" &&
				event.Test == test && event.Status == "passed" && event.Seconds > 0 &&
				!math.IsNaN(event.Seconds) && !math.IsInf(event.Seconds, 0) {
				estimate = event.Seconds
			}
		}
		if cost > 0 {
			return cost
		}
		if estimate > 0 {
			return estimate
		}
	}
	return 0
}

func replayWorkerMeasuredCost(root, current string) float64 {
	dir := filepath.Join(root, ".cache/verify/runs")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for i := len(entries) - 1; i >= 0; i-- {
		id := entries[i].Name()
		if !entries[i].IsDir() || id == current {
			continue
		}
		runPath, err := runDir(root, id)
		if err != nil {
			continue
		}
		summary, err := ledger.ReadSummary(runPath)
		receipt := summary.Receipt
		if err != nil || receipt.Run != id || receipt.Status != "passed" || !receipt.Sealed {
			continue
		}
		events, err := summary.Events()
		if err != nil {
			continue
		}
		var cost float64
		for _, event := range events {
			if event.Kind == "replay_worker" && event.Status == "passed" && event.Seconds > 0 &&
				!math.IsNaN(event.Seconds) && !math.IsInf(event.Seconds, 0) {
				cost = event.Seconds
			}
		}
		if cost > 0 {
			return cost
		}
	}
	return 0
}

func (r *shadowReplay) moduleCache(ctx context.Context) (string, error) {
	cacheRoot := filepath.Join(r.root, ".cache")
	source, _ := recordingEnvironmentValue(r.env, "GOMODCACHE")
	if source == "" {
		goPath, _ := recordingEnvironmentValue(r.env, "GOPATH")
		if paths := filepath.SplitList(goPath); len(paths) != 0 {
			source = filepath.Join(paths[0], "pkg", "mod")
		}
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil || !filepath.IsAbs(resolved) {
		return "", errors.New("Go module cache is unavailable")
	}
	if r.useLeasedModules {
		expected := filepath.Join(r.imagePath, ".cache", "gomodcache")
		if resolved != expected || requireReadOnlySubvolume(ctx, resolved) != nil {
			return "", errors.New("leased replay module cache is not sealed")
		}
		if r.moduleID == "" {
			id, idErr := slot.Identity(ctx, resolved)
			digest, hashErr := slot.Hash(ctx, resolved, nil)
			if idErr != nil || hashErr != nil {
				return "", errors.Join(idErr, hashErr)
			}
			r.modules, r.moduleID, r.moduleDigest = resolved, id, digest
		}
		return resolved, nil
	}
	inside := func(root, path string) bool {
		rel, err := filepath.Rel(root, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
	}
	if inside(cacheRoot, resolved) && !inside(r.imagePath, resolved) {
		return resolved, nil
	}
	dir := filepath.Join(cacheRoot, "verify", "replay-modules")
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil || parent != filepath.Dir(dir) {
		return "", errors.Join(errors.New("replay cache parent is symbolic"), err)
	}
	lock, err := os.OpenFile(dir+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return "", err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if info, err := os.Lstat(dir); err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("replay module cache is not a real directory")
		}
		return dir, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	temp, err := os.MkdirTemp(filepath.Dir(dir), "replay-modules-")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "cp", "-a", "--reflink=always", "--", resolved+"/.", temp)
	if output, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("seed replay module cache: %w: %s", err, output)
	}
	if err := os.Rename(temp, dir); err != nil {
		return "", err
	}
	return dir, nil
}

func (r *shadowReplay) sealReplayModules(ctx context.Context, recorder *replayRecorder,
	source string) (string, error) {
	if r.moduleErr != nil {
		return "", r.moduleErr
	}
	if r.moduleID != "" {
		id, err := slot.Identity(ctx, r.modules)
		if err != nil || id != r.moduleID || requireReadOnlySubvolume(ctx, r.modules) != nil {
			return "", errors.New("sealed replay module cache changed")
		}
		return r.modules, nil
	}
	modules := filepath.Join(recorder.runDir, "replay", "sealed-modules")
	seal := func() error {
		if err := requireImageHeadroom(ctx, r.root, filepath.Dir(modules)); err != nil {
			return err
		}
		if err := fullCommand(ctx, "btrfs", "subvolume", "create", modules); err != nil {
			return err
		}
		if err := fullCommand(ctx, "cp", "-a", "--reflink=always", "--", source+"/.",
			modules); err != nil {
			return err
		}
		toolchain := filepath.Join(modules, ".verify-toolchain")
		if err := fullCommand(ctx, "cp", "-a", "--reflink=always", "--", runtime.GOROOT(),
			toolchain); err != nil {
			return err
		}
		if err := fullCommand(ctx, "btrfs", "property", "set", "-ts", modules, "ro", "true"); err != nil {
			return err
		}
		if err := verifyFullToolchain(ctx, toolchain, filepath.Join(modules, fullToolchainArchive),
			fullToolchainArchiveSHA256); err != nil {
			return err
		}
		if err := requireReadOnlySubvolume(ctx, modules); err != nil {
			return err
		}
		id, err := slot.Identity(ctx, modules)
		if err != nil {
			return err
		}
		digest, err := slot.Hash(ctx, modules, nil)
		if err != nil {
			return err
		}
		detail, _ := json.Marshal(struct {
			Identity string `json:"subvolume_identity"`
			Digest   string `json:"content_sha256"`
		}{id, digest})
		if err := r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_modules",
			Status: "sealed", Detail: string(detail)}); err != nil {
			return err
		}
		r.modules, r.moduleID, r.moduleDigest = modules, id, digest
		return nil
	}
	if err := seal(); err != nil {
		r.moduleErr = fmt.Errorf("seal replay modules: %w", err)
		return "", r.moduleErr
	}
	return modules, nil
}

func (r *shadowReplay) ensureWorker(ctx context.Context, recorder *replayRecorder,
	modules string, inputCost time.Duration) (time.Duration, error) {
	if r.worker != "" {
		digest, err := replayFileDigest(r.worker)
		if err != nil || digest != r.workerDigest || modules != r.modules {
			return 0, errors.New("recorded replay worker or module cache changed")
		}
		if r.sandbox != "" {
			if digest, err := replayFileDigest(r.sandbox); err != nil || digest != r.sandboxDigest {
				return 0, errors.New("recorded replay sandbox changed")
			}
		}
		return 0, nil
	}
	if runtime.Version() != "go1.26.5-X:nodwarf5" || runtime.GOOS != "linux" ||
		runtime.GOARCH != "amd64" {
		return 0, errors.New("replay worker requires the pinned Go toolchain")
	}
	started := time.Now()
	goRoot := runtime.GOROOT()
	if r.moduleID != "" {
		goRoot = filepath.Join(modules, ".verify-toolchain")
	}
	goBinary := filepath.Join(goRoot, "bin", "go")
	goDigest, err := replayFileDigest(goBinary)
	if err != nil {
		return 0, errors.New("pinned Go builder digest is unavailable")
	}
	worker := filepath.Join(recorder.runDir, "replay", "compiler-worker")
	var base []string
	for _, item := range r.env {
		name, _, _ := strings.Cut(item, "=")
		if name == "PATH" || name == "HOME" || name == "TMPDIR" ||
			name == "GOCACHE" || name == "GOTMPDIR" {
			base = append(base, item)
		}
	}
	env := envWith(base, map[string]string{"GOMODCACHE": modules,
		"GOWORK": filepath.Join(r.imagePath, "go.work"), "GOTOOLCHAIN": "local",
		"GOEXPERIMENT": "nodwarf5", "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": "amd64",
		"GOAMD64": "v1", "GOPROXY": "off", "GOSUMDB": "off", "GOFLAGS": "-buildvcs=false",
		"GOENV": "off", "GOTELEMETRY": "off", "GOROOT": goRoot})
	output, err := os.OpenFile(filepath.Join(recorder.runDir, "replay", "worker-build.log"),
		os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	out, runErr := r.executor.Run(ctx, verifyexec.Job{RunKey: r.run, Name: "build replay worker",
		Class: r.class, Dir: r.imagePath, Env: env, CompilerWeight: 1, MemoryMiB: 2048,
		CPUBudgetSeconds: 7200, Stdout: output, Stderr: output,
		Argv: []string{goBinary, "build", "-p=1", "-mod=readonly", "-o", worker,
			"./compiler/cmd/test-build-replay"}})
	closeErr := output.Close()
	if runErr != nil || closeErr != nil || out.ExitCode != 0 || out.CPUBudgetExceeded {
		return 0, errors.Join(errors.New("build replay worker failed"), runErr, closeErr)
	}
	digest, err := replayFileDigest(worker)
	if err != nil {
		return 0, errors.New("built replay worker digest is unavailable")
	}
	if after, err := replayFileDigest(goBinary); err != nil || after != goDigest {
		return 0, errors.New("Go builder changed during the worker build")
	}
	if _, err := recorder.artifact(worker, digest, ""); err != nil {
		return 0, err
	}
	path, _ := recordingEnvironmentValue(r.env, "PATH")
	sandbox, err := execToolPath("bwrap", path)
	if err != nil {
		return 0, errors.New("replay sandbox is unavailable")
	}
	sandbox, err = filepath.EvalSymlinks(sandbox)
	if err != nil {
		return 0, errors.New("replay sandbox path is unavailable")
	}
	sandboxDigest, err := replayFileDigest(sandbox)
	if err != nil {
		return 0, errors.New("replay sandbox digest is unavailable")
	}
	instruments, _ := json.Marshal(struct {
		Worker  string `json:"tracer_sha256"`
		Sandbox string `json:"sandbox_sha256"`
	}{digest, sandboxDigest})
	if err := r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_instruments",
		Status: "recorded", Detail: string(instruments)}); err != nil {
		return 0, err
	}
	duration := time.Since(started) + inputCost
	detail, _ := json.Marshal(struct {
		Worker  string `json:"worker_sha256"`
		Builder string `json:"go_builder_sha256"`
	}{digest, goDigest})
	if err := r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_worker", Status: "passed",
		Seconds: duration.Seconds(), Detail: string(detail)}); err != nil {
		return 0, err
	}
	r.worker, r.workerDigest, r.goBuilder, r.modules = worker, digest, goDigest, modules
	r.sandbox, r.sandboxDigest = sandbox, sandboxDigest
	return duration, nil
}

func (r *shadowReplay) execute(ctx context.Context, test string,
	baseline replayBaseline, facts proof.TestEvidence) (proof.VerdictOutcome, error) {
	var empty proof.VerdictOutcome
	started := time.Now()
	runPath, err := runDir(r.root, r.run)
	if err != nil {
		return empty, err
	}
	previous, err := runDir(r.root, baseline.Run)
	if err != nil {
		return empty, err
	}
	validator, err := replayArtifactPath(previous, baseline.Validator)
	if err != nil {
		return empty, err
	}
	entry, err := replayArtifactPath(previous, baseline.Ledger)
	if err != nil {
		return empty, err
	}
	validation, err := replayArtifactPath(previous, baseline.Validation)
	if err != nil {
		return empty, err
	}
	dir := filepath.Join(runPath, "replay", "consult-"+shortDigest(test))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return empty, err
	}
	for _, name := range []string{"GOCACHE", "GOTMPDIR"} {
		path, present := recordingEnvironmentValue(r.env, name)
		if !present || !filepath.IsAbs(path) {
			return empty, fmt.Errorf("%s is not an absolute cache directory", name)
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			return empty, err
		}
	}
	request := filepath.Join(dir, "tests.txt")
	requestData := []byte(test + "\n")
	file, err := os.OpenFile(request, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return empty, err
	}
	_, writeErr := file.Write(requestData)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return empty, err
	}
	recorder := replayRecorder{run: r.run, runDir: runPath, imagePath: r.imagePath,
		class: r.class, image: r.image, env: r.env, executor: r.executor, log: r.log}
	if _, err := recorder.artifact(request, evidence.Digest(requestData), test); err != nil {
		return empty, err
	}
	if err := recorder.identifyImage(ctx); err != nil {
		return empty, err
	}
	modules, workerCost, err := r.prepareReplayWorker(ctx, &recorder)
	if err != nil {
		return empty, err
	}
	recorder.env = envWith(r.env, map[string]string{"GOMODCACHE": modules})
	verdict := filepath.Join(dir, "verdict.json")
	err = recorder.runJob(ctx, "replay build", []string{validator, "-replay-validated",
		"-ledger", entry, "-validation-record", validation, "-baseline-image-id", baseline.Image,
		"-validator-id", baseline.Validator.SHA256, "-image-root", r.imagePath,
		"-image-id", recorder.fullImage, "-tests-file", request, "-work-dir", dir,
		"-verdict-record", verdict, "-workers", "1", "-worker-binary", r.worker,
		"-worker-digest", r.workerDigest, "-go-builder-digest", r.goBuilder},
		filepath.Join(dir, "replay.log"))
	if err != nil {
		return empty, err
	}
	if r.moduleID != "" {
		r.setupMu.Lock()
		if _, err := r.sealReplayModules(ctx, &recorder, modules); err != nil {
			r.setupMu.Unlock()
			return empty, err
		}
		r.setupMu.Unlock()
	}
	if r.sandbox != "" {
		if digest, err := replayFileDigest(r.sandbox); err != nil || digest != r.sandboxDigest {
			return empty, errors.New("replay sandbox changed during use")
		}
	}
	digest, err := replayFileDigest(verdict)
	if err != nil {
		return empty, err
	}
	if _, err := recorder.artifact(verdict, digest, test); err != nil {
		return empty, err
	}
	v, err := os.Open(verdict)
	if err != nil {
		return empty, err
	}
	defer v.Close()
	validationFile, err := os.Open(validation)
	if err != nil {
		return empty, err
	}
	defer validationFile.Close()
	entryFile, err := os.Open(entry)
	if err != nil {
		return empty, err
	}
	defer entryFile.Close()
	contextFacts, contextErr := r.currentReplayContext(baseline)
	nonCompiler := proof.InputsEligible(facts.Previous.Inputs, proof.EqualOutput) &&
		proof.InputsEligible(facts.Current.Inputs, proof.EqualOutput) &&
		facts.Previous.Inputs.Digest == facts.Current.Inputs.Digest &&
		facts.Previous.NonCompiler != "" && facts.Previous.NonCompiler == facts.Current.NonCompiler &&
		facts.Previous.CompilerNonGo != "" &&
		facts.Previous.CompilerNonGo == facts.Current.CompilerNonGo
	outcome, err := proof.ReadBuildVerdict(v, validationFile, entryFile, proof.VerdictBinding{
		TestID: test, LedgerDigest: baseline.Ledger.SHA256, ValidationDigest: baseline.Validation.SHA256,
		VerdictDigest: digest, BaselineImage: baseline.Image, CurrentImage: recorder.fullImage,
		Validator: baseline.Validator.SHA256, RequestedTests: []string{test},
		CurrentWorker: r.workerDigest, GoBuilder: r.goBuilder,
		LookupSourceDigest: replayLookupSource(r.imagePath),
		EnvironmentDigest:  contextFacts.environment, EnvironmentSnapshot: contextFacts.snapshot,
		ArgumentsDigest: contextFacts.arguments, RuntimeDigest: contextFacts.runtime,
		Attestation: proof.VerdictAttestation{LedgerOrigin: true, ValidationOrigin: true,
			VerdictOrigin: true, ImageLease: true, TestAttribution: true, WorkerProvenance: true,
			ToolchainAndModules: r.moduleID != "" && r.moduleDigest != "",
			Instruments:         r.sandbox != "" && r.sandboxDigest != "",
			WholeEnvironment:    contextErr == nil, NonCompilerInputs: nonCompiler,
			CacheAndProfile: facts.ProcessClassKnown && !facts.ProcessBehavior &&
				facts.ProcessScanImage == r.image.Digest},
	})
	if err != nil {
		return empty, err
	}
	if contextErr != nil {
		outcome.Reason = strings.Trim(outcome.Reason+"; whole environment: "+contextErr.Error(), "; ")
	}
	if !nonCompiler {
		outcome.Reason = strings.Trim(outcome.Reason+"; non-compiler inputs are not unchanged", "; ")
	}
	if err := r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_measurement", Test: test,
		Status: "passed", Detail: "worker-excluded-v1",
		Seconds: time.Since(started).Seconds() - workerCost.Seconds()}); err != nil {
		return empty, err
	}
	return outcome, nil
}

func (r *shadowReplay) prepareReplayWorker(ctx context.Context, recorder *replayRecorder) (
	string, time.Duration, error) {
	r.setupMu.Lock()
	defer r.setupMu.Unlock()
	started := time.Now()
	modules, err := r.moduleCache(ctx)
	if err != nil {
		return "", 0, err
	}
	if r.worker == "" || r.moduleID != "" {
		modules, err = r.sealReplayModules(ctx, recorder, modules)
		if err != nil {
			return "", 0, err
		}
	}
	cost, err := r.ensureWorker(ctx, recorder, modules, time.Since(started))
	return modules, cost, err
}
