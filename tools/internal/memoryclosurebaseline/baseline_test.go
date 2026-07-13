package memoryclosurebaseline

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/heaptelemetry"
	"tetra_language/tools/internal/rsstelemetry"
)

func TestRenderProgramBuildsSmallHeapChurnAndPostChurnHold(t *testing.T) {
	src, err := RenderProgram(Options{
		Allocations:     20,
		AllocationBytes: 4096,
		TouchStride:     64,
		InnerSpin:       7,
		HoldSpin:        11,
	})
	if err != nil {
		t.Fatalf("RenderProgram: %v", err)
	}
	for _, want := range []string{
		"func allocate_page() -> []u8",
		"return values",
		"func touch_page(values: inout []u8) -> Int",
		"while index < 4096:",
		"values[index] = 65",
		"index = index + 64",
		"while i < 20:",
		"var values: []u8 = allocate_page()",
		"touch_page(values)",
		"print(values)",
		"while spin < 7:",
		"while hold < 11:",
		"if checksum == 0:",
		"return 41",
		"return 42",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("rendered program missing %q:\n%s", want, src)
		}
	}
}

func TestEnsureEmptyOutputDirectoryRejectsStaleArtifact(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stale.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := ensureEmptyOutputDirectory(dir)
	if err == nil || !strings.Contains(err.Error(), "not empty") {
		t.Fatalf("ensureEmptyOutputDirectory error = %v, want not empty", err)
	}
}

func TestRenderProgramRejectsNonSmallHeapAllocationSize(t *testing.T) {
	_, err := RenderProgram(Options{
		Allocations:     1,
		AllocationBytes: 4097,
		TouchStride:     64,
		InnerSpin:       1,
		HoldSpin:        1,
	})
	if err == nil || !strings.Contains(err.Error(), "allocation bytes") {
		t.Fatalf("RenderProgram error = %v, want allocation bytes diagnostic", err)
	}
}

func TestRenderProgramRejectsTouchStrideOutsideAllocation(t *testing.T) {
	_, err := RenderProgram(Options{
		Allocations:     1,
		AllocationBytes: 4096,
		TouchStride:     4097,
		InnerSpin:       1,
		HoldSpin:        1,
	})
	if err == nil || !strings.Contains(err.Error(), "touch stride") {
		t.Fatalf("RenderProgram error = %v, want touch stride diagnostic", err)
	}
}

func TestSummarizeSamplesReportsObservedGrowth(t *testing.T) {
	mappings10 := uint64(10)
	mappings12 := uint64(12)
	mappings15 := uint64(15)
	summary, err := SummarizeSamples([]rsstelemetry.RSSSample{
		{RSSBytes: 1024, MappingCount: &mappings10},
		{RSSBytes: 4096, MappingCount: &mappings12},
		{RSSBytes: 3072, MappingCount: &mappings15},
	})
	if err != nil {
		t.Fatalf("SummarizeSamples: %v", err)
	}
	if summary.FirstRSSBytes != 1024 || summary.LastRSSBytes != 3072 ||
		summary.PeakRSSBytes != 4096 || summary.RSSDeltaBytes != 2048 {
		t.Fatalf("RSS summary = %+v", summary)
	}
	if summary.FirstMappingCount != 10 || summary.LastMappingCount != 15 ||
		summary.PeakMappingCount != 15 || summary.MappingDelta != 5 {
		t.Fatalf("mapping summary = %+v", summary)
	}
}

func TestSummarizeSamplesRejectsSignedDeltaOverflow(t *testing.T) {
	mapping := uint64(1)
	_, err := SummarizeSamples([]rsstelemetry.RSSSample{
		{RSSBytes: 1, MappingCount: &mapping},
		{RSSBytes: math.MaxUint64, MappingCount: &mapping},
	})
	if err == nil || !strings.Contains(err.Error(), "overflows int64") {
		t.Fatalf("SummarizeSamples error = %v, want overflow diagnostic", err)
	}
}

func TestDecodeAllocationEvidenceRequiresObservedHeapBumpPath(t *testing.T) {
	evidence, err := decodeAllocationEvidence([]byte(`{
  "functions": [{
    "allocations": [{
      "id": "values",
      "builtin": "core.make_u8",
      "planned_storage": "Heap",
      "actual_lowering_storage": "Heap",
      "runtime_path": "process_bump_small_heap_v0",
      "bytes_requested": 4096
    }]
  }]
}`))
	if err != nil {
		t.Fatalf("decodeAllocationEvidence: %v", err)
	}
	if evidence.RuntimePath != "process_bump_small_heap_v0" ||
		evidence.BytesRequested != 4096 {
		t.Fatalf("allocation evidence = %+v", evidence)
	}
}

func TestDecodeAllocationEvidenceRejectsStackPlacement(t *testing.T) {
	_, err := decodeAllocationEvidence([]byte(`{
  "functions": [{
    "allocations": [{
      "id": "values",
      "builtin": "core.make_u8",
      "planned_storage": "Stack",
      "actual_lowering_storage": "Stack",
      "runtime_path": "stack_frame",
      "bytes_requested": 4096
    }]
  }]
}`))
	if err == nil || !strings.Contains(err.Error(), "Heap") {
		t.Fatalf("decodeAllocationEvidence error = %v, want Heap diagnostic", err)
	}
}

func TestValidateHeapEvidenceRequiresEveryRequestedAllocation(t *testing.T) {
	err := validateHeapEvidence(heaptelemetry.Sample{
		HeapCurrentBytes:    8192,
		HeapPeakBytes:       8192,
		HeapTotalAllocBytes: 8192,
		HeapAllocationCount: 2,
		AllocationPaths:     map[string]uint64{"small_heap_make_slice": 2},
	}, 2, 4096)
	if err != nil {
		t.Fatalf("validateHeapEvidence: %v", err)
	}

	err = validateHeapEvidence(heaptelemetry.Sample{
		HeapCurrentBytes:    4096,
		HeapPeakBytes:       4096,
		HeapTotalAllocBytes: 4096,
		HeapAllocationCount: 1,
		AllocationPaths:     map[string]uint64{"small_heap_make_slice": 1},
	}, 2, 4096)
	if err == nil || !strings.Contains(err.Error(), "allocation count") {
		t.Fatalf("validateHeapEvidence error = %v, want allocation count", err)
	}
}

func TestValidateRunMetadataRejectsMissingGitHead(t *testing.T) {
	err := validateRunMetadata(Options{})
	if err == nil || !strings.Contains(err.Error(), "git head") {
		t.Fatalf("validateRunMetadata error = %v, want git head diagnostic", err)
	}
}

func TestValidateRunMetadataRejectsDirtyCheckout(t *testing.T) {
	err := validateRunMetadata(Options{
		GitHead:        strings.Repeat("a", 40),
		GitStatusShort: " M compiler/runtime.go",
		Command:        []string{"go", "run"},
	})
	if err == nil || !strings.Contains(err.Error(), "clean checkout") {
		t.Fatalf("validateRunMetadata error = %v, want clean checkout diagnostic", err)
	}
}

func TestValidateSamplingIntervalRejectsSubMicrosecondValue(t *testing.T) {
	err := validateSamplingInterval(500 * time.Nanosecond)
	if err == nil || !strings.Contains(err.Error(), "one microsecond") {
		t.Fatalf("validateSamplingInterval error = %v, want one microsecond", err)
	}
}
