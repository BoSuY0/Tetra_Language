package actorv1

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

func TestActorCampaignJSONSchemaCompilesOffline(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", CampaignSchemaPath)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var schema any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	if err := compiler.AddResource("urn:tetra:actor-parity-campaign:v1", schema); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Compile("urn:tetra:actor-parity-campaign:v1"); err != nil {
		t.Fatal(err)
	}
}

func TestActorCampaignAcceptsFrozenBoundaries(t *testing.T) {
	profile, profileRaw := loadRepositoryProfile(t)
	campaign := validCampaign(profile, profileRaw)
	raw := mustCanonical(t, campaign)
	receipt, err := ValidateCampaign(profile, profileRaw, raw, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "PASS" || len(receipt.Rows) != 6 {
		t.Fatalf("receipt = %+v", receipt)
	}
}

func TestActorCampaignRejectsMethodologyShortcuts(t *testing.T) {
	profile, profileRaw := loadRepositoryProfile(t)
	tests := []struct {
		name string
		edit func(*Campaign)
		want string
	}{
		{
			name: "twenty nine blocks",
			edit: func(c *Campaign) { c.Workloads[0].Blocks = c.Workloads[0].Blocks[:29] },
			want: "campaign shape",
		},
		{
			name: "wrong counterbalance",
			edit: func(c *Campaign) { c.Workloads[0].Blocks[0].Order[0] = "tetra" },
			want: "counterbalanced",
		},
		{
			name: "unequal checksum",
			edit: func(c *Campaign) {
				c.Workloads[1].Blocks[0].Runs[0].ChecksumSHA256 = strings.Repeat("9", 64)
			},
			want: "semantics",
		},
		{
			name: "short latency corpus",
			edit: func(c *Campaign) {
				c.Workloads[1].Blocks[0].Runs[0].LatencyHistogram.Counts[3]--
			},
			want: "required events",
		},
		{
			name: "dedup disabled",
			edit: func(c *Campaign) { c.Workloads[2].Blocks[0].Runs[0].DedupEnabled = false },
			want: "preserve dedup",
		},
		{
			name: "different mtls implementation",
			edit: func(c *Campaign) {
				c.Workloads[2].Blocks[0].Runs[0].ImplementationSHA256 = strings.Repeat("8", 64)
			},
			want: "runtime identity",
		},
		{
			name: "missing broker deployment binding",
			edit: func(c *Campaign) {
				c.RawArtifacts = append(c.RawArtifacts[:3], c.RawArtifacts[4:]...)
			},
			want: "actor-broker-deployment",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			campaign := validCampaign(profile, profileRaw)
			test.edit(&campaign)
			raw := mustCanonical(t, campaign)
			if _, err := ValidateCampaign(profile, profileRaw, raw, campaign); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("shortcut was accepted: %v", err)
			}
		})
	}
}

