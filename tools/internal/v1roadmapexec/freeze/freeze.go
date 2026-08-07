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
	TrustInputsV1Schema   = "tetra.v1.roadmap-bootstrap-trust-inputs.v1"
	TrustBundleV2Schema   = "tetra.v1.roadmap-bootstrap-trust-bundle.v2"
	FreezeReceiptV2Schema = "tetra.v1.roadmap-bootstrap-freeze-receipt.v2"
	FreezePrepared        = "BOOTSTRAP_FREEZE_PREPARED"
	TrustReady            = "BOOTSTRAP_TRUST_READY"

	commitmentDomain    = "tetra-bootstrap-generation-commitment-v2\x00"
	trustInputsDomain   = "tetra-bootstrap-trust-inputs-v1\x00"
	trustBundleDomain   = "tetra-bootstrap-trust-bundle-v2\x00"
	freezeReceiptDomain = "tetra-bootstrap-freeze-receipt-v2-active-v4\x00"
)

var trustInputOrder = []struct {
	Locator string
	Kind    string
}{
	{".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/source-digest-ledger.v1.json", "FILE"},
	{".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/tool-capsule.v1.json", "FILE"},
	{".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/verification-report.v1.json", "FILE"},
	{"proof-engine-vector:WK-EXE-06", "DIGEST"},
	{".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/mutation-corpus.v1.json", "FILE"},
	{"tools/roadmapexec/capsule", "TREE"},
}

type TrustInputV1 struct {
	SequenceU64 string `json:"sequence_u64"`
	Locator     string `json:"locator"`
	Kind        string `json:"kind"`
	SHA256      string `json:"sha256"`
}

type TrustInputsV1 struct {
	Schema                 string         `json:"schema"`
	ExecutionGenerationU64 string         `json:"execution_generation_u64"`
	Entries                []TrustInputV1 `json:"entries"`
	TrustInputRootSHA256   string         `json:"trust_input_root_sha256"`
}

type TrustBundleV2 struct {
	Schema                 string `json:"schema"`
	ExecutionGenerationU64 string `json:"execution_generation_u64"`
	SourceCommit           string `json:"source_commit"`
	TrustInputsSHA256      string `json:"trust_inputs_sha256"`
	TrustInputRootSHA256   string `json:"trust_input_root_sha256"`
	BundleRootSHA256       string `json:"bundle_root_sha256"`
}

// FreezeReceiptV2 is the active pointer-last activation record. Historical
// execution-kernel v3 bytes used the same embedded schema tag for a prepared
// receipt; current production is additionally bound to the v4 container
// schema digest and accepts only this BOOTSTRAP_TRUST_READY shape.
type FreezeReceiptV2 struct {
	Schema                     string `json:"schema"`
	BoundaryState              string `json:"boundary_state"`
	ExecutionGenerationU64     string `json:"execution_generation_u64"`
	BootstrapTrustBundleSHA256 string `json:"bootstrap_trust_bundle_sha256"`
	TrustInputRootSHA256       string `json:"trust_input_root_sha256"`
	ProofSealSHA256            string `json:"proof_seal_sha256"`
	ReleaseSequenceU64         string `json:"release_sequence_u64"`
	AcquireSequenceU64         string `json:"acquire_sequence_u64"`
	ProductDispatchEnabled     bool   `json:"product_dispatch_enabled"`
	ReceiptRootSHA256          string `json:"receipt_root_sha256"`
}

// GenerationCommitment remains available only for digest-bound historical
// execution-kernel v3 replay. Current producers do not emit it.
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

func FinalizeTrustInputs(generation string, entries []TrustInputV1) (TrustInputsV1, error) {
	value := TrustInputsV1{
		Schema: TrustInputsV1Schema, ExecutionGenerationU64: generation,
		Entries: append([]TrustInputV1(nil), entries...), TrustInputRootSHA256: strings.Repeat("0", 64),
	}
	if err := validateGeneration(generation); err != nil {
		return TrustInputsV1{}, err
	}
	if err := validateTrustInputEntries(value.Entries); err != nil {
		return TrustInputsV1{}, err
	}
	root, err := rootedFreezeCanonical(trustInputsDomain, value)
	if err != nil {
		return TrustInputsV1{}, err
	}
	value.TrustInputRootSHA256 = root
	return value, nil
}

