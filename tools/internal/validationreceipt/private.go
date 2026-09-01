package validationreceipt

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
	"tetra_language/tools/internal/v1roadmapexec/controller"
)

const (
	privateRootDomain   = "tetra-private-raw-evidence-receipt-v1\x00"
	privateMaxFileCount = 4096
	privateMaxPathBytes = 1024
)

type RawFileDigest struct {
	Path     string `json:"path"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

type PrivateReceipt struct {
	Schema                        string          `json:"schema"`
	TaskID                        string          `json:"task_id"`
	EvidenceArtifact              string          `json:"evidence_artifact"`
	ReceiptLocator                string          `json:"receipt_locator"`
	SourceCommit                  string          `json:"source_commit"`
	SourceTreeSHA256              string          `json:"source_tree_sha256"`
	RawEvidenceRootSHA256         string          `json:"raw_evidence_root_sha256"`
	EvidenceContractSHA256        string          `json:"evidence_contract_sha256"`
	ProducerCommandID             string          `json:"producer_command_id"`
	RawFiles                      []RawFileDigest `json:"raw_files"`
	Verdict                       string          `json:"verdict"`
	PromotionEligible             bool            `json:"promotion_eligible"`
	ExternalPublicationAuthorized bool            `json:"external_publication_authorized"`
	Nonclaims                     []string        `json:"nonclaims"`
	PrivateReceiptRootSHA256      string          `json:"private_receipt_root_sha256"`
}

type PrivateBinding struct {
	TaskID, EvidenceArtifact, ReceiptLocator, SchemaID string
	SourceCommit, SourceTreeSHA256                     string
	RawEvidenceRootSHA256, EvidenceContractSHA256      string
}

func SealPrivate(binding PrivateBinding, rawRoot string) ([]byte, error) {
	files, err := privateRawFileInventory(rawRoot, binding.RawEvidenceRootSHA256)
	if err != nil {
		return nil, err
	}
	receipt := PrivateReceipt{
		Schema: binding.SchemaID, TaskID: binding.TaskID,
		EvidenceArtifact:       binding.EvidenceArtifact,
		ReceiptLocator:         binding.ReceiptLocator,
		SourceCommit:           binding.SourceCommit,
		SourceTreeSHA256:       binding.SourceTreeSHA256,
		RawEvidenceRootSHA256:  binding.RawEvidenceRootSHA256,
		EvidenceContractSHA256: binding.EvidenceContractSHA256,
		ProducerCommandID:      binding.TaskID + ".producer.0",
		RawFiles:               files, Verdict: "PASS",
		PromotionEligible: false, ExternalPublicationAuthorized: false,
		Nonclaims: []string{
			"NO_IMPLEMENTATION_OUTPUT_CLAIM",
			"NO_RELEASE_OR_PROMOTION_AUTHORITY",
			"NO_EXTERNAL_PUBLICATION_AUTHORITY",
		},
		PrivateReceiptRootSHA256: strings.Repeat("0", 64),
	}
	if err := validatePrivate(receipt, binding, false); err != nil {
		return nil, err
	}
	root, err := privateReceiptRoot(receipt)
	if err != nil {
		return nil, err
	}
	receipt.PrivateReceiptRootSHA256 = root
	return canonicalJSON(receipt)
}

func ValidatePrivate(
	raw []byte, binding PrivateBinding, rawRoot string,
) (PrivateReceipt, error) {
	jcs, err := canonical.Canonicalize(raw)
	if err != nil || !bytes.Equal(raw, jcs) {
		return PrivateReceipt{}, errors.New("private raw evidence receipt is not canonical JSON")
	}
	var receipt PrivateReceipt
	if err := strictjson.Decode(raw, &receipt, strictjson.DefaultLimits()); err != nil {
		return PrivateReceipt{}, fmt.Errorf("decode private raw evidence receipt: %w", err)
	}
	if err := validatePrivate(receipt, binding, true); err != nil {
		return PrivateReceipt{}, err
	}
	files, err := privateRawFileInventory(rawRoot, binding.RawEvidenceRootSHA256)
	if err != nil {
		return PrivateReceipt{}, err
	}
	if !reflect.DeepEqual(receipt.RawFiles, files) {
		return PrivateReceipt{}, errors.New("private raw evidence file inventory mismatch")
	}
	return receipt, nil
}

func validatePrivate(
	receipt PrivateReceipt, binding PrivateBinding, checkRoot bool,
) error {
	expectedSchemaID, err := ExpectedSchemaID(binding.TaskID, binding.ReceiptLocator)
	if err != nil || binding.SchemaID != expectedSchemaID ||
		!strings.HasSuffix(binding.ReceiptLocator, "-private.json") {
		return errors.New("private raw evidence binding identity is invalid")
	}
	if receipt.Schema != binding.SchemaID || receipt.TaskID != binding.TaskID ||
		receipt.EvidenceArtifact != binding.EvidenceArtifact ||
		receipt.ReceiptLocator != binding.ReceiptLocator ||
		receipt.SourceCommit != binding.SourceCommit ||
		receipt.SourceTreeSHA256 != binding.SourceTreeSHA256 ||
		receipt.RawEvidenceRootSHA256 != binding.RawEvidenceRootSHA256 ||
		receipt.EvidenceContractSHA256 != binding.EvidenceContractSHA256 {
		return errors.New("private raw evidence receipt binding mismatch")
	}
	if !validTaskID(receipt.TaskID) || !validLocator(receipt.EvidenceArtifact) ||
		!validLocator(receipt.ReceiptLocator) ||
		receipt.ProducerCommandID != receipt.TaskID+".producer.0" {
		return errors.New("private raw evidence receipt producer identity is invalid")
	}
	if !lowerHex(receipt.SourceCommit, 40) ||
		!lowerHex(receipt.SourceTreeSHA256, 64) ||
		!lowerHex(receipt.RawEvidenceRootSHA256, 64) ||
		!lowerHex(receipt.EvidenceContractSHA256, 64) ||
		!lowerHex(receipt.PrivateReceiptRootSHA256, 64) {
		return errors.New("private raw evidence receipt digest is invalid")
	}
	if receipt.Verdict != "PASS" || receipt.PromotionEligible ||
		receipt.ExternalPublicationAuthorized || len(receipt.Nonclaims) != 3 ||
		receipt.Nonclaims[0] != "NO_IMPLEMENTATION_OUTPUT_CLAIM" ||
		receipt.Nonclaims[1] != "NO_RELEASE_OR_PROMOTION_AUTHORITY" ||
		receipt.Nonclaims[2] != "NO_EXTERNAL_PUBLICATION_AUTHORITY" {
		return errors.New("private raw evidence receipt verdict or authority is invalid")
	}
	if len(receipt.RawFiles) == 0 || len(receipt.RawFiles) > privateMaxFileCount {
		return errors.New("private raw evidence receipt file inventory is invalid")
	}
	previous := ""
	for _, file := range receipt.RawFiles {
		if !validLocator(file.Path) || len(file.Path) > privateMaxPathBytes ||
			file.Path <= previous || !lowerHex(file.SHA256, 64) {
			return errors.New("private raw evidence receipt file row is invalid")
		}
		if _, err := strconv.ParseUint(file.BytesU64, 10, 64); err != nil ||
			(file.BytesU64 != "0" && strings.HasPrefix(file.BytesU64, "0")) {
			return errors.New("private raw evidence receipt byte count is invalid")
		}
		previous = file.Path
	}
	if checkRoot {
		want := receipt.PrivateReceiptRootSHA256
		got, err := privateReceiptRoot(receipt)
		if err != nil || got != want {
			return errors.New("private raw evidence receipt root mismatch")
		}
	}
	return nil
}

func privateRawFileInventory(
	rawRoot, expectedRootSHA256 string,
) ([]RawFileDigest, error) {
	rootDigest, _, err := controller.DigestOutputPath(rawRoot, "directory")
	if err != nil {
		return nil, fmt.Errorf("private raw evidence root: %w", err)
	}
	if rootDigest != expectedRootSHA256 {
		return nil, errors.New("private raw evidence root digest mismatch")
	}
	files := make([]RawFileDigest, 0, 16)
	err = filepath.WalkDir(rawRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == rawRoot || entry.IsDir() {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular private raw evidence is forbidden: %s", path)
		}
		relative, err := filepath.Rel(rawRoot, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if !validLocator(relative) || len(relative) > privateMaxPathBytes {
			return errors.New("private raw evidence path is invalid")
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		hasher := sha256.New()
		count, copyErr := io.Copy(hasher, file)
		closeErr := file.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			return err
		}
		if count != info.Size() || count < 0 {
			return errors.New("private raw evidence size changed during capture")
		}
		files = append(files, RawFileDigest{
			Path: relative, BytesU64: strconv.FormatInt(count, 10),
			SHA256: hex.EncodeToString(hasher.Sum(nil)),
		})
		if len(files) > privateMaxFileCount {
			return errors.New("private raw evidence file count exceeded")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) == 0 {
		return nil, errors.New("private raw evidence root contains no files")
	}
	postDigest, _, err := controller.DigestOutputPath(rawRoot, "directory")
	if err != nil {
		return nil, fmt.Errorf("private raw evidence root post-inventory: %w", err)
	}
	if postDigest != expectedRootSHA256 {
		return nil, errors.New("private raw evidence root changed during capture")
	}
	return files, nil
}

func privateReceiptRoot(receipt PrivateReceipt) (string, error) {
	receipt.PrivateReceiptRootSHA256 = strings.Repeat("0", 64)
	raw, err := canonicalJSON(receipt)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte(privateRootDomain), raw...))
	return hex.EncodeToString(digest[:]), nil
}
