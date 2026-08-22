package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const domainVerdictMaxBytesV3 = 65_536

type domainVerdictAuthorityV3 struct {
	trusted                bool
	contractSHA256         [32]byte
	identity               ExecutionIdentityV1
	launchSchema           string
	validateY2             func([]byte) error
	validateLaunch         func([]byte, []byte) (TraceAuthorityTranscriptDigestsV1, error)
	validateDeferredReplay func(
		[]byte,
		map[string]json.RawMessage,
		map[string]json.RawMessage,
		map[string]json.RawMessage,
		map[string]json.RawMessage,
	) error
	validateFinalVerdict func([]byte) error
}

// BuildDomainVerdictV3 independently replays the sealed C8 raw-evidence
// closure and emits the separate canonical V3 verdict. It does not copy a
// producer verdict or trust an equality claim that it can recompute.
func BuildDomainVerdictV3(
	contract CaptureContractV8,
	envelope RawEvidenceOutputEnvelopeV1,
) ([]byte, error) {
	return buildDomainVerdictV3(domainVerdictAuthorityV3{
		trusted:        trustedCaptureContractV8(contract),
		contractSHA256: contract.SHA256,
		identity:       contract.ExecutionIdentityV1(),
		launchSchema:   "tetra.v1.control-seal-evidence-launch-receipt.v4",
		validateY2: func(raw []byte) error {
			return ValidateRawEvidenceReceiptExecutionIdentityV1(contract, raw)
		},
		validateLaunch: func(launchRaw, traceRaw []byte) (TraceAuthorityTranscriptDigestsV1, error) {
			return ValidateLaunchReceiptTraceAuthorityV8(contract, launchRaw, traceRaw)
		},
		validateFinalVerdict: func(raw []byte) error {
			return ValidateDomainVerdictExecutionIdentityV1(contract, raw)
		},
	}, envelope)
}

// BuildDomainVerdictV10 independently replays the active C10/L6 chain and
// emits the unchanged V3 verdict schema.
func BuildDomainVerdictV10(
	contract CaptureContractV10,
	envelope RawEvidenceOutputEnvelopeV1,
) ([]byte, error) {
	return buildDomainVerdictV3(domainVerdictAuthorityV3{
		trusted:        trustedCaptureContractV10(contract),
		contractSHA256: contract.SHA256,
		identity:       contract.ExecutionIdentityV1(),
		launchSchema:   "tetra.v1.control-seal-evidence-launch-receipt.v6",
		validateY2: func(raw []byte) error {
			return ValidateRawEvidenceReceiptExecutionIdentityV10(contract, raw)
		},
		validateLaunch: func(launchRaw, traceRaw []byte) (TraceAuthorityTranscriptDigestsV1, error) {
			return ValidateLaunchReceiptTraceAuthorityV10(contract, launchRaw, traceRaw)
		},
		validateFinalVerdict: func(raw []byte) error {
			return ValidateDomainVerdictExecutionIdentityV10(contract, raw)
		},
	}, envelope)
}

// BuildDomainVerdictV11 independently replays the active C11/L7 chain and
// emits the unchanged V3 verdict schema.
func BuildDomainVerdictV11(
	contract CaptureContractV11,
	envelope RawEvidenceOutputEnvelopeV1,
) ([]byte, error) {
	return buildDomainVerdictV3(domainVerdictAuthorityV3{
		trusted:        trustedCaptureContractV11(contract),
		contractSHA256: contract.SHA256,
		identity:       contract.ExecutionIdentityV1(),
		launchSchema:   "tetra.v1.control-seal-evidence-launch-receipt.v7",
		validateY2: func(raw []byte) error {
			return ValidateRawEvidenceReceiptExecutionIdentityV11(contract, raw)
		},
		validateLaunch: func(launchRaw, traceRaw []byte) (TraceAuthorityTranscriptDigestsV1, error) {
			return ValidateLaunchReceiptTraceAuthorityV11(contract, launchRaw, traceRaw)
		},
		validateFinalVerdict: func(raw []byte) error {
			return ValidateDomainVerdictExecutionIdentityV11(contract, raw)
		},
	}, envelope)
}

