package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"strconv"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	RawEvidenceOutputHeaderBytesV1     = 4_096
	RawEvidenceOutputEnvelopeBytesV1   = 3_579_904
	RawEvidenceOutputRawBundleOffsetV1 = 4_096
	RawEvidenceOutputY2OffsetV1        = 3_514_368
	RawEvidenceOutputY2SlotBytesV1     = 65_536
)

var rawEvidenceReceiptKeysV2 = [...]string{
	"schema",
	"status",
	"protocol_abi",
	"attempt_binding_sha256",
	"execution_generation_id",
	"head_commit",
	"source_tree_sha256",
	"dirty",
	"capture_producer_binding_sha256",
	"control_seal_capture_contract_sha256",
	"trace_receipt_pair_sha256",
	"capture_ready_sha256",
	"proc_exchange_root_sha256",
	"worker_proc_ready_sha256",
	"controller_launch_receipt_sha256",
	"raw_runtime_receipt_sha256",
	"control_seal_snapshot_receipt_sha256",
	"candidate_exit_receipt_sha256",
	"control_seal_capture_receipt_sha256",
	"declared_output_receipts",
	"raw_bundle_sha256",
	"raw_bundle_bytes_u64",
	"raw_logical_bytes_u64",
	"raw_object_count",
	"raw_evidence_root_sha256",
	"raw_bundle_final_state_sha256",
	"capture_report_final_state_sha256",
	"descriptor_close_proof_sha256",
	"old_mm_revocation_probe_sha256",
	"raw_evidence_sealed_before_verdict",
	"domain_verdict_emitted",
	"captured_monotonic_ns_u64",
	"promotion_eligible",
}

var rawEvidenceReceiptDigestKeysV2 = [...]string{
	"attempt_binding_sha256",
	"execution_generation_id",
	"head_commit",
	"source_tree_sha256",
	"capture_producer_binding_sha256",
	"control_seal_capture_contract_sha256",
	"trace_receipt_pair_sha256",
	"capture_ready_sha256",
	"proc_exchange_root_sha256",
	"worker_proc_ready_sha256",
	"controller_launch_receipt_sha256",
	"raw_runtime_receipt_sha256",
	"control_seal_snapshot_receipt_sha256",
	"candidate_exit_receipt_sha256",
	"control_seal_capture_receipt_sha256",
	"raw_bundle_sha256",
	"raw_evidence_root_sha256",
	"raw_bundle_final_state_sha256",
	"capture_report_final_state_sha256",
	"descriptor_close_proof_sha256",
	"old_mm_revocation_probe_sha256",
}

// RawEvidenceOutputEnvelopeV1 is the independently replayed C7 fd18 object.
type RawEvidenceOutputEnvelopeV1 struct {
	CaptureContractSHA256 [32]byte
	RootSHA256            [32]byte
	RawBundleSHA256       [32]byte
	Y2SHA256              [32]byte
	RawBundle             []byte
	Y2                    []byte
}

