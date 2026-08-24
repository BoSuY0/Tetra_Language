// Package campaignv1 defines the immutable Tetra v1 performance campaign.
// Producers write raw observations. Only the validator computes a verdict.
package campaignv1

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ProfileSchema  = "tetra.performance.profile.linux-x64.v1"
	CampaignSchema = "tetra.performance.campaign.v1"
	VerdictSchema  = "tetra.performance.campaign-verdict.v1"

	ProfileID = "tetra-linux-x64-four-core-v1"

	ImplementationExecuted = "EXECUTED"
	ImplementationMissing  = "MISSING_IMPLEMENTATION_DATA"

	ProcessAccountingWholeCgroupV2 = "WHOLE_CGROUP_V2_TREE"
	PairOrderCounterbalanced       = "AB_BA_ALTERNATING_BASELINE_FIRST_V1"
	NearestRankRule                = "NEAREST_RANK_CEIL_P_TIMES_N_OVER_Q_V1"
	SlopeRule                      = "ORDINARY_LEAST_SQUARES_ROUND_INDEX_V1"
	RationalRule                   = "POSITIVE_INTEGER_CROSS_MULTIPLICATION_V1"

	authorityManifestSHA256 = "555befeb276d1f52afad9fec1c236aca7c04bd0dc351b4f0baa483621e02b492"
	taskSemanticSHA256      = "5c65a1395955065de8ca25c53618dad33908919024f37cf840595eab5028b920"
	proofContractSHA256     = "059dd75ed6240b700387ae31ff37c3796abf11a3d16da05b53917e8acd979ff7"
	runtimeTelemetrySHA256  = "5ae596c4784f72e92890609337c6ce392fe086809243ef73a026ad3da3697d65"
)

var NumericalRowIDs = []string{
	"MC-50", "MC-51", "MC-52", "MC-53",
	"MC-54", "MC-55", "MC-56", "MC-57",
}

var Tier1WorkloadIDs = []string{
	"integer_loops",
	"slice_sum",
	"bounds_check_loops",
	"function_calls",
	"recursion",
	"matrix_multiply",
	"hash_table",
	"allocation",
	"region_island_allocation",
	"json_parse_stringify",
	"http_plaintext_json",
	"postgresql_single_multiple_update",
	"actor_ping_pong",
	"parallel_map_reduce",
	"startup_time",
	"binary_size",
	"compile_time",
}

var ProducerNonClaims = []string{
	"Raw observations do not contain an authoritative verdict.",
	"Environment failure cannot waive a product threshold.",
	"A missing implementation remains RED and is not numerical success.",
}

type Rational struct {
	Numerator   uint64 `json:"numerator"`
	Denominator uint64 `json:"denominator"`
}

type Profile struct {
	Schema      string            `json:"schema"`
	ProfileID   string            `json:"profile_id"`
	Promotable  bool              `json:"promotable"`
	Authority   ProfileAuthority  `json:"authority"`
	Environment EnvironmentPolicy `json:"environment"`
	Calibration CalibrationPolicy `json:"calibration"`
	Campaign    CampaignPolicy    `json:"campaign"`
	Memory      MemoryPolicy      `json:"memory"`
	Rows        []RowContract     `json:"rows"`
	NonClaims   []string          `json:"non_claims"`
}

type ProfileAuthority struct {
	TaskID                  string           `json:"task_id"`
	ImplementationProducer  string           `json:"implementation_producer"`
	NumericalProducerTask   string           `json:"numerical_producer_task"`
	AuthorityManifestPath   string           `json:"authority_manifest_path"`
	AuthorityManifestSHA256 string           `json:"authority_manifest_sha256"`
	TaskSemanticSHA256      string           `json:"task_semantic_sha256"`
	ProofContractSHA256     string           `json:"proof_contract_sha256"`
	DecisionIDs             []string         `json:"decision_ids"`
	Inputs                  []AuthorityInput `json:"inputs"`
}

