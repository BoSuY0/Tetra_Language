package surfaceelectron

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSurfaceElectronComparisonAcceptsMethodFirstReport(t *testing.T) {
	if err := ValidateReport(mustComparisonJSON(t, validComparisonReport())); err != nil {
		t.Fatalf("ValidateReport returned error: %v", err)
	}
}

func TestSurfaceElectronComparisonRejectsOfficialBenchmarkClaim(t *testing.T) {
	report := validComparisonReport()
	report.Positioning.OfficialBenchmarkClaim = true
	report.NegativeGuards.OfficialBenchmarkClaimRejected = false
	err := ValidateReport(mustComparisonJSON(t, report))
	requireComparisonIssue(t, err, "official benchmark")
}

func TestSurfaceElectronComparisonRejectsCherryPickedHardware(t *testing.T) {
	report := validComparisonReport()
	report.Environment.CherryPickedHardware = true
	report.NegativeGuards.CherryPickedHardwareRejected = false
	err := ValidateReport(mustComparisonJSON(t, report))
	requireComparisonIssue(t, err, "cherry-picked")
}

func TestSurfaceElectronComparisonRejectsUnfairAppShape(t *testing.T) {
	report := validComparisonReport()
	report.AppPairs[0].SameFeatureSet = false
	report.AppPairs[0].UnfairAppShape = true
	report.NegativeGuards.UnfairAppShapeRejected = false
	err := ValidateReport(mustComparisonJSON(t, report))
	requireComparisonIssue(t, err, "app shape")
}

func TestSurfaceElectronComparisonRejectsMissingVariance(t *testing.T) {
	report := validComparisonReport()
	report.Method.VarianceReported = false
	report.Metrics[0].VarianceReported = false
	report.NegativeGuards.MissingVarianceRejected = false
	err := ValidateReport(mustComparisonJSON(t, report))
	requireComparisonIssue(t, err, "variance")
}

func TestSurfaceElectronComparisonRejectsMissingEnvironment(t *testing.T) {
	report := validComparisonReport()
	report.Environment.Hardware = ""
	report.Method.SameMeasurementTool = false
	report.NegativeGuards.MissingEnvironmentRejected = false
	err := ValidateReport(mustComparisonJSON(t, report))
	requireComparisonIssue(t, err, "environment")
}

func TestSurfaceElectronComparisonRejectsSingleSmokeFasterThanElectronClaim(t *testing.T) {
	report := validComparisonReport()
	report.Method.SampleCount = 1
	report.Positioning.FasterThanElectronClaim = true
	report.Positioning.Claim = "Surface is faster than Electron."
	report.NegativeGuards.SingleSmokeFasterThanElectronRejected = false
	err := ValidateReport(mustComparisonJSON(t, report))
	requireComparisonIssue(t, err, "faster than Electron")
}

func requireComparisonIssue(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected issue containing %q, got nil", want)
	}
	if !strings.Contains(strings.ToLower(err.Error()), strings.ToLower(want)) {
		t.Fatalf("error = %v, want substring %q", err, want)
	}
}

func mustComparisonJSON(t *testing.T, report Report) []byte {
	t.Helper()
	raw, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func validComparisonReport() Report {
	return ValidFixtureReport()
}
