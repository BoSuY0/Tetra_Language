package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"testing"
)

func TestCSE3001CaptureContractV7BindsRawOutputEnvelopeProjection(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	raw := captureContractV7RuntimeFixture(t, inputs)
	contract, err := ParseCaptureContractV7(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.SHA256 != sha256.Sum256(raw) {
		t.Fatal("C7 capture-contract digest drifted")
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	profile := value["raw_evidence_output_envelope_profile"].(map[string]any)
	profile["y2_offset_u64"] = "3514369"
	mutated := canonicalJSONV6(t, value)
	if _, err := ParseCaptureContractV7(mutated); FailureCode(err) != "CSE3001" {
		t.Fatalf("C7 envelope mutation failure = %v, want CSE3001", err)
	}
	if _, err := ParseCaptureContractV6(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C7 accepted as C6: %v", err)
	}
}

func TestCSE3009RawEvidenceOutputEnvelopeV1ExactRoundTrip(t *testing.T) {
	contractSHA := testDigest("c7-contract")
	bundle, y2 := rawOutputEnvelopeFixtureV1(t, contractSHA)
	raw, root, err := BuildRawEvidenceOutputEnvelopeV1(contractSHA, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != RawEvidenceOutputEnvelopeBytesV1 ||
		string(raw[:8]) != "T4CSOUT1" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint64(raw[16:24]) != RawEvidenceOutputEnvelopeBytesV1 ||
		binary.LittleEndian.Uint64(raw[40:48]) != RawEvidenceOutputY2OffsetV1 ||
		binary.LittleEndian.Uint64(raw[56:64]) != uint64(len(y2)) {
		t.Fatalf("raw-output envelope fixed bytes drifted")
	}
	parsed, err := ParseRawEvidenceOutputEnvelopeV1(raw, contractSHA)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.RootSHA256 != root ||
		parsed.RawBundleSHA256 != sha256.Sum256(bundle) ||
		parsed.Y2SHA256 != sha256.Sum256(y2) ||
		!equalBytesV1(parsed.RawBundle, bundle) ||
		!equalBytesV1(parsed.Y2, y2) {
		t.Fatal("raw-output envelope round trip drifted")
	}

	for name, offset := range map[string]int{
		"magic":          0,
		"abi":            8,
		"total":          16,
		"bundle-offset":  24,
		"bundle-bytes":   32,
		"y2-offset":      40,
		"y2-slot":        48,
		"y2-logical":     56,
		"contract":       64,
		"bundle-digest":  96,
		"y2-digest":      128,
		"root":           160,
		"reserved":       192,
		"bundle-payload": RawEvidenceOutputRawBundleOffsetV1,
		"y2-payload":     RawEvidenceOutputY2OffsetV1,
		"y2-tail":        RawEvidenceOutputEnvelopeBytesV1 - 1,
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), raw...)
			mutated[offset] ^= 1
			if _, err := ParseRawEvidenceOutputEnvelopeV1(
				mutated,
				contractSHA,
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("mutation failure = %v, want CSE3009", err)
			}
		})
	}
}

func TestCSE3009RawEvidenceOutputEnvelopeV1RejectsY2Substitution(t *testing.T) {
	contractSHA := testDigest("c7-contract")
	bundle, y2 := rawOutputEnvelopeFixtureV1(t, contractSHA)
	var receipt map[string]any
	if err := json.Unmarshal(y2, &receipt); err != nil {
		t.Fatal(err)
	}
	receipt["raw_bundle_sha256"] = hexDigestV6([]byte("substitute"))
	mutated := canonicalJSONV6(t, receipt)
	if _, _, err := BuildRawEvidenceOutputEnvelopeV1(
		contractSHA,
		bundle,
		mutated,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("Y2 substitution failure = %v, want CSE3009", err)
	}
}

