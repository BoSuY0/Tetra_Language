package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	captureReadyPlanLogicalBytesV13 = 525_376
	captureReadyPlanExtentBytesV13  = 528_384
	captureReadyPlanHeaderBytesV13  = 64
	captureReadyPlanEntryBytesV13   = 128
	captureReadyPlanCapacityV13     = 4_104
	captureReadyEvidenceLogicalV13  = 1_344
	captureReadyCaptureTimeoutNSV13 = 30_000_000_000
)

type captureReadyPlanEntryV13 struct {
	stage    uint32
	ordinal  uint32
	base     uint64
	length   uint64
	kind     uint32
	identity uint64
}

type captureReadyPlanFactsV13 struct {
	entryCount      uint64
	serializedBytes uint64
	configuration   [32]byte
	logicalSHA256   [32]byte
}

// validateCaptureReadyDeferredReplayV13 replays the controller-captured S3
// bytes and metadata. It does not accept the candidate Ready claims as proof.
func validateCaptureReadyDeferredReplayV13(
	contract CaptureContractV15,
	rawBundle []byte,
	launch map[string]json.RawMessage,
	snapshot map[string]json.RawMessage,
	capture map[string]json.RawMessage,
	y2 map[string]json.RawMessage,
) error {
	if !trustedCaptureContractV15(contract) {
		return failure("CSE3009", "C15 deferred Ready authority is not trusted")
	}
	if _, err := ValidateRawBundleV2(rawBundle); err != nil {
		return failure("CSE3009", "deferred Ready raw bundle replay failed: %v", err)
	}
	objects := make(map[string][]byte, 9)
	for _, name := range []string{
		"M", "MAPS1", "MAPS2", "CONTROL1", "CONTROL2",
		"EVIDENCE1", "EVIDENCE2", "PLAN1", "PLAN2",
	} {
		raw, err := rawBundleObjectV2(rawBundle, name)
		if err != nil {
			return failure("CSE3009", "deferred Ready object %s is absent: %v", name, err)
		}
		objects[name] = raw
	}
	for _, pair := range [][2]string{
		{"MAPS1", "MAPS2"},
		{"CONTROL1", "CONTROL2"},
		{"EVIDENCE1", "EVIDENCE2"},
		{"PLAN1", "PLAN2"},
	} {
		if !bytes.Equal(objects[pair[0]], objects[pair[1]]) {
			return failure("CSE3009", "deferred Ready capture passes differ for %s", pair[0])
		}
	}

	readyWire, err := launchHexV4(
		launch,
		"capture_ready_hex",
		ControlSealCaptureReadyBytesV1,
	)
	if err != nil {
		return err
	}
	ready, err := ParseCaptureReadyV1(readyWire)
	if err != nil {
		return failure("CSE3009", "parse deferred Ready wire: %v", err)
	}
	readySHA256, err := ready.DigestV1()
	if err != nil {
		return failure("CSE3009", "digest deferred Ready wire: %v", err)
	}
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, controllerOK := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, sinkOK := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, callsiteOK := contract.Digest("capture_ready_callsite_sha256")
	if !controllerOK || !sinkOK || !callsiteOK ||
		ready.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		ready.ExecutionGenerationID != identity.ExecutionGenerationID ||
		ready.ControllerIdentitySHA256 != controllerIdentity ||
		ready.CaptureContractSHA256 != contract.SHA256 ||
		ready.ReceiptSinkPolicySHA256 != receiptSinkPolicy ||
		ready.CaptureReadyCallsiteSHA256 != captureReadyCallsite {
		return failure("CSE3009", "deferred Ready wire differs from C15")
	}
	wantReadySHA256, err := captureReadyDeferredDigestV13(
		launch,
		"capture_ready_sha256",
	)
	if err != nil || wantReadySHA256 != readySHA256 {
		return failure("CSE3009", "deferred Ready wire digest differs from L13")
	}
	terminalStateSHA256, err := captureReadyTerminalStateDigestV1(ready)
	if err != nil || terminalStateSHA256 != ready.TerminalStateSHA256 {
		return failure("CSE3009", "deferred Ready terminal-state digest drifted")
	}
	reauthenticationSHA256, err := captureReadyDeferredDigestV13(
		launch,
		"capture_ready_reauthentication_sha256",
	)
	if err != nil {
		return err
	}
	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA256,
		ControllerReauthenticationSHA256: reauthenticationSHA256,
	}
	acceptedSHA256, err := accepted.DigestV1()
	wantAcceptedSHA256, acceptedErr := captureReadyDeferredDigestV13(
		launch,
		"capture_ready_accepted_sha256",
	)
	if err != nil || acceptedErr != nil || acceptedSHA256 != wantAcceptedSHA256 {
		return failure("CSE3009", "deferred ReadyAccepted replay drifted")
	}

	bootstrapWire, err := launchHexV4(
		launch,
		"bootstrap_capability_envelope_hex",
		ControlSealBootstrapEnvelopeBytesV1,
	)
	if err != nil {
		return err
	}
	bootstrap, err := ParseControlSealBootstrapCapabilityEnvelopeV1(bootstrapWire)
	if err != nil {
		return failure("CSE3009", "parse deferred bootstrap envelope: %v", err)
	}
	launchDeadline, err := captureReadyDeferredSemanticU64V13(
		launch,
		"terminal_deadline_monotonic_ns_u64",
	)
	if err != nil || launchDeadline != ready.TerminalDeadlineMonotonicNS ||
		bootstrap.TerminalDeadlineMonotonicNS != launchDeadline ||
		bootstrap.CaptureReadySHA256 != readySHA256 ||
		bootstrap.AttemptBindingSHA256 != ready.AttemptBindingSHA256 ||
		bootstrap.ExecutionGenerationID != ready.ExecutionGenerationID ||
		bootstrap.CandidateIdentitySHA256 != ready.CandidateIdentitySHA256 ||
		bootstrap.ControllerIdentitySHA256 != ready.ControllerIdentitySHA256 ||
		bootstrap.CandidateTraceReceiptSHA256 != ready.CandidateTraceReceiptSHA256 ||
		bootstrap.CaptureContractSHA256 != ready.CaptureContractSHA256 {
		return failure("CSE3009", "deferred Ready bootstrap or deadline chain drifted")
	}
	for _, root := range []map[string]json.RawMessage{snapshot, capture, y2} {
		value, valueErr := captureReadyDeferredDigestV13(root, "capture_ready_sha256")
		if valueErr != nil || value != readySHA256 {
			return failure("CSE3009", "deferred Ready downstream digest chain drifted")
		}
	}
	snapshotDeadline, err := captureReadyDeferredSemanticU64V13(
		snapshot,
		"terminal_deadline_monotonic_ns_u64",
	)
	if err != nil || snapshotDeadline != launchDeadline {
		return failure("CSE3009", "deferred Ready S3 terminal deadline drifted")
	}

	controlSHA256 := sha256.Sum256(objects["CONTROL1"])
	evidenceSHA256 := sha256.Sum256(objects["EVIDENCE1"])
	planExtentSHA256 := sha256.Sum256(objects["PLAN1"])
	mapsSHA256 := sha256.Sum256(objects["MAPS1"])
	for _, row := range []struct {
		name  string
		value [32]byte
	}{
		{"control_page_pass1_sha256", controlSHA256},
		{"control_page_pass2_sha256", controlSHA256},
		{"evidence_page_pass1_sha256", evidenceSHA256},
		{"evidence_page_pass2_sha256", evidenceSHA256},
		{"plan_page_pass1_sha256", planExtentSHA256},
		{"plan_page_pass2_sha256", planExtentSHA256},
		{"first_maps_snapshot_sha256", mapsSHA256},
		{"second_maps_snapshot_sha256", mapsSHA256},
	} {
		value, valueErr := captureReadyDeferredDigestV13(snapshot, row.name)
		if valueErr != nil || value != row.value {
			return failure("CSE3009", "deferred S3 digest %s drifted", row.name)
		}
	}
	if ready.ControlPageSHA256 != controlSHA256 ||
		ready.EvidencePageSHA256 != evidenceSHA256 ||
		ready.PlanExtentSHA256 != planExtentSHA256 {
		return failure("CSE3009", "deferred Ready page claims differ from captured bytes")
	}

	if err := validateCaptureReadyMemrtReceiptV13(
		objects["M"],
		ready,
		controlSHA256,
		evidenceSHA256,
		planExtentSHA256,
	); err != nil {
		return err
	}
	if err := validateCaptureReadyControlPageV13(objects["CONTROL1"], ready); err != nil {
		return err
	}
	plan, err := validateCaptureReadyPlanV13(objects["PLAN1"])
	if err != nil {
		return err
	}
	if err := validateCaptureReadyEvidencePageV13(
		objects["EVIDENCE1"],
		ready,
		plan,
	); err != nil {
		return err
	}
	if err := validateCaptureReadyMapsV13(objects["MAPS1"], ready); err != nil {
		return err
	}

	planLogicalSHA256, err := captureReadyDeferredDigestV13(
		snapshot,
		"plan_logical_sha256",
	)
	planEntryCount, countErr := captureReadyDeferredUintV13(snapshot, "plan_entry_count")
	planSerializedBytes, serializedErr := captureReadyDeferredUintV13(
		snapshot,
		"plan_serialized_bytes",
	)
	if err != nil || countErr != nil || serializedErr != nil ||
		planLogicalSHA256 != plan.logicalSHA256 ||
		planEntryCount != plan.entryCount ||
		planSerializedBytes != plan.serializedBytes ||
		!bytes.Equal(snapshot["plan_tail_zero"], []byte("true")) {
		return failure("CSE3009", "deferred S3 Plan projection drifted")
	}

	captureTimeout, err := captureReadyDeferredSemanticU64V13(
		snapshot,
		"capture_timeout_ns_u64",
	)
	captureDeadline, deadlineErr := captureReadyDeferredSemanticU64V13(
		snapshot,
		"capture_deadline_monotonic_ns_u64",
	)
	captureStarted, startedErr := captureReadyDeferredSemanticU64V13(
		snapshot,
		"capture_started_monotonic_ns_u64",
	)
	captureFinished, finishedErr := captureReadyDeferredSemanticU64V13(
		snapshot,
		"capture_finished_monotonic_ns_u64",
	)
	if err != nil || deadlineErr != nil || startedErr != nil || finishedErr != nil ||
		captureTimeout != captureReadyCaptureTimeoutNSV13 ||
		captureDeadline < captureStarted ||
		captureDeadline-captureStarted != captureTimeout ||
		captureFinished < captureStarted || captureFinished > captureDeadline {
		return failure("CSE3009", "deferred S3 capture deadline or timing drifted")
	}
	return nil
}

