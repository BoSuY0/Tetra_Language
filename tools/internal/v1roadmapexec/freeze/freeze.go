package freeze

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	FreezeReceiptV2Schema   = "tetra.v1.roadmap-bootstrap-freeze-receipt.v2"
	TrustReadyReceiptSchema = "tetra.v1.bootstrap-trust-ready-receipt.v1"
	FreezePrepared          = "BOOTSTRAP_FREEZE_PREPARED"
	TrustReady              = "BOOTSTRAP_TRUST_READY"

	commitmentDomain = "tetra-bootstrap-generation-commitment-v2\x00"
	readyRootDomain  = "tetra-bootstrap-trust-ready-receipt-v1\x00"
)

type FreezeReceiptV2 struct {
	Schema                        string `json:"schema"`
	BoundaryState                 string `json:"boundary_state"`
	ExecutionGenerationU64        string `json:"execution_generation_u64"`
	SourceDigestLedgerSHA256      string `json:"source_digest_ledger_sha256"`
	ToolCapsuleSHA256             string `json:"tool_capsule_sha256"`
	VerificationReportSHA256      string `json:"verification_report_sha256"`
	BootstrapGenerationCommitment string `json:"bootstrap_generation_commitment_sha256"`
	EngineVectorRootSHA256        string `json:"engine_vector_root_sha256"`
	ReleaseSequenceU64            string `json:"release_sequence_u64"`
	AcquireSequenceU64            string `json:"acquire_sequence_u64"`
	ProductDispatchEnabled        bool   `json:"product_dispatch_enabled"`
}

type TrustReadyReceiptV1 struct {
	Schema                        string `json:"schema"`
	BoundaryState                 string `json:"boundary_state"`
	ExecutionGenerationU64        string `json:"execution_generation_u64"`
	BootstrapGenerationCommitment string `json:"bootstrap_generation_commitment_sha256"`
	BootstrapTrustBundleSHA256    string `json:"bootstrap_trust_bundle_sha256"`
	ProofSealSHA256               string `json:"proof_seal_sha256"`
	ReleaseSequenceU64            string `json:"release_sequence_u64"`
	AcquireSequenceU64            string `json:"acquire_sequence_u64"`
	ProductDispatchEnabled        bool   `json:"product_dispatch_enabled"`
	ReceiptRootSHA256             string `json:"receipt_root_sha256"`
}

func GenerationCommitment(ledger, capsule, report, vector string) (string, error) {
	preimage := []byte(commitmentDomain)
	for _, component := range []struct{ name, digest string }{
		{"source digest ledger", ledger},
		{"tool capsule", capsule},
		{"verification report", report},
		{"engine vector", vector},
	} {
		decoded, err := decodeDigest(component.digest)
		if err != nil {
			return "", fmt.Errorf("%s: %w", component.name, err)
		}
		preimage = append(preimage, decoded...)
	}
	sum := sha256.Sum256(preimage)
	return hex.EncodeToString(sum[:]), nil
}

func ValidateFreezeReceipt(receipt FreezeReceiptV2) error {
	if receipt.Schema != FreezeReceiptV2Schema || receipt.BoundaryState != FreezePrepared {
		return errors.New("BOOTSTRAP_FREEZE_RECEIPT_VERSION_MISMATCH")
	}
	if receipt.ReleaseSequenceU64 != "0" || receipt.AcquireSequenceU64 != "0" || receipt.ProductDispatchEnabled {
		return errors.New("BOOTSTRAP_RELEASE_BEFORE_SEAL")
	}
	generation, err := strconv.ParseUint(receipt.ExecutionGenerationU64, 10, 64)
	if err != nil || generation == 0 || strconv.FormatUint(generation, 10) != receipt.ExecutionGenerationU64 {
		return errors.New("BOOTSTRAP_EXECUTION_GENERATION_INVALID")
	}
	want, err := GenerationCommitment(
		receipt.SourceDigestLedgerSHA256,
		receipt.ToolCapsuleSHA256,
		receipt.VerificationReportSHA256,
		receipt.EngineVectorRootSHA256,
	)
	if err != nil {
		return err
	}
	if receipt.BootstrapGenerationCommitment != want || isZeroDigest(want) {
		return errors.New("BOOTSTRAP_GENERATION_COMMITMENT_MISMATCH")
	}
	return nil
}

