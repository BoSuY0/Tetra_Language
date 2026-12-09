//go:build linux && amd64

package testkit

import (
	"runtime"
	"testing"
)

// RequireNativeReleaseAndRSS checks the provider, resident peaks, and
// optional Island releases in one execution of a single-threaded image.
// The trace retains the 1,600,000 KiB address-space cap and 30 s deadline.
func RequireNativeReleaseAndRSS(t *testing.T, path string, wantBirths uint64,
	islands bool,
) NativeResidentPeakV10c {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	combined := globalNativeCombinedTraceV7{}
	if islands {
		combined.island = newIslandTraceStateV2(nil)
	}
	result := runGlobalNativeSyscallTraceV7(t, path, true, &combined)
	result.requireBalanced(t, 0, wantBirths)
	if combined.island != nil {
		combined.island.requireResult(t, result.exit, result.out, result.errorOut, 0, "")
	}
	if result.rssSamples < 2 || result.peakRSS <= 0 {
		t.Fatalf("native image had insufficient RSS samples: %d, peak=%d",
			result.rssSamples, result.peakRSS)
	}
	return NativeResidentPeakV10c{
		NativeResidentV10c: NativeResidentV10c{
			RSS: result.peakRSS, PSS: result.peakPSS, AnonHuge: result.peakHugeKiB,
		},
		Samples: result.rssSamples, Stdout: result.out, Stderr: result.errorOut,
	}
}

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