func ValidateTrustInputs(value TrustInputsV1) error {
	if value.Schema != TrustInputsV1Schema {
		return errors.New("BOOTSTRAP_TRUST_INPUTS_VERSION_MISMATCH")
	}
	if err := validateGeneration(value.ExecutionGenerationU64); err != nil {
		return err
	}
	if err := validateTrustInputEntries(value.Entries); err != nil {
		return err
	}
	want := value.TrustInputRootSHA256
	value.TrustInputRootSHA256 = strings.Repeat("0", 64)
	got, err := rootedFreezeCanonical(trustInputsDomain, value)
	if err != nil {
		return err
	}
	if want != got || isZeroDigest(want) {
		return errors.New("BOOTSTRAP_TRUST_INPUT_ROOT_MISMATCH")
	}
	return nil
}

func validateTrustInputEntries(entries []TrustInputV1) error {
	if len(entries) != len(trustInputOrder) {
		return errors.New("BOOTSTRAP_TRUST_INPUT_COUNT_MISMATCH")
	}
	for index, entry := range entries {
		want := trustInputOrder[index]
		if entry.SequenceU64 != strconv.Itoa(index+1) || entry.Locator != want.Locator || entry.Kind != want.Kind {
			return errors.New("BOOTSTRAP_TRUST_INPUT_ORDER_MISMATCH")
		}
		if _, err := decodeDigest(entry.SHA256); err != nil || isZeroDigest(entry.SHA256) {
			return errors.New("BOOTSTRAP_TRUST_INPUT_DIGEST_INVALID")
		}
		if strings.Contains(entry.Locator, "freeze-receipt") || strings.Contains(entry.Locator, "trust-bundle") || strings.Contains(entry.Locator, "trust-inputs") {
			return errors.New("BOOTSTRAP_FUTURE_POINTER_INPUT_FORBIDDEN")
		}
	}
	return nil
}

func FinalizeTrustBundle(generation, sourceCommit, inputsDigest, inputsRoot string) (TrustBundleV2, error) {
	value := TrustBundleV2{
		Schema: TrustBundleV2Schema, ExecutionGenerationU64: generation, SourceCommit: sourceCommit,
		TrustInputsSHA256: inputsDigest, TrustInputRootSHA256: inputsRoot, BundleRootSHA256: strings.Repeat("0", 64),
	}
	if err := validateTrustBundleShape(value); err != nil {
		return TrustBundleV2{}, err
	}
	root, err := rootedFreezeCanonical(trustBundleDomain, value)
	if err != nil {
		return TrustBundleV2{}, err
	}
	value.BundleRootSHA256 = root
	return value, nil
}

func ValidateTrustBundle(inputs TrustInputsV1, inputsDigest string, bundle TrustBundleV2) error {
	if err := ValidateTrustInputs(inputs); err != nil {
		return err
	}
	if err := validateTrustBundleShape(bundle); err != nil {
		return err
	}
	if inputsDigest != bundle.TrustInputsSHA256 || inputs.TrustInputRootSHA256 != bundle.TrustInputRootSHA256 || inputs.ExecutionGenerationU64 != bundle.ExecutionGenerationU64 {
		return errors.New("BOOTSTRAP_TRUST_BUNDLE_INPUT_MISMATCH")
	}
	want := bundle.BundleRootSHA256
	bundle.BundleRootSHA256 = strings.Repeat("0", 64)
	got, err := rootedFreezeCanonical(trustBundleDomain, bundle)
	if err != nil {
		return err
	}
	if want != got || isZeroDigest(want) {
		return errors.New("BOOTSTRAP_TRUST_BUNDLE_ROOT_MISMATCH")
	}
	return nil
}

