package full

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type fakeLease struct {
	path       string
	releaseErr error
	releases   []bool
	exceptions map[string]slot.ExceptionState
}

func (f *fakeLease) Path() string { return f.path }
func (f *fakeLease) Image() slot.Image {
	return slot.Image{Level: slot.Full, Sealed: true, Digest: "image-1", GitTree: "tree-1",
		Exceptions: f.exceptions}
}
func (f *fakeLease) Release(_ context.Context, keep bool) error {
	f.releases = append(f.releases, keep)
	return f.releaseErr
}

type fakeSlots struct {
	lease    *fakeLease
	acquired int
	warnings []string
	err      error
}

func (f *fakeSlots) Acquire(_ context.Context, level slot.Level) (SlotLease, error) {
	if level != slot.Full {
		return nil, errors.New("full image was not requested")
	}
	f.acquired++
	return f.lease, f.err
}

func (f *fakeSlots) ReservationWarnings() []string { return f.warnings }

func TestFullReservationWarningsInReceipt(t *testing.T) {
	for _, tc := range []struct {
		fail, wrapped bool
	}{
		{false, false}, {true, false}, {false, true}, {true, true},
	} {
		t.Run(fmt.Sprintf("acquire_failure=%t/wrapped=%t", tc.fail, tc.wrapped), func(t *testing.T) {
			opts, plan, raw, slots, _ := machineFixture(t)
			slots.warnings = []string{"slot 1 cleanup used inline fallback: fixture"}
			if tc.fail {
				slots.err = errors.New("fixture acquisition failure")
			}
			if tc.wrapped {
				opts.Slots = &heldProvider{inner: slots}
			}
			code, err := runPlan(context.Background(), opts,
				verify.Services{Executor: &fakeExecutor{}}, plan, raw)
			if tc.fail != (err != nil) || tc.fail != (code != 0) {
				t.Fatalf("code=%d error=%v", code, err)
			}
			runs, err := os.ReadDir(opts.RunDir)
			if err != nil || len(runs) != 1 {
				t.Fatalf("runs=%v error=%v", runs, err)
			}
			receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, runs[0].Name()))
			if err != nil || !slices.Contains(receipt.Warnings, slots.warnings[0]) {
				t.Fatalf("receipt warnings=%v error=%v", receipt.Warnings, err)
			}
		})
	}
}

type fakeMaps struct {
	called   int
	err      error
	results  []MapResult
	executor verifyexec.Executor
	mapJobs  int
	accepted int
}

func (f *fakeMaps) BindMapExecutor(executor verifyexec.Executor) error {
	f.executor = executor
	return nil
}

func testEnvironmentDigest(_ SlotLease, env []string) (string, error) {
	return DigestEnvironment(env)
}

func (f *fakeMaps) Collect(ctx context.Context, _ SlotLease, tests []string) ([]MapResult, error) {
	f.called++
	for i := 0; i < f.mapJobs; i++ {
		if _, err := f.executor.Run(ctx, verifyexec.Job{Name: "map job"}); err == nil {
			f.accepted++
		}
	}
	if f.results != nil || f.err != nil {
		return f.results, f.err
	}
	results := make([]MapResult, 0, len(tests))
	for _, id := range tests {
		results = append(results, MapResult{Test: id, Complete: true})
	}
	return results, nil
}

type fakeExecutor struct {
	mu      sync.Mutex
	jobs    []verifyexec.Job
	fail    string
	broken  string
	started chan struct{}
	resume  chan struct{}
}

type proposedProof struct{ calls []string }

func (p *proposedProof) Skip(_ context.Context, id string) (string, error) {
	p.calls = append(p.calls, id)
	return "N3 equal output since cold run 1", nil
}

