package goshard

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type sealedFixtureMeter struct {
	plan SealedPlacement
}

func (meter sealedFixtureMeter) Run(ctx context.Context, job verifyexec.Job,
) (verifyexec.Outcome, error) {
	if slices.Contains(job.Argv, "taskset") || job.CompilerWeight < 1 || job.MemoryMiB < 1 {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected placed job: %s", job.Name)
	}
	lane := meter.plan.Prep[0]
	phase := "work"
	switch {
	case job.Name == "go list":
		lane = meter.plan.Setup
	case job.Name == "shard "+tetraMemoryPackage+":0":
		lane = meter.plan.Exact
		mask, _ := lookupEnv(job.Env, "TETRA_MEMORY_SOAK_CPU_MASK")
		if mask != maskKey(lane.CPUs) || !job.NoSwap ||
			!slices.Contains(job.Argv, "-test.parallel=1") {
			return verifyexec.Outcome{}, fmt.Errorf("wrong exact native child request: %s", job.Name)
		}
	case job.Name == "shard "+tetraMemoryPackage+":1":
		lane = meter.plan.Quiet[0]
		phase = "quiet"
	case strings.HasPrefix(job.Name, "shard "):
		lane = meter.plan.Regular[0]
	}
	if job.ExactLane != lane.ID ||
		(strings.HasPrefix(job.Name, "shard ") &&
			(job.CPUBudgetSeconds <= 0 || job.CPUBudgetSeconds > 60)) {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected lane or budget for %s: %q / %.1f",
			job.Name, job.ExactLane, job.CPUBudgetSeconds)
	}
	argvJob := job
	argvJob.ExactLane, argvJob.CPUBudgetSeconds = "", 0
	out, err := (verifyexec.Direct{}).Run(ctx, argvJob)
	evidence := placementEvidence(lane, job, phase)
	out.Exact, out.ExactMeter, out.SwapAccounted = evidence.Exact, evidence.ExactMeter, true
	return out, err
}

func TestSealedExactRoutesLiveTestsWithoutPassingThem(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("TETRA_MEMORY_SOAK_SLOTS", "")
	t.Setenv("TETRA_MEMORY_SOAK_PIN", "1")
	t.Setenv("TETRA_MEMORY_SOAK_TIER", "full")
	root := t.TempDir()
	fixtureFile(t, root, "go.mod", "module tetra_language/compiler\n\ngo 1.25.0\n")
	fixtureFile(t, root, "scripts/ci/test-tiers.json", sealedFixtureTiers)
	fixtureFile(t, root, "shards.json", `{"schema":"tetra.test.go-shard.config.v1",
	"packages":{"tetra_language/compiler/tests/memory":{
	  "memory_soaks":true,"soak_rss_mib":256,"quiet_tests":["TestQuiet"]
	}}}`)
	fixtureFile(t, root, "tests/memory/memory_test.go", `package memory
import "testing"
func TestParent(t *testing.T) {
	t.Parallel()
	t.Run("exact", func(t *testing.T) {
		t.Parallel()
		t.Log("soak tier=historical rounds=2000000 observer=exact")
		t.Log("exact native smaps Rss=360 Pss=360 AnonHugePages=0 KiB (7 samples)")
	})
	t.Run("control", func(t *testing.T) {})
}
func TestQuiet(t *testing.T) {}
`)
	fixtureFile(t, root, "tests/external/external_test.go", `package external
import "testing"
func TestLiveA(t *testing.T) { t.Fatal("live-only test ran sealed") }
func TestLiveB(t *testing.T) { t.Fatal("live-only test ran sealed") }
func TestLiveAExtra(t *testing.T) { t.Run("ordinary", func(t *testing.T) {}) }
`)
	out := filepath.Join(root, "out")
	plan, sysfs := placementFixture(t)
	callbacks := 0
	err := runSealedExact(Options{
		Root: root, Out: out, Config: "shards.json", Patterns: []string{"./tests/..."},
		Class: "cold", MaxHeavy: 3, ExactMemorySlots: 1, PipelineExact: true,
		Timeout: 30 * time.Second, Executor: sealedFixtureMeter{plan}, SealedPlacement: &plan,
		DefaultCPUBudgetSeconds: 60, Stream: io.Discard, memoryState: fixtureMemory,
		BeforeSealedQuiet: func(context.Context) error { callbacks++; return nil },
	}, []string{sealedFixtureLiveB, sealedFixtureLiveA}, sysfs)
	var result runResults
	if readErr := readJSON(filepath.Join(out, "results.json"), &result); err != nil || readErr != nil {
		t.Fatalf("run=%v receipt=%v results=%+v", err, readErr, result)
	}
	want := []externalTest{
		{sealedFixtureLiveA, "required_live"}, {sealedFixtureLiveB, "required_live"},
	}
	if result.Outcome != "pass" || !slices.Equal(result.ExternalTests, want) ||
		len(result.Packages) != 2 {
		t.Fatalf("unexpected sealed receipt: %+v", result)
	}
	external := result.Packages[0]
	memory := result.Packages[1]
	if external.ImportPath != "tetra_language/compiler/tests/external" ||
		memory.ImportPath != tetraMemoryPackage {
		t.Fatalf("unexpected packages: %+v", result.Packages)
	}
	testNames := func(pkg packageResult) []string {
		var names []string
		for _, test := range pkg.Tests {
			if test.Outcome != "pass" {
				t.Errorf("unexpected result: %+v", test)
			}
			names = append(names, test.Name)
		}
		return names
	}
	memoryNames := []string{"TestParent", "TestParent/control", "TestParent/exact", "TestQuiet"}
	if !slices.Equal(testNames(external), []string{"TestLiveAExtra", "TestLiveAExtra/ordinary"}) ||
		!slices.Equal(testNames(memory), memoryNames) ||
		memory.Tests[2].ExactMemorySamples != 7 {
		t.Fatalf("unexpected terminal tests: %+v", result.Packages)
	}
	if callbacks != 1 || len(result.Pipeline) != 6 ||
		result.Pipeline[len(result.Pipeline)-1].Lane != "quiet-1" {
		t.Fatalf("quiet lane was not last: %+v", result.Pipeline)
	}
	var inventory testsFile
	if err := readJSON(filepath.Join(out, "tests.json"), &inventory); err != nil {
		t.Fatal(err)
	}
	listed := inventory.Packages[external.ImportPath]
	slices.Sort(listed)
	if !slices.Equal(listed, []string{"TestLiveA", "TestLiveAExtra", "TestLiveB"}) {
		t.Fatalf("binary inventory lost required live test IDs: %+v", inventory)
	}
}
