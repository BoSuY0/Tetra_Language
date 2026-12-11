package build

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"tetra_language/compiler/codegen/cpuraster"
	"tetra_language/compiler/codegen/spirv"
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/sema/shader"
)

func TestShaderFragmentMaterializers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join("testdata", "shader", "backdrop.tetra")
	module := shaderFixture(t, path)
	k := module.Kernels[0]
	spv := checkSPIRV(t, k)
	writeFixture(t, filepath.Join(dir, "backdrop.spv"), spv)

	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("native shader proof requires a C11 compiler")
	}
	object, err := (cpuraster.Materializer{}).Materialize(k)
	if err != nil {
		t.Fatal(err)
	}
	objPath := filepath.Join(dir, "backdrop.o")
	writeFixture(t, objPath, object)
	writeFixture(t, filepath.Join(dir, "shader_runtime.h"), []byte(cpuraster.RuntimeHeader()))
	cpu := nativeFixture(t, dir, "backdrop_cpu", []string{objPath})
	checkPixels(t, cpu, backdropGolden(), 2e-6)
	t.Run("VulkanParity", func(t *testing.T) {
		if os.Getenv("TETRA_SHADER_VULKAN_TEST") != "1" {
			t.Skip("set TETRA_SHADER_VULKAN_TEST=1 with Vulkan headers and a Vulkan 1.1 device")
		}
		vertex := shaderFixture(t, filepath.Join("testdata", "shader", "fullscreen.tetra"))
		vertPath, fragPath := filepath.Join(dir, "fullscreen.spv"), filepath.Join(dir, "backdrop.spv")
		writeFixture(t, vertPath, checkSPIRV(t, vertex.Kernels[0]))
		gpu := nativeFixture(t, dir, "backdrop_gpu", []string{"-lvulkan"}, vertPath, fragPath)
		checkPixels(t, gpu, decodePixels(cpu), 2e-6)
	})
}

func TestShaderVertexAndComputeMaterializers(t *testing.T) {
	dir := t.TempDir()
	module := shaderFixture(t, filepath.Join("testdata", "shader", "stages.tetra"))
	for _, k := range module.Kernels {
		checkSPIRV(t, k)
		src, err := cpuraster.Emit(k)
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, filepath.Join(dir, k.Name+".c"), src)
	}
	nativeFixture(t, dir, "stages_cpu", nil)
}

func TestShaderBuildModes(t *testing.T) {
	in := filepath.Join("testdata", "shader", "stages.tetra")
	dir := t.TempDir()
	out := filepath.Join(dir, "shader.output")
	var errOut bytes.Buffer
	for _, mode := range []string{"spirv", "shader-c", "shader-obj", "render-ir"} {
		t.Run(mode, func(t *testing.T) {
			if _, err := exec.LookPath("cc"); err != nil && mode == "shader-obj" {
				t.Skip("native shader proof requires a C11 compiler")
			}
			errOut.Reset()
			args := []string{"--emit=" + mode, "--shader-entry=frame", "-o", out, in}
			options, code := ParseFlags(args, &errOut, "")
			if options != nil || code != 0 || errOut.Len() != 0 {
				t.Fatalf("shader build status %d: %s", code, errOut.String())
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "spirv":
				if err := spirv.Verify(data); err != nil {
					t.Fatal(err)
				}
			case "shader-c":
				if !bytes.Contains(data, []byte("int tetra_shader_entry_frame(")) {
					t.Fatal("missing native entry")
				}
			case "shader-obj":
				if len(data) == 0 {
					t.Fatal("empty native object")
				}
			case "render-ir":
				var module ir.Module
				if err := json.Unmarshal(data, &module); err != nil {
					t.Fatal(err)
				}
				if err := ir.Validate(module); err != nil {
					t.Fatal(err)
				}
				if len(module.Kernels) != 1 || module.Kernels[0].Name != "frame" {
					t.Fatal("wrong RenderIR entry emitted")
				}
			}
		})
	}
	_, code := ParseFlags([]string{"--emit=spirv", "-o", out, in}, &errOut, "")
	if code != 1 || !bytes.Contains(errOut.Bytes(), []byte("--shader-entry is required")) {
		t.Fatalf("expected an ambiguous entry diagnostic, got %d: %s", code, errOut.String())
	}
}

