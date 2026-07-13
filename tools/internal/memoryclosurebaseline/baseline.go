package memoryclosurebaseline

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	compiler "tetra_language/compiler"
	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/heaptelemetry"
	"tetra_language/tools/internal/rsstelemetry"
)

const SchemaV1 = "tetra.memory-closure.runtime-baseline.v1"

const maxCurrentSmallHeapBytes = 4096

type Options struct {
	OutDir          string
	Allocations     int
	AllocationBytes int
	TouchStride     int
	InnerSpin       int
	HoldSpin        int
	SampleInterval  time.Duration
	Timeout         time.Duration
	GitHead         string
	GitStatusShort  string
	Command         []string
}

type Summary struct {
	SampleCount       int    `json:"sample_count"`
	FirstRSSBytes     uint64 `json:"first_rss_bytes"`
	LastRSSBytes      uint64 `json:"last_rss_bytes"`
	PeakRSSBytes      uint64 `json:"peak_rss_bytes"`
	RSSDeltaBytes     int64  `json:"rss_delta_bytes"`
	FirstMappingCount uint64 `json:"first_mapping_count"`
	LastMappingCount  uint64 `json:"last_mapping_count"`
	PeakMappingCount  uint64 `json:"peak_mapping_count"`
	MappingDelta      int64  `json:"mapping_delta"`
}

type AllocationEvidence struct {
	RuntimePath    string `json:"runtime_path"`
	BytesRequested int64  `json:"bytes_requested"`
}

type Manifest struct {
	Schema           string   `json:"schema"`
	GeneratedAt      string   `json:"generated_at"`
	GitHead          string   `json:"git_head"`
	GitDirty         bool     `json:"git_dirty"`
	TargetOS         string   `json:"target_os"`
	TargetArch       string   `json:"target_arch"`
	AllocatorMode    string   `json:"allocator_mode"`
	Allocations      int      `json:"allocations"`
	AllocationBytes  int      `json:"allocation_bytes"`
	TouchStride      int      `json:"touch_stride"`
	InnerSpin        int      `json:"inner_spin"`
	HoldSpin         int      `json:"hold_spin"`
	SampleIntervalUS int64    `json:"sample_interval_micros"`
	ExitStatus       int      `json:"exit_status"`
	SourceArtifact   string   `json:"source_artifact"`
	BinaryArtifact   string   `json:"binary_artifact"`
	AllocationReport string   `json:"allocation_report_artifact"`
	HeapTelemetry    string   `json:"heap_telemetry_artifact"`
	RSSArtifact      string   `json:"rss_artifact"`
	SummaryArtifact  string   `json:"summary_artifact"`
	Command          []string `json:"reproduction_command"`
	Notes            []string `json:"notes"`
	HeapAllocations  uint64   `json:"heap_allocation_count"`
	HeapTotalBytes   uint64   `json:"heap_total_alloc_bytes"`
}

type Result struct {
	ManifestPath string
	Summary      Summary
	Sample       rsstelemetry.Sample
}

func RenderProgram(opt Options) (string, error) {
	if err := validateWorkloadOptions(opt); err != nil {
		return "", err
	}
	return fmt.Sprintf(`func allocate_page() -> []u8
uses alloc, mem:
    var values: []u8 = make_u8(%d)
    return values

func touch_page(values: inout []u8) -> Int
uses mem:
    var index: Int = 0
    var total: Int = 0
    while index < %d:
        values[index] = 65
        total = total + values[index]
        index = index + %d
    return total

func main() -> Int
uses alloc, io, mem:
    var i: Int = 0
    var checksum: Int = 0
    while i < %d:
        var values: []u8 = allocate_page()
        checksum = checksum + touch_page(values)
        print(values)
        var spin: Int = 0
        while spin < %d:
            checksum = checksum + 1
            spin = spin + 1
        i = i + 1
    var hold: Int = 0
    while hold < %d:
        checksum = checksum + 1
        hold = hold + 1
    if checksum == 0:
        return 41
    return 42
`,
		opt.AllocationBytes,
		opt.AllocationBytes,
		opt.TouchStride,
		opt.Allocations,
		opt.InnerSpin,
		opt.HoldSpin,
	), nil
}

