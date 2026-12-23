package driver

import (
	"bytes"
	"context"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/opt/optlevel"
)

const vectorTypeProgram = `module lanes

func arithmetic(a: simd<i32, 7>, b: simd<i32, 7>) -> simd<i32, 7>:
    return (a - b) * b

func blend(a: vec3<f32>, b: simd<f32, 3>) -> vec3<f32>:
    let scale: vec3<f32> = [2.0, 4.0, 5.0]
    return (a + b) / scale

func at(v: simd<i32, 7>, index: Int) -> Int:
    return v[index]

func first<T>(v: vec3<T>) -> T:
    return v.x

func change(v: vec4<u16>, index: Int) -> vec4<u16>:
    var copy = v
    copy[index] = 9u16
    return copy

pub func main() -> Int:
    let a = simd<i32, 7>(10, -5, 0, 23, 128, -7, 13)
    let b = simd<Int, 7>(3, 4, 5, -2, 127, 6, 9)
    let c = arithmetic(a, b)
    if c.x != 21 || c.y != -36 || c.z != -25 || c.w != -50:
        return 1
    if at(c, 4) != 127 || at(c, 5) != -78 || at(c, 6) != 36:
        return 2
    let f = blend(vec3<f32>(1.5, -2.0, 8.0), vec3<f32>(0.5, 4.0, 2.0))
    if first(f) != 1.0f32 || f.y != 0.5f32 || f.z != 2.0f32:
        return 3
    var n: vec4<u16> = [65535, 2, 32768, 9]
    n = n + vec4<u16>(2, 65535, 32768, 11)
    if n.x != 1u16 || n.y != 1u16 || n.z != 0u16 || n.w != 20u16:
        return 4
    n = change(n, 1)
    if n[1] != 9u16 || n[2] != 0u16:
        return 10
    let s = vec4<i8>(-128, 127, -127, 64) - vec4<i8>(1, -1, 2, -64)
    if s.x != 127i8 || s.y != -128i8 || s.z != 127i8 || s.w != -128i8:
        return 5
    let wide = vec2<u64>(0xfffffffffffffffeu64, 0x100000000u64) + vec2<u64>(4, 0x200000003u64)
    if wide.x != 2u64 || wide.y != 0x300000003u64:
        return 6
    let d = vec2<f64>(1.5, 6.0) * vec2<f64>(-2.0, 0.25)
    if d.x != -3.0 || d.y != 1.5:
        return 7
    if sizeof(vec3<f32>) != 12usize || alignof(vec3<f32>) != 4usize:
        return 8
    if sizeof(simd<u16, 7>) != 14usize:
        return 9
    let q = vec2<i32>(10, -9) / vec2<i32>(2, 2)
    let r = vec2<u16>(1, 3) << vec2<u16>(1, 3)
    if q.x != 5 || q.y != -4 || r.x != 2u16 || r.y != 24u16:
        return 11
    return 0
`

func TestVectorTypesLinuxX64(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 runner required")
	}
	for _, level := range []optlevel.Level{optlevel.O0, optlevel.O3} {
		t.Run(string(level), func(t *testing.T) {
			image := buildVectorTypeProgram(t, vectorTypeProgram, "linux-x64", level)
			if out, status := runBinary(t, image); status != 0 || out != "" {
				t.Fatalf("vector program exited %d: %s", status, out)
			}
			text := vectorELFText(t, image)
			for _, op := range [][]byte{{0x0f, 0x58, 0xc1}, {0x66, 0x0f, 0xd4, 0xc1}} {
				if !bytes.Contains(text, op) {
					t.Fatalf("missing packed x64 operation %x", op)
				}
			}
		})
	}
}

