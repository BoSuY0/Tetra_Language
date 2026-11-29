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
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/slot"
)

type measuredExecutor struct {
	inner                     verifyexec.Executor
	last                      verifyexec.Outcome
	tmp                       string
	hasTmp                    bool
	goTmp                     string
	hasGoTmp                  bool
	capture                   func(verifyexec.Job) error
	captureErr                error
	binary, tracer, tracePath string
}

var errSelfExecInitialArgs = errors.New("test initial arguments violate self-exec invariant")

func checkSelfExecArguments(args []string, binary string) error {
	if len(args) == 0 || args[0] == "" || (binary != "" && args[0] != binary) {
		return errSelfExecInitialArgs
	}
	for _, arg := range args {
		if arg == "--" {
			return errSelfExecInitialArgs
		}
	}
	return nil
}

func checkRecordingArguments(args []string, binary, tracer, tracePath string) error {
	if binary == "" || len(args) == 0 {
		return errSelfExecInitialArgs
	}
	if args[0] != binary {
		if tracer == "" || tracePath == "" || len(args) < 5 || args[0] != tracer ||
			args[1] != "-report" || args[2] != tracePath || args[3] != "--" {
			return fmt.Errorf("%w: invalid tracer handoff", errSelfExecInitialArgs)
		}
		args = args[4:]
	}
	return checkSelfExecArguments(args, binary)
}

type replayArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type replayBaseline struct {
	Schema        string           `json:"schema"`
	Run           string           `json:"run"`
	Test          string           `json:"test"`
	Image         string           `json:"image"`
	RecordedImage string           `json:"recorded_image"`
	Ledger        replayArtifact   `json:"ledger"`
	Environments  []replayArtifact `json:"environments"`
	Validator     replayArtifact   `json:"validator"`
	Validation    replayArtifact   `json:"validation"`
}

type replayRecorder struct {
	run, runDir, imagePath, class string
	image                         slot.Image
	env                           []string
	executor                      verifyexec.Executor
	log                           *ledger.Writer
	fullImage, validatorDigest    string
}

func (r *replayRecorder) artifact(path, digest, test string) (replayArtifact, error) {
	rel, err := filepath.Rel(r.runDir, path)
	if err != nil || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return replayArtifact{}, errors.New("replay artifact is outside the run directory")
	}
	artifact := replayArtifact{Path: filepath.ToSlash(rel), SHA256: digest}
	raw, err := json.Marshal(artifact)
	if err == nil {
		err = r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_artifact", Test: test,
			Detail: string(raw)})
	}
	return artifact, err
}

func (r *replayRecorder) identifyImage(ctx context.Context) error {
	if r.fullImage != "" {
		return nil
	}
	manifest, err := slot.ReadManifest(r.imagePath)
	if err != nil {
		return err
	}
	if err := requireReadOnlySubvolume(ctx, r.imagePath); err != nil {
		return err
	}
	if err := slot.CheckExceptions(r.imagePath, r.image.Exceptions); err != nil {
		return err
	}
	base, err := slot.Hash(ctx, r.imagePath, manifest.Scratch)
	if err != nil {
		return err
	}
	exceptions := r.image.Exceptions
	if exceptions == nil {
		exceptions = map[string]slot.ExceptionState{}
	}
	data, err := json.Marshal(struct {
		Base       string                         `json:"base"`
		Exceptions map[string]slot.ExceptionState `json:"exceptions"`
	}{base, exceptions})
	if err != nil {
		return err
	}
	r.fullImage = "sha256:" + evidence.Digest(data)
	return r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_image", Detail: r.fullImage})
}

