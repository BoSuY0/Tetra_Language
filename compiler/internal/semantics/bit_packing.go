package semantics

import (
	"fmt"
	"tetra_language/compiler/internal/frontend"
)

// BitPackingRange validates the compile-time extent of a packed field.
func BitPackingRange(e *frontend.CallExpr, width int) (shift int, mask uint64, err error) {
	if len(e.Args) != 4 {
		return 0, 0, fmt.Errorf("pack_bits expects four arguments")
	}
	start, startOK := e.Args[2].(*frontend.NumberExpr)
	count, countOK := e.Args[3].(*frontend.NumberExpr)
	if !startOK || !countOK || start.Literal.Suffix != frontend.IntegerLiteralSuffixNone ||
		count.Literal.Suffix != frontend.IntegerLiteralSuffixNone {
		return 0, 0, fmt.Errorf("pack_bits offset and width must be integer literals")
	}
	o, n := start.Literal.MagnitudeU64, count.Literal.MagnitudeU64
	if o >= uint64(width) || n == 0 || n > uint64(width)-o {
		return 0, 0, fmt.Errorf(
			"packed field at bit %d with width %d exceeds %d-bit storage", o, n, width,
		)
	}
	mask = (uint64(1) << n) - 1
	if field, ok := e.Args[1].(*frontend.NumberExpr); ok && field.Literal.MagnitudeU64 > mask {
		return 0, 0, fmt.Errorf("packed field value does not fit in %d bits", n)
	}
	return int(o), mask, nil
}

func checkBitPack(
	e *frontend.CallExpr, types map[string]*TypeInfo, check func(frontend.Expr) (string, error),
) (string, error) {
	name, err := check(e.Args[0])
	if err != nil {
		return "", err
	}
	field, err := check(e.Args[1])
	if err != nil {
		return "", err
	}
	kind := ScalarKind(name, types)
	if !kind.Integer() || kind.Signed() || name != field {
		return "", fmt.Errorf("%s: pack_bits requires base and field of the same unsigned type",
			frontend.FormatPos(e.At))
	}
	if _, _, err := BitPackingRange(e, kind.Bits()); err != nil {
		return "", fmt.Errorf("%s: %w", frontend.FormatPos(e.At), err)
	}
	return name, nil
}
