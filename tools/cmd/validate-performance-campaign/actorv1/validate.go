package actorv1

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

var ExpectedHistogramBoundsNS = []uint64{
	100, 200, 500,
	1_000, 2_000, 5_000,
	10_000, 20_000, 50_000,
	100_000, 200_000, 500_000,
	1_000_000, 2_000_000, 5_000_000,
	10_000_000, 20_000_000, 50_000_000,
	100_000_000, 200_000_000, 500_000_000,
	1_000_000_000, 2_000_000_000, 5_000_000_000,
	10_000_000_000,
}

var expectedOrderSchedule = [][]string{
	{"c", "rust", "tetra"},
	{"rust", "tetra", "c"},
	{"tetra", "c", "rust"},
	{"c", "tetra", "rust"},
	{"tetra", "rust", "c"},
	{"rust", "c", "tetra"},
}

var expectedWorkloads = []WorkloadPolicy{
	{
		ID:                       "compute",
		MeasuredEvents:           4_096,
		PayloadBytes:             64,
		ExpectedChecksumSHA256:   "613f1df033a74b04436e372bd8eb5480c8eb1ffb34a923ee0eb4be87a1b34ee7",
		ExpectedTranscriptSHA256: "2fcb382bb4236674c16ad47b2600c23b60d18cf6cd88fca5fe6f0292f4220d71",
		ThroughputFloor:          campaignv1.Rational{Numerator: 4, Denominator: 5},
		P99Ceiling:               campaignv1.Rational{Numerator: 0, Denominator: 1},
		ProductionImplementation: "NATIVE_LANGUAGE_COMPUTE_V1",
	},
	{
		ID:                       "local_actor",
		MeasuredEvents:           1_000_000,
		InternalWarmupEvents:     100_000,
		PayloadBytes:             64,
		ExpectedChecksumSHA256:   "b5d9161f07822da526ae75a9643d090d9aadf3e43f5e8f6c1c192ba1b99eaa83",
		ExpectedTranscriptSHA256: "8c2639d5f088ea0918f45ba28db08f3f6f8e9f8098bb2336a95c2d2ced425a50",
		ThroughputFloor:          campaignv1.Rational{Numerator: 3, Denominator: 4},
		P99Ceiling:               campaignv1.Rational{Numerator: 3, Denominator: 2},
		LatencyRequired:          true,
		ProductionImplementation: "NATIVE_LANGUAGE_LOCAL_ACTOR_V1",
	},
	{
		ID:                         "tls_loopback",
		MeasuredEvents:             1_048_576,
		PayloadBytes:               32,
		ExpectedChecksumSHA256:     "e2e3531881772758f7d486bffe1ac317aa18c06d7ee9b90f38363e204b7b382b",
		ExpectedTranscriptSHA256:   "6a2e88a620818da2dafff58c8d817f00ade7672ce931d1f20ba84f01964089a7",
		ThroughputFloor:            campaignv1.Rational{Numerator: 7, Denominator: 10},
		P99Ceiling:                 campaignv1.Rational{Numerator: 3, Denominator: 2},
		LatencyRequired:            true,
		DedupRequired:              true,
		SameImplementationRequired: true,
		ProductionImplementation:   ProductionMTLSImplementation,
	},
}

