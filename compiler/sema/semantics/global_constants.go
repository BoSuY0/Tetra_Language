package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
)

type globalConstValue struct {
	TypeName string
	I32      int32
	Bool     bool
}

func inferGlobalConstExprType(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (string, bool) {
	if _, ok := evalGlobalConstBool(expr, values); ok {
		return "bool", true
	}
	if _, ok := evalGlobalConstI32(expr, values); ok {
		return "i32", true
	}
	return "", false
}

func validateGlobalConstExpr(
	expr frontend.Expr,
	values map[string]globalConstValue,
) error {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		if _, ok := values[e.Name]; !ok {
			return fmt.Errorf(
				"%s: unknown constant '%s' in global const expression",
				frontend.FormatPos(e.At),
				e.Name,
			)
		}
	case *frontend.UnaryExpr:
		if err := validateGlobalConstExpr(e.X, values); err != nil {
			return err
		}
		if _, ok, overflow := evalGlobalConstI32Wide(e, values); ok && overflow {
			return fmt.Errorf("%s: overflow in global const expression", frontend.FormatPos(e.At))
		}
	case *frontend.BinaryExpr:
		if err := validateGlobalConstExpr(e.Left, values); err != nil {
			return err
		}
		if err := validateGlobalConstExpr(e.Right, values); err != nil {
			return err
		}
		switch e.Op {
		case frontend.TokenSlash, frontend.TokenPercent:
			right, ok := evalGlobalConstI32(e.Right, values)
			if ok && right == 0 {
				if e.Op == frontend.TokenSlash {
					return fmt.Errorf("%s: division by zero in global const expression", frontend.FormatPos(e.At))
				}
				return fmt.Errorf("%s: modulo by zero in global const expression", frontend.FormatPos(e.At))
			}
		}
		if _, ok, overflow := evalGlobalConstI32Wide(e, values); ok && overflow {
			return fmt.Errorf("%s: overflow in global const expression", frontend.FormatPos(e.At))
		}
	}
	return nil
}

