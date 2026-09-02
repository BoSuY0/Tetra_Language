package campaignv1

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

func ValidateCampaign(profile Profile, profileRaw []byte, campaign Campaign) (Verdict, error) {
	if err := ValidateProfile(profile); err != nil {
		return Verdict{}, err
	}
	profileSHA := ExactSHA256(profileRaw)
	if campaign.Schema != CampaignSchema || strings.TrimSpace(campaign.CampaignID) == "" ||
		campaign.ProfileSHA256 != profileSHA || campaign.Bindings.ProfileSHA256 != profileSHA {
		return Verdict{}, fmt.Errorf("performance campaign identity or profile binding mismatch")
	}
	if !equalStrings(campaign.ProducerNonClaims, ProducerNonClaims) {
		return Verdict{}, fmt.Errorf("performance campaign producer non-claims mismatch")
	}
	if campaign.ImplementationState == ImplementationMissing {
		if !equalStrings(campaign.MissingImplementationData, NumericalRowIDs) {
			return Verdict{}, fmt.Errorf("performance campaign missing implementation set mismatch")
		}
		rows := make([]RowVerdict, 0, len(NumericalRowIDs))
		for _, id := range NumericalRowIDs {
			rows = append(rows, RowVerdict{
				ID: id, State: "RED", Reason: "MISSING_IMPLEMENTATION_DATA:V1-045",
			})
		}
		return Verdict{
			Schema: VerdictSchema, Status: "RED_MISSING_IMPLEMENTATION_DATA",
			ProfileSHA256: profileSHA, Rows: rows,
			NonClaims: []string{"The RED harness does not assert numerical Memory success."},
		}, nil
	}
	if campaign.ImplementationState != ImplementationExecuted ||
		len(campaign.MissingImplementationData) != 0 {
		return Verdict{}, fmt.Errorf("performance campaign implementation state mismatch")
	}
	if err := validateExecutedBindings(campaign, profileSHA); err != nil {
		return Verdict{}, err
	}
	if err := validateEnvironment(profile, campaign.Environment); err != nil {
		return Verdict{}, err
	}
	if err := validateCalibration(profile, campaign.Calibration); err != nil {
		return Verdict{}, err
	}

	checks := []func() error{
		func() error { return validateWorkers(profile, campaign.Memory) },
		func() error { return validateMixedOperations(profile, campaign.Memory) },
		func() error { return validateRounds(profile, campaign.Memory) },
		func() error { return validateSlope(profile, campaign.Memory) },
		func() error { return validateSpread(profile, campaign.Memory) },
		func() error { return validateZeroAfterTrim(campaign.Memory) },
		func() error { return validatePostTrim(profile, campaign.Memory) },
		func() error { return validatePerformance(profile, campaign.Performance) },
	}
	rows := make([]RowVerdict, 0, len(checks))
	passed := true
	for index, check := range checks {
		row := RowVerdict{ID: NumericalRowIDs[index], State: "PASS", Reason: "THRESHOLD_SATISFIED"}
		if err := check(); err != nil {
			row.State = "FAIL"
			row.Reason = err.Error()
			passed = false
		}
		rows = append(rows, row)
	}
	status := "PASS"
	if !passed {
		status = "FAIL"
	}
	return Verdict{
		Schema: VerdictSchema, Status: status, ProfileSHA256: profileSHA, Rows: rows,
		NonClaims: []string{"Only an independently sealed campaign can become release evidence."},
	}, nil
}

