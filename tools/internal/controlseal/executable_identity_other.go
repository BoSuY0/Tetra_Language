//go:build !linux || !amd64

package controlseal

import "os"

func MaterializeSealedExecutableV1(int, [32]byte) (*os.File, error) {
	return nil, failure("CSE3001", "sealed executable materialization requires Linux x86-64")
}

func ExecSealedExecutableV1(int, [32]byte, []string, []string) error {
	return failure("CSE3001", "sealed executable launch requires Linux x86-64")
}