func SummarizeSamples(samples []rsstelemetry.RSSSample) (Summary, error) {
	if len(samples) == 0 {
		return Summary{}, fmt.Errorf("runtime baseline: no RSS samples")
	}
	firstMapping, err := requiredMappingCount(samples[0], 0)
	if err != nil {
		return Summary{}, err
	}
	lastIndex := len(samples) - 1
	lastMapping, err := requiredMappingCount(samples[lastIndex], lastIndex)
	if err != nil {
		return Summary{}, err
	}
	summary := Summary{
		SampleCount:       len(samples),
		FirstRSSBytes:     samples[0].RSSBytes,
		LastRSSBytes:      samples[lastIndex].RSSBytes,
		FirstMappingCount: firstMapping,
		LastMappingCount:  lastMapping,
	}
	for i, sample := range samples {
		mappingCount, mappingErr := requiredMappingCount(sample, i)
		if mappingErr != nil {
			return Summary{}, mappingErr
		}
		if sample.RSSBytes > summary.PeakRSSBytes {
			summary.PeakRSSBytes = sample.RSSBytes
		}
		if mappingCount > summary.PeakMappingCount {
			summary.PeakMappingCount = mappingCount
		}
	}
	rssDelta, err := signedDelta(summary.LastRSSBytes, summary.FirstRSSBytes)
	if err != nil {
		return Summary{}, fmt.Errorf("runtime baseline RSS delta: %w", err)
	}
	mappingDelta, err := signedDelta(
		summary.LastMappingCount,
		summary.FirstMappingCount,
	)
	if err != nil {
		return Summary{}, fmt.Errorf("runtime baseline mapping delta: %w", err)
	}
	summary.RSSDeltaBytes = rssDelta
	summary.MappingDelta = mappingDelta
	return summary, nil
}

