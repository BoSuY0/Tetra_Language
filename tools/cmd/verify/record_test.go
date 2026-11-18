package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

type replayRecorderFixtureExecutor struct {
	t             *testing.T
	runDir        string
	calls         []string
	validationErr error
}

func (e *replayRecorderFixtureExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	e.calls = append(e.calls, job.Name)
	args := map[string]string{}
	for i := 1; i+1 < len(job.Argv); i++ {
		if strings.HasPrefix(job.Argv[i], "-") && !strings.HasPrefix(job.Argv[i+1], "-") {
			args[job.Argv[i]] = job.Argv[i+1]
		}
	}
	switch job.Name {
	case "build replay validator":
		if !slices.Contains(job.Argv, "-buildvcs=false") {
			e.t.Fatalf("replay validator must omit VCS metadata: %v", job.Argv)
		}
		if err := os.WriteFile(args["-o"], []byte("validator"), 0o700); err != nil {
			e.t.Fatal(err)
		}
	case "validate replay baseline":
		data, err := os.ReadFile(filepath.Join(e.runDir, "ledger.jsonl"))
		if err != nil || !strings.Contains(string(data), "entry.jsonl") ||
			!strings.Contains(string(data), "validator") ||
			!strings.Contains(string(data), ".entry.jsonl.environment-") {
			e.t.Fatalf("artifacts were not recorded before validation: %s %v", data, err)
		}
		if e.validationErr != nil {
			return verifyexec.Outcome{}, e.validationErr
		}
		if err := os.WriteFile(args["-validation-record"], []byte("validation"), 0o600); err != nil {
			e.t.Fatal(err)
		}
	default:
		e.t.Fatalf("unexpected job %q", job.Name)
	}
	return verifyexec.Outcome{}, nil
}