func (f *fakeExecutor) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.mu.Unlock()
	if f.started != nil && job.Name == "go-tests" {
		close(f.started)
		select {
		case <-f.resume:
		case <-ctx.Done():
			return verifyexec.Outcome{}, ctx.Err()
		}
	}
	if job.Name == f.broken {
		return verifyexec.Outcome{}, errors.New("scope state unknown")
	}
	if job.Name == "tool versions" {
		_, _ = fmt.Fprintln(job.Stdout, "go version go1.26.5 linux/amd64")
		_, _ = fmt.Fprintln(job.Stdout, "GNU bash, version 5.2")
		_, _ = fmt.Fprintln(job.Stdout, "git version 2.45.0")
		return verifyexec.Outcome{}, nil
	}
	if job.Name == "go toolchain path" {
		_, _ = fmt.Fprintln(job.Stdout, filepath.Join(job.Dir, ".toolchain"))
		return verifyexec.Outcome{}, nil
	}
	if job.Name == "go launcher path" {
		_, _ = fmt.Fprintln(job.Stdout, filepath.Join(job.Dir, ".toolchain", "launcher"))
		return verifyexec.Outcome{}, nil
	}
	if job.Name == "go list" {
		_ = json.NewEncoder(job.Stdout).Encode(map[string]any{
			"ImportPath": "tetra_language/sample", "Dir": filepath.Join(job.Dir, "sample"),
			"TestGoFiles": []string{"sample_test.go"},
		})
		return verifyexec.Outcome{}, nil
	}
	if job.Name == "go-tests" {
		encoder := json.NewEncoder(job.Stdout)
		for _, event := range []goEvent{
			{Action: "run", Package: "tetra_language/sample", Test: "TestPass"},
			{Action: "output", Package: "tetra_language/sample", Test: "TestPass",
				Output: "--- PASS: TestPass (0.00s)\n"},
			{Action: "pass", Package: "tetra_language/sample", Test: "TestPass"},
			{Action: "pass", Package: "tetra_language/sample"},
		} {
			_ = encoder.Encode(event)
		}
	}
	if job.Name == f.fail {
		return verifyexec.Outcome{ExitCode: 1}, nil
	}
	return verifyexec.Outcome{}, nil
}

func machineFixture(t *testing.T) (Options, tierInventory, []byte, *fakeSlots, *fakeMaps) {
	t.Helper()
	root := t.TempDir()
	image := filepath.Join(root, "slot")
	if err := os.MkdirAll(filepath.Join(image, "scripts/ci"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(image, ".toolchain"), 0o700); err != nil {
		t.Fatal(err)
	}
	launcher := filepath.Join(image, ".toolchain", "launcher")
	if err := os.WriteFile(launcher, []byte("go"), 0o700); err != nil {
		t.Fatal(err)
	}
	inventory := tierInventory{State: "complete", Environment: map[string]string{
		"GOTOOLCHAIN": "go1.26.5", "TETRA_MEMORY_SOAK_TIER": "unset"}, Legs: []inventoryLeg{
		{ID: "first", Kind: "command", Class: "merge", CommandLines: []string{"true"},
			CPUSeconds: 20, WallSeconds: 20, Validator: "none"},
		{ID: "go-tests", Kind: "go", Class: "cold", CommandLines: []string{"go test -json ./sample"},
			Cases: []string{"./sample/TestPass"}, CPUSeconds: 20, WallSeconds: 20, Validator: "none"},
		{ID: "last", Kind: "command", Class: "cold", CommandLines: []string{"true"},
			CPUSeconds: 20, WallSeconds: 20, Validator: "none"},
		{ID: "maps", Kind: "maps", Class: "cold", CPUSeconds: 20, WallSeconds: 20},
	}}
	raw, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	inventoryPath := filepath.Join(image, "scripts/ci/test-tiers.json")
	if err := os.WriteFile(inventoryPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	slots := &fakeSlots{lease: &fakeLease{path: image}}
	maps := &fakeMaps{}
	opts := Options{Root: root, Cold: true, Output: &bytes.Buffer{}, Slots: slots, Maps: maps,
		AnchorDir: filepath.Join(root, "anchors"), RunDir: filepath.Join(root, "runs"),
		VerifyImage: func(context.Context, SlotLease) error { return nil }}
	return opts, inventory, raw, slots, maps
}

func TestMachineColdAndFreshOrdinary(t *testing.T) {
	opts, plan, raw, slots, maps := machineFixture(t)
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 0 || err != nil || slots.acquired != 1 || maps.called != 1 ||
		len(slots.lease.releases) != 1 || slots.lease.releases[0] {
		t.Fatalf("cold: code=%d err=%v slots=%+v maps=%+v", code, err, slots, maps)
	}
	anchor, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
	if err != nil || anchor.Number != 1 || anchor.Receipt.Image != "image-1" ||
		anchor.Receipt.GitTree != "tree-1" || anchor.Tests["./sample/TestPass"].Status != "passed" {
		t.Fatalf("anchor=%+v error=%v", anchor, err)
	}
	opts.Cold = false
	proofs := &proposedProof{}
	code, err = runPlan(context.Background(), opts,
		verify.Services{Executor: executor, Narrower: proofs}, plan, raw)
	if code != 0 || err != nil || slots.acquired != 2 || maps.called != 2 {
		t.Fatalf("ordinary: code=%d err=%v", code, err)
	}
	if len(proofs.calls) != 0 {
		t.Fatalf("proof requests: %v", proofs.calls)
	}
	for _, job := range executor.jobs {
		if job.Class != "cold" || job.CPUBudgetSeconds <= 0 || job.Dir != slots.lease.path {
			t.Fatalf("unbounded or wrong-image job: %+v", job)
		}
	}
	if !strings.Contains(opts.Output.(*bytes.Buffer).String(), "everything ran fresh") {
		t.Fatal("fresh execution was not disclosed")
	}
	runs, err := os.ReadDir(opts.RunDir)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs=%v error=%v", runs, err)
	}
	for _, run := range runs {
		receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, run.Name()))
		if err != nil || receipt.RequireFullCheck() != nil {
			t.Fatalf("receipt=%+v error=%v", receipt, err)
		}
		for _, result := range receipt.Results {
			if result.Status != "passed" || result.Proof != "" {
				t.Fatalf("unexpected proof reuse: %+v", result)
			}
		}
	}
}

