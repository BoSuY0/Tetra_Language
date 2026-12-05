package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func throwingSliceClosureFrameV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    var data: []u8 = core.make_u8(65536)
    data[0] = 7
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb() - 7
func step(fail: Bool) -> Int uses alloc, mem:
    return catch work(fail):
    case Failure.failed:
        0
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        if step(%t) != 0:
            return 1
        index = index + 1
    return 0
`, iterations, fail)
}

func throwingStringClosureFrameV12(iterations int, fail bool) string {
	payload := strings.Repeat("x", 65536)
	return fmt.Sprintf(`enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let text: String = "%s".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb() - 65536
func step(fail: Bool) -> Int uses alloc, mem:
    return catch work(fail):
    case Failure.failed:
        0
func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        if step(%t) != 0:
            return 1
        index = index + 1
    return 0
`, payload, iterations, fail)
}

func TestThrowingClosureFrameNativeV12(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native throwing closure frame evidence requires linux-x64")
	}
	families := []struct {
		name   string
		source func(int, bool) string
	}{
		{name: "owned-slice-scope-exit", source: throwingSliceClosureFrameV12},
		{name: "owned-String-scope-exit", source: throwingStringClosureFrameV12},
	}
	scratch := throwingMemoryScratchV12(t)
	for _, family := range families {
		for _, fail := range []bool{false, true} {
			for _, explicit := range []bool{false, true} {
				var firstPeak int64
				for _, iterations := range []int{1000, 2000} {
					name := fmt.Sprintf(
						"%s/fail-%t/explicit-v2-%t/%d",
						family.name,
						fail,
						explicit,
						iterations,
					)
					t.Run(name, func(t *testing.T) {
						dir, err := os.MkdirTemp(scratch, "throwing-closure-frame-")
						if err != nil {
							t.Fatal(err)
						}
						input := filepath.Join(dir, "main.tetra")
						binary := filepath.Join(dir, "program")
						if err := os.WriteFile(
							input,
							[]byte(family.source(iterations, fail)),
							0o644,
						); err != nil {
							t.Fatal(err)
						}
						stats, err := compiler.BuildFileWithStatsOpt(
							input,
							binary,
							"linux-x64",
							compiler.BuildOptions{
								Jobs: 1, MemoryRuntimeV2: explicit, EmitMemoryReport: true,
							},
						)
						if err != nil {
							t.Fatalf("build: %v", err)
						}
						if stats.MemoryRuntimeSelection == nil ||
							stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
							t.Fatalf(
								"selected another route: %+v",
								stats.MemoryRuntimeSelection,
							)
						}
						peak := testkit.RequireGlobalOwnedNativePeakRSSV8(
							t,
							binary,
							uint64(iterations),
						)
						if iterations == 1000 {
							firstPeak = peak
						} else if peak-firstPeak > 512 {
							t.Fatalf(
								"exact RSS grew: 1000=%d 2000=%d KiB",
								firstPeak,
								peak,
							)
						}
					})
				}
			}
		}
	}
}
