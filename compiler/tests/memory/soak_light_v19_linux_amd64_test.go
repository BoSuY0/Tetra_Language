//go:build linux && amd64

package memory_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/testkit"
)

func TestLightSoakRejectsLowPeakLimitV19(t *testing.T) {
	t.Parallel()
	if path := os.Getenv("TETRA_LIGHT_SOAK_LOW_LIMIT_V19"); path != "" {
		testkit.RequireNativeLightSoakV19(t, path, 1_500_000, 1, 30*time.Second)
		return
	}
	source := lightSoakSourceV19(`
func main() -> Int
uses alloc, mem:
    var i: Int = 0
    while i < 8:
        let item: []u8 = core.make_u8(4096)
        drop(item)
        i = i + 1
    return 0
`)
	path, err := buildBlockLocalSource(t, "light-soak-low-limit", source)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestLightSoakRejectsLowPeakLimitV19$", "-test.v")
	cmd.Env = append(os.Environ(), "TETRA_LIGHT_SOAK_LOW_LIMIT_V19="+path)
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "want at most 1 KiB") {
		t.Fatalf("low peak limit = %v, output=%q", err, out)
	}
}
