package full

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/slot"
)

type tierAnchorExecutor struct {
	t     *testing.T
	inner fakeExecutor
	jobs  atomic.Int32
}

func (e *tierAnchorExecutor) Run(ctx context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	for _, value := range job.Env {
		if strings.HasPrefix(value, "TETRA_MEMORY_SOAK_TIER=") {
			e.t.Errorf("cold anchor job %s received %s", job.Name, value)
		}
	}
	e.jobs.Add(1)
	return e.inner.Run(ctx, job)
}

func TestTierColdMutationAnchorEnvironment(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	if err := slot.RequireMetadataHeadroom(context.Background(), base); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_MEMORY_SOAK_TIER", "light")
	opts, plan, raw, slots, _ := machineFixture(t)
	root, err := os.MkdirTemp(base, "tier-anchor-")
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(root, ".cache/source")
	if err := os.MkdirAll(filepath.Join(root, ".cache/v"), 0o700); err != nil {
		t.Fatal(err)
	}
	command := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
			t.Fatalf("btrfs %v: %v: %s", args, err, output)
		}
	}
	t.Cleanup(func() {
		copies, _ := filepath.Glob(filepath.Join(root, ".cache/v/mutant-*"))
		for _, path := range append(copies, source) {
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				continue
			}
			identity, err := slot.RetainedIdentity(context.Background(), path)
			if err == nil {
				err = slot.CleanupRetained(context.Background(), path, identity, []string{".cache"})
			}
			if err != nil {
				t.Error(err)
				return
			}
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	command("subvolume", "create", source)
	command("subvolume", "create", filepath.Join(source, ".cache"))
	for _, dir := range []string{"scripts/ci", ".toolchain"} {
		if err := os.MkdirAll(filepath.Join(source, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string][]byte{
		"scripts/ci/test-tiers.json": raw,
		"scripts/ci/verify-slot-manifest.json": []byte(
			`{"schema":"tetra.verify.slot-manifest.v1","scratch":[".cache"]}`),
		".toolchain/launcher": []byte("go"),
	} {
		if err := os.WriteFile(filepath.Join(source, name), data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	command("property", "set", "-ts", source, "ro", "true")
	slots.lease.path = source
	opts.Root, opts.AnchorDir, opts.RunDir = root, filepath.Join(root, ".cache/verify/anchors"),
		filepath.Join(root, ".cache/verify/runs")
	opts.Mutants = true
	opts.BaseEnvironment = []string{"PATH=/usr/bin:/bin", "TETRA_MEMORY_SOAK_TIER=light"}
	called := false
	stop := errors.New("checked mutation input")
	opts.Experiment = &ExperimentConfig{Run: func(_ context.Context,
		input ExperimentInput) (mutate.Report, bool, error) {
		called = true
		for _, value := range input.Env {
			if strings.HasPrefix(value, "TETRA_MEMORY_SOAK_TIER=") {
				t.Errorf("mutation inherited %s", value)
			}
		}
		receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, input.Receipt.Run))
		if err != nil || receipt.EnvironmentDigest == "" ||
			receipt.EnvironmentDigest != input.Receipt.EnvironmentDigest {
			t.Errorf("cold anchor receipt=%+v error=%v", receipt, err)
		}
		return mutate.Report{}, false, stop
	}}
	executor := &tierAnchorExecutor{t: t}
	cold := func(ctx context.Context, options Options, services verify.Services) (int, error) {
		return runPlan(ctx, options, services, plan, raw)
	}
	code, err := runColdExperimentWith(context.Background(), opts,
		verify.Services{Executor: executor}, cold)
	if code != 2 || !errors.Is(err, stop) || !called || executor.jobs.Load() == 0 {
		t.Fatalf("code=%d error=%v callback=%t jobs=%d", code, err, called, executor.jobs.Load())
	}
}
