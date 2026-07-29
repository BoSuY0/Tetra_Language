package surface2performance

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
)

const (
	pairedManifestSchemaV2 = "tetra.surface2.performance.pairs.v2"
	pairedReportSchemaV1   = "tetra.surface2.performance.comparison.v1"
	requiredPairedRuns     = 30
)

type pairedManifest struct {
	Schema   string            `json:"schema"`
	Surface  []pairedReportRef `json:"surface_reports"`
	Electron []pairedReportRef `json:"electron_reports"`
}

type pairedReportRef struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
}

type pairedResult struct {
	PairID                  string  `json:"pair_id"`
	RunIndex                int     `json:"run_index"`
	SurfaceRSS              uint64  `json:"surface_median_rss_bytes"`
	ElectronRSS             uint64  `json:"electron_median_rss_bytes"`
	RSSRatio                float64 `json:"rss_ratio"`
	SurfacePeakRSS          uint64  `json:"surface_peak_rss_bytes"`
	ElectronPeakRSS         uint64  `json:"electron_peak_rss_bytes"`
	PeakRSSRatio            float64 `json:"peak_rss_ratio"`
	SurfaceCPU              uint64  `json:"surface_cpu_ticks"`
	ElectronCPU             uint64  `json:"electron_cpu_ticks"`
	CPURatio                float64 `json:"cpu_rate_ratio"`
	SurfaceCPUCoreFraction  float64 `json:"surface_cpu_core_fraction"`
	ElectronCPUCoreFraction float64 `json:"electron_cpu_core_fraction"`
}

type pairedComparisonReport struct {
	Schema                       string         `json:"schema"`
	ManifestSHA256               string         `json:"manifest_sha256"`
	PairCount                    int            `json:"pair_count"`
	Pairs                        []pairedResult `json:"pairs"`
	MedianRSSRatio               float64        `json:"median_rss_ratio"`
	MedianPeakRSSRatio           float64        `json:"median_peak_rss_ratio"`
	MedianSurfaceRSSBytes        uint64         `json:"median_surface_rss_bytes"`
	MedianSurfacePeakRSSBytes    uint64         `json:"median_surface_peak_rss_bytes"`
	MedianCPURatio               float64        `json:"median_cpu_ratio"`
	MedianSurfaceCPUCoreFraction float64        `json:"median_surface_cpu_core_fraction"`
	RSSBudgetPass                bool           `json:"rss_budget_pass"`
	PeakRSSBudgetPass            bool           `json:"peak_rss_budget_pass"`
	SteadyRSSAbsoluteBudgetPass  bool           `json:"steady_rss_absolute_budget_pass"`
	PeakRSSAbsoluteBudgetPass    bool           `json:"peak_rss_absolute_budget_pass"`
	IdleCPUBudgetPass            bool           `json:"idle_cpu_budget_pass"`
	AbsoluteIdleCPUBudgetPass    bool           `json:"absolute_idle_cpu_budget_pass"`
	SurfacePackageBytes          uint64         `json:"surface_package_bytes"`
	ElectronPackageBytes         uint64         `json:"electron_package_bytes"`
	PackageRatio                 float64        `json:"package_ratio"`
	PackageBudgetPass            bool           `json:"package_budget_pass"`
	PromotionEligible            bool           `json:"promotion_eligible"`
	Nonclaims                    []string       `json:"nonclaims"`
}

func runFreezePairedManifest(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface-perf-smoke freeze-pairs", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", "", "root containing the two raw report directories")
	surfaceDir := flags.String("surface-dir", "", "bounded Surface report directory relative to root")
	electronDir := flags.String("electron-dir", "", "bounded Electron report directory relative to root")
	out := flags.String("out", "", "new immutable pairs.v2 manifest in root")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*root) == "" || strings.TrimSpace(*surfaceDir) == "" || strings.TrimSpace(*electronDir) == "" || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(stderr, "usage: surface-perf-smoke freeze-pairs --root DIR --surface-dir REL --electron-dir REL --out DIR/pairs.json")
		return 2
	}
	manifest, err := freezePairedManifest(*root, *surfaceDir, *electronDir, *out)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := writeRawPerformanceAtomic(*out, append(raw, '\n')); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "froze %d+%d hash-bound raw reports in %s\n", len(manifest.Surface), len(manifest.Electron), *out)
	return 0
}

