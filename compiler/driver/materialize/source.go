// Package materialize compiles verified TSIR to executable target artifacts.
package materialize

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tetra_language/compiler"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/sema/semantics"
)

type SourceOptions struct {
	World         compiler.WorldOptions
	Allow         tsir.Effects
	ImplicitAllow bool // Standalone source with no Capsule.t4.
	Render        renderir.TargetCaps
}

// Compile checks source once without a target triple. Paths and the source text
// stay in the build process. The result contains only executable semantics.
func Compile(
	ctx context.Context, path string, opt SourceOptions,
) (tsir.Program, []string, error) {
	worldOpt := opt.World
	worldOpt.Context = ctx
	world, err := compiler.LoadWorldOpt(path, worldOpt)
	if err != nil {
		return tsir.Program{}, nil, err
	}
	var paths []string
	for _, f := range world.Files {
		paths = append(paths, f.Path)
		if f.Module != "" {
			paths = append(paths, fragmentInputs(f.Path)...)
		}
		if len(f.TargetGuards) != 0 || len(f.GlobalAssembly) != 0 {
			return tsir.Program{}, paths, fmt.Errorf("TSIR: target guards and assembly are unavailable")
		}
	}
	if len(world.InterfaceModules) != 0 {
		return tsir.Program{}, paths, fmt.Errorf("TSIR: all modules need executable definitions")
	}
	if opt.Render == (renderir.TargetCaps{}) {
		opt.Render = renderir.TargetCaps{HasCompute: true, PixelFormat: renderir.RGBA32F}
	}
	checked, err := compiler.CheckWorldOpt(world, compiler.CheckOptions{
		Context: ctx, RequireMain: true, RenderCaps: opt.Render,
	})
	if err != nil {
		return tsir.Program{}, paths, err
	}
	lowered, err := compiler.Lower(checked)
	if err != nil {
		return tsir.Program{}, paths, err
	}
	p := tsir.Program{Main: lowered.MainName, Allow: opt.Allow}
	if checked.RenderIR != nil {
		p.Render = *checked.RenderIR
		p.TargetCaps = opt.Render
		slices.SortFunc(p.Render.Kernels, func(a, b renderir.Kernel) int {
			return strings.Compare(a.Name, b.Name)
		})
		slices.SortFunc(p.Render.Passes, func(a, b renderir.PassSignature) int {
			return strings.Compare(a.Name, b.Name)
		})
	}

	meta := map[string]tsir.Function{}
	for _, f := range checked.Funcs {
		signature, err := sourceSignature(f, checked, world)
		if err != nil {
			return tsir.Program{}, paths, fmt.Errorf("TSIR: %s: %w", f.Name, err)
		}
		meta[f.Name] = signature
		if opt.ImplicitAllow {
			p.Allow |= signature.Uses
		}
	}
	for _, f := range lowered.Funcs {
		base, ok := meta[f.Name]
		if !ok {
			return tsir.Program{}, paths, fmt.Errorf("TSIR: unsupported generated function %q", f.Name)
		}
		converted, err := fromStack(f, base, meta)
		if err != nil {
			return tsir.Program{}, paths, fmt.Errorf("TSIR: %s: %w", f.Name, err)
		}
		p.Functions = append(p.Functions, converted)
	}
	slices.SortFunc(p.Functions, func(a, b tsir.Function) int {
		return strings.Compare(a.Name, b.Name)
	})
	p.Memory = tsir.MemoryFacts(p)
	return p, paths, tsir.Verify(p)
}

func fragmentInputs(path string) []string {
	ext := filepath.Ext(path)
	dir := strings.TrimSuffix(path, ext) + ".parts"
	paths := []string{dir}
	entries, _ := os.ReadDir(dir) // Directory presence is itself a watch input.
	for _, f := range entries {
		if !f.IsDir() && filepath.Ext(f.Name()) == ext {
			paths = append(paths, filepath.Join(dir, f.Name()))
		}
	}
	return paths
}

func sourceSignature(
	f semantics.CheckedFunc, checked *compiler.CheckedProgram, world *compiler.World,
) (tsir.Function, error) {
	sig := checked.FuncSigs[f.Name]
	out := tsir.Function{Name: f.Name}
	if sig.Extern != "" || sig.ExportSymbol != "" || f.Async || f.ThrowsType != "" ||
		f.TouchesMutableGlobals || f.Decl == nil || f.Decl.Driver.NeedsELFLayout() {
		return out, fmt.Errorf("foreign calls, target layouts, tasks and mutable globals are unavailable")
	}
	for _, name := range sig.ParamTypes {
		if !wordType(name) {
			return out, fmt.Errorf("parameter type %q is unavailable", name)
		}
		out.Params = append(out.Params, tsir.I32)
	}
	if sig.ReturnSlots != 0 {
		if !wordType(sig.ReturnType) {
			return out, fmt.Errorf("return type %q is unavailable", sig.ReturnType)
		}
		out.Result = tsir.I32
	}
	for _, effect := range f.Effects {
		if effect != "io" {
			return out, fmt.Errorf("effect %q is unavailable", effect)
		}
		out.Uses |= tsir.IO
	}
	if file := world.ByModule[f.Module]; file != nil {
		for _, decl := range file.Funcs {
			if len(decl.TypeParams) == 0 || decl.Pos != f.Decl.Pos ||
				!strings.HasPrefix(f.Decl.Name, decl.Name+"__") {
				continue
			}
			if len(decl.TypeParamBounds) != 0 {
				return out, fmt.Errorf("bounded generic specializations are unavailable")
			}
			template := strings.TrimSuffix(f.Name, f.Decl.Name) + decl.Name
			parts := strings.Split(strings.TrimPrefix(f.Decl.Name, decl.Name+"__"), "__")
			if len(parts) != len(decl.TypeParams) {
				return out, fmt.Errorf("unsupported generic specialization name")
			}
			out.Generic = &tsir.Instance{Template: template}
			for i, part := range parts {
				arg, ok := strings.CutPrefix(part, decl.TypeParams[i]+"_")
				if !ok || arg != "i32" {
					return out, fmt.Errorf("generic specialization type %q is unavailable", arg)
				}
				out.Generic.Arguments = append(out.Generic.Arguments, tsir.I32)
			}
		}
	}
	return out, nil
}

// The checked values in this profile all have the same portable 32-bit
// representation. Boolean operations produce the checked zero or one values.
func wordType(s string) bool {
	return s == "i32" || s == "Int" || s == "int" || s == "bool" || s == "Bool"
}