func validateExecutedBindings(campaign Campaign, profileSHA string) error {
	if !isLowerHex(campaign.Source.GitCommit, 40) || !campaign.Source.Clean ||
		!isSHA256(campaign.Source.TreeSHA256, false) {
		return fmt.Errorf("executed campaign requires clean source identity")
	}
	values := []string{
		campaign.Bindings.ProducerSHA256, campaign.Bindings.ValidatorSHA256,
		campaign.Bindings.SchemaSHA256, campaign.Bindings.ProfileSHA256,
		campaign.Bindings.WorkloadSHA256, campaign.Bindings.ThresholdSHA256,
		campaign.Bindings.ABISHA256, campaign.Bindings.RuntimeSHA256,
		campaign.Bindings.BaselineSHA256,
	}
	for index, value := range values {
		if !isSHA256(value, false) {
			return fmt.Errorf("executed campaign binding %d is not a nonzero SHA-256", index)
		}
	}
	if campaign.Bindings.ThresholdSHA256 != profileSHA ||
		campaign.Bindings.SchemaSHA256 != ExactSHA256([]byte(CampaignSchema)) {
		return fmt.Errorf("executed campaign schema or threshold binding was retargeted")
	}
	if len(campaign.RawArtifacts) == 0 {
		return fmt.Errorf("executed campaign has no raw artifacts")
	}
	seen := map[string]bool{}
	workloadBound := false
	for _, artifact := range campaign.RawArtifacts {
		if strings.TrimSpace(artifact.Path) == "" || seen[artifact.Path] ||
			!isSHA256(artifact.SHA256, false) {
			return fmt.Errorf("executed campaign raw artifact binding is invalid")
		}
		seen[artifact.Path] = true
		if artifact.SHA256 == campaign.Bindings.WorkloadSHA256 {
			workloadBound = true
		}
	}
	if !workloadBound {
		return fmt.Errorf("executed campaign workload plan is absent from raw artifacts")
	}
	return nil
}

func validateEnvironment(profile Profile, observed EnvironmentObservation) error {
	policy := profile.Environment
	if strings.TrimSpace(observed.CgroupPath) == "" || len(observed.CPUSet) != policy.PhysicalCores ||
		len(observed.PhysicalCoreIDs) != policy.PhysicalCores || observed.NUMANodes != policy.NUMANodes ||
		observed.CPUIsolation != policy.CPUIsolation ||
		!observed.SMTSiblingsExcluded || observed.Governor != policy.Governor ||
		observed.Turbo != policy.Turbo || observed.SwapMaxBytes != policy.SwapMaxBytes ||
		observed.ThermalThrottleCount != policy.ThermalThrottleLimit ||
		observed.ProcessAccounting != policy.ProcessAccounting {
		return fmt.Errorf("campaign environment does not satisfy the frozen profile")
	}
	cores := map[string]bool{}
	cpus := map[uint32]bool{}
	for index := range observed.CPUSet {
		if cpus[observed.CPUSet[index]] || strings.TrimSpace(observed.PhysicalCoreIDs[index]) == "" ||
			cores[observed.PhysicalCoreIDs[index]] {
			return fmt.Errorf("campaign CPU set does not contain four distinct physical cores")
		}
		cpus[observed.CPUSet[index]] = true
		cores[observed.PhysicalCoreIDs[index]] = true
	}
	return nil
}

func ValidateEnvironmentForProfile(profile Profile, observed EnvironmentObservation) error {
	return validateEnvironment(profile, observed)
}

func validateCalibration(profile Profile, pair CalibrationPair) error {
	policy := profile.Calibration
	if pair.Pre.Phase != "pre" || pair.Post.Phase != "post" {
		return fmt.Errorf("campaign calibration phase order mismatch")
	}
	for _, observed := range []CalibrationObservation{pair.Pre, pair.Post} {
		if len(observed.CPUSamplesNS) != policy.SampleCount ||
			len(observed.MemorySamplesNS) != policy.SampleCount ||
			observed.ThermalThrottleCount != 0 || observed.CgroupThrottledUSec != 0 {
			return fmt.Errorf("campaign calibration sample count or throttle state mismatch")
		}
		if !withinCV(observed.CPUSamplesNS, policy.CPUCVLimit) ||
			!withinCV(observed.MemorySamplesNS, policy.MemoryCVLimit) {
			return fmt.Errorf("campaign calibration coefficient of variation exceeds profile")
		}
		if !withinMAD(observed.CPUSamplesNS, policy.RowMADLimit) ||
			!withinMAD(observed.MemorySamplesNS, policy.RowMADLimit) {
			return fmt.Errorf("campaign calibration MAD exceeds profile")
		}
	}
	preCPU := nearestRank(pair.Pre.CPUSamplesNS, 1, 2)
	postCPU := nearestRank(pair.Post.CPUSamplesNS, 1, 2)
	preMemory := nearestRank(pair.Pre.MemorySamplesNS, 1, 2)
	postMemory := nearestRank(pair.Post.MemorySamplesNS, 1, 2)
	if !withinRelativeDrift(preCPU, postCPU, policy.PrePostDriftLimit) ||
		!withinRelativeDrift(preMemory, postMemory, policy.PrePostDriftLimit) {
		return fmt.Errorf("campaign pre/post calibration drift exceeds profile")
	}
	return nil
}