func TestCSE3009RawEvidenceOutputEnvelopeV8BindsC8ExecutionIdentity(t *testing.T) {
	contract, err := ParseCaptureContractV8(captureContractV8RuntimeFixture(
		t,
		runtimeInputBytesV6Fixture(),
		[]byte("capture-producer-executable"),
	))
	if err != nil {
		t.Fatal(err)
	}
	bundle, y2 := rawOutputEnvelopeFixtureBoundV1(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1(),
	)
	raw, root, err := BuildRawEvidenceOutputEnvelopeV8(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRawEvidenceOutputEnvelopeV8(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.RootSHA256 != root {
		t.Fatal("C8 raw-output envelope root drifted")
	}

	var receipt map[string]any
	if err := json.Unmarshal(y2, &receipt); err != nil {
		t.Fatal(err)
	}
	receipt["head_commit"] = hexDigestV6([]byte("changed-head"))
	mutated := canonicalJSONV6(t, receipt)
	if _, _, err := BuildRawEvidenceOutputEnvelopeV8(
		contract,
		bundle,
		mutated,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("C8 Y2 identity substitution failure = %v, want CSE3009", err)
	}
}

func TestCSE3009RawEvidenceOutputEnvelopeV10RejectsHistoricalLineage(t *testing.T) {
	contract, err := ParseCaptureContractV10(captureContractV10RuntimeFixture(
		t,
		runtimeInputBytesV6Fixture(),
		[]byte("capture-producer-executable-v10-envelope"),
	))
	if err != nil {
		t.Fatal(err)
	}
	bundle, y2 := rawOutputEnvelopeFixtureBoundV1(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1(),
	)
	raw, root, err := BuildRawEvidenceOutputEnvelopeV10(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRawEvidenceOutputEnvelopeV10(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.RootSHA256 != root {
		t.Fatal("C10 raw-output envelope root drifted")
	}
	if _, err := ParseRawEvidenceOutputEnvelopeV8(raw, CaptureContractV8{}); FailureCode(err) != "CSE3009" {
		t.Fatalf("C10 envelope accepted through historical C8: %v", err)
	}

	var receipt map[string]any
	if err := json.Unmarshal(y2, &receipt); err != nil {
		t.Fatal(err)
	}
	receipt["capture_producer_binding_sha256"] = hexDigestV6([]byte("substitute-producer"))
	mutated := canonicalJSONV6(t, receipt)
	if _, _, err := BuildRawEvidenceOutputEnvelopeV10(
		contract,
		bundle,
		mutated,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("C10 Y2 identity substitution failure = %v, want CSE3009", err)
	}
}

func TestCSE3010DomainVerdictV3IsIndependentC8Projection(t *testing.T) {
	contract := traceAuthorityContractV8Fixture(t)
	bundle, y2 := rawOutputEnvelopeFixtureFullV8(t, contract)
	raw, _, err := BuildRawEvidenceOutputEnvelopeV8(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := ParseRawEvidenceOutputEnvelopeV8(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	verdict, err := BuildDomainVerdictV3(contract, envelope)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateDomainVerdictExecutionIdentityV1(contract, verdict); err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(verdict, &root); err != nil {
		t.Fatal(err)
	}
	if len(root) != 47 ||
		root["schema"] != "tetra.v1.control-seal-domain-verdict.v3" ||
		root["verdict"] != "PASS" ||
		root["failure_code"] != "NONE" ||
		root["technical_promotion_eligible"] != true ||
		root["external_publication_authorized"] != false {
		t.Fatalf("V3 verdict shape drifted: %#v", root)
	}
	entries, ok := root["plan_entry_count"].(float64)
	serialized, okSerialized := root["plan_serialized_bytes"].(float64)
	if !ok || !okSerialized || serialized != 64+entries*128 {
		t.Fatalf("V3 plan projection drifted: entries=%v bytes=%v", entries, serialized)
	}
}

func captureContractV7RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
) []byte {
	t.Helper()
	schemaRaw, err := os.ReadFile(
		"../../../docs/contracts/release/control-seal-capture-contract.v7.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	digests := runtimeInputDigestStringsV6(inputs)
	seed := sha256.Sum256([]byte("tetra trace authority runtime-input test key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	var publicKey [ed25519.PublicKeySize]byte
	copy(publicKey[:], privateKey[ed25519.SeedSize:])
	keyID := TraceAuthorityKeyIDV1(publicKey)
	value := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		property := schema.Properties[name]
		if constant, ok := property["const"]; ok {
			value[name] = constant
			continue
		}
		switch name {
		case "delegated_proc_fd_table":
			value[name] = delegatedProcFDTableV6Fixture()
		case "trace_authority_public_key_ed25519_hex":
			value[name] = hex.EncodeToString(publicKey[:])
		case "trace_authority_key_id_sha256":
			value[name] = hex.EncodeToString(keyID[:])
		default:
			if digest, ok := digests[name]; ok {
				value[name] = digest
			} else {
				value[name] = hexDigestV6([]byte("fixture:" + name))
			}
		}
	}
	return canonicalJSONV6(t, value)
}

func rawOutputEnvelopeFixtureV1(
	t *testing.T,
	contractSHA [32]byte,
) ([]byte, []byte) {
	snapshotInput := testSnapshotInput()
	return rawOutputEnvelopeFixtureBoundV1(t, contractSHA, ExecutionIdentityV1{
		AttemptBindingSHA256:         snapshotInput.AttemptBindingSHA256,
		ExecutionGenerationID:        snapshotInput.ExecutionGenerationID,
		HeadCommitSHA256:             sha256.Sum256([]byte("head")),
		SourceTreeSHA256:             sha256.Sum256([]byte("tree")),
		CaptureProducerBindingSHA256: sha256.Sum256([]byte("producer")),
	})
}

func rawOutputEnvelopeFixtureBoundV1(
	t *testing.T,
	contractSHA [32]byte,
	identity ExecutionIdentityV1,
) ([]byte, []byte) {
	return rawOutputEnvelopeFixtureObjectsV1(
		t,
		contractSHA,
		identity,
		testTracePair(),
		[]byte("{\"schema\":\"L4\"}"),
	)
}

func rawOutputEnvelopeFixtureFullV8(
	t *testing.T,
	contract CaptureContractV8,
) ([]byte, []byte) {
	t.Helper()
	transcript := traceAuthorityTranscriptFixtureForContractAndAttempt(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
	)
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	launch, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	launch["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v4"
	launch["attempt_binding_sha256"] = digestTextV1(identity.AttemptBindingSHA256)
	launch["execution_generation_id"] = digestTextV1(identity.ExecutionGenerationID)
	launch["head_commit"] = digestTextV1(identity.HeadCommitSHA256)
	launch["source_tree_sha256"] = digestTextV1(identity.SourceTreeSHA256)
	launch["dirty"] = false
	launch["status"] = "TRACE_READY_BOOTSTRAP_PROC_EXCHANGE_CLOSED"
	launch["protocol_abi"] = 3
	launch["capture_ready_sha256"] = hexDigestV6([]byte("ready"))
	launch["proc_exchange_root_sha256"] = hexDigestV6([]byte("exchange"))
	launch["worker_proc_ready_sha256"] = hexDigestV6([]byte("worker-ready"))
	launch["candidate_control_channel_closed_before_receipt_use"] = true
	launch["promotion_eligible"] = false
	return rawOutputEnvelopeFixtureObjectsFullV8(
		t,
		contract.SHA256,
		identity,
		tracePair,
		canonicalJSONV6(t, launch),
	)
}

func rawOutputEnvelopeFixtureObjectsFullV8(
	t *testing.T,
	contractSHA [32]byte,
	identity ExecutionIdentityV1,
	tracePair []byte,
	launchReceipt []byte,
) ([]byte, []byte) {
	t.Helper()
	snapshotInput := testSnapshotInput()
	snapshotInput.AttemptBindingSHA256 = identity.AttemptBindingSHA256
	snapshotInput.ExecutionGenerationID = identity.ExecutionGenerationID
	snapshotInput.CaptureContractSHA256 = contractSHA
	snapshot, err := BuildSnapshotContainerV1(snapshotInput)
	if err != nil {
		t.Fatal(err)
	}
	traceSHA256 := sha256.Sum256(tracePair)
	launchSHA256 := sha256.Sum256(launchReceipt)
	exitReceipt := canonicalJSONV6(t, map[string]any{"schema": "E"})
	exitSHA256 := sha256.Sum256(exitReceipt)
	captureReadySHA256 := sha256.Sum256([]byte("ready"))
	procExchangeRootSHA256 := sha256.Sum256([]byte("exchange"))
	workerProcReadySHA256 := sha256.Sum256([]byte("worker-ready"))
	descriptorCloseSHA256 := sha256.Sum256([]byte("close-proof"))
	oldMMRevocationSHA256 := sha256.Sum256([]byte("revocation"))
	snapshotReceipt := canonicalJSONV6(t, map[string]any{
		"schema":                               "tetra.v1.control-seal-snapshot-receipt.v3",
		"status":                               "SNAPSHOT_CAPTURED_AND_PROC_FDS_CLOSED",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(identity.ExecutionGenerationID),
		"head_commit":                          digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"dirty":                                false,
		"control_seal_capture_contract_sha256": digestTextV1(contractSHA),
		"controller_launch_receipt_sha256":     digestTextV1(launchSHA256),
		"trace_receipt_pair_sha256":            digestTextV1(traceSHA256),
		"capture_ready_sha256":                 digestTextV1(captureReadySHA256),
		"worker_control_channel_closed_before_capture": true,
		"proc_exchange_root_sha256":                    digestTextV1(procExchangeRootSHA256),
		"worker_proc_ready_sha256":                     digestTextV1(workerProcReadySHA256),
		"direct_proc_channel_closed_before_activation": true,
		"proc_mem_fmode_bit":                           30,
		"proc_mem_read_only":                           true,
		"proc_mem_write_probe_errno":                   "EBADF",
		"proc_mem_write_probe_no_change":               true,
		"old_mm_revoked_bit":                           33,
		"old_mm_revocation_probe_sha256":               digestTextV1(oldMMRevocationSHA256),
		"proc_mem_pread64_passes":                      2,
		"proc_mem_pread64_successful_read_count":       22,
		"proc_mem_pread64_syscall_attempt_count":       22,
		"proc_mem_pread64_bytes_u64":                   "1073152",
		"proc_mem_pread64_retry":                       "FORBIDDEN",
		"plan_entry_count":                             5,
		"plan_serialized_bytes":                        704,
		"plan_tail_zero":                               true,
		"candidate_source_fds_closed":                  true,
		"worker_target_fds_closed":                     true,
		"proc_capability_live_after_capture":           false,
		"descriptor_close_proof_sha256":                digestTextV1(descriptorCloseSHA256),
		"promotion_eligible":                           false,
	})
	snapshotSHA256 := sha256.Sum256(snapshotReceipt)
	captureReceipt := canonicalJSONV6(t, map[string]any{
		"schema":                               "tetra.v1.control-seal-capture-receipt.v3",
		"status":                               "CAPTURE_CLOSED_NONPROMOTABLE_PENDING_VERDICT",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(identity.ExecutionGenerationID),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"control_seal_capture_contract_sha256": digestTextV1(contractSHA),
		"controller_launch_receipt_sha256":     digestTextV1(launchSHA256),
		"control_seal_snapshot_receipt_sha256": digestTextV1(snapshotSHA256),
		"candidate_exit_receipt_sha256":        digestTextV1(exitSHA256),
		"trace_receipt_pair_sha256":            digestTextV1(traceSHA256),
		"capture_ready_sha256":                 digestTextV1(captureReadySHA256),
		"proc_exchange_root_sha256":            digestTextV1(procExchangeRootSHA256),
		"worker_proc_ready_sha256":             digestTextV1(workerProcReadySHA256),
		"candidate_source_fds_closed":          true,
		"worker_target_fds_closed":             true,
		"descriptor_close_proof_sha256":        digestTextV1(descriptorCloseSHA256),
		"old_mm_revocation_probe_sha256":       digestTextV1(oldMMRevocationSHA256),
		"old_mm_revocation_replayed":           true,
		"proc_capability_live_after_capture":   false,
		"promotion_eligible":                   false,
	})
	bundle, root, err := BuildRawBundleV2(RawBundleInputV2{
		SnapshotContainer:     snapshot,
		TraceReceiptPair:      tracePair,
		LaunchReceipt:         launchReceipt,
		SnapshotReceipt:       snapshotReceipt,
		ExitReceipt:           exitReceipt,
		CaptureReceipt:        captureReceipt,
		AttemptBindingSHA256:  snapshotInput.AttemptBindingSHA256,
		ExecutionGenerationID: snapshotInput.ExecutionGenerationID,
		CaptureContractSHA256: contractSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	receipt := map[string]any{
		"schema":                               "tetra.v1.control-seal-raw-evidence-receipt.v2",
		"status":                               "RAW_EVIDENCE_SEALED_PENDING_SEPARATE_VERDICT",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(identity.ExecutionGenerationID),
		"head_commit":                          digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"dirty":                                false,
		"capture_producer_binding_sha256":      digestTextV1(identity.CaptureProducerBindingSHA256),
		"control_seal_capture_contract_sha256": digestTextV1(contractSHA),
		"trace_receipt_pair_sha256":            digestTextV1(digestAt(bundle, 208)),
		"capture_ready_sha256":                 digestTextV1(captureReadySHA256),
		"proc_exchange_root_sha256":            digestTextV1(procExchangeRootSHA256),
		"worker_proc_ready_sha256":             digestTextV1(workerProcReadySHA256),
		"controller_launch_receipt_sha256":     digestTextV1(digestAt(bundle, 240)),
		"raw_runtime_receipt_sha256":           digestTextV1(digestAt(bundle, 272)),
		"control_seal_snapshot_receipt_sha256": digestTextV1(digestAt(bundle, 304)),
		"candidate_exit_receipt_sha256":        digestTextV1(digestAt(bundle, 336)),
		"control_seal_capture_receipt_sha256":  digestTextV1(digestAt(bundle, 368)),
		"declared_output_receipts":             []string{"TRACE", "L", "M", "S", "E", "X"},
		"raw_bundle_sha256":                    hexDigestV6(bundle),
		"raw_bundle_bytes_u64":                 "3510272",
		"raw_logical_bytes_u64":                strconv.FormatUint(binary.LittleEndian.Uint64(bundle[64:72]), 10),
		"raw_object_count":                     14,
		"raw_evidence_root_sha256":             digestTextV1(root),
		"raw_bundle_final_state_sha256":        hexDigestV6([]byte("bundle-final")),
		"capture_report_final_state_sha256":    hexDigestV6([]byte("capture-final")),
		"descriptor_close_proof_sha256":        digestTextV1(descriptorCloseSHA256),
		"old_mm_revocation_probe_sha256":       digestTextV1(oldMMRevocationSHA256),
		"raw_evidence_sealed_before_verdict":   true,
		"domain_verdict_emitted":               false,
		"captured_monotonic_ns_u64":            "100",
		"promotion_eligible":                   false,
	}
	return bundle, canonicalJSONV6(t, receipt)
}

func rawOutputEnvelopeFixtureObjectsV1(
	t *testing.T,
	contractSHA [32]byte,
	identity ExecutionIdentityV1,
	tracePair []byte,
	launchReceipt []byte,
) ([]byte, []byte) {
	t.Helper()
	snapshotInput := testSnapshotInput()
	snapshotInput.AttemptBindingSHA256 = identity.AttemptBindingSHA256
	snapshotInput.ExecutionGenerationID = identity.ExecutionGenerationID
	snapshotInput.CaptureContractSHA256 = contractSHA
	snapshot, err := BuildSnapshotContainerV1(snapshotInput)
	if err != nil {
		t.Fatal(err)
	}
	snapshotReceipt := canonicalJSONV6(t, map[string]any{
		"schema":                                       "tetra.v1.control-seal-snapshot-receipt.v3",
		"plan_entry_count":                             5,
		"plan_serialized_bytes":                        704,
		"plan_tail_zero":                               true,
		"descriptor_close_proof_sha256":                hexDigestV6([]byte("close-proof")),
		"old_mm_revocation_probe_sha256":               hexDigestV6([]byte("revocation")),
		"candidate_source_fds_closed":                  true,
		"worker_target_fds_closed":                     true,
		"direct_proc_channel_closed_before_activation": true,
	})
	bundle, root, err := BuildRawBundleV2(RawBundleInputV2{
		SnapshotContainer:     snapshot,
		TraceReceiptPair:      tracePair,
		LaunchReceipt:         launchReceipt,
		SnapshotReceipt:       snapshotReceipt,
		ExitReceipt:           []byte("{\"schema\":\"E\"}"),
		CaptureReceipt:        []byte("{\"schema\":\"X3\"}"),
		AttemptBindingSHA256:  snapshotInput.AttemptBindingSHA256,
		ExecutionGenerationID: snapshotInput.ExecutionGenerationID,
		CaptureContractSHA256: contractSHA,
	})
	if err != nil {
		t.Fatal(err)
	}
	receipt := map[string]any{
		"schema":                               "tetra.v1.control-seal-raw-evidence-receipt.v2",
		"status":                               "RAW_EVIDENCE_SEALED_PENDING_SEPARATE_VERDICT",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(snapshotInput.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(snapshotInput.ExecutionGenerationID),
		"head_commit":                          digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"dirty":                                false,
		"capture_producer_binding_sha256":      digestTextV1(identity.CaptureProducerBindingSHA256),
		"control_seal_capture_contract_sha256": digestTextV1(contractSHA),
		"trace_receipt_pair_sha256":            digestTextV1(digestAt(bundle, 208)),
		"capture_ready_sha256":                 hexDigestV6([]byte("ready")),
		"proc_exchange_root_sha256":            hexDigestV6([]byte("exchange")),
		"worker_proc_ready_sha256":             hexDigestV6([]byte("worker-ready")),
		"controller_launch_receipt_sha256":     digestTextV1(digestAt(bundle, 240)),
		"raw_runtime_receipt_sha256":           digestTextV1(digestAt(bundle, 272)),
		"control_seal_snapshot_receipt_sha256": digestTextV1(digestAt(bundle, 304)),
		"candidate_exit_receipt_sha256":        digestTextV1(digestAt(bundle, 336)),
		"control_seal_capture_receipt_sha256":  digestTextV1(digestAt(bundle, 368)),
		"declared_output_receipts":             []string{"TRACE", "L", "M", "S", "E", "X"},
		"raw_bundle_sha256":                    hexDigestV6(bundle),
		"raw_bundle_bytes_u64":                 "3510272",
		"raw_logical_bytes_u64":                strconv.FormatUint(binary.LittleEndian.Uint64(bundle[64:72]), 10),
		"raw_object_count":                     14,
		"raw_evidence_root_sha256":             digestTextV1(root),
		"raw_bundle_final_state_sha256":        hexDigestV6([]byte("bundle-final")),
		"capture_report_final_state_sha256":    hexDigestV6([]byte("capture-final")),
		"descriptor_close_proof_sha256":        hexDigestV6([]byte("close-proof")),
		"old_mm_revocation_probe_sha256":       hexDigestV6([]byte("revocation")),
		"raw_evidence_sealed_before_verdict":   true,
		"domain_verdict_emitted":               false,
		"captured_monotonic_ns_u64":            "100",
		"promotion_eligible":                   false,
	}
	return bundle, canonicalJSONV6(t, receipt)
}

func digestTextV1(value [32]byte) string {
	return hex.EncodeToString(value[:])
}

func equalBytesV1(left, right []byte) bool {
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
