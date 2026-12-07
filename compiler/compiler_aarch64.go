package compiler

import (
	"fmt"
	"maps"
	"slices"

	"tetra_language/compiler/internal/backend/arm64"
	"tetra_language/compiler/internal/buildwasm"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/macho"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

func buildARM64(
	input, output string, target ctarget.Target, opt BuildOptions,
) (*BuildStats, error) {
	if opt.Freestanding && target.OS == ctarget.OSLinux {
		target, _ = ctarget.Parse("aarch64-freestanding")
	}
	if err := checkARM64Options(target, opt); err != nil {
		return nil, err
	}
	world, err := loadWorldForBuild(input, opt)
	if err != nil {
		return nil, err
	}
	checked, err := semantics.CheckWorldOpt(world,
		semanticsCheckOptionsForTarget(!opt.InterfaceOnly, target.Triple))
	if err != nil {
		return nil, err
	}
	if opt.InterfaceOnly {
		return interfaceOnlyBuildStats(world), nil
	}
	if err := rejectInterfaceModulesForCodegen(world); err != nil {
		return nil, err
	}
	for _, file := range world.Files {
		if len(file.GlobalAssembly) != 0 {
			return nil, fmt.Errorf("ARM64 supports constrained inline asm; global_asm is unavailable")
		}
	}
	state, err := buildMemoryStateForTarget(checked, target.Triple, opt)
	if err != nil {
		return nil, err
	}
	lowered, err := lowerMemoryStateForBuild(checked, state, target.Triple, opt, nil)
	if err != nil {
		return nil, err
	}
	reachable, err := releaseExecutableFunctionNames(lowered.Program, checked, opt)
	if err != nil {
		return nil, err
	}
	stats := &BuildStats{}
	var funcs []ir.IRFunc
	var globals [][]byte
	abi := make(map[string]arm64.Signature)
	for _, module := range slices.Sorted(maps.Keys(world.ByModule)) {
		members, err := lowered.ModuleFuncs(module)
		if err != nil {
			return nil, err
		}
		if reachable != nil {
			members = filterReleaseReachableFunctions(members, reachable)
		}
		if err := validateTargetAtomicIR(members, target); err != nil {
			return nil, err
		}
		if target.OS == ctarget.OSFreestanding {
			if err := validateFreestandingIR(members, nil); err != nil {
				return nil, err
			}
		}
		for _, fn := range members {
			if fn.Driver.NeedsELFLayout() {
				return nil, fmt.Errorf("ARM64 driver layout attributes are unavailable in %q", fn.Name)
			}
			abi[fn.Name] = arm64Signature(fn, checked)
		}
		funcs = append(funcs, buildwasm.RelocateGlobalSlots(members, len(globals))...)
		globals = append(globals, checked.GlobalDataByModule[module]...)
		stats.LoweredModules = append(stats.LoweredModules, module)
		stats.CompiledModules = append(stats.CompiledModules, module)
	}
	image, err := arm64.Codegen(funcs, globals, checked.MainName, arm64.Config{
		Target: target.Triple, Signatures: abi,
		Level: opt.Optimization.Effective(opt.ReleaseOptimize),
	})
	if err != nil {
		return nil, err
	}
	if target.OS == ctarget.OSMacOS {
		err = macho.WriteMachO64MacOSARM64(output, &image.MachOImage)
	} else {
		err = writeARM64ELF(output, image, target.OS == ctarget.OSFreestanding)
	}
	if err != nil {
		return nil, err
	}
	applyBuildSourceProvenance(stats, world)
	return stats, nil
}

func checkARM64Options(target ctarget.Target, opt BuildOptions) error {
	switch {
	case opt.Emit != EmitExe:
		return fmt.Errorf("%s supports executable output", target.Triple)
	case opt.UsesSystemLinker() || opt.LinkerScript != "" || len(opt.LinkObjectPaths) != 0:
		return fmt.Errorf("%s does not support external link inputs", target.Triple)
	case opt.Runtime != RuntimeAuto || opt.MemoryRuntimeV2 || opt.OwnedAllocDropLowering ||
		opt.MemoryRuntimePolicy == MemoryRuntimeV2 || opt.PhysicalOwnerTokenABI ||
		opt.InheritedMemoryCallABIV3 || opt.RuntimeObjectPath != "" ||
		opt.TrustedRuntimeBundleID != "" || opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "":
		return fmt.Errorf("%s has no linked memory or actor runtime", target.Triple)
	case opt.EmitRuntimeHeapTelemetry || opt.DebugInfo || opt.IslandsDebug:
		return fmt.Errorf("%s does not support runtime instrumentation or debug info", target.Triple)
	case opt.KernelReturnThunk || opt.NoSSE || opt.CodeModel != "" ||
		opt.Freestanding && target.OS != ctarget.OSFreestanding:
		return fmt.Errorf("%s does not support these freestanding options", target.Triple)
	}
	return nil
}

func arm64Signature(fn ir.IRFunc, checked *semantics.CheckedProgram) arm64.Signature {
	sig := checked.FuncSigs[fn.Name]
	var out arm64.Signature
	for _, param := range sig.ParamTypes {
		info := checked.Types[param]
		if info == nil || info.SlotCount == 0 {
			continue
		}
		out.Params = append(out.Params, semantics.ScalarKind(param, checked.Types))
		for i := 1; i < info.SlotCount; i++ {
			out.Params = append(out.Params, 0)
		}
	}
	if fn.ReturnSlots == 1 {
		out.Result = semantics.ScalarKind(sig.ReturnType, checked.Types)
	}
	return out
}

func writeARM64ELF(output string, img *arm64.Image, boot bool) error {
	if len(img.ImportRelocs) != 0 {
		return fmt.Errorf("static ARM64 ELF cannot bind dynamic imports")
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
			if err := macho.PatchARM64Address(
				img.Text, reloc.At, layout.Text, group.base+int(reloc.TargetOff), false,
			); err != nil {
				return err
			}
		}
	}
	base := uint64(elf.LinuxARM64BaseVaddr)
	if boot {
		base = elf.QEMUVirtARM64BaseVaddr
		if err := macho.PatchARM64Address(
			img.Text, img.StackReloc, layout.Text, layout.StackTop, false,
		); err != nil {
			return err
		}
	}
	return elf.WriteARM64(output, &elf.ARM64Image{
		Text: img.Text, RData: img.RData, Data: img.Data, Symbols: img.TextSymbols,
		Base: base, Entry: img.EntryTextOff, StackBytes: img.StackBytes,
	})
}
