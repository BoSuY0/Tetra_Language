package entryledger

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestProcessBehaviorInventoryIncludesCacheReaders(t *testing.T) {
	raw, err := os.ReadFile("process_behavior.json")
	if err != nil {
		t.Fatal(err)
	}
	var inventory struct {
		Schema  string `json:"schema"`
		Entries []struct {
			Directory string   `json:"directory"`
			Class     string   `json:"class"`
			Fields    []string `json:"fields"`
			Tests     []string `json:"tests"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &inventory); err != nil {
		t.Fatal(err)
	}
	if inventory.Schema != "tetra.test.process-behavior-scan.v1" {
		t.Fatalf("schema = %q", inventory.Schema)
	}
	for _, entry := range inventory.Entries {
		if entry.Directory != "compiler/tests/memory" {
			continue
		}
		for _, name := range []string{"CacheHits", "CompiledModules", "EmitCompilerPhaseReport"} {
			if !slices.Contains(entry.Fields, name) {
				t.Errorf("memory tests lack field %q", name)
			}
		}
		for _, name := range []string{
			"TestMemoryRuntimeDefaultSelectionV8",
			"TestMemoryRuntimeDefaultSelectionV10SuccessfulCachePublication",
		} {
			if !slices.Contains(entry.Tests, name) {
				t.Errorf("memory tests lack %q", name)
			}
		}
		if entry.Class != "process-behavior" {
			t.Errorf("memory class = %q", entry.Class)
		}
		return
	}
	t.Fatal("memory test directory is absent")
}
