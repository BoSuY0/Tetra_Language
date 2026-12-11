package materialize

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"tetra_language/compiler/codegen/cpuraster"
	"tetra_language/compiler/codegen/spirv"
	"tetra_language/compiler/ir/tsir"
	ctarget "tetra_language/compiler/target"
)

func (b *Builder) publish(
	ctx context.Context, p tsir.Program, output string, write func(string) error,
) error {
	stage, err := os.MkdirTemp(filepath.Dir(output), ".todex-build-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	path := filepath.Join(stage, filepath.Base(output))
	if err := write(path); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	render := b.opt.Render
	if render == "auto" {
		if len(p.Render.Kernels) == 0 {
			render = "none"
		} else {
			render = "spirv"
		}
	}
	if render == "none" || len(p.Render.Kernels) == 0 {
		return os.Rename(path, output)
	}
	kernels := filepath.Join(stage, "shaders")
	if err := b.writeShaders(ctx, p, render, kernels); err != nil {
		return err
	}
	sidecar := output + ".render"
	if _, err := os.Lstat(sidecar); !os.IsNotExist(err) {
		return fmt.Errorf("TSIR: render output %q already exists or is inaccessible", sidecar)
	}
	if err := os.Rename(kernels, sidecar); err != nil {
		return err
	}
	if err := os.Rename(path, output); err != nil {
		return fmt.Errorf("TSIR: publish executable (render output at %q): %w", sidecar, err)
	}
	return nil
}

func (b *Builder) writeShaders(ctx context.Context, p tsir.Program, backend, dir string) error {
	if backend == "cpu" {
		host, ok := ctarget.Host()
		if !ok || host.Triple != b.target.Triple || p.TargetCaps.HasGPU || p.TargetCaps.HasSIMD {
			return fmt.Errorf("TSIR: CPU rendering needs a compatible host target")
		}
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	names := make(map[string]string, len(p.Render.Kernels))
	for i, k := range p.Render.Kernels {
		if err := ctx.Err(); err != nil {
			return err
		}
		var data []byte
		var err error
		ext := "spv"
		if backend == "cpu" {
			ext = "o"
			data, err = (cpuraster.Materializer{}).Compile(ctx, k)
		} else {
			data, err = spirv.Emit(k)
		}
		if err != nil {
			return err
		}
		name := fmt.Sprintf("%04d.%s", i, ext)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return err
		}
		names[k.Name] = name
	}
	graph := struct {
		Backend string            `json:"backend"`
		Kernels map[string]string `json:"kernels"`
		Passes  any               `json:"passes"`
		Caps    any               `json:"target_caps"`
	}{backend, names, p.Render.Passes, p.TargetCaps}
	raw, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "render.json"), append(raw, '\n'), 0o644)
}
