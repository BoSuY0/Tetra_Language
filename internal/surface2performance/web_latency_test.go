package surface2performance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebLatencyRequiresThirtyIdentityBoundRealTraces(t *testing.T) {
	root := t.TempDir()
	manifest := writeWebLatencyFixture(t, root, nil)
	out := filepath.Join(root, "latency.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"web-latency", "--manifest", manifest, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("web-latency code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var report webLatencyReport
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != webLatencyReportSchemaV1 || report.TraceCount != 30 ||
		report.ColdMeaningfulP95MS != 120 || report.WarmMeaningfulP95MS != 60 ||
		report.InputToPresentP95MS != 15 || report.FrameBuildRasterP95MS != 7 ||
		!report.ColdBudgetPass || !report.WarmBudgetPass || !report.InputBudgetPass ||
		!report.FrameBudgetPass || report.PromotionEligible || len(report.Nonclaims) == 0 {
		t.Fatalf("web latency report = %#v", report)
	}
}

func TestWebLatencyRejectsFailedBudgetsBeforeReplacingOutput(t *testing.T) {
	root := t.TempDir()
	manifest := writeWebLatencyFixture(t, root, func(_ int, trace *webRunnerTrace) {
		trace.Timings = webTraceTimings{
			Bootstrap:          160,
			InitialPresent:     20,
			InteractionStep:    90,
			InteractionPresent: 10,
		}
		trace.FrameMetrics[0].FrameBuildMicros = 7000
		trace.FrameMetrics[0].RasterMicros = 4000
		trace.FrameMetrics[0].PresentedTimestampMS = 1030
		trace.FrameMetrics[0].InputToPresentMS = 30
	})
	out := filepath.Join(root, "latency.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"web-latency", "--manifest", manifest, "--out", out}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "budget") {
		t.Fatalf("failed budgets code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "keep" {
		t.Fatalf("failed latency budgets replaced output: %q %v", raw, err)
	}
}

func TestWebLatencyRejectsArtifactMutationBeforeReplacingOutput(t *testing.T) {
	root := t.TempDir()
	manifest := writeWebLatencyFixture(t, root, func(index int, trace *webRunnerTrace) {
		if index == 17 {
			trace.Artifact.PackageSHA256 = strings.Repeat("9", 64)
		}
	})
	out := filepath.Join(root, "latency.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"web-latency", "--manifest", manifest, "--out", out}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "artifact identity changed") {
		t.Fatalf("artifact mismatch code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "keep" {
		t.Fatalf("rejected latency validation replaced output: %q %v", raw, err)
	}
}

func TestWebLatencyRejectsMissingInputCorrelationAndEscapingTrace(t *testing.T) {
	root := t.TempDir()
	manifest := writeWebLatencyFixture(t, root, func(index int, trace *webRunnerTrace) {
		if index == 8 {
			trace.FrameMetrics[0].Flags = 1
			trace.FrameMetrics[0].InputTimestampMS = 0
			trace.FrameMetrics[0].InputSerial = 0
			trace.FrameMetrics[0].InputToPresentMS = 0
		}
	})
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"web-latency", "--manifest", manifest, "--out", filepath.Join(root, "latency.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "input-correlated") {
		t.Fatalf("missing correlation code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var value webLatencyManifest
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	value.Traces[0] = "../escape.json"
	raw, _ = json.MarshalIndent(value, "", "  ")
	if err := os.WriteFile(manifest, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"web-latency", "--manifest", manifest, "--out", filepath.Join(root, "escape-out.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "escapes manifest root") {
		t.Fatalf("escaping trace code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestWebLatencyRejectsNonContiguousRunIndices(t *testing.T) {
	root := t.TempDir()
	manifest := writeWebLatencyFixture(t, root, func(index int, trace *webRunnerTrace) {
		if index == requiredLatencyRuns {
			trace.Workload.RunIndex = requiredLatencyRuns + 1
		}
	})
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"web-latency", "--manifest", manifest, "--out", filepath.Join(root, "latency.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "contiguous run indices") {
		t.Fatalf("non-contiguous indices code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func writeWebLatencyFixture(t *testing.T, root string, mutate func(int, *webRunnerTrace)) string {
	t.Helper()
	manifest := webLatencyManifest{Schema: webLatencyManifestSchemaV1}
	for index := 1; index <= requiredLatencyRuns; index++ {
		trace := webRunnerTrace{
			Schema: "tetra.surface.web-runner-trace.v1", Stage: "complete", ExitCode: 0,
			Artifact:     webTraceArtifactIdentity{PackageSHA256: strings.Repeat("a", 64), WASMSHA256: strings.Repeat("b", 64), LoaderSHA256: strings.Repeat("c", 64), SupportSHA256: strings.Repeat("d", 64), RunnerSHA256: strings.Repeat("e", 64)},
			Environment:  webTraceEnvironment{Runtime: "node-browser-harness", RuntimeVersion: "v24.1.0", Platform: "linux", Arch: "x64", CPUInfoSHA256: strings.Repeat("f", 64)},
			Workload:     webTraceWorkload{RunIndex: index, WorkloadID: "studio-1280x800", DatasetSHA256: strings.Repeat("1", 64), FontSHA256: strings.Repeat("2", 64), Width: 1280, Height: 800, ReleaseMode: true},
			Timings:      webTraceTimings{Bootstrap: 100, InitialPresent: 20, InteractionStep: 50, InteractionPresent: 10},
			FrameMetrics: []webTraceFrameMetrics{{Flags: 5, FrameBuildMicros: 4000, RasterMicros: 3000, InputTimestampMS: 1000, InputSerial: index, PresentedTimestampMS: 1015, InputToPresentMS: 15}},
		}
		if mutate != nil {
			mutate(index, &trace)
		}
		rel := filepath.ToSlash(filepath.Join("traces", fmt.Sprintf("%02d.json", index)))
		if err := os.MkdirAll(filepath.Join(root, "traces"), 0o755); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.MarshalIndent(trace, "", "  ")
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		manifest.Traces = append(manifest.Traces, rel)
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	path := filepath.Join(root, "web-latency-manifest.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