func Run(opt Options) (Result, error) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return Result{}, fmt.Errorf("runtime baseline requires linux/amd64")
	}
	if opt.OutDir == "" {
		return Result{}, fmt.Errorf("runtime baseline: out directory is required")
	}
	if err := validateRunMetadata(opt); err != nil {
		return Result{}, err
	}
	if err := validateWorkloadOptions(opt); err != nil {
		return Result{}, err
	}
	if opt.SampleInterval <= 0 {
		opt.SampleInterval = 500 * time.Microsecond
	}
	if err := validateSamplingInterval(opt.SampleInterval); err != nil {
		return Result{}, err
	}
	if opt.Timeout <= 0 {
		opt.Timeout = 30 * time.Second
	}
	if err := ensureEmptyOutputDirectory(opt.OutDir); err != nil {
		return Result{}, err
	}

	source, err := RenderProgram(opt)
	if err != nil {
		return Result{}, err
	}
	sourceName := "small-heap-churn.tetra"
	binaryName := "small-heap-churn"
	telemetryBinaryName := "small-heap-churn-telemetry"
	rssName := "rss-telemetry-v2.json"
	summaryName := "summary.json"
	manifestName := "baseline-manifest.json"
	sourcePath := filepath.Join(opt.OutDir, sourceName)
	binaryPath := filepath.Join(opt.OutDir, binaryName)
	if err := os.WriteFile(sourcePath, []byte(source), 0o644); err != nil {
		return Result{}, err
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		binaryPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, EmitAllocReport: true},
	); err != nil {
		return Result{}, fmt.Errorf("build emitted Tetra baseline: %w", err)
	}
	allocationReportPath := binaryPath + ".alloc.json"
	allocationReportRaw, err := os.ReadFile(allocationReportPath)
	if err != nil {
		return Result{}, fmt.Errorf("read allocation report: %w", err)
	}
	allocationEvidence, err := decodeAllocationEvidence(allocationReportRaw)
	if err != nil {
		return Result{}, err
	}
	if allocationEvidence.BytesRequested != int64(opt.AllocationBytes) {
		return Result{}, fmt.Errorf(
			"allocation report bytes_requested = %d, want %d",
			allocationEvidence.BytesRequested,
			opt.AllocationBytes,
		)
	}

	sample, err := runAndSample(binaryPath, opt.SampleInterval, opt.Timeout)
	if err != nil {
		return Result{}, err
	}
	if sample.ExitStatus != 41 && sample.ExitStatus != 42 {
		return Result{}, fmt.Errorf(
			"emitted Tetra baseline exit status = %d, want 41 or 42",
			sample.ExitStatus,
		)
	}
	if err := rsstelemetry.Validate(sample); err != nil {
		return Result{}, fmt.Errorf("validate emitted Tetra RSS sample: %w", err)
	}
	summary, err := SummarizeSamples(sample.Samples)
	if err != nil {
		return Result{}, err
	}
	if err := writeJSON(filepath.Join(opt.OutDir, rssName), sample); err != nil {
		return Result{}, err
	}
	if err := writeJSON(filepath.Join(opt.OutDir, summaryName), summary); err != nil {
		return Result{}, err
	}
	heapDirName := "heap-telemetry"
	heapDir := filepath.Join(opt.OutDir, heapDirName)
	if err := os.MkdirAll(heapDir, 0o755); err != nil {
		return Result{}, err
	}
	telemetryBinaryPath := filepath.Join(opt.OutDir, telemetryBinaryName)
	if _, err := compiler.BuildFileWithStatsOpt(
		sourcePath,
		telemetryBinaryPath,
		"linux-x64",
		compiler.BuildOptions{
			Jobs:                     1,
			EmitRuntimeHeapTelemetry: true,
			RuntimeHeapTelemetryDir:  heapDir,
		},
	); err != nil {
		return Result{}, fmt.Errorf("build heap-instrumented Tetra baseline: %w", err)
	}
	telemetryExit, err := runBinaryDiscard(telemetryBinaryPath, opt.Timeout)
	if err != nil {
		return Result{}, err
	}
	if telemetryExit != 41 && telemetryExit != 42 {
		return Result{}, fmt.Errorf(
			"heap-instrumented Tetra exit status = %d, want 41 or 42",
			telemetryExit,
		)
	}
	heapMatches, err := filepath.Glob(filepath.Join(heapDir, "*.json"))
	if err != nil {
		return Result{}, err
	}
	if len(heapMatches) != 1 {
		return Result{}, fmt.Errorf(
			"heap telemetry sidecars = %d, want 1",
			len(heapMatches),
		)
	}
	heapSample, err := heaptelemetry.ReadFile(heapMatches[0], heapDir)
	if err != nil {
		return Result{}, fmt.Errorf("read heap telemetry: %w", err)
	}
	if err := validateHeapEvidence(
		heapSample,
		opt.Allocations,
		opt.AllocationBytes,
	); err != nil {
		return Result{}, err
	}
	heapArtifact, err := filepath.Rel(opt.OutDir, heapMatches[0])
	if err != nil {
		return Result{}, err
	}
	if err := verifyFinalGitState(opt.GitHead); err != nil {
		return Result{}, err
	}
	manifest := Manifest{
		Schema:           SchemaV1,
		GeneratedAt:      time.Now().UTC().Format(time.RFC3339),
		GitHead:          opt.GitHead,
		GitDirty:         opt.GitStatusShort != "",
		TargetOS:         runtime.GOOS,
		TargetArch:       runtime.GOARCH,
		AllocatorMode:    allocationEvidence.RuntimePath,
		Allocations:      opt.Allocations,
		AllocationBytes:  opt.AllocationBytes,
		TouchStride:      opt.TouchStride,
		InnerSpin:        opt.InnerSpin,
		HoldSpin:         opt.HoldSpin,
		SampleIntervalUS: opt.SampleInterval.Microseconds(),
		ExitStatus:       sample.ExitStatus,
		SourceArtifact:   sourceName,
		BinaryArtifact:   binaryName,
		AllocationReport: filepath.Base(allocationReportPath),
		HeapTelemetry:    filepath.ToSlash(heapArtifact),
		RSSArtifact:      rssName,
		SummaryArtifact:  summaryName,
		Command:          append([]string(nil), opt.Command...),
		HeapAllocations:  heapSample.HeapAllocationCount,
		HeapTotalBytes:   heapSample.HeapTotalAllocBytes,
		Notes: []string{
			"direct emitted-Tetra Linux x64 process measurement",
			"allocator mode is read from the emitted allocation report",
			"heap totals use an instrumented binary built from identical source and target",
			"RSS samples have no synthetic churn or hold phase labels",
			"current bump allocator has no drain or trim phase",
		},
	}
	manifestPath := filepath.Join(opt.OutDir, manifestName)
	if err := writeJSON(manifestPath, manifest); err != nil {
		return Result{}, err
	}
	return Result{ManifestPath: manifestPath, Summary: summary, Sample: sample}, nil
}

