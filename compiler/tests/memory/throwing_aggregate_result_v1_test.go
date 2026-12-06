package memory_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Result leaves cross a throwing call through registers or SRet. The callee
// releases them on failure; their caller releases them on success.
func TestThrowingAggregateResultReleasesEveryPathV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	if os.Getenv("TETRA_NATIVE_RSS_PROBE_V1") == "1" {
		args := os.Args
		var receipt []string
		if n := len(args); n >= 9 && args[n-4] == "--branch-arm-memory-receipt-v1" {
			receipt, args = args[n-3:], args[:n-4]
		}
		if len(args) < 5 || args[len(args)-4] != "--" {
			t.Fatal("native RSS probe requires cap, limit, and executable")
		}
		virtualKB, virtualErr := strconv.ParseInt(args[len(args)-3], 10, 64)
		residentKB, residentErr := strconv.ParseInt(args[len(args)-2], 10, 64)
		if virtualErr != nil || residentErr != nil || virtualKB < 0 || residentKB <= 0 {
			t.Fatal("native RSS probe has invalid limits")
		}
		path := args[len(args)-1]
		peak := testkit.RequireNativeExactRSSV10c(t, path, virtualKB, 0)
		if receipt != nil && soakTierV19() == "full" {
			if err := testkit.WriteBranchArmMemoryReceiptV1(receipt[0], receipt[1], receipt[2],
				virtualKB, residentKB, peak); err != nil {
				t.Log("opted-in native Memory receipt was not retained")
			}
		}
		if peak.RSS > residentKB {
			t.Fatalf("isolated native peak resident set %d kB, want at most %d kB",
				peak.RSS, residentKB)
		}
		t.Logf("isolated native peak resident set: %d kB", peak.RSS)
		return
	}
	if os.Getenv("TETRA_THROWING_RESULT_RSS_PROBE_V1") == "1" {
		if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" {
			t.Fatal("native RSS probe requires an executable path")
		}
		runDeferredReleaseRSSV1(t, "isolated native", os.Args[len(os.Args)-1])
		return
	}
	for _, optimize := range []bool{false, true} {
		for _, leaves := range []int{1, 2, 3} {
			for _, fail := range []bool{false, true} {
				name := fmt.Sprintf("optimize_%t/leaves_%d/fail_%t", optimize, leaves, fail)
				t.Run(name, func(t *testing.T) {
					t.Parallel()
					source := throwingAggregateResultSourceV1(leaves, fail)
					dir := t.TempDir()
					input := filepath.Join(dir, "main.tetra")
					output := filepath.Join(dir, "main")
					if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
						t.Fatal(err)
					}
					_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
						compiler.BuildOptions{
							Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: optimize,
						})
					if err != nil {
						t.Fatalf("build throwing aggregate: %v", err)
					}
					runThrowingAggregateRSSV1(t, name, output)
				})
			}
		}
	}
	for _, optimize := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			name := fmt.Sprintf("named_borrow/optimize_%t/fail_%t", optimize, fail)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				source := throwingAggregateResultSourceV1(3, fail)
				source = strings.Replace(source, "func make(fail: Bool)",
					"func make(seed: borrow []u8, fail: Bool)", 1)
				source = strings.Replace(source, "    if fail:\n",
					"    if seed.len != 65536:\n        throw Failure.failed\n"+
						"    if seed[0] != 17:\n"+
						"        throw Failure.failed\n    if fail:\n", 1)
				source = strings.Replace(source, "    let pair: Pair = try make(fail)",
					"    let seed: []u8 = input()\n    let pair: Pair = try make(seed, fail)", 1)
				source += `
func input() -> []u8 uses alloc, mem:
    var data: []u8 = core.make_u8(65536)
    var offset: Int = 0
    while offset < data.len:
        data[offset] = 17
        offset = offset + 4096
    return data
`
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				output := filepath.Join(dir, "main")
				if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				_, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64",
					compiler.BuildOptions{
						Jobs: 1, MemoryRuntimeV2: true, ReleaseOptimize: optimize,
					})
				if err != nil {
					t.Fatalf("build throwing aggregate with named borrow: %v", err)
				}
				runThrowingAggregateRSSV1(t, name, output)
			})
		}
	}
}

