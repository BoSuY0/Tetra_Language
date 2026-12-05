package semantics

import (
	"fmt"
	"reflect"
	"strings"
	"tetra_language/compiler/internal/frontend"
)

// TODO(Phase 2): Replace this Surface renderer export exception with the
// standard C ABI and the same signature checks as other C exports.
func compilerOwnedSurfaceLaneRawExportV1(
	moduleName string,
	fn *frontend.FuncDecl,
	paramTypes []string,
	paramSlots int,
	returnType string,
	returnSlots int,
	effects []string,
) (bool, error) {
	if moduleName != "lib.core.surface_renderer" || fn == nil {
		return false, nil
	}
	switch fn.ExportName {
	case "tetra_surface_raster_tile_v1",
		"tetra_surface_effect_tile_v1",
		"tetra_surface_composite_tile_v1":
		// Continue below. These are the only raw external Surface lane entries.
	default:
		return false, nil
	}

	wantParamTypes := []string{"i32", "ptr", "i32", "i32", "ptr"}
	wantEffects := []string{"capability", "mem"}
	exact := paramSlots == 5 &&
		reflect.DeepEqual(paramTypes, wantParamTypes) &&
		returnType == "i32" &&
		returnSlots == 1 &&
		!fn.Async &&
		!fn.HasThrows &&
		fn.ReturnOwnership == "" &&
		reflect.DeepEqual(effects, wantEffects)
	if exact {
		for _, param := range fn.Params {
			if param.Ownership != "" {
				exact = false
				break
			}
		}
	}
	if !exact {
		return false, fmt.Errorf(
			("compiler-owned Surface lane raw export must use the exact five-slot " +
				"signature (i32, ptr, i32, i32, ptr) -> i32 uses capability, mem"),
		)
	}
	return true, nil
}

func validateExportedConsentTokenABISignature(
	_ string,
	fn *frontend.FuncDecl,
	paramTypes map[string]string,
	returnType string,
	types map[string]*TypeInfo,
) error {
	if fn == nil || fn.ExportName == "" {
		return nil
	}
	for _, param := range fn.Params {
		paramType := paramTypes[param.Name]
		if isForgeableConsentTokenType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque move-only consent token '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if exposure, ok := exportedConsentTokenABIExposureForType(paramType, types); ok {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose %s '%s' through parameter '%s' type '%s'",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
				param.Name,
				paramType,
			)
		}
	}
	if isForgeableConsentTokenType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque move-only consent token '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if exposure, ok := exportedConsentTokenABIExposureForType(returnType, types); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose %s '%s' through return type '%s'",
			fn.Name,
			exposure.Kind,
			exposure.TypeName,
			returnType,
		)
	}
	return nil
}

func validateExportedThrowingABISignature(
	_ string,
	fn *frontend.FuncDecl,
	throwsType string,
) error {
	if fn == nil || fn.ExportName == "" || strings.TrimSpace(throwsType) == "" {
		return nil
	}
	return effectDiagnosticf(
		fn.Throws.At,
		("exported function '%s' cannot throw typed error '%s'; " +
			"export a non-throwing wrapper with an explicit result type"),
		fn.Name,
		throwsType,
	)
}

func exportedConsentTokenABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	return exportedConsentTokenABIExposureForTypeVisiting(
		strings.TrimSpace(typeName),
		types,
		map[string]bool{},
	)
}

func exportedConsentTokenABIExposureForTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	if isForgeableConsentTokenType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque move-only consent token",
			TypeName: typeName,
		}, true
	}
	if elem, ok := optionalElemName(typeName); ok {
		return exportedConsentTokenABIExposureForTypeVisiting(elem, types, visiting)
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return exportedConsentTokenABIExposureForTypeVisiting(elem, types, visiting)
	}
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if exposure, ok := exportedConsentTokenABIExposureForTypeVisiting(
				field.TypeName,
				types,
				visiting,
			); ok {
				return exposure, true
			}
		}
	case TypeEnum:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if exposure, ok := exportedConsentTokenABIExposureForTypeVisiting(
					payload,
					types,
					visiting,
				); ok {
					return exposure, true
				}
			}
		}
	case TypeArray, TypeOptional:
		return exportedConsentTokenABIExposureForTypeVisiting(
			info.ElemType,
			types,
			visiting,
		)
	}
	return exportedOpaqueABIExposure{}, false
}

func isInternalRuntimeABIExport(module string, fn *frontend.FuncDecl) bool {
	if fn == nil || !strings.HasPrefix(fn.ExportName, "__tetra_") {
		return false
	}
	return module == "__rt" || strings.HasPrefix(module, "__rt.")
}

type exportedOpaqueABIExposure struct {
	Kind     string
	TypeName string
}

func exportedOpaqueABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
	allowRuntimeHandles bool,
) (exportedOpaqueABIExposure, bool) {
	return exportedOpaqueABIExposureForTypeVisiting(
		strings.TrimSpace(typeName),
		types,
		allowRuntimeHandles,
		map[string]bool{},
	)
}

func exportedDefaultStructABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	return exportedDefaultStructABIExposureForTypeVisiting(
		strings.TrimSpace(typeName),
		types,
		map[string]bool{},
	)
}

func exportedDefaultStructABIExposureForTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	if elem, ok := optionalElemName(typeName); ok {
		return exportedDefaultStructABIExposureForTypeVisiting(elem, types, visiting)
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return exportedDefaultStructABIExposureForTypeVisiting(elem, types, visiting)
	}
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStruct:
		if info.Repr != frontend.StructReprC {
			return exportedOpaqueABIExposure{
				Kind:     "default-layout struct",
				TypeName: info.Name,
			}, true
		}
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if exposure, ok := exportedDefaultStructABIExposureForTypeVisiting(
				field.TypeName,
				types,
				visiting,
			); ok {
				return exposure, true
			}
		}
	case TypeArray, TypeOptional:
		return exportedDefaultStructABIExposureForTypeVisiting(
			info.ElemType,
			types,
			visiting,
		)
	}
	return exportedOpaqueABIExposure{}, false
}

func exportedOpaqueABIExposureForTypeVisiting(
	typeName string,
	types map[string]*TypeInfo,
	allowRuntimeHandles bool,
	visiting map[string]bool,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	if isMemoryRawReleaseType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque raw Memory owner",
			TypeName: typeName,
		}, true
	}
	if isOpaqueCapabilityTokenType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque capability token",
			TypeName: typeName,
		}, true
	}
	if isOpaqueIslandHandleType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque island handle",
			TypeName: typeName,
		}, true
	}
	if isFunctionTypedABIValueType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "function-typed value",
			TypeName: typeName,
		}, true
	}
	if exposure, ok := exportedRawViewABIExposureForType(typeName, types); ok {
		return exposure, true
	}
	if !allowRuntimeHandles {
		if exposure, ok := exportedBoolABIExposureForType(typeName, types); ok {
			return exposure, true
		}
	}
	if !allowRuntimeHandles && isOpaqueRuntimeHandleType(typeName) {
		return exportedOpaqueABIExposure{
			Kind:     "opaque runtime handle",
			TypeName: typeName,
		}, true
	}
	if elem, ok := optionalElemName(typeName); ok {
		if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
			elem,
			types,
			allowRuntimeHandles,
			visiting,
		); ok {
			return exposure, true
		}
		return exportedOpaqueABIExposure{
			Kind:     "forgeable optional presence tag",
			TypeName: typeName,
		}, true
	}
	if _, elem, ok := parseArrayTypeName(typeName); ok {
		return exportedOpaqueABIExposureForTypeVisiting(
			elem,
			types,
			allowRuntimeHandles,
			visiting,
		)
	}
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStruct:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, field := range info.Fields {
			if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
				field.TypeName,
				types,
				allowRuntimeHandles,
				visiting,
			); ok {
				return exposure, true
			}
		}
	case TypeEnum:
		if visiting[typeName] {
			return exportedOpaqueABIExposure{}, false
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		for _, enumCase := range info.EnumCases {
			for _, payload := range enumCase.PayloadTypes {
				if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
					payload,
					types,
					allowRuntimeHandles,
					visiting,
				); ok {
					return exposure, true
				}
			}
		}
		return exportedOpaqueABIExposure{
			Kind:     "forgeable enum discriminant",
			TypeName: info.Name,
		}, true
	case TypeArray:
		return exportedOpaqueABIExposureForTypeVisiting(
			info.ElemType,
			types,
			allowRuntimeHandles,
			visiting,
		)
	case TypeOptional:
		if exposure, ok := exportedOpaqueABIExposureForTypeVisiting(
			info.ElemType,
			types,
			allowRuntimeHandles,
			visiting,
		); ok {
			return exposure, true
		}
		return exportedOpaqueABIExposure{
			Kind:     "forgeable optional presence tag",
			TypeName: info.Name,
		}, true
	}
	return exportedOpaqueABIExposure{}, false
}

func isOpaqueIslandHandleType(typeName string) bool {
	return strings.TrimSpace(typeName) == "island"
}

func isForgeableConsentTokenType(typeName string) bool {
	return strings.TrimSpace(typeName) == "consent.token"
}

func isFunctionTypedABIValueType(typeName string) bool {
	return strings.TrimSpace(typeName) == "fnptr"
}

func exportedBoolABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	info, ok := types[typeName]
	if !ok || info.Kind != TypeBool {
		return exportedOpaqueABIExposure{}, false
	}
	return exportedOpaqueABIExposure{
		Kind:     "unnormalized bool",
		TypeName: info.Name,
	}, true
}