func TestMachineColdAcceptsAnEmptyExceptionMap(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	slots.lease.exceptions = map[string]slot.ExceptionState{}
	code, err := runPlan(context.Background(), opts,
		verify.Services{Executor: &fakeExecutor{}}, plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
}

func TestFullRunUsesShowCompatibleIDAndOwnerLock(t *testing.T) {
	opts, plan, raw, _, _ := machineFixture(t)
	executor := &fakeExecutor{started: make(chan struct{}), resume: make(chan struct{})}
	t.Cleanup(func() {
		select {
		case <-executor.resume:
		default:
			close(executor.resume)
		}
	})
	done := make(chan error, 1)
	go func() {
		code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
		if code != 0 || err != nil {
			done <- fmt.Errorf("full run: code=%d err=%v", code, err)
			return
		}
		done <- nil
	}()
	select {
	case <-executor.started:
	case err := <-done:
		t.Fatalf("full run ended before the test job: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("full run did not reach the test job")
	}
	runs, err := os.ReadDir(opts.RunDir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("full run directories: %v, %v", runs, err)
	}
	id := runs[0].Name()
	if len(id) != 32 || id[8] != 'T' || id[15] != '-' {
		t.Fatalf("full run ID is not show-compatible: %q", id)
	}
	if _, err := time.Parse("20060102T150405", id[:15]); err != nil {
		t.Fatal(err)
	}
	if _, err := hex.DecodeString(id[16:]); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(opts.RunDir, id)
	owner, err := os.OpenFile(filepath.Join(path, "owner.lock"), os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	err = syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != syscall.EWOULDBLOCK {
		t.Fatalf("active full owner lock: %v", err)
	}
	close(executor.resume)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(owner.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatalf("finished full owner lock: %v", err)
	}
	defer syscall.Flock(int(owner.Fd()), syscall.LOCK_UN)
	if _, err := ledger.ReadReceipt(path); err != nil {
		t.Fatalf("finished full receipt: %v", err)
	}
}

func TestFullJobEnvironmentRejectsSecretsAndGuardVariables(t *testing.T) {
	base := []string{"PATH=/usr/bin:/bin", "HOME=/private", "AWS_SECRET_ACCESS_KEY=hidden",
		"HEAVY_SLOTS=4", "W3_SESSION=caller", "TETRA_MEMORY_SOAK_TIER=light"}
	env := jobEnvironmentFrom(base, map[string]string{"GOAMD64": "v1"}, "/scratch", "/modules")
	values := map[string]string{}
	for _, item := range env {
		name, value, ok := strings.Cut(item, "=")
		if !ok {
			t.Fatalf("invalid environment entry: %q", item)
		}
		values[name] = value
	}
	for _, name := range []string{"AWS_SECRET_ACCESS_KEY", "HEAVY_SLOTS", "W3_SESSION",
		"TETRA_MEMORY_SOAK_TIER"} {
		if _, ok := values[name]; ok {
			t.Fatalf("unexpected full-job variable %s", name)
		}
	}
	if values["HOME"] != "/private" || values["GOMODCACHE"] != "/modules" ||
		values["GOCACHE"] != "/scratch/gocache" {
		t.Fatal("required full-job environment was not preserved")
	}
}

func TestFullLeaseEnvironmentIsPassedToEveryJob(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	opts.LeaseEnvironment = func(lease SlotLease, env []string) ([]string, error) {
		if lease != slots.lease {
			t.Fatal("environment received a different lease")
		}
		filtered := make([]string, 0, len(env)+1)
		for _, entry := range env {
			if !strings.HasPrefix(entry, "GOROOT=") {
				filtered = append(filtered, entry)
			}
		}
		return append(filtered, "GOROOT=/sealed/toolchain"), nil
	}
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 0 || err != nil || len(executor.jobs) == 0 {
		t.Fatalf("code=%d err=%v jobs=%d", code, err, len(executor.jobs))
	}
	for _, job := range executor.jobs {
		found := false
		for _, item := range job.Env {
			found = found || item == "GOROOT=/sealed/toolchain"
		}
		if !found {
			t.Fatalf("job %s lacks lease environment: %v", job.Name, job.Env)
		}
	}
}

func TestFullLeaseEnvironmentFailureKeepsSlot(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	opts.LeaseEnvironment = func(SlotLease, []string) ([]string, error) {
		return nil, errors.New("unsafe toolchain")
	}
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 2 || err == nil || len(executor.jobs) != 0 || len(slots.lease.releases) != 1 ||
		!slots.lease.releases[0] {
		t.Fatalf("code=%d err=%v jobs=%d releases=%v", code, err,
			len(executor.jobs), slots.lease.releases)
	}
}

func TestFullRequiresLiveImageVerificationBeforeAndAfterJobs(t *testing.T) {
	for _, failAt := range []int{1, 2} {
		t.Run(strconv.Itoa(failAt), func(t *testing.T) {
			opts, plan, raw, slots, _ := machineFixture(t)
			calls := 0
			opts.VerifyImage = func(context.Context, SlotLease) error {
				calls++
				if calls == failAt {
					return errors.New("live image differs")
				}
				return nil
			}
			executor := &fakeExecutor{}
			code, err := runPlan(context.Background(), opts,
				verify.Services{Executor: executor}, plan, raw)
			if code != 2 || err == nil || calls != failAt || len(slots.lease.releases) != 1 ||
				!slots.lease.releases[0] {
				t.Fatalf("code=%d calls=%d release=%v err=%v", code, calls, slots.lease.releases, err)
			}
			if failAt == 1 && len(executor.jobs) != 0 {
				t.Fatal("a job started before live trust was verified")
			}
			if _, err := os.Stat(filepath.Join(opts.AnchorDir, "1.json")); !os.IsNotExist(err) {
				t.Fatalf("unverified run created an anchor: %v", err)
			}
		})
	}
}

func TestMachineFailuresWriteNoAnchor(t *testing.T) {
	for _, tc := range []struct {
		name, fail, broken string
		mapError           bool
		releaseError       bool
		want               int
		wantJobs           int
	}{
		{"leg failure continues", "first", "", false, false, 1, 6},
		{"unknown scope stops", "", "first", false, false, 2, 4},
		{"maps fail", "", "", true, false, 2, 6},
		{"release fails", "", "", false, true, 2, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, plan, raw, slots, maps := machineFixture(t)
			executor := &fakeExecutor{fail: tc.fail, broken: tc.broken}
			if tc.mapError {
				maps.err = errors.New("incomplete maps")
			}
			if tc.releaseError {
				slots.lease.releaseErr = errors.New("scope unknown")
			}
			code, _ := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
			if code != tc.want || len(executor.jobs) != tc.wantJobs {
				t.Fatalf("code=%d jobs=%d", code, len(executor.jobs))
			}
			if _, err := os.Stat(filepath.Join(opts.AnchorDir, "1.json")); !os.IsNotExist(err) {
				t.Fatalf("failure created an anchor: %v", err)
			}
			if !tc.releaseError && (len(slots.lease.releases) != 1 || !slots.lease.releases[0]) {
				t.Fatalf("failure did not retain the image: %v", slots.lease.releases)
			}
		})
	}
}
func TestMachineCancellationAndColdLock(t *testing.T) {
	opts, plan, raw, slots, _ := machineFixture(t)
	opts.ColdLockDir = filepath.Join(opts.Root, "shared-cold-lock")
	executor := &fakeExecutor{started: make(chan struct{}), resume: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan int, 1)
	go func() {
		code, _ := runPlan(ctx, opts, verify.Services{Executor: executor}, plan, raw)
		finished <- code
	}()
	<-executor.started
	other := &fakeExecutor{}
	otherOpts := opts
	otherOpts.AnchorDir = filepath.Join(opts.Root, "other-checkout-anchors")
	code, err := runPlan(context.Background(), otherOpts, verify.Services{Executor: other}, plan, raw)
	if code != 4 || err != nil || len(other.jobs) != 0 ||
		!strings.Contains(opts.Output.(*bytes.Buffer).String(), "pid ") {
		t.Fatalf("cold lock: code=%d err=%v jobs=%d", code, err, len(other.jobs))
	}
	cancel()
	if code := <-finished; code != 2 || len(slots.lease.releases) != 1 || !slots.lease.releases[0] {
		t.Fatalf("canceled code=%d releases=%v", code, slots.lease.releases)
	}
	if _, err := os.Stat(filepath.Join(opts.AnchorDir, "1.json")); !os.IsNotExist(err) {
		t.Fatalf("interrupted run created anchor: %v", err)
	}
}

func TestMachineRefusesBeforeJobs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Options, *tierInventory)
	}{
		{"unknown kind", func(_ *Options, p *tierInventory) { p.Legs[2].Kind = "unknown" }},
		{"no budget", func(_ *Options, p *tierInventory) { p.Legs[0].CPUSeconds = 0 }},
		{"no anchor", func(o *Options, _ *tierInventory) { o.Cold = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, plan, raw, slots, _ := machineFixture(t)
			tc.change(&opts, &plan)
			raw, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(slots.lease.path, "scripts/ci/test-tiers.json"),
				raw, 0o600); err != nil {
				t.Fatal(err)
			}
			executor := &fakeExecutor{}
			code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
			if code != 4 || err != nil || len(executor.jobs) != 0 || slots.acquired != 0 {
				t.Fatalf("code=%d err=%v jobs=%d acquired=%d", code, err, len(executor.jobs), slots.acquired)
			}
		})
	}
}

