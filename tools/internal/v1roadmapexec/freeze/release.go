package freeze

import (
	"errors"
	"path/filepath"
)

// ReleaseTrustReadyFiles binds the exact final trust-bundle and proof-seal
// bytes to a prepared generation, publishes one new receipt, and immediately
// performs the acquire-side validation before returning dispatch authority.
func ReleaseTrustReadyFiles(freezePath, trustBundlePath, proofSealPath, outPath string) (TrustReadyReceiptV1, error) {
	paths := []string{freezePath, trustBundlePath, proofSealPath, outPath}
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return TrustReadyReceiptV1{}, errors.New("bootstrap trust-ready paths must be clean and absolute")
		}
		if _, duplicate := seen[path]; duplicate {
			return TrustReadyReceiptV1{}, errors.New("bootstrap trust-ready paths must be distinct")
		}
		seen[path] = struct{}{}
	}
	var prepared FreezeReceiptV2
	if err := decodeCanonicalJSON(freezePath, &prepared); err != nil {
		return TrustReadyReceiptV1{}, err
	}
	trustDigest, _, err := digestRegularFile(trustBundlePath)
	if err != nil {
		return TrustReadyReceiptV1{}, err
	}
	sealDigest, _, err := digestRegularFile(proofSealPath)
	if err != nil {
		return TrustReadyReceiptV1{}, err
	}
	ready, err := ReleaseTrustReady(prepared, trustDigest, sealDigest)
	if err != nil {
		return TrustReadyReceiptV1{}, err
	}
	if err := writeCanonicalNew(outPath, ready, 0o600); err != nil {
		return TrustReadyReceiptV1{}, err
	}
	var acquired TrustReadyReceiptV1
	if err := decodeCanonicalJSON(outPath, &acquired); err != nil {
		return TrustReadyReceiptV1{}, err
	}
	if err := ValidateAcquire(prepared, acquired); err != nil {
		return TrustReadyReceiptV1{}, err
	}
	return acquired, nil
}
