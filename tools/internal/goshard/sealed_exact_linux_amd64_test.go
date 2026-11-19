package goshard

import (
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSealedExactRoutesLiveTestsWithoutPassingThem(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("TETRA_MEMORY_SOAK_SLOTS", "")
	t.Setenv("TETRA_MEMORY_SOAK_PIN", "1")
	t.Setenv("TETRA_MEMORY_SOAK_TIER", "")
	root := t.TempDir()
	fixtureFile(t, root, "go.mod", "module tetra_language/compiler\n\ngo 1.25.0\n")
	fixtureFile(t, root, "scripts/ci/test-tiers.json", sealedFixtureTiers)
	fixtureFile(t, root, "shards.json", `{"schema":"tetra.test.go-shard.config.v1",
	"packages":{"tetra_language/compiler/tests/memory":{"memory_soaks":true,"soak_rss_mib":256}}}`)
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
`)
	fixtureFile(t, root, "tests/external/external_test.go", `package external
import "testing"
func TestLiveA(t *testing.T) { t.Fatal("live-only test ran sealed") }
func TestLiveB(t *testing.T) { t.Fatal("live-only test ran sealed") }
func TestLiveAExtra(t *testing.T) { t.Run("ordinary", func(t *testing.T) {}) }
`)
	out := filepath.Join(root, "out")
	err := RunSealedExact(Options{
		Root: root, Out: out, Config: "shards.json", Patterns: []string{"./tests/..."},
		Class: "cold", MaxHeavy: 3, ExactMemorySlots: 1, PipelineExact: true,
		Timeout: 30 * time.Second, Executor: &exactFixtureExecutor{limit: 3},
		Stream: io.Discard, memoryState: fixtureMemory,
	}, []string{sealedFixtureLiveB, sealedFixtureLiveA})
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
	memoryNames := []string{"TestParent", "TestParent/control", "TestParent/exact"}
	if !slices.Equal(testNames(external), []string{"TestLiveAExtra", "TestLiveAExtra/ordinary"}) ||
		!slices.Equal(testNames(memory), memoryNames) ||
		memory.Tests[2].ExactMemorySamples != 7 {
		t.Fatalf("unexpected terminal tests: %+v", result.Packages)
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
