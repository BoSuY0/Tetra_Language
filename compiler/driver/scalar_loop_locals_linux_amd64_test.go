package driver

import (
	"fmt"
	"math/bits"
	"path/filepath"
	"testing"

	"tetra_language/compiler/opt/optlevel"
)

func TestNativeLoopLocalsKeepTheCurrentIterationValue(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"loop.tetra": `module loop

func sum(start: Int, count: Int) -> Int:
    var total: Int = 0
    for i in 0..<count:
        let value = (start + i) * 5
        if i & 1 == 0:
            total = total + value * 2
        else:
            total = total - value
    return total

pub func main() -> Int:
    if sum(3, 7) != 150:
        return 1
    if sum(3, 0) != 0:
        return 2
    return 0
`})
	entry := filepath.Join(root, "loop.tetra")
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			path := filepath.Join(root, string(level))
			opt := BuildOptions{Optimization: level}
			if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			if output, status := runBinary(t, path); status != 0 || output != "" {
				t.Fatalf("loop exited %d: %q", status, output)
			}
		})
	}
}

func TestNativeLoadWideningPreservesSignedByteCasts(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"bytes.tetra": `module bytes

func sum(data: []u8, signed: Bool) -> Int uses mem:
    var total: Int = 0
    for x in data:
        if signed:
            total = total + (x as i8) as i32
        else:
            total = total + (x as u32) as i32
    return total

pub func main() -> Int uses alloc, mem:
    var data: []u8 = core.make_u8(3)
    data[0] = 255u8
    data[1] = 128u8
    data[2] = 1u8
    if sum(data, false) != 384:
        return 1
    if sum(data, true) != -128:
        return 2
    return 0
`})
	entry, path := filepath.Join(root, "bytes.tetra"), filepath.Join(root, "bytes")
	opt := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 0 || output != "" {
		t.Fatalf("byte casts exited %d: %q", status, output)
	}
}

func TestNativeSignedConstantDivisionTruncatesNegativeInputs(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"divide.tetra": `module divide

var narrow: Int = -2147483647

pub func main() -> Int:
    if narrow / 2 != -1073741823:
        return 1
    let wide: i64 = narrow as i64 - 9223372034707292160i64
    if wide / 8i64 != -1152921504606846975i64:
        return 2
    return 0
`})
	entry := filepath.Join(root, "divide.tetra")
	path := filepath.Join(root, "divide")
	opt := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 0 || output != "" {
		t.Fatalf("signed division exited %d: %q", status, output)
	}
}

func TestNativeArithmeticChainPreservesOldLocalValues(t *testing.T) {
	const seed uint64 = 0x83a3122e77c49b1d
	state, sum := seed, uint64(0)
	for i := range 79 {
		old := state
		state = bits.RotateLeft64(state, 7) ^ (seed + uint64(i))
		sum = (sum + old) ^ bits.RotateLeft64(sum, 3)
	}
	source := fmt.Sprintf(`module chain

func update(seed: u64, count: Int) -> u64:
    var state = seed
    var sum = 0u64
    for i in 0..<count:
        let key = seed + i as u64
        let old = state
        state = core.rotl(state, 7) ^ key
        sum = (sum + old) ^ core.rotl(sum, 3)
    return state ^ sum

pub func main() -> Int:
    if update(0x%xu64, 79) != 0x%xu64:
        return 1
    return 0
`, seed, state^sum)
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"chain.tetra": source})
	path := filepath.Join(root, "chain")
	opt := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(
		filepath.Join(root, "chain.tetra"), path, "linux-x64", opt,
	); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 0 || output != "" {
		t.Fatalf("arithmetic chain exited %d: %q", status, output)
	}
}

func TestNativeColdLoopExitStillReturnsOnTheOriginalCondition(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"exit.tetra": `module exit

func sum(count: Int, limit: Int) -> (Int, Bool):
    var total: Int = 0
    for i in 0..<count:
        if i > limit:
            return (37, false)
        total = total + i
    return (total, true)

pub func main() -> Int:
    let complete = sum(30, 30)
    if complete.0 != 435 || !complete.1:
        return 1
    let partial = sum(30, 4)
    if partial.0 != 37 || partial.1:
        return 2
    return 0
`})
	entry, path := filepath.Join(root, "exit.tetra"), filepath.Join(root, "exit")
	opt := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 0 || output != "" {
		t.Fatalf("loop exit behavior changed: exit %d, output %q", status, output)
	}
}

func TestNativeRecursiveCallsPreserveLoopValues(t *testing.T) {
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"recursive.tetra": `module recursive

func fold(data: []i32, first: Int, end: Int) -> Int uses mem:
    let head = data[first]
    var sum: Int = 0
    for i in first + 1..<end:
        sum = sum + (data[i] & head)
    if first + 1 == end:
        return head
    let suffix = fold(data, first + 1, end)
    return head + suffix + sum

pub func main() -> Int uses alloc, mem:
    var data = core.make_i32(4)
    for i in 0..<data.len:
        data[i] = i + 1
    if fold(data, 0, data.len) != 13:
        return 1
    return 0
`})
	entry, path := filepath.Join(root, "recursive.tetra"), filepath.Join(root, "recursive")
	opt := BuildOptions{Optimization: optlevel.O3, MemoryRuntimePolicy: MemoryRuntimeV2}
	if _, err := BuildFileWithStatsOpt(entry, path, "linux-x64", opt); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, path); status != 0 || output != "" {
		t.Fatalf("recursive call changed live loop values: exit %d, output %q", status, output)
	}
}

func TestForwardedTailRecursionKeepsInOutValues(t *testing.T) {
	const source = `module probe

func count(data: inout []i32, n: Int, a: Int, b: Int) -> void uses mem:
    if n > 0:
        data[0] = data[0] + a
        count(data, n - 1, b, a)

pub func main() -> Int uses alloc, mem:
    var data = core.make_i32(1)
    data[0] = 1
    count(data, 1000001, 2, 5)
    if data[0] != 3500003:
        return 1
    return 0
`
	root := t.TempDir()
	entry := filepath.Join(root, "probe.t4")
	binary := filepath.Join(root, "probe")
	writeTestFiles(t, root, map[string]string{"probe.t4": source})
	if _, err := BuildFileWithStatsOpt(
		entry, binary, "linux-x64", BuildOptions{Optimization: optlevel.O3},
	); err != nil {
		t.Fatal(err)
	}
	if output, status := runBinary(t, binary); status != 0 {
		t.Fatalf("tail recursion returned %d: %s", status, output)
	}
}