func replayFileDigest(path string) (string, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 128<<20 {
		return "", errors.New("replay artifact is not a bounded regular file")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func (r *replayRecorder) runJob(ctx context.Context, name string, args []string,
	output string) error {
	file, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	out, err := r.executor.Run(ctx, verifyexec.Job{RunKey: r.run, Name: name, Class: r.class,
		Dir: r.imagePath, Env: r.env, Argv: args, CompilerWeight: 1, MemoryMiB: 2048,
		CPUBudgetSeconds: 7200, Stdout: file, Stderr: file})
	if err != nil || out.ExitCode != 0 || out.CPUBudgetExceeded {
		return errors.Join(fmt.Errorf("%s failed; see %s", name, output), err)
	}
	return nil
}

func (r *replayRecorder) prepareValidator(ctx context.Context) (replayArtifact, error) {
	path := filepath.Join(r.runDir, "replay", "validator")
	if r.validatorDigest == "" {
		if err := r.runJob(ctx, "build replay validator", []string{"go", "build", "-p=1",
			"-buildvcs=false", "-mod=readonly", "-o", path, "./compiler/cmd/test-build-replay"},
			filepath.Join(r.runDir, "replay", "validator-build.log")); err != nil {
			return replayArtifact{}, err
		}
		digest, err := replayFileDigest(path)
		if err != nil {
			return replayArtifact{}, err
		}
		r.validatorDigest = digest
	}
	return r.artifact(path, r.validatorDigest, "")
}

func (r *replayRecorder) saveBaseline(ctx context.Context, test, source, expected string) error {
	if expected == evidence.Digest(nil) {
		return nil
	}
	if err := r.identifyImage(ctx); err != nil {
		return err
	}
	validator, err := r.prepareValidator(ctx)
	if err != nil {
		return err
	}
	dir := filepath.Join(r.runDir, "replay", shortDigest(test))
	ledgerPath := filepath.Join(dir, "entry.jsonl")
	digest, err := copyReplayArtifact(source, ledgerPath)
	if err != nil || digest != expected {
		return errors.Join(errors.New("recorded replay ledger changed"), err)
	}
	ledgerArtifact, err := r.artifact(ledgerPath, digest, test)
	if err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var environments []replayArtifact
	for _, file := range files {
		if !strings.HasPrefix(file.Name(), ".entry.jsonl.environment-") {
			continue
		}
		path := filepath.Join(dir, file.Name())
		digest, err := replayFileDigest(path)
		if err != nil {
			return err
		}
		artifact, err := r.artifact(path, digest, test)
		if err != nil {
			return err
		}
		environments = append(environments, artifact)
	}
	validation := filepath.Join(dir, "validation.json")
	validationStarted := time.Now()
	if err := r.runJob(ctx, "validate replay baseline", []string{
		filepath.Join(r.runDir, validator.Path), "-validate", "-ledger", ledgerPath,
		"-work-dir", dir, "-image-root", r.imagePath, "-image-id", r.fullImage,
		"-validation-record", validation}, filepath.Join(dir, "validation.log")); err != nil {
		return err
	}
	if err := r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_estimate", Test: test,
		Status: "passed", Detail: "baseline-validation-v1",
		Seconds: time.Since(validationStarted).Seconds()}); err != nil {
		return err
	}
	currentValidator, err := replayFileDigest(filepath.Join(r.runDir, validator.Path))
	if err != nil || currentValidator != validator.SHA256 {
		return errors.Join(errors.New("replay validator changed during validation"), err)
	}
	digest, err = replayFileDigest(validation)
	if err != nil {
		return err
	}
	validationArtifact, err := r.artifact(validation, digest, test)
	if err != nil {
		return err
	}
	baseline := replayBaseline{Schema: "tetra.verify.replay-baseline.v1", Run: r.run, Test: test,
		Image: r.fullImage, RecordedImage: r.image.Digest, Ledger: ledgerArtifact,
		Environments: environments, Validator: validator, Validation: validationArtifact}
	raw, err := json.Marshal(baseline)
	if err != nil {
		return err
	}
	return r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_baseline", Test: test,
		Detail: string(raw)})
}