func validateCaptureReadyMemrtReceiptV13(
	raw []byte,
	ready CaptureReadyV1,
	controlSHA256 [32]byte,
	evidenceSHA256 [32]byte,
	planSHA256 [32]byte,
) error {
	if err := validateRawMemrtReceiptV1(raw); err != nil {
		return failure("CSE3009", "parse deferred memrt receipt: %v", err)
	}
	if binary.LittleEndian.Uint64(raw[8:16]) != ready.LifecycleGeneration ||
		binary.LittleEndian.Uint64(raw[16:24]) != ready.MemoryRootGeneration ||
		binary.LittleEndian.Uint64(raw[24:32]) != captureReadyTerminalControlV1 ||
		binary.LittleEndian.Uint64(raw[32:40]) != ready.ControlPageBase ||
		binary.LittleEndian.Uint64(raw[56:64]) != ready.TerminalEvidenceSequence ||
		digestAt(raw, 64) != controlSHA256 ||
		digestAt(raw, 96) != evidenceSHA256 ||
		digestAt(raw, 128) != planSHA256 {
		return failure("CSE3009", "deferred memrt receipt differs from Ready or capture")
	}
	return nil
}

func validateCaptureReadyControlPageV13(raw []byte, ready CaptureReadyV1) error {
	if len(raw) != 4096 ||
		binary.LittleEndian.Uint64(raw[0:8]) != captureReadyTerminalControlV1 ||
		binary.LittleEndian.Uint64(raw[40:48]) != ready.MemoryRootGeneration ||
		binary.LittleEndian.Uint64(raw[192:200]) != ready.TerminalEvidenceSequence {
		return failure("CSE3009", "deferred control-page terminal state drifted")
	}
	return nil
}

