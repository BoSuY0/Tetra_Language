package semantics

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func tupleTypeName(items []string) string {
	return "(" + strings.Join(items, ",") + ")"
}

func tupleElements(name string) ([]string, bool) {
	if !strings.HasPrefix(name, "(") || !strings.HasSuffix(name, ")") {
		return nil, false
	}
	return splitGenericTypeList(name[1 : len(name)-1]), true
}

func installTuple(
	name string, types map[string]*TypeInfo, build func(string) (*TypeInfo, error),
) (*TypeInfo, bool, error) {
	items, tuple := tupleElements(name)
	if !tuple {
		return nil, false, nil
	}
	info := &TypeInfo{
		Name: name, Kind: TypeStruct, Public: true,
		FieldMap: make(map[string]FieldInfo),
	}
	for index, item := range items {
		elem, err := build(item)
		if err != nil {
			return nil, true, err
		}
		field := FieldInfo{
			Name: strconv.Itoa(index), TypeName: item, Offset: info.SlotCount, SlotCount: elem.SlotCount,
			UserAssignable: true,
		}
		info.SlotCount += field.SlotCount
		info.Fields = append(info.Fields, field)
		info.FieldMap[field.Name] = field
	}
	types[name] = info
	return info, true, nil
}

func literalArrayElem(name string) (int, string, bool) {
	if elem, ok := sliceElemName(name); ok {
		return -1, elem, true
	}
	return parseArrayTypeName(name)
}

func inferAggregateLiteral(
	e *frontend.CallExpr, types map[string]*TypeInfo,
	infer func(frontend.Expr) (string, error),
) (string, error) {
	var name string
	switch e.Name {
	case frontend.TupleLiteralCall:
		items := make([]string, len(e.Args))
		expect, contextual := tupleElements(e.ResolvedType)
		if contextual && len(expect) != len(items) {
			return "", fmt.Errorf("%s: tuple has %d elements, expected %d",
				frontend.FormatPos(e.At), len(items), len(expect))
		}
		for index, item := range e.Args {
			var err error
			items[index], err = infer(item)
			if err != nil {
				return "", err
			}
			if contextual && typesCompatibleWithNullPtr(expect[index], items[index], item) {
				items[index] = expect[index]
			}
		}
		name = tupleTypeName(items)
	case frontend.ArrayLiteralCall:
		count, elem, hasContext := literalArrayElem(e.ResolvedType)
		if count >= 0 && hasContext && count != len(e.Args) {
			return "", fmt.Errorf("%s: array has %d elements, expected %d",
				frontend.FormatPos(e.At), len(e.Args), count)
		}
		if !hasContext {
			if len(e.Args) == 0 {
				return "", fmt.Errorf("%s: empty literal needs a slice type", frontend.FormatPos(e.At))
			}
			start := e.Args[0]
			for _, item := range e.Args {
				if !isContextualNumericLiteral(item) {
					start = item
					break
				}
			}
			var err error
			elem, err = infer(start)
			if err != nil {
				return "", err
			}
		}
		if typeMayContainRegion(elem, types) {
			return "", fmt.Errorf("%s: array literal element type '%s' requires managed storage",
				frontend.FormatPos(e.At), elem)
		}
		for _, item := range e.Args {
			applyTypeExpectation(item, elem)
			actual, err := infer(item)
			if err != nil {
				return "", err
			}
			if !typesCompatibleWithNullPtr(elem, actual, item) {
				return "", fmt.Errorf("%s: array element has type %s, expected %s",
					frontend.FormatPos(item.Pos()), actual, elem)
			}
		}
		layout, err := LayoutOf(elem, types)
		if err != nil {
			return "", err
		}
		if layout.Size > 0 && len(e.Args) > math.MaxInt32/layout.Size {
			return "", fmt.Errorf("%s: array literal is too large", frontend.FormatPos(e.At))
		}
		name = fmt.Sprintf("[%d]%s", len(e.Args), elem)
		if hasContext {
			name = e.ResolvedType
		}
	}
	if _, err := ensureTypeInfo(name, types); err != nil {
		return "", err
	}
	e.ResolvedType = name
	return name, nil
}