func TestAnchorRejectsTruncationAndMismatches(t *testing.T) {
	opts, plan, raw, _, _ := machineFixture(t)
	services := verify.Services{Executor: &fakeExecutor{}}
	code, err := runPlan(context.Background(), opts, services, plan, raw)
	if code != 0 || err != nil {
		t.Fatal(code, err)
	}
	if _, err := latestAnchor(opts.AnchorDir, opts.RunDir, "different plan"); err == nil {
		t.Fatal("mismatched plan was accepted")
	}
	path := filepath.Join(opts.AnchorDir, "1.json")
	if err := os.WriteFile(path, []byte(`{"body":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw)); err == nil {
		t.Fatal("truncated anchor was accepted")
	}
}

func TestAnchorRejectsInvalidDurableReceipt(t *testing.T) {
	for _, name := range []string{"ledger", "results", "receipt"} {
		t.Run(name, func(t *testing.T) {
			opts, plan, raw, slots, _ := machineFixture(t)
			executor := &fakeExecutor{}
			services := verify.Services{Executor: executor}
			code, err := runPlan(context.Background(), opts, services, plan, raw)
			if code != 0 || err != nil {
				t.Fatalf("cold: code=%d err=%v", code, err)
			}
			anchor, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
			if err != nil {
				t.Fatal(err)
			}
			runPath := filepath.Join(opts.RunDir, anchor.Receipt.Run)
			var path string
			var content []byte
			switch name {
			case "ledger":
				path, content = filepath.Join(runPath, "ledger.jsonl"), []byte("invalid\n")
			case "results":
				path, content = filepath.Join(runPath, "results.jsonl"), []byte("invalid\n")
			case "receipt":
				path, content = filepath.Join(runPath, "receipt.json"), []byte(`{"status":"passed"}`)
			}
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw)); err == nil {
				t.Fatal("invalid durable receipt was accepted")
			}
			opts.Cold = false
			jobs := len(executor.jobs)
			if code, err := runPlan(context.Background(), opts, services, plan, raw); code != 4 ||
				err != nil || len(executor.jobs) != jobs || slots.acquired != 1 {
				t.Fatalf("ordinary: code=%d err=%v", code, err)
			}
		})
	}
}

func TestGoLogNeedsExplicitTerminalResults(t *testing.T) {
	for _, tc := range []struct {
		name string
		log  string
		pass bool
	}{
		{"complete", `{"Action":"output","Package":"tetra_language/x","Test":"TestA",` +
			`"Output":"--- PASS: TestA (0.00s)\n"}` + "\n" +
			`{"Action":"pass","Package":"tetra_language/x","Test":"TestA"}` + "\n" +
			`{"Action":"pass","Package":"tetra_language/x"}` + "\n", true},
		{"synthetic", `{"Action":"pass","Package":"tetra_language/x","Test":"TestA"}` + "\n" +
			`{"Action":"pass","Package":"tetra_language/x"}` + "\n", false},
		{"truncated", `{"Action":"pass"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseGoLog(strings.NewReader(tc.log), []string{"./x/TestA"})
			if (err == nil) != tc.pass {
				t.Fatalf("err=%v pass=%t", err, tc.pass)
			}
		})
	}
}

