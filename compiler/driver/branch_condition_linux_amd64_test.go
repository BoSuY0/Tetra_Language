package driver

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestNativeBranchConditionsEvaluateOnlyNeededOperands(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"branch.tetra": `module branch

var history: Int = 0

func record(digit: Int, value: Bool) -> Bool:
    history = history * 10 + digit
    return value

pub func main() -> Int:
    var rounds: Int = 0
    if record(1, false) && record(9, true):
        return 11
    if record(2, true) || record(9, true):
        if record(3, false) || record(4, true) && record(5, true):
            rounds = rounds + 1
        else:
            return 12
    else:
        return 13
    while rounds == 1 && record(6, true):
        rounds = rounds + 1
    if history != 123456 || rounds != 2:
        return 14
    return 0
`})
	entry := filepath.Join(root, "branch.tetra")
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			path := filepath.Join(root, string(level))
			opt := BuildOptions{Optimization: level, MemoryRuntimePolicy: MemoryRuntimeV2}
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("short-circuit order changed: exit %d, output %q", status, output)
			}
		})
	}
}

func TestNativeRotatedCollectionLoopKeepsContinueAndExitSemantics(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"iteration.tetra": `module iteration

func collect(data: []u8, stop: Bool) -> Int
uses mem:
    var n = 0
    for byte in data:
        if byte == 3:
            continue
        if byte == 5 && stop:
            break
        n = n * 10 + byte as i32
    return n

pub func main() -> Int
uses mem, alloc:
    var many = core.make_u8(7)
    many[0] = 3
    many[1] = 1
    many[2] = 3
    many[3] = 2
    many[4] = 5
    many[5] = 8
    many[6] = 3
    let one = core.slice_prefix_u8(many, 1)
    let empty = core.slice_prefix_u8(many, 0)
    if collect(empty, true) != 0 || collect(one, false) != 0:
        return 1
    if collect(many, true) != 12 || collect(many, false) != 1258:
        return 2
    return 0
`})
	entry := filepath.Join(root, "iteration.tetra")
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			path := filepath.Join(root, string(level))
			opt := BuildOptions{Optimization: level, MemoryRuntimePolicy: MemoryRuntimeV2}
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("collection iteration changed: exit %d, output %q", status, output)
			}
		})
	}
}
