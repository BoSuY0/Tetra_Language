package driver

import (
	"sort"
	"tetra_language/compiler/codegen/backend/linux_x64"
	"tetra_language/compiler/codegen/backend/linux_x86"
	"tetra_language/compiler/codegen/backend/macos_x64"
	"tetra_language/compiler/codegen/backend/windows_x64"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/surfaceassets"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/link/format/macho"
	"tetra_language/compiler/link/format/pe"
	"tetra_language/compiler/link/linker"
	"tetra_language/compiler/sema/semantics"
)

type Program = frontend.Program

type FileAST = frontend.FileAST

type CheckedProgram = semantics.CheckedProgram

type StaticSurfaceAppConvention = semantics.StaticSurfaceAppConvention

type IRProgram = ir.IRProgram

type IRFunc = ir.IRFunc

type PLIRProgram = plir.Program

type UILoweredBundle = lower.UILoweredBundle

type UIToolkitBundle = lower.UIToolkitBundle

type Object = tobj.Object

type Symbol = tobj.Symbol

type Reloc = tobj.Reloc

type RelocKind = tobj.RelocKind

type World = module.World

type WorldOptions = module.LoadOptions

type ModuleRoot = module.ModuleRoot

type CheckOptions = semantics.CheckOptions

const (
	RelocCallRel32      = tobj.RelocCallRel32
	RelocIATDisp32      = tobj.RelocIATDisp32
	RelocRDataDisp32    = tobj.RelocRDataDisp32
	RelocDataDisp32     = tobj.RelocDataDisp32
	RelocFuncAddrDisp32 = tobj.RelocFuncAddrDisp32
	RelocDataAbs32      = tobj.RelocDataAbs32
	RelocFuncAddrAbs32  = tobj.RelocFuncAddrAbs32
)

func Parse(src []byte) (*Program, error) {
	entryledger.Unrecordable("Parse", "AST output is not replayable")
	return frontend.Parse(src)
}

func ParseFile(src []byte, filename string) (*FileAST, error) {
	entryledger.Unrecordable("ParseFile", "AST output is not replayable")
	return frontend.ParseFile(src, filename)
}

// CompileSurfaceSVGPathBlob converts the bounded, geometry-only Surface SVG
// subset into the canonical runtime-free PathBlob representation. Runtime
// targets consume the blob and never parse XML/SVG themselves.
func CompileSurfaceSVGPathBlob(src []byte) ([]byte, error) {
	entryledger.Unrecordable("CompileSurfaceSVGPathBlob", "entry replay is not implemented")
	return surfaceassets.CompileSVGPathBlob(src, surfaceassets.DefaultSVGPathLimits())
}

func NormalizeFlowForMigration(src []byte, filename string) ([]byte, error) {
	entryledger.Unrecordable("NormalizeFlowForMigration", "entry replay is not implemented")
	return frontend.NormalizeFlowForMigration(src, filename)
}

func LoadWorld(entryPath string) (*World, error) {
	entryledger.Unrecordable("LoadWorld", "world input closure is not recorded")
	return module.LoadWorld(entryPath)
}

func LoadWorldOpt(entryPath string, opt WorldOptions) (*World, error) {
	entryledger.Unrecordable("LoadWorldOpt", "world input closure is not recorded")
	return module.LoadWorldOpt(entryPath, opt)
}

// Check validates a single already-parsed source program.
// Boundary: this API does not resolve filesystem modules/import graphs; use
// LoadWorld + CheckWorld for cross-module checking.
func Check(prog *Program) (*CheckedProgram, error) {
	entryledger.Unrecordable("Check", "checked program input is not replayable")
	return semantics.Check(prog)
}

// CheckWorld validates a module graph loaded from filesystem sources.
func CheckWorld(world *World) (*CheckedProgram, error) {
	entryledger.Unrecordable("CheckWorld", "world input is not replayable")
	return semantics.CheckWorld(world)
}

func CheckWorldOpt(world *World, opt CheckOptions) (*CheckedProgram, error) {
	entryledger.Unrecordable("CheckWorldOpt", "world input is not replayable")
	return semantics.CheckWorldOpt(world, opt)
}

