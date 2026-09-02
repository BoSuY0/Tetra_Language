// Package actorv1 defines the P20 Actor parity campaign contract.
// Producers emit observations only. This package owns the independent verdict.
package actorv1

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

const (
	ProfileSchema = "tetra.performance.actor-parity-profile.v1"
	ProfileID     = "P20_ACTOR_PARITY_LINUX_X64_V1"
	CampaignKind  = "ACTOR_PARITY_V1"
	VerdictSchema = "tetra.performance.actor-parity-validation-receipt.v1"

	CampaignSchemaPath = "docs/contracts/benchmarks/actor-parity-campaign.v1.schema.json"
	FixtureProfilePath = "docs/contracts/benchmarks/actor-parity.v1.json"

	// Updated only when the reviewed schema bytes change.
	CampaignSchemaSHA256 = "4d3613a063ef064335714371671b9a3ca53f086eb0a5ad6f196c0a7fd0ec6e94"
	FixtureProfileSHA256 = "8dd84eeb94af7b287338cdae8e4ed91bb44f5f04fe335e3b56e97c35a597e4dc"

	ProductionMTLSImplementation = "TETRA_ACTOR_BROKER_MTLS_V1"
	OrderRule                    = "SIX_PERMUTATION_COUNTERBALANCE_REPEAT_FIVE_V1"
)

var LanguageIDs = []string{"c", "rust", "tetra"}

var ProducerNonClaims = []string{
	"Raw observations do not contain an authoritative verdict.",
	"Fixture models cannot satisfy a production Actor or mTLS row.",
	"Calibration or environment failure cannot waive a product threshold.",
	"No general C, Rust, or Tetra performance claim is made.",
}

var ReceiptNonClaims = []string{
	"The receipt validates only the exact P20 profile and bound raw campaign.",
	"The receipt does not replace implementation output or external release approval.",
}

type Profile struct {
	Schema               string                       `json:"schema"`
	ProfileID            string                       `json:"profile_id"`
	Promotable           bool                         `json:"promotable"`
	Authority            AuthorityBinding             `json:"authority"`
	CampaignSchemaPath   string                       `json:"campaign_schema_path"`
	CampaignSchemaSHA256 string                       `json:"campaign_schema_sha256"`
	FixtureProfilePath   string                       `json:"fixture_profile_path"`
	FixtureProfileSHA256 string                       `json:"fixture_profile_sha256"`
	Environment          campaignv1.EnvironmentPolicy `json:"environment"`
	Calibration          campaignv1.CalibrationPolicy `json:"calibration"`
	Campaign             CampaignPolicy               `json:"campaign"`
	HistogramBoundsNS    []uint64                     `json:"histogram_upper_bounds_ns"`
	Workloads            []WorkloadPolicy             `json:"workloads"`
	NonClaims            []string                     `json:"non_claims"`
}

type AuthorityBinding struct {
	PredecessorManifestPath   string           `json:"predecessor_manifest_path"`
	PredecessorManifestSHA256 string           `json:"predecessor_manifest_sha256"`
	DecisionIDs               []string         `json:"decision_ids"`
	Inputs                    []AuthorityInput `json:"inputs"`
}

type AuthorityInput struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type CampaignPolicy struct {
	Warmups           int        `json:"warmups"`
	PairedBlocks      int        `json:"paired_blocks"`
	BaselineLanguages []string   `json:"baseline_languages"`
	CandidateLanguage string     `json:"candidate_language"`
	OrderRule         string     `json:"order_rule"`
	OrderSchedule     [][]string `json:"order_schedule"`
	PercentileRule    string     `json:"percentile_rule"`
	ArithmeticRule    string     `json:"arithmetic_rule"`
}