// BuildRawEvidenceOutputEnvelopeV1 builds the exact fixed C7 fd18 byte string.
func BuildRawEvidenceOutputEnvelopeV1(
	contractSHA256 [32]byte,
	rawBundle []byte,
	y2 []byte,
) ([]byte, [32]byte, error) {
	if digestIsZero(contractSHA256) {
		return nil, [32]byte{}, failure("CSE3009", "raw-output contract digest is zero")
	}
	rawRoot, err := ValidateRawBundleV2(rawBundle)
	if err != nil || digestAt(rawBundle, 144) != contractSHA256 {
		return nil, [32]byte{}, failure("CSE3009", "raw-output bundle authority is invalid")
	}
	if err := validateRawEvidenceReceiptV2(y2, contractSHA256, rawBundle, rawRoot); err != nil {
		return nil, [32]byte{}, err
	}

	raw := make([]byte, RawEvidenceOutputEnvelopeBytesV1)
	copy(raw[:8], "T4CSOUT1")
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], RawEvidenceOutputHeaderBytesV1)
	binary.LittleEndian.PutUint64(raw[16:24], RawEvidenceOutputEnvelopeBytesV1)
	binary.LittleEndian.PutUint64(raw[24:32], RawEvidenceOutputRawBundleOffsetV1)
	binary.LittleEndian.PutUint64(raw[32:40], RawBundleBytesV2)
	binary.LittleEndian.PutUint64(raw[40:48], RawEvidenceOutputY2OffsetV1)
	binary.LittleEndian.PutUint64(raw[48:56], RawEvidenceOutputY2SlotBytesV1)
	binary.LittleEndian.PutUint64(raw[56:64], uint64(len(y2)))
	copy(raw[64:96], contractSHA256[:])
	rawBundleSHA256 := sha256.Sum256(rawBundle)
	y2SHA256 := sha256.Sum256(y2)
	copy(raw[96:128], rawBundleSHA256[:])
	copy(raw[128:160], y2SHA256[:])
	copy(
		raw[RawEvidenceOutputRawBundleOffsetV1:RawEvidenceOutputY2OffsetV1],
		rawBundle,
	)
	copy(raw[RawEvidenceOutputY2OffsetV1:], y2)
	root := rawEvidenceOutputRootV1(raw)
	copy(raw[160:192], root[:])
	return raw, root, nil
}

