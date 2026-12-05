package memory

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

type throwingOwnedErrorFamilyV13 struct {
	name string
	// source renders one program for the iteration count and failure mode.
	source func(iterations int, fail bool) string
	// births per iteration on the success and throw paths.
	successBirths, throwBirths int
}

func throwingOwnedErrorMainV13(iterations int, fail bool, call, arms string) string {
	return fmt.Sprintf(`func main() -> Int uses alloc, mem:
    var index: Int = 0
    while index < %d:
        let status: Int = catch %s(%t):
%s
        if status != 0:
            return 1
        index = index + 1
    return 0
`, iterations, call, fail, arms)
}

func throwingOwnedErrorStringV13(iterations int, fail bool) string {
	return `enum Fault:
    case text(String)
enum Frame:
    case empty
    case pair(String, String)
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.text("abcdefghijklmnopqrstuvwxyz".copy())
    return "xyz".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair("q".copy(), try make(fail))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 4
    case Frame.empty:
        return 1
` + throwingOwnedErrorMainV13(iterations, fail, "step", `        case Fault.text(text):
            text.len - 26`)
}

// throwingOwnedErrorBytesFrameV13 is the admitted []u8 frame that relays use.
const throwingOwnedErrorBytesFrameV13 = `enum Fault:
    case bytes([]u8)
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    var bytes: []u8 = core.make_u8(8192)
    bytes[4096] = 7
    return bytes
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.bytes(fill())
    return fill()
func step0(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    match frame:
    case Frame.pair(first, second):
        return first.len + second.len - 16384
    case Frame.empty:
        return 1
`

const throwingOwnedErrorBytesArmV13 = `        case Fault.bytes(bytes):
            bytes.len - 8192`

func throwingOwnedErrorStringRelayV13(iterations int, fail bool) string {
	source := strings.Replace(
		throwingOwnedErrorStringV13(iterations, fail),
		"func main()", `func relay(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step(fail)
    return n
func main()`, 1,
	)
	return strings.Replace(source, "catch step(", "catch relay(", 1)
}

func throwingOwnedErrorThreeLevelV13(iterations int, fail bool) string {
	return throwingOwnedErrorBytesFrameV13 +
		`func step1(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step0(fail)
    return n
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step1(fail)
    return n + 0
` + throwingOwnedErrorMainV13(iterations, fail, "step", throwingOwnedErrorBytesArmV13)
}

func throwingOwnedErrorFamiliesV13() []throwingOwnedErrorFamilyV13 {
	return []throwingOwnedErrorFamilyV13{
		{
			name: "string_payload", source: throwingOwnedErrorStringV13,
			successBirths: 2, throwBirths: 2,
		},
		{
			name: "string_two_level_relay", source: throwingOwnedErrorStringRelayV13,
			successBirths: 2, throwBirths: 2,
		},
		{
			name: "bytes_three_level_relay", source: throwingOwnedErrorThreeLevelV13,
			successBirths: 2, throwBirths: 2,
		},
	}
}

func throwingOwnedErrorScratchV13(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	dir := filepath.Join(root, ".cache", "throwing-owned-error-v13")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	scratch, err := os.MkdirTemp(dir, "run-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(scratch) })
	return scratch
}

func TestThrowingOwnedErrorV13Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native owned error evidence requires linux-x64")
	}
	scratch := throwingOwnedErrorScratchV13(t)
	for _, family := range throwingOwnedErrorFamiliesV13() {
		for _, fail := range []bool{false, true} {
			births := family.successBirths
			if fail {
				births = family.throwBirths
			}
			for _, v2 := range []bool{false, true} {
				var firstPeak int64
				for _, iterations := range []int{1000, 2000} {
					name := fmt.Sprintf(
						"%s/fail-%t/v2-%t/%d", family.name, fail, v2, iterations,
					)
					t.Run(name, func(t *testing.T) {
						dir, err := os.MkdirTemp(scratch, family.name+"-")
						if err != nil {
							t.Fatal(err)
						}
						input := filepath.Join(dir, "main.tetra")
						binary := filepath.Join(dir, "program")
						source := family.source(iterations, fail)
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
							t.Fatalf("selected another route: %+v",
								stats.MemoryRuntimeSelection)
						}
						want := uint64(births * iterations)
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

type throwingOwnedErrorRefusalV13 struct {
	name   string
	source string
	want   string
}

func throwingOwnedErrorRefusalsV13() []throwingOwnedErrorRefusalV13 {
	return []throwingOwnedErrorRefusalV13{
		{
			name: "string_nonfresh_payload",
			source: `enum Fault:
    case text(String)
enum Frame:
    case empty
    case pair(String, String)
func make(fail: Bool, text: String) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.text(text)
    return "xyz".copy()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair("q".copy(), try make(fail, "abc"))
    return 0
func main() -> Int:
    return 0
`,
			want: "release-bearing errors require catch-path owner transport",
		},
		{
			// V14 admits scalar and payload-free cases beside the one owned
			// case; a second owned case still needs a token-lane decision.
			name: "multi_variant_error",
			source: strings.NewReplacer(
				"    case bytes([]u8)\n", "    case other([]u8)\n    case bytes([]u8)\n",
				"    return fill()\nfunc step0", "    if fail:\n        throw Fault.other(fill())\n"+
					"    return fill()\nfunc step0",
			).Replace(throwingOwnedErrorBytesFrameV13) +
				throwingOwnedErrorMainV13(1, true, "step0",
					throwingOwnedErrorBytesArmV13+"\n        case Fault.other(other):\n            2"),
			want: "release-bearing errors require catch-path owner transport",
		},
		{
			name: "struct_payload",
			source: strings.Replace(strings.Replace(throwingOwnedErrorBytesFrameV13,
				"enum Fault:\n    case bytes([]u8)\n",
				"struct Info:\n    code: Int\n    bytes: []u8\n"+
					"enum Fault:\n    case info(Info)\n", 1),
				"Fault.bytes(fill())", "Fault.info(Info(code: 3, bytes: fill()))", 1) +
				throwingOwnedErrorMainV13(1, true, "step0", `        case Fault.info(info):
            info.bytes.len - 8192`),
			want: "release-bearing errors require catch-path owner transport",
		},
		throwingOwnedErrorRelayRefusalV13("relay_two_tries", `    let a: Int = try step0(fail)
    let b: Int = try step0(fail)
    return a + b`),
		throwingOwnedErrorRelayRefusalV13("relay_owner_local", `    let keep: []u8 = fill()
    let n: Int = try step0(fail)
    return n + keep.len - 8192`),
		throwingOwnedErrorRelayRefusalV13("relay_own_throw", `    let n: Int = try step0(fail)
    if n > 0:
        throw Fault.bytes(fill())
    return n`),
	}
}

// throwingOwnedErrorRelayRefusalV13 wraps an unproven relay body around the
// admitted frame; the relay keeps the aggregate-transfer quarantine.
func throwingOwnedErrorRelayRefusalV13(name, body string) throwingOwnedErrorRefusalV13 {
	return throwingOwnedErrorRefusalV13{
		name: name,
		source: throwingOwnedErrorBytesFrameV13 +
			"func step(fail: Bool) -> Int throws Fault uses alloc, mem:\n" + body + "\n" +
			throwingOwnedErrorMainV13(1, true, "step", throwingOwnedErrorBytesArmV13),
		want: "release lifecycle unsupported: aggregate transfer",
	}
}

func TestThrowingOwnedErrorV13Refusals(t *testing.T) {
	t.Parallel()
	scratch := throwingOwnedErrorScratchV13(t)
	for _, row := range throwingOwnedErrorRefusalsV13() {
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