func validateCaptureReadyPlanV13(raw []byte) (captureReadyPlanFactsV13, error) {
	if len(raw) != captureReadyPlanExtentBytesV13 ||
		!allZero(raw[captureReadyPlanLogicalBytesV13:]) {
		return captureReadyPlanFactsV13{},
			failure("CSE3009", "deferred Plan extent length or tail drifted")
	}
	plan := raw[:captureReadyPlanLogicalBytesV13]
	entryCount := binary.LittleEndian.Uint32(plan[8:12])
	serialized := uint64(captureReadyPlanHeaderBytesV13) +
		uint64(entryCount)*captureReadyPlanEntryBytesV13
	configuration := digestAt(plan, 32)
	if binary.LittleEndian.Uint32(plan[0:4]) != 5 ||
		binary.LittleEndian.Uint32(plan[4:8]) != captureReadyPlanLogicalBytesV13 ||
		entryCount < 5 || entryCount > captureReadyPlanCapacityV13 ||
		binary.LittleEndian.Uint32(plan[12:16]) != uint32(serialized) ||
		binary.LittleEndian.Uint64(plan[16:24]) != 1 ||
		binary.LittleEndian.Uint64(plan[24:32]) != 1 ||
		digestIsZero(configuration) || !allZero(plan[serialized:]) {
		return captureReadyPlanFactsV13{},
			failure("CSE3009", "deferred Plan header or unused rows drifted")
	}

	entries := make([]captureReadyPlanEntryV13, entryCount)
	retained := make(map[uint64]struct{})
	optional := make(map[uint32]bool)
	mandatoryAllocator := 0
	mandatoryRoot := 0
	var previousStage uint32
	var previousIdentity uint64
	var previousOrdinal uint32
	for index := range entries {
		offset := captureReadyPlanHeaderBytesV13 + index*captureReadyPlanEntryBytesV13
		wire := plan[offset : offset+captureReadyPlanEntryBytesV13]
		entry := captureReadyPlanEntryV13{
			stage:    binary.LittleEndian.Uint32(wire[8:12]),
			ordinal:  binary.LittleEndian.Uint32(wire[12:16]),
			base:     binary.LittleEndian.Uint64(wire[16:24]),
			length:   binary.LittleEndian.Uint64(wire[24:32]),
			kind:     binary.LittleEndian.Uint32(wire[40:44]),
			identity: binary.LittleEndian.Uint64(wire[112:120]),
		}
		generation := binary.LittleEndian.Uint64(wire[32:40])
		if binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
			binary.LittleEndian.Uint32(wire[4:8]) != captureReadyPlanEntryBytesV13 ||
			entry.stage > 8 || entry.kind != entry.stage+1 ||
			entry.base == 0 || entry.base%4096 != 0 || entry.length == 0 ||
			entry.length%4096 != 0 || entry.base > math.MaxUint64-entry.length ||
			(generation == 0 && entry.kind != 7) ||
			binary.LittleEndian.Uint32(wire[44:48]) != 0 ||
			digestAt(wire, 48) != configuration || digestIsZero(digestAt(wire, 80)) ||
			(index != 0 && entry.stage < previousStage) {
			return captureReadyPlanFactsV13{},
				failure("CSE3009", "deferred Plan entry %d drifted", index)
		}
		if entry.stage == 0 {
			if entry.identity == 0 {
				return captureReadyPlanFactsV13{},
					failure("CSE3009", "deferred Plan retained identity is zero")
			}
			if _, duplicate := retained[entry.identity]; duplicate {
				return captureReadyPlanFactsV13{},
					failure("CSE3009", "deferred Plan retained identity is duplicated")
			}
			retained[entry.identity] = struct{}{}
			if index != 0 && previousStage == 0 &&
				(entry.identity < previousIdentity ||
					(entry.identity == previousIdentity && entry.ordinal <= previousOrdinal)) {
				return captureReadyPlanFactsV13{},
					failure("CSE3009", "deferred Plan retained rows are out of order")
			}
			previousIdentity = entry.identity
			previousOrdinal = entry.ordinal
		} else {
			if entry.ordinal != 0 || entry.length != captureReadyFixedPlanLengthV13(entry.kind) {
				return captureReadyPlanFactsV13{},
					failure("CSE3009", "deferred Plan fixed entry %d drifted", index)
			}
			switch entry.stage {
			case 1:
				mandatoryAllocator++
			case 8:
				mandatoryRoot++
			default:
				if optional[entry.stage] {
					return captureReadyPlanFactsV13{},
						failure("CSE3009", "deferred Plan optional stage is duplicated")
				}
				optional[entry.stage] = true
			}
		}
		previousStage = entry.stage
		entries[index] = entry
	}
	if mandatoryAllocator != 1 || mandatoryRoot != 1 || entries[len(entries)-1].stage != 8 {
		return captureReadyPlanFactsV13{},
			failure("CSE3009", "deferred Plan root-last stages drifted")
	}
	sort.Slice(entries, func(left, right int) bool {
		return entries[left].base < entries[right].base
	})
	for index := 1; index < len(entries); index++ {
		if entries[index-1].base+entries[index-1].length > entries[index].base {
			return captureReadyPlanFactsV13{},
				failure("CSE3009", "deferred Plan extents overlap")
		}
	}
	return captureReadyPlanFactsV13{
		entryCount:      uint64(entryCount),
		serializedBytes: serialized,
		configuration:   configuration,
		logicalSHA256:   sha256.Sum256(plan),
	}, nil
}

