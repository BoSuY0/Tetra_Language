package full

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/slot"
)

func TestExperimentFailuresKeepPublishedColdAnchor(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	for _, kind := range []string{"failed", "cancelled", "timed-out"} {
		t.Run(kind, func(t *testing.T) {
			opts, plan, raw, slots, _ := machineFixture(t)
			root, err := os.MkdirTemp(base, "anchor-")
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
				for _, copy := range copies {
					id, err := slot.RetainedIdentity(context.Background(), copy)
					if err == nil {
						err = slot.CleanupRetained(context.Background(), copy, id, []string{".cache"})
					}
					if err != nil {
						t.Error(err)
						return
					}
				}
				if _, err := os.Lstat(source); err == nil {
					identity, err := slot.RetainedIdentity(context.Background(), source)
					if err == nil {
						err = slot.CleanupRetained(context.Background(), source, identity,
							[]string{".cache"})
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
			opts.Root = root
			opts.AnchorDir = filepath.Join(root, ".cache/verify/anchors")
			opts.RunDir = filepath.Join(root, ".cache/verify/runs")
			opts.Mutants = true
			var beforeReceipt, beforeAnchor []byte
			var receiptPath string
			opts.Experiment = &ExperimentConfig{Run: func(_ context.Context,
				input ExperimentInput) (mutate.Report, bool, error) {
				receiptPath = filepath.Join(opts.RunDir, input.Receipt.Run, "receipt.json")
				beforeReceipt, err = os.ReadFile(receiptPath)
				if err != nil {
					t.Fatal(err)
				}
				beforeAnchor, err = os.ReadFile(filepath.Join(opts.AnchorDir, "1.json"))
				if err != nil {
					t.Fatal(err)
				}
				report := mutate.Report{Timing: &mutate.Timing{CapSeconds: time.Second.Seconds(),
					CapKnown: true}}
				switch kind {
				case "failed":
					return report, false, errors.New("injected experiment failure")
				case "cancelled":
					return report, false, context.Canceled
				default:
					report.TimedOut = true
					return report, false, nil
				}
			}}
			cold := func(ctx context.Context, options Options, services verify.Services) (int, error) {
				return runPlan(ctx, options, services, plan, raw)
			}
			code, err := runColdExperimentWith(context.Background(), opts,
				verify.Services{Executor: &fakeExecutor{}}, cold)
			if code != 2 || err == nil || len(beforeAnchor) == 0 || len(beforeReceipt) == 0 {
				t.Fatalf("kind=%s code=%d error=%v callback=%t", kind, code, err, receiptPath != "")
			}
			afterReceipt, err := os.ReadFile(receiptPath)
			if err != nil || !bytes.Equal(beforeReceipt, afterReceipt) {
				t.Fatalf("cold receipt changed: %v", err)
			}
			afterAnchor, err := os.ReadFile(filepath.Join(opts.AnchorDir, "1.json"))
			if err != nil || !bytes.Equal(beforeAnchor, afterAnchor) {
				t.Fatalf("cold anchor changed: %v", err)
			}
			receipt, err := ledger.ReadReceipt(filepath.Dir(receiptPath))
			if err != nil || receipt.Status != "passed" {
				t.Fatalf("published cold receipt: %+v %v", receipt, err)
			}
		})
	}
}
