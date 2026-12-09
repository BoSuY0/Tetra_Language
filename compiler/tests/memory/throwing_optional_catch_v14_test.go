package memory_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// throwingOptionalCatchMainV14 drives one optional catch frame per round.
// Any frame result other than zero fails the image.
const throwingOptionalCatchMainV14 = `func main() -> Int uses alloc, mem:
    var i: Int = 0
    while i < ITER:
        let result: Int = step(i)
        if result != 0:
            return 1
        i = i + 1
    return 0
`

// throwingOptionalCatchSourceV14 is the throwing_03 frame: an owned optional
// result whose payload-free error maps to `none` through one catch arm. The
// flag expression decides which rounds throw.
const throwingOptionalCatchSourceV14 = `enum Failure:
    case stopped
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    bytes[0] = 7
    bytes[65535] = 11
    return bytes
func make_optional(flag: Bool) -> []u8? throws Failure uses alloc, mem:
    if flag:
        throw Failure.stopped
    return fill()
func step(i: Int) -> Int uses alloc, mem:
    let value: []u8? = catch make_optional(FLAG):
    case Failure.stopped:
        none
    if let a = value:
        if FLAG:
            return 1
        return a.len - 65536
    if FLAG:
        return 0
    return 2
`

// throwingOptionalCatchBorrowedReadV14 reads the payload's bytes through the
// `some` arm's borrow after the catch, so the stored slots must be the call's.
const throwingOptionalCatchBorrowedReadV14 = `enum Failure:
    case stopped
    case busy
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(65536)
    bytes[0] = 7
    bytes[65535] = 11
    return bytes
func make_optional(flag: Bool) -> []u8? throws Failure uses alloc, mem:
    if flag:
        throw Failure.busy
    return fill()
func step(i: Int) -> Int uses alloc, mem:
    let value: []u8? = catch make_optional(FLAG):
    case Failure.stopped:
        none
    case Failure.busy:
        none
    if let a = value:
        if a[0] != 7:
            return 3
        if a[65535] != 11:
            return 4
        return a.len - 65536
    if FLAG:
        return 0
    return 2
`

// throwingOptionalCatchOwnerV14 is the catch_none_optional_owner row that
// TestThrowingMemoryFormsRetainedRefusalsV12 used to keep refused.
const throwingOptionalCatchOwnerV14 = `enum Fault:
    case failed
func make(fail: Bool) -> []u8? throws Fault uses alloc, mem:
    if fail:
        throw Fault.failed
    return core.make_u8(64)
func step(i: Int) -> Int uses alloc, mem:
    let value: []u8? = catch make(FLAG):
    case Fault.failed:
        none
    if let bytes = value:
        return bytes.len - 64
    return 0
`

func throwingOptionalCatchProgramV14(frame string, iterations int, flag string) string {
	return strings.NewReplacer("ITER", fmt.Sprint(iterations), "FLAG", flag).Replace(
		frame + throwingOptionalCatchMainV14,
	)
}

// The optional none catch runs on v2, chosen by auto or required. Every
// round that does not throw births one owner, which the frame releases; a
// throwing round births nothing beyond the frame. Every row is a parallel
// soak leaf; see parallel_slots_v13_test.go.
func TestThrowingOptionalCatchNativeV14(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native optional catch evidence requires linux-x64")
	}
	t.Parallel()
	modes := []struct {
		name   string
		flag   string
		births func(int) uint64
	}{
		{name: "never", flag: "false", births: func(n int) uint64 { return uint64(n) }},
		{name: "alternate", flag: "i % 2 == 0", births: func(n int) uint64 {
			return uint64(n / 2)
		}},
		{name: "always", flag: "true", births: func(int) uint64 { return 0 }},
	}
	scratch := throwingMemoryScratchV12(t)
	for _, frame := range []struct{ name, source string }{
		{name: "throwing_03", source: throwingOptionalCatchSourceV14},
		{name: "borrowed_read", source: throwingOptionalCatchBorrowedReadV14},
		{name: "catch_none_optional_owner", source: throwingOptionalCatchOwnerV14},
	} {
		for _, mode := range modes {
			for _, required := range []bool{false, true} {
				lane := "auto"
				if required {
					lane = "v2"
				}
				// The second of the 1000 and 2000 rows to finish compares the peaks.
				var peakMu sync.Mutex
				peaks := map[int]int64{}
				for _, iterations := range []int{1000, 2000} {
					name := fmt.Sprintf("%s/%s/%s/%d", frame.name, mode.name, lane, iterations)
					t.Run(name, func(t *testing.T) {
						parallelSoakV13(t)
						dir, err := os.MkdirTemp(scratch, "optional-catch-")
						if err != nil {
							t.Fatal(err)
						}
						t.Cleanup(func() { os.RemoveAll(dir) })
						input := filepath.Join(dir, "main.tetra")
						binary := filepath.Join(dir, "program")
						source := throwingOptionalCatchProgramV14(frame.source, iterations, mode.flag)
						if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
							t.Fatal(err)
						}
						stats, err := compiler.BuildFileWithStatsOpt(
							input, binary, "linux-x64", compiler.BuildOptions{
								Jobs: 1, MemoryRuntimeV2: required, EmitMemoryReport: true,
							},
						)
						if err != nil {
							t.Fatalf("build: %v", err)
						}
						if stats.MemoryRuntimeSelection == nil ||
							stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
							t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
						}
						var peak int64
						nativeSoakV13(t, func() {
							peak = testkit.RequireGlobalOwnedNativePeakRSSV8(
								t, binary, mode.births(iterations),
							)
						})
						peakMu.Lock()
						defer peakMu.Unlock()
						peaks[iterations] = peak
						if len(peaks) == 2 && peaks[2000]-peaks[1000] > 512 {
							t.Fatalf(
								"exact RSS grew: 1000=%d 2000=%d KiB", peaks[1000], peaks[2000],
							)
						}
					})
				}
			}
		}
	}
}

// Forced legacy keeps the selected-V2 refusal: only the V14 proof carries
// the owner token through the `none` arm.
func TestThrowingOptionalCatchLegacyRefusalV14(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native optional catch evidence requires linux-x64")
	}
	scratch := throwingMemoryScratchV12(t)
	for _, frame := range []struct{ name, source string }{
		{name: "throwing_03", source: throwingOptionalCatchSourceV14},
		{name: "catch_none_optional_owner", source: throwingOptionalCatchOwnerV14},
	} {
		t.Run(frame.name, func(t *testing.T) {
			dir, err := os.MkdirTemp(scratch, "optional-catch-legacy-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.RemoveAll(dir) })
			input := filepath.Join(dir, "main.tetra")
			source := throwingOptionalCatchProgramV14(frame.source, 1000, "i % 2 == 0")
			if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err = compiler.BuildFileWithStatsOpt(
				input, filepath.Join(dir, "program"), "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
					EmitMemoryReport: true,
				},
			)
			want := "throwing optional catch V12: owner transport requires selected V2 proof"
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("build = %v, want refusal containing %q", err, want)
			}
		})
	}
}
