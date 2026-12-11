package materialize

import (
	"context"
	"fmt"
	"os"

	"tetra_language/compiler/codegen/backend/arm64"
	"tetra_language/compiler/codegen/backend/wasm32_wasi"
	"tetra_language/compiler/codegen/backend/wasm32_web"
	"tetra_language/compiler/driver"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/link/format/macho"
	"tetra_language/compiler/opt/optlevel"
)

func (b *Builder) writeWeb(
	ctx context.Context, p tsir.Program, prog *ir.IRProgram, output string,
) error {
	obj, err := wasm32_web.CodegenObject(wasmFunctions(prog, b.opt.Optimization), prog.MainName)
	if err != nil {
		return err
	}
	shaders := &p.Render
	if b.opt.Render == "none" {
		shaders = nil
	}
	raw, err := wasm32_web.LinkObjectWithShaders(obj, shaders)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return driver.PublishLinkedWASMWeb(output, obj, raw)
}

func (b *Builder) writeOther(prog *ir.IRProgram, path string) error {
	var raw []byte
	var err error
	switch b.target.Triple {
	case "wasm32-wasi":
		obj, e := wasm32_wasi.CodegenObject(wasmFunctions(prog, b.opt.Optimization), prog.MainName)
		if e != nil {
			return e
		}
		raw, err = wasm32_wasi.LinkObject(obj)
	case "wasm32-web":
		obj, e := wasm32_web.CodegenObject(wasmFunctions(prog, b.opt.Optimization), prog.MainName)
		if e != nil {
			return e
		}
		raw, err = wasm32_web.LinkObject(obj)
	case "linux-arm64", "macos-arm64":
		return b.writeARM64(prog, path)
	default:
		return fmt.Errorf("TSIR: no backend for %q", b.target.Triple)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func wasmFunctions(prog *ir.IRProgram, level optlevel.Level) []ir.IRFunc {
	if level == optlevel.O0 {
		return prog.Funcs
	}
	var live map[string]bool
	if level.ReleasePasses() {
		live = map[string]bool{prog.MainName: true}
		byName := make(map[string]ir.IRFunc, len(prog.Funcs))
		for _, f := range prog.Funcs {
			byName[f.Name] = f
		}
		queue := []string{prog.MainName}
		for i := 0; i < len(queue); i++ {
			for _, in := range byName[queue[i]].Instrs {
				if in.Kind == ir.IRCall && !live[in.Name] {
					live[in.Name] = true
					queue = append(queue, in.Name)
				}
			}
		}
	}
	funcs := make([]ir.IRFunc, 0, len(prog.Funcs))
	for _, f := range prog.Funcs {
		if live == nil || live[f.Name] {
			f.Instrs = omitWasmTransitLocals(f)
			funcs = append(funcs, f)
		}
	}
	return funcs
}

// Keep singly used, immediately reloaded values on the operand stack.
func omitWasmTransitLocals(f ir.IRFunc) []ir.IRInstr {
	loads := make([]int, f.LocalSlots)
	for _, in := range f.Instrs {
		if in.Kind == ir.IRLoadLocal {
			loads[in.Local]++
		}
	}
	out := make([]ir.IRInstr, 0, len(f.Instrs))
	for i := 0; i < len(f.Instrs); i++ {
		in := f.Instrs[i]
		if in.Kind == ir.IRStoreLocal && loads[in.Local] == 1 && i+1 < len(f.Instrs) {
			next := f.Instrs[i+1]
			if next.Kind == ir.IRLoadLocal && next.Local == in.Local {
				i++
				continue
			}
		}
		out = append(out, in)
	}
	return out
}

func arm64ScalarKind(kind ir.IRScalarKindV1) scalar.Kind {
	if kind == ir.IRScalarI64V1 {
		return scalar.I64
	}
	return scalar.I32
}

func (b *Builder) writeARM64(prog *ir.IRProgram, path string) error {
	sigs := make(map[string]arm64.Signature, len(prog.Funcs))
	for _, f := range prog.Funcs {
		sig := arm64.Signature{Params: make([]scalar.Kind, f.ParamSlots)}
		for i := range sig.Params {
			sig.Params[i] = arm64ScalarKind(f.ParamScalarKinds[i])
		}
		if f.ReturnSlots != 0 {
			sig.Result = arm64ScalarKind(f.ReturnScalarKinds[0])
		}
		sigs[f.Name] = sig
	}
	img, err := arm64.Codegen(prog.Funcs, nil, prog.MainName, arm64.Config{
		Target: b.target.Triple, Signatures: sigs, Level: b.opt.Optimization,
	})
	if err != nil {
		return err
	}
	if b.target.Triple == "macos-arm64" {
		return macho.WriteMachO64MacOSARM64(path, &img.MachOImage)
	}
	if len(img.ImportRelocs) != 0 {
		return fmt.Errorf("TSIR: unexpected dynamic import in Linux ARM64")
	}
	layout, err := elf.LayoutARM64(len(img.Text), len(img.RData), len(img.Data), img.StackBytes)
	if err != nil {
		return err
	}
	for _, group := range []struct {
		relocs []macho.DataReloc
		base   int
	}{{img.DataRelocs, layout.RData}, {img.MutableDataRelocs, layout.Data}} {
		for _, reloc := range group.relocs {
			err := macho.PatchARM64Address(
				img.Text, reloc.At, layout.Text, group.base+int(reloc.TargetOff), false,
			)
			if err != nil {
				return err
			}
		}
	}
	return elf.WriteARM64(path, &elf.ARM64Image{
		Text: img.Text, RData: img.RData, Data: img.Data, Symbols: img.TextSymbols,
		Base: elf.LinuxARM64BaseVaddr, Entry: img.EntryTextOff, StackBytes: img.StackBytes,
	})
}