type WorkloadPolicy struct {
	ID                         string              `json:"id"`
	MeasuredEvents             uint64              `json:"measured_events"`
	InternalWarmupEvents       uint64              `json:"internal_warmup_events"`
	PayloadBytes               uint64              `json:"payload_bytes"`
	ExpectedChecksumSHA256     string              `json:"expected_checksum_sha256"`
	ExpectedTranscriptSHA256   string              `json:"expected_transcript_sha256"`
	ThroughputFloor            campaignv1.Rational `json:"throughput_floor"`
	P99Ceiling                 campaignv1.Rational `json:"p99_ceiling"`
	LatencyRequired            bool                `json:"latency_required"`
	DedupRequired              bool                `json:"dedup_required"`
	SameImplementationRequired bool                `json:"same_implementation_required"`
	ProductionImplementation   string              `json:"production_implementation"`
}

type Campaign struct {
	Schema            string                            `json:"schema"`
	CampaignKind      string                            `json:"campaign_kind"`
	CampaignID        string                            `json:"campaign_id"`
	ProfileSHA256     string                            `json:"profile_sha256"`
	Source            campaignv1.SourceBinding          `json:"source"`
	Bindings          Bindings                          `json:"bindings"`
	Environment       campaignv1.EnvironmentObservation `json:"environment"`
	Calibration       campaignv1.CalibrationPair        `json:"calibration"`
	Workloads         []WorkloadObservation             `json:"workloads"`
	RawArtifacts      []campaignv1.ArtifactBinding      `json:"raw_artifacts"`
	ProducerNonClaims []string                          `json:"producer_nonclaims"`
}

type Bindings struct {
	ProducerSHA256         string `json:"producer_sha256"`
	ValidatorSHA256        string `json:"validator_sha256"`
	SchemaSHA256           string `json:"schema_sha256"`
	ProfileSHA256          string `json:"profile_sha256"`
	FixtureProfileSHA256   string `json:"fixture_profile_sha256"`
	WorkloadPlanSHA256     string `json:"workload_plan_sha256"`
	ABISHA256              string `json:"abi_sha256"`
	RuntimeSHA256          string `json:"runtime_sha256"`
	BrokerDeploymentSHA256 string `json:"broker_deployment_sha256"`
	SchedulerSHA256        string `json:"scheduler_sha256"`
	BaselineSHA256         string `json:"baseline_sha256"`
}

type WorkloadObservation struct {
	ID      string  `json:"id"`
	Warmups []Block `json:"warmups"`
	Blocks  []Block `json:"blocks"`
}

type Block struct {
	Index int              `json:"index"`
	Order []string         `json:"order"`
	Runs  []RunObservation `json:"runs"`
}

type RunObservation struct {
	Language                 string    `json:"language"`
	ChecksumSHA256           string    `json:"checksum_sha256"`
	TranscriptSHA256         string    `json:"transcript_sha256"`
	EventCount               uint64    `json:"event_count"`
	PayloadBytes             uint64    `json:"payload_bytes"`
	InternalWarmupEvents     uint64    `json:"internal_warmup_events"`
	ElapsedNS                uint64    `json:"elapsed_ns"`
	ImplementationID         string    `json:"implementation_id"`
	ImplementationSHA256     string    `json:"implementation_sha256"`
	DedupEnabled             bool      `json:"dedup_enabled"`
	DedupCommittedEventCount uint64    `json:"dedup_committed_event_count"`
	LatencyHistogram         Histogram `json:"latency_histogram"`
}

type Histogram struct {
	UpperBoundsNS []uint64 `json:"upper_bounds_ns"`
	Counts        []uint64 `json:"counts"`
}

type Receipt struct {
	Schema               string       `json:"schema"`
	Status               string       `json:"status"`
	CampaignSHA256       string       `json:"campaign_sha256"`
	ProfileSHA256        string       `json:"profile_sha256"`
	ContractSHA256       string       `json:"contract_sha256"`
	ProducerSHA256       string       `json:"producer_sha256"`
	ValidatorSHA256      string       `json:"validator_sha256"`
	RawArtifactSetSHA256 string       `json:"raw_artifact_set_sha256"`
	Rows                 []ReceiptRow `json:"rows"`
	NonClaims            []string     `json:"non_claims"`
}