type AuthorityInput struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type EnvironmentPolicy struct {
	GOOS                 string `json:"goos"`
	GOARCH               string `json:"goarch"`
	PhysicalCores        int    `json:"physical_cores"`
	NUMANodes            int    `json:"numa_nodes"`
	SMTSiblings          string `json:"smt_siblings"`
	CPUIsolation         string `json:"cpu_isolation"`
	Governor             string `json:"governor"`
	Turbo                string `json:"turbo"`
	SwapMaxBytes         uint64 `json:"swap_max_bytes"`
	CgroupVersion        int    `json:"cgroup_version"`
	ProcessAccounting    string `json:"process_accounting"`
	ThermalThrottleLimit uint64 `json:"thermal_throttle_limit"`
}

type CalibrationPolicy struct {
	SampleCount          int      `json:"sample_count"`
	CPUCVLimit           Rational `json:"cpu_cv_limit"`
	MemoryCVLimit        Rational `json:"memory_cv_limit"`
	PrePostDriftLimit    Rational `json:"pre_post_median_drift_limit"`
	RowMADLimit          Rational `json:"row_mad_median_limit"`
	MedianRule           string   `json:"median_rule"`
	ArithmeticRule       string   `json:"arithmetic_rule"`
	CPUWorkBytes         uint64   `json:"cpu_work_bytes"`
	CPUWorkSHA256Rounds  int      `json:"cpu_work_sha256_rounds"`
	MemoryWorkBytes      uint64   `json:"memory_work_bytes"`
	MemoryWorkPageStride uint64   `json:"memory_work_page_stride"`
}

type CampaignPolicy struct {
	Warmups                  int      `json:"warmups"`
	PairedBlocks             int      `json:"paired_blocks"`
	PairOrder                string   `json:"pair_order"`
	PercentileRule           string   `json:"percentile_rule"`
	ArithmeticRule           string   `json:"arithmetic_rule"`
	RowMADLimit              Rational `json:"row_mad_median_limit"`
	SemanticChecksumRequired bool     `json:"semantic_checksum_required"`
}

type OperationTarget struct {
	Kind  string `json:"kind"`
	Count uint64 `json:"count"`
}

type MemoryPolicy struct {
	RuntimeTelemetrySchema       string            `json:"runtime_telemetry_schema"`
	RuntimeTelemetryWireSHA256   string            `json:"runtime_telemetry_wire_sha256"`
	WorkerCount                  int               `json:"worker_count"`
	WorkerIdentityRule           string            `json:"worker_identity_rule"`
	MixedOperationTotal          uint64            `json:"mixed_operation_total"`
	MixedOperations              []OperationTarget `json:"mixed_operations"`
	ChurnRounds                  int               `json:"churn_rounds"`
	OperationsPerRound           uint64            `json:"operations_per_round"`
	SlopeRule                    string            `json:"rss_slope_rule"`
	RSSSlopeBytesPerRoundLimit   uint64            `json:"rss_slope_bytes_per_round_limit"`
	LastRoundSpreadCount         int               `json:"last_round_spread_count"`
	WarmRSSSpreadAbsoluteBytes   uint64            `json:"warm_rss_spread_absolute_bytes"`
	WarmRSSSpreadRelativeLimit   Rational          `json:"warm_rss_spread_relative_limit"`
	PostTrimRSSDeltaBytesLimit   uint64            `json:"post_trim_rss_delta_bytes_limit"`
	PostTrimMappingDeltaLimit    uint64            `json:"post_trim_mapping_delta_limit"`
	MacroMedianGeomeanLimit      Rational          `json:"macro_median_geomean_limit"`
	Tier1PerWorkloadLimit        Rational          `json:"tier1_per_workload_limit"`
	TelemetryMedianOverheadLimit Rational          `json:"telemetry_median_overhead_limit"`
	CompilerMedianRSSLimit       Rational          `json:"compiler_median_rss_limit"`
	CompilerFreshProcesses       int               `json:"compiler_fresh_processes"`
	Tier1Workloads               []string          `json:"tier1_workloads"`
}

type RowContract struct {
	ID           string `json:"id"`
	ProducerTask string `json:"producer_task"`
	Producer     string `json:"producer"`
	Validator    string `json:"validator"`
	Requirement  string `json:"requirement"`
}