// ValidateCalibrationForProfile applies the frozen calibration policy without
// exposing the validator's numerical helpers to campaign producers.
func ValidateCalibrationForProfile(profile Profile, pair CalibrationPair) error {
	return validateCalibration(profile, pair)
}

func validateWorkers(profile Profile, memory MemoryObservation) error {
	if len(memory.WorkerTLSIDs) != profile.Memory.WorkerCount ||
		len(memory.WorkerTIDs) != profile.Memory.WorkerCount {
		return fmt.Errorf("MC-50 requires exactly four worker TLS and OS thread identities")
	}
	seenTLS := map[uint64]bool{}
	seenTID := map[int]bool{}
	for index, id := range memory.WorkerTLSIDs {
		tid := memory.WorkerTIDs[index]
		if id == 0 || seenTLS[id] || tid <= 0 || seenTID[tid] {
			return fmt.Errorf("MC-50 requires four distinct nonzero worker TLS identities")
		}
		seenTLS[id] = true
		seenTID[tid] = true
	}
	return nil
}

func validateMixedOperations(profile Profile, memory MemoryObservation) error {
	counts := memory.MixedOperations
	want := profile.Memory.MixedOperations
	got := map[string]uint64{
		"allocate": counts.Allocate, "local_free": counts.LocalFree,
		"remote_free": counts.RemoteFree, "domain_move": counts.DomainMove,
		"release_graph_drop": counts.ReleaseGraphDrop,
	}
	var total uint64
	for _, target := range want {
		if got[target.Kind] != target.Count || ^uint64(0)-total < got[target.Kind] {
			return fmt.Errorf("MC-51 mixed operation distribution mismatch")
		}
		total += got[target.Kind]
	}
	if total != profile.Memory.MixedOperationTotal {
		return fmt.Errorf("MC-51 mixed operation total mismatch")
	}
	return nil
}

func validateRounds(profile Profile, memory MemoryObservation) error {
	if len(memory.Rounds) != profile.Memory.ChurnRounds {
		return fmt.Errorf("MC-52 requires exactly twenty churn rounds")
	}
	for index, round := range memory.Rounds {
		if round.Index != index+1 || round.Operations != profile.Memory.OperationsPerRound ||
			round.CgroupProcessTreeRSSBytes == 0 || round.CgroupMemoryCurrentBytes == 0 ||
			round.CgroupMappingCount == 0 {
			return fmt.Errorf("MC-52 churn round %d is incomplete", index+1)
		}
	}
	return nil
}

func validateSlope(profile Profile, memory MemoryObservation) error {
	if err := validateRounds(profile, memory); err != nil {
		return err
	}
	values := make([]uint64, len(memory.Rounds))
	for index := range memory.Rounds {
		values[index] = memory.Rounds[index].CgroupProcessTreeRSSBytes
	}
	if !slopeAtMost(values, profile.Memory.RSSSlopeBytesPerRoundLimit) {
		return fmt.Errorf("MC-53 RSS slope exceeds 256 KiB per round")
	}
	return nil
}