func decodeAllocationEvidence(raw []byte) (AllocationEvidence, error) {
	var report struct {
		Functions []struct {
			Allocations []struct {
				Builtin               string `json:"builtin"`
				PlannedStorage        string `json:"planned_storage"`
				ActualLoweringStorage string `json:"actual_lowering_storage"`
				RuntimePath           string `json:"runtime_path"`
				BytesRequested        int64  `json:"bytes_requested"`
			} `json:"allocations"`
		} `json:"functions"`
	}
	if err := strictjson.DecodeExtensible(
		raw,
		&report,
		strictjson.DefaultLimits(),
	); err != nil {
		return AllocationEvidence{}, fmt.Errorf("decode allocation report: %w", err)
	}
	matches := make([]AllocationEvidence, 0, 1)
	for _, function := range report.Functions {
		for _, allocation := range function.Allocations {
			if allocation.Builtin != "core.make_u8" {
				continue
			}
			if allocation.PlannedStorage != "Heap" ||
				allocation.ActualLoweringStorage != "Heap" {
				return AllocationEvidence{}, fmt.Errorf(
					"allocation report make_u8 placement = %s/%s, want Heap/Heap",
					allocation.PlannedStorage,
					allocation.ActualLoweringStorage,
				)
			}
			if allocation.RuntimePath != "process_bump_small_heap_v0" {
				return AllocationEvidence{}, fmt.Errorf(
					"allocation report runtime_path = %q, want process_bump_small_heap_v0",
					allocation.RuntimePath,
				)
			}
			matches = append(matches, AllocationEvidence{
				RuntimePath:    allocation.RuntimePath,
				BytesRequested: allocation.BytesRequested,
			})
		}
	}
	if len(matches) != 1 {
		return AllocationEvidence{}, fmt.Errorf(
			"allocation report make_u8 rows = %d, want 1",
			len(matches),
		)
	}
	return matches[0], nil
}

