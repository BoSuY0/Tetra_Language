package surface2performance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/internal/surface2buildmanifest"
)

func TestSurfacePerformanceCompareRequiresThirtyIdentityMatchedRawPairs(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	out := filepath.Join(root, "comparison.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("compare code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	var report pairedComparisonReport
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != pairedReportSchemaV1 || report.PairCount != 30 || !report.RSSBudgetPass || !report.PeakRSSBudgetPass || !report.IdleCPUBudgetPass || !report.AbsoluteIdleCPUBudgetPass ||
		!report.SteadyRSSAbsoluteBudgetPass || !report.PeakRSSAbsoluteBudgetPass || report.MedianSurfaceRSSBytes > 40<<20 || report.MedianSurfacePeakRSSBytes > 64<<20 ||
		!report.PackageBudgetPass || report.SurfacePackageBytes != 20 || report.ElectronPackageBytes != 100 || report.PackageRatio != 0.20 ||
		report.MedianRSSRatio > 0.40 || report.MedianPeakRSSRatio > 0.40 || report.MedianCPURatio > 0.50 || report.MedianSurfaceCPUCoreFraction > 0.003 || report.PromotionEligible || len(report.Nonclaims) == 0 {
		t.Fatalf("paired report = %#v", report)
	}
}

func TestSurfacePerformanceFreezePairsProducesHashBoundManifest(t *testing.T) {
	root := t.TempDir()
	_ = writePairedFixture(t, root, false)
	out := filepath.Join(root, "frozen-pairs.json")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"freeze-pairs", "--root", root, "--surface-dir", "surface", "--electron-dir", "electron", "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("freeze pairs code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var manifest pairedManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Schema != pairedManifestSchemaV2 || len(manifest.Surface) != 30 || len(manifest.Electron) != 30 || !validRawSHA256(manifest.Surface[0].SHA256) {
		t.Fatalf("frozen pairs manifest = %#v", manifest)
	}
	if code := Run([]string{"compare", "--manifest", out, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code != 0 {
		t.Fatalf("compare frozen pairs code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceFreezePairsRefusesOutputReplacement(t *testing.T) {
	root := t.TempDir()
	_ = writePairedFixture(t, root, false)
	out := filepath.Join(root, "frozen-pairs.json")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"freeze-pairs", "--root", root, "--surface-dir", "surface", "--electron-dir", "electron", "--out", out}, &stdout, &stderr); code == 0 {
		t.Fatalf("freeze pairs replaced output stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if raw, err := os.ReadFile(out); err != nil || string(raw) != "keep" {
		t.Fatalf("freeze pairs changed output: %q %v", raw, err)
	}
}

func TestSurfacePerformanceCompareRejectsLegacyUnhashedPairsV1Manifest(t *testing.T) {
	root := t.TempDir()
	manifestPath := writePairedFixture(t, root, false)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest pairedManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Schema = "tetra.surface2.performance.pairs.v1"
	raw, _ = json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(manifestPath, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifestPath, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "exactly 30") {
		t.Fatalf("legacy pairs.v1 code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsNonCanonicalPairsV2Encoding(t *testing.T) {
	root := t.TempDir()
	manifestPath := writePairedFixture(t, root, false)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest pairedManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	compact, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(compact, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifestPath, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "canonical") {
		t.Fatalf("noncanonical pairs.v2 code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsSymlinkedManifestParent(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	link := filepath.Join(t.TempDir(), "evidence-link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	linkedManifest := filepath.Join(link, filepath.Base(manifest))
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", linkedManifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "symlink") {
		t.Fatalf("symlinked evidence parent code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsPackageMutationAcrossRuns(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	path := filepath.Join(root, "surface", "17.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report rawPerformanceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	report.Package.SHA256 = strings.Repeat("9", 64)
	raw, _ = json.MarshalIndent(report, "", "  ")
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rehashPairedFixtureReport(t, manifest, "surface/17.json", raw)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "package identity changed") {
		t.Fatalf("package mutation code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsBenchmarkEnvironmentDriftAcrossRuns(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	for _, variant := range []string{"surface", "electron"} {
		relative := filepath.ToSlash(filepath.Join(variant, "17.json"))
		path := filepath.Join(root, filepath.FromSlash(relative))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var report rawPerformanceReport
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatal(err)
		}
		report.Environment.CPUInfoSHA256 = strings.Repeat("8", 64)
		raw, _ = json.MarshalIndent(report, "", "  ")
		raw = append(raw, '\n')
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		rehashPairedFixtureReport(t, manifest, relative, raw)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "benchmark protocol") {
		t.Fatalf("environment drift code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsSamplerMutationAcrossRuns(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	relative := "surface/17.json"
	path := filepath.Join(root, filepath.FromSlash(relative))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report rawPerformanceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	report.Sampler.SHA256 = strings.Repeat("5", 64)
	raw, _ = json.MarshalIndent(report, "", "  ")
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rehashPairedFixtureReport(t, manifest, relative, raw)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "sampler identity changed") {
		t.Fatalf("sampler mutation code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceFreezePairsRejectsDifferentSamplerBinaries(t *testing.T) {
	root := t.TempDir()
	_ = writePairedFixture(t, root, false)
	for index := 1; index <= requiredPairedRuns; index++ {
		path := filepath.Join(root, "electron", fmt.Sprintf("%02d.json", index))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var report rawPerformanceReport
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatal(err)
		}
		report.Sampler.SHA256 = strings.Repeat("5", 64)
		raw, _ = json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"freeze-pairs", "--root", root, "--surface-dir", "surface", "--electron-dir", "electron", "--out", filepath.Join(root, "frozen-pairs.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "different sampler binaries") {
		t.Fatalf("different sampler freeze code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsValidRawReportMutationAgainstManifestHash(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	path := filepath.Join(root, "surface", "17.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report rawPerformanceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	report.Samples[0].RSSBytes--
	raw, _ = json.MarshalIndent(report, "", "  ")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "comparison.json")
	if err := os.WriteFile(out, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", out}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "report SHA-256") {
		t.Fatalf("mutated raw report code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	if after, err := os.ReadFile(out); err != nil || string(after) != "keep" {
		t.Fatalf("mutated raw report replaced output: %q %v", after, err)
	}
}

func TestSurfacePerformanceCompareRejectsHashBoundNonCanonicalRawV2(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	relative := "surface/17.json"
	path := filepath.Join(root, filepath.FromSlash(relative))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report rawPerformanceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	compact, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	compact = append(compact, '\n')
	if err := os.WriteFile(path, compact, 0o644); err != nil {
		t.Fatal(err)
	}
	rehashPairedFixtureReport(t, manifest, relative, compact)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "raw.v2") || !strings.Contains(stderr.String(), "canonical") {
		t.Fatalf("noncanonical raw.v2 code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsSameExecutableForBothVariants(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	surfaceRaw, err := os.ReadFile(filepath.Join(root, "surface", "01.json"))
	if err != nil {
		t.Fatal(err)
	}
	var surfaceIdentity rawPerformanceReport
	if err := json.Unmarshal(surfaceRaw, &surfaceIdentity); err != nil {
		t.Fatal(err)
	}
	for index := 1; index <= requiredPairedRuns; index++ {
		path := filepath.Join(root, "electron", fmt.Sprintf("%02d.json", index))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var report rawPerformanceReport
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatal(err)
		}
		report.Executable = surfaceIdentity.Executable
		report.Package = surfaceIdentity.Package
		report.BuildManifest = testRawElectronBuildManifest(report.Executable.SHA256)
		report.BuildManifestSHA256, err = canonicalBuildManifestSHA(report.BuildManifest)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ = json.MarshalIndent(report, "", "  ")
		raw = append(raw, '\n')
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		rehashPairedFixtureReport(t, manifest, filepath.ToSlash(filepath.Join("electron", fmt.Sprintf("%02d.json", index))), raw)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "distinct executable") {
		t.Fatalf("same executable variants code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsMissingCapturedPackageArtifact(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	if err := os.Remove(filepath.Join(root, "packages", "electron", "app")); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "reverify") {
		t.Fatalf("missing live package code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsMissingCapturedSamplerBinary(t *testing.T) {
	root := t.TempDir()
	manifestPath := writePairedFixture(t, root, false)
	for _, variant := range []string{"surface", "electron"} {
		for index := 1; index <= requiredPairedRuns; index++ {
			relative := filepath.ToSlash(filepath.Join(variant, fmt.Sprintf("%02d.json", index)))
			path := filepath.Join(root, filepath.FromSlash(relative))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var report rawPerformanceReport
			if err := json.Unmarshal(raw, &report); err != nil {
				t.Fatal(err)
			}
			report.Sampler = rawSamplerIdentity{Schema: rawSamplerSchemaV1, ResolvedPath: filepath.Join(root, "missing-sampler"), SHA256: strings.Repeat("7", 64)}
			raw, _ = json.MarshalIndent(report, "", "  ")
			raw = append(raw, '\n')
			if err := os.WriteFile(path, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			rehashPairedFixtureReport(t, manifestPath, relative, raw)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifestPath, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "sampler") {
		t.Fatalf("missing live sampler code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsDirtyBuildManifest(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	path := filepath.Join(root, "surface", "01.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var report rawPerformanceReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	report.BuildManifest.VCS.Dirty = true
	report.BuildManifestSHA256, err = canonicalBuildManifestSHA(report.BuildManifest)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.MarshalIndent(report, "", "  ")
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	rehashPairedFixtureReport(t, manifest, "surface/01.json", raw)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", filepath.Join(root, "comparison.json")}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "clean Git") {
		t.Fatalf("dirty manifest code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfacePerformanceCompareRejectsIdentityMismatchBeforeReplacingOutput(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, true)
	out := filepath.Join(root, "comparison.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", out}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "identity mismatch") {
		t.Fatalf("mismatch code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil || string(raw) != "keep" {
		t.Fatalf("rejected comparison replaced output: %q %v", raw, err)
	}
}

func TestSurfacePerformanceCompareRejectsFailedBudgetsBeforeReplacingOutput(t *testing.T) {
	root := t.TempDir()
	manifest := writePairedFixture(t, root, false)
	for index := 1; index <= requiredPairedRuns; index++ {
		path := filepath.Join(root, "surface", fmt.Sprintf("%02d.json", index))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var report rawPerformanceReport
		if err := json.Unmarshal(raw, &report); err != nil {
			t.Fatal(err)
		}
		report.Samples[0].RSSBytes = 72 << 20
		report.Samples[1].RSSBytes = 80 << 20
		report.PeakRSSBytes = 96 << 20
		report.Wait4PeakRSSBytes = 96 << 20
		raw, _ = json.MarshalIndent(report, "", "  ")
		raw = append(raw, '\n')
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		rehashPairedFixtureReport(t, manifest, filepath.ToSlash(filepath.Join("surface", fmt.Sprintf("%02d.json", index))), raw)
	}
	out := filepath.Join(root, "comparison.json")
	if err := os.WriteFile(out, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"compare", "--manifest", manifest, "--out", out}, &stdout, &stderr); code == 0 || !strings.Contains(stderr.String(), "budget") {
		t.Fatalf("failed-budget comparison code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	after, _ := os.ReadFile(out)
	if string(after) != "keep" {
		t.Fatalf("failed-budget comparison replaced output: %q", after)
	}
}

func TestCPURatioNormalizesObservedSampleDuration(t *testing.T) {
	surface := pairedRawReport("pair", 1, "surface", 40<<20, 10)
	electron := pairedRawReport("pair", 1, "electron", 120<<20, 10)
	surface.Samples[0].UnixNano, surface.Samples[1].UnixNano = 100, 1100
	electron.Samples[0].UnixNano, electron.Samples[1].UnixNano = 100, 2100
	surfaceTicks, surfaceDuration, okSurface := cpuTickRateInputs(surface)
	electronTicks, electronDuration, okElectron := cpuTickRateInputs(electron)
	ratio := (float64(surfaceTicks) / float64(surfaceDuration)) / (float64(electronTicks) / float64(electronDuration))
	if !okSurface || !okElectron || ratio != 2 {
		t.Fatalf("duration-normalized inputs = %d/%d vs %d/%d ratio=%f valid=%t/%t", surfaceTicks, surfaceDuration, electronTicks, electronDuration, ratio, okSurface, okElectron)
	}
}

func TestCPUTickRateRejectsCombinedCounterOverflow(t *testing.T) {
	report := pairedRawReport("pair", 1, "surface", 40<<20, 1)
	report.Samples[0].UserCPUTicks = ^uint64(0)
	report.Samples[0].SystemCPUTicks = 1
	if _, _, ok := cpuTickRateInputs(report); ok {
		t.Fatal("combined CPU tick overflow produced a rate input")
	}
}

func TestPairedIdentityRejectsDifferentActionTrace(t *testing.T) {
	surface := pairedRawReport("pair", 1, "surface", 40<<20, 1)
	electron := pairedRawReport("pair", 1, "electron", 120<<20, 3)
	electron.Workload.ActionTraceSHA256 = strings.Repeat("f", 64)
	electron.ActionTrace.SHA256 = electron.Workload.ActionTraceSHA256
	if err := validatePairedIdentity(surface, electron); err == nil || !strings.Contains(err.Error(), "workload") {
		t.Fatalf("different action traces were accepted: %v", err)
	}
}

func TestPairedIdentityRejectsIncompleteIdleActionTraceExecution(t *testing.T) {
	surface := pairedRawReport("pair", 1, "surface", 40<<20, 1)
	electron := pairedRawReport("pair", 1, "electron", 120<<20, 3)
	electron.ActionTrace.CompletedSteps = electron.ActionTrace.StepCount - 1
	if err := validatePairedIdentity(surface, electron); err == nil || !strings.Contains(err.Error(), "trace") {
		t.Fatalf("incomplete idle trace execution was accepted: %v", err)
	}
}

func TestPairedIdentityRejectsDifferentSamplingProtocol(t *testing.T) {
	surface := pairedRawReport("pair", 1, "surface", 40<<20, 1)
	electron := pairedRawReport("pair", 1, "electron", 120<<20, 3)
	electron.SampleIntervalMicros *= 2
	if err := validatePairedIdentity(surface, electron); err == nil || !strings.Contains(err.Error(), "protocol") {
		t.Fatalf("different sampling protocol was accepted: %v", err)
	}
}

func TestPairedIdentityRejectsShortOrMisreportedIdleObservationWindow(t *testing.T) {
	surface := pairedRawReport("pair", 1, "surface", 40<<20, 1)
	electron := pairedRawReport("pair", 1, "electron", 120<<20, 3)
	surface.MaxDurationMicros = 1_000_000
	electron.MaxDurationMicros = 1_000_000
	if err := validatePairedIdentity(surface, electron); err == nil || !strings.Contains(err.Error(), "observation window") {
		t.Fatalf("one-second idle observation was accepted: %v", err)
	}
	surface = pairedRawReport("pair", 1, "surface", 40<<20, 1)
	electron = pairedRawReport("pair", 1, "electron", 120<<20, 3)
	surface.Samples[1].UnixNano = surface.Samples[0].UnixNano + int64(time.Second)
	electron.Samples[1].UnixNano = electron.Samples[0].UnixNano + int64(time.Second)
	if err := validatePairedIdentity(surface, electron); err == nil || !strings.Contains(err.Error(), "observation window") {
		t.Fatalf("misreported ten-second idle observation was accepted: %v", err)
	}
}

func TestStableBenchmarkProtocolRejectsWorkloadAndArgumentDrift(t *testing.T) {
	first := pairedRawReport("pair-1", 1, "surface", 40<<20, 1)
	second := pairedRawReport("pair-2", 2, "surface", 40<<20, 1)
	second.Workload.DatasetSHA256 = strings.Repeat("9", 64)
	if err := validateStableBenchmarkProtocol([]rawPerformanceReport{first, second}, "surface"); err == nil {
		t.Fatal("dataset drift across runs was accepted")
	}
	second.Workload.DatasetSHA256 = first.Workload.DatasetSHA256
	second.Args = []string{"--different-studio-mode"}
	if err := validateStableBenchmarkProtocol([]rawPerformanceReport{first, second}, "surface"); err == nil {
		t.Fatal("argument drift across runs was accepted")
	}
}

func writePairedFixture(t *testing.T, root string, mismatch bool) string {
	t.Helper()
	manifest := pairedManifest{Schema: pairedManifestSchemaV2}
	surfaceArtifact := writePairedArtifactFixture(t, root, "surface", 20)
	electronArtifact := writePairedArtifactFixture(t, root, "electron", 100)
	for index := 1; index <= requiredPairedRuns; index++ {
		pairID := fmt.Sprintf("studio-pair-%02d", index)
		surface := pairedRawReport(pairID, index, "surface", 40<<20, 1)
		electron := pairedRawReport(pairID, index, "electron", 120<<20, 3)
		bindPairedArtifact(&surface, surfaceArtifact)
		bindPairedArtifact(&electron, electronArtifact)
		if mismatch && index == 17 {
			electron.Workload.DatasetSHA256 = strings.Repeat("f", 64)
		}
		for variant, report := range map[string]rawPerformanceReport{"surface": surface, "electron": electron} {
			dir := filepath.Join(root, variant)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			rel := filepath.ToSlash(filepath.Join(variant, fmt.Sprintf("%02d.json", index)))
			raw, _ := json.MarshalIndent(report, "", "  ")
			raw = append(raw, '\n')
			if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), raw, 0o644); err != nil {
				t.Fatal(err)
			}
			reference := pairedReportRef{File: rel, SHA256: shaBytes(raw)}
			if variant == "surface" {
				manifest.Surface = append(manifest.Surface, reference)
			} else {
				manifest.Electron = append(manifest.Electron, reference)
			}
		}
	}
	raw, _ := json.MarshalIndent(manifest, "", "  ")
	path := filepath.Join(root, "pairs.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func rehashPairedFixtureReport(t *testing.T, manifestPath, relative string, raw []byte) {
	t.Helper()
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest pairedManifest
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, references := range [][]pairedReportRef{manifest.Surface, manifest.Electron} {
		for index := range references {
			if references[index].File == relative {
				references[index].SHA256 = shaBytes(raw)
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("paired fixture manifest lacks %s", relative)
	}
	updated, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, append(updated, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

type pairedArtifactFixture struct {
	executable  rawExecutableIdentity
	packageID   rawPackageIdentity
	manifest    surface2buildmanifest.Manifest
	manifestSHA string
}

func writePairedArtifactFixture(t *testing.T, root, variant string, size int) pairedArtifactFixture {
	t.Helper()
	packageRoot := filepath.Join(root, "packages", variant)
	if err := os.MkdirAll(packageRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	executablePath := filepath.Join(packageRoot, "app")
	if err := os.WriteFile(executablePath, bytes.Repeat([]byte{variant[0]}, size), 0o755); err != nil {
		t.Fatal(err)
	}
	hash, err := sha256File(executablePath)
	if err != nil {
		t.Fatal(err)
	}
	packageID, err := identifyRawPackage(packageRoot)
	if err != nil {
		t.Fatal(err)
	}
	manifest := testRawBuildManifest(hash, true)
	if variant == "electron" {
		manifest = testRawElectronBuildManifest(hash)
	}
	manifest.OutputArtifacts[0].Bytes = uint64(size)
	manifest.OutputSetSHA256, err = surface2buildmanifest.OutputSetSHA256(manifest.OutputArtifacts)
	if err != nil {
		t.Fatal(err)
	}
	manifestSHA, err := canonicalBuildManifestSHA(manifest)
	if err != nil {
		t.Fatal(err)
	}
	return pairedArtifactFixture{
		executable: rawExecutableIdentity{RequestedPath: executablePath, ResolvedPath: executablePath, SHA256: hash, RuntimePath: executablePath, RuntimeSHA256: hash},
		packageID:  packageID, manifest: manifest, manifestSHA: manifestSHA,
	}
}

func bindPairedArtifact(report *rawPerformanceReport, artifact pairedArtifactFixture) {
	report.Executable = artifact.executable
	report.Package = artifact.packageID
	report.BuildManifest = artifact.manifest
	report.BuildManifestSHA256 = artifact.manifestSHA
}

func TestReadRegularPerformanceFileRejectsParentSwapAfterValidation(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(root, "evidence")
	redirect := filepath.Join(root, "redirect")
	if err := os.Mkdir(parent, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(redirect, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(parent, "raw.json")
	if err := os.WriteFile(path, []byte("trusted\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(redirect, "raw.json"), []byte("redirected\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := readRegularPerformanceFileAfterParentOpen(path, func() error {
		if err := os.Rename(parent, parent+"-moved"); err != nil {
			return err
		}
		return os.Symlink(redirect, parent)
	})
	if err == nil || !strings.Contains(err.Error(), "changed during read") {
		t.Fatalf("swapped input parent was accepted: raw=%q err=%v", raw, err)
	}
}

func pairedRawReport(pairID string, runIndex int, variant string, peak uint64, cpuDelta uint64) rawPerformanceReport {
	hash := map[string]string{"surface": strings.Repeat("a", 64), "electron": strings.Repeat("b", 64)}[variant]
	trace := actionTrace{
		Schema:     actionTraceSchemaV1,
		WorkloadID: "studio-1280x800",
		Steps: []actionTraceStep{
			{Sequence: 1, Kind: "launch", Target: "studio"},
			{Sequence: 2, Kind: "wait-ready", Target: "studio"},
			{Sequence: 3, Kind: "wait-idle", Target: "studio", Value: "1000ms"},
		},
	}
	traceRaw, err := canonicalActionTraceBytes(trace)
	if err != nil {
		panic(err)
	}
	traceSHA := shaBytes(traceRaw)
	packageRoot := "/" + variant
	executablePath := packageRoot + "/app"
	manifest := testRawBuildManifest(hash, true)
	if variant == "electron" {
		manifest = testRawElectronBuildManifest(hash)
	}
	manifestSHA, err := canonicalBuildManifestSHA(manifest)
	if err != nil {
		panic(err)
	}
	sampler, err := currentRawSamplerIdentity()
	if err != nil {
		panic(err)
	}
	return rawPerformanceReport{
		Schema:     rawPerformanceSchemaV2,
		Sampler:    sampler,
		Executable: rawExecutableIdentity{RequestedPath: executablePath, ResolvedPath: executablePath, SHA256: hash, RuntimePath: executablePath, RuntimeSHA256: hash},
		Package: rawPackageIdentity{RequestedPath: packageRoot, ResolvedPath: packageRoot, Kind: "directory", SHA256: map[string]string{
			"surface": strings.Repeat("e", 64), "electron": strings.Repeat("f", 64),
		}[variant], Bytes: map[string]uint64{"surface": 20 << 20, "electron": 100 << 20}[variant], FileCount: 10},
		BuildManifest: manifest, BuildManifestSHA256: manifestSHA,
		Args: []string{"--studio"}, PID: 100 + runIndex, ProcessGroupID: 100 + runIndex, StartedUnixNano: 100, FinishedUnixNano: 10000002000, SampleIntervalMicros: 10000, MaxDurationMicros: 10_000_000,
		Samples:      []rawPerformancePoint{{UnixNano: 1100, ProcessCount: 1, RSSBytes: peak / 2, PSSBytes: peak / 3, UserCPUTicks: 2}, {UnixNano: 10000001100, ProcessCount: 1, RSSBytes: peak * 3 / 4, PSSBytes: peak / 2, UserCPUTicks: 2 + cpuDelta}},
		PeakRSSBytes: peak, Wait4PeakRSSBytes: peak, PeakRSSMethod: rawPeakRSSMethodCombined, ExitStatus: -1, Termination: rawTerminationSamplerSIGTERM, WarmupDurationMicros: 1_000_000,
		Environment:       rawPerformanceEnvironment{GOOS: "linux", GOARCH: "amd64", KernelRelease: "pinned", CPUInfoSHA256: strings.Repeat("b", 64), PageSize: 4096, ClockTicksPerSecond: 100, ClockTicksMethod: rawClockTicksMethodLinuxAuxv},
		Workload:          rawPerformanceWorkload{PairID: pairID, RunIndex: runIndex, WorkloadID: "studio-1280x800", Phase: "idle", Variant: variant, DatasetSHA256: strings.Repeat("c", 64), FontSHA256: strings.Repeat("d", 64), ActionTraceSHA256: traceSHA, Width: 1280, Height: 800, ReleaseMode: true},
		ActionTrace:       rawActionTraceExecution{SHA256: traceSHA, StepCount: len(trace.Steps), Steps: trace.Steps, CompletedSteps: len(trace.Steps), Driver: "runner-process+target-ready-v1", TargetCompletedSteps: 2, TargetDriver: variant + "-studio-v1"},
		PromotionEligible: false, Nonclaims: []string{"raw only"},
	}
}
