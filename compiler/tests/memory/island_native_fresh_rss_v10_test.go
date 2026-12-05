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

// Observe only the native image after exec. wait4's historical peak can
// include the helper's Go heap before exec and obscure a small native loop.
func islandNativeFreshRSSV10(t *testing.T, binary string) int64 {
	t.Helper()
	command := nativeRSSHelperCommandV10c(t,
		"-test.run=^TestIslandNativeFreshRSSHelperV10$", "-test.v")
	command.Env = append(os.Environ(), "TETRA_ISLAND_NATIVE_RSS_V10="+binary)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("fresh native RSS helper: %v\n%s", err, output)
	}
	match := regexp.MustCompile(`native post-exec peak RSS: (\d+) KiB`).FindSubmatch(output)
	if len(match) != 2 {
		t.Fatalf("fresh native helper did not report RSS:\n%s", output)
	}
	rss, err := strconv.ParseInt(string(match[1]), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("native post-exec peak RSS: %d KiB", rss)
	return rss
}

func TestIslandNativeFreshRSSHelperV10(t *testing.T) {
	t.Parallel()
	binary := os.Getenv("TETRA_ISLAND_NATIVE_RSS_V10")
	if binary == "" {
		t.Skip("fresh-process helper only")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("native helper requires an absolute executable path")
	}
	peak := testkit.RequireNativeExactRSSV10c(t, binary, 1_600_000, 30*time.Second)
	if len(peak.Stdout) != 0 || len(peak.Stderr) != 0 {
		t.Fatalf("native loop stdout=%q stderr=%q", peak.Stdout, peak.Stderr)
	}
	t.Logf("native post-exec peak RSS: %d KiB (%d samples)", peak.RSS, peak.Samples)
}
