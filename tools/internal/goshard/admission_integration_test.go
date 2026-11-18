//go:build linux

package goshard

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
)

func TestShardsUseRealAdmission(t *testing.T) {
	if os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_ADMISSION_INTEGRATION=1 for user-systemd scope tests")
	}
	e, err := admission.New(admission.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if e.Limitation() != "" {
		t.Skip(e.Limitation())
	}
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	err = Run(Options{Root: root, Out: filepath.Join(root, "out"), Patterns: []string{"./ok"},
		MaxHeavy: 2, Timeout: 30 * time.Second, Executor: e, Class: "merge",
		RequireCPUBudget: true, PackageCPUBudgets: map[string]float64{
			"example.test/fixture/ok": 10,
		}, Stream: io.Discard, memoryState: fixtureMemory})
	if err != nil {
		t.Fatal(err)
	}
	var result runResults
	if err := readJSON(filepath.Join(root, "out", "results.json"), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Packages) != 1 || result.Packages[0].Outcome != "pass" ||
		result.Packages[0].CPUSeconds <= 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestLightShardsHoldNoCompilerSlot(t *testing.T) {
	if os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_ADMISSION_INTEGRATION=1 for user-systemd scope tests")
	}
	e, err := admission.New(admission.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if e.Limitation() != "" {
		t.Skip(e.Limitation())
	}
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	fixtureFile(t, root, "shards.json", `{"schema":"tetra.test.go-shard.config.v1",
"packages":{"example.test/fixture/ok":{"shards":1,"rss_mib":64}}}`)
	err = Run(Options{Root: root, Out: filepath.Join(root, "out"), Patterns: []string{"./ok"},
		Config: "shards.json", MaxHeavy: 4, MaxSlots: 2, LightRSSMiB: 700,
		Timeout: 30 * time.Second, Executor: e, Class: "cold",
		RequireCPUBudget: true, PackageCPUBudgets: map[string]float64{
			"example.test/fixture/ok": 10,
		}, Stream: io.Discard, memoryState: fixtureMemory})
	if err != nil {
		t.Fatal(err)
	}
	var result runResults
	if err := readJSON(filepath.Join(root, "out", "results.json"), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Packages) != 1 || result.Packages[0].Outcome != "pass" ||
		len(result.Shards) != 1 || !result.Shards[0].Light || result.MaxSlots != 2 {
		t.Fatalf("result = %+v", result)
	}
}
