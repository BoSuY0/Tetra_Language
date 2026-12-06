package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func throwingClosureMultiFieldVariantV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
    marker: Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(65536)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback, marker: 1)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
%s`, throwingClosureVariantLoopV12(iterations, fail))
}

func throwingClosureOwnerInputVariantV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(data: consume []u8, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(65536)
    let holder: Holder = try make(data, fail)
    return holder.cb()
%s`, throwingClosureVariantLoopV12(iterations, fail))
}

func throwingClosureSecondObservationVariantV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(65536)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    let first: Int = holder.cb()
    let second: Int = holder.cb()
    return first + second
%s`, throwingClosureVariantLoopV12(iterations, fail))
}

func throwingClosureGenericVariantV12(iterations int, fail bool) string {
	return fmt.Sprintf(`enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make<T>(tag: T, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(65536)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(0, fail)
    return holder.cb()
%s`, throwingClosureVariantLoopV12(iterations, fail))
}

func throwingClosureVariantLoopV12(iterations int, fail bool) string {
	return fmt.Sprintf(`func step(fail: Bool) -> Int uses alloc, mem:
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

func TestThrowingClosureFrameVariantsNativeV12(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native throwing closure variant evidence requires linux-x64")
	}
	// Every row is a parallel soak leaf; see parallel_slots_v13_test.go.
	t.Parallel()
	families := []struct {
		name   string
		source func(int, bool) string
	}{
		{name: "multi-field", source: throwingClosureMultiFieldVariantV12},
		{name: "owner-input", source: throwingClosureOwnerInputVariantV12},
		{name: "second-observation", source: throwingClosureSecondObservationVariantV12},
		{name: "generic-instance", source: throwingClosureGenericVariantV12},
	}
	scratch := throwingMemoryScratchV12(t)
	for _, family := range families {
		for _, fail := range []bool{false, true} {
			for _, explicit := range []bool{false, true} {
				// The 1000 and 2000 rows run in either order. The second one
				// to finish compares the two peaks.
				var peakMu sync.Mutex
				peaks := map[int]int64{}
				for _, iterations := range []int{1000, 2000} {
					name := fmt.Sprintf(
						"%s/fail-%t/explicit-v2-%t/%d",
						family.name,
						fail,
						explicit,
						iterations,
					)
					t.Run(name, func(t *testing.T) {
						parallelSoakV13(t)
						dir, err := os.MkdirTemp(scratch, "throwing-closure-variant-")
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
						var peak int64
						nativeSoakV13(t, func() {
							peak = testkit.RequireGlobalOwnedNativePeakRSSV8(
								t,
								binary,
								uint64(iterations),
							)
						})
						peakMu.Lock()
						defer peakMu.Unlock()
						peaks[iterations] = peak
						if len(peaks) == 2 && peaks[2000]-peaks[1000] > 512 {
							t.Fatalf(
								"exact RSS grew: 1000=%d 2000=%d KiB",
								peaks[1000],
								peaks[2000],
							)
						}
					})
				}
			}
		}
	}
}