// BuildDomainVerdictV14 independently replays the active C14/L10 chain from
// the sealed envelope and exact descriptor-only runtime-input closure.
func BuildDomainVerdictV14(
	contract CaptureContractV14,
	inputs RuntimeInputBytesV14,
	envelope RawEvidenceOutputEnvelopeV1,
) ([]byte, error) {
	return buildDomainVerdictV3(domainVerdictAuthorityV3{
		trusted:        trustedCaptureContractV14(contract),
		contractSHA256: contract.SHA256,
		identity:       contract.ExecutionIdentityV1(),
		launchSchema:   "tetra.v1.control-seal-evidence-launch-receipt.v10",
		validateY2: func(raw []byte) error {
			return ValidateRawEvidenceReceiptExecutionIdentityV14(contract, raw)
		},
		validateLaunch: func(launchRaw, traceRaw []byte) (TraceAuthorityTranscriptDigestsV1, error) {
			return ValidateLaunchReceiptTraceAuthorityV14(
				contract,
				inputs,
				launchRaw,
				traceRaw,
			)
		},
		validateFinalVerdict: func(raw []byte) error {
			return ValidateDomainVerdictExecutionIdentityV14(contract, raw)
		},
	}, envelope)
}

// BuildDomainVerdictV15 independently replays the active C15/L13 chain and
// requires the retained S3 terminal capture replay before promotion.
func BuildDomainVerdictV15(
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
	envelope RawEvidenceOutputEnvelopeV1,
) ([]byte, error) {
	return buildDomainVerdictV3(domainVerdictAuthorityV3{
		trusted:        trustedCaptureContractV15(contract),
		contractSHA256: contract.SHA256,
		identity:       contract.ExecutionIdentityV1(),
		launchSchema:   "tetra.v1.control-seal-evidence-launch-receipt.v13",
		validateY2: func(raw []byte) error {
			return ValidateRawEvidenceReceiptExecutionIdentityV15(contract, raw)
		},
		validateLaunch: func(
			launchRaw []byte,
			traceRaw []byte,
		) (TraceAuthorityTranscriptDigestsV1, error) {
			return ValidateLaunchReceiptTraceAuthorityV15(
				contract,
				inputs,
				launchRaw,
				traceRaw,
			)
		},
		validateDeferredReplay: func(
			rawBundle []byte,
			launch map[string]json.RawMessage,
			snapshot map[string]json.RawMessage,
			capture map[string]json.RawMessage,
			y2 map[string]json.RawMessage,
		) error {
			return validateCaptureReadyDeferredReplayV13(
				contract,
				rawBundle,
				launch,
				snapshot,
				capture,
				y2,
			)
		},
		validateFinalVerdict: func(raw []byte) error {
			return ValidateDomainVerdictExecutionIdentityV15(contract, raw)
		},
	}, envelope)
}