func validateTrustBundleShape(bundle TrustBundleV2) error {
	if bundle.Schema != TrustBundleV2Schema || len(bundle.SourceCommit) != 40 {
		return errors.New("BOOTSTRAP_TRUST_BUNDLE_VERSION_MISMATCH")
	}
	if _, err := hex.DecodeString(bundle.SourceCommit); err != nil || bundle.SourceCommit != strings.ToLower(bundle.SourceCommit) {
		return errors.New("BOOTSTRAP_TRUST_BUNDLE_SOURCE_COMMIT_INVALID")
	}
	if err := validateGeneration(bundle.ExecutionGenerationU64); err != nil {
		return err
	}
	for _, digest := range []string{bundle.TrustInputsSHA256, bundle.TrustInputRootSHA256, bundle.BundleRootSHA256} {
		if _, err := decodeDigest(digest); err != nil {
			return errors.New("BOOTSTRAP_TRUST_BUNDLE_DIGEST_INVALID")
		}
	}
	return nil
}

func ReleaseTrustReady(inputs TrustInputsV1, bundle TrustBundleV2, bundleDigest, proofSealDigest string) (FreezeReceiptV2, error) {
	if err := ValidateTrustBundle(inputs, bundle.TrustInputsSHA256, bundle); err != nil {
		return FreezeReceiptV2{}, err
	}
	for _, digest := range []string{bundleDigest, proofSealDigest} {
		if _, err := decodeDigest(digest); err != nil || isZeroDigest(digest) {
			return FreezeReceiptV2{}, errors.New("BOOTSTRAP_ACTIVATION_DIGEST_INVALID")
		}
	}
	receipt := FreezeReceiptV2{
		Schema: FreezeReceiptV2Schema, BoundaryState: TrustReady,
		ExecutionGenerationU64:     inputs.ExecutionGenerationU64,
		BootstrapTrustBundleSHA256: bundleDigest, TrustInputRootSHA256: inputs.TrustInputRootSHA256,
		ProofSealSHA256: proofSealDigest, ReleaseSequenceU64: "1", AcquireSequenceU64: "2",
		ProductDispatchEnabled: true, ReceiptRootSHA256: strings.Repeat("0", 64),
	}
	root, err := rootedFreezeCanonical(freezeReceiptDomain, receipt)
	if err != nil {
		return FreezeReceiptV2{}, err
	}
	receipt.ReceiptRootSHA256 = root
	return receipt, nil
}

func ValidateAcquire(inputs TrustInputsV1, inputsDigest string, bundle TrustBundleV2, proofSealDigest string, receipt FreezeReceiptV2) error {
	if err := ValidateTrustBundle(inputs, inputsDigest, bundle); err != nil {
		return err
	}
	if receipt.Schema != FreezeReceiptV2Schema || receipt.BoundaryState != TrustReady ||
		receipt.ReleaseSequenceU64 != "1" || receipt.AcquireSequenceU64 != "2" || !receipt.ProductDispatchEnabled {
		return errors.New("BOOTSTRAP_FREEZE_RECEIPT_VERSION_MISMATCH")
	}
	if receipt.ExecutionGenerationU64 != inputs.ExecutionGenerationU64 || receipt.TrustInputRootSHA256 != inputs.TrustInputRootSHA256 {
		return errors.New("BOOTSTRAP_CROSS_GENERATION_REUSE")
	}
	if receipt.ProofSealSHA256 != proofSealDigest || isZeroDigest(proofSealDigest) {
		return errors.New("BOOTSTRAP_PROOF_SEAL_MISMATCH")
	}
	want := receipt.ReceiptRootSHA256
	receipt.ReceiptRootSHA256 = strings.Repeat("0", 64)
	got, err := rootedFreezeCanonical(freezeReceiptDomain, receipt)
	if err != nil {
		return err
	}
	if want != got || isZeroDigest(want) {
		return errors.New("BOOTSTRAP_FREEZE_RECEIPT_ROOT_MISMATCH")
	}
	return nil
}

func validateGeneration(value string) error {
	generation, err := strconv.ParseUint(value, 10, 64)
	if err != nil || generation == 0 || strconv.FormatUint(generation, 10) != value {
		return errors.New("BOOTSTRAP_EXECUTION_GENERATION_INVALID")
	}
	return nil
}

func rootedFreezeCanonical(domain string, value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append([]byte(domain), jcs...))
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

func isZeroDigest(value string) bool { return value == strings.Repeat("0", 64) }
