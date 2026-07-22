package freeze

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

type proofSealBinding struct {
	Schema         string `json:"schema"`
	TaskID         string `json:"task_id"`
	VectorSHA256   string `json:"vector_sha256"`
	SealRootSHA256 string `json:"seal_root_sha256"`
}

// CaptureTrustBundleFiles is the sole current capture producer for WK-EXE-06.
// Freeze publishes immutable members and the trust-input manifest first;
// capture then creates and durably publishes the bundle. The later activation
// pointer is deliberately not an input to this operation.
func CaptureTrustBundleFiles(ctx context.Context, repoRoot, inputsPath, outPath string) (TrustBundleV2, error) {
	for _, path := range []string{repoRoot, inputsPath, outPath} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return TrustBundleV2{}, errors.New("bootstrap trust-bundle paths must be clean and absolute")
		}
	}
	if repoRoot == inputsPath || repoRoot == outPath || inputsPath == outPath {
		return TrustBundleV2{}, errors.New("bootstrap trust-bundle paths must be distinct")
	}
	if _, err := cleanCommit(ctx, repoRoot); err != nil {
		return TrustBundleV2{}, err
	}
	var inputs TrustInputsV1
	if err := decodeCanonicalJSON(inputsPath, &inputs); err != nil {
		return TrustBundleV2{}, err
	}
	inputsDigest, _, err := digestRegularFile(inputsPath)
	if err != nil {
		return TrustBundleV2{}, err
	}
	if err := validateTransitiveInputDigests(repoRoot, inputs); err != nil {
		return TrustBundleV2{}, err
	}
	commit, err := sourceCommitFromTrustInputs(repoRoot, inputs)
	if err != nil {
		return TrustBundleV2{}, err
	}
	bundle, err := FinalizeTrustBundle(inputs.ExecutionGenerationU64, commit, inputsDigest, inputs.TrustInputRootSHA256)
	if err != nil {
		return TrustBundleV2{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TrustBundleV2{}, err
	}
	if err := durableReplaceNew(outPath, bundle, 0o644); err != nil {
		return TrustBundleV2{}, err
	}
	return bundle, nil
}

func sourceCommitFromTrustInputs(repoRoot string, inputs TrustInputsV1) (string, error) {
	ledgerPath := filepath.Join(repoRoot, filepath.FromSlash(inputs.Entries[0].Locator))
	var ledger SourceDigestLedgerV1
	if err := decodeCanonicalJSON(ledgerPath, &ledger); err != nil {
		return "", err
	}
	if ledger.Schema != ledgerSchema || len(ledger.SourceCommit) != 40 {
		return "", errors.New("BOOTSTRAP_SOURCE_LEDGER_INVALID")
	}
	if decoded, err := hex.DecodeString(ledger.SourceCommit); err != nil || len(decoded) != 20 || ledger.SourceCommit != strings.ToLower(ledger.SourceCommit) {
		return "", errors.New("BOOTSTRAP_SOURCE_LEDGER_INVALID")
	}
	wantRoot := ledger.LedgerRootSHA256
	refinalized, err := finalizeLedger(ledger)
	if err != nil || refinalized.LedgerRootSHA256 != wantRoot {
		return "", errors.New("BOOTSTRAP_SOURCE_LEDGER_INVALID")
	}
	return ledger.SourceCommit, nil
}

func ReleaseTrustReadyFiles(repoRoot, inputsPath, trustBundlePath, proofSealPath, outPath string) (FreezeReceiptV2, error) {
	paths := []string{repoRoot, inputsPath, trustBundlePath, proofSealPath, outPath}
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return FreezeReceiptV2{}, errors.New("bootstrap trust-ready paths must be clean and absolute")
		}
		if _, duplicate := seen[path]; duplicate {
			return FreezeReceiptV2{}, errors.New("bootstrap trust-ready paths must be distinct")
		}
		seen[path] = struct{}{}
	}
	if info, err := os.Lstat(repoRoot); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return FreezeReceiptV2{}, errors.New("bootstrap repository root must be a real directory")
	}
	lock, err := openActivationLock(outPath)
	if err != nil {
		return FreezeReceiptV2{}, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return FreezeReceiptV2{}, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	if _, err := os.Lstat(outPath); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return FreezeReceiptV2{}, errors.New("bootstrap activation pointer already exists")
		}
		return FreezeReceiptV2{}, err
	}
	inputs, inputsDigest, bundle, bundleDigest, seal, sealDigest, err := readTrustChain(inputsPath, trustBundlePath, proofSealPath)
	if err != nil {
		return FreezeReceiptV2{}, err
	}
	if err := validateTransitiveTrustInputs(repoRoot, inputs, seal); err != nil {
		return FreezeReceiptV2{}, err
	}
	if err := ValidateTrustBundle(inputs, inputsDigest, bundle); err != nil {
		return FreezeReceiptV2{}, err
	}
	receipt, err := ReleaseTrustReady(inputs, bundle, bundleDigest, sealDigest)
	if err != nil {
		return FreezeReceiptV2{}, err
	}
	if err := durableReplaceNew(outPath, receipt, 0o600); err != nil {
		return FreezeReceiptV2{}, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH); err != nil {
		return FreezeReceiptV2{}, err
	}
	return acquireTrustReadyFilesLocked(repoRoot, inputsPath, trustBundlePath, proofSealPath, outPath)
}

