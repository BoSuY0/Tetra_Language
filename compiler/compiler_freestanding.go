package compiler

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/backend/linux_x64"
	"tetra_language/compiler/internal/backend/linux_x86"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/opt"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

// A freestanding image uses the native object pipeline. It never enters
// executable startup, scalar runtime selection, or runtime object linking.
func buildFreestanding(
	input, output string, tgt ctarget.Target, opt BuildOptions,
) (*BuildStats, error) {
	switch tgt.Triple {
	case "linux-x64":
		tgt, _ = ctarget.Parse("x86_64-freestanding")
	case "linux-x86":
		tgt, _ = ctarget.Parse("i386-freestanding")
	case "x86_64-freestanding", "i386-freestanding":
	default:
		return nil, fmt.Errorf("--freestanding requires an x86 ELF target, got %s", tgt.Triple)
	}
	switch opt.CodeModel {
	case "", "small":
	case "kernel", "large":
		if tgt.Arch != ctarget.ArchX64 {
			return nil, fmt.Errorf("--code-model=%s requires x86-64", opt.CodeModel)
		}
	default:
		return nil, fmt.Errorf("unknown code model %q; expected small, kernel, or large", opt.CodeModel)
	}
	if opt.Emit != EmitExe && opt.Emit != EmitNativeObject && opt.Emit != EmitBinary {
		return nil, fmt.Errorf("freestanding builds support --emit exe, obj, or bin")
	}
	if opt.KernelReturnThunk && (opt.CodeModel != "kernel" || opt.Emit != EmitNativeObject) {
		return nil, fmt.Errorf("--kernel-return-thunk requires --code-model=kernel and --emit obj")
	}
	if opt.Runtime != RuntimeAuto || opt.MemoryRuntimeV2 || opt.OwnedAllocDropLowering ||
		opt.RuntimeObjectPath != "" || opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		opt.EmitRuntimeHeapTelemetry || opt.IslandsDebug || len(opt.LinkObjectPaths) != 0 {
		return nil, fmt.Errorf("freestanding builds cannot link or instrument a Tetra runtime")
	}
	if opt.DebugInfo {
		return nil, fmt.Errorf("freestanding ELF debug info is not supported")
	}
	opt.NoSSE = opt.NoSSE || opt.CodeModel == "kernel"
	opt.NoRedZone = true
	world, err := loadWorldForBuild(input, opt)
	if err != nil {
		return nil, err
	}
	checked, err := semantics.CheckWorldOpt(world, semanticsCheckOptionsForTarget(false, tgt.Triple))
	if err != nil {
		return nil, err
	}
	if err := semantics.CheckInterruptSignatures(checked); err != nil {
		return nil, err
	}
	if opt.InterfaceOnly {
		return interfaceOnlyBuildStats(world), nil
	}
	if err := rejectInterfaceModulesForCodegen(world); err != nil {
		return nil, err
	}
	state, err := buildMemoryStateForTarget(checked, tgt.Triple, opt)
	if err != nil {
		return nil, err
	}
	lowered, err := lowerMemoryStateForBuild(checked, state, tgt.Triple, opt, nil)
	if err != nil {
		return nil, err
	}
	cg := nativeCodegenOptionsForTarget(tgt, opt)
	cg.DisableMachinePaths = true
	cg.DisableSmallHeap = true
	cg.Freestanding = true
	cg.LargeCodeModel = opt.CodeModel == "large"
	cg.KernelCodeModel = opt.CodeModel == "kernel"
	cg.KernelReturnThunk = opt.KernelReturnThunk
	codegen := linux_x64.CodegenObjectLinuxX64WithOptionsAndDataPrefix
	if tgt.Arch == ctarget.ArchX86 {
		codegen = linux_x86.CodegenObjectLinuxX86WithOptionsAndDataPrefix
	}
	var modules []string
	for name := range world.ByModule {
		modules = append(modules, name)
	}
	slices.Sort(modules)
	stats := &BuildStats{}
	var objects []*Object
	program := ir.IRProgram{MainIndex: -1}
	ends := make([]int, len(modules))
	interrupts := make(map[string]bool)
	always := make(map[string]bool)
	for i, module := range modules {
		funcs, err := lowered.ModuleFuncs(module)
		if err != nil {
			return nil, err
		}
		for _, fn := range funcs {
			if fn.Driver.Interrupt {
				interrupts[fn.Name] = true
				interrupts[fn.ExportName] = true
			}
			if fn.Driver.Inline == "always" {
				always[fn.Name] = true
			}
		}
		program.Funcs = append(program.Funcs, funcs...)
		ends[i] = len(program.Funcs)
	}
	if len(always) != 0 {
		if err := inlineFreestanding(&program, always); err != nil {
			return nil, err
		}
	}
	checkCode := opt
	checkCode.NoSSE = opt.NoSSE || len(interrupts) != 0
	start := 0
	for i, module := range modules {
		funcs := program.Funcs[start:ends[i]]
		start = ends[i]
		if len(funcs) == 0 {
			continue
		}
		if err := validateTargetAtomicIR(funcs, tgt); err != nil {
			return nil, err
		}
		if err := validateFreestandingIR(funcs, interrupts); err != nil {
			return nil, err
		}
		obj, err := codegen(funcs, checked.GlobalDataByModule[module], cg)
		if err != nil {
			return nil, err
		}
		err = buildnative.ValidateFreestandingCode(obj.Code, tgt.RegisterWidthBits, checkCode)
		if err != nil {
			return nil, fmt.Errorf("module %s: %w", module, err)
		}
		if err := applyDriverLayout(obj, module, funcs, world, checked); err != nil {
			return nil, err
		}
		obj.Module, obj.Target = module, tgt.Triple
		objects = append(objects, obj)
		stats.CompiledModules = append(stats.CompiledModules, module)
		stats.LoweredModules = append(stats.LoweredModules, module)
	}
	if err := verifyOrdinaryNativeObjects(objects); err != nil {
		return nil, err
	}
	var assembly []string
	for _, file := range world.Files {
		assembly = append(assembly, file.GlobalAssembly...)
	}
	if err := buildnative.WriteFreestanding(output, tgt, opt, objects, assembly); err != nil {
		return nil, err
	}
	applyBuildSourceProvenance(stats, world)
	return stats, nil
}

func inlineFreestanding(program *ir.IRProgram, always map[string]bool) error {
	if _, err := (opt.Manager{}).RunWithOptions(
		program, opt.Options{OmitDumps: true}, opt.InlineSmallPurePass(),
	); err != nil {
		return err
	}
	for _, fn := range program.Funcs {
		for _, i := range fn.Instrs {
			if i.Kind == ir.IRCall && i.CABI == nil && always[i.Name] {
				return fmt.Errorf("%s: cannot satisfy @inline(always) at call to %s", fn.Name, i.Name)
			}
		}
	}
	return nil
}

func validateFreestandingIR(funcs []ir.IRFunc, interrupts map[string]bool) error {
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			switch instr.Kind {
			case ir.IRCall:
				if interrupts[instr.Name] {
					return fmt.Errorf("%s: an interrupt handler cannot be called directly", fn.Name)
				}
			case ir.IRWrite, ir.IRAllocBytes, ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
				ir.IRIslandNew, ir.IRReleaseAllocation, ir.IRCollectionMakeV1:
				return fmt.Errorf(
					"%s: freestanding code cannot use the default allocator or OS runtime", fn.Name,
				)
			}
		}
	}
	return nil
}