func buildDomainVerdictV3(
	authority domainVerdictAuthorityV3,
	envelope RawEvidenceOutputEnvelopeV1,
) ([]byte, error) {
	if !authority.trusted || digestIsZero(authority.contractSHA256) ||
		authority.validateY2 == nil || authority.validateLaunch == nil ||
		authority.validateFinalVerdict == nil {
		return nil, failure("CSE3010", "domain-verdict contract authority is incomplete")
	}
	if envelope.CaptureContractSHA256 != authority.contractSHA256 ||
		envelope.RawBundleSHA256 != sha256.Sum256(envelope.RawBundle) ||
		envelope.Y2SHA256 != sha256.Sum256(envelope.Y2) {
		return nil, failure("CSE3010", "domain-verdict envelope metadata drifted")
	}
	rawRoot, err := ValidateRawBundleV2(envelope.RawBundle)
	if err != nil {
		return nil, err
	}
	if err := validateRawEvidenceReceiptV2(
		envelope.Y2,
		authority.contractSHA256,
		envelope.RawBundle,
		rawRoot,
	); err != nil {
		return nil, err
	}
	if err := authority.validateY2(envelope.Y2); err != nil {
		return nil, err
	}

	traceRaw, err := rawBundleObjectV2(envelope.RawBundle, "TRACE")
	if err != nil {
		return nil, err
	}
	launchRaw, err := rawBundleObjectV2(envelope.RawBundle, "L")
	if err != nil {
		return nil, err
	}
	runtimeRaw, err := rawBundleObjectV2(envelope.RawBundle, "M")
	if err != nil {
		return nil, err
	}
	snapshotRaw, err := rawBundleObjectV2(envelope.RawBundle, "S")
	if err != nil {
		return nil, err
	}
	exitRaw, err := rawBundleObjectV2(envelope.RawBundle, "E")
	if err != nil {
		return nil, err
	}
	captureRaw, err := rawBundleObjectV2(envelope.RawBundle, "X")
	if err != nil {
		return nil, err
	}

	traceDigests, err := authority.validateLaunch(launchRaw, traceRaw)
	if err != nil {
		return nil, err
	}
	traceSHA256 := sha256.Sum256(traceRaw)
	if traceDigests.ResponsePairSHA256 != traceSHA256 {
		return nil, failure("CSE3001", "signed trace replay differs from TRACE object")
	}

	y2, err := domainVerdictCanonicalObjectV3(envelope.Y2, "Y2")
	if err != nil {
		return nil, err
	}
	launch, err := domainVerdictCanonicalObjectV3(launchRaw, "L4")
	if err != nil {
		return nil, err
	}
	snapshot, err := domainVerdictCanonicalObjectV3(snapshotRaw, "S3")
	if err != nil {
		return nil, err
	}
	capture, err := domainVerdictCanonicalObjectV3(captureRaw, "X3")
	if err != nil {
		return nil, err
	}

	if err := domainVerdictValidateFixedSourcesV3(
		authority.launchSchema, launch, snapshot, capture, y2,
	); err != nil {
		return nil, err
	}
	identity := authority.identity
	launchSHA256 := sha256.Sum256(launchRaw)
	runtimeSHA256 := sha256.Sum256(runtimeRaw)
	snapshotSHA256 := sha256.Sum256(snapshotRaw)
	exitSHA256 := sha256.Sum256(exitRaw)
	captureSHA256 := sha256.Sum256(captureRaw)
	rawBundleSHA256 := sha256.Sum256(envelope.RawBundle)
	rawReceiptSHA256 := sha256.Sum256(envelope.Y2)

	if err := domainVerdictValidateIdentitySourcesV3(
		identity,
		authority.contractSHA256,
		launch,
		snapshot,
		capture,
	); err != nil {
		return nil, err
	}
	for _, equality := range []struct {
		name string
		want [32]byte
		in   []map[string]json.RawMessage
	}{
		{"trace_receipt_pair_sha256", traceSHA256, []map[string]json.RawMessage{launch, snapshot, capture, y2}},
		{"controller_launch_receipt_sha256", launchSHA256, []map[string]json.RawMessage{snapshot, capture, y2}},
		{"control_seal_snapshot_receipt_sha256", snapshotSHA256, []map[string]json.RawMessage{capture, y2}},
		{"candidate_exit_receipt_sha256", exitSHA256, []map[string]json.RawMessage{capture, y2}},
		{"control_seal_capture_receipt_sha256", captureSHA256, []map[string]json.RawMessage{y2}},
		{"raw_runtime_receipt_sha256", runtimeSHA256, []map[string]json.RawMessage{y2}},
		{"raw_bundle_sha256", rawBundleSHA256, []map[string]json.RawMessage{y2}},
		{"raw_evidence_root_sha256", rawRoot, []map[string]json.RawMessage{y2}},
	} {
		if err := domainVerdictRequireDigestEqualityV3(equality.name, equality.want, equality.in...); err != nil {
			return nil, err
		}
	}

	captureReadySHA256, err := domainVerdictSharedDigestV3(
		"capture_ready_sha256",
		launch,
		snapshot,
		capture,
		y2,
	)
	if err != nil {
		return nil, err
	}
	procExchangeRootSHA256, err := domainVerdictSharedDigestV3(
		"proc_exchange_root_sha256",
		launch,
		snapshot,
		capture,
		y2,
	)
	if err != nil {
		return nil, err
	}
	workerProcReadySHA256, err := domainVerdictSharedDigestV3(
		"worker_proc_ready_sha256",
		launch,
		snapshot,
		capture,
		y2,
	)
	if err != nil {
		return nil, err
	}
	descriptorCloseSHA256, err := domainVerdictSharedDigestV3(
		"descriptor_close_proof_sha256",
		snapshot,
		capture,
		y2,
	)
	if err != nil {
		return nil, err
	}
	oldMMRevocationSHA256, err := domainVerdictSharedDigestV3(
		"old_mm_revocation_probe_sha256",
		snapshot,
		capture,
		y2,
	)
	if err != nil {
		return nil, err
	}

	planEntryCount, err := domainVerdictUintV3(snapshot, "plan_entry_count")
	if err != nil || planEntryCount < 5 || planEntryCount > 4_104 {
		return nil, failure("CSE3005", "S3 plan entry count is outside 5..4104")
	}
	planSerializedBytes, err := domainVerdictUintV3(snapshot, "plan_serialized_bytes")
	if err != nil || planSerializedBytes != 64+planEntryCount*128 ||
		planSerializedBytes < 320 || planSerializedBytes > 525_376 {
		return nil, failure("CSE3005", "S3 serialized plan relation drifted")
	}
	if authority.validateDeferredReplay != nil {
		if err := authority.validateDeferredReplay(
			envelope.RawBundle,
			launch,
			snapshot,
			capture,
			y2,
		); err != nil {
			return nil, err
		}
	}
	rawLogicalBytes, err := domainVerdictSemanticU64V3(y2, "raw_logical_bytes_u64")
	if err != nil || rawLogicalBytes != binaryRawLogicalBytesV3(envelope.RawBundle) {
		return nil, failure("CSE3007", "Y2 raw logical-byte projection drifted")
	}
	capturedNS, err := domainVerdictSemanticU64V3(y2, "captured_monotonic_ns_u64")
	if err != nil {
		return nil, err
	}
	producedNS, err := domainVerdictMonotonicNowV3()
	if err != nil || producedNS <= capturedNS {
		return nil, failure("CSE3010", "verdict monotonic time does not follow Y2")
	}

	verdict := map[string]any{
		"schema":                                              "tetra.v1.control-seal-domain-verdict.v3",
		"protocol_abi":                                        3,
		"attempt_binding_sha256":                              domainVerdictDigestTextV3(identity.AttemptBindingSHA256),
		"execution_generation_id":                             domainVerdictDigestTextV3(identity.ExecutionGenerationID),
		"validator_executable_binding_sha256":                 domainVerdictDigestTextV3(identity.ValidatorExecutableBindingSHA256),
		"control_seal_capture_contract_sha256":                domainVerdictDigestTextV3(authority.contractSHA256),
		"control_seal_capture_receipt_sha256":                 domainVerdictDigestTextV3(captureSHA256),
		"control_seal_raw_evidence_receipt_sha256":            domainVerdictDigestTextV3(rawReceiptSHA256),
		"trace_receipt_pair_sha256":                           domainVerdictDigestTextV3(traceSHA256),
		"capture_ready_sha256":                                domainVerdictDigestTextV3(captureReadySHA256),
		"proc_exchange_root_sha256":                           domainVerdictDigestTextV3(procExchangeRootSHA256),
		"worker_proc_ready_sha256":                            domainVerdictDigestTextV3(workerProcReadySHA256),
		"controller_launch_receipt_sha256":                    domainVerdictDigestTextV3(launchSHA256),
		"control_seal_snapshot_receipt_sha256":                domainVerdictDigestTextV3(snapshotSHA256),
		"candidate_exit_receipt_sha256":                       domainVerdictDigestTextV3(exitSHA256),
		"raw_evidence_root_sha256":                            domainVerdictDigestTextV3(rawRoot),
		"raw_runtime_receipt_sha256":                          domainVerdictDigestTextV3(runtimeSHA256),
		"raw_bundle_sha256":                                   domainVerdictDigestTextV3(rawBundleSHA256),
		"raw_bundle_bytes_u64":                                "3510272",
		"raw_logical_bytes_u64":                               strconv.FormatUint(rawLogicalBytes, 10),
		"raw_object_count":                                    14,
		"source_tree_sha256":                                  domainVerdictDigestTextV3(identity.SourceTreeSHA256),
		"head_commit":                                         domainVerdictDigestTextV3(identity.HeadCommitSHA256),
		"dirty":                                               false,
		"plan_entry_count":                                    planEntryCount,
		"plan_serialized_bytes":                               planSerializedBytes,
		"plan_tail_zero":                                      true,
		"proc_mem_fmode_bit":                                  30,
		"proc_mem_pread64_passes":                             2,
		"proc_mem_pread64_successful_read_count":              22,
		"proc_mem_pread64_syscall_attempt_count":              22,
		"proc_mem_pread64_bytes_u64":                          "1073152",
		"proc_mem_pread64_retry":                              "FORBIDDEN",
		"descriptor_close_proof_sha256":                       domainVerdictDigestTextV3(descriptorCloseSHA256),
		"old_mm_revocation_probe_sha256":                      domainVerdictDigestTextV3(oldMMRevocationSHA256),
		"old_mm_revocation_replayed":                          true,
		"proc_capability_live_at_verdict":                     false,
		"candidate_control_channel_closed_before_receipt_use": true,
		"direct_proc_channel_closed_before_activation":        true,
		"raw_evidence_sealed_before_verdict":                  true,
		"verdict_generated_after_raw_evidence_receipt":        true,
	}
	claimVectorSHA256, err := domainVerdictClaimVectorV3(verdict)
	if err != nil {
		return nil, err
	}
	verdict["claim_vector_sha256"] = domainVerdictDigestTextV3(claimVectorSHA256)
	verdict["verdict"] = "PASS"
	verdict["failure_code"] = "NONE"
	verdict["technical_promotion_eligible"] = true
	verdict["external_publication_authorized"] = false
	verdict["produced_monotonic_ns_u64"] = strconv.FormatUint(producedNS, 10)

	encoded, err := json.Marshal(verdict)
	if err != nil {
		return nil, failure("CSE3010", "encode domain verdict: %v", err)
	}
	result, err := canonical.CanonicalizeBounded(encoded, domainVerdictMaxBytesV3)
	if err != nil {
		return nil, failure("CSE3010", "canonicalize domain verdict: %v", err)
	}
	if err := authority.validateFinalVerdict(result); err != nil {
		return nil, err
	}
	return result, nil
}