func AcquireTrustReadyFiles(repoRoot, inputsPath, trustBundlePath, proofSealPath, receiptPath string) (FreezeReceiptV2, error) {
	lock, err := openActivationLock(receiptPath)
	if err != nil {
		return FreezeReceiptV2{}, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_SH); err != nil {
		return FreezeReceiptV2{}, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return acquireTrustReadyFilesLocked(repoRoot, inputsPath, trustBundlePath, proofSealPath, receiptPath)
}

func acquireTrustReadyFilesLocked(repoRoot, inputsPath, trustBundlePath, proofSealPath, receiptPath string) (FreezeReceiptV2, error) {
	inputs, inputsDigest, bundle, bundleDigest, seal, sealDigest, err := readTrustChain(inputsPath, trustBundlePath, proofSealPath)
	if err != nil {
		return FreezeReceiptV2{}, err
	}
	if err := validateTransitiveTrustInputs(repoRoot, inputs, seal); err != nil {
		return FreezeReceiptV2{}, err
	}
	var receipt FreezeReceiptV2
	if err := decodeCanonicalJSON(receiptPath, &receipt); err != nil {
		return FreezeReceiptV2{}, err
	}
	if receipt.BootstrapTrustBundleSHA256 != bundleDigest {
		return FreezeReceiptV2{}, errors.New("BOOTSTRAP_TRUST_BUNDLE_MISMATCH")
	}
	if err := ValidateAcquire(inputs, inputsDigest, bundle, sealDigest, receipt); err != nil {
		return FreezeReceiptV2{}, err
	}
	return receipt, nil
}

func readTrustChain(inputsPath, bundlePath, sealPath string) (TrustInputsV1, string, TrustBundleV2, string, proofSealBinding, string, error) {
	var inputs TrustInputsV1
	if err := decodeCanonicalJSON(inputsPath, &inputs); err != nil {
		return TrustInputsV1{}, "", TrustBundleV2{}, "", proofSealBinding{}, "", err
	}
	inputsDigest, _, err := digestRegularFile(inputsPath)
	if err != nil {
		return TrustInputsV1{}, "", TrustBundleV2{}, "", proofSealBinding{}, "", err
	}
	var bundle TrustBundleV2
	if err := decodeCanonicalJSON(bundlePath, &bundle); err != nil {
		return TrustInputsV1{}, "", TrustBundleV2{}, "", proofSealBinding{}, "", err
	}
	bundleDigest, _, err := digestRegularFile(bundlePath)
	if err != nil {
		return TrustInputsV1{}, "", TrustBundleV2{}, "", proofSealBinding{}, "", err
	}
	var seal proofSealBinding
	if err := decodeCanonicalJSON(sealPath, &seal); err != nil {
		return TrustInputsV1{}, "", TrustBundleV2{}, "", proofSealBinding{}, "", err
	}
	sealDigest, _, err := digestRegularFile(sealPath)
	return inputs, inputsDigest, bundle, bundleDigest, seal, sealDigest, err
}

func validateTransitiveTrustInputs(repoRoot string, inputs TrustInputsV1, seal proofSealBinding) error {
	if err := ValidateTrustInputs(inputs); err != nil {
		return err
	}
	if seal.Schema != "tetra.v1.bootstrap-proof-seal.v1" || seal.TaskID != "WK-EXE-05" || seal.VectorSHA256 != inputs.Entries[3].SHA256 {
		return errors.New("BOOTSTRAP_PROOF_VECTOR_MISMATCH")
	}
	if _, err := decodeDigest(seal.SealRootSHA256); err != nil || isZeroDigest(seal.SealRootSHA256) {
		return errors.New("BOOTSTRAP_PROOF_SEAL_MISMATCH")
	}
	return validateTransitiveInputDigests(repoRoot, inputs)
}

func validateTransitiveInputDigests(repoRoot string, inputs TrustInputsV1) error {
	if err := ValidateTrustInputs(inputs); err != nil {
		return err
	}
	for _, entry := range inputs.Entries {
		if entry.Kind == "DIGEST" {
			continue
		}
		path := filepath.Join(repoRoot, filepath.FromSlash(entry.Locator))
		if !within(repoRoot, path) {
			return errors.New("BOOTSTRAP_TRUST_INPUT_PATH_ESCAPE")
		}
		var digest string
		var err error
		switch entry.Kind {
		case "FILE":
			digest, _, err = digestRegularFile(path)
		case "TREE":
			digest, _, err = digestTreeV2(path)
		default:
			err = errors.New("unsupported trust-input kind")
		}
		if err != nil || digest != entry.SHA256 {
			return fmt.Errorf("BOOTSTRAP_TRUST_INPUT_DRIFT: %s", entry.Locator)
		}
	}
	return nil
}

func openActivationLock(receiptPath string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(receiptPath), 0o755); err != nil {
		return nil, err
	}
	return os.OpenFile(receiptPath+".lock", os.O_RDWR|os.O_CREATE, 0o600)
}

func durableReplaceNew(path string, value any, mode fs.FileMode) error {
	data, err := canonicalBytes(value)
	if err != nil {
		return err
	}
	directory := filepath.Dir(path)
	temp, err := os.CreateTemp(directory, "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	if err := temp.Chmod(mode); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("bootstrap activation pointer already exists")
	}
	if err := os.Rename(tempPath, path); err != nil {
		return err
	}
	cleanup = false
	dir, err := os.Open(directory)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