type Campaign struct {
	Schema                    string                 `json:"schema"`
	CampaignID                string                 `json:"campaign_id"`
	ProfileSHA256             string                 `json:"profile_sha256"`
	ImplementationState       string                 `json:"implementation_state"`
	MissingImplementationData []string               `json:"missing_implementation_data"`
	Source                    SourceBinding          `json:"source"`
	Bindings                  CampaignBindings       `json:"bindings"`
	Environment               EnvironmentObservation `json:"environment"`
	Calibration               CalibrationPair        `json:"calibration"`
	Memory                    MemoryObservation      `json:"memory"`
	Performance               PerformanceObservation `json:"performance"`
	RawArtifacts              []ArtifactBinding      `json:"raw_artifacts"`
	ProducerNonClaims         []string               `json:"producer_nonclaims"`
}

type SourceBinding struct {
	GitCommit  string `json:"git_commit"`
	TreeSHA256 string `json:"tree_sha256"`
	Clean      bool   `json:"clean"`
}

type CampaignBindings struct {
	ProducerSHA256  string `json:"producer_sha256"`
	ValidatorSHA256 string `json:"validator_sha256"`
	SchemaSHA256    string `json:"schema_sha256"`
	ProfileSHA256   string `json:"profile_sha256"`
	WorkloadSHA256  string `json:"workload_sha256"`
	ThresholdSHA256 string `json:"threshold_sha256"`
	ABISHA256       string `json:"abi_sha256"`
	RuntimeSHA256   string `json:"runtime_sha256"`
	BaselineSHA256  string `json:"baseline_sha256"`
}

type EnvironmentObservation struct {
	CgroupPath           string   `json:"cgroup_path"`
	CPUIsolation         string   `json:"cpu_isolation"`
	CPUSet               []uint32 `json:"cpu_set"`
	PhysicalCoreIDs      []string `json:"physical_core_ids"`
	NUMANodes            int      `json:"numa_nodes"`
	SMTSiblingsExcluded  bool     `json:"smt_siblings_excluded"`
	Governor             string   `json:"governor"`
	Turbo                string   `json:"turbo"`
	SwapMaxBytes         uint64   `json:"swap_max_bytes"`
	ThermalThrottleCount uint64   `json:"thermal_throttle_count"`
	ProcessAccounting    string   `json:"process_accounting"`
}

type CalibrationPair struct {
	Pre  CalibrationObservation `json:"pre"`
	Post CalibrationObservation `json:"post"`
}

type CalibrationObservation struct {
	Phase                string   `json:"phase"`
	CPUSamplesNS         []uint64 `json:"cpu_samples_ns"`
	MemorySamplesNS      []uint64 `json:"memory_samples_ns"`
	ThermalThrottleCount uint64   `json:"thermal_throttle_count"`
	CgroupThrottledUSec  uint64   `json:"cgroup_throttled_usec"`
}

type CalibrationArtifact struct {
	Schema        string                 `json:"schema"`
	ProfileSHA256 string                 `json:"profile_sha256"`
	Environment   EnvironmentObservation `json:"environment"`
	Observation   CalibrationObservation `json:"observation"`
}

type MemoryObservation struct {
	WorkerTLSIDs         []uint64        `json:"worker_tls_ids"`
	WorkerTIDs           []int           `json:"worker_tids"`
	MixedOperations      OperationCounts `json:"mixed_operations"`
	WarmRSSBytes         uint64          `json:"warm_rss_bytes"`
	IdleRSSBytes         uint64          `json:"idle_rss_bytes"`
	IdleMappingCount     uint64          `json:"idle_mapping_count"`
	Rounds               []MemoryRound   `json:"rounds"`
	ZeroAfterTrim        ZeroCounters    `json:"zero_after_trim"`
	PostTrimRSSBytes     uint64          `json:"post_trim_rss_bytes"`
	PostTrimMappingCount uint64          `json:"post_trim_mapping_count"`
}

type OperationCounts struct {
	Allocate         uint64 `json:"allocate"`
	LocalFree        uint64 `json:"local_free"`
	RemoteFree       uint64 `json:"remote_free"`
	DomainMove       uint64 `json:"domain_move"`
	ReleaseGraphDrop uint64 `json:"release_graph_drop"`
}

type MemoryRound struct {
	Index                     int    `json:"index"`
	Operations                uint64 `json:"operations"`
	CgroupProcessTreeRSSBytes uint64 `json:"cgroup_process_tree_rss_bytes"`
	CgroupMemoryCurrentBytes  uint64 `json:"cgroup_memory_current_bytes"`
	CgroupMappingCount        uint64 `json:"cgroup_mapping_count"`
}