func TestActorCampaignComputesThresholdFailuresIndependently(t *testing.T) {
	profile, profileRaw := loadRepositoryProfile(t)
	campaign := validCampaign(profile, profileRaw)
	for index := range campaign.Workloads[0].Blocks {
		run := runPointer(&campaign.Workloads[0].Blocks[index], "tetra")
		run.ElapsedNS = 2_000
	}
	raw := mustCanonical(t, campaign)
	receipt, err := ValidateCampaign(profile, profileRaw, raw, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "FAIL" ||
		rowReason(receipt, "compute", "c", "tetra") != "THROUGHPUT_FLOOR_NOT_MET" {
		t.Fatalf("throughput failure = %+v", receipt)
	}

	campaign = validCampaign(profile, profileRaw)
	for index := range campaign.Workloads[0].Blocks {
		runPointer(&campaign.Workloads[0].Blocks[index], "c").ElapsedNS = 2_000
		runPointer(&campaign.Workloads[0].Blocks[index], "rust").ElapsedNS = 1_000
		runPointer(&campaign.Workloads[0].Blocks[index], "tetra").ElapsedNS = 1_500
	}
	raw = mustCanonical(t, campaign)
	receipt, err = ValidateCampaign(profile, profileRaw, raw, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if rowReason(receipt, "compute", "c", "tetra") != "THRESHOLDS_SATISFIED" ||
		rowReason(receipt, "compute", "rust", "tetra") != "THROUGHPUT_FLOOR_NOT_MET" {
		t.Fatalf("Rust baseline was not enforced: %+v", receipt)
	}

	campaign = validCampaign(profile, profileRaw)
	for index := range campaign.Workloads[1].Blocks {
		run := runPointer(&campaign.Workloads[1].Blocks[index], "tetra")
		run.LatencyHistogram.Counts = histogramCounts(
			campaign.Workloads[1].Blocks[index].Runs[0].EventCount,
			13,
		)
	}
	raw = mustCanonical(t, campaign)
	receipt, err = ValidateCampaign(profile, profileRaw, raw, campaign)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "FAIL" ||
		rowReason(receipt, "local_actor", "c", "tetra") != "P99_CEILING_EXCEEDED" {
		t.Fatalf("p99 failure = %+v", receipt)
	}
}

func TestActorCampaignAcceptsExactThroughputFloor(t *testing.T) {
	profile, profileRaw := loadRepositoryProfile(t)
	campaign := validCampaign(profile, profileRaw)
	for index := range campaign.Workloads[0].Blocks {
		runPointer(&campaign.Workloads[0].Blocks[index], "tetra").ElapsedNS = 1_250
	}
	raw := mustCanonical(t, campaign)
	receipt, err := ValidateCampaign(profile, profileRaw, raw, campaign)
	if err != nil || rowReason(receipt, "compute", "c", "tetra") != "THRESHOLDS_SATISFIED" {
		t.Fatalf("exact floor was rejected: %+v, %v", receipt, err)
	}
}

func TestActorCampaignRejectsProducerVerdictField(t *testing.T) {
	profile, profileRaw := loadRepositoryProfile(t)
	raw := mustCanonical(t, validCampaign(profile, profileRaw))
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	value["verdict"] = "PASS"
	mutated, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeCampaign(mutated); err == nil {
		t.Fatal("producer-authored verdict was accepted")
	}
}

func TestActorCampaignRejectsCalibrationDrift(t *testing.T) {
	profile, profileRaw := loadRepositoryProfile(t)
	campaign := validCampaign(profile, profileRaw)
	campaign.Calibration.Post.CPUSamplesNS[9] = 2_000
	raw := mustCanonical(t, campaign)
	if _, err := ValidateCampaign(profile, profileRaw, raw, campaign); err == nil ||
		!strings.Contains(err.Error(), "coefficient of variation") {
		t.Fatalf("calibration drift was accepted: %v", err)
	}
}

func validCampaign(profile Profile, profileRaw []byte) Campaign {
	digest := strings.Repeat("a", 64)
	workloadPlan := strings.Repeat("c", 64)
	campaign := Campaign{
		Schema: campaignv1.CampaignSchema, CampaignKind: CampaignKind,
		CampaignID: "actor-campaign-test", ProfileSHA256: ExactSHA256(profileRaw),
		Source: campaignv1.SourceBinding{
			GitCommit: strings.Repeat("b", 40), TreeSHA256: digest, Clean: true,
		},
		Bindings: Bindings{
			ProducerSHA256: digest, ValidatorSHA256: digest,
			SchemaSHA256: CampaignSchemaSHA256, ProfileSHA256: ExactSHA256(profileRaw),
			FixtureProfileSHA256: FixtureProfileSHA256, WorkloadPlanSHA256: workloadPlan,
			ABISHA256: digest, RuntimeSHA256: digest, BrokerDeploymentSHA256: digest,
			SchedulerSHA256: digest, BaselineSHA256: digest,
		},
		Environment: campaignv1.EnvironmentObservation{
			CgroupPath: "/actor-campaign", CPUIsolation: "REQUIRED",
			CPUSet: []uint32{2, 4, 6, 8}, PhysicalCoreIDs: []string{"0:0", "0:1", "0:2", "0:3"},
			NUMANodes: 1, SMTSiblingsExcluded: true, Governor: "performance", Turbo: "disabled",
			ProcessAccounting: campaignv1.ProcessAccountingWholeCgroupV2,
		},
		Calibration: calibrationPair(),
		RawArtifacts: []campaignv1.ArtifactBinding{
			{Path: "raw/workload-plan.json", SHA256: workloadPlan},
			{Path: "raw/abi.json", SHA256: digest},
			{Path: "raw/runtime.json", SHA256: digest},
			{Path: "raw/actor-broker-deployment.json", SHA256: digest},
			{Path: "raw/actor-scheduler-linux-x64.json", SHA256: digest},
			{Path: "raw/baseline.json", SHA256: digest},
			{Path: "raw/campaign-events.json", SHA256: digest},
		},
		ProducerNonClaims: append([]string(nil), ProducerNonClaims...),
	}
	for _, policy := range profile.Workloads {
		workload := WorkloadObservation{ID: policy.ID}
		for index := 0; index < profile.Campaign.Warmups; index++ {
			workload.Warmups = append(workload.Warmups, campaignBlock(profile, policy, index, false, digest))
		}
		for index := 0; index < profile.Campaign.PairedBlocks; index++ {
			workload.Blocks = append(workload.Blocks, campaignBlock(
				profile, policy, index+profile.Campaign.Warmups, true, digest,
			))
		}
		campaign.Workloads = append(campaign.Workloads, workload)
	}
	return campaign
}

func campaignBlock(
	profile Profile,
	policy WorkloadPolicy,
	orderIndex int,
	measured bool,
	runtimeSHA string,
) Block {
	index := orderIndex + 1
	if measured {
		index = orderIndex - profile.Campaign.Warmups + 1
	}
	order := append(
		[]string(nil),
		profile.Campaign.OrderSchedule[orderIndex%len(profile.Campaign.OrderSchedule)]...,
	)
	block := Block{Index: index, Order: order}
	for _, language := range order {
		elapsed := uint64(1_000)
		switch language {
		case "rust":
			elapsed = 1_100
		case "tetra":
			elapsed = 1_200
		}
		run := RunObservation{
			Language: language, ChecksumSHA256: policy.ExpectedChecksumSHA256,
			TranscriptSHA256: policy.ExpectedTranscriptSHA256,
			EventCount:       policy.MeasuredEvents, PayloadBytes: policy.PayloadBytes,
			InternalWarmupEvents: policy.InternalWarmupEvents, ElapsedNS: elapsed,
			ImplementationID:     policy.ProductionImplementation,
			ImplementationSHA256: runtimeSHA,
			LatencyHistogram:     Histogram{},
		}
		if policy.DedupRequired {
			run.DedupEnabled = true
			run.DedupCommittedEventCount = run.EventCount
		}
		if measured && policy.LatencyRequired {
			run.LatencyHistogram = Histogram{
				UpperBoundsNS: append([]uint64(nil), profile.HistogramBoundsNS...),
				Counts:        histogramCounts(run.EventCount, 3),
			}
		}
		block.Runs = append(block.Runs, run)
	}
	return block
}

func histogramCounts(events uint64, bucket int) []uint64 {
	counts := make([]uint64, len(ExpectedHistogramBoundsNS))
	counts[bucket] = events
	return counts
}

func calibrationPair() campaignv1.CalibrationPair {
	pre := make([]uint64, 10)
	post := make([]uint64, 10)
	for index := range pre {
		pre[index] = 1_000
		post[index] = 1_030
	}
	return campaignv1.CalibrationPair{
		Pre: campaignv1.CalibrationObservation{
			Phase:           "pre",
			CPUSamplesNS:    append([]uint64(nil), pre...),
			MemorySamplesNS: append([]uint64(nil), pre...),
		},
		Post: campaignv1.CalibrationObservation{
			Phase:           "post",
			CPUSamplesNS:    append([]uint64(nil), post...),
			MemorySamplesNS: append([]uint64(nil), post...),
		},
	}
}

func loadRepositoryProfile(t *testing.T) (Profile, []byte) {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "..", "docs", "contracts", "benchmarks",
		"actor-parity-campaign-profile.v1.json",
	)
	profile, raw, err := LoadProfile(path)
	if err != nil {
		t.Fatal(err)
	}
	return profile, raw
}

func mustCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := MarshalCanonical(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func runPointer(block *Block, language string) *RunObservation {
	for index := range block.Runs {
		if block.Runs[index].Language == language {
			return &block.Runs[index]
		}
	}
	return nil
}

func rowReason(receipt Receipt, workload, baseline, candidate string) string {
	for _, row := range receipt.Rows {
		if row.WorkloadID == workload && row.BaselineLanguage == baseline &&
			row.CandidateLanguage == candidate {
			return row.Reason
		}
	}
	return ""
}
