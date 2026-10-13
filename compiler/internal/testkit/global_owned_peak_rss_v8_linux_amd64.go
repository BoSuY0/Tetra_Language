//go:build linux && amd64

package testkit

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Sample only the fresh native image after its exec stop. /proc reports the
// current address space's high-water RSS. The compiler and the Go test helper's
// pre-exec address spaces are not the measured image. All V7 counter, digest,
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
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		t.Fatal(err)
	}
	peak, err := parseGlobalNativePeakRSSV8(string(data))
	if err != nil {
		t.Fatal(err)
	}
	return peak
}

func parseGlobalNativePeakRSSV8(status string) (int64, error) {
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "VmHWM:" {
			continue
		}
		if len(fields) != 3 || fields[2] != "kB" {
			return 0, fmt.Errorf("native VmHWM has invalid units or fields")
		}
		value, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil || value < 0 {
			return 0, fmt.Errorf("native VmHWM has an invalid value")
		}
		return value, nil
	}
	return 0, fmt.Errorf("native status has no VmHWM")
}