func evalGlobalConstI32(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (int32, bool) {
	v, ok, overflow := evalGlobalConstI32Wide(expr, values)
	if !ok || overflow {
		return 0, false
	}
	return int32(v), true
}

func evalGlobalConstI32Wide(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (int64, bool, bool) {
	switch e := expr.(type) {
	case *frontend.NumberExpr:
		if e.Literal.Suffix != frontend.IntegerLiteralSuffixNone {
			return 0, false, false
		}
		if e.Literal.MagnitudeU64 > uint64(maxConstI32) {
			return 0, true, true
		}
		return int64(e.Literal.MagnitudeU64), true, false
	case *frontend.IdentExpr:
		v, ok := values[e.Name]
		if !ok || !isGlobalIntLikeType(v.TypeName) {
			return 0, false, false
		}
		return int64(v.I32), true, false
	case *frontend.UnaryExpr:
		if e.Op == frontend.TokenTilde {
			value, ok, overflow := evalGlobalConstI32Wide(e.X, values)
			return int64(^int32(value)), ok, overflow
		}
		if e.Op != frontend.TokenMinus {
			return 0, false, false
		}
		if literal, ok := e.X.(*frontend.NumberExpr); ok &&
			literal.Literal.Suffix == frontend.IntegerLiteralSuffixNone &&
			literal.Literal.MagnitudeU64 == uint64(maxConstI32)+1 {
			return minConstI32, true, false
		}
		v, ok, overflow := evalGlobalConstI32Wide(e.X, values)
		if !ok || overflow {
			return 0, ok, overflow
		}
		return checkedConstI32(-v)
	case *frontend.BinaryExpr:
		left, ok, overflow := evalGlobalConstI32Wide(e.Left, values)
		if !ok || overflow {
			return 0, ok, overflow
		}
		right, ok, overflow := evalGlobalConstI32Wide(e.Right, values)
		if !ok || overflow {
			return 0, ok, overflow
		}
		switch e.Op {
		case frontend.TokenPlus:
			return checkedConstI32(left + right)
		case frontend.TokenMinus:
			return checkedConstI32(left - right)
		case frontend.TokenStar:
			return checkedConstI32(left * right)
		case frontend.TokenSlash:
			if right == 0 {
				return 0, false, false
			}
			return checkedConstI32(left / right)
		case frontend.TokenPercent:
			if right == 0 {
				return 0, false, false
			}
			return checkedConstI32(left % right)
		case frontend.TokenAmp:
			return left & right, true, false
		case frontend.TokenPipe:
			return left | right, true, false
		case frontend.TokenCaret:
			return left ^ right, true, false
		case frontend.TokenShiftLeft, frontend.TokenShiftRight:
			if right < 0 || right >= 32 {
				return 0, false, false
			}
			if e.Op == frontend.TokenShiftLeft {
				return int64(int32(left) << uint(right)), true, false
			}
			return int64(int32(left) >> uint(right)), true, false
		default:
			return 0, false, false
		}
	default:
		return 0, false, false
	}
}

func isSupportedGlobalScalarType(name string) bool {
	switch name {
	case "i32",
		"bool",
		"ptr",
		"fnptr",
		"str",
		"u8",
		"u16",
		"c_int",
		"c_uint",
		"task.error":
		return true
	default:
		return isSupportedSliceGlobalType(name) ||
			isSupportedOptionalPtrGlobalType(name) ||
			isSupportedOptionalSliceGlobalType(name)
	}
}

func isSupportedGlobalType(
	name string,
	types map[string]*TypeInfo,
	canonical bool,
) bool {
	if isSupportedGlobalScalarType(name) {
		return true
	}
	if isSupportedOptionalAggregateGlobalType(name, types) {
		return true
	}
	return isSupportedZeroedAggregateGlobalType(
		name,
		types,
		map[string]bool{},
		canonical,
	)
}

func isSupportedOptionalAggregateGlobalType(
	name string,
	types map[string]*TypeInfo,
) bool {
	elem, ok := optionalElemName(name)
	if !ok {
		return false
	}
	if isSupportedGlobalScalarType(elem) {
		return false
	}
	return isSupportedZeroedAggregateGlobalType(elem, types, map[string]bool{}, false)
}

func isSupportedZeroedAggregateGlobalType(
	name string,
	types map[string]*TypeInfo,
	visiting map[string]bool,
	canonical bool,
) bool {
	if _, elem, ok := parseArrayTypeName(name); ok {
		if _, admissible := ScalarRecordArrayLayout(elem, types); admissible {
			return true
		}
		return isSupportedGlobalScalarType(elem) || canonical &&
			(FutureResultName(elem) != "" ||
				isSupportedZeroedAggregateGlobalType(elem, types, visiting, true))
	}
	if visiting[name] {
		return false
	}
	info, ok := types[name]
	if !ok {
		return false
	}
	visiting[name] = true
	defer delete(visiting, name)
	switch info.Kind {
	case TypeArray:
		return isSupportedGlobalScalarType(info.ElemType) || canonical &&
			isSupportedZeroedAggregateGlobalType(info.ElemType, types, visiting, true)
	case TypeSlice:
		return canonical && ownedAllocationSliceType(info.Name)
	case TypeStruct:
		for _, field := range info.Fields {
			if field.FunctionTypeValue {
				return false
			}
			if isSupportedGlobalScalarType(field.TypeName) {
				continue
			}
			if !isSupportedZeroedAggregateGlobalType(
				field.TypeName,
				types,
				visiting,
				canonical,
			) {
				return false
			}
		}
		return true
	case TypeEnum:
		for _, enumCase := range info.EnumCases {
			for i, payloadType := range enumCase.PayloadTypes {
				if i < len(enumCase.PayloadFunctionTypes) &&
					enumCase.PayloadFunctionTypes[i] {
					return false
				}
				if isSupportedGlobalScalarType(payloadType) {
					continue
				}
				if !isSupportedZeroedAggregateGlobalType(
					payloadType,
					types,
					visiting,
					canonical,
				) {
					return false
				}
			}
		}
		return true
	default:
		return false
	}
}

func collectGlobalArrayBackings(
	typeName string,
	offset int,
	types map[string]*TypeInfo,
	visiting map[string]bool,
) []GlobalArrayBackingInfo {
	info, ok := types[typeName]
	if !ok || info == nil {
		return nil
	}
	switch info.Kind {
	case TypeArray:
		return []GlobalArrayBackingInfo{{
			HeaderOffset: offset,
			ElemType:     info.ElemType,
			Len:          info.ArrayLen,
		}}
	case TypeStruct:
		if visiting[typeName] {
			return nil
		}
		visiting[typeName] = true
		defer delete(visiting, typeName)
		var out []GlobalArrayBackingInfo
		for _, field := range info.Fields {
			out = append(
				out,
				collectGlobalArrayBackings(
					field.TypeName,
					offset+field.Offset,
					types,
					visiting,
				)...)
		}
		return out
	default:
		return nil
	}
}

func isSupportedOptionalSliceGlobalType(name string) bool {
	elem, ok := optionalElemName(name)
	if !ok {
		return false
	}
	sliceElem, ok := sliceElemName(elem)
	if !ok {
		return false
	}
	return isSupportedGlobalSliceElemType(sliceElem)
}

func isSupportedOptionalPtrGlobalType(name string) bool {
	elem, ok := optionalElemName(name)
	return ok && elem == "ptr"
}

func isSupportedSliceGlobalType(name string) bool {
	sliceElem, ok := sliceElemName(name)
	if !ok {
		return false
	}
	return isSupportedGlobalSliceElemType(sliceElem)
}

func isSupportedGlobalSliceElemType(sliceElem string) bool {
	switch sliceElem {
	case "i32", "u8", "u16", "c_int", "c_uint", "bool",
		"usize", "isize", "size_t", "ssize_t", "native_int", "native_uint", "c_long", "c_ulong":
		return true
	default:
		return false
	}
}

func isGlobalIntLikeType(name string) bool {
	switch name {
	case "i32", "u8", "u16", "c_int", "c_uint", "task.error",
		"usize", "isize", "size_t", "ssize_t", "native_int", "native_uint", "c_long", "c_ulong":
		return true
	default:
		return false
	}
}

func validateGlobalIntLikeRange(
	typeName, globalName, kind string,
	pos frontend.Position,
	v int32,
) error {
	switch typeName {
	case "u8":
		if v < 0 || v > 255 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be within 0..255 for type u8",
				frontend.FormatPos(pos),
				kind,
				globalName,
			)
		}
	case "u16":
		if v < 0 || v > 65535 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be within 0..65535 for type u16",
				frontend.FormatPos(pos),
				kind,
				globalName,
			)
		}
	case "c_uint":
		if v < 0 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be non-negative for type c_uint",
				frontend.FormatPos(pos),
				kind,
				globalName,
			)
		}
	case "usize", "size_t", "native_uint", "c_ulong":
		if v < 0 {
			return fmt.Errorf(
				"%s: global %s '%s' initializer must be non-negative for type %s",
				frontend.FormatPos(pos),
				kind,
				globalName,
				typeName,
			)
		}
	}
	return nil
}