func freezePairedManifest(root, surfaceDir, electronDir, out string) (pairedManifest, error) {
	rootInfo, err := os.Lstat(root)
	if err != nil || !rootInfo.IsDir() || rootInfo.Mode()&os.ModeSymlink != 0 {
		return pairedManifest{}, errors.New("paired root is not a regular directory")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return pairedManifest{}, err
	}
	outAbs, err := filepath.Abs(out)
	if err != nil || filepath.Dir(outAbs) != rootAbs {
		return pairedManifest{}, errors.New("pairs.v2 output must be a new direct child of root")
	}
	if _, err := os.Lstat(outAbs); err == nil || !os.IsNotExist(err) {
		return pairedManifest{}, errors.New("pairs.v2 output already exists")
	}
	if !safePairedDirectory(surfaceDir) || !safePairedDirectory(electronDir) || surfaceDir == electronDir {
		return pairedManifest{}, errors.New("paired report directories are invalid")
	}
	surfaceRefs, err := freezeVariantReferences(rootAbs, surfaceDir)
	if err != nil {
		return pairedManifest{}, err
	}
	electronRefs, err := freezeVariantReferences(rootAbs, electronDir)
	if err != nil {
		return pairedManifest{}, err
	}
	manifest := pairedManifest{Schema: pairedManifestSchemaV2, Surface: surfaceRefs, Electron: electronRefs}
	surface, err := loadVariantReports(rootAbs, manifest.Surface, "surface")
	if err != nil {
		return pairedManifest{}, err
	}
	electron, err := loadVariantReports(rootAbs, manifest.Electron, "electron")
	if err != nil {
		return pairedManifest{}, err
	}
	if err := validateFrozenVariant(surface, "surface"); err != nil {
		return pairedManifest{}, err
	}
	if err := validateFrozenVariant(electron, "electron"); err != nil {
		return pairedManifest{}, err
	}
	if surface[0].Sampler != electron[0].Sampler {
		return pairedManifest{}, errors.New("paired variants were collected by different sampler binaries")
	}
	if err := reverifyLiveSamplerIdentity(surface[0].Sampler); err != nil {
		return pairedManifest{}, err
	}
	if surface[0].BuildManifest.VCS.Commit != electron[0].BuildManifest.VCS.Commit {
		return pairedManifest{}, errors.New("paired variants do not share one clean source commit")
	}
	if surface[0].Executable.SHA256 == electron[0].Executable.SHA256 {
		return pairedManifest{}, errors.New("paired Surface and Electron variants require distinct executable identities")
	}
	electronByPair := make(map[string]rawPerformanceReport, len(electron))
	for _, report := range electron {
		electronByPair[report.Workload.PairID] = report
	}
	for _, report := range surface {
		peer, ok := electronByPair[report.Workload.PairID]
		if !ok {
			return pairedManifest{}, fmt.Errorf("pair %s has no Electron report", report.Workload.PairID)
		}
		if err := validatePairedIdentity(report, peer); err != nil {
			return pairedManifest{}, err
		}
	}
	return manifest, nil
}

func safePairedDirectory(value string) bool {
	clean := filepath.Clean(value)
	return value != "" && !filepath.IsAbs(value) && clean == value && clean != "." && clean != ".." && !strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

func freezeVariantReferences(root, relativeDir string) ([]pairedReportRef, error) {
	directory := filepath.Join(root, relativeDir)
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("paired report input is not a regular directory")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != requiredPairedRuns {
		return nil, fmt.Errorf("paired report directory requires exactly %d files", requiredPairedRuns)
	}
	references := make([]pairedReportRef, 0, requiredPairedRuns)
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || filepath.Ext(entry.Name()) != ".json" {
			return nil, errors.New("paired report directory contains unsupported entry")
		}
		relative := filepath.ToSlash(filepath.Join(relativeDir, entry.Name()))
		raw, err := readRegularPerformanceFile(filepath.Join(directory, entry.Name()))
		if err != nil {
			return nil, err
		}
		references = append(references, pairedReportRef{File: relative, SHA256: shaBytes(raw)})
	}
	return references, nil
}