func TestReplayBaselineOnlyValidatesEligibleRecordedPasses(t *testing.T) {
	for _, tc := range []struct {
		name               string
		complete, detached bool
		emptyLedger        bool
		contextError       error
		captureErr         error
		validationErr      error
		wantWarning        string
		wantError          error
	}{
		{name: "ineligible", wantWarning: "recorded input map is ineligible for replay"},
		{name: "ineligible canceled", contextError: context.Canceled, wantError: context.Canceled},
		{name: "ineligible past deadline", contextError: context.DeadlineExceeded,
			wantError: context.DeadlineExceeded},
		{name: "capture error prevents replay before deadline check",
			contextError: context.DeadlineExceeded,
			captureErr:   errors.New("replay environment capture failed"),
			wantWarning:  "replay environment capture failed"},
		{name: "empty ledger needs no replay despite deadline", contextError: context.DeadlineExceeded,
			emptyLedger: true, wantWarning: "recorded input map is ineligible for replay"},
		{name: "complete", complete: true},
		{name: "detached", detached: true},
		{name: "validation failure", complete: true, validationErr: errors.New("failed validation"),
			wantWarning: "failed validation"},
		{name: "scope uncertain", complete: true, validationErr: admission.ErrScopeUncertain,
			wantError: admission.ErrScopeUncertain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const run = "20261109T010201-0123456789abcdef"
			root := t.TempDir()
			dir, err := runDir(root, run)
			if err != nil {
				t.Fatal(err)
			}
			test := selector.Test{Package: "./sample", Name: "TestOne"}
			replay := filepath.Join(dir, "replay", shortDigest(test.ID()))
			if err := os.MkdirAll(replay, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(replay, ".entry.jsonl.environment-fixture"),
				[]byte("environment"), 0o600); err != nil {
				t.Fatal(err)
			}
			const entry = "recorded build\n"
			source := filepath.Join(root, "source-entry.jsonl")
			if err := os.WriteFile(source, []byte(entry), 0o600); err != nil {
				t.Fatal(err)
			}
			hash := evidence.Digest([]byte(entry))
			image := slot.Image{Digest: "sha256:" + hash, Level: slot.Quick, Sealed: true}
			binding, err := evidence.NewBinding(test, image, hash, hash, hash)
			if err != nil {
				t.Fatal(err)
			}
			pass := evidence.Pass{Schema: "tetra.verify.pass.v2", RunID: run, Binding: binding,
				Passed: true, OutputDigest: hash, LedgerDigest: hash,
				Observation: maps.Observation{TestID: test.ID(), TestLog: []byte("# test log\n"),
					TestLogComplete: true, EnvironmentComplete: true,
					ModulesComplete: tc.complete, ProcessesComplete: tc.complete,
					OtherReadsComplete: tc.complete, ImmutableInputs: tc.complete,
					CompleteExceptDetached: tc.detached},
				Inputs: maps.InputSet{Complete: tc.complete, CompleteExceptDetached: tc.detached}}
			if tc.emptyLedger {
				pass.LedgerDigest = evidence.Digest(nil)
			}
			eligible := tc.complete || tc.detached
			if eligible {
				pass.Inputs.Digest = hash
			}
			if tc.detached {
				pass.Observation.DetachedChildren = []maps.DetachedChild{{Path: "/test/child", Digest: hash}}
			}
			store, err := evidence.NewStore(root)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.WritePass(pass); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "ledger.jsonl")
			log, err := ledger.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			executor := &replayRecorderFixtureExecutor{t: t, runDir: dir, validationErr: tc.validationErr}
			r := replayRecorder{run: run, runDir: dir, imagePath: root, image: image,
				fullImage: image.Digest, executor: executor, log: log}
			ctx := context.Background()
			switch tc.contextError {
			case context.Canceled:
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = canceled
			case context.DeadlineExceeded:
				expired, cancel := context.WithDeadline(ctx, time.Unix(1, 0))
				defer cancel()
				ctx = expired
			}
			warning, err := r.saveRecordedBaseline(ctx, pass, source, tc.captureErr)
			if !errors.Is(err, tc.wantError) ||
				(tc.wantWarning == "" && warning != "") || !strings.Contains(warning, tc.wantWarning) {
				t.Fatalf("warning=%q error=%v", warning, err)
			}
			var jobs []string
			if eligible {
				jobs = []string{"build replay validator", "validate replay baseline"}
			}
			if !slices.Equal(executor.calls, jobs) {
				t.Fatalf("jobs = %v; want %v", executor.calls, jobs)
			}
			if saved, err := store.ReadPass(run, binding); err != nil || saved.Inputs != pass.Inputs {
				t.Fatalf("recorded pass did not survive: %+v, %v", saved.Inputs, err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			events, err := decodeJSONObjects[ledger.Event](raw)
			if err != nil {
				t.Fatal(err)
			}
			baseline, estimate, refused := 0, 0, 0
			for _, event := range events {
				switch event.Kind {
				case "replay_baseline":
					baseline++
				case "replay_estimate":
					if event.Status != "passed" || event.Seconds <= 0 ||
						event.Detail != "baseline-validation-v1" || event.Test != test.ID() {
						t.Fatalf("invalid replay estimate: %+v", event)
					}
					estimate++
				case "replay_refusal":
					if event.Status != "ineligible" || event.Test != test.ID() ||
						!strings.Contains(event.Detail, tc.wantWarning) {
						t.Fatalf("invalid replay refusal: %+v", event)
					}
					refused++
				}
			}
			wantBaseline, wantRefused := 0, 0
			if eligible && tc.validationErr == nil {
				wantBaseline = 1
			} else if !eligible && tc.wantError == nil {
				wantRefused = 1
			}
			if baseline != wantBaseline || estimate != wantBaseline || refused != wantRefused {
				t.Fatalf("baselines=%d estimates=%d refusals=%d", baseline, estimate, refused)
			}
		})
	}
}

