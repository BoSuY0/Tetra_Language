package driver

import (
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestCollectionContinueKeepsBoundsAndRechecksChangedState(t *testing.T) {
	const helper = `
func scan(data: []u8) -> Int uses mem:
    var mode: Int = 1
    var total: Int = 0
    for byte in data:
        let item: Int = byte as i32 - 2
        if mode == 1:
            if item > 0:
                if item > 100:
                    return -9
                total = total + item
                continue
            mode = 0
        if item < 0:
            mode = 1
        else:
            total = total + 100
    return total
`
	const mainSource = `
pub func main() -> Int uses alloc, mem:
    var bytes: []u8 = core.make_u8(6)
    if scan(core.slice_prefix_u8(bytes, 0)) != 0:
        return 1
    bytes[0] = 10
    bytes[1] = 11
    bytes[2] = 2
    bytes[3] = 1
    bytes[4] = 4
    bytes[5] = 5
    if scan(bytes) != 122 || scan_changed(bytes) != 310:
        return 2
    bytes[1] = 130
    if scan(core.slice_prefix_u8(bytes, 2)) != -9:
        return 3
    return 0
`
	changed := strings.Replace(helper, "func scan(", "func scan_changed(", 1)
	changed = strings.Replace(changed, "                continue", `                mode = 0
                continue`, 1)
	root := t.TempDir()
	entry := filepath.Join(root, "probe.t4")
	path := filepath.Join(root, "probe")
	source := "module probe\n" + helper + changed + mainSource
	writeTestFiles(t, root, map[string]string{"probe.t4": source})
	opt := BuildOptions{Optimization: optlevel.O3, EmitBoundsReport: true}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 0 {
		t.Fatalf("collection scan returned %d: %s", status, output)
	}
	loads := make(map[string]int)
	for _, fn := range readNativeBoundsReport(t, path).Functions {
		for _, site := range fn.Sites {
			if site.Removed && strings.HasPrefix(site.ProofID, "proof:for-collection:") {
				loads[fn.Function]++
			}
		}
	}
	if loads["probe.scan"] != 2 || loads["probe.scan_changed"] != 1 {
		t.Fatalf("expected an extra guarded fetch only for the unchanged state: %v", loads)
	}
}

func TestBoundedCollectionRecurrenceKeepsOverflowAndExitChecks(t *testing.T) {
	const source = `module probe

func scan(data: []u8, seed: Int) -> Int uses mem:
    var mode: Int = 1
    var value: Int = seed
    for byte in data:
        let item: u32 = byte as u32
        if mode == 1:
            if item <= 9u32:
                if value > 99999:
                    return -9
                value = value * 10 + item as i32
                continue
            mode = 0
    return value

pub func main() -> Int uses alloc, mem:
    var bytes: []u8 = core.make_u8(7)
    bytes[0] = 1
    bytes[1] = 2
    bytes[2] = 3
    bytes[3] = 4
    bytes[4] = 5
    bytes[5] = 6
    bytes[6] = 7
    if scan(core.slice_prefix_u8(bytes, 0), 0) != 0:
        return 1
    if scan(core.slice_prefix_u8(bytes, 3), 0) != 123:
        return 2
    if scan(core.slice_prefix_u8(bytes, 6), 0) != 123456 || scan(bytes, 0) != -9:
        return 3
    if scan(core.slice_prefix_u8(bytes, 2), -1) != -88:
        return 4
    bytes[2] = 10
    if scan(bytes, 0) != 12:
        return 5
    for i in 0..<7:
        bytes[i] = 9
    if scan(core.slice_prefix_u8(bytes, 5), 9) != 999999:
        return 6
    if scan(core.slice_prefix_u8(bytes, 6), 9) != -9:
        return 7
    return 0
`
	root := t.TempDir()
	entry := filepath.Join(root, "probe.t4")
	binary := filepath.Join(root, "probe")
	writeTestFiles(t, root, map[string]string{"probe.t4": source})
	opt := BuildOptions{Optimization: optlevel.O3, EmitBoundsReport: true}
	if _, err := BuildFileWithStatsOpt(entry, binary, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, binary); status != 0 {
		t.Fatalf("collection recurrence returned %d: %s", status, output)
	}
	for _, fn := range readNativeBoundsReport(t, binary).Functions {
		if fn.Function == "probe.scan" && fn.Removed > 2 && fn.Left == 0 {
			return
		}
	}
	t.Fatal("the bounded prefix did not keep the collection range proof for its extra reads")
}

func TestLiteralLoopStatePreservesUnknownEntryAndExits(t *testing.T) {
	const source = `module probe

func walk(data: []u8, initial: Int) -> (Int, Int) uses mem:
    var mode: Int = initial
    var count: Int = 0
    for byte in data:
        if mode == 2 && byte == 255:
            break
        if mode == 0:
            count = count + 1
            mode = 1
            continue
        if mode == 1:
            count = count + 2
            mode = 2
        else if mode == 2:
            count = count + 4
            if byte != 0:
                mode = 0
        else:
            count = count + 8
            mode = 0
    return (count, mode)

pub func main() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(5)
    data[0] = 1
    data[1] = 2
    data[2] = 255
    data[3] = 3
    data[4] = 4
    let empty = walk(core.slice_prefix_u8(data, 0), 9)
    if empty.0 != 0 || empty.1 != 9:
        return 1
    let stopped = walk(data, 0)
    if stopped.0 != 3 || stopped.1 != 2:
        return 2
    let complete = walk(data, 9)
    if complete.0 != 16 || complete.1 != 1:
        return 3
    let short = walk(core.slice_prefix_u8(data, 2), 1)
    if short.0 != 6 || short.1 != 0:
        return 4
    return 0
`
	root := t.TempDir()
	entry := filepath.Join(root, "probe.t4")
	binary := filepath.Join(root, "probe")
	writeTestFiles(t, root, map[string]string{"probe.t4": source})
	opt := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(entry, binary, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, binary); status != 0 {
		t.Fatalf("literal loop state returned %d: %s", status, output)
	}
}