// saveRecordedBaseline leaves the stored pass intact when its input map cannot
// qualify for replay. Validation would only supply an optional cost sample.
func (r *replayRecorder) saveRecordedBaseline(ctx context.Context, pass evidence.Pass,
	source string, captureErr error,
) (warning string, err error) {
	test := pass.Binding.Test.ID()
	prefix := "replay baseline unavailable for " + test + ": "
	if !proof.InputsEligible(pass.Inputs, proof.EqualOutput) {
		// Only a captured, nonempty ledger would have started replay preparation.
		if captureErr == nil && pass.LedgerDigest != evidence.Digest(nil) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
		}
		reason := "recorded input map is ineligible for replay"
		if captureErr != nil {
			reason += "; " + captureErr.Error()
		}
		return prefix + reason, r.log.Append(ledger.Event{Time: time.Now(), Kind: "replay_refusal",
			Test: test, Status: "ineligible", Detail: reason})
	}
	if captureErr != nil {
		return prefix + captureErr.Error(), nil
	}
	if err := r.saveBaseline(ctx, test, source, pass.LedgerDigest); err != nil {
		if errors.Is(err, admission.ErrScopeUncertain) || ctx.Err() != nil {
			return "", errors.Join(err, ctx.Err())
		}
		return prefix + err.Error(), nil
	}
	return "", nil
}

func (e *measuredExecutor) Run(ctx context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	if err := checkRecordingTMPDIR(job.Env, e.tmp, e.hasTmp); err != nil {
		return verifyexec.Outcome{}, err
	}
	if err := checkRecordingGoTMPDIR(job.Env, e.goTmp, e.hasGoTmp); err != nil {
		return verifyexec.Outcome{}, err
	}
	if job.Class == "interactive" {
		// Match go test's default panic and deadline behavior for the fresh job.
		job.Argv = append(append([]string(nil), job.Argv...),
			"-test.paniconexit0", "-test.timeout=10m0s")
	}
	if err := checkRecordingArguments(job.Argv, e.binary, e.tracer, e.tracePath); err != nil {
		return verifyexec.Outcome{}, err
	}
	out, err := e.inner.Run(ctx, job)
	e.last = out
	if err == nil && e.capture != nil {
		e.captureErr = errors.Join(e.captureErr, e.capture(job))
	}
	return out, err
}

// captureReplayEnvironments runs before evidence.Record removes its private
// output directory. The retained files are inputs to the replay validator.
func captureReplayEnvironments(job verifyexec.Job, image, destination string) error {
	entry, ok := recordingEnvironmentValue(job.Env, "TETRA_TEST_ENTRY_LEDGER")
	if !ok {
		return nil
	}
	source := filepath.Dir(entry)
	rel, err := filepath.Rel(filepath.Join(image, ".cache"), source)
	if err != nil || filepath.Base(entry) != "entry.jsonl" || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("recording environment directory is outside image scratch")
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil || resolved != source {
		return errors.Join(errors.New("recording environment directory is symbolic"), err)
	}
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	for _, item := range entries {
		if !strings.HasPrefix(item.Name(), ".entry.jsonl.environment-") {
			continue
		}
		from, to := filepath.Join(source, item.Name()), filepath.Join(destination, item.Name())
		if _, err := copyReplayArtifact(from, to); err != nil {
			return err
		}
	}
	return nil
}

