package build

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/cli/internal/cmd/diagnostic"
	"tetra_language/compiler/codegen/cpuraster"
	"tetra_language/compiler/codegen/spirv"
	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/sema/shader"
)

type shaderBuildFlags struct {
	entry, pixelFormat *string
	gpu, compute, simd *bool
	memory             *uint64
}

func addShaderFlags(fs *flag.FlagSet) shaderBuildFlags {
	return shaderBuildFlags{
		entry:       fs.String("shader-entry", "", "shader entry name when the source has several"),
		pixelFormat: fs.String("shader-pixel-format", "rgba32f", "TargetCaps pixel format"),
		gpu:         fs.Bool("shader-gpu", false, "TargetCaps has_gpu; defaults to true for spirv"),
		compute:     fs.Bool("shader-compute", true, "TargetCaps has_compute"),
		simd:        fs.Bool("shader-simd", false, "TargetCaps has_simd"),
		memory:      fs.Uint64("shader-memory-limit", 0, "TargetCaps memory limit in bytes"),
	}
}

func shaderEmitMode(mode string) bool {
	return mode == "spirv" || mode == "shader-obj" || mode == "shader-c" || mode == "render-ir"
}

func rejectHostShaderFlags(fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(f *flag.Flag) {
		if err == nil && strings.HasPrefix(f.Name, "shader-") {
			err = fmt.Errorf("--%s requires a shader emit mode", f.Name)
		}
	})
	return err
}

func (opts shaderBuildFlags) run(fs *flag.FlagSet, mode, out, diag string, stderr io.Writer) int {
	if !diagnostic.ValidateMode(stderr, diag) {
		return 2
	}
	if fs.NArg() != 1 {
		diagnostic.Validation(stderr, diag, "shader emission requires one Tetra source file")
		return 2
	}
	caps := renderir.TargetCaps{
		HasGPU: mode == "spirv", HasCompute: *opts.compute, HasSIMD: *opts.simd,
		PixelFormat: renderir.PixelFormat(*opts.pixelFormat), MemoryLimit: uint32(*opts.memory),
	}
	if *opts.memory > 1<<32-1 || !caps.PixelFormat.Valid() {
		diagnostic.Validation(stderr, diag, "invalid shader pixel format or 32-bit memory limit")
		return 2
	}
	var flagErr string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "shader-gpu":
			caps.HasGPU = *opts.gpu
		case "emit", "o", "diagnostics":
		default:
			if flagErr == "" && !strings.HasPrefix(f.Name, "shader-") {
				flagErr = fmt.Sprintf("--%s is not supported by standalone shader emission", f.Name)
			}
		}
	})
	if flagErr != "" {
		diagnostic.Validation(stderr, diag, flagErr)
		return 2
	}
	path := fs.Arg(0)
	if out == "" {
		ext := map[string]string{
			"spirv": ".spv", "shader-obj": ".o", "shader-c": ".c", "render-ir": ".render.json",
		}
		base := filepath.Base(path)
		out = strings.TrimSuffix(base, filepath.Ext(base)) + ext[mode]
	}
	if err := buildShader(path, out, mode, *opts.entry, caps); err != nil {
		diagnostic.Write(stderr, diag, err)
		return 1
	}
	return 0
}

func buildShader(path, out, mode, name string, caps renderir.TargetCaps) error {
	stat, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !stat.Mode().IsRegular() {
		return fmt.Errorf("shader input %q is not a regular file", path)
	}
	if dest, err := os.Stat(out); err == nil && os.SameFile(stat, dest) {
		return fmt.Errorf("shader output must differ from input %q", path)
	}
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	file, err := frontend.ParseFile(src, path)
	if err != nil {
		return err
	}
	module, err := shader.CheckFile(file, caps)
	if err != nil {
		return err
	}
	if len(module.Kernels) == 0 {
		return fmt.Errorf("shader input %q has no @shader functions", path)
	}
	if name != "" {
		found := false
		for _, k := range module.Kernels {
			if k.Name == name {
				module.Kernels, found = []renderir.Kernel{k}, true
				break
			}
		}
		if !found {
			return fmt.Errorf("shader entry %q is not declared in %q", name, path)
		}
	}
	if mode != "render-ir" && len(module.Kernels) != 1 {
		return fmt.Errorf("--shader-entry is required when emitting one of several kernels")
	}
	data, err := shaderArtifact(mode, module)
	if err != nil {
		return err
	}
	return writeShaderArtifact(out, data)
}

func shaderArtifact(mode string, module renderir.Module) ([]byte, error) {
	switch mode {
	case "spirv":
		data, err := spirv.Emit(module.Kernels[0])
		if err != nil {
			return nil, err
		}
		_, err = spirv.VerifyWithTool(context.Background(), data)
		return data, err
	case "shader-c":
		return cpuraster.Emit(module.Kernels[0])
	case "shader-obj":
		return (cpuraster.Materializer{}).Materialize(module.Kernels[0])
	case "render-ir":
		data, err := json.MarshalIndent(module, "", "  ")
		return append(data, '\n'), err
	default:
		return nil, fmt.Errorf("unknown shader output mode %q", mode)
	}
}

func writeShaderArtifact(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".tetra-shader-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	closeErr := temp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(temp.Name(), path)
}