func captureReadyFixedPlanLengthV13(kind uint32) uint64 {
	switch kind {
	case 2:
		return 4_194_304
	case 3:
		return 17_825_792
	case 4:
		return 8_388_608
	case 5:
		return 8_392_704
	case 6:
		return 536_870_912
	case 7:
		return 4_194_304
	case 8:
		return 536_870_912
	case 9:
		return 16_384
	default:
		return 0
	}
}

func validateCaptureReadyEvidencePageV13(
	raw []byte,
	ready CaptureReadyV1,
	plan captureReadyPlanFactsV13,
) error {
	if len(raw) != 4096 || !allZero(raw[captureReadyEvidenceLogicalV13:]) ||
		binary.LittleEndian.Uint32(raw[0:4]) != 1 ||
		binary.LittleEndian.Uint32(raw[4:8]) != 128 ||
		binary.LittleEndian.Uint64(raw[8:16]) != ready.LifecycleGeneration ||
		binary.LittleEndian.Uint64(raw[16:24]) != ready.MemoryRootGeneration ||
		uint64(binary.LittleEndian.Uint32(raw[24:28])) != plan.entryCount ||
		uint64(binary.LittleEndian.Uint32(raw[28:32])) != plan.serializedBytes ||
		digestAt(raw, 32) != plan.logicalSHA256 ||
		digestAt(raw, 64) != plan.configuration ||
		binary.LittleEndian.Uint64(raw[96:104]) != ready.PlanExtentBase ||
		binary.LittleEndian.Uint64(raw[104:112]) != captureReadyPlanLogicalBytesV13 ||
		binary.LittleEndian.Uint64(raw[112:120]) != captureReadyPlanExtentBytesV13 ||
		binary.LittleEndian.Uint32(raw[120:124]) != 1 ||
		binary.LittleEndian.Uint32(raw[124:128]) != 0 {
		return failure("CSE3009", "deferred evidence freeze-plan receipt drifted")
	}
	freezeSet := raw[128:960]
	if binary.LittleEndian.Uint32(freezeSet[0:4]) != 1 ||
		binary.LittleEndian.Uint32(freezeSet[4:8]) != 832 ||
		binary.LittleEndian.Uint32(freezeSet[8:12]) != 192 ||
		binary.LittleEndian.Uint32(freezeSet[12:16]) != 128 ||
		binary.LittleEndian.Uint64(freezeSet[16:24]) != ready.MemoryRootGeneration ||
		binary.LittleEndian.Uint64(freezeSet[24:32]) != ready.LifecycleGeneration ||
		binary.LittleEndian.Uint64(freezeSet[32:40]) != 1 ||
		binary.LittleEndian.Uint64(freezeSet[40:48]) != 0 ||
		binary.LittleEndian.Uint64(freezeSet[48:56]) != 0 ||
		binary.LittleEndian.Uint32(freezeSet[56:60]) != 0 ||
		binary.LittleEndian.Uint32(freezeSet[60:64]) != 1 ||
		digestIsZero(digestAt(freezeSet, 64)) ||
		digestIsZero(digestAt(freezeSet, 96)) ||
		digestIsZero(digestAt(freezeSet, 128)) ||
		digestAt(freezeSet, 160) != plan.logicalSHA256 ||
		!allZero(freezeSet[192:]) {
		return failure("CSE3009", "deferred evidence freeze set drifted")
	}
	external := raw[960:1344]
	if binary.LittleEndian.Uint32(external[0:4]) != 1 ||
		binary.LittleEndian.Uint32(external[4:8]) != 384 ||
		binary.LittleEndian.Uint32(external[8:12]) != 0 ||
		binary.LittleEndian.Uint32(external[12:16]) != 64 ||
		binary.LittleEndian.Uint64(external[16:24]) != ready.MemoryRootGeneration ||
		binary.LittleEndian.Uint64(external[24:32]) != ready.LifecycleGeneration ||
		digestAt(external, 32) != sha256.Sum256(freezeSet) ||
		!allZero(external[64:]) {
		return failure("CSE3009", "deferred evidence external plan drifted")
	}
	return nil
}

