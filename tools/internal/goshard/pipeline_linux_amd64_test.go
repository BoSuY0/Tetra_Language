package goshard

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type exactFixtureExecutor struct {
	mu           sync.Mutex
	live         int
	limit        int
	explicitMask string
}

func (e *exactFixtureExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	e.mu.Lock()
	if job.CompilerWeight < 1 || e.live+job.CompilerWeight > e.limit {
		e.mu.Unlock()
		return verifyexec.Outcome{}, fmt.Errorf("invalid fixture admission: %s", job.Name)
	}
	e.live += job.CompilerWeight
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.live -= job.CompilerWeight
		e.mu.Unlock()
	}()
	if job.Name != "go list" && (len(job.Argv) < 4 || job.Argv[0] != "taskset") {
		return verifyexec.Outcome{}, fmt.Errorf("missing physical mask: %s", job.Name)
	}
	if job.Name == "shard "+tetraMemoryPackage+":0" {
		mask, _ := lookupEnv(job.Env, "TETRA_MEMORY_SOAK_CPU_MASK")
		if !job.NoSwap || mask != job.Argv[2] {
			return verifyexec.Outcome{}, fmt.Errorf("missing exact memory protections")
		}
		reportCPU, _ := lookupEnv(job.Env, "TETRA_MEMORY_SOAK_REPORT_CPU")
		if e.explicitMask != "" &&
			(mask != e.explicitMask || reportCPU != "1" || !slices.Contains(job.Argv, "-test.parallel=1")) {
			return verifyexec.Outcome{}, fmt.Errorf("explicit pin or parallel width not propagated")
		}
	}
	out, err := (verifyexec.Direct{}).Run(ctx, job)
	out.SwapAccounted = true
	return out, err
}