func copyReplayArtifact(source, destination string) (string, error) {
	input, err := os.OpenFile(source, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return "", err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return "", errors.New("replay artifact is not a bounded regular file")
	}
	output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(output, hash), input)
	closeErr := output.Close()
	after, statErr := input.Stat()
	if copyErr != nil || closeErr != nil || statErr != nil || !os.SameFile(info, after) ||
		info.Mode() != after.Mode() || info.Size() != after.Size() ||
		!info.ModTime().Equal(after.ModTime()) {
		return "", errors.Join(errors.New("replay artifact changed while copying"),
			copyErr, closeErr, statErr)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func recordSelected(ctx context.Context, req spec, s *reservedSlot, image slot.Image,
	jobs []job, results []ledger.Result, log *ledger.Writer) ([]string, error) {
	if !image.Sealed {
		return nil, errors.New("recording requires a sealed image")
	}
	for _, name := range []string{"TETRA_TEST_ENTRY_LEDGER", "TETRA_TEST_ENTRY_TEST"} {
		if _, set := os.LookupEnv(name); set {
			return nil, errors.New("entry-ledger variables are reserved by --record")
		}
	}
	status := map[string]string{}
	blocked := approvedSkipBranches(results)
	for _, result := range results {
		status[result.ID] = result.Status
	}
	var eligible []job
	var warnings []string
	for _, job := range jobs {
		if len(job.tests) != 1 || strings.Contains(job.tests[0].Name, "/") {
			warnings = append(warnings, "recording omitted for a subtest or multi-test pin group; "+
				"the requested tests ran fresh")
		} else if status[job.tests[0].ID()] != "passed" || blocked[job.tests[0].ID()] {
			warnings = append(warnings, "no pass record for "+job.tests[0].ID()+
				": the fresh test did not pass")
		} else {
			eligible = append(eligible, job)
		}
	}
	if len(eligible) == 0 {
		return warnings, nil
	}
	store, err := evidence.NewStore(req.Root)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(s.path, "scripts/ci/test-exec-inputs.json"))
	if err != nil {
		return nil, err
	}
	manifest, err := maps.ReadScriptManifest(f)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	base := filepath.Join(req.Root, ".cache/verify/recording", req.ID)
	if err := os.MkdirAll(base, 0o700); err != nil {
		return nil, err
	}
	runPath, err := runDir(req.Root, req.ID)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(runPath, "replay"), 0o700); err != nil {
		return nil, err
	}
	env := jobEnvironment(req.Root, s.number)
	// Match the fresh job. Its private HOME already disables Go telemetry;
	// adding a recording-only variable makes compiler entries unrecordable.
	replay := replayRecorder{run: req.ID, runDir: runPath, imagePath: s.path,
		class: "interactive", image: image, env: env, executor: services.EffectiveExecutor(), log: log}
	trace, traceWarning, err := buildTrace(ctx, req, s, base, env, log)
	if err != nil {
		return nil, err
	}
	if traceWarning != "" {
		warnings = append(warnings, traceWarning)
	}
	binaries := map[string]string{}
	closures := map[string]replayArtifact{}
	closureErrors := map[string]error{}
	var workerPackages []byte
	var workerPackagesErr error
	workerPackagesListed := false
	for _, job := range eligible {
		test := job.tests[0]
		binary := binaries[test.Package]
		if binary == "" {
			binary = filepath.Join(base, "test-"+shortDigest(test.Package)+".test")
			if err := buildRecordedTest(ctx, req, s, test.Package, binary, env, log); err != nil {
				return warnings, err
			}
			binaries[test.Package] = binary
		}
		recordDir := filepath.Join(base, "test-"+shortDigest(test.ID())+"-data")
		if err := os.MkdirAll(recordDir, 0o700); err != nil {
			return warnings, err
		}
		replayDir := filepath.Join(runPath, "replay", shortDigest(test.ID()))
		if err := os.Mkdir(replayDir, 0o700); err != nil {
			return warnings, err
		}
		workDir := filepath.Join(s.path, strings.TrimPrefix(test.Package, "./"))
		recordEnv, err := goTestEnvironment(env, workDir)
		if err != nil {
			return warnings, err
		}
		configuration := quickRecordConfiguration()
		request := evidence.RecordRequest{RunID: req.ID, ImageRoot: s.path, Binary: binary,
			TraceBinary: trace, LedgerPath: filepath.Join(recordDir, "entry.jsonl"),
			TestLogPath: filepath.Join(recordDir, "test.log"),
			TracePath:   filepath.Join(recordDir, "trace.json"), Test: test, Image: image,
			Environment: recordEnv, BuildConfiguration: configuration, Manifest: manifest,
			Class: "interactive", Untraced: trace == ""}
		var stdout, stderr bytes.Buffer
		request.Stdout, request.Stderr = &stdout, &stderr
		tmp, hasTmp := recordingEnvironmentValue(recordEnv, "TMPDIR")
		goTmp, hasGoTmp := recordingEnvironmentValue(recordEnv, "GOTMPDIR")
		recorder := &measuredExecutor{inner: services.EffectiveExecutor(), tmp: tmp, hasTmp: hasTmp,
			goTmp: goTmp, hasGoTmp: hasGoTmp, binary: binary, tracer: trace,
			tracePath: request.TracePath,
			capture: func(job verifyexec.Job) error {
				return captureReplayEnvironments(job, s.path, replayDir)
			}}
		recorded, recordErr := evidence.Record(ctx, recorder, store, request)
		if errors.Is(recordErr, errSelfExecInitialArgs) {
			warnings = append(warnings, "recording ineligible for "+test.ID()+": "+recordErr.Error())
			continue
		}
		if retryRecording(trace, recorded, recordErr) {
			if errors.Is(recordErr, admission.ErrScopeUncertain) || ctx.Err() != nil {
				return warnings, errors.Join(recordErr, ctx.Err())
			}
			warnings = append(warnings, "trace failed or changed "+test.ID()+
				"; recording again without tracing")
			_ = log.Append(ledger.Event{Time: time.Now(), Kind: "record_fallback", Test: test.ID(),
				Detail: fmt.Sprint(recordErr)})
			request.Untraced = true
			request.LedgerPath = filepath.Join(recordDir, "fallback-entry.jsonl")
			request.TestLogPath = filepath.Join(recordDir, "fallback-test.log")
			request.TracePath = ""
			stdout.Reset()
			stderr.Reset()
			recorded, recordErr = evidence.Record(ctx, recorder, store, request)
		}
		if recordErr != nil {
			if errors.Is(recordErr, errSelfExecInitialArgs) {
				warnings = append(warnings, "recording ineligible for "+test.ID()+": "+recordErr.Error())
				continue
			}
			if errors.Is(recordErr, admission.ErrScopeUncertain) || ctx.Err() != nil {
				return warnings, errors.Join(recordErr, ctx.Err())
			}
		}
		// One test that cannot be recorded must not cost the others their records.
		if recordErr != nil || !recorded.Fresh.Completed || !recorded.Fresh.Passed ||
			recorded.Pass == nil {
			reason := "the recording rerun did not pass"
			if recordErr != nil {
				reason = recordErr.Error()
			}
			warnings = append(warnings, "no pass record for "+test.ID()+": "+reason)
			if err := log.Append(ledger.Event{Time: time.Now(), Kind: "record_refused",
				Test: test.ID(), Detail: reason}); err != nil {
				return warnings, err
			}
			continue
		}
		mapStatus := "incomplete"
		if recorded.Pass.Inputs.Complete {
			mapStatus = "complete"
		} else if recorded.Pass.Inputs.CompleteExceptDetached {
			mapStatus = "partial (detached children; free-run syscalls and CLONE_UNTRACED are unobserved)"
		}
		mapReason := strings.Join(recorded.Refusals, "; ")
		warnings = append(warnings, "record input map for "+test.ID()+": "+mapStatus)
		if err := log.Append(ledger.Event{Time: time.Now(), Kind: "record_input_map", Test: test.ID(),
			Status: mapStatus, Detail: mapReason}); err != nil {
			return warnings, err
		}
		if recorded.LedgerReason != "" {
			warnings = append(warnings, "record entry ledger for "+test.ID()+": "+recorded.LedgerReason)
			if err := log.Append(ledger.Event{Time: time.Now(), Kind: "record_ledger_reason",
				Test: test.ID(), Detail: recorded.LedgerReason}); err != nil {
				return warnings, err
			}
		}
		for _, reason := range recorded.Refusals {
			if reason != "" {
				warnings = append(warnings, "record evidence incomplete for "+test.ID()+": "+reason)
			}
		}
		binding, err := json.Marshal(recorded.Pass.Binding)
		if err != nil {
			return warnings, err
		}
		if err := log.Append(ledger.Event{Time: time.Now(), Kind: "recorded_pass", Test: test.ID(),
			Detail: string(binding), Seconds: recorded.Fresh.Seconds,
			QueueWaitSeconds: recorder.last.QueueWait.Seconds()}); err != nil {
			return warnings, err
		}
		if err := recordEnvironmentContract(log, *recorded.Pass); err != nil {
			return warnings, err
		}
		if proof.InputsEligible(recorded.Pass.Inputs, proof.EqualOutput) {
			artifact, found := closures[test.Package]
			if !found && closureErrors[test.Package] == nil {
				if !workerPackagesListed {
					workerPackages, workerPackagesErr = listClosure(ctx, services.EffectiveExecutor(),
						req.ID, s.path, "interactive", env, "./compiler/cmd/test-build-replay")
					workerPackagesListed = true
				}
				testPackages, listErr := listClosure(ctx, services.EffectiveExecutor(), req.ID,
					s.path, "interactive", env, "-test", test.Package)
				closureErr := errors.Join(workerPackagesErr, listErr)
				if closureErr == nil {
					var closure closureRecord
					closure, closureErr = closureDigest(s.path, test.Package, testPackages, workerPackages)
					if closureErr == nil {
						closure.Image = image.Digest
						data, _ := json.Marshal(closure)
						path := filepath.Join(runPath, "replay", "closure-"+shortDigest(test.Package)+".json")
						var file *os.File
						file, closureErr = os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
						if closureErr == nil {
							_, writeErr := file.Write(data)
							closureErr = errors.Join(writeErr, file.Close())
						}
						if closureErr == nil {
							artifact, closureErr = replay.artifact(path, evidence.Digest(data), "")
						}
					}
				}
				if closureErr != nil {
					if errors.Is(closureErr, admission.ErrScopeUncertain) || ctx.Err() != nil {
						return warnings, errors.Join(closureErr, ctx.Err())
					}
					closureErrors[test.Package] = closureErr
				} else {
					closures[test.Package] = artifact
				}
			}
			if closureErrors[test.Package] != nil {
				warnings = append(warnings, "import closure unavailable for "+test.ID()+": "+
					closureErrors[test.Package].Error())
			} else {
				detail, _ := json.Marshal(artifact)
				if err := log.Append(ledger.Event{Time: time.Now(), Kind: "record_context",
					Test: test.ID(), Detail: string(detail)}); err != nil {
					return warnings, err
				}
			}
		}
		warning, err := replay.saveRecordedBaseline(ctx, *recorded.Pass, request.LedgerPath,
			recorder.captureErr)
		if err != nil {
			return warnings, err
		}
		if warning != "" {
			warnings = append(warnings, warning)
		}
	}
	return warnings, nil
}

