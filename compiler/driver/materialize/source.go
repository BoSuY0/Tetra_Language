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
	"tetra_language/compiler/driver"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/ir/scalar"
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
		if opt.Allow&tsir.SurfaceLibrary == 0 &&
			(len(f.TargetGuards) != 0 || len(f.GlobalAssembly) != 0) {
			return tsir.Program{}, paths, fmt.Errorf("TSIR: target guards and assembly are unavailable")
		}
	}
	if len(world.InterfaceModules) != 0 {
		return tsir.Program{}, paths, fmt.Errorf("TSIR: all modules need executable definitions")
	}
	if opt.Allow&tsir.SurfaceLibrary != 0 {
		program, err := tsir.SurfaceProgram(world, opt.Allow)
		return program, paths, err
	}
	for _, fn := range world.ByModule[world.EntryModule].Funcs {
		if fn.Service != "" {
			program, err := tsir.ServiceProgram(world, opt.Allow)
			if err != nil {
				return tsir.Program{}, paths, err
			}
			_, err = compiler.CheckWorldOpt(world, compiler.CheckOptions{
				Context: ctx, RequireMain: true,
			})
			return program, paths, err
		}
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
	lowered, err := driver.LowerForTodex(checked)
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

	meta := map[string]sourceFunction{}
	for _, f := range checked.Funcs {
		signature, err := sourceSignature(f, checked, world)
		if err != nil {
			return tsir.Program{}, paths, fmt.Errorf("TSIR: %s: %w", f.Name, err)
		}
		meta[f.Name] = signature
		if opt.ImplicitAllow {
			p.Allow |= signature.Uses & tsir.IO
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

// Source returns can include an inout slice's unchanged base and length.
// TSIR records the mutation through its exclusive borrow, without returning
// the borrow. Each non-negative entry identifies an unchanged argument lane.
type sourceFunction struct {
	tsir.Function
	returns []int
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
) (sourceFunction, error) {
	sig := checked.FuncSigs[f.Name]
	out := sourceFunction{Function: tsir.Function{Name: f.Name}}
	if sig.Extern != "" || sig.ExportSymbol != "" || f.Async || f.ThrowsType != "" ||
		f.TouchesMutableGlobals || f.Decl == nil || f.Decl.Driver.NeedsELFLayout() ||
		sig.ReturnFunctionType || slices.Contains(sig.ParamFunctionTypes, true) {
		return out, fmt.Errorf("foreign calls, target layouts, tasks and mutable globals are unavailable")
	}
	var writebacks []tsir.Type
	var writebackArgs []int
	for i, name := range sig.ParamTypes {
		mode := ""
		if i < len(sig.ParamOwnership) {
			mode = sig.ParamOwnership[i]
		}
		fields := sourceSlice(name, mode, checked.Types)
		if fields == nil {
			fields = sourceSlots(name, checked.Types, map[string]bool{})
		}
		if len(fields) == 0 {
			return out, fmt.Errorf("parameter type %q is unavailable", name)
		}
		if mode == "inout" {
			for j, kind := range fields {
				if fields[0].IsBuffer() {
					writebackArgs = append(writebackArgs, len(out.Params)+j)
				} else {
					writebacks = append(writebacks, kind)
					writebackArgs = append(writebackArgs, -1)
				}
			}
		}
		out.Params = append(out.Params, fields...)
	}
	var returns []tsir.Type
	if sig.ReturnSlots != 0 {
		returns = sourceSlots(sig.ReturnType, checked.Types, map[string]bool{})
		if returns == nil && sig.ReturnOwnership != "borrow" {
			returns = sourceSlice(sig.ReturnType, "owned", checked.Types)
		}
		if len(returns) != sig.ReturnSlots {
			return out, fmt.Errorf("return type %q is unavailable", sig.ReturnType)
		}
		for range returns {
			out.returns = append(out.returns, -1)
		}
	}
	out.returns = append(out.returns, writebackArgs...)
	returns = append(returns, writebacks...)
	switch len(returns) {
	case 0:
	case 1:
		out.Result = returns[0]
	default:
		out.Result, out.Results = tsir.Multiple, returns
	}
	for _, effect := range f.Effects {
		switch effect {
		case "io":
			out.Uses |= tsir.IO
		case "mem":
			out.Uses |= tsir.Mem
		case "alloc":
			out.Uses |= tsir.Alloc
		case "surface":
			out.Uses |= tsir.Surface
		default:
			return out, fmt.Errorf("effect %q is unavailable", effect)
		}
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

func sourceSlice(name, mode string, types map[string]*semantics.TypeInfo) []tsir.Type {
	info := types[name]
	if info != nil && info.Kind == semantics.TypeStr && mode == "borrow" {
		return []tsir.Type{tsir.ReadBytes, tsir.I32}
	}
	if info == nil || info.Kind != semantics.TypeSlice {
		return nil
	}
	var base tsir.Type
	switch mode {
	case "borrow":
		base = tsir.ReadBytes
	case "inout":
		base = tsir.MutableBytes
	case "owned":
		base = tsir.OwnedBytes
	default:
		return nil
	}
	switch info.ElemType {
	case "u8":
		return []tsir.Type{base, tsir.I32}
	case "u16":
		return []tsir.Type{base + 1, tsir.I32}
	case "i32":
		return []tsir.Type{base + 2, tsir.I32}
	default:
		return nil
	}
}

func sourceSlots(
	name string, types map[string]*semantics.TypeInfo, visiting map[string]bool,
) []tsir.Type {
	switch name {
	case "Int", "int", "bool", "Bool":
		return []tsir.Type{tsir.I32}
	}
	if carrier := tsir.Carrier(scalar.Lookup(name)); carrier != tsir.Void {
		return []tsir.Type{carrier}
	}
	info := types[name]
	if info == nil || visiting[name] ||
		(info.Kind != semantics.TypeStruct && info.Kind != semantics.TypeOptional) ||
		(info.Repr != "" && info.Repr != frontend.StructReprDefault) ||
		info.Affine || info.RuntimeOwned || info.CompilerOwned || info.Opaque ||
		info.SlotCount < 1 || info.SlotCount > tsir.MaxParams {
		return nil
	}
	visiting[name] = true
	defer delete(visiting, name)
	if info.Kind == semantics.TypeOptional {
		payload := sourceSlots(info.ElemType, types, visiting)
		if len(payload) == 0 || len(payload)+1 != info.SlotCount {
			return nil
		}
		return append(payload, tsir.I32)
	}
	slots := make([]tsir.Type, info.SlotCount)
	for _, field := range info.Fields {
		kinds := sourceSlots(field.TypeName, types, visiting)
		if field.FunctionTypeValue || len(kinds) == 0 || len(kinds) != field.SlotCount ||
			field.Offset < 0 || field.Offset > len(slots)-len(kinds) {
			return nil
		}
		for i, kind := range kinds {
			at := field.Offset + i
			if slots[at] != tsir.Void {
				return nil
			}
			slots[at] = kind
		}
	}
	if slices.Contains(slots, tsir.Void) {
		return nil
	}
	return slots
}