func validateSpread(profile Profile, memory MemoryObservation) error {
	if err := validateRounds(profile, memory); err != nil {
		return err
	}
	count := profile.Memory.LastRoundSpreadCount
	last := memory.Rounds[len(memory.Rounds)-count:]
	minimum := last[0].CgroupProcessTreeRSSBytes
	maximum := minimum
	for _, round := range last[1:] {
		if round.CgroupProcessTreeRSSBytes < minimum {
			minimum = round.CgroupProcessTreeRSSBytes
		}
		if round.CgroupProcessTreeRSSBytes > maximum {
			maximum = round.CgroupProcessTreeRSSBytes
		}
	}
	spread := maximum - minimum
	limit := profile.Memory.WarmRSSSpreadAbsoluteBytes
	relative := new(big.Int).SetUint64(memory.WarmRSSBytes)
	relative.Mul(
		relative,
		new(big.Int).SetUint64(profile.Memory.WarmRSSSpreadRelativeLimit.Numerator),
	)
	relative.Quo(
		relative,
		new(big.Int).SetUint64(profile.Memory.WarmRSSSpreadRelativeLimit.Denominator),
	)
	if relative.IsUint64() && relative.Uint64() > limit {
		limit = relative.Uint64()
	}
	if memory.WarmRSSBytes == 0 || spread > limit {
		return fmt.Errorf("MC-54 warm RSS spread exceeds the frozen bound")
	}
	return nil
}

func validateZeroAfterTrim(memory MemoryObservation) error {
	if memory.ZeroAfterTrim != (ZeroCounters{}) {
		return fmt.Errorf("MC-55 drain and trim left live, pending, committed-empty, or cached bytes")
	}
	return nil
}

func validatePostTrim(profile Profile, memory MemoryObservation) error {
	if memory.IdleRSSBytes == 0 || memory.IdleMappingCount == 0 ||
		memory.IdleRSSBytes > ^uint64(0)-profile.Memory.PostTrimRSSDeltaBytesLimit ||
		memory.IdleMappingCount > ^uint64(0)-profile.Memory.PostTrimMappingDeltaLimit ||
		memory.PostTrimRSSBytes > memory.IdleRSSBytes+profile.Memory.PostTrimRSSDeltaBytesLimit ||
		memory.PostTrimMappingCount > memory.IdleMappingCount+profile.Memory.PostTrimMappingDeltaLimit {
		return fmt.Errorf("MC-56 post-trim RSS or mapping count exceeds the frozen bound")
	}
	return nil
}

func isLowerHex(value string, length int) bool {
	if len(value) != length || value != strings.ToLower(value) {
		return false
	}
	for _, current := range value {
		if (current < '0' || current > '9') && (current < 'a' || current > 'f') {
			return false
		}
	}
	return true
}

func validatePerformance(profile Profile, observed PerformanceObservation) error {
	if len(observed.MacroRows) != len(profile.Memory.Tier1Workloads) {
		return fmt.Errorf("MC-57 macro workload set is incomplete")
	}
	medians := make([]Rational, 0, len(observed.MacroRows))
	for index, workload := range profile.Memory.Tier1Workloads {
		row := observed.MacroRows[index]
		if row.WorkloadID != workload {
			return fmt.Errorf("MC-57 macro workload order mismatch")
		}
		median, err := validatePairedRow(profile, row)
		if err != nil {
			return fmt.Errorf("MC-57 macro %s: %w", workload, err)
		}
		if !ratioAtMost(median, profile.Memory.Tier1PerWorkloadLimit) {
			return fmt.Errorf("MC-57 Tier-1 workload %s exceeds 1.15", workload)
		}
		medians = append(medians, median)
	}
	if !geomeanAtMost(medians, profile.Memory.MacroMedianGeomeanLimit) {
		return fmt.Errorf("MC-57 macro median geomean exceeds 1.10")
	}
	if observed.Telemetry.WorkloadID != "telemetry_overhead" {
		return fmt.Errorf("MC-57 telemetry row is absent")
	}
	telemetryMedian, err := validatePairedRow(profile, observed.Telemetry)
	if err != nil || !ratioAtMost(telemetryMedian, profile.Memory.TelemetryMedianOverheadLimit) {
		return fmt.Errorf("MC-57 telemetry overhead exceeds five percent")
	}
	compiler := observed.CompilerRSS
	want := profile.Memory.CompilerFreshProcesses
	if len(compiler.BaselineBytes) != want || len(compiler.CandidateBytes) != want ||
		len(compiler.BaselineProcessIDs) != want || len(compiler.CandidateProcessIDs) != want {
		return fmt.Errorf("MC-57 compiler RSS requires five fresh baseline and candidate processes")
	}
	seen := map[string]bool{}
	for _, values := range [][]string{compiler.BaselineProcessIDs, compiler.CandidateProcessIDs} {
		for _, identity := range values {
			if strings.TrimSpace(identity) == "" || seen[identity] {
				return fmt.Errorf("MC-57 compiler RSS process identities are not fresh")
			}
			seen[identity] = true
		}
	}
	baselineMedian := nearestRank(compiler.BaselineBytes, 1, 2)
	candidateMedian := nearestRank(compiler.CandidateBytes, 1, 2)
	if baselineMedian == 0 || candidateMedian == 0 ||
		!ratioAtMost(Rational{candidateMedian, baselineMedian}, profile.Memory.CompilerMedianRSSLimit) {
		return fmt.Errorf("MC-57 compiler median RSS exceeds 1.10")
	}
	return nil
}