func recordEnvironmentContract(log *ledger.Writer, pass evidence.Pass) error {
	if !proof.InputsEligible(pass.Inputs, proof.EqualOutput) {
		return nil
	}
	return log.Append(ledger.Event{Time: time.Now(), Kind: "record_environment_contract",
		Test: pass.Binding.Test.ID(), Status: "checked-go-test-argv-v3",
		Detail: pass.Binding.Binary + ":" + pass.Binding.Environment})
}

func quickRecordConfiguration() []byte {
	configuration, _ := json.Marshal(struct {
		Version, Mode string
	}{"go1.26.5", "fresh-untraced-result-and-shadow-record"})
	return configuration
}

func buildTrace(ctx context.Context, req spec, s *reservedSlot, base string, env []string,
	log *ledger.Writer) (path, warning string, err error) {
	binary := filepath.Join(base, "verify-trace.bin")
	output, err := os.OpenFile(filepath.Join(base, "trace-build.log"),
		os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", "", err
	}
	defer output.Close()
	out, err := services.EffectiveExecutor().Run(ctx, verifyexec.Job{RunKey: req.ID,
		Name: "verify-trace build", Class: "interactive", Dir: s.path, Env: env, CompilerWeight: 1,
		Argv: []string{"go", "build", "-p=1", "-o", binary,
			"./tools/internal/verify/evidence/cmd/verify-trace"}, Stdout: output, Stderr: output})
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "record_trace_build",
		QueueWaitSeconds: out.QueueWait.Seconds(), CPUSeconds: out.CPUSeconds})
	if errors.Is(err, admission.ErrScopeUncertain) || ctx.Err() != nil {
		return "", "", errors.Join(err, ctx.Err())
	}
	if err != nil || out.ExitCode != 0 {
		return "", "trace build failed; recording without tracing: " + output.Name(), nil
	}
	path, err = writePlainTraceLauncher(base, s.path, env)
	return path, "", err
}

