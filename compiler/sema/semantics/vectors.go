package semantics

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
)

func vectorTypeParts(name string) (lanes int, element string, ok bool) {
	args, ok := strings.CutPrefix(name, "simd<")
	if !ok || !strings.HasSuffix(args, ">") {
		return 0, "", false
	}
	args = strings.TrimSuffix(args, ">")
	comma := strings.LastIndexByte(args, ',')
	if comma <= 0 {
		return 0, "", false
	}
	lanes, err := strconv.Atoi(args[comma+1:])
	return lanes, args[:comma], err == nil
}

func vectorLaneKind(name string) scalar.Kind {
	switch name {
	case "i8", "u8", "i16", "u16", "i32", "u32", "i64", "u64", "f32", "f64":
		return scalar.Lookup(name)
	default:
		return scalar.Invalid
	}
}

func resolveVectorType(
	ref *frontend.TypeRef, module string, imports map[string]string,
) (string, error) {
	if ref.Len < 1 || ref.Len > frontend.MaxVectorLanes {
		return "", fmt.Errorf("%s: vector lane count must be from 1 to %d",
			frontend.FormatPos(ref.At), frontend.MaxVectorLanes)
	}
	elem, err := resolveTypeName(ref.Elem, module, imports)
	if err != nil {
		return "", err
	}
	if vectorLaneKind(elem) == scalar.Invalid {
		return "", fmt.Errorf("%s: vector lane type '%s' must be a fixed-width number",
			frontend.FormatPos(ref.At), elem)
	}
	return frontend.CanonicalVectorTypeName(elem, ref.Len), nil
}

// CheckedVectorTypeName returns the type key for a checked source reference.
// Its lane is a resolved fixed-width number and cannot depend on a module.
func CheckedVectorTypeName(ref frontend.TypeRef) (string, error) {
	return resolveVectorType(&ref, "", nil)
}

func installVector(name string, types map[string]*TypeInfo) (*TypeInfo, bool, error) {
	lanes, elem, vector := vectorTypeParts(name)
	if !vector {
		return nil, false, nil
	}
	if lanes < 1 || lanes > frontend.MaxVectorLanes || vectorLaneKind(elem) == scalar.Invalid ||
		name != frontend.CanonicalVectorTypeName(elem, lanes) {
		return nil, true, fmt.Errorf("invalid vector type '%s'", name)
	}
	fields := make([]FieldInfo, lanes)
	for lane := range fields {
		name := strconv.Itoa(lane)
		if lane < len("xyzw") {
			name = "xyzw"[lane : lane+1]
		}
		fields[lane] = FieldInfo{Name: name, TypeName: elem, SlotCount: 1}
	}
	info := makeStructTypeInfo(name, fields)
	info.Vector, info.ElemType = true, elem
	types[name] = info
	return info, true, nil
}

func checkedVectorLiteral(
	call *frontend.CallExpr, types map[string]*TypeInfo, module string, imports map[string]string,
	check func(frontend.Expr) (string, error),
) (name string, handled bool, err error) {
	name = call.ResolvedType
	switch call.Name {
	case frontend.VectorLiteralCall:
		if len(call.TypeArgs) != 1 || call.TypeArgs[0].Kind != frontend.TypeRefVector {
			return "", true, fmt.Errorf("%s: missing vector type", frontend.FormatPos(call.At))
		}
		name, err = resolveVectorType(&call.TypeArgs[0], module, imports)
		if err != nil {
			return "", true, err
		}
	case frontend.ArrayLiteralCall:
		if _, _, vector := vectorTypeParts(name); !vector {
			return "", false, nil
		}
	default:
		return "", false, nil
	}
	info, err := ensureTypeInfo(name, types)
	if err != nil {
		return "", true, err
	}
	if len(call.Args) != info.SlotCount {
		return "", true, fmt.Errorf("%s: vector literal has %d lanes, expected %d",
			frontend.FormatPos(call.At), len(call.Args), info.SlotCount)
	}
	if slices.ContainsFunc(call.ArgLabels, func(label string) bool { return label != "" }) {
		return "", true, fmt.Errorf("%s: vector lanes do not use labels", frontend.FormatPos(call.At))
	}
	for _, lane := range call.Args {
		applyVectorLaneExpectation(lane, info.ElemType)
		actual, err := check(lane)
		if err != nil {
			return "", true, err
		}
		if actual != info.ElemType {
			return "", true, fmt.Errorf("%s: vector lane has type %s, expected %s",
				frontend.FormatPos(lane.Pos()), actual, info.ElemType)
		}
	}
	call.ResolvedType = name
	return name, true, nil
}

func applyVectorLaneExpectation(expr frontend.Expr, elem string) {
	if value, ok := expr.(*frontend.NumberExpr); ok &&
		value.Literal.Suffix == frontend.IntegerLiteralSuffixNone {
		switch elem {
		case "u8":
			value.Literal.Suffix = frontend.IntegerLiteralSuffixU8
		case "u16":
			value.Literal.Suffix = frontend.IntegerLiteralSuffixU16
		}
	}
	applyTypeExpectation(expr, elem)
}

func vectorBinaryType(
	op frontend.TokenType, left, right string, at frontend.Position,
) (string, bool, error) {
	_, elem, lvec := vectorTypeParts(left)
	_, _, rvec := vectorTypeParts(right)
	if !lvec && !rvec {
		return "", false, nil
	}
	if left != right {
		return "", true, fmt.Errorf("%s: vector operands must have the same type: '%s' and '%s'",
			frontend.FormatPos(at), left, right)
	}
	switch op {
	case frontend.TokenPlus, frontend.TokenMinus, frontend.TokenStar, frontend.TokenSlash:
		return left, true, nil
	case frontend.TokenPercent, frontend.TokenAmp, frontend.TokenPipe, frontend.TokenCaret,
		frontend.TokenShiftLeft, frontend.TokenShiftRight:
		if vectorLaneKind(elem).Integer() {
			return left, true, nil
		}
	}
	return "", true, fmt.Errorf("%s: operator '%s' is not defined for '%s'",
		frontend.FormatPos(at), frontend.TokenName(op), left)
}
