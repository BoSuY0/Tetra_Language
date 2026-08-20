package campaignv1

import "strings"

// NewMemoryRedCampaign returns the schema-complete implementation fixture.
// It is test-only methodology evidence. It is not a product measurement.
func NewMemoryRedCampaign(profileRaw []byte) Campaign {
	zero40 := strings.Repeat("0", 40)
	zero64 := strings.Repeat("0", 64)
	return Campaign{
		Schema:                    CampaignSchema,
		CampaignID:                "V1-026/memory-red",
		ProfileSHA256:             ExactSHA256(profileRaw),
		ImplementationState:       ImplementationMissing,
		MissingImplementationData: append([]string(nil), NumericalRowIDs...),
		Source:                    SourceBinding{GitCommit: zero40, TreeSHA256: zero64, Clean: false},
		Bindings: CampaignBindings{
			ProducerSHA256: zero64, ValidatorSHA256: zero64, SchemaSHA256: zero64,
			ProfileSHA256: ExactSHA256(profileRaw), WorkloadSHA256: zero64,
			ThresholdSHA256: zero64, ABISHA256: zero64, RuntimeSHA256: zero64,
			BaselineSHA256: zero64,
		},
		Environment: EnvironmentObservation{
			CgroupPath: "", CPUSet: []uint32{}, PhysicalCoreIDs: []string{},
			NUMANodes: 0, SMTSiblingsExcluded: false, Governor: "", Turbo: "",
			SwapMaxBytes: 0, ThermalThrottleCount: 0,
			ProcessAccounting: ProcessAccountingWholeCgroupV2,
		},
		Calibration: CalibrationPair{
			Pre: CalibrationObservation{
				Phase: "pre", CPUSamplesNS: []uint64{}, MemorySamplesNS: []uint64{},
			},
			Post: CalibrationObservation{
				Phase: "post", CPUSamplesNS: []uint64{}, MemorySamplesNS: []uint64{},
			},
		},
		Memory: MemoryObservation{
			WorkerTLSIDs: []uint64{}, WorkerTIDs: []int{},
			Rounds: []MemoryRound{},
		},
		Performance: PerformanceObservation{
			MacroRows: []PairedRow{},
			Telemetry: PairedRow{WorkloadID: "telemetry_overhead", Blocks: []PairedBlock{}},
			CompilerRSS: CompilerRSSObservation{
				BaselineBytes: []uint64{}, CandidateBytes: []uint64{},
				BaselineProcessIDs: []string{}, CandidateProcessIDs: []string{},
			},
		},
		RawArtifacts:      []ArtifactBinding{},
		ProducerNonClaims: append([]string(nil), ProducerNonClaims...),
	}
}