func ValidateProfile(profile Profile) error {
	if profile.Schema != ProfileSchema || profile.ProfileID != ProfileID || !profile.Promotable ||
		profile.CampaignSchemaPath != CampaignSchemaPath ||
		profile.CampaignSchemaSHA256 != CampaignSchemaSHA256 ||
		profile.FixtureProfilePath != FixtureProfilePath ||
		profile.FixtureProfileSHA256 != FixtureProfileSHA256 {
		return fmt.Errorf("actor parity profile identity or content binding mismatch")
	}
	if err := validateAuthority(profile.Authority); err != nil {
		return err
	}
	if err := validateEnvironmentPolicy(profile.Environment); err != nil {
		return err
	}
	if err := validateCalibrationPolicy(profile.Calibration); err != nil {
		return err
	}
	if profile.Campaign.Warmups != 3 || profile.Campaign.PairedBlocks != 30 ||
		!equalStrings(profile.Campaign.BaselineLanguages, []string{"c", "rust"}) ||
		profile.Campaign.CandidateLanguage != "tetra" ||
		profile.Campaign.OrderRule != OrderRule ||
		profile.Campaign.PercentileRule != campaignv1.NearestRankRule ||
		profile.Campaign.ArithmeticRule != campaignv1.RationalRule ||
		!equalOrders(profile.Campaign.OrderSchedule, expectedOrderSchedule) {
		return fmt.Errorf("actor parity campaign policy mismatch")
	}
	if !equalUint64s(profile.HistogramBoundsNS, ExpectedHistogramBoundsNS) {
		return fmt.Errorf("actor parity fixed histogram mismatch")
	}
	if len(profile.Workloads) != len(expectedWorkloads) {
		return fmt.Errorf("actor parity workload set mismatch")
	}
	for index := range expectedWorkloads {
		if profile.Workloads[index] != expectedWorkloads[index] {
			return fmt.Errorf(
				"actor parity workload policy mismatch: %s",
				expectedWorkloads[index].ID,
			)
		}
	}
	if !equalStrings(profile.NonClaims, []string{
		"Methodology only; no P20 performance pass is claimed by this profile.",
		"The mTLS row must use the production Actor broker implementation with dedup enabled.",
		"Calibration or environment failure cannot waive a product threshold.",
		"Results apply only to the exact three canonical workloads and profile.",
	}) {
		return fmt.Errorf("actor parity profile non-claims mismatch")
	}
	return nil
}

func validateAuthority(authority AuthorityBinding) error {
	wantInputs := []AuthorityInput{
		{Path: FixtureProfilePath, SHA256: FixtureProfileSHA256},
		{
			Path:   "docs/architecture/actor_distribution_v1.md",
			SHA256: "02b23183736eb573ba779dce311277d04561c68e12baecdbd21e6dbf028291bc",
		},
		{
			Path:   "docs/release/v1_0/technical_decision_ledger.md",
			SHA256: "b340840b5857886f0b9779fa6d1b45d1c44994a20ae1f40b36ef6e7e84fa05ed",
		},
	}
	if authority.PredecessorManifestPath !=
		"docs/contracts/release/v1-authority-manifest.v116.json" ||
		authority.PredecessorManifestSHA256 !=
			"61c84ddf287598d9bf907449b1c593a433118cbc697b779a31d6f10e78480627" ||
		!equalStrings(authority.DecisionIDs, []string{"TD-008-SP1", "TD-009", "TD-012"}) ||
		len(authority.Inputs) != len(wantInputs) {
		return fmt.Errorf("actor parity authority binding mismatch")
	}
	for index := range wantInputs {
		if authority.Inputs[index] != wantInputs[index] {
			return fmt.Errorf("actor parity authority input mismatch")
		}
	}
	return nil
}

func validateEnvironmentPolicy(policy campaignv1.EnvironmentPolicy) error {
	if policy.GOOS != "linux" || policy.GOARCH != "amd64" || policy.PhysicalCores != 4 ||
		policy.NUMANodes != 1 || policy.SMTSiblings != "EXCLUDED" ||
		policy.CPUIsolation != "REQUIRED" || policy.Governor != "performance" ||
		policy.Turbo != "disabled" || policy.SwapMaxBytes != 0 || policy.CgroupVersion != 2 ||
		policy.ProcessAccounting != campaignv1.ProcessAccountingWholeCgroupV2 ||
		policy.ThermalThrottleLimit != 0 {
		return fmt.Errorf("actor parity environment policy mismatch")
	}
	return nil
}

