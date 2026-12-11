package driver

import (
	"crypto/sha256"
	"fmt"

	"tetra_language/compiler/frontend/syntax"
)

func sourceCacheHashV1(file *frontend.FileAST) ([32]byte, error) {
	if file == nil {
		return [32]byte{}, fmt.Errorf("missing source file for cache identity")
	}
	if file.Src == nil && file.UnitDigest != ([32]byte{}) {
		// Unit literals already carry canonical magnitude, suffix and float bits.
		return file.UnitDigest, nil
	}
	identitySource, err := frontend.IntegerLiteralCacheIdentityV1(file.Src, file.Path)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(identitySource), nil
}
