//go:build linux

package full

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/slot"
)

type fixtureSlots struct {
	source       string
	base         string
	count        int
	created      []*fixtureLease
	uncertain    bool
	moduleChange bool
	toolchain    string
}

type fixtureLease struct {
	path  string
	image slot.Image
	id    string
	kept  bool
}

func (p *fixtureSlots) Acquire(ctx context.Context, level slot.Level) (SlotLease, error) {
	p.count++
	path := filepath.Join(p.base, "slot")
	image, err := slot.Capture(ctx, p.source, path, slot.Manifest{Scratch: []string{".cache"}},
		nil, level)
	if image.Created {
		lease := &fixtureLease{path: path, image: image}
		p.created = append(p.created, lease)
		id, idErr := slot.Identity(context.Background(), path)
		if idErr != nil {
			p.uncertain = true
			return nil, errors.Join(err, idErr)
		}
		lease.id = id
		lease.kept = true
		if err == nil {
			moduleDir := filepath.Join(path, ".cache/gomodcache/golang.org")
			if err := os.MkdirAll(moduleDir, 0o700); err != nil {
				return nil, err
			}
			toolchain := fmt.Sprintf("toolchain@v0.0.1-go1.26.5.%s-%s", runtime.GOOS, runtime.GOARCH)
			root := p.toolchain
			if root == "" {
				root = runtime.GOROOT()
			}
			if err := os.Symlink(root, filepath.Join(moduleDir, toolchain)); err != nil {
				return nil, err
			}
			if p.moduleChange {
				path := filepath.Join(moduleDir, "changed")
				if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
					return nil, err
				}
			}
			return lease, nil
		}
	}
	return nil, err
}

func (f *fixtureLease) Path() string      { return f.path }
func (f *fixtureLease) Image() slot.Image { return f.image }
func (f *fixtureLease) Release(ctx context.Context, keep bool) error {
	if keep {
		f.kept = true
		return nil
	}
	err := f.cleanup(ctx)
	if err == nil {
		f.kept = false
	}
	return err
}

func (f *fixtureLease) cleanup(ctx context.Context) error {
	identity, err := slot.Identity(ctx, f.path)
	if err != nil {
		return err
	}
	if identity != f.id {
		return errors.New("fixture slot identity changed; retained")
	}
	return slot.Cleanup(ctx, f.path, []string{".cache"})
}

// fixtureMaps uses the real instrumentation and coverage parser for the one
// fixture test. The fixture has no child processes to add to its coverage.
type fixtureMaps struct {
	executor verifyexec.Executor
	env      map[string]string
}

func (f *fixtureMaps) BindMapExecutor(executor verifyexec.Executor) error {
	f.executor = executor
	return nil
}

func (f *fixtureMaps) Collect(ctx context.Context, lease SlotLease,
	tests []string,
) ([]MapResult, error) {
	return f.CollectFresh(ctx, lease, tests)
}

func (f *fixtureMaps) CollectFresh(ctx context.Context, lease SlotLease,
	tests []string,
) ([]MapResult, error) {
	var results []MapResult
	for _, id := range tests {
		const prefix = "./compiler/example/"
		if !strings.HasPrefix(id, prefix) {
			return nil, fmt.Errorf("unexpected fixture test %s", id)
		}
		if err := f.collect(ctx, lease, strings.TrimPrefix(id, prefix)); err != nil {
			return nil, err
		}
		results = append(results, MapResult{Test: id, Complete: true})
	}
	return results, nil
}

