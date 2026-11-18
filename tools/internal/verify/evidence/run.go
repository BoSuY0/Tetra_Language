package evidence

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

// InputAttestation is retained for compatibility; Record derives its own guarantees.
type InputAttestation struct {
	CompilerEntriesComplete bool
	OtherReadsComplete      bool
	ImmutableInputs         bool
}

type RecordRequest struct {
	RunID, ImageRoot, Binary, TraceBinary string
	LedgerPath, TestLogPath, TracePath    string
	Test                                  selector.Test
	Image                                 slot.Image
	Environment                           []string
	BuildConfiguration                    []byte
	Manifest                              maps.ScriptManifest
	Attestation                           InputAttestation
	Class                                 string
	Untraced                              bool
	Stdout, Stderr                        io.Writer
}

type RecordResult struct {
	Fresh           FreshResult
	Pass            *Pass
	Trace           TraceReport
	Refusals        []string
	LedgerReason    string
	RetriedUntraced bool
}

// Record runs precisely one top-level test through the supplied Executor. It
// stores a pass even when some inputs are unknown.
// The three output paths must be absent; the caller owns their lifetime and lease.
func Record(ctx context.Context, executor verifyexec.Executor, store *Store,
	request RecordRequest) (result RecordResult, err error) {
	if executor == nil || store == nil || request.RunID == "" ||
		!maps.CanonicalTestID(request.Test.ID()) || strings.Contains(request.Test.Name, "/") ||
		!request.Image.Sealed || request.Environment == nil || request.BuildConfiguration == nil ||
		(request.Class != "interactive" && request.Class != "merge" && request.Class != "cold") {
		return result, errors.New("invalid recording request")
	}
	paths := []string{request.ImageRoot, request.Binary, request.LedgerPath, request.TestLogPath}
	if !request.Untraced {
		paths = append(paths, request.TraceBinary, request.TracePath)
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return result, errors.New("recording paths must be clean and absolute")
		}
	}
	if request.LedgerPath == request.TestLogPath || (!request.Untraced &&
		(request.LedgerPath == request.TracePath || request.TestLogPath == request.TracePath)) {
		return result, errors.New("recording output paths must differ")
	}
	outputs := []string{request.LedgerPath, request.TestLogPath}
	if !request.Untraced {
		outputs = append(outputs, request.TracePath)
	}
	for _, path := range outputs {
		if err := store.outputPath(path); err != nil {
			return result, err
		}
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			return result, fmt.Errorf("recording output already exists or cannot be checked: %s", path)
		}
	}
	outputParent := filepath.Join(request.ImageRoot, ".cache")
	parentInfo, err := os.Lstat(outputParent)
	if err != nil || !parentInfo.IsDir() || parentInfo.Mode()&os.ModeSymlink != 0 {
		return result, errors.New("image recording output directory is unavailable")
	}
	outputKey := Digest([]byte(request.ImageRoot + "\x00" + request.Test.ID()))[:12]
	outputDir, removeOutputDir, err := newRecordOutputDir(outputParent, outputKey)
	if err != nil {
		return result, err
	}
	cleanups := []func() error{removeOutputDir}
	defer func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			err = errors.Join(err, cleanups[i]())
		}
	}()
	binary, err := os.ReadFile(request.Binary)
	if err != nil {
		return result, err
	}
	env, envValues, err := recordingEnvironment(request)
	if err != nil {
		return result, err
	}
	envValues["TETRA_TEST_ENTRY_LEDGER"] = filepath.Join(outputDir, "entry.jsonl")
	if err := createRecordOutputs(outputDir); err != nil {
		return result, err
	}
	env = environmentList(envValues)
	if err := requireTelemetryInCache(store, envValues); err != nil {
		return result, err
	}
	encodedEnv, _ := json.Marshal(env)
	binaryDigest := Digest(binary)
	binding, err := NewBinding(request.Test, request.Image, binaryDigest, Digest(encodedEnv),
		Digest(request.BuildConfiguration))
	if err != nil {
		return result, err
	}
	var recordingFiles []*os.File
	defer func() {
		for _, f := range recordingFiles {
			_ = f.Close()
		}
	}()
	for _, path := range []string{request.LedgerPath, request.TestLogPath} {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return result, err
		}
		recordingFiles = append(recordingFiles, f)
	}
	var stdout, stderr limitedOutput
	var stdoutWriter, stderrWriter io.Writer = &stdout, &stderr
	if request.Stdout != nil {
		stdoutWriter = io.MultiWriter(&stdout, request.Stdout)
	}
	if request.Stderr != nil {
		stderrWriter = io.MultiWriter(&stderr, request.Stderr)
	}
	name := request.Test.Name
	args := []string{request.Binary, "-test.run=^" + regexp.QuoteMeta(name) + "$", "-test.count=1",
		"-test.v", "-test.testlogfile=" + filepath.Join(outputDir, "test.log")}
	if !request.Untraced {
		args = append([]string{request.TraceBinary, "-report", request.TracePath, "--"}, args...)
	}
	job := verifyexec.Job{RunKey: request.RunID, Name: request.Test.ID(), Class: request.Class,
		Dir: packageDir(request.ImageRoot, request.Test.Package), Env: env, CompilerWeight: 1,
		Argv: args, Stdout: stdoutWriter, Stderr: stderrWriter}
	if !request.Untraced {
		job.Env = append(append([]string(nil), env...), "TETRA_VERIFY_OBSERVE_ROOT="+request.ImageRoot)
	}
	outcome, err := executor.Run(ctx, job)
	if err != nil {
		return result, err
	}
	var traceSeconds float64
	if !request.Untraced {
		traceBytes, err := os.ReadFile(request.TracePath)
		traceInvalid := err != nil || decodeOne(traceBytes, &result.Trace) != nil ||
			result.Trace.Schema != "tetra.verify.process-trace.v1" ||
			(!result.Trace.Complete && !result.Trace.CompleteExceptDetached) ||
			result.Trace.ExitCode != outcome.ExitCode || len(result.Trace.Executions) == 0 ||
			result.Trace.Executions[0].Digest != binding.Binary
		status, _ := testOutput(name, stdout.Bytes())
		if traceInvalid || outcome.ExitCode != 0 || status == "fail" {
			reason := result.Trace.Reason
			if reason == "" {
				if traceInvalid {
					reason = "process trace is incomplete or mismatched"
				} else {
					reason = "traced test failed; untraced result decides the verdict"
				}
			}
			result.Trace.Reason = reason
			result.Refusals = appendTraceReason(result.Refusals, reason)
			traceSeconds = outcome.EndedAt.Sub(outcome.StartedAt).Seconds()
			if traceSeconds < 0 {
				return result, errors.New("executor returned an invalid trace duration")
			}
			if err := clearRecordingFiles(recordingFiles); err != nil {
				return result, err
			}
			stdout, stderr = limitedOutput{}, limitedOutput{}
			job.Argv = job.Argv[4:]
			retryDir, removeRetryDir, err := newRecordOutputDir(outputParent, outputKey+"-retry")
			if err != nil {
				return result, err
			}
			cleanups = append(cleanups, removeRetryDir)
			outputDir = retryDir
			if err := createRecordOutputs(outputDir); err != nil {
				return result, err
			}
			envValues["TETRA_TEST_ENTRY_LEDGER"] = filepath.Join(retryDir, "entry.jsonl")
			job.Argv[4] = "-test.testlogfile=" + filepath.Join(retryDir, "test.log")
			env = environmentList(envValues)
			encodedEnv, _ = json.Marshal(env)
			binding, err = NewBinding(request.Test, request.Image, binaryDigest, Digest(encodedEnv),
				Digest(request.BuildConfiguration))
			if err != nil {
				return result, err
			}
			job.Env = env
			job.RunKey += "-untraced"
			result.RetriedUntraced = true
			outcome, err = executor.Run(ctx, job)
			if err != nil {
				return result, err
			}
			request.Untraced = true
		}
	}
	if err := copyRecordOutputs(outputDir, recordingFiles); err != nil {
		return result, err
	}
	if stdout.overflow || stderr.overflow {
		return result, errors.New("test output exceeds the recording limit")
	}
	status, normalized := testOutput(name, stdout.Bytes())
	result.Fresh = FreshResult{Completed: status == "pass" || status == "fail",
		Passed:  status == "pass",
		Seconds: outcome.EndedAt.Sub(outcome.StartedAt).Seconds() + traceSeconds}
	if outcome.ExitCode != 0 && result.Fresh.Completed {
		result.Fresh.Passed = false
	}
	if result.Fresh.Seconds < 0 {
		return RecordResult{}, errors.New("executor returned an invalid duration")
	}
	if result.Fresh.Completed {
		result.Fresh.OutputDigest = outputDigest(normalized, stderr.Bytes())
	}
	if status != "pass" || outcome.ExitCode != 0 {
		return result, nil
	}
	log, err := os.ReadFile(request.TestLogPath)
	if err != nil || !bytes.HasPrefix(log, []byte("# test log\n")) ||
		!bytes.HasSuffix(log, []byte("\n")) {
		return result, errors.New("test log is incomplete")
	}
	ledgerData, err := os.ReadFile(request.LedgerPath)
	if err != nil {
		return result, err
	}
	ledger, err := ReadLedger(ledgerData, request.Test.ID(), request.ImageRoot)
	if err != nil {
		result.LedgerReason = err.Error()
		ledger = LedgerInputs{Executables: make(map[string]bool), Reason: "entry ledger is invalid"}
	}
	if len(ledgerData) == 0 && result.LedgerReason == "" {
		result.LedgerReason = "entry ledger is empty"
	}
	if !ledger.Complete && result.LedgerReason == "" {
		result.LedgerReason = ledger.Reason
	}
	reasons := append([]string(nil), result.Trace.InputReasons...)
	if result.Trace.Reason != "" {
		reasons = appendTraceReason(reasons, result.Trace.Reason)
	}
	if request.Untraced && !result.RetriedUntraced {
		reasons = appendTraceReason(reasons, "fresh test ran without input tracing")
	}
	if !request.Untraced && !result.Trace.InputsComplete &&
		!result.Trace.InputsCompleteExceptDetached && len(reasons) == 0 {
		reasons = append(reasons, "process trace did not attest input completeness")
	}
	excluded := []string{envValues["GOCACHE"], envValues["GOMODCACHE"], envValues["GOROOT"]}
	if !request.Untraced {
		excluded = append(excluded, result.Trace.ExcludedRoots...)
	}
	observed := make([]maps.ObservedInput, 0, len(result.Trace.Paths))
	if !request.Untraced {
		for _, item := range result.Trace.Paths {
			observed = append(observed, maps.ObservedInput{Operation: item.Operation, Path: item.Path,
				Resolved: item.Resolved, Errno: item.Errno, Ignored: item.Ignored,
				Snapshot: item.Snapshot})
		}
		if err := maps.CheckMutableInputs(request.ImageRoot, observed, excluded...); err != nil {
			reasons = appendTraceReason(reasons, err.Error())
		}
	}
	for _, reason := range reasons {
		result.Refusals = appendTraceReason(result.Refusals, reason)
	}
	complete := !request.Untraced && result.Trace.Complete && result.Trace.InputsComplete &&
		len(reasons) == 0
	partial := !request.Untraced && result.Trace.CompleteExceptDetached &&
		result.Trace.InputsCompleteExceptDetached && len(reasons) == 0
	var detached []maps.DetachedChild
	if !request.Untraced {
		for _, child := range result.Trace.DetachedChildren {
			detached = append(detached, maps.DetachedChild{Path: child.Path, Digest: child.Digest})
		}
	}
	scratchPaths := append([]string(nil), result.Trace.ScratchPaths...)
	if result.Trace.FreeRunIntervals != 0 {
		// Record created these private output files before the trace started.
		scratchPaths = append(scratchPaths, filepath.Join(outputDir, "entry.jsonl"),
			filepath.Join(outputDir, "test.log"))
	}
	observation := maps.Observation{TestID: request.Test.ID(), RecordedRoot: request.ImageRoot,
		WorkDir: packageRelative(request.Test.Package), TestLog: log,
		ObservedInputs: observed, ExcludedRoots: excluded, InputReasons: reasons,
		FreeRunIntervals: result.Trace.FreeRunIntervals, ScratchPaths: scratchPaths,
		DetachedChildren: detached, CompleteExceptDetached: partial,
		TestLogComplete: true, ModulesComplete: complete, ProcessesComplete: complete,
		EnvironmentComplete: true, OtherReadsComplete: complete, ImmutableInputs: complete}
	inputs, inputErr := maps.CaptureInputs(request.ImageRoot, envValues, request.Manifest, observation)
	if inputErr != nil && len(reasons) == 0 {
		result.Refusals = appendTraceReason(result.Refusals, inputErr.Error())
		observation.CompleteExceptDetached = false
	}
	pass := Pass{Schema: "tetra.verify.pass.v2", RunID: request.RunID, Binding: binding,
		Passed: true, OutputDigest: result.Fresh.OutputDigest, Seconds: result.Fresh.Seconds,
		Observation: observation, Inputs: inputs, LedgerDigest: Digest(ledgerData)}
	if err := store.WritePass(pass); err != nil {
		return result, err
	}
	result.Pass = &pass
	return result, nil
}