func TestVectorTypesWideX64CPUTiers(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 runner required")
	}
	evidence, err := x64.CaptureHostIntelTargetEvidence()
	if err != nil {
		t.Skipf("no verified Intel profile: %v", err)
	}
	profile, err := evidence.Profile()
	if err != nil {
		t.Fatal(err)
	}
	const src = `module wide_lanes

func product(a: simd<i32, 17>, b: simd<i32, 17>) -> simd<i32, 17>:
    return a * b

pub func main() -> Int:
    let a = simd<i32, 17>(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16)
    let b = simd<i32, 17>(-40, -39, -38, -37, -36, -35, -34, -33, -32,
        -31, -30, -29, -28, -27, -26, -25, -24)
    let c = product(a, b)
    for i in 0..<17:
        if c[i] != i * (i - 40):
            return i + 1
    return 0
`
	for _, tc := range []struct {
		cpu      string
		tier     x64.IntelISATier
		multiply []byte
	}{
		{"avx2", x64.IntelISATierAVX2, []byte{0xc4, 0xe2, 0x7d, 0x40, 0xc1}},
		{"avx512f", x64.IntelISATierAVX512F, []byte{0x62, 0xf2, 0x7d, 0x48, 0x40, 0xc1}},
	} {
		t.Run(tc.cpu, func(t *testing.T) {
			ok, err := profile.SupportsISATier(tc.tier)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			writeTestFiles(t, root, map[string]string{"wide_lanes.tetra": src})
			path := filepath.Join(root, "wide_lanes")
			options := BuildOptions{CPU: tc.cpu, Optimization: optlevel.O3}
			_, err = BuildFileWithStatsOpt(
				filepath.Join(root, "wide_lanes.tetra"), path, "linux-x64", options,
			)
			if !ok {
				want := fmt.Sprintf("requested ISA tier %q exceeds host tier %q",
					tc.tier, profile.ISATier)
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("expected %q, got %v", want, err)
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("unsupported tier must not produce an executable: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(vectorELFText(t, path), tc.multiply) {
				t.Fatal("missing requested packed multiply")
			}
			if out, status := runBinary(t, path); status != 0 || out != "" {
				t.Fatalf("packed vector program exited %d: %s", status, out)
			}
		})
	}
}

func TestVectorTypesARM64(t *testing.T) {
	path := buildVectorTypeProgram(t, vectorTypeProgram, "linux-arm64", optlevel.O3)
	text := vectorELFText(t, path)
	for _, op := range [][]byte{
		{0x00, 0x84, 0xe1, 0x4e}, // add v0.2d, v0.2d, v1.2d
		{0x00, 0x9c, 0xa1, 0x4e}, // mul v0.4s, v0.4s, v1.4s
		{0x00, 0xd4, 0x21, 0x4e}, // fadd v0.4s, v0.4s, v1.4s
		{0x00, 0xdc, 0x61, 0x6e}, // fmul v0.2d, v0.2d, v1.2d
	} {
		if !bytes.Contains(text, op) {
			t.Fatalf("missing packed ARM64 operation %x", op)
		}
	}
	if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
		if out, status := runBinary(t, path); status != 0 || out != "" {
			t.Fatalf("vector program exited %d: %s", status, out)
		}
	} else if qemu, err := exec.LookPath("qemu-aarch64"); err == nil {
		if out, err := exec.Command(qemu, path).CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("ARM64 vector program: %v: %s", err, out)
		}
	} else if qemu, err := exec.LookPath("qemu-system-aarch64"); err == nil {
		runARM64VectorGuest(t, qemu)
	} else {
		t.Log("No ARM64 runner; checked emitted machine instructions.")
	}
}

func runARM64VectorGuest(t *testing.T, qemu string) {
	t.Helper()
	const guestMain = `
pub func main() -> Int
uses mmio:
    let result = check_vectors()
    unsafe:
        core.mmio_write_u32(0x9000000u64 as usize, 65u32 + result as u32)
        asm("hvc #0", in("x0", 0x84000008u64), options(nostack, volatile))
    return result
`
	source := strings.Replace(vectorTypeProgram, "pub func main()", "func check_vectors()", 1)
	path := buildVectorTypeProgram(t, source+guestMain, "aarch64-freestanding", optlevel.O3)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, qemu, "-M", "virt,gic-version=2", "-cpu", "cortex-a57",
		"-display", "none", "-monitor", "none", "-serial", "stdio", "-nic", "none", "-no-reboot",
		"-kernel", path).CombinedOutput()
	if err != nil || string(out) != "A" {
		t.Fatalf("ARM64 vector guest: %v, status marker %q (want A)", err, out)
	}
}

