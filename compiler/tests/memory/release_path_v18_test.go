package memory_test

import (
	"fmt"
	"runtime"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

const releasePathPreludeV18 = `struct Box:
    data: []u8
enum Tri:
    case bytes([]u8)
    case text(String)
    case boxed(Box)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(4096)
    bytes[0] = 7
    bytes[4095] = 11
    return bytes
func fill2() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(2048)
    bytes[0] = 9
    return bytes
func make(k: Int) -> Tri uses alloc, mem:
    if k == 0:
        return Tri.bytes(fill())
    if k == 1:
        return Tri.text("abc".copy())
    return Tri.boxed(Box(data: fill2()))
`

// releasePathRowsV18 match over a call result and return from inside the
// match. The hidden scrutinee local owns the result; before V18 nothing
// released it on a return edge, so the default lane leaked one value per
// return. Each row's births count every make() per call of step.
var releasePathRowsV18 = []struct {
	name, step string
	births     uint64
}{
	{"return_in_loop_nested_match", `func step(i: Int) -> Int uses alloc, mem:
    var k: Int = 0
    while k < 3:
        let t: Tri = make(k)
        match t:
        case Tri.boxed(x):
            match make(1):
            case Tri.text(s):
                return s.len + x.data[0] - 12
            case Tri.bytes(b):
                return 1
            case Tri.boxed(y):
                return 1
        case Tri.text(s):
            k = k + s.len - 2
        case Tri.bytes(b):
            k = k + b[0] - 6
    return 1
`, 4},
	{"return_in_every_arm", `func step(i: Int) -> Int uses alloc, mem:
    match make(1):
    case Tri.text(s):
        return s.len - 3
    case Tri.bytes(b):
        return 1
    case Tri.boxed(y):
        return 1
`, 1},
	{"conditional_return_then_fall_through", `func step(i: Int) -> Int uses alloc, mem:
    match make(1):
    case Tri.text(s):
        if s.len == 3:
            return 0
    case Tri.bytes(b):
        return 1
    case Tri.boxed(y):
        return 1
    return 1
`, 1},
}

func releasePathSourceV18(step string, iterations int) string {
	return releasePathPreludeV18 + step + fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var i: Int = 0
    var bad: Int = 0
    while i < %d:
        bad = bad + step(i)
        i = i + 1
    return bad
`, iterations)
}

// Explicit v2 releases every birth exactly once, the default lane selects v2
// with exit 0, and forced legacy still builds and exits 0.
func TestReleasePathV18MatchOverCallReleasesExactly(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native release evidence requires linux-x64")
	}
	for _, row := range releasePathRowsV18 {
		t.Run(row.name, func(t *testing.T) {
			source := releasePathSourceV18(row.step, 1000)
			binary, err := buildBlockLocalSource(t, row.name, source)
			if err != nil {
				t.Fatalf("explicit v2 build: %v", err)
			}
			testkit.RequireGlobalOwnedNativeReleaseV7(t, binary, 0, 1000*row.births)
			auto, stats := buildGuardedSumPolicyV14(t, "auto", source, compiler.MemoryRuntimeAuto)
			if stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
				t.Fatalf("default selection = %#v", stats.MemoryRuntimeSelection)
			}
			if got := guardedSumExitV14(t, auto); got != 0 {
				t.Fatalf("auto exit = %d, want 0", got)
			}
			legacy, _ := buildGuardedSumPolicyV14(t, "legacy", source,
				compiler.MemoryRuntimeLegacy)
			if got := guardedSumExitV14(t, legacy); got != 0 {
				t.Fatalf("legacy exit = %d, want 0", got)
			}
		})
	}
}

// Twenty times the iterations stays under a 4 MiB resident cap, where the
// previous default lane grew from about 6 MiB to 125 MiB on the same program.
// The isolated fork+exec probe is the flat-at-20000 evidence. The exact smaps
// peak comparison stops the child at every syscall under a hard 30 second
// budget, which 5000 iterations exceeds under parallel compiler load (the
// child is killed and the trace reads "no such process"), so it compares two
// low counts that finish within the budget. A per-iteration leak still adds
// megabytes across the 1000 -> 2000 gap, far past the 512 KiB tolerance.
func TestReleasePathV18MatchOverCallKeepsRSSFlat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native RSS evidence requires linux-x64")
	}
	row := releasePathRowsV18[0]
	var peaks [2]int64
	t.Run("iterations", func(t *testing.T) {
		for index, iterations := range []int{1000, 2000, 5000, 20000} {
			name := fmt.Sprintf("%s-%d", row.name, iterations)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				binary, err := buildBlockLocalSource(t, name,
					releasePathSourceV18(row.step, iterations))
				if err != nil {
					t.Fatalf("explicit v2 build: %v", err)
				}
				runIsolatedNativeRSSV1(t, name, binary, 1600000, 4096)
				if index < len(peaks) {
					want := uint64(iterations) * row.births
					peaks[index] = testkit.RequireGlobalOwnedNativePeakRSSV8(t, binary, want)
				}
			})
		}
	})
	if peaks[0] > 0 && peaks[1]-peaks[0] > 512 {
		t.Fatalf("peak RSS grew %d KiB from 1000 to 2000 iterations", peaks[1]-peaks[0])
	}
}
