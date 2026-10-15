//go:build linux && amd64

package testkit

import (
	"testing"
)

// Sample page-table totals only after the fresh native image's exec stop.
// The compiler and the Go helper's pre-exec pages are not the measured image.
// All V7 counter, digest,
// exit and cap checks still run; this helper adds no release authority.
func RequireGlobalOwnedNativePeakRSSV8(t *testing.T, path string, wantBirths uint64) int64 {
	t.Helper()
	var peak int64
	requireGlobalOwnedNativeReleaseV7(t, path, 0, wantBirths, &peak)
	if peak <= 0 {
		t.Fatal("fresh native image has no measured peak RSS")
	}
	t.Logf("fresh native post-exec peak RSS: %d KiB", peak)
	return peak
}

func globalNativePeakRSSV8(t *testing.T, pid int) int64 {
	t.Helper()
	return NativeResidentSnapshotV10c(t, pid).RSS
}

func parseGlobalNativePeakRSSV8(smaps string) (int64, error) {
	total, err := parseNativeSmapsV10c(smaps)
	return total.RSS, err
}
