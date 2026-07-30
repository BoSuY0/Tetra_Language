package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestStaticA11InputsAndSchemas(t *testing.T) {
	root := repoRoot(t)
	if err := validateStaticInputs(root); err != nil {
		t.Fatal(err)
	}
	if err := validateExternalReceiptSchema(root); err != nil {
		t.Fatal(err)
	}
	if err := validateSchemaDocuments(root); err != nil {
		t.Fatal(err)
	}
	if err := validateSchemaSemantics(root); err != nil {
		t.Fatal(err)
	}
}

func TestA11ProducerValidatorSeparation(t *testing.T) {
	if err := validateProducerSeparation(repoRoot(t)); err != nil {
		t.Fatal(err)
	}
}

func TestA11NegativeFixturesRejectEveryBoundary(t *testing.T) {
	root := repoRoot(t)
	report, err := validateNegativeFixtures(
		root,
		filepath.Join(root, "tools/cmd/validate-surface-a11-capability/testdata"),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"calibration",
		"cgroup-ancestry",
		"freshness",
		"hardware",
		"headed-gpu",
		"lease",
		"receipt",
		"sample-count",
	}
	if strings.Join(report.RejectedCategories, ",") != strings.Join(want, ",") {
		t.Fatalf("categories = %v", report.RejectedCategories)
	}
	if report.ExternalCapabilityEvidenceEligible {
		t.Fatal("negative fixture report became capability evidence")
	}
}

func TestA11CandidateRejectsFixtureAndExpiredReceipt(t *testing.T) {
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	if err := validateProbeCandidate(validProbeCandidate(now), now); err != nil {
		t.Fatalf("valid candidate rejected: %v", err)
	}
	candidate := validProbeCandidate(now)
	candidate.Receipt.Fixture = true
	if err := validateProbeCandidate(candidate, now); err == nil {
		t.Fatal("fixture receipt was accepted")
	}
	candidate = validProbeCandidate(now)
	candidate.Receipt.ExpiresAt = now.Add(-time.Second).Format(time.RFC3339)
	if err := validateProbeCandidate(candidate, now); err == nil {
		t.Fatal("expired receipt was accepted")
	}
}

func TestA11CandidateRejectsReceiptDigestMutation(t *testing.T) {
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	candidate := validProbeCandidate(now)
	candidate.Receipt.Binding["profile_id"] = "different-profile"
	if err := validateProbeCandidate(candidate, now); err == nil {
		t.Fatal("receipt digest mutation was accepted")
	}
}

func TestA11IndependentCalibrationRecomputation(t *testing.T) {
	report := calibrationReportProjection{
		Schema:       "tetra.surface.a11-calibration-report.v1",
		ProfileID:    profileID,
		Clock:        "CLOCK_MONOTONIC",
		CPUAffinity:  []int{0},
		SamplesNS:    make([]int64, 21),
		MedianNS:     100000000,
		PopulationCV: 0,
		ThermalThrottleBefore: map[string]uint64{
			"/sys/test/throttle_count": 0,
		},
		ThermalThrottleAfter: map[string]uint64{
			"/sys/test/throttle_count": 0,
		},
		MaxTemperatureMillicelsius: 50000,
	}
	for index := range report.SamplesNS {
		report.SamplesNS[index] = 100000000
	}
	if err := validateCalibrationReport(report); err != nil {
		t.Fatalf("valid calibration rejected: %v", err)
	}
	report.SamplesNS = report.SamplesNS[:20]
	if err := validateCalibrationReport(report); err == nil {
		t.Fatal("20-sample calibration was accepted")
	}
}

func TestA11IndependentBlankBaselineRecomputation(t *testing.T) {
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	receipt := validProbeCandidate(now).Receipt
	report := blankBaselineProjection{
		Schema:                             "tetra.surface.a11-blank-baselines.v1",
		ProfileID:                          profileID,
		LeaseID:                            receipt.LeaseID,
		AttemptID:                          receipt.AttemptID,
		WarmupSeconds:                      10,
		SampleIntervalSeconds:              1,
		SamplesPerAttempt:                  600,
		Attempts:                           make([]blankAttemptProjection, 30),
		SteadyP95Bytes:                     100,
		PeakP95Bytes:                       200,
		SteadyLimitBytes:                   728 * 1024 * 1024,
		PeakLimitBytes:                     960 * 1024 * 1024,
		CapturedAt:                         now.Add(-time.Minute).Format(time.RFC3339),
		ExternalCapabilityEvidenceEligible: false,
		SelfSHA256:                         strings.Repeat("0", 64),
	}
	for index := range report.Attempts {
		report.Attempts[index] = blankAttemptProjection{
			Attempt:            index + 1,
			ChromeProduct:      "Chrome/148.0.7778.97",
			GPUVendor:          "Intel",
			GPUDevice:          "Intel UHD integrated",
			GPUDriver:          "Mesa",
			VulkanStatus:       "enabled",
			WebGPUStatus:       "enabled",
			CgroupPath:         "/a11/blank",
			ProcessCount:       4,
			MemorySamplesBytes: make([]uint64, 600),
			SteadyMemoryBytes:  100,
			PeakMemoryBytes:    200,
			AncestryVerified:   true,
			StderrBytes:        0,
			StderrSHA256:       strings.Repeat("a", 64),
		}
		for sample := range report.Attempts[index].MemorySamplesBytes {
			report.Attempts[index].MemorySamplesBytes[sample] = 100
		}
	}
	compact, err := canonicalJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	report.SelfSHA256 = sha256Hex(compact)
	directory := t.TempDir()
	for attempt := 1; attempt <= 30; attempt++ {
		if err := os.WriteFile(
			filepath.Join(directory, fmt.Sprintf("blank-%02d.stderr", attempt)),
			nil,
			0o600,
		); err != nil {
			t.Fatal(err)
		}
		report.Attempts[attempt-1].StderrSHA256 = sha256Hex(nil)
	}
	report.SelfSHA256 = strings.Repeat("0", 64)
	compact, err = canonicalJSON(report)
	if err != nil {
		t.Fatal(err)
	}
	report.SelfSHA256 = sha256Hex(compact)
	if err := validateBlankBaselines(report, receipt, directory, now); err != nil {
		t.Fatalf("valid blank baselines rejected: %v", err)
	}
	report.Attempts[0].MemorySamplesBytes = report.Attempts[0].MemorySamplesBytes[:599]
	if err := validateBlankBaselines(report, receipt, directory, now); err == nil {
		t.Fatal("599-sample blank attempt was accepted")
	}
}

func TestNegativeFixtureDirectoryCannotContainUnknownCase(t *testing.T) {
	root := repoRoot(t)
	dir := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(
		root,
		"tools/cmd/validate-surface-a11-capability/testdata/receipt.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "unknown.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateNegativeFixtures(root, dir); err == nil {
		t.Fatal("unknown negative fixture filename was accepted")
	}
}