func rawBundleObjectV2(raw []byte, name string) ([]byte, error) {
	for index, layout := range rawBundleLayoutV2 {
		if layout.name != name {
			continue
		}
		rowOffset := rawBundleIndexOffsetV2 + index*rawBundleRowBytesV2
		if len(raw) != RawBundleBytesV2 || rowOffset+32 > len(raw) {
			break
		}
		logical := binaryRawBundleU64V3(raw, rowOffset+24)
		if logical == 0 || logical > layout.slot || layout.offset+logical > uint64(len(raw)) {
			break
		}
		return raw[layout.offset : layout.offset+logical], nil
	}
	return nil, failure("CSE3007", "raw bundle object %s is unavailable", name)
}

func domainVerdictCanonicalObjectV3(
	raw []byte,
	label string,
) (map[string]json.RawMessage, error) {
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, rawBundleJSONSlotV2)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return nil, failure("CSE3009", "%s is not exact canonical JSON", label)
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, failure("CSE3009", "decode %s: %v", label, err)
	}
	return root, nil
}

func domainVerdictValidateFixedSourcesV3(
	launchSchema string,
	launch map[string]json.RawMessage,
	snapshot map[string]json.RawMessage,
	capture map[string]json.RawMessage,
	y2 map[string]json.RawMessage,
) error {
	for _, row := range []struct {
		root  map[string]json.RawMessage
		name  string
		value any
	}{
		{launch, "schema", launchSchema},
		{launch, "status", "TRACE_READY_BOOTSTRAP_PROC_EXCHANGE_CLOSED"},
		{launch, "protocol_abi", 3},
		{launch, "candidate_control_channel_closed_before_receipt_use", true},
		{launch, "promotion_eligible", false},
		{snapshot, "schema", "tetra.v1.control-seal-snapshot-receipt.v3"},
		{snapshot, "status", "SNAPSHOT_CAPTURED_AND_PROC_FDS_CLOSED"},
		{snapshot, "protocol_abi", 3},
		{snapshot, "dirty", false},
		{snapshot, "worker_control_channel_closed_before_capture", true},
		{snapshot, "direct_proc_channel_closed_before_activation", true},
		{snapshot, "proc_mem_fmode_bit", 30},
		{snapshot, "proc_mem_read_only", true},
		{snapshot, "proc_mem_write_probe_errno", "EBADF"},
		{snapshot, "proc_mem_write_probe_no_change", true},
		{snapshot, "old_mm_revoked_bit", 33},
		{snapshot, "proc_mem_pread64_passes", 2},
		{snapshot, "proc_mem_pread64_successful_read_count", 22},
		{snapshot, "proc_mem_pread64_syscall_attempt_count", 22},
		{snapshot, "proc_mem_pread64_bytes_u64", "1073152"},
		{snapshot, "proc_mem_pread64_retry", "FORBIDDEN"},
		{snapshot, "plan_tail_zero", true},
		{snapshot, "candidate_source_fds_closed", true},
		{snapshot, "worker_target_fds_closed", true},
		{snapshot, "proc_capability_live_after_capture", false},
		{snapshot, "promotion_eligible", false},
		{capture, "schema", "tetra.v1.control-seal-capture-receipt.v3"},
		{capture, "status", "CAPTURE_CLOSED_NONPROMOTABLE_PENDING_VERDICT"},
		{capture, "protocol_abi", 3},
		{capture, "candidate_source_fds_closed", true},
		{capture, "worker_target_fds_closed", true},
		{capture, "old_mm_revocation_replayed", true},
		{capture, "proc_capability_live_after_capture", false},
		{capture, "promotion_eligible", false},
		{y2, "schema", "tetra.v1.control-seal-raw-evidence-receipt.v2"},
		{y2, "dirty", false},
		{y2, "raw_evidence_sealed_before_verdict", true},
		{y2, "domain_verdict_emitted", false},
		{y2, "promotion_eligible", false},
	} {
		if err := domainVerdictExactValueV3(row.root, row.name, row.value); err != nil {
			return err
		}
	}
	return nil
}

