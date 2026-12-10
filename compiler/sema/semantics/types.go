package semantics

import (
	"fmt"
	"reflect"
	"strings"
	"tetra_language/compiler/frontend/syntax"
)

func validateGenericTypeRef(ref frontend.TypeRef, params map[string]struct{}) error {
	switch ref.Kind {
	case frontend.TypeRefNamed:
		if ref.Name == "" {
			return fmt.Errorf("missing type name")
		}
		if _, ok := params[ref.Name]; ok {
			return nil
		}
		if _, ok := canonicalBuiltinType(ref.Name); ok {
			return nil
		}
		if strings.Contains(ref.Name, ".") {
			return nil
		}
		return nil
	case frontend.TypeRefSlice, frontend.TypeRefArray, frontend.TypeRefOptional,
		frontend.TypeRefRawPointer, frontend.TypeRefVector:
		if ref.Elem == nil {
			return fmt.Errorf("%s: missing element type", frontend.FormatPos(ref.At))
		}
		return validateGenericTypeRef(*ref.Elem, params)
	case frontend.TypeRefFunction:
		for _, param := range ref.Params {
			if err := validateGenericTypeRef(param, params); err != nil {
				return err
			}
		}
		if ref.Return == nil {
			return fmt.Errorf(
				"%s: missing function return type",
				frontend.FormatPos(ref.At),
			)
		}
		if _, err := normalizeEffects(ref.Uses, ref.At); err != nil {
			return err
		}
		return validateGenericTypeRef(*ref.Return, params)
	default:
		return fmt.Errorf(
			"%s: unsupported generic type reference kind %d",
			frontend.FormatPos(ref.At),
			ref.Kind,
		)
	}
}

func genericParamTypeNames(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, genericTypeName(param.Type))
	}
	return out
}

func genericParamNames(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		out = append(out, param.Name)
	}
	return out
}

func genericParamOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		ownership := param.Ownership
		if ownership == frontend.MoveParamOwnership {
			// Templates cannot be called. An instance replaces this conservative mode.
			ownership = "consume"
		}
		out = append(out, ownership)
	}
	return out
}

func genericParamFunctionKinds(params []frontend.ParamDecl) []bool {
	out := make([]bool, 0, len(params))
	for _, param := range params {
		out = append(out, param.Type.Kind == frontend.TypeRefFunction)
	}
	return out
}

func genericParamFunctionParamTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		row := make([]string, 0, len(param.Type.Params))
		for _, p := range param.Type.Params {
			row = append(row, formatGenericTypeRef(p))
		}
		out = append(out, row)
	}
	return out
}

func genericParamFunctionOwnership(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		out = append(out, functionTypeRefParamOwnership(param.Type))
	}
	return out
}

func genericParamFunctionReturnTypes(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction || param.Type.Return == nil {
			out = append(out, "")
			continue
		}
		out = append(out, formatGenericTypeRef(*param.Type.Return))
	}
	return out
}

func genericParamFunctionThrowsTypes(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction || param.Type.Throws == nil {
			out = append(out, "")
			continue
		}
		out = append(out, formatGenericTypeRef(*param.Type.Throws))
	}
	return out
}

func genericParamFunctionEffectTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		effects, err := normalizeEffects(param.Type.Uses, param.Type.At)
		if err != nil {
			out = append(out, nil)
			continue
		}
		out = append(out, effects)
	}
	return out
}

func paramFunctionKinds(params []frontend.ParamDecl) []bool {
	out := make([]bool, 0, len(params))
	for _, param := range params {
		out = append(out, param.Type.Kind == frontend.TypeRefFunction)
	}
	return out
}

func genericParamFunctionReturnOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, "")
			continue
		}
		out = append(out, functionTypeRefReturnOwnership(param.Type))
	}
	return out
}

func paramFunctionParamTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		row := make([]string, 0, len(param.Type.Params))
		for _, p := range param.Type.Params {
			row = append(row, p.Name)
		}
		out = append(out, row)
	}
	return out
}

func paramFunctionOwnership(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		out = append(out, functionTypeRefParamOwnership(param.Type))
	}
	return out
}

func paramFunctionReturnTypes(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction || param.Type.Return == nil {
			out = append(out, "")
			continue
		}
		out = append(out, param.Type.Return.Name)
	}
	return out
}

