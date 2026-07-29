package surface2performance

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSurfacePerformanceSoakValidatesThirtyMinutePostWarmGrowth(t *testing.T) {
	root := t.TempDir()
	report := pairedRawReport("soak-pair", 1, "surface", 32<<20, 180)
	report.Workload.Phase = "soak"
	report.SampleIntervalMicros = 1_000_000
	report.StartedUnixNano = 1_000_000_000
	report.Samples = make([]rawPerformancePoint, 1801)
	for index := range report.Samples {
		rss := uint64(30 << 20)
		if index >= 1500 {
			rss = 31 << 20
		}
		report.Samples[index] = rawPerformancePoint{UnixNano: report.StartedUnixNano + int64(index)*1_000_000_000, ProcessCount: 1, RSSBytes: rss, PSSBytes: rss / 2, UserCPUTicks: uint64(index / 10)}
	}
	report.FinishedUnixNano = report.Samples[len(report.Samples)-1].UnixNano + 1
	report.PeakRSSBytes = 32 << 20
	raw, _ := json.MarshalIndent(report, "", "  ")
	input := filepath.Join(root, "soak-raw.json")
	if err := os.WriteFile(input, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "soak-report.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"soak", "--report", input, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("soak code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var result soakReport
	resultRaw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(resultRaw, &result); err != nil {
		t.Fatal(err)
	}
	if result.Schema != soakReportSchemaV1 || result.ObservedMinutes < 30 || result.PostWarmGrowthBytes != 1<<20 || !result.GrowthBudgetPass || result.PromotionEligible {
		t.Fatalf("soak report = %#v", result)
	}
}

func TestSurfacePerformanceSoakRejectsShortRawRunBeforeReplacingOutput(t *testing.T) {
	root := t.TempDir()
	report := pairedRawReport("short-soak", 1, "surface", 32<<20, 1)
	report.Workload.Phase = "soak"
	raw, _ := json.MarshalIndent(report, "", "  ")
	input := filepath.Join(root, "short.json")
	if err := os.WriteFile(input, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "soak-report.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"soak", "--report", input, "--out", out}, &stdout, &stderr); code == 0 {
		t.Fatal("short soak run was accepted")
	}
	after, _ := os.ReadFile(out)
	if string(after) != "keep" {
		t.Fatalf("rejected soak replaced output: %q", after)
	}
}

func TestSurfacePerformanceSoakRejectsGrowthOverBudgetBeforeReplacingOutput(t *testing.T) {
	root := t.TempDir()
	report := pairedRawReport("leaking-soak", 1, "surface", 40<<20, 180)
	report.Workload.Phase = "soak"
	report.SampleIntervalMicros = 1_000_000
	report.StartedUnixNano = 1_000_000_000
	report.Samples = make([]rawPerformancePoint, 1801)
	for index := range report.Samples {
		rss := uint64(30 << 20)
		if index >= 1500 {
			rss = 33 << 20
		}
		report.Samples[index] = rawPerformancePoint{UnixNano: report.StartedUnixNano + int64(index)*1_000_000_000, ProcessCount: 1, RSSBytes: rss, PSSBytes: rss / 2, UserCPUTicks: uint64(index / 10)}
	}
	report.FinishedUnixNano = report.Samples[len(report.Samples)-1].UnixNano + 1
	report.PeakRSSBytes = 40 << 20
	raw, _ := json.MarshalIndent(report, "", "  ")
	input := filepath.Join(root, "leaking.json")
	if err := os.WriteFile(input, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "soak-report.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"soak", "--report", input, "--out", out}, &stdout, &stderr); code == 0 || !bytes.Contains(stderr.Bytes(), []byte("growth")) {
		t.Fatalf("over-budget soak code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	after, _ := os.ReadFile(out)
	if string(after) != "keep" {
		t.Fatalf("over-budget soak replaced output: %q", after)
	}
}
