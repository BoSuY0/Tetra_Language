//go:build !linux || !amd64

package testkit

import (
	"testing"
	"time"
)

type NativeResidentPeakV10c struct {
	RSS, PSS, AnonHuge int64
	Samples            int
	Stdout, Stderr     []byte
	terminal           nativeExactTerminalV10c
}

func RequireNativeExactRSSV10c(t *testing.T, path string,
	virtualKiB int64, deadline time.Duration,
) NativeResidentPeakV10c {
	t.Helper()
	t.Skip("exact native resident measurements require linux/amd64")
	return NativeResidentPeakV10c{}
}
