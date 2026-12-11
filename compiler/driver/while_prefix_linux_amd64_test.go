package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestWhilePrefixPreservesTailAndCheckedLoads(t *testing.T) {
	const source = `module probe

func scan(data: []i32, end: Int) -> Int uses mem:
    var limit: Int = end
    var i: Int = 0
    var sum: Int = 0
    while i <= limit + 2:
        var rounds: Int = 2
        if i < limit:
            sum = sum + data[i]
        else if i == limit:
            sum = sum + 29
        else:
            sum = sum + 120
            rounds = 4
        var r: Int = 0
        while r < rounds:
            sum = sum + r + 1
            r = r + 1
        i = i + 2
    return sum + i

pub func main() -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(4)
    data[0] = 1
    data[2] = 5
`
	for _, tc := range []struct {
		name, main string
		exit       int
		mutates    bool
	}{
		{
			name: "tails and overflow",
			main: `    if scan(data, 1) != 138 || scan(data, 2) != 172:
        return 41
    if scan(data, 3) != 148 || scan(data, 0) != 166 || scan(data, -2) != 132:
        return 42
    if scan(data, 2147483647) != 0:
        return 43
    return 0
`,
		},
		{name: "out of bounds in prefix", main: "    return scan(data, 5)\n", exit: 1},
		{
			name: "mutable bound", mutates: true,
			main: `    if scan(data, 3) != 172:
        return 51
    return 0
`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			entry, out := filepath.Join(root, "probe.t4"), filepath.Join(root, "probe")
			probe, wantChecks := source+tc.main, 2
			if tc.mutates {
				const read = "            sum = sum + data[i]\n"
				probe = strings.Replace(probe, read, read+"            limit = limit - 1\n", 1)
				wantChecks = 1
			}
			writeTestFiles(t, root, map[string]string{"probe.t4": probe})
			options := BuildOptions{Optimization: optlevel.O3, EmitBoundsReport: true}
			if _, err := BuildFileWithStatsOpt(entry, out, "linux-x64", options); err != nil {
				t.Fatal(err)
			}
			checks := 0
			for _, fn := range readNativeBoundsReport(t, out).Functions {
				if fn.Function == "probe.scan" {
					checks = fn.Left
					if fn.Removed != 0 {
						t.Fatalf("loop prefix removed a required bounds check: %+v", fn)
					}
				}
			}
			if checks != wantChecks {
				t.Fatalf("bounds checks = %d, want %d", checks, wantChecks)
			}
			output, status := runBinary(t, out)
			if status != tc.exit || status == 1 && !strings.HasPrefix(output, "tetra: bounds trap") {
				t.Fatalf("exit %d, output %q; want exit %d", status, output, tc.exit)
			}
		})
	}
}

func TestRotatedScanKeepsBoundsOnEntryAndBackedge(t *testing.T) {
	const source = `module probe

func scan(data: []i32, ceiling: Int, stop: Int, skip: Int) -> Int uses mem:
    var i: Int = 0
    while data[i] < ceiling:
        if i == stop:
            break
        i = i + 1
        if i == skip:
            continue
        i = i + 1
    return i

pub func main() -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(4)
    data[3] = 8
`
	for _, trial := range []struct {
		name, main string
		exit       int
	}{
		{"loop exits", `    if scan(data, 0, -1, -1) != 0:
        return 11
    if scan(data, 20, 2, -1) != 2 || scan(data, 4, -1, 1) != 3:
        return 12
    return 0
`, 0},
		{"empty slice", `    var empty: []i32 = core.make_i32(0)
    return scan(empty, 1, -1, -1)
`, 1},
		{"backedge out of bounds", "    return scan(data, 20, -1, -1)\n", 1},
	} {
		t.Run(trial.name, func(t *testing.T) {
			root := t.TempDir()
			entry, out := filepath.Join(root, "probe.t4"), filepath.Join(root, "probe")
			writeTestFiles(t, root, map[string]string{"probe.t4": source + trial.main})
			opt := BuildOptions{Optimization: optlevel.O3, EmitBoundsReport: true}
			if _, err := BuildFileWithStatsOpt(entry, out, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			checks := 0
			for _, fn := range readNativeBoundsReport(t, out).Functions {
				if fn.Function == "probe.scan" {
					checks = fn.Left
				}
			}
			if checks != 2 {
				t.Fatalf("bounds checks = %d, want one at entry and one at the backedge", checks)
			}
			output, status := runBinary(t, out)
			if status != trial.exit || status == 1 && !strings.HasPrefix(output, "tetra: bounds trap") {
				t.Fatalf("exit %d, output %q; want exit %d", status, output, trial.exit)
			}
		})
	}
}

func TestRepeatedLoopGuardPreservesEntryLatchAndContinue(t *testing.T) {
	const source = `module probe

func advance(stop: Int, step: Int, skip: Int) -> Int:
    var i: Int = 0
    var hits: Int = 0
    while i < stop:
        i = i + step
        if i == skip:
            continue
        hits = hits + 1
        if i < stop:
            i = i + 3
            hits = hits + 20
    return hits * 10 + i

pub func main() -> Int:
    if advance(0, 2, -1) != 0 || advance(3, 2, -1) != 215:
        return 11
    if advance(2, 2, -1) != 12 || advance(8, 2, 2) != 229:
        return 12
    return 0
`
	root := t.TempDir()
	entry, out := filepath.Join(root, "probe.t4"), filepath.Join(root, "probe")
	writeTestFiles(t, root, map[string]string{"probe.t4": source})
	options := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(entry, out, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, out); status != 0 {
		t.Fatalf("exit %d: %s", status, output)
	}
}