type ZeroCounters struct {
	LiveBytes           uint64 `json:"live_bytes"`
	RemotePendingBytes  uint64 `json:"remote_pending_bytes"`
	CommittedEmptyBytes uint64 `json:"committed_empty_bytes"`
	CachedBytes         uint64 `json:"cached_bytes"`
}

type PerformanceObservation struct {
	MacroRows   []PairedRow            `json:"macro_rows"`
	Telemetry   PairedRow              `json:"telemetry"`
	CompilerRSS CompilerRSSObservation `json:"compiler_rss"`
}

type PairedRow struct {
	WorkloadID string        `json:"workload_id"`
	Blocks     []PairedBlock `json:"blocks"`
}

type PairedBlock struct {
	Index             int    `json:"index"`
	First             string `json:"first"`
	BaselineValue     uint64 `json:"baseline_value"`
	CandidateValue    uint64 `json:"candidate_value"`
	BaselineChecksum  string `json:"baseline_checksum"`
	CandidateChecksum string `json:"candidate_checksum"`
}

type CompilerRSSObservation struct {
	BaselineBytes       []uint64 `json:"baseline_bytes"`
	CandidateBytes      []uint64 `json:"candidate_bytes"`
	BaselineProcessIDs  []string `json:"baseline_process_ids"`
	CandidateProcessIDs []string `json:"candidate_process_ids"`
}

type ArtifactBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type Verdict struct {
	Schema        string       `json:"schema"`
	Status        string       `json:"status"`
	ProfileSHA256 string       `json:"profile_sha256"`
	Rows          []RowVerdict `json:"rows"`
	NonClaims     []string     `json:"non_claims"`
}

type RowVerdict struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

func LoadProfile(path string) (Profile, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Profile{}, nil, err
	}
	profile, err := DecodeProfile(raw)
	return profile, raw, err
}

func DecodeProfile(raw []byte) (Profile, error) {
	var profile Profile
	if err := strictjson.Decode(raw, &profile, strictjson.DefaultLimits()); err != nil {
		return Profile{}, fmt.Errorf("performance profile JSON: %w", err)
	}
	if err := ValidateProfile(profile); err != nil {
		return Profile{}, err
	}
	return profile, nil
}

func DecodeCampaign(raw []byte) (Campaign, error) {
	if err := validateCampaignShape(raw); err != nil {
		return Campaign{}, err
	}
	var campaign Campaign
	if err := strictjson.Decode(raw, &campaign, strictjson.DefaultLimits()); err != nil {
		return Campaign{}, fmt.Errorf("performance campaign JSON: %w", err)
	}
	return campaign, nil
}

func DecodeCalibrationArtifact(raw []byte) (CalibrationArtifact, error) {
	var artifact CalibrationArtifact
	if err := strictjson.Decode(raw, &artifact, strictjson.DefaultLimits()); err != nil {
		return CalibrationArtifact{}, fmt.Errorf("performance calibration JSON: %w", err)
	}
	if artifact.Schema != "tetra.performance.calibration.v1" ||
		!isSHA256(artifact.ProfileSHA256, false) {
		return CalibrationArtifact{}, fmt.Errorf("performance calibration identity mismatch")
	}
	return artifact, nil
}

func MarshalCanonical(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, 64<<20)
	if err != nil {
		return nil, err
	}
	return append(canonicalRaw, '\n'), nil
}

func ExactSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func ValidateProfile(profile Profile) error {
	if profile.Schema != ProfileSchema || profile.ProfileID != ProfileID || profile.Promotable {
		return fmt.Errorf("performance profile identity mismatch")
	}
	authority := profile.Authority
	if authority.TaskID != "V1-026" ||
		authority.ImplementationProducer != "V1-026.implementation_producer.0" ||
		authority.NumericalProducerTask != "V1-045" ||
		authority.AuthorityManifestPath != "docs/contracts/release/v1-authority-manifest.v66.json" ||
		authority.AuthorityManifestSHA256 != authorityManifestSHA256 ||
		authority.TaskSemanticSHA256 != taskSemanticSHA256 ||
		authority.ProofContractSHA256 != proofContractSHA256 {
		return fmt.Errorf("performance profile authority mismatch")
	}
	if !equalStrings(authority.DecisionIDs, []string{
		"TD-003", "TD-003-S", "TD-004", "TD-009", "TD-012",
	}) {
		return fmt.Errorf("performance profile decision set mismatch")
	}
	if err := validateAuthorityInputs(authority.Inputs); err != nil {
		return err
	}
	environment := profile.Environment
	if environment.GOOS != "linux" || environment.GOARCH != "amd64" ||
		environment.PhysicalCores != 4 || environment.NUMANodes != 1 ||
		environment.SMTSiblings != "EXCLUDED" || environment.CPUIsolation != "REQUIRED" ||
		environment.Governor != "performance" || environment.Turbo != "disabled" ||
		environment.SwapMaxBytes != 0 || environment.CgroupVersion != 2 ||
		environment.ProcessAccounting != ProcessAccountingWholeCgroupV2 ||
		environment.ThermalThrottleLimit != 0 {
		return fmt.Errorf("performance profile environment policy mismatch")
	}
	calibration := profile.Calibration
	if calibration.SampleCount != 10 || calibration.CPUCVLimit != (Rational{3, 100}) ||
		calibration.MemoryCVLimit != (Rational{5, 100}) ||
		calibration.PrePostDriftLimit != (Rational{3, 100}) ||
		calibration.RowMADLimit != (Rational{5, 100}) ||
		calibration.MedianRule != NearestRankRule ||
		calibration.ArithmeticRule != RationalRule ||
		calibration.CPUWorkBytes != 16<<20 || calibration.CPUWorkSHA256Rounds != 8 ||
		calibration.MemoryWorkBytes != 64<<20 || calibration.MemoryWorkPageStride != 4096 {
		return fmt.Errorf("performance profile calibration policy mismatch")
	}
	campaign := profile.Campaign
	if campaign.Warmups != 3 || campaign.PairedBlocks != 30 ||
		campaign.PairOrder != PairOrderCounterbalanced ||
		campaign.PercentileRule != NearestRankRule || campaign.ArithmeticRule != RationalRule ||
		campaign.RowMADLimit != (Rational{5, 100}) || !campaign.SemanticChecksumRequired {
		return fmt.Errorf("performance profile campaign policy mismatch")
	}
	memory := profile.Memory
	if memory.RuntimeTelemetrySchema != "tetra.runtime.memory.v4" ||
		memory.RuntimeTelemetryWireSHA256 != runtimeTelemetrySHA256 ||
		memory.WorkerCount != 4 || memory.WorkerIdentityRule != "FOUR_DISTINCT_NONZERO_TLS_IDS" ||
		memory.MixedOperationTotal != 10_000_000 ||
		memory.ChurnRounds != 20 || memory.OperationsPerRound != 1_000_000 ||
		memory.SlopeRule != SlopeRule || memory.RSSSlopeBytesPerRoundLimit != 256<<10 ||
		memory.LastRoundSpreadCount != 10 || memory.WarmRSSSpreadAbsoluteBytes != 8<<20 ||
		memory.WarmRSSSpreadRelativeLimit != (Rational{5, 100}) ||
		memory.PostTrimRSSDeltaBytesLimit != 8<<20 || memory.PostTrimMappingDeltaLimit != 8 ||
		memory.MacroMedianGeomeanLimit != (Rational{11, 10}) ||
		memory.Tier1PerWorkloadLimit != (Rational{23, 20}) ||
		memory.TelemetryMedianOverheadLimit != (Rational{21, 20}) ||
		memory.CompilerMedianRSSLimit != (Rational{11, 10}) ||
		memory.CompilerFreshProcesses != 5 ||
		!equalStrings(memory.Tier1Workloads, Tier1WorkloadIDs) {
		return fmt.Errorf("performance profile Memory policy mismatch")
	}
	wantOperations := []OperationTarget{
		{Kind: "allocate", Count: 4_000_000},
		{Kind: "local_free", Count: 2_000_000},
		{Kind: "remote_free", Count: 2_000_000},
		{Kind: "domain_move", Count: 1_000_000},
		{Kind: "release_graph_drop", Count: 1_000_000},
	}
	if len(memory.MixedOperations) != len(wantOperations) {
		return fmt.Errorf("performance profile mixed operation set mismatch")
	}
	for index := range wantOperations {
		if memory.MixedOperations[index] != wantOperations[index] {
			return fmt.Errorf("performance profile mixed operation %d mismatch", index)
		}
	}
	if err := validateRows(profile.Rows); err != nil {
		return err
	}
	if !equalStrings(profile.NonClaims, []string{
		"Methodology only; no numerical Memory pass is claimed.",
		"Calibration or environment failure cannot waive a product threshold.",
		"Producer output contains raw observations and no authoritative verdict.",
	}) {
		return fmt.Errorf("performance profile non-claims mismatch")
	}
	return nil
}

