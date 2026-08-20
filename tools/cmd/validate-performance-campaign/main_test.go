package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/cmd/validate-performance-campaign/campaignv1"
)

func TestMemoryRedFixtureIsSchemaCompleteAndFailsForMissingImplementation(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	campaign := campaignv1.NewMemoryRedCampaign(raw)
	encoded, err := campaignv1.MarshalCanonical(campaign)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := campaignv1.DecodeCampaign(encoded)
	if err != nil {
		t.Fatalf("DecodeCampaign memory-red: %v", err)
	}
	verdict, err := campaignv1.ValidateCampaign(profile, raw, decoded)
	if err != nil {
		t.Fatalf("ValidateCampaign memory-red: %v", err)
	}
	if verdict.Status != "RED_MISSING_IMPLEMENTATION_DATA" || len(verdict.Rows) != 8 {
		t.Fatalf("memory-red verdict = %+v", verdict)
	}
	for _, row := range verdict.Rows {
		if row.State != "RED" || row.Reason != "MISSING_IMPLEMENTATION_DATA:V1-045" {
			t.Fatalf("memory-red row = %+v", row)
		}
	}
}

func TestCampaignValidatorAcceptsEveryFrozenBoundary(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	campaign := validCampaign(t, profile, raw)
	verdict, err := campaignv1.ValidateCampaign(profile, raw, campaign)
	if err != nil {
		t.Fatalf("ValidateCampaign: %v", err)
	}
	if verdict.Status != "PASS" {
		t.Fatalf("valid campaign verdict = %+v", verdict)
	}
}

func TestCampaignValidatorUsesExactIntegerSlopeBoundary(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	for _, test := range []struct {
		name  string
		slope uint64
		want  string
	}{
		{name: "exact limit", slope: 256 << 10, want: "PASS"},
		{name: "one byte over", slope: (256 << 10) + 1, want: "FAIL"},
	} {
		t.Run(test.name, func(t *testing.T) {
			campaign := validCampaign(t, profile, raw)
			for index := range campaign.Memory.Rounds {
				campaign.Memory.Rounds[index].CgroupProcessTreeRSSBytes += uint64(index) * test.slope
			}
			verdict, err := campaignv1.ValidateCampaign(profile, raw, campaign)
			if err != nil {
				t.Fatal(err)
			}
			if rowState(verdict, "MC-53") != test.want {
				t.Fatalf("MC-53 = %+v, want %s", verdict.Rows[3], test.want)
			}
		})
	}
}

func TestCampaignCalibrationUsesExactCoefficientOfVariationBoundary(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	exact := []uint64{99, 99, 99, 99, 99, 99, 99, 99, 99, 109}
	campaign := validCampaign(t, profile, raw)
	setCalibrationSamples(&campaign, exact)
	if _, err := campaignv1.ValidateCampaign(profile, raw, campaign); err != nil {
		t.Fatalf("exact three-percent CV was rejected: %v", err)
	}
	over := append([]uint64(nil), exact...)
	over[len(over)-1] = 110
	campaign = validCampaign(t, profile, raw)
	setCalibrationSamples(&campaign, over)
	if _, err := campaignv1.ValidateCampaign(profile, raw, campaign); err == nil ||
		!strings.Contains(err.Error(), "coefficient of variation") {
		t.Fatalf("above-limit CV was accepted: %v", err)
	}
}

func TestCampaignRowMADUsesExactRationalBoundary(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	campaign := validCampaign(t, profile, raw)
	setRowDispersion(&campaign.Performance.MacroRows[0], 950, 1000, 1050)
	verdict, err := campaignv1.ValidateCampaign(profile, raw, campaign)
	if err != nil || rowState(verdict, "MC-57") != "PASS" {
		t.Fatalf("exact five-percent MAD was rejected: %+v, %v", verdict, err)
	}
	campaign = validCampaign(t, profile, raw)
	setRowDispersion(&campaign.Performance.MacroRows[0], 940, 1000, 1060)
	verdict, err = campaignv1.ValidateCampaign(profile, raw, campaign)
	if err != nil || rowState(verdict, "MC-57") != "FAIL" {
		t.Fatalf("above-limit MAD was accepted: %+v, %v", verdict, err)
	}
}