func validatePairedRow(profile Profile, row PairedRow) (Rational, error) {
	if len(row.Blocks) != profile.Campaign.PairedBlocks {
		return Rational{}, fmt.Errorf("requires exactly thirty paired blocks")
	}
	ratios := make([]Rational, 0, len(row.Blocks))
	baselineValues := make([]uint64, 0, len(row.Blocks))
	candidateValues := make([]uint64, 0, len(row.Blocks))
	for index, block := range row.Blocks {
		first := "baseline"
		if (index+1)%2 == 0 {
			first = "candidate"
		}
		if block.Index != index+1 || block.First != first || block.BaselineValue == 0 ||
			block.CandidateValue == 0 || strings.TrimSpace(block.BaselineChecksum) == "" ||
			block.BaselineChecksum != block.CandidateChecksum {
			return Rational{}, fmt.Errorf("paired block %d violates order or semantic parity", index+1)
		}
		ratios = append(ratios, Rational{block.CandidateValue, block.BaselineValue})
		baselineValues = append(baselineValues, block.BaselineValue)
		candidateValues = append(candidateValues, block.CandidateValue)
	}
	if !withinMAD(baselineValues, profile.Campaign.RowMADLimit) ||
		!withinMAD(candidateValues, profile.Campaign.RowMADLimit) {
		return Rational{}, fmt.Errorf("paired row MAD exceeds five percent")
	}
	return nearestRankRatio(ratios, 1, 2), nil
}

func withinCV(samples []uint64, limit Rational) bool {
	if len(samples) == 0 || limit.Denominator == 0 {
		return false
	}
	sum := new(big.Int)
	sumSquares := new(big.Int)
	for _, sample := range samples {
		if sample == 0 {
			return false
		}
		value := new(big.Int).SetUint64(sample)
		sum.Add(sum, value)
		sumSquares.Add(sumSquares, new(big.Int).Mul(value, value))
	}
	n := new(big.Int).SetInt64(int64(len(samples)))
	varianceNumerator := new(big.Int).Sub(
		new(big.Int).Mul(n, sumSquares),
		new(big.Int).Mul(new(big.Int).Set(sum), sum),
	)
	left := new(big.Int).Mul(
		varianceNumerator,
		new(big.Int).SetUint64(limit.Denominator*limit.Denominator),
	)
	right := new(big.Int).Mul(
		new(big.Int).Mul(new(big.Int).Set(sum), sum),
		new(big.Int).SetUint64(limit.Numerator*limit.Numerator),
	)
	return left.Cmp(right) <= 0
}

func withinMAD(samples []uint64, limit Rational) bool {
	median := nearestRank(samples, 1, 2)
	if median == 0 || limit.Denominator == 0 {
		return false
	}
	deviations := make([]uint64, len(samples))
	for index, sample := range samples {
		if sample >= median {
			deviations[index] = sample - median
		} else {
			deviations[index] = median - sample
		}
	}
	mad := nearestRank(deviations, 1, 2)
	return ratioAtMost(Rational{mad, median}, limit)
}

