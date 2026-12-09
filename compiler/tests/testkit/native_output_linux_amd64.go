//go:build linux && amd64

package testkit

import (
	"io"
	"math"
	"os"
)

func readNativeOutput(file *os.File) ([]byte, error) {
	return io.ReadAll(io.NewSectionReader(file, 0, math.MaxInt64))
}