func domainVerdictValidateIdentitySourcesV3(
	identity ExecutionIdentityV1,
	contractSHA256 [32]byte,
	launch map[string]json.RawMessage,
	snapshot map[string]json.RawMessage,
	capture map[string]json.RawMessage,
) error {
	for _, row := range []struct {
		name string
		want [32]byte
		in   []map[string]json.RawMessage
	}{
		{"attempt_binding_sha256", identity.AttemptBindingSHA256, []map[string]json.RawMessage{launch, snapshot, capture}},
		{"execution_generation_id", identity.ExecutionGenerationID, []map[string]json.RawMessage{launch, snapshot, capture}},
		{"head_commit", identity.HeadCommitSHA256, []map[string]json.RawMessage{launch, snapshot}},
		{"source_tree_sha256", identity.SourceTreeSHA256, []map[string]json.RawMessage{launch, snapshot, capture}},
		{"capture_contract_sha256", contractSHA256, []map[string]json.RawMessage{launch}},
		{"control_seal_capture_contract_sha256", contractSHA256, []map[string]json.RawMessage{snapshot, capture}},
	} {
		if err := domainVerdictRequireDigestEqualityV3(row.name, row.want, row.in...); err != nil {
			return err
		}
	}
	return nil
}

func domainVerdictSharedDigestV3(
	name string,
	roots ...map[string]json.RawMessage,
) ([32]byte, error) {
	if len(roots) == 0 {
		return [32]byte{}, failure("CSE3008", "no source for equality %s", name)
	}
	want, err := domainVerdictDigestV3(roots[0], name)
	if err != nil {
		return [32]byte{}, err
	}
	if err := domainVerdictRequireDigestEqualityV3(name, want, roots[1:]...); err != nil {
		return [32]byte{}, err
	}
	return want, nil
}

