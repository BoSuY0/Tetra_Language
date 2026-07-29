package surface2performance

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"sort"
	"strings"
)

const (
	webLatencyManifestSchemaV1 = "tetra.surface2.performance.web-latency-manifest.v1"
	webLatencyReportSchemaV1   = "tetra.surface2.performance.web-latency.v1"
	requiredLatencyRuns        = 30
)

type webLatencyManifest struct {
	Schema string   `json:"schema"`
	Traces []string `json:"traces"`
}

type webTraceArtifactIdentity struct {
	PackageSHA256 string `json:"package_sha256"`
	WASMSHA256    string `json:"wasm_sha256"`
	LoaderSHA256  string `json:"loader_sha256"`
	SupportSHA256 string `json:"support_sha256"`
	RunnerSHA256  string `json:"runner_sha256"`
}

type webTraceEnvironment struct {
	Runtime        string `json:"runtime"`
	RuntimeVersion string `json:"runtime_version"`
	Platform       string `json:"platform"`
	Arch           string `json:"arch"`
	CPUInfoSHA256  string `json:"cpu_info_sha256"`
}

type webTraceWorkload struct {
	RunIndex      int    `json:"run_index"`
	WorkloadID    string `json:"workload_id"`
	DatasetSHA256 string `json:"dataset_sha256"`
	FontSHA256    string `json:"font_sha256"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	ReleaseMode   bool   `json:"release_mode"`
}

type webTraceTimings struct {
	Bootstrap          float64 `json:"bootstrap"`
	InitialPresent     float64 `json:"initial_present"`
	InteractionStep    float64 `json:"interaction_step"`
	InteractionPresent float64 `json:"interaction_present"`
}

type webTraceFrameMetrics struct {
	Flags                int     `json:"flags"`
	FrameBuildMicros     int     `json:"frameBuildMicros"`
	RasterMicros         int     `json:"rasterMicros"`
	InputTimestampMS     int     `json:"inputTimestampMS"`
	InputSerial          int     `json:"inputSerial"`
	PresentedTimestampMS float64 `json:"presentedTimestampMS"`
	InputToPresentMS     float64 `json:"inputToPresentMS"`
}

// webRunnerTrace lists every top-level field emitted by web_run_module.mjs so
// evidence decoding can reject unknown fields without discarding non-latency
// trace content.
type webRunnerTrace struct {
	Schema        string                   `json:"schema"`
	WASMPath      string                   `json:"wasm_path"`
	Stage         string                   `json:"stage"`
	ExitCode      int                      `json:"exit_code"`
	Artifact      webTraceArtifactIdentity `json:"artifact_identity"`
	Environment   webTraceEnvironment      `json:"environment_identity"`
	Workload      webTraceWorkload         `json:"workload_identity"`
	Timings       webTraceTimings          `json:"timings_ms"`
	FrameMetrics  []webTraceFrameMetrics   `json:"frame_metrics"`
	Frames        json.RawMessage          `json:"frames"`
	AppSteps      json.RawMessage          `json:"application_steps"`
	A11yGen       json.RawMessage          `json:"accessibility_generations"`
	A11yHistory   json.RawMessage          `json:"accessibility_history_generations"`
	A11yTexts     json.RawMessage          `json:"accessibility_texts"`
	Clipboard     json.RawMessage          `json:"clipboard_writes"`
	Reloads       json.RawMessage          `json:"reloads"`
	ReloadRejects json.RawMessage          `json:"reload_rejections"`
	SettingsOps   json.RawMessage          `json:"settings_operations"`
	FrameBounds   json.RawMessage          `json:"frame_boundaries"`
	Settings      json.RawMessage          `json:"settings"`
	Idle          json.RawMessage          `json:"idle"`
}

type webLatencyRun struct {
	RunIndex                 int     `json:"run_index"`
	TraceSHA256              string  `json:"trace_sha256"`
	ColdMeaningfulMS         float64 `json:"cold_meaningful_ms"`
	WarmMeaningfulMS         float64 `json:"warm_meaningful_ms"`
	InputToPresentWorstMS    float64 `json:"input_to_present_worst_ms"`
	FrameBuildRasterRunP95MS float64 `json:"frame_build_raster_run_p95_ms"`
}

type webLatencyReport struct {
	Schema                string                   `json:"schema"`
	ManifestSHA256        string                   `json:"manifest_sha256"`
	TraceCount            int                      `json:"trace_count"`
	Artifact              webTraceArtifactIdentity `json:"artifact_identity"`
	Environment           webTraceEnvironment      `json:"environment_identity"`
	WorkloadID            string                   `json:"workload_id"`
	Runs                  []webLatencyRun          `json:"runs"`
	ColdMeaningfulP95MS   float64                  `json:"cold_meaningful_p95_ms"`
	WarmMeaningfulP95MS   float64                  `json:"warm_meaningful_p95_ms"`
	InputToPresentP95MS   float64                  `json:"input_to_present_p95_ms"`
	FrameBuildRasterP95MS float64                  `json:"frame_build_raster_p95_ms"`
	ColdBudgetPass        bool                     `json:"cold_budget_pass"`
	WarmBudgetPass        bool                     `json:"warm_budget_pass"`
	InputBudgetPass       bool                     `json:"input_budget_pass"`
	FrameBudgetPass       bool                     `json:"frame_budget_pass"`
	PromotionEligible     bool                     `json:"promotion_eligible"`
	Nonclaims             []string                 `json:"nonclaims"`
}

func runWebLatencyValidation(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface-perf-smoke web-latency", flag.ContinueOnError)
	flags.SetOutput(stderr)
	manifestPath := flags.String("manifest", "", "manifest containing exactly 30 Web runner traces")
	out := flags.String("out", "", "atomic Web latency validation JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*manifestPath) == "" || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(stderr, "usage: surface-perf-smoke web-latency --manifest FILE --out FILE")
		return 2
	}
	report, err := validateWebLatencyManifest(*manifestPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeRawPerformanceAtomic(*out, append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "validated %d identity-bound Web latency traces\n", report.TraceCount)
	return 0
}

func validateWebLatencyManifest(path string) (webLatencyReport, error) {
	rawManifest, err := readRegularPerformanceFile(path)
	if err != nil {
		return webLatencyReport{}, err
	}
	var manifest webLatencyManifest
	if err := decodePerformanceStrict(rawManifest, &manifest); err != nil {
		return webLatencyReport{}, err
	}
	if manifest.Schema != webLatencyManifestSchemaV1 || len(manifest.Traces) != requiredLatencyRuns {
		return webLatencyReport{}, fmt.Errorf("Web latency manifest requires exactly %d traces", requiredLatencyRuns)
	}
	root := filepath.Dir(path)
	seenPath, seenIndex := map[string]bool{}, map[int]bool{}
	runs := make([]webLatencyRun, 0, requiredLatencyRuns)
	cold, warm, input, frame := make([]float64, 0, requiredLatencyRuns), make([]float64, 0, requiredLatencyRuns), make([]float64, 0, requiredLatencyRuns), make([]float64, 0, requiredLatencyRuns)
	var first webRunnerTrace
	for ordinal, rel := range manifest.Traces {
		full, err := confinedPerformancePath(root, rel, seenPath)
		if err != nil {
			return webLatencyReport{}, err
		}
		raw, err := readRegularPerformanceFile(full)
		if err != nil {
			return webLatencyReport{}, err
		}
		var trace webRunnerTrace
		if err := decodePerformanceStrict(raw, &trace); err != nil {
			return webLatencyReport{}, fmt.Errorf("decode Web trace %s: %w", rel, err)
		}
		if err := validateWebRunnerTrace(trace); err != nil {
			return webLatencyReport{}, fmt.Errorf("Web trace %s: %w", rel, err)
		}
		if seenIndex[trace.Workload.RunIndex] {
			return webLatencyReport{}, errors.New("Web traces contain duplicate run index")
		}
		seenIndex[trace.Workload.RunIndex] = true
		if ordinal == 0 {
			first = trace
		} else {
			if trace.Artifact != first.Artifact {
				return webLatencyReport{}, errors.New("Web trace artifact identity changed across runs")
			}
			if trace.Environment != first.Environment {
				return webLatencyReport{}, errors.New("Web trace environment identity changed across runs")
			}
			if !sameWebWorkload(trace.Workload, first.Workload) {
				return webLatencyReport{}, errors.New("Web trace workload identity changed across runs")
			}
		}
		coldMS := trace.Timings.Bootstrap + trace.Timings.InitialPresent
		warmMS := trace.Timings.InteractionStep + trace.Timings.InteractionPresent
		inputWorst := 0.0
		frameValues := make([]float64, 0, len(trace.FrameMetrics))
		for _, metrics := range trace.FrameMetrics {
			if metrics.Flags&1 != 0 {
				frameValues = append(frameValues, float64(metrics.FrameBuildMicros+metrics.RasterMicros)/1000)
			}
			if metrics.Flags&4 != 0 && metrics.InputToPresentMS > inputWorst {
				inputWorst = metrics.InputToPresentMS
			}
		}
		frameP95 := percentile95(frameValues)
		runs = append(runs, webLatencyRun{RunIndex: trace.Workload.RunIndex, TraceSHA256: shaBytes(raw), ColdMeaningfulMS: coldMS, WarmMeaningfulMS: warmMS, InputToPresentWorstMS: inputWorst, FrameBuildRasterRunP95MS: frameP95})
		cold, warm, input, frame = append(cold, coldMS), append(warm, warmMS), append(input, inputWorst), append(frame, frameP95)
	}
	for index := 1; index <= requiredLatencyRuns; index++ {
		if !seenIndex[index] {
			return webLatencyReport{}, fmt.Errorf("Web traces require contiguous run indices 1..%d", requiredLatencyRuns)
		}
	}
	sort.Slice(runs, func(i, j int) bool { return runs[i].RunIndex < runs[j].RunIndex })
	coldP95, warmP95, inputP95, frameP95 := percentile95(cold), percentile95(warm), percentile95(input), percentile95(frame)
	report := webLatencyReport{Schema: webLatencyReportSchemaV1, ManifestSHA256: shaBytes(rawManifest), TraceCount: len(runs), Artifact: first.Artifact, Environment: first.Environment, WorkloadID: first.Workload.WorkloadID, Runs: runs,
		ColdMeaningfulP95MS: coldP95, WarmMeaningfulP95MS: warmP95, InputToPresentP95MS: inputP95, FrameBuildRasterP95MS: frameP95,
		ColdBudgetPass: coldP95 <= 150, WarmBudgetPass: warmP95 <= 80, InputBudgetPass: inputP95 <= 20, FrameBudgetPass: frameP95 <= 8,
		PromotionEligible: false, Nonclaims: []string{"Node browser harness overhead is reported separately from a real browser", "Web latency validation does not establish Linux presentation latency", "allocation and pinned-runner approval gates remain separate"}}
	failed := make([]string, 0, 4)
	if !report.ColdBudgetPass {
		failed = append(failed, "cold meaningful frame p95")
	}
	if !report.WarmBudgetPass {
		failed = append(failed, "warm meaningful frame p95")
	}
	if !report.InputBudgetPass {
		failed = append(failed, "input-to-present p95")
	}
	if !report.FrameBudgetPass {
		failed = append(failed, "frame build+raster p95")
	}
	if len(failed) != 0 {
		return webLatencyReport{}, fmt.Errorf("Web latency budget failure: %s", strings.Join(failed, ", "))
	}
	return report, nil
}

func validateWebRunnerTrace(trace webRunnerTrace) error {
	if trace.Schema != "tetra.surface.web-runner-trace.v1" || trace.Stage != "complete" || trace.ExitCode != 0 {
		return errors.New("trace is not a successful complete Web runner trace")
	}
	for _, hash := range []string{trace.Artifact.PackageSHA256, trace.Artifact.WASMSHA256, trace.Artifact.LoaderSHA256, trace.Artifact.SupportSHA256, trace.Artifact.RunnerSHA256, trace.Environment.CPUInfoSHA256, trace.Workload.DatasetSHA256, trace.Workload.FontSHA256} {
		if !validRawSHA256(hash) {
			return errors.New("trace has invalid artifact, environment, dataset, or font SHA-256")
		}
	}
	if trace.Environment.Runtime != "node-browser-harness" || strings.TrimSpace(trace.Environment.RuntimeVersion) == "" || strings.TrimSpace(trace.Environment.Platform) == "" || strings.TrimSpace(trace.Environment.Arch) == "" {
		return errors.New("trace has incomplete environment identity")
	}
	if trace.Workload.RunIndex < 1 || trace.Workload.RunIndex > 1000 || !trace.Workload.ReleaseMode || trace.Workload.Width < 1 || trace.Workload.Width > 8192 || trace.Workload.Height < 1 || trace.Workload.Height > 8192 || !validPerformanceIdentity(trace.Workload.WorkloadID) {
		return errors.New("trace has invalid workload identity")
	}
	for _, value := range []float64{trace.Timings.Bootstrap, trace.Timings.InitialPresent, trace.Timings.InteractionStep, trace.Timings.InteractionPresent} {
		if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return errors.New("trace has invalid phase timing")
		}
	}
	if len(trace.FrameMetrics) == 0 {
		return errors.New("trace has no MET2 frame metrics")
	}
	hasTiming, hasInput := false, false
	for _, metrics := range trace.FrameMetrics {
		if metrics.Flags & ^7 != 0 {
			return errors.New("trace has unknown MET2 validity flags")
		}
		if metrics.Flags&1 != 0 {
			if metrics.FrameBuildMicros < 0 || metrics.RasterMicros < 0 {
				return errors.New("trace has negative MET2 timing")
			}
			hasTiming = true
		} else if metrics.FrameBuildMicros != 0 || metrics.RasterMicros != 0 {
			return errors.New("trace has timing values without MET2 timing validity")
		}
		if metrics.Flags&4 != 0 {
			delta := metrics.PresentedTimestampMS - float64(metrics.InputTimestampMS)
			if metrics.InputTimestampMS <= 0 || metrics.InputSerial <= 0 || metrics.InputToPresentMS < 0 || math.IsNaN(metrics.InputToPresentMS) || math.IsInf(metrics.InputToPresentMS, 0) || delta < 0 || math.Abs(delta-metrics.InputToPresentMS) > 0.5 {
				return errors.New("trace has invalid input-correlated MET2 presentation timing")
			}
			hasInput = true
		} else if metrics.InputTimestampMS != 0 || metrics.InputSerial != 0 || metrics.InputToPresentMS != 0 {
			return errors.New("trace has input values without MET2 input validity")
		}
	}
	if !hasTiming || !hasInput {
		return errors.New("trace requires timing-valid and input-correlated MET2 frames")
	}
	return nil
}

func validPerformanceIdentity(value string) bool {
	if value == "" || len(value) > 160 || strings.Contains(value, "..") {
		return false
	}
	for _, ch := range value {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune("._:-", ch)) {
			return false
		}
	}
	return true
}

func sameWebWorkload(a, b webTraceWorkload) bool { a.RunIndex, b.RunIndex = 0, 0; return a == b }

func confinedPerformancePath(root, rel string, seen map[string]bool) (string, error) {
	clean := filepath.Clean(rel)
	if rel == "" || filepath.IsAbs(rel) || clean != rel || clean == "." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || seen[clean] {
		return "", errors.New("Web trace path is duplicate or escapes manifest root")
	}
	seen[clean] = true
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	fullAbs, err := filepath.Abs(filepath.Join(root, clean))
	if err != nil {
		return "", err
	}
	relative, err := filepath.Rel(rootAbs, fullAbs)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", errors.New("Web trace path escapes manifest root")
	}
	return fullAbs, nil
}

func percentile95(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	index := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	return sorted[index]
}