func shaderFixture(t *testing.T, path string) ir.Module {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := frontend.ParseFile(src, path)
	if err != nil {
		t.Fatal(err)
	}
	module, err := shader.CheckFile(file, ir.TargetCaps{HasCompute: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := ir.Validate(module); err != nil {
		t.Fatal(err)
	}
	return module
}

func checkSPIRV(t *testing.T, k ir.Kernel) []byte {
	t.Helper()
	first, err := spirv.Emit(k)
	if err != nil {
		t.Fatal(err)
	}
	second, err := spirv.Emit(k)
	if err != nil || !bytes.Equal(first, second) {
		t.Fatalf("SPIR-V is not deterministic: %v", err)
	}
	run, err := spirv.VerifyWithTool(context.Background(), first)
	if err != nil {
		t.Fatal(err)
	}
	if run {
		t.Logf("spirv-val accepted %s (%s)", k.Name, k.Stage)
	} else {
		t.Log("spirv-val unavailable; used the built-in verifier")
	}
	return first
}

func writeFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func nativeFixture(t *testing.T, dir, name string, flags []string, args ...string) []byte {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("native shader proof requires a C11 compiler")
	}
	exe := filepath.Join(dir, name)
	src := filepath.Join("testdata", "shader", name+".c")
	cmd := []string{"-std=c11", "-O2", "-ffp-contract=off", "-I", dir, src, "-o", exe}
	cmd = append(cmd, flags...)
	cmd = append(cmd, "-lm")
	if out, err := exec.Command(cc, cmd...).CombinedOutput(); err != nil {
		t.Fatalf("compiling native shader: %v\n%s", err, out)
	}
	if out, err := exec.Command(exe, args...).Output(); err == nil {
		return out
	} else if e, ok := err.(*exec.ExitError); ok {
		t.Fatalf("running native shader: %v\n%s", err, e.Stderr)
	} else {
		t.Fatal(err)
	}
	return nil
}

func checkPixels(t *testing.T, pixels []byte, want []float64, tolerance float64) {
	t.Helper()
	if len(pixels) != 4*len(want) {
		t.Fatalf("expected %d float channels, got %d bytes", len(want), len(pixels))
	}
	var maximum float64
	for i, got := range decodePixels(pixels) {
		expected := want[i]
		if math.IsNaN(got) || math.Abs(got-expected) > tolerance {
			t.Fatalf("pixel (%d,%d), channel %d: got %g, want %g", i/4%8, i/32, i%4, got, expected)
		}
		maximum = math.Max(maximum, math.Abs(got-expected))
	}
	t.Logf("matched %d channels with a maximum absolute difference of %g", len(want), maximum)
}

func decodePixels(p []byte) []float64 {
	values := make([]float64, len(p)/4)
	for i := range values {
		values[i] = float64(math.Float32frombits(binary.NativeEndian.Uint32(p[i*4:])))
	}
	return values
}

func backdropGolden() []float64 {
	sdf := func(x, y int) float64 {
		dx, dy := math.Abs(float64(x)-3.5)-2.25, math.Abs(float64(y)-3.5)-1.75
		return math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - 1
	}
	clampTexel := func(i int) int {
		if i < 0 {
			return 0
		}
		if i > 7 {
			return 7
		}
		return i
	}
	pixel := func(x, y int) [3]float64 {
		x, y = clampTexel(x), clampTexel(y)
		return [3]float64{float64(x*x+2*y) / 64, float64(y*y+x) / 64, float64((x^y)&3) / 4}
	}
	var golden []float64
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			d := sdf(x, y)
			slope := math.Max(0.25, math.Abs(sdf(x^1, y)-d)+math.Abs(sdf(x, y^1)-d))
			t := math.Min(math.Max((d+slope)/(2*slope), 0), 1)
			alpha := 1 - t*t*(3-2*t)
			px, py := float64(x)-3.5, float64(y)-3.5
			warp := 0.8 * alpha / math.Hypot(px, py)
			sx, sy := int(math.Floor(float64(x)+0.5+px*warp)),
				int(math.Floor(float64(y)+0.5+py*warp))
			center := pixel(sx, sy)
			low, high := pixel(sx-1, sy-1), pixel(sx+1, sy+1)
			for ch, c := range center {
				golden = append(golden, c+(low[ch]+high[ch]-2*c)*alpha/4)
			}
			golden = append(golden, alpha)
		}
	}
	return golden
}