func validateHeapEvidence(
	sample heaptelemetry.Sample,
	allocations int,
	allocationBytes int,
) error {
	if allocations <= 0 || allocationBytes <= 0 {
		return fmt.Errorf("heap evidence requires positive workload dimensions")
	}
	if uint64(allocations) > math.MaxUint64/uint64(allocationBytes) {
		return fmt.Errorf("heap evidence workload byte total overflows uint64")
	}
	expectedBytes := uint64(allocations) * uint64(allocationBytes)
	if sample.HeapAllocationCount != uint64(allocations) {
		return fmt.Errorf(
			"heap telemetry allocation count = %d, want %d",
			sample.HeapAllocationCount,
			allocations,
		)
	}
	if sample.HeapTotalAllocBytes != expectedBytes ||
		sample.HeapCurrentBytes != expectedBytes ||
		sample.HeapPeakBytes != expectedBytes {
		return fmt.Errorf(
			"heap telemetry byte totals = %d/%d/%d, want %d",
			sample.HeapTotalAllocBytes,
			sample.HeapCurrentBytes,
			sample.HeapPeakBytes,
			expectedBytes,
		)
	}
	if got := sample.AllocationPaths["small_heap_make_slice"]; got != uint64(allocations) {
		return fmt.Errorf(
			"heap telemetry small_heap_make_slice count = %d, want %d",
			got,
			allocations,
		)
	}
	if sample.FreeCount != 0 {
		return fmt.Errorf("heap telemetry free count = %d, want 0", sample.FreeCount)
	}
	return nil
}

func validateRunMetadata(opt Options) error {
	head := strings.TrimSpace(opt.GitHead)
	if len(head) != 40 {
		return fmt.Errorf("runtime baseline: git head must be a full 40-character digest")
	}
	if _, err := hex.DecodeString(head); err != nil {
		return fmt.Errorf("runtime baseline: git head is not hexadecimal")
	}
	if strings.TrimSpace(opt.GitStatusShort) != "" {
		return fmt.Errorf("runtime baseline requires a clean checkout")
	}
	if len(opt.Command) == 0 {
		return fmt.Errorf("runtime baseline: reproducible command is required")
	}
	return nil
}

func validateSamplingInterval(interval time.Duration) error {
	if interval < time.Microsecond {
		return fmt.Errorf("runtime baseline sample interval must be at least one microsecond")
	}
	return nil
}

func ensureEmptyOutputDirectory(path string) error {
	entries, err := os.ReadDir(path)
	if err != nil {
		if os.IsNotExist(err) {
			return os.MkdirAll(path, 0o755)
		}
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("runtime baseline output directory is not empty: %s", path)
	}
	return nil
}

func verifyFinalGitState(expectedHead string) error {
	head, err := gitCommandOutput("rev-parse", "HEAD")
	if err != nil {
		return fmt.Errorf("runtime baseline final git head: %w", err)
	}
	if head != strings.TrimSpace(expectedHead) {
		return fmt.Errorf(
			"runtime baseline git head changed during execution: %s -> %s",
			expectedHead,
			head,
		)
	}
	status, err := gitCommandOutput("status", "--short")
	if err != nil {
		return fmt.Errorf("runtime baseline final git status: %w", err)
	}
	if status != "" {
		return fmt.Errorf("runtime baseline checkout became dirty during execution")
	}
	return nil
}

func gitCommandOutput(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf(
			"git %s: %w: %s",
			strings.Join(args, " "),
			err,
			strings.TrimSpace(stderr.String()),
		)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func runBinaryDiscard(binaryPath string, timeout time.Duration) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return processExitStatus(err), fmt.Errorf("heap-instrumented Tetra baseline timed out")
	}
	return processExitStatus(err), nil
}

