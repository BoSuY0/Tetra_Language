package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/scalar"
)

// ScalarKind resolves source names to their target representation. Only the
// pointer-sized integers differ between the 32-bit and 64-bit targets.
func ScalarKind(name string, types map[string]*TypeInfo) scalar.Kind {
	switch name {
	case "isize":
		if info := types[name]; info != nil && info.Kind == TypeI32 {
			return scalar.I32
		}
		return scalar.I64
	case "usize":
		if info := types[name]; info != nil && info.Kind == TypeU32 {
			return scalar.U32
		}
		return scalar.U64
	default:
		return scalar.Lookup(name)
	}
}

func IntegerLiteralType(e *frontend.NumberExpr, types map[string]*TypeInfo) (string, error) {
	if e == nil {
		return "", fmt.Errorf("nil integer literal")
	}
	name, label := integerLiteralName(e.Literal.Suffix)
	kind := ScalarKind(name, types)
	if !kind.Integer() {
		return "", fmt.Errorf("%s: integer literal has invalid scalar suffix %d",
			frontend.FormatPos(e.At), e.Literal.Suffix)
	}
	if e.Literal.MagnitudeU64 > kind.MaxInteger() {
		return "", fmt.Errorf("%s: integer literal %s exceeds %s range 0..%d",
			frontend.FormatPos(e.At), e.Literal.CanonicalSpelling(), label, kind.MaxInteger())
	}
	return name, nil
}

func integerLiteralName(suffix frontend.IntegerLiteralSuffixV1) (name, label string) {
	if suffix == frontend.IntegerLiteralSuffixNone {
		return "i32", "Int"
	}
	return suffix.String(), suffix.String()
}

// MinimumIntegerLiteral recognizes the one signed value that can be written
// with a leading minus but whose positive magnitude is out of range.
func MinimumIntegerLiteral(e *frontend.NumberExpr, types map[string]*TypeInfo) (string, bool) {
	name, _ := integerLiteralName(e.Literal.Suffix)
	minimum := ScalarKind(name, types).MinSignedMagnitude()
	return name, minimum != 0 && minimum == e.Literal.MagnitudeU64
}

func FloatLiteralType(e *frontend.FloatExpr) string {
	if e.F32 {
		return "f32"
	}
	return "f64"
}

func checkScalarCast(e *frontend.CallExpr, types map[string]*TypeInfo,
	module string, imports map[string]string, check func(frontend.Expr) (string, error),
) (string, error) {
	if len(e.Args) != 1 || len(e.TypeArgs) != 1 {
		return "", fmt.Errorf("%s: cast requires an operand and a destination", frontend.FormatPos(e.At))
	}
	source, err := check(e.Args[0])
	if err != nil {
		return "", err
	}
	target, err := resolveTypeName(&e.TypeArgs[0], module, imports)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(target, dynamicTypePrefix) {
		info := types[target]
		if info == nil || info.Dynamic == nil {
			return "", fmt.Errorf("%s: unknown protocol '%s'", frontend.FormatPos(e.At), target)
		}
		if err := ensureTypeVisible(target, info, module, e.At); err != nil {
			return "", err
		}
		return target, checkDynamicCast(source, info, e.At, types)
	}
	if isRawAddress(source) || isRawAddress(target) {
		if pointerCastAllowed(source, target, types) {
			_, err := ensureTypeInfo(target, types)
			return target, err
		}
		return "", fmt.Errorf("%s: invalid pointer cast from '%s' to '%s'",
			frontend.FormatPos(e.At), source, target)
	}
	from, to := ScalarKind(source, types), ScalarKind(target, types)
	if from == scalar.Invalid || to == scalar.Invalid ||
		from == scalar.Char && to.Float() || from.Float() && to == scalar.Char {
		return "", fmt.Errorf("%s: cannot cast '%s' to '%s'",
			frontend.FormatPos(e.At), source, target)
	}
	return target, nil
}

