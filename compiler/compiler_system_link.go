package compiler

import (
	"fmt"

	"tetra_language/compiler/internal/buildlink"
	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/buildruntime/scalarrt"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/semantics"
)

func validateSystemLinkBuild(opt BuildOptions, build checkedBuildWorld) error {
	if build.checked == nil {
		return fmt.Errorf("system linking requires a checked program")
	}
	if opt.MemoryRuntimeV2 || opt.InheritedMemoryCallABIV3 ||
		opt.Runtime != RuntimeAuto || opt.RuntimeObjectPath != "" ||
		opt.TrustedRuntimeBundleID != "" ||
		opt.UnsafeTrustedRuntimeBundleManifestPathForTesting != "" ||
		len(opt.LinkObjectPaths) != 0 || build.autoMemoryRuntimeRoute != autoMemoryRuntimeNone ||
		build.checked.SurfaceApp != nil {
		return fmt.Errorf("system linking cannot combine with an authenticated Tetra runtime")
	}
	return nil
}

func linkNativeCExecutable(
	output string, native nativeBuildTarget, opt BuildOptions,
	checked *semantics.CheckedProgram, objects []*Object,
) error {
	if checked == nil || checked.MainName == "" {
		return fmt.Errorf("the system linker requires a checked Tetra main")
	}
	entryName := checked.MainName
	if err := verifyOrdinaryNativeObjects(objects); err != nil {
		return err
	}
	params, results, err := objectSymbolSlotSignature(objects, entryName)
	if err != nil {
		return err
	}
	if params != 0 || results != 1 {
		return fmt.Errorf("system linking requires a zero-argument integer Tetra entry")
	}
	objects, err = scalarrt.SelectProvider(native.triple, objects)
	if err != nil {
		return err
	}
	var entry *Object
	if opt.NoStdlib {
		entry, err = linker.LinuxRawEntryObject(native.triple, entryName)
	} else if native.triple == "linux-x64" {
		entry, err = linker.LinuxCRTEntryObject(entryName)
	} else {
		entry, err = buildCStartup(native, entryName)
	}
	if err != nil {
		return err
	}
	return buildnative.LinkSystemExecutable(output, native.triple, append(objects, entry), opt)
}

func verifyOrdinaryNativeObjects(objects []*Object) error {
	for _, obj := range objects {
		if obj == nil || obj.RequirementProfile == nil {
			return fmt.Errorf("system linking requires checked object requirements")
		}
		if obj.RequirementProfile.Requirements != 0 {
			return fmt.Errorf("module %q requires the authenticated Tetra linker", obj.Module)
		}
		if err := buildlink.RejectTrustedRuntimeOnlyRelocations(obj, obj.Module); err != nil {
			return err
		}
	}
	return nil
}

func buildCStartup(native nativeBuildTarget, name string) (*Object, error) {
	if native.codegen == nil {
		return nil, fmt.Errorf("missing native code generation for C startup")
	}
	fn := ir.IRFunc{
		Name: "__tetra_c_startup", ExportName: "main", ReturnSlots: 1,
		ExportABI: &ir.CCallABI{Return: ir.CScalarValue("i32", 4)},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: name, RetSlots: 1},
			{Kind: ir.IRReturn},
		},
	}
	entry, err := native.codegen([]ir.IRFunc{fn}, nil)
	if err != nil {
		return nil, err
	}
	entry.Target, entry.Module = native.triple, "__tetra_c_startup"
	return entry, nil
}
