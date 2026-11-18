//go:build linux

package mutate

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	"tetra_language/tools/internal/verify/slot"
	"tetra_language/tools/internal/verify/trust"
)

// This opt-in test captures its own live-tree image. It never restamps the live tree.
func TestLiveTrustBoundMutant(t *testing.T) {
	if os.Getenv("TETRA_MUTATION_LIVE_TRUST") != "1" {
		t.Skip("set TETRA_MUTATION_LIVE_TRUST=1 to capture the live tree")
	}
	root, work := os.Getenv("TETRA_MUTATION_REPO"), os.Getenv("TETRA_MUTATION_TEST_DIR")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	executor, err := admission.New(admission.Config{})
	if err != nil || executor.Limitation() != "" {
		t.Fatalf("scope admission unavailable: %v", err)
	}
	goRoot, err := exec.CommandContext(ctx, "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	deriver := &trust.Deriver{LiveRoot: root,
		GoBinary: filepath.Join(strings.TrimSpace(string(goRoot)), "bin/go"),
		GoCache:  os.Getenv("GOCACHE"), GoTmp: os.Getenv("GOTMPDIR"),
		Executor: executor, Class: "cold", RunKey: "matrix-live-trust", NoCache: true}
	manifest, err := slot.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	slotDir := filepath.Join(root, ".cache/v")
	imagePath, err := os.MkdirTemp(slotDir, "matrix-live-trust-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(imagePath); err != nil {
		t.Fatal(err)
	}
	t.Logf("task-owned live-tree image: %s", imagePath)
	image, err := slot.Capture(ctx, root, imagePath, manifest, deriver, slot.Quick)
	if err != nil {
		t.Fatalf("capture live tree: %v; image remains at %s", err, imagePath)
	}
	link := Test{Package: "./compiler/internal/buildnative",
		Name: "TestRuntimeObjectManifestV1ExplicitLinuxBackendEmitsLifecycleImage"}
	feature := Test{Package: "./compiler/internal/backend/x64",
		Name: "TestTargetFeatureCacheDiscriminatorIntelClaimDetectionIsSchemaBound"}
	opts := Options{Source: Source{Root: imagePath, Image: image}, LiveRoot: root, WorkDir: work,
		SlotDir: slotDir, PreSeal: deriver, Services: verify.Services{Executor: executor},
		Changes: []Change{{Path: "compiler/internal/backend/x64/target_features.go", Lines: []int{77}}},
		Tests:   []Test{link, feature}, Passed: map[string]bool{}, Env: os.Environ(),
		Preempt: make(chan struct{}), RunKey: "matrix-live-trust", TimeLimit: 15 * time.Minute}
	for _, test := range opts.Tests {
		status, detail, err := runTest(ctx, opts, imagePath, test)
		if err != nil || status != "passed" {
			t.Fatalf("baseline %s = %s %s: %v", test.ID(), status, detail, err)
		}
		opts.Passed[test.ID()] = true
	}
	report, err := Matrix(ctx, MatrixOptions{Options: opts, MaxMutants: 1,
		NewTestBudget: time.Minute, Announce: func(s string) { t.Log(s) }})
	if err != nil || len(report.Trials) != 1 {
		t.Fatalf("matrix = %+v: %v", report, err)
	}
	trial := report.Trials[0]
	if trial.Status != "caught" || len(trial.TestsRun) != 2 || len(trial.CaughtBy) != 1 ||
		trial.CaughtBy[0] != feature.ID() || trial.RetainedAt != "" {
		t.Fatalf("trust-bound trial = %+v", trial)
	}
	t.Logf("trust-bound %s:%d %s -> %s: %s survived; %s caught",
		trial.Mutant.Path, trial.Mutant.Line, trial.Mutant.Before, trial.Mutant.After,
		link.ID(), feature.ID())
	fmt.Fprintln(os.Stdout, "retained task-owned source image:", imagePath)
}
