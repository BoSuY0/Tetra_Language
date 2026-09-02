package validationreceipt

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	Schema     = "tetra.release.validation-only-receipt.v1"
	rootDomain = "tetra-validation-only-receipt-v1\x00"
)

var taskIDPattern = regexp.MustCompile(`^V1-[0-9]{3}[A-Z]?$`)

type Receipt struct {
	Schema                      string   `json:"schema"`
	TaskID                      string   `json:"task_id"`
	EvidenceArtifact            string   `json:"evidence_artifact"`
	ReceiptLocator              string   `json:"receipt_locator"`
	SourceCommit                string   `json:"source_commit"`
	SourceTreeSHA256            string   `json:"source_tree_sha256"`
	RawEvidenceRootSHA256       string   `json:"raw_evidence_root_sha256"`
	EvidenceContractSHA256      string   `json:"evidence_contract_sha256"`
	ProducerCommandID           string   `json:"producer_command_id"`
	Verdict                     string   `json:"verdict"`
	Nonclaims                   []string `json:"nonclaims"`
	ValidationReceiptRootSHA256 string   `json:"validation_receipt_root_sha256"`
}

type Binding struct {
	TaskID, EvidenceArtifact, SourceCommit, SourceTreeSHA256 string
	RawEvidenceRootSHA256, EvidenceContractSHA256            string
}

func ExpectedLocator(taskID, evidenceArtifact string) (string, error) {
	if !validTaskID(taskID) || !validLocator(evidenceArtifact) {
		return "", errors.New("validation-only receipt identity is invalid")
	}
	directory := path.Dir(evidenceArtifact)
	filename := strings.ToLower(taskID) + "-validation-receipt.json"
	if directory == "." {
		return filename, nil
	}
	return directory + "/" + filename, nil
}

func ExpectedSchemaID(taskID, locator string) (string, error) {
	if !validTaskID(taskID) || !validLocator(locator) {
		return "", errors.New("validation-only schema identity is invalid")
	}
	digest := sha256.Sum256([]byte(taskID + "\x00" + locator))
	return "urn:tetra:task-domain-json:v1:" + taskID + ":" +
		hex.EncodeToString(digest[:]), nil
}

func Seal(binding Binding) ([]byte, error) {
	locator, err := ExpectedLocator(binding.TaskID, binding.EvidenceArtifact)
	if err != nil {
		return nil, err
	}
	receipt := Receipt{
		Schema: Schema, TaskID: binding.TaskID,
		EvidenceArtifact: binding.EvidenceArtifact, ReceiptLocator: locator,
		SourceCommit: binding.SourceCommit, SourceTreeSHA256: binding.SourceTreeSHA256,
		RawEvidenceRootSHA256:  binding.RawEvidenceRootSHA256,
		EvidenceContractSHA256: binding.EvidenceContractSHA256,
		ProducerCommandID:      binding.TaskID + ".producer.0", Verdict: "PASS",
		Nonclaims: []string{
			"NO_IMPLEMENTATION_OUTPUT_CLAIM",
			"NO_RELEASE_OR_PROMOTION_AUTHORITY",
		},
		ValidationReceiptRootSHA256: strings.Repeat("0", 64),
	}
	if err := validate(receipt, false); err != nil {
		return nil, err
	}
	root, err := rootSHA256(receipt)
	if err != nil {
		return nil, err
	}
	receipt.ValidationReceiptRootSHA256 = root
	return canonicalJSON(receipt)
}

func Validate(raw []byte, binding Binding) (Receipt, error) {
	canonicalRaw, err := canonical.Canonicalize(raw)
	if err != nil || !bytes.Equal(raw, canonicalRaw) {
		return Receipt{}, errors.New("validation-only receipt is not canonical JSON")
	}
	var receipt Receipt
	if err := strictjson.Decode(raw, &receipt, strictjson.DefaultLimits()); err != nil {
		return Receipt{}, fmt.Errorf("decode validation-only receipt: %w", err)
	}
	if err := validate(receipt, true); err != nil {
		return Receipt{}, err
	}
	locator, err := ExpectedLocator(binding.TaskID, binding.EvidenceArtifact)
	if err != nil {
		return Receipt{}, err
	}
	if receipt.TaskID != binding.TaskID ||
		receipt.EvidenceArtifact != binding.EvidenceArtifact ||
		receipt.ReceiptLocator != locator ||
		receipt.SourceCommit != binding.SourceCommit ||
		receipt.SourceTreeSHA256 != binding.SourceTreeSHA256 ||
		receipt.RawEvidenceRootSHA256 != binding.RawEvidenceRootSHA256 ||
		receipt.EvidenceContractSHA256 != binding.EvidenceContractSHA256 {
		return Receipt{}, errors.New("validation-only receipt binding mismatch")
	}
	return receipt, nil
}

func validate(receipt Receipt, checkRoot bool) error {
	if receipt.Schema != Schema || !validTaskID(receipt.TaskID) ||
		!validLocator(receipt.EvidenceArtifact) || !validLocator(receipt.ReceiptLocator) {
		return errors.New("validation-only receipt identity is invalid")
	}
	expectedLocator, err := ExpectedLocator(receipt.TaskID, receipt.EvidenceArtifact)
	if err != nil || receipt.ReceiptLocator != expectedLocator ||
		receipt.ProducerCommandID != receipt.TaskID+".producer.0" {
		return errors.New("validation-only receipt producer binding is invalid")
	}
	if !lowerHex(receipt.SourceCommit, 40) ||
		!lowerHex(receipt.SourceTreeSHA256, 64) ||
		!lowerHex(receipt.RawEvidenceRootSHA256, 64) ||
		!lowerHex(receipt.EvidenceContractSHA256, 64) ||
		!lowerHex(receipt.ValidationReceiptRootSHA256, 64) {
		return errors.New("validation-only receipt digest is invalid")
	}
	if receipt.Verdict != "PASS" || len(receipt.Nonclaims) != 2 ||
		receipt.Nonclaims[0] != "NO_IMPLEMENTATION_OUTPUT_CLAIM" ||
		receipt.Nonclaims[1] != "NO_RELEASE_OR_PROMOTION_AUTHORITY" {
		return errors.New("validation-only receipt verdict or nonclaim is invalid")
	}
	if checkRoot {
		want := receipt.ValidationReceiptRootSHA256
		receipt.ValidationReceiptRootSHA256 = strings.Repeat("0", 64)
		got, err := rootSHA256(receipt)
		if err != nil || got != want {
			return errors.New("validation-only receipt root mismatch")
		}
	}
	return nil
}

func rootSHA256(receipt Receipt) (string, error) {
	receipt.ValidationReceiptRootSHA256 = strings.Repeat("0", 64)
	raw, err := canonicalJSON(receipt)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte(rootDomain), raw...))
	return hex.EncodeToString(digest[:]), nil
}

func canonicalJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(raw)
}

func validTaskID(value string) bool {
	return taskIDPattern.MatchString(value)
}

func validLocator(value string) bool {
	if value == "" || strings.Contains(value, "\\") || strings.ContainsRune(value, 0) {
		return false
	}
	clean := path.Clean(value)
	return clean == value && clean != "." && clean != ".." &&
		!strings.HasPrefix(clean, "/") && !strings.HasPrefix(clean, "../")
}

func lowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, character := range value {
		if (character < '0' || character > '9') &&
			(character < 'a' || character > 'f') {
			return false
		}
	}
	return true
}