func TestVectorTypesRunInWasmEngine(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is required to run the WebAssembly executable")
	}
	for _, target := range []string{"wasm32-web", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			path := buildVectorTypeProgram(t, vectorTypeProgram, target, optlevel.O3)
			image, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, op := range [][]byte{{0xfd, 0xb5, 1}, {0xfd, 0xe4, 1}, {0xfd, 0xf2, 1}} {
				if !bytes.Contains(image, op) {
					t.Fatalf("missing WASM SIMD operation %x", op)
				}
			}
			runWasmExitProbe(t, node, path, "ok")
			for _, bad := range []string{
				strings.Replace(vectorTypeProgram, "at(c, 4)", "at(c, -1)", 1),
				strings.Replace(vectorTypeProgram, "change(n, 1)", "change(n, 4)", 1),
			} {
				path = buildVectorTypeProgram(t, bad, target, optlevel.O3)
				runWasmExitProbe(t, node, path, "trap")
			}
		})
	}
}

func buildVectorTypeProgram(
	t *testing.T, source, target string, level optlevel.Level,
) string {
	t.Helper()
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{"lanes.tetra": source})
	entry := filepath.Join(root, "lanes.tetra")
	output := filepath.Join(root, "lanes")
	options := BuildOptions{Optimization: level, Freestanding: target == "aarch64-freestanding"}
	if _, err := BuildFileWithStatsOpt(entry, output, target, options); err != nil {
		t.Fatal(err)
	}
	return output
}

func TestVectorTypesRejectInvalidLanes(t *testing.T) {
	for expr, want := range map[string]string{
		"simd<i32, 0>()":                       "vector lane count",
		"simd<i32, 65>(7)":                     "vector lane count",
		"vec3<i32>(1, 2)":                      "has 2 lanes, expected 3",
		"vec2<Bool>(true, false)":              "must be a fixed-width number",
		"vec2<i8>(128, 0)":                     "exceeds i8 range",
		"vec2<i32>(1, 2) + vec3<i32>(1, 2, 3)": "operands must have the same type",
	} {
		t.Run(expr, func(t *testing.T) {
			src := "module lanes\npub func main() -> Int:\n    let value = " + expr + "\n    return 0\n"
			file, err := ParseFile([]byte(src), "lanes.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorld(&World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("check = %v, want %q", err, want)
			}
		})
	}
}

func TestVectorTypesDoNotUseTheCABI(t *testing.T) {
	const src = `module lanes

@export("first_lane")
func first_lane(value: vec2<i32>) -> i32:
    return value.x

pub func main() -> Int:
    return 0
`
	file, err := ParseFile([]byte(src), "lanes.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorld(&World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	})
	if err == nil || !strings.Contains(err.Error(), "repr(C)") {
		t.Fatalf("C export check = %v, want explicit C representation refusal", err)
	}
}

func TestVectorTypesFormattingIsStable(t *testing.T) {
	const source = "module fmt\nfunc make()->simd<i32,3>:\n    return vec3<Int>(1,2,3)\n"
	once, err := FormatSource([]byte(source), "fmt.tetra")
	if err != nil {
		t.Fatal(err)
	}
	twice, err := FormatSource(once, "fmt.tetra")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(once, twice) || !bytes.Contains(once, []byte("simd<i32, 3>")) ||
		!bytes.Contains(once, []byte("vec3<Int>(1, 2, 3)")) {
		t.Fatalf("vector format = %s", once)
	}
}

func TestVectorTypesCrossModuleSignature(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 runner required")
	}
	root := t.TempDir()
	writeTestFiles(t, root, map[string]string{
		"math/points.tetra": `module math.points

pub func doubled(p: vec3<i32>) -> simd<i32, 3>:
    return p + p
`,
		"app.tetra": `module app
import math.points as points

pub func main() -> Int:
    let p = points.doubled(vec3<Int>(3, 7, 11))
    return p.x + p.y + p.z
`,
	})
	path := filepath.Join(root, "points")
	options := BuildOptions{Optimization: optlevel.O3}
	if _, err := BuildFileWithStatsOpt(
		filepath.Join(root, "app.tetra"), path, "linux-x64", options,
	); err != nil {
		t.Fatal(err)
	}
	if out, status := runBinary(t, path); status != 42 || out != "" {
		t.Fatalf("vector import exited %d: %s", status, out)
	}
}

func vectorELFText(t *testing.T, path string) []byte {
	t.Helper()
	image, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer image.Close()
	var data []byte
	for _, segment := range image.Progs {
		if segment.Type == elf.PT_LOAD && segment.Flags&elf.PF_X != 0 {
			code, err := io.ReadAll(segment.Open())
			if err != nil {
				t.Fatal(err)
			}
			data = append(data, code...)
		}
	}
	if len(data) == 0 {
		t.Fatal("vector executable has no code")
	}
	return data
}