func retryRecording(trace string, recorded evidence.RecordResult, err error) bool {
	return trace != "" && !recorded.RetriedUntraced &&
		!errors.Is(err, errRecordingTMPDIR) && !errors.Is(err, errRecordingGoTMPDIR) &&
		(err != nil || !recorded.Fresh.Completed || !recorded.Fresh.Passed)
}

var errRecordingTMPDIR = errors.New("input recorder changed TMPDIR; " +
	"the slot contract keeps it unchanged")
var errRecordingGoTMPDIR = errors.New("input recorder changed GOTMPDIR; " +
	"the slot contract keeps it unchanged")

func recordingEnvironmentValue(env []string, name string) (string, bool) {
	for _, item := range env {
		if value, ok := strings.CutPrefix(item, name+"="); ok {
			return value, true
		}
	}
	return "", false
}

func checkRecordingTMPDIR(env []string, expected string, present bool) error {
	actual, actualPresent := recordingEnvironmentValue(env, "TMPDIR")
	if actualPresent != present || actual != expected {
		return errRecordingTMPDIR
	}
	return nil
}

func checkRecordingGoTMPDIR(env []string, expected string, present bool) error {
	actual, actualPresent := recordingEnvironmentValue(env, "GOTMPDIR")
	if actualPresent != present || actual != expected {
		return errRecordingGoTMPDIR
	}
	return nil
}