func paramFunctionReturnOwnership(params []frontend.ParamDecl) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, "")
			continue
		}
		out = append(out, functionTypeRefReturnOwnership(param.Type))
	}
	return out
}

func paramFunctionThrowsTypes(
	params []frontend.ParamDecl,
	module string,
	imports map[string]string,
) []string {
	out := make([]string, 0, len(params))
	for _, param := range params {
		throwsType, err := functionTypeRefThrowsType(param.Type, module, imports)
		if err != nil {
			out = append(out, "")
			continue
		}
		out = append(out, throwsType)
	}
	return out
}

func paramFunctionEffectTypes(params []frontend.ParamDecl) [][]string {
	out := make([][]string, 0, len(params))
	for _, param := range params {
		if param.Type.Kind != frontend.TypeRefFunction {
			out = append(out, nil)
			continue
		}
		effects, err := normalizeEffects(param.Type.Uses, param.Type.At)
		if err != nil {
			out = append(out, nil)
			continue
		}
		out = append(out, effects)
	}
	return out
}

func throwingReturnSlots(successSlots, errorSlots int) int {
	if successSlots == 1 && errorSlots == 1 {
		// Preserve the compact v0.5 layout for existing single-slot typed errors.
		return 2
	}
	return successSlots + errorSlots + 1
}

func throwingScratchSlots(errorSlots int) int {
	if errorSlots <= 0 {
		return 0
	}
	return errorSlots
}

func formatGenericTypeRef(ref frontend.TypeRef) string {
	if name, vector := frontend.FormatVectorType(ref, formatGenericTypeRef); vector {
		return name
	}
	switch ref.Kind {
	case frontend.TypeRefSlice:
		if ref.Elem == nil {
			return "[]?"
		}
		return "[]" + formatGenericTypeRef(*ref.Elem)
	case frontend.TypeRefArray:
		if ref.Elem == nil {
			return fmt.Sprintf("[%d]?", ref.Len)
		}
		return fmt.Sprintf("[%d]%s", ref.Len, formatGenericTypeRef(*ref.Elem))
	case frontend.TypeRefOptional:
		if ref.Elem == nil {
			return "?"
		}
		return frontend.OptionalTypeName(formatGenericTypeRef(*ref.Elem))
	case frontend.TypeRefRawPointer:
		if ref.Elem == nil {
			return ref.Name + "?"
		}
		return frontend.RawPointerTypeName(ref, formatGenericTypeRef(*ref.Elem))
	case frontend.TypeRefTuple:
		items := make([]string, len(ref.TypeArgs))
		for i, item := range ref.TypeArgs {
			items[i] = formatGenericTypeRef(item)
		}
		return frontend.TupleTypeName(items)
	case frontend.TypeRefFunction:
		parts := make([]string, 0, len(ref.Params))
		for i, param := range ref.Params {
			formatted := formatGenericTypeRef(param)
			if i < len(ref.ParamOwnership) && ref.ParamOwnership[i] != "" {
				formatted = ref.ParamOwnership[i] + " " + formatted
			}
			parts = append(parts, formatted)
		}
		ret := "?"
		if ref.Return != nil {
			ret = formatGenericTypeRef(*ref.Return)
		}
		out := "fn(" + strings.Join(parts, ", ") + ") -> " + ret
		if ref.Throws != nil {
			out += " throws " + formatGenericTypeRef(*ref.Throws)
		}
		if len(ref.Uses) > 0 {
			out += " uses " + strings.Join(ref.Uses, ", ")
		}
		return out
	default:
		if len(ref.TypeArgs) > 0 {
			args := make([]string, 0, len(ref.TypeArgs))
			for _, arg := range ref.TypeArgs {
				args = append(args, formatGenericTypeRef(arg))
			}
			return ref.Name + "<" + strings.Join(args, ", ") + ">"
		}
		return ref.Name
	}
}