func TestMachineValidatesArtifactsAndQuotesTokens(t *testing.T) {
	opts, plan, raw, _, _ := machineFixture(t)
	plan.Legs[0].Validator = "file:<report-dir>/missing"
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(opts.Slots.(*fakeSlots).lease.path,
		"scripts/ci/test-tiers.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 1 || err != nil || len(executor.jobs) != 6 {
		t.Fatalf("artifact failure: code=%d err=%v jobs=%d", code, err, len(executor.jobs))
	}
	if _, err := os.Stat(filepath.Join(opts.AnchorDir, "1.json")); !os.IsNotExist(err) {
		t.Fatalf("missing artifact created an anchor: %v", err)
	}
	value := "/tmp/dir with ' ; echo bad"
	command, err := shellTokens("printf %s <run-dir>/file", map[string]string{"run-dir": value})
	if err != nil || command != "printf %s '/tmp/dir with '\\'' ; echo bad'/file" {
		t.Fatalf("unsafe token expansion: %q, %v", command, err)
	}
	_, err = shellTokens("printf '%s' '<run-dir>'", map[string]string{"run-dir": value})
	if err == nil {
		t.Fatal("quoted token was accepted")
	}
}

func TestGoInventoriesMustMatchShards(t *testing.T) {
	plan := tierInventory{Legs: []inventoryLeg{{ID: "go", Kind: "go", Class: "cold"},
		{ID: "shards", Kind: "sharded", Class: "cold"}}}
	results := map[string][]ledger.Result{
		"go":     {{ID: "./sample/TestOne"}, {ID: "./sample/TestOne/sub"}},
		"shards": {{ID: "./sample/TestOne"}},
	}
	if err := compareGoInventories(plan, results); err != nil {
		t.Fatal(err)
	}
	results["shards"] = append(results["shards"], ledger.Result{ID: "./sample/TestMissing"})
	if err := compareGoInventories(plan, results); err == nil {
		t.Fatal("missing unsharded test was accepted")
	}
}

type ageExecutor struct {
	called bool
	output string
}

func (a *ageExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	a.called = true
	_, _ = fmt.Fprintln(job.Stdout, a.output)
	return verifyexec.Outcome{}, nil
}

func TestAnchorCommitAgeUsesValidatedHeads(t *testing.T) {
	for _, tc := range []struct {
		name, old, current, output, want string
		called                           bool
	}{
		{"known", strings.Repeat("a", 40), strings.Repeat("b", 40), "3", "3", true},
		{"unknown", "unknown", strings.Repeat("b", 40), "3", "unknown", false},
		{"invalid output", strings.Repeat("a", 40), strings.Repeat("b", 40), "bad", "unknown", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			executor := &ageExecutor{output: tc.output}
			age, err := anchorCommitAge(context.Background(), executor, "run", "/image", nil,
				tc.old, tc.current)
			if err != nil || age != tc.want || executor.called != tc.called {
				t.Fatalf("age=%s err=%v called=%t", age, err, executor.called)
			}
		})
	}
}
