package memory

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

type throwingOwnedErrorFamilyV14 struct {
	name string
	// source renders one program for the iteration count and failure mode.
	source func(iterations int, fail bool) string
}

// throwingOwnedErrorMultiFrameV14 is a multi-variant owned error enum: one
// owned []u8 case beside two scalar cases. make(1) throws the owned case and
// make(0) returns a fresh owner. The scalar cases are caught by exact arms.
// Direct scalar throws of this enum are the scalar V14 rows.
const throwingOwnedErrorMultiFrameV14 = `enum Fault:
    case code(Int)
    case bytes([]u8)
    case halt
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(8192)
    bytes[4096] = 7
    return bytes
func make(mode: Int) -> []u8 throws Fault uses alloc, mem:
    if mode == 1:
        throw Fault.bytes(fill())
    return fill()
func step0(mode: Int) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(mode))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 16384
    case Frame.empty:
        return 1
`

func throwingOwnedErrorMultiMainV14(iterations int, mode, call, arms string) string {
	return fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let mode: Int = %s
        let status: Int = catch %s(mode):
%s
        if status != 0:
            return 1
        index = index + 1
    return 0
`, iterations, mode, call, arms)
}

// throwingOwnedErrorModeV14 alternates the owned throw and the success path.
func throwingOwnedErrorModeV14(fail bool) string {
	if fail {
		return "1 - index % 2"
	}
	return "0"
}

const throwingOwnedErrorMultiArmsV14 = `        case Fault.bytes(bytes):
            bytes.len - 8192
        case Fault.code(code):
            code - 5
        case Fault.halt:
            9`

func throwingOwnedErrorMultiV14(iterations int, fail bool) string {
	return throwingOwnedErrorMultiFrameV14 + throwingOwnedErrorMultiMainV14(
		iterations, throwingOwnedErrorModeV14(fail), "step0",
		throwingOwnedErrorMultiArmsV14,
	)
}

func throwingOwnedErrorMultiDefaultV14(iterations int, fail bool) string {
	return throwingOwnedErrorMultiFrameV14 + throwingOwnedErrorMultiMainV14(
		iterations, throwingOwnedErrorModeV14(fail), "step0",
		`        case Fault.bytes(bytes):
            bytes.len - 8192
        case _:
            0`,
	)
}

// throwingOwnedErrorScalarArmFirstV14 puts the scalar arms before the owned
// arm, so the owned tag guard, not the arm order, selects the cleanup pair.
func throwingOwnedErrorScalarArmFirstV14(iterations int, fail bool) string {
	return throwingOwnedErrorMultiFrameV14 + throwingOwnedErrorMultiMainV14(
		iterations, throwingOwnedErrorModeV14(fail), "step0",
		`        case Fault.halt:
            9
        case Fault.code(code):
            code - 5
        case Fault.bytes(bytes):
            bytes.len - 8192`,
	)
}

func throwingOwnedErrorMultiRelayV14(iterations int, fail bool) string {
	return throwingOwnedErrorMultiFrameV14 +
		`func step1(mode: Int) -> Int throws Fault uses alloc, mem:
    let n: Int = try step0(mode)
    return n
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let n: Int = try step1(mode)
    return n + 0
` + throwingOwnedErrorMultiMainV14(
		iterations, throwingOwnedErrorModeV14(fail), "step",
		throwingOwnedErrorMultiArmsV14,
	)
}

func throwingOwnedErrorMultiStringV14(iterations int, fail bool) string {
	return `enum Fault:
    case code(Int)
    case text(String)
enum Frame:
    case empty
    case pair(String, String)
func make(mode: Int) -> String throws Fault uses alloc, mem:
    if mode == 1:
        throw Fault.text("abcdefghijklmnopqrstuvwxyz".copy())
    return "xyz".copy()
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair("q".copy(), try make(mode))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 4
    case Frame.empty:
        return 1
func relay(mode: Int) -> Int throws Fault uses alloc, mem:
    let n: Int = try step(mode)
    return n
` + throwingOwnedErrorMultiMainV14(
		iterations, throwingOwnedErrorModeV14(fail), "relay",
		`        case Fault.text(text):
            text.len - 26
        case Fault.code(code):
            code - 26`,
	)
}

func throwingOwnedErrorFamiliesV14() []throwingOwnedErrorFamilyV14 {
	return []throwingOwnedErrorFamilyV14{
		{name: "multi_variant_bytes", source: throwingOwnedErrorMultiV14},
		{name: "multi_variant_default_arm", source: throwingOwnedErrorMultiDefaultV14},
		{name: "multi_variant_scalar_arm_first", source: throwingOwnedErrorScalarArmFirstV14},
		{name: "multi_variant_three_level_relay", source: throwingOwnedErrorMultiRelayV14},
		{name: "multi_variant_string_relay", source: throwingOwnedErrorMultiStringV14},
	}
}

func TestThrowingOwnedErrorV14Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native owned error evidence requires linux-x64")
	}
	scratch := throwingOwnedErrorScratchV13(t)
	for _, family := range throwingOwnedErrorFamiliesV14() {
		for _, fail := range []bool{false, true} {
			for _, v2 := range []bool{false, true} {
				var firstPeak int64
				for _, iterations := range []int{1000, 2000} {
					name := fmt.Sprintf(
						"%s/fail-%t/v2-%t/%d", family.name, fail, v2, iterations,
					)
					t.Run(name, func(t *testing.T) {
						binary := throwingOwnedErrorBuildV14(
							t, scratch, family.name, family.source(iterations, fail), v2,
						)
						// The success and the owned throw paths both birth two
						// owners: the frame leaf and the result or error leaf.
						want := uint64(2 * iterations)
						peak := testkit.RequireGlobalOwnedNativePeakRSSV8(t, binary, want)
						t.Logf("births=releases=%d peak=%d KiB", want, peak)
						if iterations == 1000 {
							firstPeak = peak
							return
						}
						if growth := peak - firstPeak; firstPeak > 0 && growth > 512 {
							t.Fatalf("exact RSS grew: 1000=%d 2000=%d KiB", firstPeak, peak)
						}
					})
				}
			}
		}
	}
}

// throwingOwnedErrorTryTagSourceV14 relays a scalar multi-case error through
// a try. The relay must keep the error tag: discarding the success slots into
// the error scratch overwrote the tag with success slot 0 and selected E.a.
const throwingOwnedErrorTryTagSourceV14 = `enum E:
    case a(Int)
    case b(Int)
func make(mode: Int) -> Int throws E:
    if mode == 1:
        throw E.b(3)
    return 7
func step(mode: Int) -> Int throws E:
    let n: Int = try make(mode)
    return n + 1
func main() -> Int:
    let status: Int = catch step(1):
    case E.a(x):
        40 + x
    case E.b(y):
        20 + y
    return status
`

func TestThrowingOwnedErrorV14TryRelayKeepsTag(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native try relay evidence requires linux-x64")
	}
	scratch := throwingOwnedErrorScratchV13(t)
	for _, v2 := range []bool{false, true} {
		t.Run(fmt.Sprintf("v2-%t", v2), func(t *testing.T) {
			dir, err := os.MkdirTemp(scratch, "try-tag-")
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(dir, "main.tetra")
			binary := filepath.Join(dir, "program")
			source := []byte(throwingOwnedErrorTryTagSourceV14)
			if err := os.WriteFile(input, source, 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := compiler.BuildFileWithStatsOpt(
				input, binary, "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: v2,
				},
			); err != nil {
				t.Fatalf("build: %v", err)
			}
			err = testkit.RunNative(binary)
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 23 {
				t.Fatalf("run = %v, want the E.b arm exit 23", err)
			}
		})
	}
}

func throwingOwnedErrorBuildV14(
	t *testing.T, scratch, name, source string, v2 bool,
) string {
	t.Helper()
	dir, err := os.MkdirTemp(scratch, name+"-")
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(dir, "main.tetra")
	binary := filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := compiler.BuildFileWithStatsOpt(
		input, binary, "linux-x64", compiler.BuildOptions{
			Jobs: 1, MemoryRuntimeV2: v2, EmitMemoryReport: true,
		},
	)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if stats.MemoryRuntimeSelection == nil ||
		stats.MemoryRuntimeSelection.SelectedRoute != "v2" {
		t.Fatalf("selected another route: %+v", stats.MemoryRuntimeSelection)
	}
	return binary
}

// throwingOwnedErrorScalarThrowV14 adds a direct throw of a scalar case.
func throwingOwnedErrorScalarThrowV14(throw string) string {
	return strings.Replace(throwingOwnedErrorMultiFrameV14,
		"    return fill()\n",
		"    if mode == 2:\n        "+throw+"\n    return fill()\n", 1)
}

func throwingOwnedErrorRefusalsV14() []throwingOwnedErrorRefusalV13 {
	transport := "release-bearing errors require catch-path owner transport"
	isolated := "throwing owned error V12 catch requires an isolated scalar frame"
	frame := throwingOwnedErrorMultiFrameV14
	main := throwingOwnedErrorMultiMainV14(1, "2", "step0", throwingOwnedErrorMultiArmsV14)
	return []throwingOwnedErrorRefusalV13{
		{
			// Direct scalar throws are admitted (see the scalar V14 rows). A
			// scalar error value thrown through a local stays refused.
			name: "scalar_throw_via_local",
			source: throwingOwnedErrorScalarThrowV14(
				"let fault: Fault = Fault.code(5)\n        throw fault") + main,
			want: transport,
		},
		{
			name: "payload_free_throw_via_local",
			source: throwingOwnedErrorScalarThrowV14(
				"let fault: Fault = Fault.halt\n        throw fault") + main,
			want: transport,
		},
		{
			name:   "scalar_throw_impure_payload",
			source: throwingOwnedErrorScalarThrowV14("throw Fault.code(fill().len)") + main,
			want:   transport,
		},
		{
			name: "nonfresh_owned_payload",
			source: strings.NewReplacer(
				"func make(mode: Int) -> []u8", "func make(mode: Int, keep: []u8) -> []u8",
				"throw Fault.bytes(fill())", "throw Fault.bytes(keep)",
				"try make(mode))", "try make(mode, fill()))",
			).Replace(frame) + "func main() -> Int:\n    return 0\n",
			want: transport,
		},
		{
			name: "two_owned_cases",
			source: strings.Replace(frame, "    case code(Int)\n",
				"    case code(Int)\n    case text(String)\n", 1) + main,
			want: transport,
		},
		{
			name: "guarded_catch_arm",
			source: frame + throwingOwnedErrorMultiMainV14(1, "1", "step0",
				`        case Fault.bytes(bytes):
            bytes.len - 8192
        case Fault.code(code) if code > 0:
            code - 5
        case _:
            0`),
			want: isolated,
		},
		{
			name: "duplicate_owned_arm",
			source: frame + throwingOwnedErrorMultiMainV14(1, "1", "step0",
				`        case Fault.bytes(bytes):
            bytes.len - 8192
        case Fault.code(code):
            code - 5
        case Fault.bytes(again):
            again.len`),
			want: "",
		},
	}
}

func TestThrowingOwnedErrorV14Refusals(t *testing.T) {
	t.Parallel()
	scratch := throwingOwnedErrorScratchV13(t)
	for _, row := range throwingOwnedErrorRefusalsV14() {
		t.Run(row.name, func(t *testing.T) {
			dir, err := os.MkdirTemp(scratch, "refusal-")
			if err != nil {
				t.Fatal(err)
			}
			input := filepath.Join(dir, "main.tetra")
			if err := os.WriteFile(input, []byte(row.source), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err = compiler.BuildFileWithStatsOpt(
				input, filepath.Join(dir, "program"), "linux-x64", compiler.BuildOptions{
					Jobs: 1, MemoryRuntimeV2: true, EmitMemoryReport: true,
				},
			)
			if err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("build = %v, want refusal %q", err, row.want)
			}
		})
	}
}