func domainVerdictRequireDigestEqualityV3(
	name string,
	want [32]byte,
	roots ...map[string]json.RawMessage,
) error {
	if digestIsZero(want) {
		return failure("CSE3008", "domain-verdict equality %s is zero", name)
	}
	for _, root := range roots {
		got, err := domainVerdictDigestV3(root, name)
		if err != nil || got != want {
			return failure("CSE3008", "domain-verdict equality %s failed", name)
		}
	}
	return nil
}

func domainVerdictDigestV3(
	root map[string]json.RawMessage,
	name string,
) ([32]byte, error) {
	var text string
	if len(root[name]) == 0 || json.Unmarshal(root[name], &text) != nil {
		return [32]byte{}, failure("CSE3009", "domain-verdict source %s is not text", name)
	}
	value, err := decodeDigestV6(text)
	if err != nil || digestIsZero(value) {
		return [32]byte{}, failure("CSE3009", "domain-verdict source %s is not a digest", name)
	}
	return value, nil
}

func domainVerdictExactValueV3(
	root map[string]json.RawMessage,
	name string,
	want any,
) error {
	encoded, err := json.Marshal(want)
	if err != nil || !bytes.Equal(root[name], encoded) {
		return failure("CSE3009", "domain-verdict source field %s drifted", name)
	}
	return nil
}