type ReceiptRow struct {
	WorkloadID                 string `json:"workload_id"`
	BaselineLanguage           string `json:"baseline_language"`
	CandidateLanguage          string `json:"candidate_language"`
	State                      string `json:"state"`
	Reason                     string `json:"reason"`
	ThroughputRatioNumerator   uint64 `json:"throughput_ratio_numerator"`
	ThroughputRatioDenominator uint64 `json:"throughput_ratio_denominator"`
	BaselineP99NS              uint64 `json:"baseline_p99_ns"`
	CandidateP99NS             uint64 `json:"candidate_p99_ns"`
}

func LoadProfile(path string) (Profile, []byte, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return Profile{}, nil, err
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return Profile{}, nil, err
	}
	profile, err := DecodeProfile(raw)
	if err != nil {
		return Profile{}, nil, err
	}
	root, err := findRepositoryRoot(filepath.Dir(absolute))
	if err != nil {
		return Profile{}, nil, err
	}
	if err := validateProfileFiles(root, profile); err != nil {
		return Profile{}, nil, err
	}
	return profile, raw, nil
}

func validateProfileFiles(root string, profile Profile) error {
	bindings := []AuthorityInput{
		{Path: profile.CampaignSchemaPath, SHA256: profile.CampaignSchemaSHA256},
		{Path: profile.FixtureProfilePath, SHA256: profile.FixtureProfileSHA256},
		{
			Path:   profile.Authority.PredecessorManifestPath,
			SHA256: profile.Authority.PredecessorManifestSHA256,
		},
	}
	bindings = append(bindings, profile.Authority.Inputs...)
	seen := map[string]bool{}
	for _, binding := range bindings {
		if seen[binding.Path] {
			continue
		}
		seen[binding.Path] = true
		path := filepath.Join(root, filepath.FromSlash(binding.Path))
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("actor parity authority input is not a regular file: %s", binding.Path)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		digest := sha256.Sum256(raw)
		if hex.EncodeToString(digest[:]) != binding.SHA256 {
			return fmt.Errorf("actor parity authority input digest mismatch: %s", binding.Path)
		}
	}
	return nil
}

func findRepositoryRoot(start string) (string, error) {
	current := start
	for {
		if info, err := os.Stat(filepath.Join(current, "go.mod")); err == nil && info.Mode().IsRegular() {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("actor parity repository root is unavailable")
		}
		current = parent
	}
}

func DecodeProfile(raw []byte) (Profile, error) {
	var profile Profile
	if err := strictjson.Decode(raw, &profile, strictjson.DefaultLimits()); err != nil {
		return Profile{}, fmt.Errorf("actor parity profile JSON: %w", err)
	}
	if err := ValidateProfile(profile); err != nil {
		return Profile{}, err
	}
	return profile, nil
}

func DecodeCampaign(raw []byte) (Campaign, error) {
	var campaign Campaign
	if err := strictjson.Decode(raw, &campaign, strictjson.DefaultLimits()); err != nil {
		return Campaign{}, fmt.Errorf("actor parity campaign JSON: %w", err)
	}
	if campaign.Schema != campaignv1.CampaignSchema || campaign.CampaignKind != CampaignKind {
		return Campaign{}, fmt.Errorf("actor parity campaign identity mismatch")
	}
	return campaign, nil
}

func MarshalCanonical(value any) ([]byte, error) {
	return campaignv1.MarshalCanonical(value)
}

func ExactSHA256(raw []byte) string {
	return campaignv1.ExactSHA256(raw)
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

func isSHA256(value string) bool {
	if len(value) != 64 || value == strings.Repeat("0", 64) {
		return false
	}
	for _, char := range value {
		if !strings.ContainsRune("0123456789abcdef", char) {
			return false
		}
	}
	return true
}
