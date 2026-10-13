//go:build !linux || !amd64

package testkit

import "testing"

func RequireGlobalOwnedNativePeakRSSV8(t *testing.T, path string, wantBirths uint64) int64 {
	t.Helper()
	t.Skip("global-owned provider tracing requires linux/amd64")
	return 0
}