func scalarUnaryType(op frontend.TokenType, name string, pos frontend.Position) (string, error) {
	kind := ScalarKind(name, nil)
	switch op {
	case frontend.TokenMinus:
		switch {
		case kind.Signed() || kind.Float():
			return name, nil
		case name == "u32" || name == "u64" || name == "usize":
			return "", fmt.Errorf("%s: unary '-' is not defined for %s", frontend.FormatPos(pos), name)
		case isInt32Like(name):
			return "i32", nil
		default:
			return "", fmt.Errorf("%s: unary '-' expects a signed number", frontend.FormatPos(pos))
		}
	case frontend.TokenTilde:
		if kind.Integer() {
			return name, nil
		}
		return "", fmt.Errorf("%s: unary '~' expects an integer", frontend.FormatPos(pos))
	case frontend.TokenBang:
		if isConditionType(name) {
			return "bool", nil
		}
		return "", fmt.Errorf("%s: unary '!' expects bool or i32/u8", frontend.FormatPos(pos))
	}
	return "", fmt.Errorf("%s: unsupported unary operator", frontend.FormatPos(pos))
}

func scalarBitwiseType(
	op frontend.TokenType, left, right string, pos frontend.Position,
) (string, bool, error) {
	switch op {
	case frontend.TokenAmp, frontend.TokenPipe, frontend.TokenCaret,
		frontend.TokenShiftLeft, frontend.TokenShiftRight:
	default:
		return "", false, nil
	}
	shift := op == frontend.TokenShiftLeft || op == frontend.TokenShiftRight
	lkind, rkind := ScalarKind(left, nil), ScalarKind(right, nil)
	if !lkind.Integer() || !rkind.Integer() || !shift && left != right {
		return "", true, fmt.Errorf("%s: '%s' requires integer operands%s",
			frontend.FormatPos(pos), frontend.TokenName(op), bitwiseWidthRequirement(shift))
	}
	return left, true, nil
}

func bitwiseWidthRequirement(shift bool) string {
	if shift {
		return ""
	}
	return " of the same type"
}

// ScalarIntrinsic returns the arity and, for a byte swap, the required width.
func ScalarIntrinsic(name string) (arity, width int, ok bool) {
	switch strings.TrimPrefix(name, "core.") {
	case "clz", "ctz", "popcnt":
		return 1, 0, true
	case "rotl", "rotr":
		return 2, 0, true
	case "pack_bits":
		return 4, 0, true
	case "bswap16":
		return 1, 16, true
	case "bswap32":
		return 1, 32, true
	case "bswap64":
		return 1, 64, true
	}
	return 0, 0, false
}

func isScalarIntrinsicSource(
	name string, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	funcs map[string]FuncSig, module string, imports map[string]string, pos frontend.Position,
) bool {
	if _, _, ok := ScalarIntrinsic(name); !ok {
		return false
	}
	if strings.HasPrefix(name, "core.") {
		return imports["core"] == ""
	}
	if _, ok := locals[name]; ok {
		return false
	}
	if _, ok := globals[name]; ok {
		return false
	}
	resolved, err := resolveKnownCallName(name, funcs, module, imports, pos)
	_, defined := funcs[resolved]
	return err != nil || !defined
}

func checkScalarIntrinsic(e *frontend.CallExpr, types map[string]*TypeInfo,
	check func(frontend.Expr) (string, error),
) (string, error) {
	arity, width, _ := ScalarIntrinsic(e.Name)
	if len(e.Args) != arity || len(e.TypeArgs) != 0 {
		return "", fmt.Errorf("%s: %s expects %d value arguments and no type arguments",
			frontend.FormatPos(e.At), e.Name, arity)
	}
	for _, label := range e.ArgLabels {
		if label != "" {
			return "", fmt.Errorf("%s: %s does not take argument labels", frontend.FormatPos(e.At), e.Name)
		}
	}
	if strings.TrimPrefix(e.Name, "core.") == "pack_bits" {
		return checkBitPack(e, types, check)
	}
	var result string
	for i, arg := range e.Args {
		name, err := check(arg)
		if err != nil {
			return "", err
		}
		kind := ScalarKind(name, types)
		if !kind.Integer() {
			return "", fmt.Errorf(
				"%s: %s expects an integer argument", frontend.FormatPos(arg.Pos()), e.Name,
			)
		}
		if i == 0 {
			if width != 0 && kind.Bits() != width {
				return "", fmt.Errorf(
					"%s: %s expects a %d-bit argument", frontend.FormatPos(arg.Pos()), e.Name, width,
				)
			}
			result = name
		}
	}
	return result, nil
}