func evalGlobalConstBool(
	expr frontend.Expr,
	values map[string]globalConstValue,
) (bool, bool) {
	switch e := expr.(type) {
	case *frontend.BoolLitExpr:
		return e.Value, true
	case *frontend.IdentExpr:
		v, ok := values[e.Name]
		if !ok || v.TypeName != "bool" {
			return false, false
		}
		return v.Bool, true
	case *frontend.UnaryExpr:
		if e.Op != frontend.TokenBang {
			return false, false
		}
		v, ok := evalGlobalConstBool(e.X, values)
		if !ok {
			return false, false
		}
		return !v, true
	case *frontend.BinaryExpr:
		switch e.Op {
		case frontend.TokenAmpAmp:
			left, ok := evalGlobalConstBool(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstBool(e.Right, values)
			if !ok {
				return false, false
			}
			return left && right, true
		case frontend.TokenPipePipe:
			left, ok := evalGlobalConstBool(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstBool(e.Right, values)
			if !ok {
				return false, false
			}
			return left || right, true
		case frontend.TokenEqEq, frontend.TokenBangEq:
			if left, ok := evalGlobalConstI32(e.Left, values); ok {
				right, ok := evalGlobalConstI32(e.Right, values)
				if !ok {
					return false, false
				}
				if e.Op == frontend.TokenEqEq {
					return left == right, true
				}
				return left != right, true
			}
			left, ok := evalGlobalConstBool(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstBool(e.Right, values)
			if !ok {
				return false, false
			}
			if e.Op == frontend.TokenEqEq {
				return left == right, true
			}
			return left != right, true
		case frontend.TokenLess, frontend.TokenLessEq, frontend.TokenGreater, frontend.TokenGreaterEq:
			left, ok := evalGlobalConstI32(e.Left, values)
			if !ok {
				return false, false
			}
			right, ok := evalGlobalConstI32(e.Right, values)
			if !ok {
				return false, false
			}
			switch e.Op {
			case frontend.TokenLess:
				return left < right, true
			case frontend.TokenLessEq:
				return left <= right, true
			case frontend.TokenGreater:
				return left > right, true
			case frontend.TokenGreaterEq:
				return left >= right, true
			}
		}
	}
	return false, false
}

func evaluateActorStateInitializer(expr frontend.Expr) (string, int32, bool) {
	if v, ok := evalGlobalConstI32(expr, nil); ok {
		return "i32", v, true
	}
	if v, ok := evalGlobalConstBool(expr, nil); ok {
		if v {
			return "bool", 1, true
		}
		return "bool", 0, true
	}
	return "", 0, false
}

func evaluateTypedActorStateInitializerV2(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
) ([]int32, bool) {
	info := types[typeName]
	if info == nil || expr == nil {
		return nil, false
	}
	if isSupportedActorStateScalarType(typeName) {
		initType, value, ok := evaluateActorStateInitializer(expr)
		if !ok || !typesCompatible(typeName, initType) {
			return nil, false
		}
		return []int32{value}, true
	}
	switch info.Kind {
	case TypeStruct:
		literal, ok := expr.(*frontend.StructLitExpr)
		if !ok {
			return nil, false
		}
		literalName := literal.Type.Name
		if literalName != typeName &&
			!strings.HasSuffix(typeName, "."+literalName) &&
			!strings.HasSuffix(literalName, "."+typeName) {
			return nil, false
		}
		values := make(map[string]frontend.Expr, len(literal.Fields))
		for _, field := range literal.Fields {
			if _, duplicate := values[field.Name]; duplicate {
				return nil, false
			}
			values[field.Name] = field.Value
		}
		if len(values) != len(info.Fields) {
			return nil, false
		}
		out := make([]int32, 0, info.SlotCount)
		for _, field := range info.Fields {
			value, exists := values[field.Name]
			if !exists {
				return nil, false
			}
			slots, ok := evaluateTypedActorStateInitializerV2(
				value,
				field.TypeName,
				types,
			)
			if !ok || len(slots) != field.SlotCount {
				return nil, false
			}
			out = append(out, slots...)
		}
		return out, true
	case TypeOptional:
		out := make([]int32, info.SlotCount)
		if _, none := expr.(*frontend.NoneLitExpr); none {
			return out, true
		}
		payload, ok := evaluateTypedActorStateInitializerV2(
			expr,
			info.ElemType,
			types,
		)
		if !ok || len(payload)+1 > len(out) {
			return nil, false
		}
		out[0] = 1
		copy(out[1:], payload)
		return out, true
	case TypeEnum:
		caseName := ""
		arguments := []frontend.Expr(nil)
		switch value := expr.(type) {
		case *frontend.FieldAccessExpr:
			caseName = value.Field
		case *frontend.CallExpr:
			parts := strings.Split(value.Name, ".")
			if len(parts) < 2 {
				return nil, false
			}
			caseName = parts[len(parts)-1]
			arguments = value.Args
		default:
			return nil, false
		}
		caseInfo, ok := info.CaseMap[caseName]
		if !ok || len(arguments) != len(caseInfo.PayloadTypes) {
			return nil, false
		}
		out := make([]int32, info.SlotCount)
		out[0] = caseInfo.Ordinal
		offset := 1
		for index, payloadType := range caseInfo.PayloadTypes {
			payload, ok := evaluateTypedActorStateInitializerV2(
				arguments[index],
				payloadType,
				types,
			)
			if !ok || offset+len(payload) > len(out) {
				return nil, false
			}
			copy(out[offset:], payload)
			offset += len(payload)
		}
		return out, true
	default:
		return nil, false
	}
}