func runAndSample(
	binaryPath string,
	sampleInterval time.Duration,
	timeout time.Duration,
) (rsstelemetry.Sample, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath)
	var stderr bytes.Buffer
	cmd.Stdout = io.Discard
	cmd.Stderr = &stderr
	started := time.Now()
	sample := rsstelemetry.Sample{
		Schema:               rsstelemetry.SchemaV2,
		Method:               rsstelemetry.MethodLinuxProcfsPhaseRSSSamplerV2,
		Program:              filepath.Base(binaryPath),
		TargetOS:             runtime.GOOS,
		TargetArch:           runtime.GOARCH,
		StartedUnixNano:      started.UnixNano(),
		WorkloadKind:         "emitted_tetra_small_heap_churn",
		SampleIntervalMicros: uint64(sampleInterval / time.Microsecond),
		RSSPeakSource:        "linux_procfs_phase_samples_max_v2",
		Notes: []string{
			"samples cover allocation churn and the post-churn hold loop",
		},
	}
	if err := cmd.Start(); err != nil {
		return sample, fmt.Errorf("start emitted Tetra baseline: %w", err)
	}
	sample.PID = cmd.Process.Pid
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()
	ticker := time.NewTicker(sampleInterval)
	defer ticker.Stop()

	record := func() {
		rssBytes, ok := rsstelemetry.ReadProcessRSSBytes(sample.PID)
		if !ok || rssBytes == 0 {
			return
		}
		mappingCount, ok := rsstelemetry.ReadProcessMappingCount(sample.PID)
		if !ok || mappingCount == 0 {
			return
		}
		sample.SampleCount++
		sample.RSSCurrentBytes = rssBytes
		sample.MappingCount = &mappingCount
		if rssBytes > sample.RSSPeakBytes {
			sample.RSSPeakBytes = rssBytes
		}
		phase := fmt.Sprintf("sample_%d", sample.SampleCount)
		sample.Samples = append(sample.Samples, rsstelemetry.RSSSample{
			Phase:        phase,
			UnixNano:     time.Now().UnixNano(),
			RSSBytes:     rssBytes,
			MappingCount: &mappingCount,
		})
	}
	record()
	for {
		select {
		case waitErr := <-waitCh:
			sample.FinishedUnixNano = time.Now().UnixNano()
			sample.ExitStatus = processExitStatus(waitErr)
			if ctx.Err() == context.DeadlineExceeded {
				return sample, fmt.Errorf("emitted Tetra baseline timed out")
			}
			if sample.SampleCount == 0 {
				return sample, fmt.Errorf("emitted Tetra baseline produced no RSS samples")
			}
			return sample, nil
		case <-ticker.C:
			record()
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			waitErr := <-waitCh
			sample.FinishedUnixNano = time.Now().UnixNano()
			sample.ExitStatus = processExitStatus(waitErr)
			return sample, fmt.Errorf("emitted Tetra baseline timed out")
		}
	}
}

func validateWorkloadOptions(opt Options) error {
	if opt.Allocations <= 0 {
		return fmt.Errorf("runtime baseline: allocations must be positive")
	}
	if opt.AllocationBytes <= 0 || opt.AllocationBytes > maxCurrentSmallHeapBytes {
		return fmt.Errorf(
			"runtime baseline: allocation bytes must be between 1 and %d",
			maxCurrentSmallHeapBytes,
		)
	}
	if opt.TouchStride <= 0 || opt.TouchStride > opt.AllocationBytes {
		return fmt.Errorf(
			"runtime baseline: touch stride must be between 1 and allocation bytes",
		)
	}
	if opt.InnerSpin <= 0 || opt.HoldSpin <= 0 {
		return fmt.Errorf("runtime baseline: spin counts must be positive")
	}
	return nil
}

func requiredMappingCount(sample rsstelemetry.RSSSample, index int) (uint64, error) {
	if sample.RSSBytes == 0 {
		return 0, fmt.Errorf("runtime baseline: sample %d has zero RSS", index)
	}
	if sample.MappingCount == nil || *sample.MappingCount == 0 {
		return 0, fmt.Errorf("runtime baseline: sample %d has no mapping count", index)
	}
	return *sample.MappingCount, nil
}

func signedDelta(last uint64, first uint64) (int64, error) {
	if last >= first {
		delta := last - first
		if delta > math.MaxInt64 {
			return 0, fmt.Errorf("unsigned delta %d overflows int64", delta)
		}
		return int64(delta), nil
	}
	delta := first - last
	if delta > math.MaxInt64 {
		return 0, fmt.Errorf("unsigned delta %d overflows int64", delta)
	}
	return -int64(delta), nil
}

func processExitStatus(err error) int {
	if err == nil {
		return 0
	}
	if exitErr, ok := err.(*exec.ExitError); ok {
		return exitErr.ExitCode()
	}
	return 255
}

func writeJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}