type captureReadyMapV13 struct {
	start uint64
	end   uint64
	perms string
}

func validateCaptureReadyMapsV13(raw []byte, ready CaptureReadyV1) error {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return failure("CSE3009", "deferred maps snapshot is not terminal-newline text")
	}
	lines := strings.Split(string(raw[:len(raw)-1]), "\n")
	rows := make([]captureReadyMapV13, 0, len(lines))
	for index, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 5 {
			return failure("CSE3009", "deferred maps row %d is incomplete", index)
		}
		extent := strings.Split(fields[0], "-")
		if len(extent) != 2 || !captureReadyLowerHexV13(extent[0]) ||
			!captureReadyLowerHexV13(extent[1]) ||
			!captureReadyLowerHexV13(fields[2]) {
			return failure("CSE3009", "deferred maps row %d extent or offset drifted", index)
		}
		start, startErr := strconv.ParseUint(extent[0], 16, 64)
		end, endErr := strconv.ParseUint(extent[1], 16, 64)
		if startErr != nil || endErr != nil || start >= end ||
			!captureReadyMapPermissionsV13(fields[1]) ||
			!captureReadyDeviceV13(fields[3]) ||
			!captureReadyDecimalV13(fields[4]) {
			return failure("CSE3009", "deferred maps row %d is malformed", index)
		}
		rows = append(rows, captureReadyMapV13{start: start, end: end, perms: fields[1]})
	}
	for _, target := range []struct {
		base   uint64
		extent uint64
	}{
		{ready.ControlPageBase, 4096},
		{ready.EvidencePageBase, 4096},
		{ready.PlanExtentBase, captureReadyPlanExtentBytesV13},
	} {
		end := target.base + target.extent
		matches := 0
		for _, row := range rows {
			if row.start < end && target.base < row.end {
				if row.start != target.base || row.end != end || row.perms != "r--p" {
					return failure("CSE3009", "deferred terminal mapping is not exact private R--/NX")
				}
				matches++
			}
		}
		if matches != 1 {
			return failure("CSE3009", "deferred terminal mapping count drifted")
		}
	}
	return nil
}

