package memory_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"tetra_language/compiler/internal/testkit"
)

const (
	islandNativeRowsBinaryEnvV14  = "TETRA_ISLAND_NATIVE_ROWS_V14_BINARY"
	islandNativeRowsIslandsEnvV14 = "TETRA_ISLAND_NATIVE_ROWS_V14_ISLANDS"
	islandNativeRowsHeapEnvV14    = "TETRA_ISLAND_NATIVE_ROWS_V14_HEAP"
)

// islandNativeRowEvidenceV14 is what one fresh THP-disabled helper observed.
// Births come from the authenticated Island backing trace; every one of them
// was released exactly once or the helper failed.
type islandNativeRowEvidenceV14 struct {
	Exit, IslandBirths, IslandReleases int
	HeapBirths, HeapReleases           uint64
	PeakKiB, AnonHugeKiB               int64
	THP                                string
}

var (
	islandNativeRowsIslandLineV14 = regexp.MustCompile(
		`Island native exit=(\d+) births=(\d+) released_once=(\d+)`)
	islandNativeRowsHeapLineV14 = regexp.MustCompile(
		`global provider births=(\d+) releases=(\d+) live_count=0 live_bytes=0 exit=(\d+)`)
	islandNativeRowsPeakLineV14 = regexp.MustCompile(
		`V14 row evidence (\S+) peak_rss_kib=(\d+) anon_huge_kib=(-?\d+)`)
)

// islandNativeRowsTraceV14 runs the native image under a fresh helper process
// with transparent huge pages disabled. The Island trace runs when islands is
// set. The exact global-owned trace always runs with heapBirths as the exact
// birth and release count. A positive count measures RSS in that trace; zero
// measures the fresh post-exec image instead and requires no huge pages.
func islandNativeRowsTraceV14(
	t *testing.T, binary string, islands bool, heapBirths uint64,
) islandNativeRowEvidenceV14 {
	t.Helper()
	binary, err := filepath.Abs(binary)
	if err != nil {
		t.Fatal(err)
	}
	command := nativeRSSHelperCommandV10c(t,
		"-test.run=^TestIslandNativeRowsV14Helper$", "-test.v")
	flag := "0"
	if islands {
		flag = "1"
	}
	command.Env = append(os.Environ(),
		islandNativeRowsBinaryEnvV14+"="+binary,
		islandNativeRowsIslandsEnvV14+"="+flag,
		islandNativeRowsHeapEnvV14+"="+strconv.FormatUint(heapBirths, 10),
	)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("THP-disabled native helper: %v\n%s", err, output)
	}
	var evidence islandNativeRowEvidenceV14
	atoi := func(text []byte) int64 {
		value, err := strconv.ParseInt(string(text), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	peak := islandNativeRowsPeakLineV14.FindSubmatch(output)
	if len(peak) != 4 {
		t.Fatalf("native helper did not report RSS evidence:\n%s", output)
	}
	evidence.THP = string(peak[1])
	evidence.PeakKiB, evidence.AnonHugeKiB = atoi(peak[2]), atoi(peak[3])
	if islands {
		match := islandNativeRowsIslandLineV14.FindSubmatch(output)
		if len(match) != 4 {
			t.Fatalf("native helper did not report Island births:\n%s", output)
		}
		evidence.Exit = int(atoi(match[1]))
		evidence.IslandBirths = int(atoi(match[2]))
		evidence.IslandReleases = int(atoi(match[3]))
	}
	match := islandNativeRowsHeapLineV14.FindSubmatch(output)
	if len(match) != 4 || uint64(atoi(match[1])) != heapBirths ||
		uint64(atoi(match[2])) != heapBirths {
		t.Fatalf("native helper heap trace differs from %d births:\n%s", heapBirths, output)
	}
	evidence.HeapBirths, evidence.HeapReleases = heapBirths, heapBirths
	evidence.Exit = int(atoi(match[3]))
	return evidence
}

// TestIslandNativeRowsV14Helper is the fresh process. Disabling THP here makes
// the measured image use 4 KiB pages, so a 1 MiB untouched payload cannot be
// counted as one resident 2 MiB huge page under machine load.
func TestIslandNativeRowsV14Helper(t *testing.T) {
	binary := os.Getenv(islandNativeRowsBinaryEnvV14)
	if binary == "" {
		t.Skip("fresh-process helper only")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("native helper requires an absolute executable path")
	}
	heap, err := strconv.ParseUint(os.Getenv(islandNativeRowsHeapEnvV14), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	thp, err := islandNativeRowsDisableTHPV14()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv(islandNativeRowsIslandsEnvV14) == "1" {
		testkit.RequireIslandNativeReleaseV2(t, binary, 0, "")
	}
	var peak, huge int64
	if heap > 0 {
		peak = testkit.RequireGlobalOwnedNativePeakRSSV8(t, binary, heap)
		// The global-owned trace reports Rss and Pss only.
		huge = -1
	} else {
		// A zero-heap row still runs the exact global-owned trace, so a stray
		// heap birth or an unreleased owner fails the row instead of being
		// assumed absent. RSS comes from the exact post-exec sampler below.
		testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, 0)
		resident := testkit.RequireNativeExactRSSV10c(t, binary, 1_600_000, 30*time.Second)
		if len(resident.Stdout) != 0 || len(resident.Stderr) != 0 {
			t.Fatalf("native stdout=%q stderr=%q", resident.Stdout, resident.Stderr)
		}
		peak, huge = resident.RSS, resident.AnonHuge
		if huge != 0 {
			t.Fatalf("native image has %d KiB AnonHugePages with %s", huge, thp)
		}
	}
	t.Logf("V14 row evidence %s peak_rss_kib=%d anon_huge_kib=%d", thp, peak, huge)
}
