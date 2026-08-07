package surface2performance

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const soakReportSchemaV1 = "tetra.surface2.performance.soak.v1"

type soakReport struct {
	Schema              string   `json:"schema"`
	RawReportSHA256     string   `json:"raw_report_sha256"`
	PairID              string   `json:"pair_id"`
	ObservedMinutes     float64  `json:"observed_minutes"`
	SampleCount         int      `json:"sample_count"`
	PostWarmMedianRSS   uint64   `json:"post_warm_median_rss_bytes"`
	FinalMedianRSS      uint64   `json:"final_median_rss_bytes"`
	PostWarmGrowthBytes uint64   `json:"post_warm_growth_bytes"`
	GrowthBudgetBytes   uint64   `json:"growth_budget_bytes"`
	GrowthBudgetPass    bool     `json:"growth_budget_pass"`
	PromotionEligible   bool     `json:"promotion_eligible"`
	Nonclaims           []string `json:"nonclaims"`
}

func runSoakValidation(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("surface-perf-smoke soak", flag.ContinueOnError)
	flags.SetOutput(stderr)
	reportPath := flags.String("report", "", "raw phase=soak performance report")
	out := flags.String("out", "", "atomic soak validation JSON")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || strings.TrimSpace(*reportPath) == "" || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(stderr, "usage: surface-perf-smoke soak --report RAW.json --out REPORT.json")
		return 2
	}
	report, err := validateSoakFile(*reportPath)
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
	fmt.Fprintf(stdout, "validated %.1f minutes of raw Surface soak samples\n", report.ObservedMinutes)
	return 0
}

func validateSoakFile(path string) (soakReport, error) {
	raw, err := readRegularPerformanceFile(path)
	if err != nil {
		return soakReport{}, err
	}
	source, err := decodeCanonicalRawPerformanceReport(raw)
	if err != nil {
		return soakReport{}, err
	}
	if source.Workload.Phase != "soak" || source.Workload.Variant != "surface" {
		return soakReport{}, errors.New("soak validation requires a Surface phase=soak raw report")
	}
	first := source.Samples[0].UnixNano
	last := source.Samples[len(source.Samples)-1].UnixNano
	const requiredDuration = int64(30 * time.Minute)
	if last-first < requiredDuration {
		return soakReport{}, fmt.Errorf("soak sample coverage is %.3f minutes, want at least 30", float64(last-first)/float64(time.Minute))
	}
	intervalNS := int64(source.SampleIntervalMicros) * int64(time.Microsecond)
	if intervalNS <= 0 || intervalNS > int64(time.Second) {
		return soakReport{}, errors.New("soak sampling interval must be at most one second")
	}
	for index := 1; index < len(source.Samples); index++ {
		if source.Samples[index].UnixNano-source.Samples[index-1].UnixNano > intervalNS*5 {
			return soakReport{}, fmt.Errorf("soak sample gap at index %d exceeds five intervals", index)
		}
	}
	postWarm := rssValuesBetween(source.Samples, first+int64(5*time.Minute), first+int64(10*time.Minute))
	final := rssValuesBetween(source.Samples, last-int64(5*time.Minute), last)
	if len(postWarm) == 0 || len(final) == 0 {
		return soakReport{}, errors.New("soak post-warm or final window has no raw samples")
	}
	postWarmMedian, finalMedian := medianUint64(postWarm), medianUint64(final)
	var growth uint64
	if finalMedian > postWarmMedian {
		growth = finalMedian - postWarmMedian
	}
	const budget = uint64(2 << 20)
	if growth > budget {
		return soakReport{}, fmt.Errorf("soak post-warm RSS growth %d bytes exceeds %d-byte budget", growth, budget)
	}
	return soakReport{
		Schema: soakReportSchemaV1, RawReportSHA256: shaBytes(raw), PairID: source.Workload.PairID,
		ObservedMinutes: float64(last-first) / float64(time.Minute), SampleCount: len(source.Samples),
		PostWarmMedianRSS: postWarmMedian, FinalMedianRSS: finalMedian, PostWarmGrowthBytes: growth,
		GrowthBudgetBytes: budget, GrowthBudgetPass: growth <= budget, PromotionEligible: false,
		Nonclaims: []string{"soak analysis alone does not establish pinned-runner provenance", "pinned low-tier real Studio run and environment approval remain required"},
	}, nil
}

func rssValuesBetween(samples []rawPerformancePoint, start, end int64) []uint64 {
	values := make([]uint64, 0)
	for _, sample := range samples {
		if sample.UnixNano >= start && sample.UnixNano <= end {
			values = append(values, sample.RSSBytes)
		}
	}
	return values
}

func medianUint64(values []uint64) uint64 {
	sorted := append([]uint64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	middle := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[middle]
	}
	return sorted[middle-1]/2 + sorted[middle]/2 + (sorted[middle-1]%2+sorted[middle]%2)/2
}