func (f fixtureMaps) collect(ctx context.Context, lease SlotLease, name string) error {
	scratch := filepath.Join(lease.Path(), ".cache", "map-fixture", name)
	for _, name := range []string{"gocache", "gotmp", "cover"} {
		if err := os.MkdirAll(filepath.Join(scratch, name), 0o700); err != nil {
			return err
		}
	}
	profile := filepath.Join(scratch, "cover.out")
	args, extra, err := maps.Instrumentation("./compiler/example", name, profile,
		filepath.Join(scratch, "cover"))
	if err != nil {
		return err
	}
	args = append(append(append([]string{}, args[:5]...), "-json"), args[5:]...)
	moduleCache := filepath.Join(lease.Path(), ".cache/gomodcache")
	env := append(jobEnvironment(f.env, scratch, moduleCache), extra...)
	var output, stderr bytes.Buffer
	deadline, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	outcome, err := f.executor.Run(deadline, verifyexec.Job{RunKey: "fixture-maps",
		Name: "fixture coverage", Class: "cold", Dir: lease.Path(), Env: env, Argv: args,
		CompilerWeight: 1, MemoryMiB: 2048, CPUBudgetSeconds: 240,
		Stdout: &output, Stderr: &stderr})
	if err != nil || outcome.ExitCode != 0 || outcome.CPUBudgetExceeded {
		return fmt.Errorf("fixture instrumentation: %w: %s", err, output.String())
	}
	id := "./compiler/example/" + name
	if _, err := parseGoLog(&output, []string{id}); err != nil {
		return err
	}
	sources, err := maps.SourceTree(lease.Path(), "compiler")
	if err != nil {
		return err
	}
	data, err := os.Open(profile)
	if err != nil {
		return err
	}
	defer data.Close()
	reach, err := maps.Coverage(sources, data,
		map[string]string{"tetra_language/compiler/example/example.go": "compiler/example/example.go"},
		maps.CoverageContext{TestID: id, Image: lease.Image().Digest,
			Complete: true, MatchesPass: true})
	if err != nil || !reach.Complete {
		return errors.Join(errors.New("fixture coverage incomplete"), err)
	}
	return nil
}

type fixtureCancelExecutor struct {
	verifyexec.Executor
	cancel context.CancelFunc
}

type fixtureTrackingExecutor struct {
	verifyexec.Executor
	uncertain bool
	mu        sync.Mutex
	jobs      []verifyexec.Job
}

func (f *fixtureTrackingExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.mu.Unlock()
	outcome, err := f.Executor.Run(ctx, job)
	if err != nil {
		f.mu.Lock()
		f.uncertain = true
		f.mu.Unlock()
	}
	return outcome, err
}

func (f fixtureCancelExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	if job.Name == "merge.go" {
		f.cancel()
		return verifyexec.Outcome{}, ctx.Err()
	}
	return f.Executor.Run(ctx, job)
}

func writeFixtureFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fixtureLatest(t *testing.T, opts Options) (string, fullRecord) {
	t.Helper()
	entries, err := os.ReadDir(opts.RunDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("read fixture runs: %v", err)
	}
	dir := filepath.Join(opts.RunDir, entries[len(entries)-1].Name())
	data, err := os.ReadFile(filepath.Join(dir, "full.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record fullRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	return dir, record
}

func cleanRetainedFixture(t *testing.T, provider *fixtureSlots, tracked *fixtureTrackingExecutor) {
	t.Helper()
	if tracked.uncertain || provider.uncertain || len(provider.created) == 0 {
		t.Fatal("cannot recover an uncertain fixture slot")
	}
	lease := provider.created[len(provider.created)-1]
	if !lease.kept {
		t.Fatal("expected a retained fixture slot")
	}
	if err := lease.cleanup(context.Background()); err != nil {
		t.Fatal(err)
	}
	lease.kept = false
}

func TestFullRealFixture(t *testing.T) {
	base := os.Getenv("TETRA_FULL_INTEGRATION_DIR")
	if base == "" {
		t.Skip("set TETRA_FULL_INTEGRATION_DIR to an isolated Btrfs directory")
	}
	if !filepath.IsAbs(base) {
		t.Fatal("fixture directory must be absolute")
	}
	work, err := os.MkdirTemp(base, "real-full-")
	if err != nil {
		t.Fatal(err)
	}
	retained := false
	defer func() {
		if retained {
			t.Logf("fixture retained at %s", work)
			return
		}
		if err := os.RemoveAll(work); err != nil {
			t.Errorf("remove fixture: %v", err)
		}
	}()
	toolchain := filepath.Join(work, "toolchain")
	copyToolchain := exec.Command("cp", "-a", "--reflink=auto", runtime.GOROOT(), toolchain)
	if output, err := copyToolchain.CombinedOutput(); err != nil {
		t.Fatalf("copy fixture toolchain: %v: %s", err, output)
	}
	if err := filepath.WalkDir(toolchain, func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return os.Chmod(path, info.Mode().Perm()|0o700)
	}); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(work, "source")
	for _, name := range []string{".git/objects", ".git/refs/heads"} {
		if err := os.MkdirAll(filepath.Join(source, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writeFixtureFile(t, source, ".git/HEAD", "ref: refs/heads/main\n")
	writeFixtureFile(t, source, ".git/config", "[core]\nrepositoryformatversion = 0\nbare = false\n")
	writeFixtureFile(t, source, "go.mod", "module tetra_language\n\ngo 1.25.0\n")
	writeFixtureFile(t, source, "compiler/example/example.go",
		"package example\nfunc Value() int { return 7 }\n")
	writeFixtureFile(t, source, "compiler/example/example_test.go", "package example\n"+
		"import \"testing\"\nfunc TestFixture(t *testing.T) { if Value() != 7 { t.Fatal(\"bad\") } }\n")
	const script = "#!/bin/bash\nexit 0\n"
	writeFixtureFile(t, source, "scripts/ci/test.sh", script)
	writeFixtureFile(t, source, "scripts/ci/test-all.sh", script)
	_, inventory := readTestInventory(t)
	inventory.LiveOnly = nil
	hash := sha256.Sum256([]byte(script))
	inventory.ScriptSHA256 = hex.EncodeToString(hash[:])
	inventory.QuickScriptSHA256 = inventory.ScriptSHA256
	inventory.Environment["GOWORK"] = "off"
	inventory.Environment["GOROOT"] = toolchain
	for i := range inventory.Legs {
		leg := &inventory.Legs[i]
		if leg.ID == "cold.function-maps" {
			continue
		}
		leg.Kind, leg.Validator = "command", "none"
		leg.CommandLines = []string{"true"}
		leg.CPUSeconds, leg.WallSeconds, leg.MemoryMiB = 240, 240, 2048
		if leg.ID == "merge.go" {
			leg.Kind = "go"
			leg.CommandLines = []string{"go test -json -count=1 ./compiler/example"}
			leg.Cases = nil
		}
		if leg.ID == "cold.sharded-historical-soaks" {
			leg.Kind = "sharded"
			leg.Patterns = []string{"./compiler/example"}
			leg.ShardConfig, leg.Durations = "", ""
			leg.ShardLimits = &shardLimits{WallSeconds: 240, DefaultCPUSeconds: 240,
				PackageCPUSeconds: map[string]float64{}, Basis: "fixture only"}
		}
	}
	data, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	inventoryPath := filepath.Join(source, "scripts/ci/test-tiers.json")
	if err := os.WriteFile(inventoryPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	executor, err := admission.New(admission.Config{})
	if err != nil || executor.Limitation() != "" {
		t.Fatalf("full admission is unavailable: %v", err)
	}
	tracked := &fixtureTrackingExecutor{Executor: executor}
	provider := &fixtureSlots{source: source, base: work, toolchain: toolchain}
	defer func() {
		if tracked.uncertain || provider.uncertain {
			retained = true
			return
		}
		for _, lease := range provider.created {
			if lease.kept {
				if err := lease.cleanup(context.Background()); err != nil {
					t.Errorf("fixture slot retained: %v", err)
					retained = true
				}
			}
		}
	}()
	var output bytes.Buffer
	opts := Options{Root: source, AnchorDir: filepath.Join(work, "anchors"),
		RunDir: filepath.Join(work, "runs"), Slots: provider, Output: &output,
		Maps:              &fixtureMaps{executor: tracked, env: inventory.Environment},
		EnvironmentDigest: testEnvironmentDigest,
		VerifyImage:       func(context.Context, SlotLease) error { return nil }}
	services := verify.Services{Executor: tracked}
	if code, err := Run(context.Background(), opts, services); code != 4 || err != nil {
		t.Fatalf("no anchor: code=%d err=%v", code, err)
	}
	opts.Cold = true
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("cold: code=%d err=%v output=%s", code, err, output.String())
	}
	if _, err := LoadAnchor(source, opts.AnchorDir); err != nil {
		t.Fatalf("load anchor: %v", err)
	}
	opts.Cold = false
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("ordinary: code=%d err=%v output=%s", code, err, output.String())
	}
	if !strings.Contains(output.String(), "everything ran fresh") {
		t.Fatal("ordinary receipt did not disclose fresh execution")
	}
	binder := &fixtureBinder{paths: []string{"notes.txt"}}
	opts.Proofs = binder
	writeFixtureFile(t, source, "notes.txt", "unrelated edit\n")
	tracked.mu.Lock()
	before := len(tracked.jobs)
	tracked.mu.Unlock()
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("proven full: code=%d err=%v output=%s", code, err, output.String())
	}
	proofDir, proofRecord := fixtureLatest(t, opts)
	proofReceipt, err := ledger.ReadReceipt(proofDir)
	if err != nil || proofReceipt.RequireFullCheck() != nil || proofRecord.Fresh ||
		proofRecord.AuditSeed == nil || len(proofRecord.AuditTests) != 1 {
		t.Fatalf("proof receipt=%+v record=%+v err=%v", proofReceipt, proofRecord, err)
	}
	proofCount, omittedPackages := 0, 0
	for _, leg := range proofRecord.Legs {
		omittedPackages += len(leg.OmittedPackages)
		for _, test := range leg.Tests {
			if test.ID == "./compiler/example/TestFixture" && test.Proof != "" {
				proofCount++
			}
		}
	}
	if proofCount != 2 || omittedPackages != 2 ||
		!strings.Contains(output.String(), "passed or proven unchanged since cold run 1 on tree") {
		t.Fatalf("proofs=%d omitted packages=%d output=%s", proofCount, omittedPackages, output.String())
	}
	tracked.mu.Lock()
	jobs := append([]verifyexec.Job{}, tracked.jobs[before:]...)
	tracked.mu.Unlock()
	audited := false
	for _, job := range jobs {
		if job.Name == "merge.go" || job.Name == "fixture coverage" ||
			strings.HasPrefix(job.Name, "build tetra_language/compiler/example") {
			t.Fatalf("fully omitted package was built or run: %s", job.Name)
		}
		audited = audited || job.Name == "audit ./compiler/example/TestFixture"
	}
	if !audited {
		t.Fatal("proof audit did not run the sampled test")
	}
	writeFixtureFile(t, source, "compiler/example/example_test.go", "package example\n"+
		"import \"testing\"\nfunc TestFixture(t *testing.T) { if Value() != 7 { t.Fatal(\"bad\") } }\n"+
		"func TestFresh(t *testing.T) {}\n")
	tracked.mu.Lock()
	before = len(tracked.jobs)
	tracked.mu.Unlock()
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("mixed full: code=%d err=%v output=%s", code, err, output.String())
	}
	mixedDir, mixed := fixtureLatest(t, opts)
	if mixed.Fresh {
		t.Fatal("mixed run did not use the anchored proof")
	}
	mixedReceipt, err := ledger.ReadReceipt(mixedDir)
	if err != nil {
		t.Fatal(err)
	}
	freshCount := 0
	for _, result := range mixedReceipt.Results {
		if result.ID == "./compiler/example/TestFresh" && result.Status == "passed" &&
			result.Proof == "" {
			freshCount++
		}
	}
	if freshCount != 1 {
		t.Fatalf("unanchored test did not run fresh: %+v", mixedReceipt.Results)
	}
	tracked.mu.Lock()
	jobs = append([]verifyexec.Job{}, tracked.jobs[before:]...)
	tracked.mu.Unlock()
	goSkip, shardSkip, freshMap := false, false, false
	for _, job := range jobs {
		joined := strings.Join(job.Argv, " ")
		goSkip = goSkip || (job.Name == "merge.go" && strings.Contains(joined, "-skip=^(TestFixture)$"))
		shardSkip = shardSkip || (strings.HasPrefix(job.Name, "shard ") &&
			strings.Contains(joined, "-test.skip=^(TestFixture)$"))
		freshMap = freshMap || (job.Name == "fixture coverage" && strings.Contains(joined, "TestFresh"))
	}
	if !goSkip || !shardSkip || !freshMap {
		t.Fatalf("unsharded skip=%t sharded skip=%t fresh map=%t", goSkip, shardSkip, freshMap)
	}
	binder.paths = []string{"compiler/runtime/memrt.h"}
	writeFixtureFile(t, source, "compiler/runtime/memrt.h", "native change\n")
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("native edit: code=%d err=%v", code, err)
	}
	_, native := fixtureLatest(t, opts)
	if !native.Fresh {
		t.Fatal("native edit reused a proof")
	}
	binder.paths = []string{"notes.txt"}
	provider.moduleChange = true
	bindCalls := binder.calls
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("module cache edit: code=%d err=%v", code, err)
	}
	_, changedCache := fixtureLatest(t, opts)
	if !changedCache.Fresh || binder.calls != bindCalls {
		t.Fatal("changed module cache was used for a proof")
	}
	provider.moduleChange = false
	readme := filepath.Join(toolchain, "README.md")
	original, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(readme)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readme, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readme, []byte("changed toolchain fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	bindCalls = binder.calls
	if code, err := Run(context.Background(), opts, services); code != 0 || err != nil {
		t.Fatalf("toolchain edit: code=%d err=%v", code, err)
	}
	_, changedToolchain := fixtureLatest(t, opts)
	if !changedToolchain.Fresh || binder.calls != bindCalls {
		t.Fatal("changed toolchain was used for a proof")
	}
	if err := os.WriteFile(readme, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(readme, info.Mode().Perm()); err != nil {
		t.Fatal(err)
	}
	opts.Release = true
	if code, err := Run(context.Background(), opts, services); code != 4 || err != nil {
		t.Fatalf("release accepted proofs: code=%d err=%v", code, err)
	}
	opts.Release = false
	// Seed a false equality claim: the real audit must detect the failing test.
	writeFixtureFile(t, source, "compiler/example/example.go",
		"package example\nfunc Value() int { return 8 }\n")
	if code, err := Run(context.Background(), opts, services); code != 2 || err == nil ||
		!strings.Contains(err.Error(), "audit mismatch") {
		t.Fatalf("audit mismatch: code=%d err=%v", code, err)
	}
	mismatchDir, mismatch := fixtureLatest(t, opts)
	if mismatch.AuditSeed == nil {
		t.Fatal("audit mismatch did not record its seed")
	}
	for _, dir := range []string{proofDir, mismatchDir} {
		if _, err := ledger.ReadReceipt(dir); err == nil || !strings.Contains(err.Error(), "affected") {
			t.Fatalf("affected receipt remained acceptable: %s: %v", dir, err)
		}
	}
	cleanRetainedFixture(t, provider, tracked)
	inventory.Legs[0].CommandLines = []string{"exit 1"}
	failedData, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inventoryPath, failedData, 0o600); err != nil {
		t.Fatal(err)
	}
	opts.Cold = true
	if code, err := Run(context.Background(), opts, services); code != 1 || err != nil {
		t.Fatalf("failing cold: code=%d err=%v", code, err)
	}
	cleanRetainedFixture(t, provider, tracked)
	if err := os.WriteFile(inventoryPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	services.Executor = fixtureCancelExecutor{Executor: tracked, cancel: cancel}
	if code, err := Run(ctx, opts, services); code != 2 || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled cold: code=%d err=%v", code, err)
	}
	if _, err := os.Stat(filepath.Join(opts.AnchorDir, "2.json")); !os.IsNotExist(err) {
		t.Fatalf("failed or canceled run produced another anchor: %v", err)
	}
}