func TestCampaignValidatorRejectsEveryNumericalShortcut(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	tests := []struct {
		name string
		row  string
		edit func(*campaignv1.Campaign)
	}{
		{"duplicate worker", "MC-50", func(c *campaignv1.Campaign) {
			c.Memory.WorkerTLSIDs[3] = c.Memory.WorkerTLSIDs[0]
		}},
		{"duplicate worker thread", "MC-50", func(c *campaignv1.Campaign) {
			c.Memory.WorkerTIDs[3] = c.Memory.WorkerTIDs[0]
		}},
		{"wrong mixed total", "MC-51", func(c *campaignv1.Campaign) {
			c.Memory.MixedOperations.RemoteFree--
		}},
		{"nineteen rounds", "MC-52", func(c *campaignv1.Campaign) {
			c.Memory.Rounds = c.Memory.Rounds[:19]
		}},
		{"spread waiver impossible", "MC-54", func(c *campaignv1.Campaign) {
			c.Memory.Rounds[19].CgroupProcessTreeRSSBytes += (8 << 20) + 1
		}},
		{"cached byte remains", "MC-55", func(c *campaignv1.Campaign) {
			c.Memory.ZeroAfterTrim.CachedBytes = 1
		}},
		{"single pid mapping proxy", "MC-56", func(c *campaignv1.Campaign) {
			c.Memory.PostTrimMappingCount = c.Memory.IdleMappingCount + 9
		}},
		{"tier1 over 1.15", "MC-57", func(c *campaignv1.Campaign) {
			for index := range c.Performance.MacroRows[0].Blocks {
				c.Performance.MacroRows[0].Blocks[index].CandidateValue = 1151
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			campaign := validCampaign(t, profile, raw)
			test.edit(&campaign)
			verdict, err := campaignv1.ValidateCampaign(profile, raw, campaign)
			if err != nil {
				t.Fatal(err)
			}
			if rowState(verdict, test.row) != "FAIL" {
				t.Fatalf("%s was not rejected: %+v", test.row, verdict)
			}
		})
	}
}

func TestCampaignJSONRejectsOmittedAndProducerVerdictFields(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	campaign := validCampaign(t, profile, raw)
	encoded, err := campaignv1.MarshalCanonical(campaign)
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]any
	if err := json.Unmarshal(encoded, &object); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(map[string]any){
		"omitted field":     func(value map[string]any) { delete(value, "memory") },
		"producer verdict":  func(value map[string]any) { value["verdict"] = "PASS" },
		"dispersion waiver": func(value map[string]any) { value["dispersion_waiver"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			copyValue := cloneObject(t, object)
			edit(copyValue)
			mutated, err := json.Marshal(copyValue)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := campaignv1.DecodeCampaign(mutated); err == nil {
				t.Fatal("invalid campaign JSON was accepted")
			}
		})
	}
}

func TestCampaignValidatorRejectsRetargetedFrozenBindings(t *testing.T) {
	profile, raw := loadRepositoryProfile(t)
	tests := []struct {
		name string
		edit func(*campaignv1.Campaign)
	}{
		{"threshold", func(c *campaignv1.Campaign) {
			c.Bindings.ThresholdSHA256 = strings.Repeat("c", 64)
		}},
		{"schema", func(c *campaignv1.Campaign) {
			c.Bindings.SchemaSHA256 = strings.Repeat("c", 64)
		}},
		{"workload plan", func(c *campaignv1.Campaign) {
			c.Bindings.WorkloadSHA256 = strings.Repeat("c", 64)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			campaign := validCampaign(t, profile, raw)
			test.edit(&campaign)
			if _, err := campaignv1.ValidateCampaign(profile, raw, campaign); err == nil {
				t.Fatal("retargeted frozen binding was accepted")
			}
		})
	}
}