func validateAuthorityInputs(inputs []AuthorityInput) error {
	want := []AuthorityInput{
		{
			Path:   "docs/contracts/release/v1-roadmap-task-graph.v66.json",
			SHA256: "4cea8756e160746a45d4a54357b45a0e82af0da444a6df7a84859042384672a9",
		},
		{
			Path:   "docs/contracts/release/v1-roadmap-task-io.v66.json",
			SHA256: "69d79fdf1a80b2be0749ac17d9774603cf9ef61e04541e56d57f5fe8ae24a29b",
		},
		{
			Path:   "docs/contracts/release/v1-roadmap-proof-modules.v66.json",
			SHA256: "8be70ebfba99065a5aee9a5dc4428df187c5082b41c2adc7767e64ab9fe5b60d",
		},
		{
			Path:   "docs/contracts/release/v1-roadmap-proof-cases.v66.json",
			SHA256: "513ae30a02ab24a64f14fab555bdcc2be73907fc49c9c44a682750a4c8afb421",
		},
		{
			Path:   "docs/contracts/release/v1-roadmap-evidence-contracts.v65.json",
			SHA256: "0d12b30fb6e94698c71530ea15d5a4fb3cf150bd41f2a6dda761247a009bf14d",
		},
		{
			Path:   "docs/contracts/memory/memory-closure-ledger.v2.json",
			SHA256: "2201e785dfcfa346cdb54e1d90af8d3d85dcc3dc51e723600020b9efda72dd5e",
		},
		{
			Path:   "docs/release/v1_0/technical_decision_ledger.md",
			SHA256: "a871f366a091a52b7ff3fde4416b0ca715f9e02a15e985966b0faec68902139c",
		},
		{
			Path:   "docs/plans/2026-07-09-memory-closure-v2-implementation-plan.md",
			SHA256: "7c40ded278b40226c2ad2c469b6c23b9b7b5ec5f1d54c5a220316bf5d93f2c85",
		},
	}
	if len(inputs) != len(want) {
		return fmt.Errorf("performance profile authority input set mismatch")
	}
	for index := range want {
		if inputs[index] != want[index] || !isSHA256(inputs[index].SHA256, true) {
			return fmt.Errorf("performance profile authority input %d mismatch", index)
		}
	}
	return nil
}

func validateRows(rows []RowContract) error {
	if len(rows) != len(NumericalRowIDs) {
		return fmt.Errorf("performance profile numerical row set mismatch")
	}
	requirements := []string{
		"four simultaneous Kernel worker identities",
		"ten million mixed allocator operations",
		"twenty million-operation churn rounds",
		"resident-memory slope bound",
		"warm resident-memory spread bound",
		"drain and trim zero live or cached bytes",
		"post-trim RSS and mapping bound",
		"macro telemetry and compiler overhead budgets",
	}
	for index, row := range rows {
		if row.ID != NumericalRowIDs[index] || row.ProducerTask != "V1-045" ||
			row.Producer != "tools/cmd/measure-memory-closure-v2" ||
			row.Validator != "tools/cmd/validate-performance-campaign" ||
			row.Requirement != requirements[index] {
			return fmt.Errorf("performance profile numerical row %d mismatch", index)
		}
	}
	return nil
}