func Lower(checked *CheckedProgram) (*IRProgram, error) {
	entryledger.Unrecordable("Lower", "checked program input is not replayable")
	return lowerCheckedWithPlan(checked, publicReleaseLoweringOptions())
}

// LowerForTodex leaves owners and host calls in their logical form. The caller
// must lift this form into verified TSIR before it can select an executable ABI.
func LowerForTodex(checked *CheckedProgram) (*IRProgram, error) {
	opt := publicReleaseLoweringOptions()
	opt.PortableTodex = true
	return lowerCheckedWithPlan(checked, opt)
}

func lowerCheckedWithPlan(checked *CheckedProgram, opt lower.Options) (*IRProgram, error) {
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		AllocPlan: allocationPlanOptionsForTarget(""),
	})
	if err != nil {
		return nil, err
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		opt,
	)
	if err != nil {
		return nil, err
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		return nil, err
	}
	return result.Program, nil
}

func BuildPLIR(checked *CheckedProgram) (*PLIRProgram, error) {
	entryledger.Unrecordable("BuildPLIR", "checked program input is not replayable")
	prog, err := plir.FromCheckedProgram(checked)
	if err != nil {
		return nil, err
	}
	if err := plir.VerifyProgram(prog); err != nil {
		return nil, err
	}
	return prog, nil
}

func FormatPLIR(prog *PLIRProgram) string {
	entryledger.Unrecordable("FormatPLIR", "PLIR input is not replayable")
	return plir.FormatText(prog)
}

func LowerModule(checked *CheckedProgram, module string) ([]IRFunc, error) {
	entryledger.Unrecordable("LowerModule", "checked program input is not replayable")
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		AllocPlan: allocationPlanOptionsForTarget(""),
	})
	if err != nil {
		return nil, err
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		publicReleaseLoweringOptions(),
	)
	if err != nil {
		return nil, err
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		return nil, err
	}
	return result.ModuleFuncs(module)
}

func LowerModules(checked *CheckedProgram) (map[string][]IRFunc, error) {
	entryledger.Unrecordable("LowerModules", "checked program input is not replayable")
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		AllocPlan: allocationPlanOptionsForTarget(""),
	})
	if err != nil {
		return nil, err
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		publicReleaseLoweringOptions(),
	)
	if err != nil {
		return nil, err
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		return nil, err
	}
	moduleNames := make([]string, 0, len(checked.Funcs))
	seen := map[string]bool{}
	for _, fn := range checked.Funcs {
		if seen[fn.Module] {
			continue
		}
		seen[fn.Module] = true
		moduleNames = append(moduleNames, fn.Module)
	}
	sort.Strings(moduleNames)
	modules := make(map[string][]IRFunc, len(moduleNames))
	for _, module := range moduleNames {
		funcs, err := result.ModuleFuncs(module)
		if err != nil {
			return nil, err
		}
		modules[module] = funcs
	}
	return modules, nil
}

func publicReleaseLoweringOptions() lower.Options {
	return lower.Options{CanonicalReleaseLowering: true}
}

func LowerUI(checked *CheckedProgram) (*UILoweredBundle, error) {
	entryledger.Unrecordable("LowerUI", "checked program input is not replayable")
	return lower.LowerUI(checked)
}

func LowerUIToolkit(bundle *UILoweredBundle) (*UIToolkitBundle, error) {
	entryledger.Unrecordable("LowerUIToolkit", "UI bundle input is not replayable")
	return lower.LowerUIToolkit(bundle)
}

func VerifyIRProgram(prog *IRProgram) error {
	entryledger.Unrecordable("VerifyIRProgram", "IR input is not replayable")
	return lower.VerifyProgram(prog)
}

func VerifyIRFunc(fn IRFunc) error {
	entryledger.Unrecordable("VerifyIRFunc", "IR input is not replayable")
	return lower.VerifyFunc(fn)
}