func validateCalibrationPolicy(policy campaignv1.CalibrationPolicy) error {
	if policy.SampleCount != 10 ||
		policy.CPUCVLimit != (campaignv1.Rational{Numerator: 3, Denominator: 100}) ||
		policy.MemoryCVLimit != (campaignv1.Rational{Numerator: 5, Denominator: 100}) ||
		policy.PrePostDriftLimit != (campaignv1.Rational{Numerator: 3, Denominator: 100}) ||
		policy.RowMADLimit != (campaignv1.Rational{Numerator: 5, Denominator: 100}) ||
		policy.MedianRule != campaignv1.NearestRankRule ||
		policy.ArithmeticRule != campaignv1.RationalRule ||
		policy.CPUWorkBytes != 16<<20 || policy.CPUWorkSHA256Rounds != 8 ||
		policy.MemoryWorkBytes != 64<<20 || policy.MemoryWorkPageStride != 4096 {
		return fmt.Errorf("actor parity calibration policy mismatch")
	}
	return nil
}

func ValidateCampaign(
	profile Profile,
	profileRaw []byte,
	campaignRaw []byte,
	campaign Campaign,
) (Receipt, error) {
	if err := ValidateProfile(profile); err != nil {
		return Receipt{}, err
	}
	profileSHA := ExactSHA256(profileRaw)
	if campaign.Schema != campaignv1.CampaignSchema || campaign.CampaignKind != CampaignKind ||
		strings.TrimSpace(campaign.CampaignID) == "" || campaign.ProfileSHA256 != profileSHA ||
		campaign.Bindings.ProfileSHA256 != profileSHA ||
		campaign.Bindings.SchemaSHA256 != CampaignSchemaSHA256 ||
		campaign.Bindings.FixtureProfileSHA256 != FixtureProfileSHA256 {
		return Receipt{}, fmt.Errorf("actor parity campaign identity or profile binding mismatch")
	}
	if !equalStrings(campaign.ProducerNonClaims, ProducerNonClaims) {
		return Receipt{}, fmt.Errorf("actor parity producer non-claims mismatch")
	}
	if !isLowerHex(campaign.Source.GitCommit, 40) || !campaign.Source.Clean ||
		!isSHA256(campaign.Source.TreeSHA256) {
		return Receipt{}, fmt.Errorf("actor parity campaign requires clean source identity")
	}
	if err := validateBindings(campaign.Bindings); err != nil {
		return Receipt{}, err
	}
	commonProfile := campaignv1.Profile{
		Environment: profile.Environment,
		Calibration: profile.Calibration,
	}
	if err := campaignv1.ValidateEnvironmentForProfile(
		commonProfile,
		campaign.Environment,
	); err != nil {
		return Receipt{}, err
	}
	if err := campaignv1.ValidateCalibrationForProfile(
		commonProfile,
		campaign.Calibration,
	); err != nil {
		return Receipt{}, err
	}
	artifactDigest, err := validateArtifacts(campaign.RawArtifacts, campaign.Bindings)
	if err != nil {
		return Receipt{}, err
	}
	rows, passed, err := validateWorkloads(profile, campaign)
	if err != nil {
		return Receipt{}, err
	}
	status := "PASS"
	if !passed {
		status = "FAIL"
	}
	return Receipt{
		Schema: VerdictSchema, Status: status,
		CampaignSHA256: ExactSHA256(campaignRaw), ProfileSHA256: profileSHA,
		ContractSHA256:       CampaignSchemaSHA256,
		ProducerSHA256:       campaign.Bindings.ProducerSHA256,
		ValidatorSHA256:      campaign.Bindings.ValidatorSHA256,
		RawArtifactSetSHA256: artifactDigest,
		Rows:                 rows, NonClaims: append([]string(nil), ReceiptNonClaims...),
	}, nil
}

func validateBindings(bindings Bindings) error {
	values := []string{
		bindings.ProducerSHA256, bindings.ValidatorSHA256, bindings.SchemaSHA256,
		bindings.ProfileSHA256, bindings.FixtureProfileSHA256, bindings.WorkloadPlanSHA256,
		bindings.ABISHA256, bindings.RuntimeSHA256, bindings.BrokerDeploymentSHA256,
		bindings.SchedulerSHA256, bindings.BaselineSHA256,
	}
	for index, value := range values {
		if !isSHA256(value) {
			return fmt.Errorf("actor parity campaign binding %d is not a nonzero SHA-256", index)
		}
	}
	return nil
}