func TestReplayValidatorBuildOmitsVCSMetadata(t *testing.T) {
	runDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(runDir, "replay"), 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(runDir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	executor := &replayRecorderFixtureExecutor{t: t, runDir: runDir}
	r := replayRecorder{runDir: runDir, imagePath: runDir, executor: executor, log: log}
	artifact, err := r.prepareValidator(context.Background())
	if err != nil || artifact.SHA256 == "" || len(executor.calls) != 1 {
		t.Fatalf("artifact=%+v calls=%v error=%v", artifact, executor.calls, err)
	}
}

func TestReplayRecorderRecordsArtifactsBeforeValidation(t *testing.T) {
	base := os.Getenv("TETRA_FULL_SLOT_FIXTURE_DIR")
	if base == "" {
		t.Skip("set TETRA_FULL_SLOT_FIXTURE_DIR to a task-owned Btrfs directory")
	}
	root, err := os.MkdirTemp(base, "replay-recorder-")
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, "image")
	if err := fullCommand(context.Background(), "btrfs", "subvolume", "create", image); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := slot.Cleanup(context.Background(), image, []string{".cache"}); err != nil {
			t.Errorf("retain fixture image: %v", err)
			return
		}
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove fixture: %v", err)
		}
	}()
	for _, dir := range []string{"scripts/ci", ".cache"} {
		if err := os.MkdirAll(filepath.Join(image, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[".cache"]}`
	if err := os.WriteFile(filepath.Join(image, "scripts/ci/verify-slot-manifest.json"),
		[]byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fullCommand(context.Background(), "btrfs", "property", "set", "-ts", image,
		"ro", "true"); err != nil {
		t.Fatal(err)
	}
	const run = "20261109T010201-0123456789abcdef"
	const test = "./sample/TestOne"
	runDir := filepath.Join(root, ".cache/verify/runs", run)
	dir := filepath.Join(runDir, "replay", shortDigest(test))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".entry.jsonl.environment-fixture"),
		[]byte("environment"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, "source-entry.jsonl")
	if err := os.WriteFile(source, []byte("recorded build\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(runDir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	executor := &replayRecorderFixtureExecutor{t: t, runDir: runDir}
	imageID := "sha256:" + evidence.Digest([]byte("recorded image"))
	r := replayRecorder{run: run, runDir: runDir, imagePath: image, class: "interactive",
		image: slot.Image{Sealed: true, Digest: imageID}, executor: executor, log: log}
	if err := r.saveBaseline(context.Background(), test, source,
		evidence.Digest([]byte("recorded build\n"))); err != nil {
		t.Fatal(err)
	}
	pass := evidence.Pass{RunID: run, Passed: true,
		LedgerDigest: evidence.Digest([]byte("recorded build\n")),
		Binding: evidence.Binding{Test: selector.Test{Package: "./sample", Name: "TestOne"},
			ImageDigest: imageID}}
	baseline, err := loadReplayBaseline(root, pass)
	if err != nil || len(baseline.Environments) != 1 || len(executor.calls) != 2 {
		data, _ := json.Marshal(baseline)
		t.Fatalf("baseline=%s calls=%v error=%v", data, executor.calls, err)
	}
}

func TestCaptureReplayEnvironments(t *testing.T) {
	root := t.TempDir()
	image := filepath.Join(root, "image")
	source := filepath.Join(image, ".cache", "record-private")
	destination := filepath.Join(root, "retained")
	for _, dir := range []string{source, destination} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	name := ".entry.jsonl.environment-example"
	if err := os.WriteFile(filepath.Join(source, name), []byte("environment"), 0o600); err != nil {
		t.Fatal(err)
	}
	job := verifyexec.Job{Env: []string{"TETRA_TEST_ENTRY_LEDGER=" +
		filepath.Join(source, "entry.jsonl")}}
	if err := captureReplayEnvironments(job, image, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, name))
	if err != nil || string(data) != "environment" {
		t.Fatalf("environment=%q err=%v", data, err)
	}
	if err := captureReplayEnvironments(job, image, destination); err == nil {
		t.Fatal("existing artifact was overwritten")
	}
	job.Env = []string{"TETRA_TEST_ENTRY_LEDGER=" + filepath.Join(root, "entry.jsonl")}
	if err := captureReplayEnvironments(job, image, destination); err == nil {
		t.Fatal("recording outside image scratch was accepted")
	}
}

func TestSubtestRecordingRunsNoExpandedTest(t *testing.T) {
	root := t.TempDir()
	test := selector.Test{Package: "./p", Name: "TestParent/child"}
	warnings, err := recordSelected(context.Background(), spec{Root: root, ID: "run"},
		&reservedSlot{path: root, number: 1}, slot.Image{Sealed: true},
		[]job{{packagePath: "./p", tests: []selector.Test{test}}},
		[]ledger.Result{{ID: test.ID(), Status: "passed"}}, nil)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "subtest") {
		t.Fatalf("warnings=%v error=%v", warnings, err)
	}
	if _, err := os.Stat(filepath.Join(root, ".cache/verify/recording")); !os.IsNotExist(err) {
		t.Fatalf("subtest request started recording: %v", err)
	}
}

func TestRecordingDoesNotRepeatUntracedRetry(t *testing.T) {
	for _, tc := range []struct {
		name, trace string
		result      evidence.RecordResult
		err         error
		want        bool
	}{
		{name: "trace failed before retry", trace: "trace", err: errors.New("trace"), want: true},
		{name: "trace failed after retry", trace: "trace", err: errors.New("retry"),
			result: evidence.RecordResult{RetriedUntraced: true}},
		{name: "untraced retry failed", trace: "trace",
			result: evidence.RecordResult{RetriedUntraced: true}},
		{name: "trace passed", trace: "trace", result: evidence.RecordResult{
			Fresh: evidence.FreshResult{Completed: true, Passed: true}}},
		{name: "already untraced", err: errors.New("failure")},
		{name: "unsafe temporary directory", trace: "trace", err: errRecordingTMPDIR},
		{name: "unsafe Go temporary directory", trace: "trace", err: errRecordingGoTMPDIR},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := retryRecording(tc.trace, tc.result, tc.err); got != tc.want {
				t.Fatalf("retry=%t want=%t", got, tc.want)
			}
		})
	}
}

func TestRecordingKeepsTMPDIRUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name, expected string
		present        bool
		env            []string
		refused        bool
	}{
		{"absent stays absent", "", false, []string{"PATH=/bin"}, false},
		{"present stays present", "/tmp/task", true, []string{"TMPDIR=/tmp/task"}, false},
		{"absent was set", "", false, []string{"TMPDIR=/cache"}, true},
		{"present was changed", "/tmp/task", true, []string{"TMPDIR=/cache"}, true},
		{"present was removed", "/tmp/task", true, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkRecordingTMPDIR(tc.env, tc.expected, tc.present)
			if errors.Is(err, errRecordingTMPDIR) != tc.refused {
				t.Fatalf("error=%v refused=%t", err, tc.refused)
			}
		})
	}
}

func TestRecordingKeepsGoTMPDIRUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name, expected string
		present        bool
		env            []string
		refused        bool
	}{
		{"absent stays absent", "", false, []string{"PATH=/bin"}, false},
		{"present stays present", "/cache/task", true, []string{"GOTMPDIR=/cache/task"}, false},
		{"absent was set", "", false, []string{"GOTMPDIR=/cache"}, true},
		{"present was changed", "/cache/task", true, []string{"GOTMPDIR=/cache"}, true},
		{"present was removed", "/cache/task", true, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkRecordingGoTMPDIR(tc.env, tc.expected, tc.present)
			if errors.Is(err, errRecordingGoTMPDIR) != tc.refused {
				t.Fatalf("error=%v refused=%t", err, tc.refused)
			}
		})
	}
}

func TestTraceLauncherUsesPlainMode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "path with ' quotes")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "verify-trace.bin")
	script := "#!/bin/sh\nprintf '%s\\n' \"$TETRA_VERIFY_OBSERVE_ROOT\" \"$@\"\n"
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(dir, "image")
	launcher, err := writePlainTraceLauncher(dir, image, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	launcherSource, err := os.ReadFile(launcher)
	if err != nil || !strings.Contains(string(launcherSource), "/usr/bin/env -u SHLVL") {
		t.Fatalf("launcher does not remove its shell-only environment: %v", err)
	}
	output, err := exec.Command(launcher, "-report", "report", "--", "/test").Output()
	if err != nil || string(output) != image+"\n-plain\n-report\nreport\n--\n/test\n" {
		t.Fatalf("launcher output=%q error=%v", output, err)
	}
}

func TestTraceLauncherPreservesRecordedEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name, underscore string
		present          bool
	}{
		{"present", "/path/with ' quotes", true},
		{"empty", "", true},
		{"absent", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			binary := filepath.Join(dir, "verify-trace.bin")
			script := "#!/bin/sh\n/usr/bin/tr '\\000' '\\n' < /proc/$$/environ\n"
			if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			env := []string{"PATH=/usr/bin:/bin"}
			if tc.present {
				env = append(env, "_="+tc.underscore)
			}
			launcher, err := writePlainTraceLauncher(dir, dir, env)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(launcher)
			cmd.Env = env
			output, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			var value string
			var present bool
			for _, line := range strings.Split(string(output), "\n") {
				if got, ok := strings.CutPrefix(line, "_="); ok {
					value, present = got, true
				}
			}
			if value != tc.underscore || present != tc.present {
				t.Fatalf("underscore=%q present=%t, want %q present=%t",
					value, present, tc.underscore, tc.present)
			}
		})
	}
}

func TestTraceLauncherIsolatesAdmissionKeeper(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x86-64 tracing")
	}
	dir := t.TempDir()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-p=1", "-o", filepath.Join(dir, "verify-trace.bin"),
		"./tools/internal/verify/evidence/cmd/verify-trace")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build tracer: %v: %s", err, output)
	}
	launcher, err := writePlainTraceLauncher(dir, root, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/bash", "-c",
		`cat <&3 >/dev/null 2>&1 & exec "$@"`, "fixture", launcher,
		"-report", filepath.Join(dir, "report.json"), "--", "/bin/true")
	cmd.ExtraFiles = []*os.File{read}
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("trace with an unrelated admission child: %v: %s", err, output)
	}
}

func TestRecordingUsesGoTestControlFlags(t *testing.T) {
	probe := &shadowBinaryProbe{}
	recorder := measuredExecutor{inner: probe, binary: "test-binary"}
	job := verifyexec.Job{Class: "interactive", Argv: []string{"test-binary", "-test.run=^TestOne$"}}
	if _, err := recorder.Run(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	args := strings.Join(probe.job.Argv, " ")
	if !strings.Contains(args, "-test.paniconexit0") ||
		!strings.Contains(args, "-test.timeout=10m0s") {
		t.Fatalf("recorded arguments = %v", probe.job.Argv)
	}
}

func TestRecordingEnvironmentMatchesGoTestPWDAndPath(t *testing.T) {
	dir := t.TempDir()
	goBin := filepath.Join(dir, "go")
	if err := os.WriteFile(goBin, []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	env, err := goTestEnvironment([]string{"PATH=" + dir, "PWD=/old", "KEEP=value"}, "/new")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{}
	for _, item := range env {
		key, value, _ := strings.Cut(item, "=")
		values[key] = value
	}
	if values["PWD"] != "/new" || values["PATH"] != dir+string(os.PathListSeparator)+dir ||
		values["KEEP"] != "value" {
		t.Fatalf("record environment=%v", values)
	}
	if _, err := goTestEnvironment([]string{"PATH=/missing"}, "/new"); err == nil {
		t.Fatal("missing Go executable was accepted")
	}
}