func newRecordOutputDir(parent, key string) (string, func() error, error) {
	path := filepath.Join(parent, ".r-"+key)
	err := os.Mkdir(path, 0o700)
	if os.IsExist(err) {
		path, err = os.MkdirTemp(parent, ".r-")
	}
	if err != nil {
		return "", nil, fmt.Errorf("create recording output directory: %w", err)
	}
	original, err := os.Lstat(path)
	if err != nil || !original.IsDir() {
		return "", nil, errors.New("cannot verify recording output directory identity")
	}
	remove := func() error {
		current, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil || !current.IsDir() || !os.SameFile(original, current) {
			return errors.New("recording output directory was replaced before cleanup")
		}
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove recording output directory: %w", err)
		}
		return nil
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 0 {
		_ = remove()
		return "", nil, errors.New("recording output directory is not empty")
	}
	return path, remove, nil
}

func createRecordOutputs(outputDir string) error {
	for _, name := range []string{"entry.jsonl", "test.log"} {
		f, err := os.OpenFile(filepath.Join(outputDir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	return nil
}

func copyRecordOutputs(outputDir string, outputs []*os.File) error {
	for i, name := range []string{"entry.jsonl", "test.log"} {
		input, err := os.OpenFile(filepath.Join(outputDir, name), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return fmt.Errorf("open private recording output: %w", err)
		}
		info, statErr := input.Stat()
		if statErr != nil || !info.Mode().IsRegular() {
			_ = input.Close()
			return errors.New("private recording output is not a regular file")
		}
		_, copyErr := io.Copy(outputs[i], io.LimitReader(input, maxRecordBytes+1))
		closeErr := input.Close()
		if copyErr != nil || closeErr != nil || info.Size() > maxRecordBytes {
			return errors.New("cannot copy private recording output")
		}
	}
	return nil
}

// These files were created by Record and remain open, so their inode cannot be
// replaced and reused before the identity check.
func clearRecordingFiles(files []*os.File) error {
	for _, f := range files {
		original, err := f.Stat()
		if err != nil || !original.Mode().IsRegular() {
			return errors.New("cannot verify recording output for an untraced retry")
		}
		current, err := os.Lstat(f.Name())
		if err != nil || !os.SameFile(original, current) {
			return errors.New("recording output was replaced before an untraced retry")
		}
		if err := f.Truncate(0); err != nil {
			return fmt.Errorf("clear recording output for an untraced retry: %w", err)
		}
	}
	return nil
}

func outputDigest(stdout, stderr []byte) string {
	// JSON encodes byte slices as base64, preserving invalid UTF-8 and NUL bytes.
	encoded, _ := json.Marshal([][]byte{append([]byte{}, stdout...), append([]byte{}, stderr...)})
	return Digest(encoded)
}

func recordingEnvironment(request RecordRequest) ([]string, map[string]string, error) {
	values := make(map[string]string)
	for _, assignment := range request.Environment {
		key, value, ok := strings.Cut(assignment, "=")
		if !ok || key == "" || strings.IndexByte(key, 0) >= 0 || strings.IndexByte(value, 0) >= 0 {
			return nil, nil, errors.New("invalid environment assignment")
		}
		if _, duplicate := values[key]; duplicate || key == "TETRA_TEST_ENTRY_LEDGER" ||
			key == "TETRA_TEST_ENTRY_TEST" || key == "TETRA_VERIFY_OBSERVE_ROOT" {
			return nil, nil, errors.New("duplicate or reserved environment variable")
		}
		values[key] = value
	}
	values["TETRA_TEST_ENTRY_LEDGER"] = request.LedgerPath
	values["TETRA_TEST_ENTRY_TEST"] = request.Test.ID()
	return environmentList(values), values, nil
}

func environmentList(values map[string]string) []string {
	env := make([]string, 0, len(values))
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	sort.Strings(env)
	return env
}

func requireTelemetryInCache(store *Store, env map[string]string) error {
	dir := env["TEST_TELEMETRY_DIR"]
	if dir == "" {
		home := env["HOME"]
		if !filepath.IsAbs(home) || filepath.Clean(home) != home || env["XDG_CONFIG_HOME"] != "" {
			return errors.New("Go telemetry needs a private home with telemetry disabled")
		}
		mode := filepath.Join(home, ".config", "go", "telemetry", "mode")
		if err := store.outputPath(mode); err != nil {
			return fmt.Errorf("unsafe Go telemetry home: %w", err)
		}
		f, err := os.OpenFile(mode, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > 16 {
			return errors.New("Go telemetry mode is not a bounded regular file")
		}
		data, err := io.ReadAll(io.LimitReader(f, 17))
		if err != nil || string(data) != "off\n" {
			return errors.New("Go telemetry mode must be off")
		}
		return nil
	}
	if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return errors.New("TEST_TELEMETRY_DIR must name a directory in the repository cache")
	}
	if err := store.outputPath(filepath.Join(dir, "counter")); err != nil {
		return fmt.Errorf("unsafe Go telemetry directory: %w", err)
	}
	return nil
}

func packageRelative(pkg string) string {
	if pkg == "." {
		return "."
	}
	return strings.TrimPrefix(pkg, "./")
}

func packageDir(root, pkg string) string { return filepath.Join(root, packageRelative(pkg)) }

type limitedOutput struct {
	bytes.Buffer
	overflow bool
}

func (out *limitedOutput) Write(data []byte) (int, error) {
	if len(data) > maxRecordBytes-out.Len() {
		out.overflow = true
		return len(data), nil
	}
	return out.Buffer.Write(data)
}

func testOutput(name string, data []byte) (string, []byte) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), maxRecordBytes)
	runs, passes, failures, final := 0, 0, 0, false
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(strings.TrimSpace(line), "--- SKIP: "+name+"/") {
			return "unknown", nil
		}
		if strings.HasPrefix(line, "=== RUN   ") {
			selected := strings.TrimPrefix(line, "=== RUN   ")
			if selected == name {
				runs++
			} else if !strings.HasPrefix(selected, name+"/") {
				return "unknown", nil
			}
		}
		if strings.HasPrefix(line, "--- PASS: "+name+" (") {
			passes++
		}
		if strings.HasPrefix(line, "--- FAIL: "+name+" (") {
			failures++
		}
		if (line == "PASS" || line == "FAIL") && passes+failures == 1 {
			final = true
		}
	}
	if scanner.Err() != nil || runs != 1 || !final {
		return "unknown", nil
	}
	if passes == 1 && failures == 0 {
		return "pass", append([]byte(nil), data...)
	}
	if failures == 1 && passes == 0 {
		return "fail", append([]byte(nil), data...)
	}
	return "unknown", nil
}