func validateArtifacts(
	artifacts []campaignv1.ArtifactBinding,
	bindings Bindings,
) (string, error) {
	if len(artifacts) == 0 {
		return "", fmt.Errorf("actor parity campaign has no raw artifacts")
	}
	rows := append([]campaignv1.ArtifactBinding(nil), artifacts...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Path < rows[j].Path })
	hash := sha256.New()
	seen := map[string]bool{}
	required := map[string]string{
		"raw/workload-plan.json":             bindings.WorkloadPlanSHA256,
		"raw/abi.json":                       bindings.ABISHA256,
		"raw/runtime.json":                   bindings.RuntimeSHA256,
		"raw/actor-broker-deployment.json":   bindings.BrokerDeploymentSHA256,
		"raw/actor-scheduler-linux-x64.json": bindings.SchedulerSHA256,
		"raw/baseline.json":                  bindings.BaselineSHA256,
	}
	bound := map[string]bool{}
	for _, row := range rows {
		if row.Path == "" || strings.HasPrefix(row.Path, "/") || strings.Contains(row.Path, "\\") ||
			strings.Contains(row.Path, "..") || seen[row.Path] || !isSHA256(row.SHA256) {
			return "", fmt.Errorf("actor parity raw artifact binding is invalid")
		}
		seen[row.Path] = true
		if digest, requiredPath := required[row.Path]; requiredPath && row.SHA256 == digest {
			bound[row.Path] = true
		}
		_, _ = hash.Write([]byte(row.Path))
		_, _ = hash.Write([]byte{0})
		decoded, _ := hex.DecodeString(row.SHA256)
		_, _ = hash.Write(decoded)
	}
	for path := range required {
		if !bound[path] {
			return "", fmt.Errorf("actor parity required raw artifact is absent or mismatched: %s", path)
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func validateWorkloads(profile Profile, campaign Campaign) ([]ReceiptRow, bool, error) {
	if len(campaign.Workloads) != len(profile.Workloads) {
		return nil, false, fmt.Errorf("actor parity workload observation set mismatch")
	}
	var rows []ReceiptRow
	passed := true
	for workloadIndex, policy := range profile.Workloads {
		observation := campaign.Workloads[workloadIndex]
		if observation.ID != policy.ID || len(observation.Warmups) != profile.Campaign.Warmups ||
			len(observation.Blocks) != profile.Campaign.PairedBlocks {
			return nil, false, fmt.Errorf("actor parity workload campaign shape mismatch: %s", policy.ID)
		}
		for index, block := range observation.Warmups {
			if err := validateBlock(
				profile, policy, block, index+1, index, false,
				campaign.Bindings.RuntimeSHA256,
			); err != nil {
				return nil, false, fmt.Errorf("%s warmup: %w", policy.ID, err)
			}
		}
		for index, block := range observation.Blocks {
			if err := validateBlock(
				profile, policy, block, index+1,
				index+profile.Campaign.Warmups, true,
				campaign.Bindings.RuntimeSHA256,
			); err != nil {
				return nil, false, fmt.Errorf("%s block: %w", policy.ID, err)
			}
		}
		if err := validateRowDispersion(observation.Blocks); err != nil {
			return nil, false, fmt.Errorf("%s: %w", policy.ID, err)
		}
		workloadRows, workloadPassed, err := validateThresholds(profile, policy, observation.Blocks)
		if err != nil {
			return nil, false, err
		}
		rows = append(rows, workloadRows...)
		passed = passed && workloadPassed
	}
	return rows, passed, nil
}

func validateBlock(
	profile Profile,
	policy WorkloadPolicy,
	block Block,
	wantIndex int,
	orderIndex int,
	measured bool,
	runtimeSHA string,
) error {
	wantOrder := profile.Campaign.OrderSchedule[orderIndex%len(profile.Campaign.OrderSchedule)]
	if block.Index != wantIndex || !equalStrings(block.Order, wantOrder) ||
		len(block.Runs) != len(LanguageIDs) {
		return fmt.Errorf("counterbalanced block order mismatch")
	}
	seen := map[string]bool{}
	var mtlsImplementationSHA string
	for index, language := range block.Order {
		run := block.Runs[index]
		if run.Language != language || !contains(LanguageIDs, language) || seen[language] {
			return fmt.Errorf("block language order mismatch")
		}
		seen[language] = true
		if run.ChecksumSHA256 != policy.ExpectedChecksumSHA256 ||
			run.TranscriptSHA256 != policy.ExpectedTranscriptSHA256 ||
			run.EventCount != policy.MeasuredEvents || run.PayloadBytes != policy.PayloadBytes ||
			run.InternalWarmupEvents != policy.InternalWarmupEvents || run.ElapsedNS == 0 ||
			run.ImplementationID != policy.ProductionImplementation ||
			!isSHA256(run.ImplementationSHA256) {
			return fmt.Errorf("run identity, semantics, or event count mismatch")
		}
		if policy.DedupRequired {
			if !run.DedupEnabled || run.DedupCommittedEventCount != run.EventCount ||
				run.ImplementationSHA256 != runtimeSHA {
				return fmt.Errorf("production mTLS run did not preserve dedup and runtime identity")
			}
			if mtlsImplementationSHA == "" {
				mtlsImplementationSHA = run.ImplementationSHA256
			} else if run.ImplementationSHA256 != mtlsImplementationSHA {
				return fmt.Errorf("mTLS languages did not use the same production implementation")
			}
		} else if run.DedupEnabled || run.DedupCommittedEventCount != 0 {
			return fmt.Errorf("non-mTLS row asserted dedup observations")
		}
		if measured && policy.LatencyRequired {
			if err := validateHistogram(
				profile.HistogramBoundsNS,
				run.LatencyHistogram,
				run.EventCount,
			); err != nil {
				return err
			}
		} else if len(run.LatencyHistogram.UpperBoundsNS) != 0 ||
			len(run.LatencyHistogram.Counts) != 0 {
			return fmt.Errorf("unmeasured latency histogram is not empty")
		}
	}
	return nil
}

func validateHistogram(bounds []uint64, histogram Histogram, events uint64) error {
	if !equalUint64s(histogram.UpperBoundsNS, bounds) || len(histogram.Counts) != len(bounds) {
		return fmt.Errorf("latency histogram does not use the fixed buckets")
	}
	var total uint64
	for _, count := range histogram.Counts {
		if ^uint64(0)-total < count {
			return fmt.Errorf("latency histogram count overflow")
		}
		total += count
	}
	if total != events || total < 1_000_000 {
		return fmt.Errorf("latency histogram does not contain the required events")
	}
	return nil
}

func validateRowDispersion(blocks []Block) error {
	for languageIndex := range LanguageIDs {
		values := make([]uint64, 0, len(blocks))
		for _, block := range blocks {
			run := runForLanguage(block, LanguageIDs[languageIndex])
			values = append(values, run.ElapsedNS)
		}
		if !withinMAD(values, campaignv1.Rational{Numerator: 5, Denominator: 100}) {
			return fmt.Errorf("row MAD/median exceeds five percent")
		}
	}
	return nil
}

func validateThresholds(
	profile Profile,
	policy WorkloadPolicy,
	blocks []Block,
) ([]ReceiptRow, bool, error) {
	var rows []ReceiptRow
	passed := true
	candidate := profile.Campaign.CandidateLanguage
	for _, baseline := range profile.Campaign.BaselineLanguages {
		fractions := make([]fraction, 0, len(blocks))
		for _, block := range blocks {
			baselineRun := runForLanguage(block, baseline)
			candidateRun := runForLanguage(block, candidate)
			fractions = append(fractions, fraction{
				numerator:   baselineRun.ElapsedNS,
				denominator: candidateRun.ElapsedNS,
			})
		}
		medianRatio := nearestRankFraction(fractions, 1, 2)
		row := ReceiptRow{
			WorkloadID: policy.ID, BaselineLanguage: baseline,
			CandidateLanguage: candidate,
			State:             "PASS", Reason: "THRESHOLDS_SATISFIED",
			ThroughputRatioNumerator:   medianRatio.numerator,
			ThroughputRatioDenominator: medianRatio.denominator,
		}
		if !fractionAtLeast(medianRatio, policy.ThroughputFloor) {
			row.State = "FAIL"
			row.Reason = "THROUGHPUT_FLOOR_NOT_MET"
			passed = false
		}
		if policy.LatencyRequired {
			baselineP99, err := aggregateP99(
				profile.HistogramBoundsNS,
				blocks,
				baseline,
			)
			if err != nil {
				return nil, false, err
			}
			candidateP99, err := aggregateP99(profile.HistogramBoundsNS, blocks, candidate)
			if err != nil {
				return nil, false, err
			}
			row.BaselineP99NS = baselineP99
			row.CandidateP99NS = candidateP99
			if !ratioAtMost(candidateP99, baselineP99, policy.P99Ceiling) {
				row.State = "FAIL"
				row.Reason = "P99_CEILING_EXCEEDED"
				passed = false
			}
		}
		rows = append(rows, row)
	}
	return rows, passed, nil
}

type fraction struct {
	numerator   uint64
	denominator uint64
}

func nearestRankFraction(values []fraction, numerator, denominator uint64) fraction {
	ordered := append([]fraction(nil), values...)
	sort.Slice(ordered, func(i, j int) bool {
		return compareProducts(
			ordered[i].numerator, ordered[j].denominator,
			ordered[j].numerator, ordered[i].denominator,
		) < 0
	})
	rank := (uint64(len(ordered))*numerator + denominator - 1) / denominator
	return ordered[rank-1]
}

func fractionAtLeast(value fraction, floor campaignv1.Rational) bool {
	return compareProducts(value.numerator, floor.Denominator, floor.Numerator, value.denominator) >= 0
}

func ratioAtMost(numerator, denominator uint64, ceiling campaignv1.Rational) bool {
	return compareProducts(numerator, ceiling.Denominator, ceiling.Numerator, denominator) <= 0
}

func compareProducts(a, b, c, d uint64) int {
	left := new(big.Int).Mul(new(big.Int).SetUint64(a), new(big.Int).SetUint64(b))
	right := new(big.Int).Mul(new(big.Int).SetUint64(c), new(big.Int).SetUint64(d))
	return left.Cmp(right)
}

func aggregateP99(bounds []uint64, blocks []Block, language string) (uint64, error) {
	counts := make([]uint64, len(bounds))
	var total uint64
	for _, block := range blocks {
		histogram := runForLanguage(block, language).LatencyHistogram
		for index, count := range histogram.Counts {
			if ^uint64(0)-counts[index] < count || ^uint64(0)-total < count {
				return 0, fmt.Errorf("latency histogram aggregate overflow")
			}
			counts[index] += count
			total += count
		}
	}
	rank := (total*99 + 99) / 100
	var cumulative uint64
	for index, count := range counts {
		cumulative += count
		if cumulative >= rank {
			return bounds[index], nil
		}
	}
	return 0, fmt.Errorf("latency histogram has no p99 bucket")
}

func withinMAD(values []uint64, limit campaignv1.Rational) bool {
	if len(values) == 0 {
		return false
	}
	ordered := append([]uint64(nil), values...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	median := ordered[(len(ordered)-1)/2]
	if median == 0 {
		return false
	}
	deviations := make([]uint64, len(values))
	for index, value := range values {
		if value >= median {
			deviations[index] = value - median
		} else {
			deviations[index] = median - value
		}
	}
	sort.Slice(deviations, func(i, j int) bool { return deviations[i] < deviations[j] })
	mad := deviations[(len(deviations)-1)/2]
	return compareProducts(mad, limit.Denominator, limit.Numerator, median) <= 0
}

func runForLanguage(block Block, language string) RunObservation {
	for _, run := range block.Runs {
		if run.Language == language {
			return run
		}
	}
	return RunObservation{}
}

func equalOrders(left, right [][]string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if !equalStrings(left[index], right[index]) {
			return false
		}
	}
	return true
}

func equalUint64s(left, right []uint64) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func isLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, char := range value {
		if !strings.ContainsRune("0123456789abcdef", char) {
			return false
		}
	}
	return true
}