func validCampaign(
	t *testing.T,
	profile campaignv1.Profile,
	profileRaw []byte,
) campaignv1.Campaign {
	t.Helper()
	digest := strings.Repeat("a", 64)
	profileSHA := campaignv1.ExactSHA256(profileRaw)
	campaign := campaignv1.Campaign{
		Schema: campaignv1.CampaignSchema, CampaignID: "campaign-test",
		ProfileSHA256:             profileSHA,
		ImplementationState:       campaignv1.ImplementationExecuted,
		MissingImplementationData: []string{},
		Source: campaignv1.SourceBinding{
			GitCommit: strings.Repeat("b", 40), TreeSHA256: digest, Clean: true,
		},
		Bindings: campaignv1.CampaignBindings{
			ProducerSHA256: digest, ValidatorSHA256: digest,
			SchemaSHA256:  campaignv1.ExactSHA256([]byte(campaignv1.CampaignSchema)),
			ProfileSHA256: profileSHA, WorkloadSHA256: digest,
			ThresholdSHA256: profileSHA, ABISHA256: digest, RuntimeSHA256: digest,
			BaselineSHA256: digest,
		},
		Environment: campaignv1.EnvironmentObservation{
			CgroupPath: "/campaign", CPUIsolation: "REQUIRED",
			CPUSet:          []uint32{2, 4, 6, 8},
			PhysicalCoreIDs: []string{"0:0", "0:1", "0:2", "0:3"}, NUMANodes: 1,
			SMTSiblingsExcluded: true, Governor: "performance", Turbo: "disabled",
			ProcessAccounting: campaignv1.ProcessAccountingWholeCgroupV2,
		},
		Calibration: campaignv1.CalibrationPair{
			Pre: calibration("pre", 1000), Post: calibration("post", 1030),
		},
		Memory: campaignv1.MemoryObservation{
			WorkerTLSIDs: []uint64{1, 2, 3, 4},
			WorkerTIDs:   []int{101, 102, 103, 104},
			MixedOperations: campaignv1.OperationCounts{
				Allocate: 4_000_000, LocalFree: 2_000_000, RemoteFree: 2_000_000,
				DomainMove: 1_000_000, ReleaseGraphDrop: 1_000_000,
			},
			WarmRSSBytes: 100 << 20, IdleRSSBytes: 100 << 20, IdleMappingCount: 100,
			ZeroAfterTrim:    campaignv1.ZeroCounters{},
			PostTrimRSSBytes: 108 << 20, PostTrimMappingCount: 108,
		},
		Performance: campaignv1.PerformanceObservation{
			Telemetry: pairedRow("telemetry_overhead", 1000, 1050),
			CompilerRSS: campaignv1.CompilerRSSObservation{
				BaselineBytes:       []uint64{1000, 1000, 1000, 1000, 1000},
				CandidateBytes:      []uint64{1100, 1100, 1100, 1100, 1100},
				BaselineProcessIDs:  []string{"b1", "b2", "b3", "b4", "b5"},
				CandidateProcessIDs: []string{"c1", "c2", "c3", "c4", "c5"},
			},
		},
		RawArtifacts:      []campaignv1.ArtifactBinding{{Path: "raw/events.json", SHA256: digest}},
		ProducerNonClaims: append([]string(nil), campaignv1.ProducerNonClaims...),
	}
	for index := 0; index < profile.Memory.ChurnRounds; index++ {
		campaign.Memory.Rounds = append(campaign.Memory.Rounds, campaignv1.MemoryRound{
			Index: index + 1, Operations: profile.Memory.OperationsPerRound,
			CgroupProcessTreeRSSBytes: 100 << 20,
			CgroupMemoryCurrentBytes:  110 << 20,
			CgroupMappingCount:        100,
		})
	}
	for _, workload := range profile.Memory.Tier1Workloads {
		campaign.Performance.MacroRows = append(
			campaign.Performance.MacroRows,
			pairedRow(workload, 1000, 1100),
		)
	}
	return campaign
}

func calibration(phase string, value uint64) campaignv1.CalibrationObservation {
	samples := make([]uint64, 10)
	for index := range samples {
		samples[index] = value
	}
	return campaignv1.CalibrationObservation{
		Phase: phase, CPUSamplesNS: append([]uint64(nil), samples...),
		MemorySamplesNS: append([]uint64(nil), samples...),
	}
}

func pairedRow(id string, baseline, candidate uint64) campaignv1.PairedRow {
	row := campaignv1.PairedRow{WorkloadID: id}
	for index := 0; index < 30; index++ {
		first := "baseline"
		if (index+1)%2 == 0 {
			first = "candidate"
		}
		row.Blocks = append(row.Blocks, campaignv1.PairedBlock{
			Index: index + 1, First: first, BaselineValue: baseline,
			CandidateValue: candidate, BaselineChecksum: "same", CandidateChecksum: "same",
		})
	}
	return row
}

func setCalibrationSamples(campaign *campaignv1.Campaign, samples []uint64) {
	campaign.Calibration.Pre.CPUSamplesNS = append([]uint64(nil), samples...)
	campaign.Calibration.Pre.MemorySamplesNS = append([]uint64(nil), samples...)
	campaign.Calibration.Post.CPUSamplesNS = append([]uint64(nil), samples...)
	campaign.Calibration.Post.MemorySamplesNS = append([]uint64(nil), samples...)
}

func setRowDispersion(row *campaignv1.PairedRow, low, middle, high uint64) {
	for index := range row.Blocks {
		value := high
		if index < 14 {
			value = low
		} else if index < 16 {
			value = middle
		}
		row.Blocks[index].BaselineValue = value
		row.Blocks[index].CandidateValue = value
	}
}

func loadRepositoryProfile(t *testing.T) (campaignv1.Profile, []byte) {
	t.Helper()
	path := filepath.Join(
		"..", "..", "..", "docs", "release", "v1_0",
		"perf-profile-linux-x64.v1.json",
	)
	profile, raw, err := campaignv1.LoadProfile(path)
	if err != nil {
		t.Fatalf("LoadProfile: %v", err)
	}
	return profile, raw
}

func rowState(verdict campaignv1.Verdict, id string) string {
	for _, row := range verdict.Rows {
		if row.ID == id {
			return row.State
		}
	}
	return ""
}

func cloneObject(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
