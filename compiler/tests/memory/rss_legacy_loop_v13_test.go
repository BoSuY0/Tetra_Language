package memory_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Wave 10b measured five loops that the default lane built on the previous
// default route. They kept every 64 KiB fill: 4-8 KiB of resident growth per
// iteration and no release. They now select V2 on the default lane. This net
// keeps that selection, exact birth/release balance, flat fresh-process RSS
// and the forced-legacy native result.
const rssLegacyLoopFillV13 = `func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    bytes[0] = 7
    bytes[65535] = 11
    return bytes
`

const rssLegacyLoopMainV13 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < %d:
        let result: Int = step(i)
        if result != 0:
            return 1
        i = i + 1
    return 0
`

type rssLegacyLoopShapeV13 struct {
	name string
	body string
	// Births per thousand iterations, read from the source: every fill and
	// every String copy is one owner.
	birthsPerThousand uint64
}

var rssLegacyLoopShapesV13 = []rssLegacyLoopShapeV13{
	{"match_iflet_03", `enum Packet:
    case bytes([]u8)
    case empty
` + rssLegacyLoopFillV13 + `func count(p: consume Packet) -> Int:
    match p:
    case Packet.bytes(a):
        return a.len
    case Packet.empty:
        return 0
func step(i: Int) -> Int uses alloc, mem:
    let p: Packet = Packet.bytes(fill())
    return count(p) - 65536
`, 1000},
	{"enum_payload_03", `enum Mixed:
    case pair(String, []u8)
    case empty
` + rssLegacyLoopFillV13 + `func step(i: Int) -> Int uses alloc, mem:
    let value: Mixed = Mixed.pair("hello".copy(), fill())
    match value:
    case Mixed.pair(text, bytes):
        return text.len + bytes.len - 65541
    case Mixed.empty:
        return 1
`, 2000},
	{"enum_payload_04", `enum Packet:
    case bytes([]u8)
    case empty
` + rssLegacyLoopFillV13 + `func step(i: Int) -> Int uses alloc, mem:
    var packet: Packet = Packet.empty
    if i % 2 == 0:
        packet = Packet.bytes(fill())
    match packet:
    case Packet.bytes(a):
        if i % 2 != 0:
            return 1
        return a.len - 65536
    case Packet.empty:
        return i % 2 - 1
`, 500},
	{"enum_payload_05", `enum Packet:
    case bytes([]u8)
    case empty
` + rssLegacyLoopFillV13 + `func forward(value: consume Packet) -> Packet:
    return value
func step(i: Int) -> Int uses alloc, mem:
    let first: Packet = Packet.bytes(fill())
    let second: Packet = forward(first)
    match second:
    case Packet.bytes(a):
        return a.len - 65536
    case Packet.empty:
        return 1
`, 1000},
	{"optional_sum_06", `enum Either:
    case bytes([]u8)
    case text(String)
` + rssLegacyLoopFillV13 + `func step(i: Int) -> Int uses alloc, mem:
    var value: Either = Either.text("hello".copy())
    if i % 2 == 0:
        value = Either.bytes(fill())
    match value:
    case Either.bytes(a):
        return a.len - 65536
    case Either.text(text):
        return text.len - 5
`, 1500},
}

var rssLegacyLoopPeakPatternV13 = regexp.MustCompile(`isolated native peak resident set: (\d+) kB`)

// The fresh probe process execs the native image under the exact smaps
// observer; the compiler-heavy test process is never measured.
func rssLegacyLoopFreshPeakV13(t *testing.T, path string) int64 {
	t.Helper()
	command := nativeRSSHelperCommandV10c(t,
		"-test.run=^TestThrowingAggregateResultReleasesEveryPathV1$", "-test.v", "--",
		"1600000", "65536", path)
	command.Env = append(os.Environ(), "TETRA_NATIVE_RSS_PROBE_V1=1")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("isolated RSS probe: %v\n%s", err, output)
	}
	match := rssLegacyLoopPeakPatternV13.FindSubmatch(output)
	if match == nil {
		t.Fatalf("isolated RSS probe did not report a peak:\n%s", output)
	}
	peak, err := strconv.ParseInt(string(match[1]), 10, 64)
	if err != nil || peak <= 0 {
		t.Fatalf("isolated RSS probe peak %q: %v", match[1], err)
	}
	return peak
}

type rssLegacyLoopResultV13 struct {
	exit           int
	stdout, stderr []byte
}

func rssLegacyLoopRunV13(t *testing.T, path string) rssLegacyLoopResultV13 {
	t.Helper()
	var stdout, stderr bytes.Buffer
	command := exec.Command(path)
	command.Stdout, command.Stderr = &stdout, &stderr
	err := testkit.RunCommandContinuingEvidenceStops(command)
	exit := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("run %s: %v", path, err)
		}
		exit = exitErr.ExitCode()
	}
	return rssLegacyLoopResultV13{exit, stdout.Bytes(), stderr.Bytes()}
}

func TestRSSLegacyFallbackLoopsReleaseOnDefaultV13(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, shape := range rssLegacyLoopShapesV13 {
		t.Run(shape.name, func(t *testing.T) {
			peaks := map[int]int64{}
			for _, iterations := range []int{1000, 2000} {
				dir := t.TempDir()
				input := filepath.Join(dir, "main.tetra")
				source := shape.body + fmt.Sprintf(rssLegacyLoopMainV13, iterations)
				if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
					t.Fatal(err)
				}
				defaultPath := filepath.Join(dir, "default")
				stats, err := compiler.BuildFileWithStatsOpt(input, defaultPath, "linux-x64",
					compiler.BuildOptions{Jobs: 1})
				if err != nil {
					t.Fatalf("default build: %v", err)
				}
				if stats.MemoryRuntimeSelection.SelectedRoute != "v2" ||
					stats.MemoryRuntimeSelection.RequestedPolicy != "auto" {
					t.Fatalf("%d iterations: default selection = %#v", iterations,
						stats.MemoryRuntimeSelection)
				}
				legacyPath := filepath.Join(dir, "legacy")
				if _, err := compiler.BuildFileWithStatsOpt(input, legacyPath, "linux-x64",
					compiler.BuildOptions{
						Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
					}); err != nil {
					t.Fatalf("forced legacy build: %v", err)
				}
				births := shape.birthsPerThousand * uint64(iterations) / 1000
				testkit.RequireGlobalOwnedNativeReleaseV7(t, defaultPath, 0, births)
				got, want := rssLegacyLoopRunV13(t, defaultPath), rssLegacyLoopRunV13(t, legacyPath)
				if got.exit != want.exit || !bytes.Equal(got.stdout, want.stdout) ||
					!bytes.Equal(got.stderr, want.stderr) {
					t.Fatalf("default result %+v differs from forced legacy %+v", got, want)
				}
				peaks[iterations] = rssLegacyLoopFreshPeakV13(t, defaultPath)
				t.Logf("%d iterations: births=releases=%d exact peak Rss=%d KiB",
					iterations, births, peaks[iterations])
			}
			if peaks[2000] > peaks[1000]+512 {
				t.Fatalf("default RSS grew: 1000=%d, 2000=%d KiB", peaks[1000], peaks[2000])
			}
		})
	}
}
