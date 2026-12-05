package semantics

import (
	"fmt"
	"math"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

// LiteralStorageType gives the storage type for a scalar collection element.
// Bool collections use the same four-byte stride as their legacy index ops.
func LiteralStorageType(elem string) string {
	if elem == "bool" {
		return "i32"
	}
	return elem
}

func compileConstantTable(
	call *frontend.CallExpr, expected string, values map[string]globalConstValue,
	types map[string]*TypeInfo,
) (string, *model.ConstantTable, error) {
	count, elem, annotated := literalArrayElem(expected)
	if !annotated {
		if expected != "" || len(call.Args) == 0 {
			return "", nil, fmt.Errorf("%s: constant table needs an array or slice type",
				frontend.FormatPos(call.At))
		}
		var ok bool
		elem, ok = constantElementType(call.Args[0], values, types)
		if !ok {
			return "", nil, fmt.Errorf("%s: cannot infer constant table element type",
				frontend.FormatPos(call.Args[0].Pos()))
		}
		expected = fmt.Sprintf("[%d]%s", len(call.Args), elem)
	}
	if annotated && count >= 0 && count != len(call.Args) {
		return "", nil, fmt.Errorf("%s: constant array has %d elements, expected %d",
			frontend.FormatPos(call.At), len(call.Args), count)
	}
	layout, err := LayoutOf(LiteralStorageType(elem), types)
	badLayout := err != nil || layout.Size == 0 || layout.Size > 8
	if badLayout || len(call.Args) > math.MaxInt32/layout.Size {
		return "", nil, fmt.Errorf("%s: unsupported constant table layout for '%s'",
			frontend.FormatPos(call.At), elem)
	}
	data := make([]byte, len(call.Args)*layout.Size)
	for index, arg := range call.Args {
		bits, ok := constantTableElement(arg, elem, values, types)
		if !ok {
			return "", nil, fmt.Errorf(
				"%s: table element is not a constant of type '%s'", frontend.FormatPos(arg.Pos()), elem,
			)
		}
		for byteIndex := 0; byteIndex < layout.Size; byteIndex++ {
			data[index*layout.Size+byteIndex] = byte(bits >> (8 * byteIndex))
		}
	}
	if _, err := ensureTypeInfo(expected, types); err != nil {
		return "", nil, err
	}
	return expected, &model.ConstantTable{Bytes: data, Count: len(call.Args)}, nil
}

func constantElementType(
	expr frontend.Expr, values map[string]globalConstValue, types map[string]*TypeInfo,
) (string, bool) {
	switch e := expr.(type) {
	case *frontend.FloatExpr:
		return FloatLiteralType(e), true
	case *frontend.NumberExpr:
		name, err := IntegerLiteralType(e, types)
		return name, err == nil
	case *frontend.CharExpr:
		return "char", true
	default:
		return inferGlobalConstExprType(expr, values)
	}
}

func constantTableElement(
	expr frontend.Expr, expected string, values map[string]globalConstValue,
	types map[string]*TypeInfo,
) (uint64, bool) {
	if expected == "bool" {
		value, ok := evalGlobalConstBool(expr, values)
		if value {
			return 1, ok
		}
		return 0, ok
	}
	kind := ScalarKind(expected, types)
	switch e := expr.(type) {
	case *frontend.FloatExpr:
		applyTypeExpectation(e, expected)
		return e.Bits, FloatLiteralType(e) == expected
	case *frontend.CharExpr:
		return uint64(e.Value), expected == "char"
	case *frontend.NumberExpr:
		name, err := IntegerLiteralType(e, types)
		return e.Literal.MagnitudeU64, kind.Integer() &&
			(e.Literal.Suffix == frontend.IntegerLiteralSuffixNone || err == nil && name == expected) &&
			e.Literal.MagnitudeU64 <= kind.MaxInteger()
	}
	value, ok := evalGlobalConstI32(expr, values)
	if !ok || !kind.Integer() {
		return 0, false
	}
	if value < 0 {
		fits := kind.Signed() && uint64(-int64(value)) <= kind.MinSignedMagnitude()
		return uint64(int64(value)), fits
	}
	return uint64(value), uint64(value) <= kind.MaxInteger()
}