func withinRelativeDrift(before, after uint64, limit Rational) bool {
	if before == 0 || after == 0 {
		return false
	}
	difference := before
	if after >= before {
		difference = after - before
	} else {
		difference = before - after
	}
	return ratioAtMost(Rational{difference, before}, limit)
}

func nearestRank(
	values []uint64,
	percentileNumerator uint64,
	percentileDenominator uint64,
) uint64 {
	if len(values) == 0 || percentileNumerator == 0 || percentileDenominator == 0 {
		return 0
	}
	sorted := append([]uint64(nil), values...)
	sort.Slice(sorted, func(left, right int) bool { return sorted[left] < sorted[right] })
	rank := (percentileNumerator*uint64(len(sorted)) +
		percentileDenominator - 1) / percentileDenominator
	if rank == 0 || rank > uint64(len(sorted)) {
		return 0
	}
	return sorted[rank-1]
}

func nearestRankRatio(
	values []Rational,
	percentileNumerator uint64,
	percentileDenominator uint64,
) Rational {
	if len(values) == 0 {
		return Rational{}
	}
	sorted := append([]Rational(nil), values...)
	sort.Slice(sorted, func(left, right int) bool {
		return compareRatio(sorted[left], sorted[right]) < 0
	})
	rank := (percentileNumerator*uint64(len(sorted)) +
		percentileDenominator - 1) / percentileDenominator
	if rank == 0 || rank > uint64(len(sorted)) {
		return Rational{}
	}
	return sorted[rank-1]
}

func compareRatio(left, right Rational) int {
	leftValue := new(big.Int).Mul(
		new(big.Int).SetUint64(left.Numerator),
		new(big.Int).SetUint64(right.Denominator),
	)
	rightValue := new(big.Int).Mul(
		new(big.Int).SetUint64(right.Numerator),
		new(big.Int).SetUint64(left.Denominator),
	)
	return leftValue.Cmp(rightValue)
}

func ratioAtMost(value, limit Rational) bool {
	if value.Denominator == 0 || limit.Denominator == 0 {
		return false
	}
	return compareRatio(value, limit) <= 0
}

func geomeanAtMost(values []Rational, limit Rational) bool {
	if len(values) == 0 || limit.Denominator == 0 {
		return false
	}
	left := big.NewInt(1)
	right := big.NewInt(1)
	for _, value := range values {
		if value.Denominator == 0 {
			return false
		}
		left.Mul(left, new(big.Int).SetUint64(value.Numerator))
		right.Mul(right, new(big.Int).SetUint64(value.Denominator))
	}
	left.Mul(left, new(big.Int).Exp(
		new(big.Int).SetUint64(limit.Denominator),
		big.NewInt(int64(len(values))),
		nil,
	))
	right.Mul(right, new(big.Int).Exp(
		new(big.Int).SetUint64(limit.Numerator),
		big.NewInt(int64(len(values))),
		nil,
	))
	return left.Cmp(right) <= 0
}

func slopeAtMost(values []uint64, limit uint64) bool {
	if len(values) < 2 {
		return false
	}
	n := new(big.Int).SetInt64(int64(len(values)))
	sumX := new(big.Int)
	sumY := new(big.Int)
	sumXY := new(big.Int)
	sumXX := new(big.Int)
	for index, value := range values {
		x := new(big.Int).SetInt64(int64(index + 1))
		y := new(big.Int).SetUint64(value)
		sumX.Add(sumX, x)
		sumY.Add(sumY, y)
		sumXY.Add(sumXY, new(big.Int).Mul(x, y))
		sumXX.Add(sumXX, new(big.Int).Mul(x, x))
	}
	numerator := new(big.Int).Sub(new(big.Int).Mul(n, sumXY), new(big.Int).Mul(sumX, sumY))
	if numerator.Sign() <= 0 {
		return true
	}
	denominator := new(big.Int).Sub(new(big.Int).Mul(n, sumXX), new(big.Int).Mul(sumX, sumX))
	bound := new(big.Int).Mul(denominator, new(big.Int).SetUint64(limit))
	return numerator.Cmp(bound) <= 0
}
