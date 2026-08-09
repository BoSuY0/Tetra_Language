package compiler

import (
	"crypto/sha256"
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

func sourceCacheHashV1(file *frontend.FileAST) ([32]byte, error) {
	if file == nil {
		return [32]byte{}, fmt.Errorf("missing source file for cache identity")
	}
	identitySource, err := frontend.IntegerLiteralCacheIdentityV1(file.Src, file.Path)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(identitySource), nil
}
