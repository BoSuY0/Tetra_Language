package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/driver/buildreports"
	"tetra_language/compiler/opt/optlevel"
)

func TestStableIndexUsesTypedBoundsProofAndKeepsBackEdgeTrap(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"probe.tetra": `module probe

var calls: Int = 0

func seed(raw: Int) -> Int:
    calls = calls + 1
    return raw

func bounded(raw: Int) -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(11)
    var slot: Int = raw & 7
    var turn: Int = 0
    while turn < 8:
        data[slot] = turn + 1
        slot = (slot + 1) & 7
        turn = turn + 1
    return data[slot] + data[seed(raw) & 7]

func back_edge(outside: Int) -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(11)
    var slot: Int = 1
    var sum: Int = 0
    var turn: Int = 0
    while turn < 2:
        sum = sum + data[slot]
        slot = outside
        turn = turn + 1
    return sum

pub func main() -> Int uses alloc, mem:
    if bounded(13) != 2 || calls != 1:
        return 91
    return back_edge(11)
`})
	path := filepath.Join(root, "probe")
	opt := BuildOptions{Optimization: optlevel.O3, EmitBoundsReport: true}
	entry := filepath.Join(root, "probe.tetra")
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	report := readNativeBoundsReport(t, path)
	var reads, writes, checked int
	for _, fn := range report.Functions {
		for _, site := range fn.Sites {
			switch fn.Function {
			case "probe.bounded":
				if !site.Removed || !strings.HasPrefix(site.ProofID, "proof:stable-index:") {
					t.Errorf("missing stable index proof: %+v", site)
					continue
				}
				if strings.HasSuffix(site.Kind, ".load") {
					reads++
				} else if strings.HasSuffix(site.Kind, ".store") {
					writes++
				}
			case "probe.back_edge":
				if !site.Removed {
					checked++
				}
			}
		}
	}
	if reads != 2 || writes != 1 || checked != 1 {
		t.Errorf("removed %d loads, %d stores; kept %d back-edge checks", reads, writes, checked)
	}
	if output, status := runBinary(t, path); status != 1 ||
		!strings.HasPrefix(output, "tetra: bounds trap\n") {
		t.Errorf("expected back-edge bounds trap, got exit %d: %q", status, output)
	}
}

func TestNumericSliceLoopProvesStoreButKeepsCheckAfterRebind(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"ranges.tetra": `module ranges

func initialize(data: inout []i32) -> Int uses mem:
    var sum: Int = 0
    for i in 0..<data.len:
        data[i] = i + 1
        sum = sum + data[i]
    return sum

func shrink() -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(11)
    for j in 0..<data.len:
        if j == 1:
            data = core.make_i32(1)
        data[j] = j
    return 91

pub func main() -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(11)
    if initialize(data) != 66:
        return 90
    return shrink()
`})
	entry, path := filepath.Join(root, "ranges.tetra"), filepath.Join(root, "ranges")
	opt := BuildOptions{Optimization: optlevel.O3, EmitBoundsReport: true}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	var reads, writes, checked int
	for _, fn := range readNativeBoundsReport(t, path).Functions {
		for _, site := range fn.Sites {
			if fn.Function == "ranges.initialize" && site.Removed &&
				strings.HasPrefix(site.ProofID, "proof:for-index:") {
				switch {
				case strings.HasSuffix(site.Kind, ".load"):
					reads++
				case strings.HasSuffix(site.Kind, ".store") &&
					strings.HasSuffix(site.ProofID, ":index_store"):
					writes++
				}
			}
			if fn.Function == "ranges.shrink" && !site.Removed &&
				strings.HasSuffix(site.Kind, ".store") {
				checked++
			}
		}
	}
	if reads != 1 || writes != 1 || checked != 1 {
		t.Errorf("proved %d reads, %d writes; kept %d store checks", reads, writes, checked)
	}
	if output, status := runBinary(t, path); status != 1 ||
		!strings.HasPrefix(output, "tetra: bounds trap\n") {
		t.Errorf("expected bounds trap after rebind, got exit %d: %q", status, output)
	}
}

func readNativeBoundsReport(t *testing.T, path string) buildreports.BoundsReport {
	t.Helper()
	data, err := os.ReadFile(path + ".bounds.json")
	if err != nil {
		t.Fatal(err)
	}
	var report buildreports.BoundsReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	return report
}