func CodegenObjectLinuxX64(funcs []IRFunc) (*Object, error) {
	entryledger.Unrecordable("CodegenObjectLinuxX64", "IR input is not replayable")
	if err := verifyIRFuncs(funcs); err != nil {
		return nil, err
	}
	return linux_x64.CodegenObjectLinuxX64(funcs)
}

func CodegenObjectLinuxX86(funcs []IRFunc) (*Object, error) {
	entryledger.Unrecordable("CodegenObjectLinuxX86", "IR input is not replayable")
	if err := verifyIRFuncs(funcs); err != nil {
		return nil, err
	}
	return linux_x86.CodegenObjectLinuxX86(funcs)
}

func CodegenObjectWindowsX64(funcs []IRFunc) (*Object, error) {
	entryledger.Unrecordable("CodegenObjectWindowsX64", "IR input is not replayable")
	if err := verifyIRFuncs(funcs); err != nil {
		return nil, err
	}
	return windows_x64.CodegenObjectWindowsX64(funcs)
}

func CodegenObjectMacOSX64(funcs []IRFunc) (*Object, error) {
	entryledger.Unrecordable("CodegenObjectMacOSX64", "IR input is not replayable")
	if err := verifyIRFuncs(funcs); err != nil {
		return nil, err
	}
	return macos_x64.CodegenObjectMacOSX64(funcs)
}

func verifyIRFuncs(funcs []IRFunc) error {
	for _, fn := range funcs {
		if err := lower.VerifyFunc(fn); err != nil {
			return err
		}
	}
	return nil
}

func LinkLinuxX64(objects []*Object, mainName string) (*elf.Image, error) {
	entryledger.Unrecordable("LinkLinuxX64", "object inputs are not replayable")
	return linker.LinkLinuxX64(objects, mainName)
}

func LinkLinuxX32(objects []*Object, mainName string) (*elf.Image, error) {
	entryledger.Unrecordable("LinkLinuxX32", "object inputs are not replayable")
	return linker.LinkLinuxX32(objects, mainName)
}

func LinkLinuxX86(objects []*Object, mainName string) (*elf.Image, error) {
	entryledger.Unrecordable("LinkLinuxX86", "object inputs are not replayable")
	return linker.LinkLinuxX86(objects, mainName)
}

func LinkWindowsX64(objects []*Object, mainName string) (*pe.PEImage, error) {
	entryledger.Unrecordable("LinkWindowsX64", "object inputs are not replayable")
	return linker.LinkWindowsX64(objects, mainName)
}

func LinkMacOSX64(objects []*Object, mainName string) (*macho.MachOImage, error) {
	entryledger.Unrecordable("LinkMacOSX64", "object inputs are not replayable")
	return linker.LinkMacOSX64(objects, mainName)
}

func WriteELF64LinuxX64(path string, img *elf.Image) error {
	entryledger.Unrecordable("WriteELF64LinuxX64", "image input is not replayable")
	return elf.WriteELF64LinuxX64(path, img)
}

func WriteELF32LinuxX32(path string, img *elf.Image) error {
	entryledger.Unrecordable("WriteELF32LinuxX32", "image input is not replayable")
	return elf.WriteELF32LinuxX32(path, img)
}

func WriteELF32LinuxX86(path string, img *elf.Image) error {
	entryledger.Unrecordable("WriteELF32LinuxX86", "image input is not replayable")
	return elf.WriteELF32LinuxX86(path, img)
}

func WritePE64WindowsX64(path string, img *pe.PEImage) error {
	entryledger.Unrecordable("WritePE64WindowsX64", "image input is not replayable")
	return pe.WritePE64WindowsX64(path, img)
}

func WriteMachO64MacOSX64(path string, img *macho.MachOImage) error {
	entryledger.Unrecordable("WriteMachO64MacOSX64", "image input is not replayable")
	return macho.WriteMachO64MacOSX64(path, img)
}

func ReadObject(path string) (*Object, error) {
	entryledger.Unrecordable("ReadObject", "object bytes are not recorded")
	return tobj.ReadObject(path)
}

func WriteObject(path string, obj *Object) error {
	entryledger.Unrecordable("WriteObject", "object input is not replayable")
	return tobj.WriteObject(path, obj)
}