func exportedRawViewABIExposureForType(
	typeName string,
	types map[string]*TypeInfo,
) (exportedOpaqueABIExposure, bool) {
	typeName = strings.TrimSpace(typeName)
	info, ok := types[typeName]
	if !ok {
		return exportedOpaqueABIExposure{}, false
	}
	switch info.Kind {
	case TypeStr:
		return exportedOpaqueABIExposure{
			Kind:     "raw string view",
			TypeName: info.Name,
		}, true
	case TypeSlice:
		return exportedOpaqueABIExposure{
			Kind:     "raw slice view",
			TypeName: info.Name,
		}, true
	case TypeArray:
		return exportedOpaqueABIExposure{
			Kind:     "raw fixed-array view",
			TypeName: info.Name,
		}, true
	default:
		return exportedOpaqueABIExposure{}, false
	}
}

func isOpaqueCapabilityTokenType(typeName string) bool {
	switch strings.TrimSpace(typeName) {
	case "cap.io", "cap.mem":
		return true
	default:
		return false
	}
}

func isOpaqueRuntimeHandleType(typeName string) bool {
	switch strings.TrimSpace(typeName) {
	case "actor", "task.group", "task.i32":
		return true
	default:
		return false
	}
}

func validateExportedOpaqueABISignature(
	module string,
	fn *frontend.FuncDecl,
	paramTypes map[string]string,
	returnType string,
	types map[string]*TypeInfo,
) error {
	if fn == nil || fn.ExportName == "" {
		return nil
	}
	allowRuntimeHandles := isInternalRuntimeABIExport(module, fn)
	for _, param := range fn.Params {
		paramType := paramTypes[param.Name]
		if param.Ownership != "" {
			return effectDiagnosticf(
				param.At,
				("exported function '%s' cannot expose ownership marker '%s' " +
					"on parameter '%s'; export a plain FFI-safe wrapper"),
				fn.Name,
				param.Ownership,
				param.Name,
			)
		}
		if isOpaqueCapabilityTokenType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque capability token '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if isOpaqueIslandHandleType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque island handle '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if isFunctionTypedABIValueType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose function-typed value '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if !allowRuntimeHandles {
			if exposure, ok := exportedBoolABIExposureForType(paramType, types); ok {
				return effectDiagnosticf(
					param.At,
					"exported function '%s' cannot expose %s '%s' in parameter '%s'",
					fn.Name,
					exposure.Kind,
					exposure.TypeName,
					param.Name,
				)
			}
		}
		if exposure, ok := exportedRawViewABIExposureForType(paramType, types); ok {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose %s '%s' in parameter '%s'",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
				param.Name,
			)
		}
		if !allowRuntimeHandles && isOpaqueRuntimeHandleType(paramType) {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose opaque runtime handle '%s' in parameter '%s'",
				fn.Name,
				paramType,
				param.Name,
			)
		}
		if exposure, ok := exportedOpaqueABIExposureForType(paramType, types, allowRuntimeHandles); ok {
			return effectDiagnosticf(
				param.At,
				"exported function '%s' cannot expose %s '%s' through parameter '%s' type '%s'",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
				param.Name,
				paramType,
			)
		}
	}
	if isOpaqueCapabilityTokenType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque capability token '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if isOpaqueIslandHandleType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque island handle '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if isFunctionTypedABIValueType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose function-typed value '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if !allowRuntimeHandles {
		if exposure, ok := exportedBoolABIExposureForType(returnType, types); ok {
			return effectDiagnosticf(
				fn.ReturnType.At,
				"exported function '%s' cannot expose %s '%s' in return type",
				fn.Name,
				exposure.Kind,
				exposure.TypeName,
			)
		}
	}
	if exposure, ok := exportedRawViewABIExposureForType(returnType, types); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose %s '%s' in return type",
			fn.Name,
			exposure.Kind,
			exposure.TypeName,
		)
	}
	if !allowRuntimeHandles && isOpaqueRuntimeHandleType(returnType) {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose opaque runtime handle '%s' in return type",
			fn.Name,
			returnType,
		)
	}
	if exposure, ok := exportedOpaqueABIExposureForType(returnType, types, allowRuntimeHandles); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			"exported function '%s' cannot expose %s '%s' through return type '%s'",
			fn.Name,
			exposure.Kind,
			exposure.TypeName,
			returnType,
		)
	}
	for _, param := range fn.Params {
		paramType := paramTypes[param.Name]
		if exposure, ok := exportedDefaultStructABIExposureForType(paramType, types); ok {
			return effectDiagnosticf(
				param.At,
				("exported function '%s' parameter '%s' type '%s' requires " +
					"explicit repr(C); default Tetra layout is compiler-owned " +
					"and has no public ABI"),
				fn.Name,
				param.Name,
				exposure.TypeName,
			)
		}
	}
	if exposure, ok := exportedDefaultStructABIExposureForType(returnType, types); ok {
		return effectDiagnosticf(
			fn.ReturnType.At,
			("exported function '%s' return type '%s' requires explicit " +
				"repr(C); default Tetra layout is compiler-owned and has no " +
				"public ABI"),
			fn.Name,
			exposure.TypeName,
		)
	}
	return nil
}