func validateEnumPayloadCycles(
	edges map[string]map[string]frontend.Position,
	enumModules map[string]string,
) error {
	const (
		enumVisitNew = iota
		enumVisitActive
		enumVisitDone
	)
	visitState := map[string]int{}
	var dfs func(string) error
	dfs = func(name string) error {
		visitState[name] = enumVisitActive
		for target, at := range edges[name] {
			if _, ok := enumModules[target]; !ok {
				continue
			}
			switch visitState[target] {
			case enumVisitActive:
				moduleName := enumModules[name]
				if tgt, ok := enumModules[target]; ok {
					moduleName = tgt
				}
				return fmt.Errorf(
					"%s: recursive enum payload '%s'",
					frontend.FormatPos(at),
					displayTypeName(target, moduleName),
				)
			case enumVisitDone:
				continue
			default:
				if err := dfs(target); err != nil {
					return err
				}
			}
		}
		visitState[name] = enumVisitDone
		return nil
	}
	for name := range edges {
		if visitState[name] == enumVisitNew {
			if err := dfs(name); err != nil {
				return err
			}
		}
	}
	return nil
}

func refreshCompositeSlotLayouts(types map[string]*TypeInfo) error {
	if len(types) == 0 {
		return nil
	}
	maxPasses := len(types) + 1
	for pass := 0; pass < maxPasses; pass++ {
		changed := false
		for _, info := range types {
			if info == nil {
				continue
			}
			switch info.Kind {
			case TypeOptional:
				elemInfo, ok := types[info.ElemType]
				if !ok {
					continue
				}
				slotCount := elemInfo.SlotCount + 1
				if info.SlotCount != slotCount {
					info.SlotCount = slotCount
					changed = true
				}
			case TypeStruct:
				if len(info.Fields) == 0 {
					continue
				}
				offset := 0
				fieldMap := make(map[string]FieldInfo, len(info.Fields))
				fields := make([]FieldInfo, len(info.Fields))
				for i, field := range info.Fields {
					slotCount := field.SlotCount
					if fieldInfo, ok := types[field.TypeName]; ok {
						slotCount = fieldInfo.SlotCount
					}
					if slotCount <= 0 {
						slotCount = 1
					}
					field.Offset = offset
					field.SlotCount = slotCount
					fields[i] = field
					fieldMap[field.Name] = field
					offset += slotCount
				}
				if info.SlotCount != offset || !fieldLayoutsEqual(info.Fields, fields) {
					info.SlotCount = offset
					info.Fields = fields
					info.FieldMap = fieldMap
					changed = true
				}
			case TypeEnum:
				maxPayloadSlots := 0
				for i, caseInfo := range info.EnumCases {
					totalPayloadSlots := 0
					for j, payloadType := range caseInfo.PayloadTypes {
						slotCount := 1
						if payloadInfo, ok := types[payloadType]; ok {
							slotCount = payloadInfo.SlotCount
						}
						if slotCount <= 0 {
							slotCount = 1
						}
						if j < len(caseInfo.PayloadSlots) &&
							caseInfo.PayloadSlots[j] != slotCount {
							caseInfo.PayloadSlots[j] = slotCount
							changed = true
						}
						totalPayloadSlots += slotCount
					}
					if caseInfo.SlotCount != totalPayloadSlots {
						caseInfo.SlotCount = totalPayloadSlots
						changed = true
					}
					info.EnumCases[i] = caseInfo
					info.CaseMap[caseInfo.Name] = caseInfo
					if totalPayloadSlots > maxPayloadSlots {
						maxPayloadSlots = totalPayloadSlots
					}
				}
				slotCount := 1 + maxPayloadSlots
				if info.Name == rawFreeResultTypeName {
					slotCount = 6
				}
				if info.SlotCount != slotCount {
					info.SlotCount = slotCount
					changed = true
				}
			}
		}
		if !changed {
			return nil
		}
	}
	return fmt.Errorf("recursive composite type layout is not supported")
}

func structReprOrDefault(repr string) string {
	if repr == "" {
		return frontend.StructReprDefault
	}
	return repr
}

func fieldLayoutsEqual(a, b []FieldInfo) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func collectionElementType(
	typeName string,
	types map[string]*TypeInfo,
) (string, error) {
	info, err := ensureTypeInfo(typeName, types)
	if err != nil {
		return "", err
	}
	switch info.Kind {
	case TypeStr:
		return "u8", nil
	case TypeSlice:
		return info.ElemType, nil
	case TypeArray:
		return info.ElemType, nil
	default:
		return "", fmt.Errorf(
			"for collection requires array, slice, or string, got '%s'",
			typeName,
		)
	}
}