func captureReadyMapPermissionsV13(value string) bool {
	return len(value) == 4 &&
		(value[0] == 'r' || value[0] == '-') &&
		(value[1] == 'w' || value[1] == '-') &&
		(value[2] == 'x' || value[2] == '-') &&
		(value[3] == 'p' || value[3] == 's')
}

func captureReadyDeviceV13(value string) bool {
	parts := strings.Split(value, ":")
	return len(parts) == 2 && captureReadyLowerHexV13(parts[0]) &&
		captureReadyLowerHexV13(parts[1])
}

func captureReadyLowerHexV13(value string) bool {
	if value == "" {
		return false
	}
	for _, current := range value {
		if (current < '0' || current > '9') && (current < 'a' || current > 'f') {
			return false
		}
	}
	return true
}

func captureReadyDecimalV13(value string) bool {
	parsed, err := strconv.ParseUint(value, 10, 64)
	return err == nil && strconv.FormatUint(parsed, 10) == value
}

func captureReadyDeferredDigestV13(
	root map[string]json.RawMessage,
	name string,
) ([32]byte, error) {
	value, err := domainVerdictDigestV3(root, name)
	if err != nil {
		return [32]byte{}, failure("CSE3009", "deferred Ready digest %s is invalid", name)
	}
	return value, nil
}

func captureReadyDeferredUintV13(
	root map[string]json.RawMessage,
	name string,
) (uint64, error) {
	value, err := domainVerdictUintV3(root, name)
	if err != nil {
		return 0, failure("CSE3009", "deferred Ready u64 %s is invalid", name)
	}
	return value, nil
}

func captureReadyDeferredSemanticU64V13(
	root map[string]json.RawMessage,
	name string,
) (uint64, error) {
	value, err := domainVerdictSemanticU64V3(root, name)
	if err != nil {
		return 0, failure("CSE3009", "deferred Ready semantic u64 %s is invalid", name)
	}
	return value, nil
}