// BuildRawEvidenceOutputEnvelopeV8 builds the same fixed envelope only after
// Y2 proves the complete C8 attempt, generation, source, and producer identity.
func BuildRawEvidenceOutputEnvelopeV8(
	contract CaptureContractV8,
	rawBundle []byte,
	y2 []byte,
) ([]byte, [32]byte, error) {
	if !trustedCaptureContractV8(contract) {
		return nil, [32]byte{}, failure("CSE3009", "raw-output contract is not trusted C8")
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV1(contract, y2); err != nil {
		return nil, [32]byte{}, err
	}
	return BuildRawEvidenceOutputEnvelopeV1(contract.SHA256, rawBundle, y2)
}

// BuildRawEvidenceOutputEnvelopeV10 builds the unchanged fixed envelope only
// after Y2 proves the active C10 identity lineage.
func BuildRawEvidenceOutputEnvelopeV10(
	contract CaptureContractV10,
	rawBundle []byte,
	y2 []byte,
) ([]byte, [32]byte, error) {
	if !trustedCaptureContractV10(contract) {
		return nil, [32]byte{}, failure("CSE3009", "raw-output contract is not trusted C10")
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV10(contract, y2); err != nil {
		return nil, [32]byte{}, err
	}
	return BuildRawEvidenceOutputEnvelopeV1(contract.SHA256, rawBundle, y2)
}

// BuildRawEvidenceOutputEnvelopeV11 builds the unchanged fixed envelope only
// after Y2 proves the active C11 identity lineage.
func BuildRawEvidenceOutputEnvelopeV11(
	contract CaptureContractV11,
	rawBundle []byte,
	y2 []byte,
) ([]byte, [32]byte, error) {
	if !trustedCaptureContractV11(contract) {
		return nil, [32]byte{}, failure("CSE3009", "raw-output contract is not trusted C11")
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV11(contract, y2); err != nil {
		return nil, [32]byte{}, err
	}
	return BuildRawEvidenceOutputEnvelopeV1(contract.SHA256, rawBundle, y2)
}

// BuildRawEvidenceOutputEnvelopeV14 builds the unchanged fixed envelope only
// after Y2 proves the active C14 identity lineage.
func BuildRawEvidenceOutputEnvelopeV14(
	contract CaptureContractV14,
	rawBundle []byte,
	y2 []byte,
) ([]byte, [32]byte, error) {
	if !trustedCaptureContractV14(contract) {
		return nil, [32]byte{}, failure("CSE3009", "raw-output contract is not trusted C14")
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV14(contract, y2); err != nil {
		return nil, [32]byte{}, err
	}
	return BuildRawEvidenceOutputEnvelopeV1(contract.SHA256, rawBundle, y2)
}

// BuildRawEvidenceOutputEnvelopeV15 builds the unchanged fixed envelope only
// after Y2 proves the active C15 identity lineage.
func BuildRawEvidenceOutputEnvelopeV15(
	contract CaptureContractV15,
	rawBundle []byte,
	y2 []byte,
) ([]byte, [32]byte, error) {
	if !trustedCaptureContractV15(contract) {
		return nil, [32]byte{}, failure("CSE3009", "raw-output contract is not trusted C15")
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV15(contract, y2); err != nil {
		return nil, [32]byte{}, err
	}
	return BuildRawEvidenceOutputEnvelopeV1(contract.SHA256, rawBundle, y2)
}

// ParseRawEvidenceOutputEnvelopeV1 independently validates the fixed header,
// both components, the zero Y2 tail, all Y2 equality edges, and the root.
func ParseRawEvidenceOutputEnvelopeV1(
	raw []byte,
	expectedContractSHA256 [32]byte,
) (RawEvidenceOutputEnvelopeV1, error) {
	if len(raw) != RawEvidenceOutputEnvelopeBytesV1 ||
		string(raw[:8]) != "T4CSOUT1" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != RawEvidenceOutputHeaderBytesV1 ||
		binary.LittleEndian.Uint64(raw[16:24]) != RawEvidenceOutputEnvelopeBytesV1 ||
		binary.LittleEndian.Uint64(raw[24:32]) != RawEvidenceOutputRawBundleOffsetV1 ||
		binary.LittleEndian.Uint64(raw[32:40]) != RawBundleBytesV2 ||
		binary.LittleEndian.Uint64(raw[40:48]) != RawEvidenceOutputY2OffsetV1 ||
		binary.LittleEndian.Uint64(raw[48:56]) != RawEvidenceOutputY2SlotBytesV1 ||
		digestIsZero(expectedContractSHA256) ||
		digestAt(raw, 64) != expectedContractSHA256 ||
		!allZero(raw[192:RawEvidenceOutputHeaderBytesV1]) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output envelope header drifted")
	}
	y2Logical := binary.LittleEndian.Uint64(raw[56:64])
	if y2Logical == 0 || y2Logical > RawEvidenceOutputY2SlotBytesV1 {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output Y2 logical length drifted")
	}
	rawBundle := raw[RawEvidenceOutputRawBundleOffsetV1:RawEvidenceOutputY2OffsetV1]
	y2End := RawEvidenceOutputY2OffsetV1 + int(y2Logical)
	y2 := raw[RawEvidenceOutputY2OffsetV1:y2End]
	if !allZero(raw[y2End:RawEvidenceOutputEnvelopeBytesV1]) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output Y2 tail is not zero")
	}
	rawBundleSHA256 := sha256.Sum256(rawBundle)
	y2SHA256 := sha256.Sum256(y2)
	if digestAt(raw, 96) != rawBundleSHA256 || digestAt(raw, 128) != y2SHA256 {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output component digest mismatch")
	}
	root := rawEvidenceOutputRootV1(raw)
	if digestIsZero(root) || digestAt(raw, 160) != root {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output root mismatch")
	}
	rawRoot, err := ValidateRawBundleV2(rawBundle)
	if err != nil || digestAt(rawBundle, 144) != expectedContractSHA256 {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output bundle replay failed")
	}
	if err := validateRawEvidenceReceiptV2(
		y2,
		expectedContractSHA256,
		rawBundle,
		rawRoot,
	); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return RawEvidenceOutputEnvelopeV1{
		CaptureContractSHA256: expectedContractSHA256,
		RootSHA256:            root,
		RawBundleSHA256:       rawBundleSHA256,
		Y2SHA256:              y2SHA256,
		RawBundle:             append([]byte(nil), rawBundle...),
		Y2:                    append([]byte(nil), y2...),
	}, nil
}

// ParseRawEvidenceOutputEnvelopeV8 replays the fixed envelope and then binds
// every Y2 execution-identity field to the exact parsed C8 contract.
func ParseRawEvidenceOutputEnvelopeV8(
	raw []byte,
	contract CaptureContractV8,
) (RawEvidenceOutputEnvelopeV1, error) {
	if !trustedCaptureContractV8(contract) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output contract is not trusted C8")
	}
	result, err := ParseRawEvidenceOutputEnvelopeV1(raw, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV1(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// ParseRawEvidenceOutputEnvelopeV10 replays the fixed envelope and binds Y2
// to the exact parsed C10 contract.
func ParseRawEvidenceOutputEnvelopeV10(
	raw []byte,
	contract CaptureContractV10,
) (RawEvidenceOutputEnvelopeV1, error) {
	if !trustedCaptureContractV10(contract) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output contract is not trusted C10")
	}
	result, err := ParseRawEvidenceOutputEnvelopeV1(raw, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV10(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// ParseRawEvidenceOutputEnvelopeV11 replays the fixed envelope and binds Y2
// to the exact parsed C11 contract.
func ParseRawEvidenceOutputEnvelopeV11(
	raw []byte,
	contract CaptureContractV11,
) (RawEvidenceOutputEnvelopeV1, error) {
	if !trustedCaptureContractV11(contract) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output contract is not trusted C11")
	}
	result, err := ParseRawEvidenceOutputEnvelopeV1(raw, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV11(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// ParseRawEvidenceOutputEnvelopeV14 replays the fixed envelope and binds Y2
// to the exact parsed C14 contract.
func ParseRawEvidenceOutputEnvelopeV14(
	raw []byte,
	contract CaptureContractV14,
) (RawEvidenceOutputEnvelopeV1, error) {
	if !trustedCaptureContractV14(contract) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output contract is not trusted C14")
	}
	result, err := ParseRawEvidenceOutputEnvelopeV1(raw, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV14(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

// ParseRawEvidenceOutputEnvelopeV15 replays the fixed envelope and binds Y2
// to the exact parsed C15 contract.
func ParseRawEvidenceOutputEnvelopeV15(
	raw []byte,
	contract CaptureContractV15,
) (RawEvidenceOutputEnvelopeV1, error) {
	if !trustedCaptureContractV15(contract) {
		return RawEvidenceOutputEnvelopeV1{}, failure("CSE3009", "raw-output contract is not trusted C15")
	}
	result, err := ParseRawEvidenceOutputEnvelopeV1(raw, contract.SHA256)
	if err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	if err := ValidateRawEvidenceReceiptExecutionIdentityV15(contract, result.Y2); err != nil {
		return RawEvidenceOutputEnvelopeV1{}, err
	}
	return result, nil
}

func rawEvidenceOutputRootV1(raw []byte) [32]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.control-seal.raw-output-envelope.v1\x00"))
	_, _ = hasher.Write(raw[:160])
	_, _ = hasher.Write(make([]byte, 32))
	_, _ = hasher.Write(raw[192:RawEvidenceOutputHeaderBytesV1])
	_, _ = hasher.Write(raw[RawEvidenceOutputRawBundleOffsetV1:RawEvidenceOutputY2OffsetV1])
	_, _ = hasher.Write(raw[RawEvidenceOutputY2OffsetV1:RawEvidenceOutputEnvelopeBytesV1])
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}

func validateRawEvidenceReceiptV2(
	raw []byte,
	contractSHA256 [32]byte,
	rawBundle []byte,
	rawRoot [32]byte,
) error {
	if len(raw) == 0 || len(raw) > RawEvidenceOutputY2SlotBytesV1 {
		return failure("CSE3009", "Y2 length is outside 1..65536")
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, RawEvidenceOutputY2SlotBytesV1)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return failure("CSE3009", "Y2 is not exact canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil || len(root) != len(rawEvidenceReceiptKeysV2) {
		return failure("CSE3009", "Y2 root key set drifted")
	}
	for _, name := range rawEvidenceReceiptKeysV2 {
		if _, ok := root[name]; !ok {
			return failure("CSE3009", "Y2 field %s is absent", name)
		}
	}
	for _, row := range []struct {
		name string
		want string
	}{
		{"schema", "tetra.v1.control-seal-raw-evidence-receipt.v2"},
		{"status", "RAW_EVIDENCE_SEALED_PENDING_SEPARATE_VERDICT"},
		{"raw_bundle_bytes_u64", "3510272"},
	} {
		value, err := rawEvidenceTextV2(root[row.name])
		if err != nil || value != row.want {
			return failure("CSE3009", "Y2 field %s drifted", row.name)
		}
	}
	if string(root["protocol_abi"]) != "3" ||
		string(root["raw_object_count"]) != "14" ||
		string(root["dirty"]) != "false" ||
		string(root["raw_evidence_sealed_before_verdict"]) != "true" ||
		string(root["domain_verdict_emitted"]) != "false" ||
		string(root["promotion_eligible"]) != "false" {
		return failure("CSE3009", "Y2 fixed scalar drifted")
	}
	var declared []string
	if err := json.Unmarshal(root["declared_output_receipts"], &declared); err != nil ||
		len(declared) != 6 {
		return failure("CSE3009", "Y2 declared output list drifted")
	}
	for index, want := range [...]string{"TRACE", "L", "M", "S", "E", "X"} {
		if declared[index] != want {
			return failure("CSE3009", "Y2 declared output order drifted")
		}
	}
	rawLogical, err := rawEvidenceSemanticU64V2(root["raw_logical_bytes_u64"])
	if err != nil || rawLogical != binary.LittleEndian.Uint64(rawBundle[64:72]) {
		return failure("CSE3009", "Y2 raw logical-byte total drifted")
	}
	if _, err := rawEvidenceSemanticU64V2(root["captured_monotonic_ns_u64"]); err != nil {
		return failure("CSE3009", "Y2 capture monotonic time is invalid")
	}
	digests := make(map[string][32]byte, len(rawEvidenceReceiptDigestKeysV2))
	for _, name := range rawEvidenceReceiptDigestKeysV2 {
		text, err := rawEvidenceTextV2(root[name])
		if err != nil {
			return failure("CSE3009", "Y2 digest %s is not text", name)
		}
		value, err := decodeDigestV6(text)
		if err != nil {
			return failure("CSE3009", "Y2 digest %s is invalid", name)
		}
		digests[name] = value
	}
	for _, row := range []struct {
		name string
		want [32]byte
	}{
		{"attempt_binding_sha256", digestAt(rawBundle, 80)},
		{"execution_generation_id", digestAt(rawBundle, 112)},
		{"control_seal_capture_contract_sha256", contractSHA256},
		{"trace_receipt_pair_sha256", digestAt(rawBundle, 208)},
		{"controller_launch_receipt_sha256", digestAt(rawBundle, 240)},
		{"raw_runtime_receipt_sha256", digestAt(rawBundle, 272)},
		{"control_seal_snapshot_receipt_sha256", digestAt(rawBundle, 304)},
		{"candidate_exit_receipt_sha256", digestAt(rawBundle, 336)},
		{"control_seal_capture_receipt_sha256", digestAt(rawBundle, 368)},
		{"raw_bundle_sha256", sha256.Sum256(rawBundle)},
		{"raw_evidence_root_sha256", rawRoot},
	} {
		if digests[row.name] != row.want {
			return failure("CSE3009", "Y2 equality edge %s failed", row.name)
		}
	}
	return nil
}

func rawEvidenceTextV2(raw json.RawMessage) (string, error) {
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	return value, nil
}

func rawEvidenceSemanticU64V2(raw json.RawMessage) (uint64, error) {
	text, err := rawEvidenceTextV2(raw)
	if err != nil || len(text) == 0 || len(text) > 20 ||
		(len(text) > 1 && text[0] == '0') {
		return 0, failure("CSE3009", "semantic u64 text is invalid")
	}
	value, err := strconv.ParseUint(text, 10, 64)
	if err != nil {
		return 0, err
	}
	return value, nil
}
