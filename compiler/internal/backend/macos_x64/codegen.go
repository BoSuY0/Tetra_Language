package macos_x64

import (
	"tetra_language/compiler/internal/backend/islandv2"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64core"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
)

func CodegenObjectMacOSX64(funcs []ir.IRFunc) (*tobj.Object, error) {
	return CodegenObjectMacOSX64WithOptions(funcs, x64.CodegenOptions{})
}

func CodegenObjectMacOSX64WithOptions(
	funcs []ir.IRFunc,
	opt x64.CodegenOptions,
) (*tobj.Object, error) {
	return CodegenObjectMacOSX64WithOptionsAndDataPrefix(funcs, nil, opt)
}

func CodegenObjectMacOSX64WithOptionsAndDataPrefix(
	funcs []ir.IRFunc,
	dataPrefix [][]byte,
	opt x64.CodegenOptions,
) (*tobj.Object, error) {
	if err := islandv2.ValidateCodegenTarget("macos-x64", funcs); err != nil {
		return nil, err
	}
	for _, fn := range funcs {
		if err := ir.RejectSynchronousAsyncFallbackV1("macos-x64", fn); err != nil {
			return nil, err
		}
	}
	obj, err := x64obj.BuildObjectWithDataPrefix(
		funcs,
		dataPrefix,
		x64core.NewEmitFunc(x64abi.MacSysV(), funcs),
		opt,
		x64obj.Options{
			CollectImports: false,
		},
	)
	if err != nil {
		return nil, err
	}
	obj.Target = "macos-x64"
	profile, err := tobj.DeriveObjectRequirementsV1(obj.Target, funcs)
	if err != nil {
		return nil, err
	}
	obj.RequirementProfile = &profile
	return obj, nil
}
