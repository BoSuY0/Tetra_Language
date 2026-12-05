//go:build !linux || !amd64

package testkit

import "testing"

func RequireNativeReleaseAndRSS(t *testing.T, path string, wantBirths uint64,
	islands bool,
) NativeResidentPeakV10c {
	t.Helper()
	t.Skip("native release and resident measurements require linux/amd64")
	return NativeResidentPeakV10c{}
}

func RequireGlobalOwnedNativePeakRSSV8(t *testing.T, path string, wantBirths uint64) int64 {
	t.Helper()
	t.Skip("global-owned provider tracing requires linux/amd64")
	return 0
}