// The plain tracer preserves NoNewPrivs, as required by the slot contract.
func writePlainTraceLauncher(dir, imageRoot string, env []string) (string, error) {
	if !filepath.IsAbs(imageRoot) || filepath.Clean(imageRoot) != imageRoot {
		return "", errors.New("trace image path must be clean and absolute")
	}
	path := filepath.Join(dir, "verify-trace")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return "", err
	}
	quotedRoot := "'" + strings.ReplaceAll(imageRoot, "'", "'\\''") + "'"
	underscore := ""
	if value, present := recordingEnvironmentValue(env, "_"); present {
		underscore = " '_=" + strings.ReplaceAll(value, "'", "'\\''") + "'"
	}
	// The shell creates SHLVL even when the job environment omitted it. Remove
	// that value and restore the original underscore, which the shell changes
	// when it invokes env. Keep the shell as the admission keeper's parent.
	_, err = f.WriteString("#!/bin/sh\n/usr/bin/env -u SHLVL -u _" + underscore +
		" TETRA_VERIFY_OBSERVE_ROOT=" + quotedRoot + " \"${0%/*}/verify-trace.bin\" -plain \"$@\"\n" +
		"status=$?\nexit \"$status\"\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return path, err
}

func buildRecordedTest(ctx context.Context, req spec, s *reservedSlot, pkg, binary string,
	env []string, log *ledger.Writer) error {
	output, err := os.OpenFile(binary+".build.log", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer output.Close()
	out, err := services.EffectiveExecutor().Run(ctx, verifyexec.Job{RunKey: req.ID,
		Name: pkg + " test binary", Class: "interactive", Dir: s.path, Env: env, CompilerWeight: 1,
		Argv:   []string{"go", "test", "-c", "-p=1", "-o", binary, pkg},
		Stdout: output, Stderr: output})
	_ = log.Append(ledger.Event{Time: time.Now(), Kind: "record_test_build", Test: pkg,
		QueueWaitSeconds: out.QueueWait.Seconds(), CPUSeconds: out.CPUSeconds})
	if err != nil {
		return err
	}
	if out.ExitCode != 0 {
		return fmt.Errorf("record test build failed; see %s", output.Name())
	}
	return nil
}

func goTestEnvironment(env []string, workDir string) ([]string, error) {
	var path string
	for _, item := range env {
		if value, ok := strings.CutPrefix(item, "PATH="); ok {
			path = value
		}
	}
	goPath, err := execToolPath("go", path)
	if err != nil {
		return nil, err
	}
	path = filepath.Dir(goPath) + string(os.PathListSeparator) + path
	return envWith(env, map[string]string{"PWD": workDir, "PATH": path}), nil
}

func shortDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:16])
}