func validateCampaignShape(raw []byte) error {
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("performance campaign JSON: %w", err)
	}
	var top map[string]json.RawMessage
	if err := strictjson.DecodeExtensible(raw, &top, strictjson.DefaultLimits()); err != nil {
		return err
	}
	if err := requireKeys(top, []string{
		"bindings", "calibration", "campaign_id", "environment", "implementation_state",
		"memory", "missing_implementation_data", "performance", "producer_nonclaims",
		"profile_sha256", "raw_artifacts", "schema", "source",
	}, "campaign"); err != nil {
		return err
	}
	objects := []struct {
		name string
		raw  json.RawMessage
		keys []string
	}{
		{"source", top["source"], []string{"clean", "git_commit", "tree_sha256"}},
		{
			"bindings",
			top["bindings"],
			[]string{
				"abi_sha256", "baseline_sha256", "producer_sha256",
				"profile_sha256", "runtime_sha256", "schema_sha256",
				"threshold_sha256", "validator_sha256", "workload_sha256",
			},
		},
		{
			"environment",
			top["environment"],
			[]string{
				"cgroup_path", "cpu_isolation", "cpu_set", "governor", "numa_nodes",
				"physical_core_ids", "process_accounting",
				"smt_siblings_excluded", "swap_max_bytes",
				"thermal_throttle_count", "turbo",
			},
		},
		{"calibration", top["calibration"], []string{"post", "pre"}},
		{
			"memory",
			top["memory"],
			[]string{
				"idle_mapping_count", "idle_rss_bytes", "mixed_operations",
				"post_trim_mapping_count", "post_trim_rss_bytes", "rounds",
				"warm_rss_bytes", "worker_tids", "worker_tls_ids", "zero_after_trim",
			},
		},
		{"performance", top["performance"], []string{"compiler_rss", "macro_rows", "telemetry"}},
	}
	for _, object := range objects {
		var value map[string]json.RawMessage
		if err := strictjson.DecodeExtensible(
			object.raw, &value, strictjson.DefaultLimits(),
		); err != nil {
			return fmt.Errorf("performance campaign %s is not an object", object.name)
		}
		if err := requireKeys(value, object.keys, object.name); err != nil {
			return err
		}
	}
	var calibration map[string]json.RawMessage
	if err := strictjson.DecodeExtensible(
		top["calibration"], &calibration, strictjson.DefaultLimits(),
	); err != nil {
		return fmt.Errorf("performance campaign calibration is not an object: %w", err)
	}
	for _, phase := range []string{"pre", "post"} {
		var value map[string]json.RawMessage
		if err := strictjson.DecodeExtensible(
			calibration[phase], &value, strictjson.DefaultLimits(),
		); err != nil {
			return fmt.Errorf("performance campaign calibration.%s is not an object", phase)
		}
		keys := []string{
			"cgroup_throttled_usec",
			"cpu_samples_ns",
			"memory_samples_ns",
			"phase",
			"thermal_throttle_count",
		}
		if err := requireKeys(value, keys, "calibration."+phase); err != nil {
			return err
		}
	}
	var memory map[string]json.RawMessage
	if err := strictjson.DecodeExtensible(
		top["memory"], &memory, strictjson.DefaultLimits(),
	); err != nil {
		return fmt.Errorf("performance campaign memory is not an object: %w", err)
	}
	for name, keys := range map[string][]string{
		"mixed_operations": {
			"allocate", "domain_move", "local_free", "release_graph_drop", "remote_free",
		},
		"zero_after_trim": {
			"cached_bytes", "committed_empty_bytes", "live_bytes", "remote_pending_bytes",
		},
	} {
		var value map[string]json.RawMessage
		if err := strictjson.DecodeExtensible(
			memory[name], &value, strictjson.DefaultLimits(),
		); err != nil {
			return fmt.Errorf("performance campaign memory.%s is not an object", name)
		}
		if err := requireKeys(value, keys, "memory."+name); err != nil {
			return err
		}
	}
	return nil
}

func requireKeys(value map[string]json.RawMessage, want []string, name string) error {
	got := make([]string, 0, len(value))
	for key := range value {
		got = append(got, key)
	}
	sort.Strings(got)
	want = append([]string(nil), want...)
	sort.Strings(want)
	if !equalStrings(got, want) {
		return fmt.Errorf(
			"performance campaign %s fields = %s, want %s",
			name,
			strings.Join(got, ","),
			strings.Join(want, ","),
		)
	}
	return nil
}

func isSHA256(value string, allowZero bool) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	if _, err := hex.DecodeString(value); err != nil {
		return false
	}
	return allowZero || value != strings.Repeat("0", 64)
}

func equalStrings(left, right []string) bool {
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
