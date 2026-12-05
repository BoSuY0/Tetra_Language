package memory_test

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/internal/testkit"
)

const (
	// A short cleanup probe reached 1,083,408 KiB of virtual address space.
	// The cap leaves it approximately 407 MiB for transient mappings.
	soakVirtualKiBV19  = 1_500_000
	soakResidentKiBV19 = 2 * 1024
	// On this host VmHWM undercounted the exact peak by at most 212 KiB in E10.
	lightSoakResidentKiBV19 = soakResidentKiBV19 - 256
)

func soakTierV19() string {
	tier := os.Getenv("TETRA_MEMORY_SOAK_TIER")
	if tier == "" {
		return "light"
	}
	return tier
}

func shortenedSoakV19() bool {
	tier := soakTierV19()
	return tier == "short" || tier == "light"
}

func soakSourceV19(source string) string {
	if !shortenedSoakV19() {
		// Keep the original source bytes, including the original expected totals.
		return strings.NewReplacer(
			"({{SOAK_ROUNDS}} / 2) * 10", "10000000",
			"({{SOAK_ROUNDS}} / 2) * 7", "7000000",
			"{{SOAK_ROUNDS}} * 7", "14000000",
			"{{SOAK_ROUNDS}} * 12", "24000000",
			"({{SOAK_ROUNDS}} / 2)", "1000000",
			"{{SOAK_ROUNDS}}", "2000000",
		).Replace(source)
	}
	source = strings.ReplaceAll(source, "{{SOAK_ROUNDS}}", "200000")
	if soakTierV19() == "light" {
		source = lightSoakSourceV19(source)
	}
	return source
}

// Insert a single observable syscall after the loop, before main returns.
// If a future fixture changes shape, the observer rejects the missing marker.
func lightSoakSourceV19(source string) string {
	const header = "func main() -> Int\nuses alloc, mem:"
	start := strings.Index(source, header)
	if start < 0 {
		return source
	}
	body := start + len(header)
	exit := strings.Index(source[body:], "\n    return ")
	if exit < 0 {
		return source
	}
	exit += body
	return source[:start] + "func main() -> Int\nuses alloc, mem, io:" +
		source[body:exit] + "\n    print(\"TETRA_SOAK_BOUNDARY_V19\")" + source[exit:]
}

func soakVirtualLimitV19(historical int64) int64 {
	if !shortenedSoakV19() {
		return historical
	}
	return soakVirtualKiBV19
}

func soakResidentLimitV19(historical int64) int64 {
	if !shortenedSoakV19() {
		return historical
	}
	if soakTierV19() == "light" {
		return lightSoakResidentKiBV19
	}
	return soakResidentKiBV19
}

func runTieredSoakRSSV19(t *testing.T, name, path string, virtualKB, residentKB int64,
	receiptArgs ...string) {
	t.Helper()
	switch tier := soakTierV19(); tier {
	case "full":
		// The exact gate consumes this event as the two-million-round receipt.
		t.Log("soak tier=historical rounds=2000000 observer=exact")
	case "short":
		t.Log("soak tier=short rounds=200000 observer=exact")
		receiptArgs = nil
	case "light":
		t.Log("soak tier=light rounds=200000 observer=live_count+VmHWM")
		nativeSoakV13(t, func() {
			testkit.RequireNativeLightSoakV19(t, path, virtualKB, residentKB, 30*time.Second)
		})
		return
	default:
		t.Fatalf("unknown TETRA_MEMORY_SOAK_TIER %q", tier)
	}
	runSoakRSSV13(t, name, path, virtualKB, residentKB, receiptArgs...)
}

func TestSoakRoundsV19(t *testing.T) {
	for _, test := range []struct{ tier, rounds string }{
		{"", "200000"},
		{"full", "2000000"},
		{"short", "200000"},
		{"light", "200000"},
		{"invalid", "2000000"},
	} {
		t.Run(test.tier, func(t *testing.T) {
			t.Setenv("TETRA_MEMORY_SOAK_TIER", test.tier)
			if got := soakSourceV19("{{SOAK_ROUNDS}}"); got != test.rounds {
				t.Fatalf("rounds = %s, want %s", got, test.rounds)
			}
		})
	}
}

func TestSoakSourceV19(t *testing.T) {
	const light = "(200000 / 2) * 10 (200000 / 2) * 7 200000 * 7 200000 * 12 " +
		"(200000 / 2) 200000"
	for _, test := range []struct {
		tier, want string
		virtual    int64
		resident   int64
	}{
		{"", light, soakVirtualKiBV19, lightSoakResidentKiBV19},
		{"full", "10000000 7000000 14000000 24000000 1000000 2000000", 4000000, 73728},
		{"invalid", "10000000 7000000 14000000 24000000 1000000 2000000", 4000000, 73728},
		{"short", "(200000 / 2) * 10 (200000 / 2) * 7 200000 * 7 200000 * 12 " +
			"(200000 / 2) 200000", soakVirtualKiBV19, soakResidentKiBV19},
		{"light", light, soakVirtualKiBV19, lightSoakResidentKiBV19},
	} {
		t.Run(test.tier, func(t *testing.T) {
			t.Setenv("TETRA_MEMORY_SOAK_TIER", test.tier)
			source := "({{SOAK_ROUNDS}} / 2) * 10 ({{SOAK_ROUNDS}} / 2) * 7 " +
				"{{SOAK_ROUNDS}} * 7 {{SOAK_ROUNDS}} * 12 " +
				"({{SOAK_ROUNDS}} / 2) {{SOAK_ROUNDS}}"
			if got := soakSourceV19(source); got != test.want {
				t.Fatalf("source = %q, want %q", got, test.want)
			}
			if got := soakVirtualLimitV19(4000000); got != test.virtual {
				t.Fatalf("virtual limit = %d, want %d", got, test.virtual)
			}
			if got := soakResidentLimitV19(72 * 1024); got != test.resident {
				t.Fatalf("resident limit = %d, want %d", got, test.resident)
			}
		})
	}
}

func TestSoakTierRejectsUnknownV19(t *testing.T) {
	t.Parallel()
	if os.Getenv("TETRA_TEST_UNKNOWN_SOAK_TIER_V19") == "1" {
		runTieredSoakRSSV19(t, "unused", "unused", 0, 0)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestSoakTierRejectsUnknownV19$", "-test.v")
	cmd.Env = append(os.Environ(), "TETRA_TEST_UNKNOWN_SOAK_TIER_V19=1",
		"TETRA_MEMORY_SOAK_TIER=invalid")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), `unknown TETRA_MEMORY_SOAK_TIER "invalid"`) {
		t.Fatalf("unknown tier = %v, output=%q", err, out)
	}
}

func TestLightSoakSourceV19(t *testing.T) {
	t.Parallel()
	const source = "func main() -> Int\nuses alloc, mem:\n" +
		"    while i < 200000:\n        i = i + 1\n    return i\n"
	want := "func main() -> Int\nuses alloc, mem, io:\n" +
		"    while i < 200000:\n        i = i + 1\n" +
		"    print(\"TETRA_SOAK_BOUNDARY_V19\")\n    return i\n"
	if got := lightSoakSourceV19(source); got != want {
		t.Fatalf("light source = %q, want %q", got, want)
	}
	unrecognized := "func main() -> Int:\n    return 0\n"
	if got := lightSoakSourceV19(unrecognized); got != unrecognized {
		t.Fatalf("unexpected source rewrite: %q", got)
	}
}