func ReleaseTrustReady(freeze FreezeReceiptV2, trustBundle, proofSeal string) (TrustReadyReceiptV1, error) {
	if err := ValidateFreezeReceipt(freeze); err != nil {
		return TrustReadyReceiptV1{}, err
	}
	if _, err := decodeDigest(trustBundle); err != nil || isZeroDigest(trustBundle) {
		return TrustReadyReceiptV1{}, errors.New("BOOTSTRAP_TRUST_BUNDLE_MISMATCH")
	}
	if _, err := decodeDigest(proofSeal); err != nil || isZeroDigest(proofSeal) {
		return TrustReadyReceiptV1{}, errors.New("BOOTSTRAP_PROOF_SEAL_MISMATCH")
	}
	receipt := TrustReadyReceiptV1{
		Schema:                        TrustReadyReceiptSchema,
		BoundaryState:                 TrustReady,
		ExecutionGenerationU64:        freeze.ExecutionGenerationU64,
		BootstrapGenerationCommitment: freeze.BootstrapGenerationCommitment,
		BootstrapTrustBundleSHA256:    trustBundle,
		ProofSealSHA256:               proofSeal,
		ReleaseSequenceU64:            "1",
		AcquireSequenceU64:            "2",
		ProductDispatchEnabled:        true,
		ReceiptRootSHA256:             strings.Repeat("0", 64),
	}
	root, err := readyReceiptRoot(receipt)
	if err != nil {
		return TrustReadyReceiptV1{}, err
	}
	receipt.ReceiptRootSHA256 = root
	return receipt, nil
}

func ValidateAcquire(freeze FreezeReceiptV2, ready TrustReadyReceiptV1) error {
	if err := ValidateFreezeReceipt(freeze); err != nil {
		return err
	}
	if ready.Schema != TrustReadyReceiptSchema || ready.BoundaryState != TrustReady ||
		ready.ReleaseSequenceU64 != "1" || ready.AcquireSequenceU64 != "2" || !ready.ProductDispatchEnabled {
		return errors.New("BOOTSTRAP_TRUST_READY_RECEIPT_INVALID")
	}
	if ready.ExecutionGenerationU64 != freeze.ExecutionGenerationU64 ||
		ready.BootstrapGenerationCommitment != freeze.BootstrapGenerationCommitment {
		return errors.New("BOOTSTRAP_CROSS_GENERATION_REUSE")
	}
	if _, err := decodeDigest(ready.BootstrapTrustBundleSHA256); err != nil || isZeroDigest(ready.BootstrapTrustBundleSHA256) {
		return errors.New("BOOTSTRAP_TRUST_BUNDLE_MISMATCH")
	}
	if _, err := decodeDigest(ready.ProofSealSHA256); err != nil || isZeroDigest(ready.ProofSealSHA256) {
		return errors.New("BOOTSTRAP_PROOF_SEAL_MISMATCH")
	}
	want := ready.ReceiptRootSHA256
	ready.ReceiptRootSHA256 = strings.Repeat("0", 64)
	got, err := readyReceiptRoot(ready)
	if err != nil {
		return err
	}
	if want != got || isZeroDigest(want) {
		return errors.New("BOOTSTRAP_TRUST_READY_ROOT_MISMATCH")
	}
	return nil
}

func readyReceiptRoot(receipt TrustReadyReceiptV1) (string, error) {
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(readyRootDomain), jcs...))
	return hex.EncodeToString(sum[:]), nil
}

func decodeDigest(value string) ([]byte, error) {
	if len(value) != 64 || value != strings.ToLower(value) {
		return nil, errors.New("digest must be 64 lower-hex bytes")
	}
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil, errors.New("digest must be 64 lower-hex bytes")
	}
	return decoded, nil
}

func isZeroDigest(value string) bool {
	return value == strings.Repeat("0", 64)
}