func TestExactPipelineKeepsNestedParentsAndUsesSpareCapacity(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("TETRA_MEMORY_SOAK_SLOTS", "")
	t.Setenv("TETRA_MEMORY_SOAK_PIN", "1")
	t.Setenv("TETRA_MEMORY_SOAK_TIER", "")
	root := t.TempDir()
	t.Setenv("PIPELINE_FIXTURE", root)
	fixtureFile(t, root, "go.mod", "module tetra_language/compiler\n\ngo 1.25.0\n")
	fixtureFile(t, root, "shards.json", `{"schema":"tetra.test.go-shard.config.v1",
	"packages":{"tetra_language/compiler/tests/memory":{"memory_soaks":true,"rss_mib":256,
	"soak_rss_mib":256,"quiet_tests":["TestQuiet"]}}}`)
	fixtureFile(t, root, "scripts/ci/test-tiers.json", `{"schema":"tetra.verify.test-tiers.v1",
	"state":"complete","legs":[{"id":"cold.sharded-historical-soaks",
	"cases":["./compiler/tests/memory/TestParent/exact"]}]}`)
	fixtureFile(t, root, "tests/memory/memory_test.go", `package memory
import ("os"; "path/filepath"; "testing"; "time")
func path(name string) string { return filepath.Join(os.Getenv("PIPELINE_FIXTURE"), name) }
func TestParent(t *testing.T) {
	t.Parallel()
	t.Cleanup(func() {
		if _, err := os.Stat(path("control")); err != nil { t.Fatal(err) }
	})
	t.Run("exact", func(t *testing.T) {
		t.Parallel()
		if err := os.WriteFile(path("exact"), nil, 0600); err != nil { t.Fatal(err) }
		by := time.Now().Add(20 * time.Second)
		for {
			if _, err := os.Stat(path("ordinary")); err == nil { break }
			if time.Now().After(by) { t.Fatal("ordinary worker did not overlap exact") }
			time.Sleep(10 * time.Millisecond)
		}
		t.Log("soak tier=historical rounds=2000000 observer=exact")
		t.Log("exact native smaps Rss=360 Pss=360 AnonHugePages=0 KiB (7 samples)")
	})
	t.Run("control", func(t *testing.T) {
		t.Parallel()
		if err := os.WriteFile(path("control"), nil, 0600); err != nil { t.Fatal(err) }
	})
}
func TestQuiet(t *testing.T) {
	for _, name := range []string{"control", "ordinary", "tail"} {
		if _, err := os.Stat(path(name)); err != nil { t.Fatal(err) }
	}
}
`)
	fixtureFile(t, root, "tests/ordinary/ordinary_test.go", `package ordinary
import ("os"; "path/filepath"; "testing"; "time")
func TestOrdinary(t *testing.T) {
	root := os.Getenv("PIPELINE_FIXTURE")
	by := time.Now().Add(20 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(root, "exact")); err == nil { break }
		if time.Now().After(by) { t.Fatal("exact worker did not overlap ordinary") }
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(root, "ordinary"), nil, 0600); err != nil { t.Fatal(err) }
	time.Sleep(25 * time.Millisecond)
	if err := os.WriteFile(filepath.Join(root, "tail"), nil, 0600); err != nil { t.Fatal(err) }
}
`)
	out := filepath.Join(root, "out")
	cores, err := cpuCores()
	if err != nil {
		t.Fatal(err)
	}
	var explicitMask string
	if len(cores) >= 4 {
		explicitMask = maskKey(cores[0].cpus[:1])
	}
	err = Run(Options{Root: root, Out: out, Config: "shards.json", Patterns: []string{"./tests/..."},
		MaxHeavy: 4, ExactMemorySlots: 1, PipelineExact: true, Timeout: 30 * time.Second,
		ExactMemoryMask: explicitMask,
		Executor:        &exactFixtureExecutor{limit: 3, explicitMask: explicitMask},
		Stream:          io.Discard, memoryState: fixtureMemory})
	if err != nil {
		var failed runResults
		_ = readJSON(filepath.Join(out, "results.json"), &failed)
		t.Fatalf("pipeline run: %v; results %+v", err, failed)
	}
	var result runResults
	if err := readJSON(filepath.Join(out, "results.json"), &result); err != nil {
		t.Fatal(err)
	}
	var inventory testsFile
	if err := readJSON(filepath.Join(out, "tests.json"), &inventory); err != nil {
		t.Fatal(err)
	}
	other := "tetra_language/compiler/tests/ordinary"
	if !slices.Equal(inventory.Packages[tetraMemoryPackage], []string{"TestParent", "TestQuiet"}) ||
		!slices.Equal(inventory.Packages[other], []string{"TestOrdinary"}) {
		t.Fatalf("inventory: %+v", inventory)
	}
	if len(result.Packages) != 2 {
		t.Fatalf("packages: %+v", result.Packages)
	}
	memory := result.Packages[0].Tests
	names := []string{"TestParent", "TestParent/control", "TestParent/exact", "TestQuiet"}
	if len(memory) != len(names) {
		t.Fatalf("terminal evidence: %+v", memory)
	}
	for i, test := range memory {
		if test.Name != names[i] || test.Outcome != "pass" ||
			test.Name == "TestParent/exact" && test.ExactMemorySamples != 7 {
			t.Fatalf("terminal evidence: %+v", memory)
		}
	}
	var exact, ordinaryBuild pipelineStage
	for _, stage := range result.Pipeline {
		if stage.Package == tetraMemoryPackage && stage.Stage == "test" && stage.Index == 0 {
			exact = stage
		}
		if stage.Package == other && stage.Stage == "build-list" {
			ordinaryBuild = stage
		}
	}
	if len(exact.CPUs) != 1 || !exact.Dispatched.Before(ordinaryBuild.Dispatched) ||
		!ordinaryBuild.Dispatched.Before(exact.Dispatched.Add(time.Duration(exact.Seconds*1e9))) {
		t.Fatalf("missing early exact admission: %+v", result.Pipeline)
	}
	for _, core := range cores {
		if !slices.Contains(core.cpus, exact.CPUs[0]) {
			continue
		}
		for _, stage := range result.Pipeline {
			if stage.Package == tetraMemoryPackage && stage.Stage == "test" {
				continue
			}
			for _, cpu := range stage.CPUs {
				if slices.Contains(core.siblings, cpu) {
					t.Errorf("stage %s/%s shares exact physical core %v: %v",
						stage.Stage, stage.Package, core.siblings, stage.CPUs)
				}
			}
		}
	}
}

func TestPipelineDispatcherRejectsAnImpossibleReadyJob(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	build := shard{stage: pipelineBuild}
	_, err := dispatch(ctx, []shard{build}, 3, 3, laneSet{}, 8<<20,
		fixtureMemory, func(_ context.Context, job shard) jobResult {
			return jobResult{Job: job}
		}, 0, func(jobResult) ([]shard, error) {
			return []shard{{Slots: 4}}, nil
		})
	if err == nil || !strings.Contains(err.Error(), "compiler slot budget") {
		t.Fatalf("invalid ready job was not rejected: %v", err)
	}
}