func runThrowingAggregateRSSV1(t *testing.T, name, path string) {
	t.Helper()
	// A fork inherits the compiler's resident pages before exec. Measure from
	// a fresh test process so retained compiler caches cannot trigger the cap.
	command := nativeRSSHelperCommandV10c(t,
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--", path)
	command.Env = append(os.Environ(), "TETRA_THROWING_RESULT_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s isolated RSS probe: %v\n%s", name, err, output)
	}
	if !strings.Contains(string(output), "isolated native peak resident set:") {
		t.Fatalf("%s isolated RSS probe did not run:\n%s", name, output)
	}
	t.Logf("%s: %s", name, output)
}

// Measure a compiled executable from the existing fresh test-process probe.
// A direct fork from the compiler-heavy test process can report its inherited
// pre-exec resident peak instead of the compiled program's own peak.
func runIsolatedNativeRSSV1(t *testing.T, name, path string, virtualKB, residentKB int64,
	receiptArgs ...string) {
	t.Helper()
	args := []string{
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--",
		strconv.FormatInt(virtualKB, 10), strconv.FormatInt(residentKB, 10), path,
	}
	command := nativeRSSHelperCommandV10c(t, append(args, receiptArgs...)...)
	command.Env = append(os.Environ(), "TETRA_NATIVE_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s isolated RSS probe: %v\n%s", name, err, output)
	}
	if !strings.Contains(string(output), "isolated native peak resident set:") {
		t.Fatalf("%s isolated RSS probe did not run:\n%s", name, output)
	}
	t.Logf("%s: %s", name, output)
}

func TestIsolatedNativeRSSProbeRefusesLowLimitV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	command := exec.Command(os.Args[0],
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--",
		"0", "1", "/bin/true")
	command.Env = append(os.Environ(), "TETRA_NATIVE_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "want at most 1 kB") {
		t.Fatalf("isolated RSS probe accepted a false low bound: %v\n%s", err, output)
	}
}

func TestIsolatedNativeRSSProbeRejectsCapSetupFailureV1(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	command := exec.Command(os.Args[0],
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--",
		"9223372036854775807", "73728", "/bin/true")
	command.Env = append(os.Environ(), "TETRA_NATIVE_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "limit out of range") ||
		strings.Contains(string(output), "isolated native peak resident set:") {
		t.Fatalf("isolated RSS probe ran without its virtual cap: %v\n%s", err, output)
	}
}

func throwingAggregateResultSourceV1(leaves int, fail bool) string {
	var fields, allocations, writes strings.Builder
	var initializers, reads []string
	want := 3
	for index := 0; index < leaves; index++ {
		name := fmt.Sprintf("leaf%d", index)
		value := 3 + 2*index
		fmt.Fprintf(&fields, "    %s: []u8\n", name)
		fmt.Fprintf(&allocations, "    var %s: []u8 = core.make_u8(65536)\n", name)
		fmt.Fprintf(&writes, "        %s[offset] = %d\n", name, value)
		initializers = append(initializers, name+": "+name)
		reads = append(reads, "pair."+name+"[0]")
		want += value
	}
	if fail {
		want = 7
	}
	return fmt.Sprintf(`enum Failure:
    case failed
struct Pair:
%sfunc make(fail: Bool) -> Pair throws Failure uses alloc, mem:
%s    var offset: Int = 0
    while offset < 65536:
%s        offset = offset + 4096
    if fail:
        throw Failure.failed
    let pair: Pair = Pair(%s)
    return pair
func inspect(fail: Bool) -> Int throws Failure uses alloc, mem:
    var guard: []u8 = core.make_u8(65536)
    var offset: Int = 0
    while offset < guard.len:
        guard[offset] = 9
        offset = offset + 4096
    let pair: Pair = try make(fail)
    return %s + guard[0] - 6
func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < 2048:
        let status: Int = catch inspect(%t):
        case Failure.failed:
            7
        bad = bad + status - %d
        i = i + 1
    if bad != 0:
        return 1
    return 0
`, fields.String(), allocations.String(), writes.String(),
		strings.Join(initializers, ", "), strings.Join(reads, " + "), fail, want)
}