func validateFrozenVariant(reports []rawPerformanceReport, variant string) error {
	if err := validateStableSamplerIdentity(reports, variant); err != nil {
		return err
	}
	if err := validateStableBenchmarkProtocol(reports, variant); err != nil {
		return err
	}
	if err := validateStablePackageIdentity(reports, variant); err != nil {
		return err
	}
	if err := validateCleanBuildIdentity(reports, variant); err != nil {
		return err
	}
	if err := validateStableExecutableIdentity(reports, variant); err != nil {
		return err
	}
	return reverifyLiveArtifactIdentity(reports[0], variant)
}

func runPairedComparison(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface-perf-smoke compare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	manifestPath := flags.String("manifest", "", "hash-bound pairs.v2 manifest containing 30+30 raw report references")
	out := flags.String("out", "", "atomic paired comparison JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*manifestPath) == "" || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(stderr, "usage: surface-perf-smoke compare --manifest FILE --out FILE")
		return 2
	}
	report, err := comparePairedManifest(*manifestPath)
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
	fmt.Fprintf(stdout, "compared %d paired Surface/Electron raw runs\n", report.PairCount)
	return 0
}

func comparePairedManifest(path string) (pairedComparisonReport, error) {
	raw, err := readRegularPerformanceFile(path)
	if err != nil {
		return pairedComparisonReport{}, err
	}
	var manifest pairedManifest
	if err := decodePerformanceStrict(raw, &manifest); err != nil {
		return pairedComparisonReport{}, err
	}
	canonical, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return pairedComparisonReport{}, err
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(raw, canonical) {
		return pairedComparisonReport{}, errors.New("pairs.v2 manifest is not canonical JSON")
	}
	if manifest.Schema != pairedManifestSchemaV2 || len(manifest.Surface) != requiredPairedRuns || len(manifest.Electron) != requiredPairedRuns {
		return pairedComparisonReport{}, fmt.Errorf("paired manifest requires exactly %d Surface and Electron reports", requiredPairedRuns)
	}
	root := filepath.Dir(path)
	surface, err := loadVariantReports(root, manifest.Surface, "surface")
	if err != nil {
		return pairedComparisonReport{}, err
	}
	electron, err := loadVariantReports(root, manifest.Electron, "electron")
	if err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStablePackageIdentity(surface, "surface"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStablePackageIdentity(electron, "electron"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateCleanBuildIdentity(surface, "surface"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateCleanBuildIdentity(electron, "electron"); err != nil {
		return pairedComparisonReport{}, err
	}
	if surface[0].BuildManifest.VCS.Commit != electron[0].BuildManifest.VCS.Commit {
		return pairedComparisonReport{}, errors.New("paired variants do not share one clean source commit")
	}
	if err := validateStableExecutableIdentity(surface, "surface"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStableExecutableIdentity(electron, "electron"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStableSamplerIdentity(surface, "surface"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStableSamplerIdentity(electron, "electron"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStableBenchmarkProtocol(surface, "surface"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := validateStableBenchmarkProtocol(electron, "electron"); err != nil {
		return pairedComparisonReport{}, err
	}
	if surface[0].Sampler != electron[0].Sampler {
		return pairedComparisonReport{}, errors.New("paired variants were collected by different sampler binaries")
	}
	if err := reverifyLiveSamplerIdentity(surface[0].Sampler); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := reverifyLiveArtifactIdentity(surface[0], "surface"); err != nil {
		return pairedComparisonReport{}, err
	}
	if err := reverifyLiveArtifactIdentity(electron[0], "electron"); err != nil {
		return pairedComparisonReport{}, err
	}
	if surface[0].Executable.SHA256 == electron[0].Executable.SHA256 {
		return pairedComparisonReport{}, errors.New("paired Surface and Electron variants require distinct executable identities")
	}
	electronByPair := make(map[string]rawPerformanceReport, len(electron))
	for _, report := range electron {
		electronByPair[report.Workload.PairID] = report
	}
	pairs := make([]pairedResult, 0, requiredPairedRuns)
	rssRatios := make([]float64, 0, requiredPairedRuns)
	peakRSSRatios := make([]float64, 0, requiredPairedRuns)
	cpuRatios := make([]float64, 0, requiredPairedRuns)
	surfaceCPUFractions := make([]float64, 0, requiredPairedRuns)
	surfaceRSSValues := make([]uint64, 0, requiredPairedRuns)
	surfacePeakRSSValues := make([]uint64, 0, requiredPairedRuns)
	for _, left := range surface {
		right, ok := electronByPair[left.Workload.PairID]
		if !ok {
			return pairedComparisonReport{}, fmt.Errorf("pair %s has no Electron report", left.Workload.PairID)
		}
		if err := validatePairedIdentity(left, right); err != nil {
			return pairedComparisonReport{}, err
		}
		leftCPU, leftDuration, okLeft := cpuTickRateInputs(left)
		rightCPU, rightDuration, okRight := cpuTickRateInputs(right)
		leftRSS, rightRSS := medianRSS(left), medianRSS(right)
		if !okLeft || !okRight || right.PeakRSSBytes == 0 || rightRSS == 0 || rightCPU == 0 {
			return pairedComparisonReport{}, fmt.Errorf("pair %s lacks comparable raw RSS/CPU samples", left.Workload.PairID)
		}
		rssRatio := float64(leftRSS) / float64(rightRSS)
		peakRSSRatio := float64(left.PeakRSSBytes) / float64(right.PeakRSSBytes)
		cpuRatio := (float64(leftCPU) / float64(leftDuration)) / (float64(rightCPU) / float64(rightDuration))
		leftCPUFraction, okLeftFraction := cpuCoreFraction(left)
		rightCPUFraction, okRightFraction := cpuCoreFraction(right)
		if !okLeftFraction || !okRightFraction {
			return pairedComparisonReport{}, fmt.Errorf("pair %s lacks absolute CPU-rate identity", left.Workload.PairID)
		}
		if math.IsNaN(rssRatio) || math.IsInf(rssRatio, 0) || math.IsNaN(cpuRatio) || math.IsInf(cpuRatio, 0) {
			return pairedComparisonReport{}, errors.New("paired ratio is non-finite")
		}
		pairs = append(pairs, pairedResult{PairID: left.Workload.PairID, RunIndex: left.Workload.RunIndex,
			SurfaceRSS: leftRSS, ElectronRSS: rightRSS, RSSRatio: rssRatio,
			SurfacePeakRSS: left.PeakRSSBytes, ElectronPeakRSS: right.PeakRSSBytes, PeakRSSRatio: peakRSSRatio,
			SurfaceCPU: leftCPU, ElectronCPU: rightCPU, CPURatio: cpuRatio,
			SurfaceCPUCoreFraction: leftCPUFraction, ElectronCPUCoreFraction: rightCPUFraction})
		rssRatios = append(rssRatios, rssRatio)
		peakRSSRatios = append(peakRSSRatios, peakRSSRatio)
		cpuRatios = append(cpuRatios, cpuRatio)
		surfaceCPUFractions = append(surfaceCPUFractions, leftCPUFraction)
		surfaceRSSValues = append(surfaceRSSValues, leftRSS)
		surfacePeakRSSValues = append(surfacePeakRSSValues, left.PeakRSSBytes)
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].RunIndex < pairs[j].RunIndex })
	medianRSS, medianPeakRSS, medianCPU := median(rssRatios), median(peakRSSRatios), median(cpuRatios)
	medianSurfaceCPUFraction := median(surfaceCPUFractions)
	medianSurfaceRSS, medianSurfacePeakRSS := medianUint64(surfaceRSSValues), medianUint64(surfacePeakRSSValues)
	packageRatio := float64(surface[0].Package.Bytes) / float64(electron[0].Package.Bytes)
	result := pairedComparisonReport{Schema: pairedReportSchemaV1, ManifestSHA256: shaBytes(raw), PairCount: len(pairs), Pairs: pairs,
		MedianRSSRatio: medianRSS, MedianPeakRSSRatio: medianPeakRSS, MedianCPURatio: medianCPU,
		MedianSurfaceRSSBytes: medianSurfaceRSS, MedianSurfacePeakRSSBytes: medianSurfacePeakRSS,
		MedianSurfaceCPUCoreFraction: medianSurfaceCPUFraction,
		RSSBudgetPass:                medianRSS <= 0.40, PeakRSSBudgetPass: medianPeakRSS <= 0.40, IdleCPUBudgetPass: medianCPU <= 0.50,
		SteadyRSSAbsoluteBudgetPass: medianSurfaceRSS <= 40<<20, PeakRSSAbsoluteBudgetPass: medianSurfacePeakRSS <= 64<<20,
		AbsoluteIdleCPUBudgetPass: medianSurfaceCPUFraction <= 0.003,
		SurfacePackageBytes:       surface[0].Package.Bytes, ElectronPackageBytes: electron[0].Package.Bytes,
		PackageRatio: packageRatio, PackageBudgetPass: packageRatio <= 0.25,
		PromotionEligible: false, Nonclaims: []string{"startup and input-to-present latency are not present", "presentation timestamps and 30-minute soak are not present"}}
	failed := make([]string, 0, 7)
	if !result.RSSBudgetPass {
		failed = append(failed, "relative steady RSS")
	}
	if !result.PeakRSSBudgetPass {
		failed = append(failed, "relative peak RSS")
	}
	if !result.SteadyRSSAbsoluteBudgetPass {
		failed = append(failed, "absolute steady RSS")
	}
	if !result.PeakRSSAbsoluteBudgetPass {
		failed = append(failed, "absolute peak RSS")
	}
	if !result.IdleCPUBudgetPass {
		failed = append(failed, "relative idle CPU")
	}
	if !result.AbsoluteIdleCPUBudgetPass {
		failed = append(failed, "absolute idle CPU")
	}
	if !result.PackageBudgetPass {
		failed = append(failed, "package size")
	}
	if len(failed) > 0 {
		return pairedComparisonReport{}, fmt.Errorf("paired performance budget failure: %s", strings.Join(failed, ", "))
	}
	return result, nil
}

func validateCleanBuildIdentity(reports []rawPerformanceReport, variant string) error {
	if len(reports) == 0 {
		return fmt.Errorf("%s clean build identity is missing", variant)
	}
	want := reports[0].BuildManifest.VCS
	if want.Kind != "git" || want.Dirty || want.Commit == "" {
		return fmt.Errorf("%s reports require one clean Git build identity", variant)
	}
	for _, report := range reports[1:] {
		if report.BuildManifest.VCS != want {
			return fmt.Errorf("%s clean Git build identity changed across paired runs", variant)
		}
	}
	return nil
}

func validateStablePackageIdentity(reports []rawPerformanceReport, variant string) error {
	if len(reports) == 0 {
		return fmt.Errorf("%s package identity is missing", variant)
	}
	want := reports[0].Package
	for _, report := range reports[1:] {
		if report.Package != want {
			return fmt.Errorf("%s package identity changed across paired runs", variant)
		}
	}
	return nil
}

func validateStableExecutableIdentity(reports []rawPerformanceReport, variant string) error {
	if len(reports) == 0 {
		return fmt.Errorf("%s executable identity is missing", variant)
	}
	wantExecutable, wantManifestSHA := reports[0].Executable, reports[0].BuildManifestSHA256
	for _, report := range reports[1:] {
		if report.Executable != wantExecutable || report.BuildManifestSHA256 != wantManifestSHA {
			return fmt.Errorf("%s executable or build-manifest identity changed across paired runs", variant)
		}
	}
	return nil
}

func validateStableSamplerIdentity(reports []rawPerformanceReport, variant string) error {
	if len(reports) == 0 {
		return fmt.Errorf("%s sampler identity is missing", variant)
	}
	want := reports[0].Sampler
	for _, report := range reports[1:] {
		if report.Sampler != want {
			return fmt.Errorf("%s sampler identity changed across paired runs", variant)
		}
	}
	return nil
}

func validateStableBenchmarkProtocol(reports []rawPerformanceReport, variant string) error {
	if len(reports) == 0 {
		return fmt.Errorf("%s benchmark protocol is missing", variant)
	}
	want := reports[0]
	for _, report := range reports[1:] {
		if !sameVariantBenchmarkProtocol(want, report) {
			return fmt.Errorf("%s benchmark protocol identity mismatch across paired runs", variant)
		}
	}
	return nil
}

func sameVariantBenchmarkProtocol(left, right rawPerformanceReport) bool {
	a, b := left.Workload, right.Workload
	if a.WorkloadID != b.WorkloadID || a.Phase != b.Phase || a.Variant != b.Variant || a.DatasetSHA256 != b.DatasetSHA256 ||
		a.FontSHA256 != b.FontSHA256 || a.ActionTraceSHA256 != b.ActionTraceSHA256 || a.Width != b.Width || a.Height != b.Height ||
		a.ReleaseMode != b.ReleaseMode || left.Environment != right.Environment || left.SampleIntervalMicros != right.SampleIntervalMicros ||
		left.WarmupDurationMicros != right.WarmupDurationMicros || left.MaxDurationMicros != right.MaxDurationMicros ||
		left.PeakRSSMethod != right.PeakRSSMethod || left.Termination != right.Termination || !sameActionTraceProtocol(left.ActionTrace, right.ActionTrace) || len(left.Args) != len(right.Args) {
		return false
	}
	for index := range left.Args {
		if left.Args[index] != right.Args[index] {
			return false
		}
	}
	return true
}

func sameActionTraceProtocol(left, right rawActionTraceExecution) bool {
	if left.SHA256 != right.SHA256 || left.StepCount != right.StepCount || left.CompletedSteps != right.CompletedSteps ||
		left.Driver != right.Driver || left.TargetCompletedSteps != right.TargetCompletedSteps || left.TargetDriver != right.TargetDriver ||
		len(left.Steps) != len(right.Steps) || len(left.TargetReceipts) != len(right.TargetReceipts) {
		return false
	}
	for index := range left.Steps {
		if left.Steps[index] != right.Steps[index] {
			return false
		}
	}
	for index := range left.TargetReceipts {
		a, b := left.TargetReceipts[index], right.TargetReceipts[index]
		if a.Sequence != b.Sequence || a.Kind != b.Kind || a.Target != b.Target || a.ValueSHA256 != b.ValueSHA256 || a.Completion != b.Completion {
			return false
		}
	}
	return true
}

func reverifyLiveSamplerIdentity(sampler rawSamplerIdentity) error {
	info, err := os.Lstat(sampler.ResolvedPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Mode()&0o111 == 0 {
		return errors.New("reverify sampler is not an executable regular file")
	}
	hash, err := sha256File(sampler.ResolvedPath)
	if err != nil || hash != sampler.SHA256 {
		return errors.New("reverify sampler SHA-256 mismatch")
	}
	return nil
}

func reverifyLiveArtifactIdentity(report rawPerformanceReport, variant string) error {
	packageIdentity, err := identifyRawPackage(report.Package.ResolvedPath)
	if err != nil {
		return fmt.Errorf("%s reverify release package: %w", variant, err)
	}
	if packageIdentity.ResolvedPath != report.Package.ResolvedPath || packageIdentity.Kind != report.Package.Kind ||
		packageIdentity.SHA256 != report.Package.SHA256 || packageIdentity.Bytes != report.Package.Bytes ||
		packageIdentity.FileCount != report.Package.FileCount {
		return fmt.Errorf("%s reverify release package identity mismatch", variant)
	}
	info, err := os.Stat(report.Executable.ResolvedPath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return fmt.Errorf("%s reverify executable is not an executable regular file", variant)
	}
	executableSHA, err := sha256File(report.Executable.ResolvedPath)
	if err != nil || executableSHA != report.Executable.SHA256 {
		return fmt.Errorf("%s reverify executable SHA-256 mismatch", variant)
	}
	if !executableBelongsToPackage(report.Executable, report.Package) {
		return fmt.Errorf("%s reverify executable is outside release package", variant)
	}
	return nil
}

func loadVariantReports(root string, references []pairedReportRef, variant string) ([]rawPerformanceReport, error) {
	seenPath, seenPair, seenIndex := map[string]bool{}, map[string]bool{}, map[int]bool{}
	out := make([]rawPerformanceReport, 0, len(references))
	for _, reference := range references {
		rel := reference.File
		clean := filepath.Clean(rel)
		if rel == "" || !validRawSHA256(reference.SHA256) || filepath.IsAbs(rel) || clean != rel || clean == "." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || seenPath[clean] {
			return nil, errors.New("paired report path is duplicate or escapes manifest root")
		}
		seenPath[clean] = true
		full := filepath.Join(root, clean)
		rootAbs, _ := filepath.Abs(root)
		fullAbs, _ := filepath.Abs(full)
		relative, err := filepath.Rel(rootAbs, fullAbs)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return nil, errors.New("paired report path escapes manifest root")
		}
		raw, err := readRegularPerformanceFile(full)
		if err != nil {
			return nil, err
		}
		if shaBytes(raw) != reference.SHA256 {
			return nil, fmt.Errorf("%s report SHA-256 mismatch for %s", variant, rel)
		}
		report, err := decodeCanonicalRawPerformanceReport(raw)
		if err != nil {
			return nil, err
		}
		if report.Workload.Variant != variant || seenPair[report.Workload.PairID] || seenIndex[report.Workload.RunIndex] {
			return nil, fmt.Errorf("%s reports contain duplicate or wrong pair identity", variant)
		}
		seenPair[report.Workload.PairID], seenIndex[report.Workload.RunIndex] = true, true
		out = append(out, report)
	}
	return out, nil
}

func validatePairedIdentity(left, right rawPerformanceReport) error {
	a, b := left.Workload, right.Workload
	if left.ActionTrace.SHA256 != a.ActionTraceSHA256 || right.ActionTrace.SHA256 != b.ActionTraceSHA256 ||
		left.ActionTrace.StepCount <= 0 || right.ActionTrace.StepCount != left.ActionTrace.StepCount ||
		left.ActionTrace.CompletedSteps != left.ActionTrace.StepCount || right.ActionTrace.CompletedSteps != right.ActionTrace.StepCount {
		return fmt.Errorf("pair %s action trace execution is incomplete", a.PairID)
	}
	if left.SampleIntervalMicros != right.SampleIntervalMicros || left.WarmupDurationMicros != right.WarmupDurationMicros || left.MaxDurationMicros != right.MaxDurationMicros || left.PeakRSSMethod != right.PeakRSSMethod {
		return fmt.Errorf("pair %s sampling protocol mismatch", a.PairID)
	}
	if a.PairID != b.PairID || a.RunIndex != b.RunIndex || a.WorkloadID != b.WorkloadID || a.Phase != b.Phase || a.Phase != "idle" || a.DatasetSHA256 != b.DatasetSHA256 || a.FontSHA256 != b.FontSHA256 || a.ActionTraceSHA256 != b.ActionTraceSHA256 || a.Width != b.Width || a.Height != b.Height || !a.ReleaseMode || !b.ReleaseMode || left.Environment != right.Environment {
		return fmt.Errorf("pair %s workload or environment identity mismatch", a.PairID)
	}
	if !validIdleObservationWindow(left) || !validIdleObservationWindow(right) {
		return fmt.Errorf("pair %s idle observation window is invalid", a.PairID)
	}
	return nil
}

func validIdleObservationWindow(report rawPerformanceReport) bool {
	const minimumIdleObservationMicros = uint64(10 * time.Second / time.Microsecond)
	if report.MaxDurationMicros < minimumIdleObservationMicros || report.MaxDurationMicros > uint64(time.Hour/time.Microsecond) || len(report.Samples) < 2 {
		return false
	}
	duration := report.Samples[len(report.Samples)-1].UnixNano - report.Samples[0].UnixNano
	want := int64(report.MaxDurationMicros * uint64(time.Microsecond/time.Nanosecond))
	tolerance := want / 20
	return duration >= want-tolerance && duration <= want+tolerance
}

func cpuTickRateInputs(report rawPerformanceReport) (uint64, int64, bool) {
	if len(report.Samples) < 2 {
		return 0, 0, false
	}
	first, last := report.Samples[0], report.Samples[len(report.Samples)-1]
	if first.UserCPUTicks > ^uint64(0)-first.SystemCPUTicks || last.UserCPUTicks > ^uint64(0)-last.SystemCPUTicks {
		return 0, 0, false
	}
	start, end := first.UserCPUTicks+first.SystemCPUTicks, last.UserCPUTicks+last.SystemCPUTicks
	duration := last.UnixNano - first.UnixNano
	return end - start, duration, end >= start && duration > 0
}

func cpuCoreFraction(report rawPerformanceReport) (float64, bool) {
	ticks, duration, ok := cpuTickRateInputs(report)
	if !ok || report.Environment.ClockTicksPerSecond == 0 {
		return 0, false
	}
	return float64(ticks) * 1000000000 / (float64(report.Environment.ClockTicksPerSecond) * float64(duration)), true
}

func cpuTickRate(report rawPerformanceReport) (float64, bool) {
	ticks, duration, ok := cpuTickRateInputs(report)
	if !ok {
		return 0, false
	}
	return float64(ticks) / float64(duration), true
}

func medianRSS(report rawPerformanceReport) uint64 {
	values := make([]uint64, len(report.Samples))
	for index, sample := range report.Samples {
		values[index] = sample.RSSBytes
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	middle := len(values) / 2
	if len(values)%2 == 1 {
		return values[middle]
	}
	return values[middle-1]/2 + values[middle]/2 + (values[middle-1]%2+values[middle]%2)/2
}

func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	middle := len(sorted) / 2
	return (sorted[middle-1] + sorted[middle]) / 2
}
func shaBytes(raw []byte) string    { return fmt.Sprintf("%x", sha256Sum(raw)) }
func sha256Sum(raw []byte) [32]byte { return sha256.Sum256(raw) }
func readRegularPerformanceFile(path string) ([]byte, error) {
	return readRegularPerformanceFileAfterParentOpen(path, nil)
}
func readRegularPerformanceFileAfterParentOpen(path string, afterParentOpen func() error) ([]byte, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	if filepath.Clean(resolved) != filepath.Clean(abs) {
		return nil, fmt.Errorf("performance input %s contains a symlink", path)
	}
	leafInfo, err := os.Lstat(abs)
	if err != nil || !leafInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("performance input %s is not a bounded regular file", path)
	}
	parent := filepath.Dir(abs)
	parentInfo, err := os.Lstat(parent)
	if err != nil || parentInfo.Mode()&os.ModeSymlink != 0 || !parentInfo.IsDir() {
		return nil, fmt.Errorf("performance input %s contains a symlink", path)
	}
	directory, err := os.Open(parent)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	directoryInfo, err := directory.Stat()
	if err != nil || !directoryInfo.IsDir() || !os.SameFile(parentInfo, directoryInfo) {
		return nil, fmt.Errorf("performance input %s changed during read", path)
	}
	if afterParentOpen != nil {
		if err := afterParentOpen(); err != nil {
			return nil, err
		}
	}
	parentStable := func() bool {
		current, statErr := os.Lstat(parent)
		return statErr == nil && current.Mode()&os.ModeSymlink == 0 && current.IsDir() && os.SameFile(directoryInfo, current)
	}
	if !parentStable() {
		return nil, fmt.Errorf("performance input %s changed during read", path)
	}
	fdPath := filepath.Join(fmt.Sprintf("/proc/self/fd/%d", directory.Fd()), filepath.Base(abs))
	file, err := os.OpenFile(fdPath, os.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(leafInfo, info) || info.Size() < 1 || info.Size() > 64<<20 {
		return nil, fmt.Errorf("performance input %s is not a bounded regular file", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, (64<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(raw) < 1 || len(raw) > 64<<20 {
		return nil, fmt.Errorf("performance input %s is not a bounded regular file", path)
	}
	currentLeaf, statErr := os.Lstat(abs)
	if !parentStable() || statErr != nil || currentLeaf.Mode()&os.ModeSymlink != 0 || !os.SameFile(info, currentLeaf) {
		return nil, fmt.Errorf("performance input %s changed during read", path)
	}
	return raw, nil
}
func decodePerformanceStrict(raw []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("performance JSON has trailing values")
	}
	return nil
}

func decodeCanonicalRawPerformanceReport(raw []byte) (rawPerformanceReport, error) {
	var report rawPerformanceReport
	if err := decodePerformanceStrict(raw, &report); err != nil {
		return rawPerformanceReport{}, err
	}
	canonical, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return rawPerformanceReport{}, err
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(raw, canonical) {
		return rawPerformanceReport{}, errors.New("raw.v2 report is not canonical JSON")
	}
	if err := validateRawPerformanceReport(report); err != nil {
		return rawPerformanceReport{}, err
	}
	return report, nil
}