func domainVerdictUintV3(
	root map[string]json.RawMessage,
	name string,
) (uint64, error) {
	var value uint64
	if len(root[name]) == 0 || json.Unmarshal(root[name], &value) != nil {
		return 0, failure("CSE3009", "domain-verdict source %s is not an exact u64", name)
	}
	return value, nil
}

func domainVerdictSemanticU64V3(
	root map[string]json.RawMessage,
	name string,
) (uint64, error) {
	var text string
	if len(root[name]) == 0 || json.Unmarshal(root[name], &text) != nil {
		return 0, failure("CSE3009", "domain-verdict source %s is not semantic-u64 text", name)
	}
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil || value == 0 || strconv.FormatUint(value, 10) != text {
		return 0, failure("CSE3009", "domain-verdict source %s is not canonical semantic-u64 text", name)
	}
	return value, nil
}

func domainVerdictClaimVectorV3(verdict map[string]any) ([32]byte, error) {
	claims := make(map[string]any, len(verdict)+1)
	claims["profile"] = "TETRA_CONTROL_SEAL_DOMAIN_CLAIM_VECTOR_V3"
	for name, value := range verdict {
		claims[name] = value
	}
	encoded, err := json.Marshal(claims)
	if err != nil {
		return [32]byte{}, failure("CSE3010", "encode domain claim vector: %v", err)
	}
	canonicalClaims, err := canonical.CanonicalizeBounded(encoded, domainVerdictMaxBytesV3)
	if err != nil {
		return [32]byte{}, failure("CSE3010", "canonicalize domain claim vector: %v", err)
	}
	preimage := append([]byte("tetra.control-seal.domain-claim-vector.v3\x00"), canonicalClaims...)
	return sha256.Sum256(preimage), nil
}

func domainVerdictDigestTextV3(value [32]byte) string {
	return hex.EncodeToString(value[:])
}

func binaryRawLogicalBytesV3(raw []byte) uint64 {
	return binaryRawBundleU64V3(raw, 64)
}

func binaryRawBundleU64V3(raw []byte, offset int) uint64 {
	if offset < 0 || offset+8 > len(raw) {
		return 0
	}
	return uint64(raw[offset]) |
		uint64(raw[offset+1])<<8 |
		uint64(raw[offset+2])<<16 |
		uint64(raw[offset+3])<<24 |
		uint64(raw[offset+4])<<32 |
		uint64(raw[offset+5])<<40 |
		uint64(raw[offset+6])<<48 |
		uint64(raw[offset+7])<<56
}
