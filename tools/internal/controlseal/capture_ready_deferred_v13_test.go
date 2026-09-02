package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
)

type captureReadyDeferredFixtureOptionsV13 struct {
	invalidPlan            bool
	invalidPlanTail        bool
	invalidEvidence        bool
	invalidControl         bool
	invalidMemrt           bool
	terminalStateDrift     bool
	mapsWritable           bool
	bootstrapDeadlineDrift bool
	captureTimingDrift     bool
	snapshotDigestDrift    bool
	downstreamReadyDrift   bool
}

type captureReadyDeferredFixtureV13 struct {
	contract CaptureContractV15
	bundle   []byte
	launch   map[string]json.RawMessage
	snapshot map[string]json.RawMessage
	capture  map[string]json.RawMessage
	y2       map[string]json.RawMessage
}

func TestCSE3009CaptureReadyDeferredReplayV13RequiresExactTerminalCapture(
	t *testing.T,
) {
	fixture := newCaptureReadyDeferredFixtureV13(
		t,
		captureReadyDeferredFixtureOptionsV13{},
	)
	if err := validateCaptureReadyDeferredReplayV13(
		fixture.contract,
		fixture.bundle,
		fixture.launch,
		fixture.snapshot,
		fixture.capture,
		fixture.y2,
	); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(*captureReadyDeferredFixtureOptionsV13){
		"plan entry": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.invalidPlan = true
		},
		"plan extent tail": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.invalidPlanTail = true
		},
		"evidence receipt": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.invalidEvidence = true
		},
		"control page": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.invalidControl = true
		},
		"memrt receipt": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.invalidMemrt = true
		},
		"terminal state": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.terminalStateDrift = true
		},
		"writable map": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.mapsWritable = true
		},
		"bootstrap deadline": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.bootstrapDeadlineDrift = true
		},
		"capture timing": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.captureTimingDrift = true
		},
		"snapshot digest": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.snapshotDigestDrift = true
		},
		"downstream Ready": func(value *captureReadyDeferredFixtureOptionsV13) {
			value.downstreamReadyDrift = true
		},
	} {
		t.Run(name, func(t *testing.T) {
			options := captureReadyDeferredFixtureOptionsV13{}
			mutate(&options)
			fixture := newCaptureReadyDeferredFixtureV13(t, options)
			if err := validateCaptureReadyDeferredReplayV13(
				fixture.contract,
				fixture.bundle,
				fixture.launch,
				fixture.snapshot,
				fixture.capture,
				fixture.y2,
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func newCaptureReadyDeferredFixtureV13(
	t *testing.T,
	options captureReadyDeferredFixtureOptionsV13,
) captureReadyDeferredFixtureV13 {
	t.Helper()
	inputs := runtimeInputBytesV6Fixture()
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		inputs,
		[]byte("capture-producer-v15-deferred-replay"),
	))
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()

	const (
		controlBase      = uint64(0x0010_0000)
		evidenceBase     = uint64(0x0020_0000)
		planBase         = uint64(0x0030_0000)
		terminalDeadline = uint64(80_000_000_000)
		terminalSequence = uint64(14)
	)
	configuration := testDigest("deferred-v13-plan-configuration")
	plan := captureReadyDeferredPlanV13(configuration, options.invalidPlan)
	planLogicalSHA256 := sha256.Sum256(plan)
	planExtent := make([]byte, ControlSealPlanExtentBytesV1)
	copy(planExtent, plan)
	if options.invalidPlanTail {
		planExtent[len(planExtent)-1] = 1
	}
	planExtentSHA256 := sha256.Sum256(planExtent)

	evidencePage := captureReadyDeferredEvidenceV13(
		planLogicalSHA256,
		configuration,
		planBase,
		options.invalidEvidence,
	)
	evidencePageSHA256 := sha256.Sum256(evidencePage)
	controlPage := make([]byte, 4096)
	binary.LittleEndian.PutUint64(controlPage[0:8], captureReadyTerminalControlV1)
	binary.LittleEndian.PutUint64(controlPage[40:48], 1)
	binary.LittleEndian.PutUint64(controlPage[192:200], terminalSequence)
	if options.invalidControl {
		binary.LittleEndian.PutUint64(controlPage[40:48], 2)
	}
	controlPageSHA256 := sha256.Sum256(controlPage)

	envelope, _ := bootstrapResourceLaunchFixtureV15(t, contract)
	ready := CaptureReadyV1{
		AttemptBindingSHA256:        identity.AttemptBindingSHA256,
		ExecutionGenerationID:       identity.ExecutionGenerationID,
		CandidateIdentitySHA256:     envelope.CandidateIdentitySHA256,
		ControllerIdentitySHA256:    envelope.ControllerIdentitySHA256,
		CandidateTraceReceiptSHA256: envelope.CandidateTraceReceiptSHA256,
		CaptureContractSHA256:       contract.SHA256,
		ControlPageSHA256:           controlPageSHA256,
		EvidencePageSHA256:          evidencePageSHA256,
		PlanExtentSHA256:            planExtentSHA256,
		ReceiptSinkPolicySHA256:     mustContractDigestV13(t, contract, "receipt_sink_policy_sha256"),
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    terminalSequence,
		TerminalDeadlineMonotonicNS: terminalDeadline,
		ControlPageBase:             controlBase,
		EvidencePageBase:            evidenceBase,
		PlanExtentBase:              planBase,
		CaptureReadyCallsiteSHA256:  mustContractDigestV13(t, contract, "capture_ready_callsite_sha256"),
	}
	ready.TerminalStateSHA256, err = captureReadyTerminalStateDigestV1(ready)
	if err != nil {
		t.Fatal(err)
	}
	if options.terminalStateDrift {
		ready.TerminalStateSHA256 = testDigest("deferred-v13-terminal-state-drift")
	}
	readyWire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	readySHA256, err := ready.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	controllerReauthentication := testDigest("deferred-v13-controller-reauthentication")
	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA256,
		ControllerReauthenticationSHA256: controllerReauthentication,
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil {
		t.Fatal(err)
	}

	envelope.CaptureReadySHA256 = readySHA256
	envelope.TerminalDeadlineMonotonicNS = terminalDeadline
	if options.bootstrapDeadlineDrift {
		envelope.TerminalDeadlineMonotonicNS++
	}
	envelopeWire, err := envelope.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	launchAny := map[string]any{
		"capture_ready_hex":                     hex.EncodeToString(readyWire),
		"capture_ready_sha256":                  digestTextV1(readySHA256),
		"capture_ready_reauthentication_sha256": digestTextV1(controllerReauthentication),
		"capture_ready_accepted_sha256":         digestTextV1(acceptedSHA256),
		"terminal_deadline_monotonic_ns_u64":    fmt.Sprint(terminalDeadline),
		"bootstrap_capability_envelope_hex":     hex.EncodeToString(envelopeWire),
	}

	mapsPermissions := "r--p"
	if options.mapsWritable {
		mapsPermissions = "rw-p"
	}
	maps := []byte(fmt.Sprintf(
		"%08x-%08x %s 00000000 00:00 0\n"+
			"%08x-%08x r--p 00000000 00:00 0\n"+
			"%08x-%08x r--p 00000000 00:00 0\n",
		controlBase,
		controlBase+4096,
		mapsPermissions,
		evidenceBase,
		evidenceBase+4096,
		planBase,
		planBase+ControlSealPlanExtentBytesV1,
	))
	mapsSHA256 := sha256.Sum256(maps)
	memrt := captureReadyDeferredMemrtV13(
		controlBase,
		terminalSequence,
		controlPageSHA256,
		evidencePageSHA256,
		planExtentSHA256,
	)
	if options.invalidMemrt {
		invalidDigest := testDigest("deferred-v13-invalid-memrt")
		copy(memrt[64:96], invalidDigest[:])
	}
	captureDeadline := uint64(40_000_000_000)
	captureStarted := uint64(10_000_000_000)
	captureFinished := uint64(20_000_000_000)
	if options.captureTimingDrift {
		captureFinished = captureDeadline + 1
	}
	snapshotAny := map[string]any{
		"capture_ready_sha256":               digestTextV1(readySHA256),
		"terminal_deadline_monotonic_ns_u64": fmt.Sprint(terminalDeadline),
		"first_maps_snapshot_sha256":         digestTextV1(mapsSHA256),
		"second_maps_snapshot_sha256":        digestTextV1(mapsSHA256),
		"control_page_pass1_sha256":          digestTextV1(controlPageSHA256),
		"control_page_pass2_sha256":          digestTextV1(controlPageSHA256),
		"evidence_page_pass1_sha256":         digestTextV1(evidencePageSHA256),
		"evidence_page_pass2_sha256":         digestTextV1(evidencePageSHA256),
		"plan_page_pass1_sha256":             digestTextV1(planExtentSHA256),
		"plan_page_pass2_sha256":             digestTextV1(planExtentSHA256),
		"plan_logical_sha256":                digestTextV1(planLogicalSHA256),
		"plan_entry_count":                   5,
		"plan_serialized_bytes":              704,
		"plan_tail_zero":                     true,
		"capture_timeout_ns_u64":             "30000000000",
		"capture_deadline_monotonic_ns_u64":  fmt.Sprint(captureDeadline),
		"capture_started_monotonic_ns_u64":   fmt.Sprint(captureStarted),
		"capture_finished_monotonic_ns_u64":  fmt.Sprint(captureFinished),
	}
	if options.snapshotDigestDrift {
		snapshotAny["control_page_pass2_sha256"] = hexDigestV6(
			[]byte("deferred-v13-snapshot-digest-drift"),
		)
	}
	captureAny := map[string]any{
		"capture_ready_sha256": digestTextV1(readySHA256),
	}
	y2Any := map[string]any{
		"capture_ready_sha256": digestTextV1(readySHA256),
	}
	if options.downstreamReadyDrift {
		captureAny["capture_ready_sha256"] = hexDigestV6(
			[]byte("deferred-v13-downstream-ready-drift"),
		)
	}

	launchRaw := canonicalJSONV6(t, launchAny)
	snapshotRaw := canonicalJSONV6(t, snapshotAny)
	captureRaw := canonicalJSONV6(t, captureAny)
	snapshotContainer, err := BuildSnapshotContainerV1(SnapshotInputV1{
		AttemptBindingSHA256:  identity.AttemptBindingSHA256,
		ExecutionGenerationID: identity.ExecutionGenerationID,
		ActivationSHA256:      testDigest("deferred-v13-activation"),
		CaptureContractSHA256: contract.SHA256,
		CandidateELFSHA256:    mustContractDigestV13(t, contract, "candidate_elf_sha256"),
		Objects: [9][]byte{
			maps,
			maps,
			memrt,
			controlPage,
			evidencePage,
			planExtent,
			controlPage,
			evidencePage,
			planExtent,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle, _, err := BuildRawBundleV2(RawBundleInputV2{
		SnapshotContainer:     snapshotContainer,
		TraceReceiptPair:      testTracePair(),
		LaunchReceipt:         launchRaw,
		SnapshotReceipt:       snapshotRaw,
		ExitReceipt:           canonicalJSONV6(t, map[string]any{"schema": "E"}),
		CaptureReceipt:        captureRaw,
		AttemptBindingSHA256:  identity.AttemptBindingSHA256,
		ExecutionGenerationID: identity.ExecutionGenerationID,
		CaptureContractSHA256: contract.SHA256,
	})
	if err != nil {
		t.Fatal(err)
	}
	return captureReadyDeferredFixtureV13{
		contract: contract,
		bundle:   bundle,
		launch:   captureReadyDeferredJSONRootV13(t, launchRaw),
		snapshot: captureReadyDeferredJSONRootV13(t, snapshotRaw),
		capture:  captureReadyDeferredJSONRootV13(t, captureRaw),
		y2:       captureReadyDeferredJSONRootV13(t, canonicalJSONV6(t, y2Any)),
	}
}

func captureReadyDeferredPlanV13(configuration [32]byte, invalid bool) []byte {
	const (
		planBytes  = 525_376
		entryBytes = 128
	)
	plan := make([]byte, planBytes)
	binary.LittleEndian.PutUint32(plan[0:4], 5)
	binary.LittleEndian.PutUint32(plan[4:8], planBytes)
	binary.LittleEndian.PutUint32(plan[8:12], 5)
	binary.LittleEndian.PutUint32(plan[12:16], 64+5*entryBytes)
	binary.LittleEndian.PutUint64(plan[16:24], 1)
	binary.LittleEndian.PutUint64(plan[24:32], 1)
	copy(plan[32:64], configuration[:])
	entries := []struct {
		stage  uint32
		kind   uint32
		base   uint64
		length uint64
	}{
		{1, 2, 0x1000_0000, 4_194_304},
		{2, 3, 0x2000_0000, 17_825_792},
		{3, 4, 0x3000_0000, 8_388_608},
		{4, 5, 0x4000_0000, 8_392_704},
		{8, 9, 0x5000_0000, 16_384},
	}
	for index, entry := range entries {
		offset := 64 + index*entryBytes
		binary.LittleEndian.PutUint32(plan[offset:offset+4], 1)
		binary.LittleEndian.PutUint32(plan[offset+4:offset+8], entryBytes)
		binary.LittleEndian.PutUint32(plan[offset+8:offset+12], entry.stage)
		binary.LittleEndian.PutUint64(plan[offset+16:offset+24], entry.base)
		binary.LittleEndian.PutUint64(plan[offset+24:offset+32], entry.length)
		binary.LittleEndian.PutUint64(plan[offset+32:offset+40], 1)
		binary.LittleEndian.PutUint32(plan[offset+40:offset+44], entry.kind)
		copy(plan[offset+48:offset+80], configuration[:])
		contract := testDigest(fmt.Sprintf("deferred-v13-entry-%d", index))
		copy(plan[offset+80:offset+112], contract[:])
	}
	if invalid {
		binary.LittleEndian.PutUint32(plan[64+40:64+44], 3)
	}
	return plan
}

func captureReadyDeferredEvidenceV13(
	planSHA256 [32]byte,
	configuration [32]byte,
	planBase uint64,
	invalid bool,
) []byte {
	evidence := make([]byte, 4096)
	binary.LittleEndian.PutUint32(evidence[0:4], 1)
	binary.LittleEndian.PutUint32(evidence[4:8], 128)
	binary.LittleEndian.PutUint64(evidence[8:16], 1)
	binary.LittleEndian.PutUint64(evidence[16:24], 1)
	binary.LittleEndian.PutUint32(evidence[24:28], 5)
	binary.LittleEndian.PutUint32(evidence[28:32], 704)
	copy(evidence[32:64], planSHA256[:])
	copy(evidence[64:96], configuration[:])
	binary.LittleEndian.PutUint64(evidence[96:104], planBase)
	binary.LittleEndian.PutUint64(evidence[104:112], 525_376)
	binary.LittleEndian.PutUint64(evidence[112:120], ControlSealPlanExtentBytesV1)
	binary.LittleEndian.PutUint32(evidence[120:124], 1)
	if invalid {
		binary.LittleEndian.PutUint32(evidence[120:124], 2)
	}

	freezeSet := evidence[128:960]
	binary.LittleEndian.PutUint32(freezeSet[0:4], 1)
	binary.LittleEndian.PutUint32(freezeSet[4:8], 832)
	binary.LittleEndian.PutUint32(freezeSet[8:12], 192)
	binary.LittleEndian.PutUint32(freezeSet[12:16], 128)
	binary.LittleEndian.PutUint64(freezeSet[16:24], 1)
	binary.LittleEndian.PutUint64(freezeSet[24:32], 1)
	binary.LittleEndian.PutUint64(freezeSet[32:40], 1)
	binary.LittleEndian.PutUint32(freezeSet[60:64], 1)
	for offset, name := range map[int]string{
		64:  "deferred-v13-freeze-configuration",
		96:  "deferred-v13-freeze-layout",
		128: "deferred-v13-freeze-root",
	} {
		digest := testDigest(name)
		copy(freezeSet[offset:offset+32], digest[:])
	}
	copy(freezeSet[160:192], planSHA256[:])
	freezeSetSHA256 := sha256.Sum256(freezeSet)
	external := evidence[960:1344]
	binary.LittleEndian.PutUint32(external[0:4], 1)
	binary.LittleEndian.PutUint32(external[4:8], 384)
	binary.LittleEndian.PutUint32(external[12:16], 64)
	binary.LittleEndian.PutUint64(external[16:24], 1)
	binary.LittleEndian.PutUint64(external[24:32], 1)
	copy(external[32:64], freezeSetSHA256[:])
	return evidence
}

func captureReadyDeferredMemrtV13(
	controlBase uint64,
	sequence uint64,
	controlSHA256 [32]byte,
	evidenceSHA256 [32]byte,
	planSHA256 [32]byte,
) []byte {
	raw := make([]byte, 160)
	binary.LittleEndian.PutUint32(raw[0:4], 1)
	binary.LittleEndian.PutUint32(raw[4:8], 160)
	binary.LittleEndian.PutUint64(raw[8:16], 1)
	binary.LittleEndian.PutUint64(raw[16:24], 1)
	binary.LittleEndian.PutUint64(raw[24:32], captureReadyTerminalControlV1)
	binary.LittleEndian.PutUint64(raw[32:40], controlBase)
	binary.LittleEndian.PutUint64(raw[40:48], 4096)
	binary.LittleEndian.PutUint32(raw[48:52], 15)
	binary.LittleEndian.PutUint64(raw[56:64], sequence)
	copy(raw[64:96], controlSHA256[:])
	copy(raw[96:128], evidenceSHA256[:])
	copy(raw[128:160], planSHA256[:])
	return raw
}

func mustContractDigestV13(
	t *testing.T,
	contract CaptureContractV15,
	name string,
) [32]byte {
	t.Helper()
	value, ok := contract.Digest(name)
	if !ok {
		t.Fatalf("C15 digest %s is absent", name)
	}
	return value
}

func captureReadyDeferredJSONRootV13(
	t *testing.T,
	raw []byte,
) map[string]json.RawMessage {
	t.Helper()
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	return root
}
