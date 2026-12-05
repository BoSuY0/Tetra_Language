package semantics

import (
	"fmt"
	"strings"
	"tetra_language/compiler/internal/frontend"
)

func isRawAddress(name string) bool {
	_, _, typed := RawPointerElement(name)
	return typed || name == "ptr" || name == "rawptr" || name == "nullable_ptr" ||
		isCFunctionType(name)
}

func pointerCastAllowed(source, target string, types map[string]*TypeInfo) bool {
	fromPointer, toPointer := isRawAddress(source), isRawAddress(target)
	if !fromPointer && !toPointer {
		return false
	}
	pointerBits := ScalarKind("usize", types).Bits()
	matchesWidth := func(name string) bool {
		kind := ScalarKind(name, types)
		return kind.Integer() && kind.Bits() == pointerBits
	}
	return (fromPointer || matchesWidth(source)) && (toPointer || matchesWidth(target))
}

const rawMethodPrefix = "<raw-pointer>."

func RawPointerOperation(name string) (string, bool) {
	op, ok := strings.CutPrefix(name, rawMethodPrefix)
	return op, ok && rawMethodArity(op) >= 0
}

func rawMethodArity(name string) int {
	switch name {
	case "read":
		return 0
	case "offset", "write", "slice":
		return 1
	}
	return -1
}

func rawOperationSource(
	call *frontend.CallExpr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
) (op string, receiver frontend.Expr, args []frontend.Expr) {
	if op, ok := RawPointerOperation(call.Name); ok && len(call.Args) > 0 {
		return op, call.Args[0], call.Args[1:]
	}
	name, receiver, prepend := receiverCall(call, func(root string) bool {
		_, local := locals[root]
		_, global := globals[root]
		return local || global
	})
	if receiver == nil || rawMethodArity(name) < 0 {
		return "", nil, nil
	}
	args = call.Args
	if !prepend {
		args = args[1:]
	}
	return name, receiver, args
}

func rawMethodType(op, pointer string, args []frontend.Expr, at frontend.Position,
	types map[string]*TypeInfo, check func(frontend.Expr) (string, error),
) (string, error) {
	elem, mutable, typed := RawPointerElement(pointer)
	if !typed {
		return "", fmt.Errorf("%s: %s requires a typed raw pointer", frontend.FormatPos(at), op)
	}
	if want := rawMethodArity(op); len(args) != want {
		return "", fmt.Errorf("%s: pointer %s expects %d argument(s)", frontend.FormatPos(at), op, want)
	}
	if _, err := LayoutOf(elem, types); err != nil {
		return "", fmt.Errorf("%s: %w", frontend.FormatPos(at), err)
	}
	switch op {
	case "read":
		return elem, nil
	case "offset":
		offset, err := check(args[0])
		if err != nil {
			return "", err
		}
		if !pointerOffsetType(offset) {
			return "", fmt.Errorf("%s: pointer offset requires isize or usize", frontend.FormatPos(at))
		}
		return pointer, nil
	case "slice":
		if !mutable {
			return "", fmt.Errorf("%s: raw slice needs a *mut pointer", frontend.FormatPos(at))
		}
		switch elem {
		case "u8", "u16", "i32", "bool":
		default:
			return "", fmt.Errorf("%s: cannot form a raw slice of %q", frontend.FormatPos(at), elem)
		}
		applyTypeExpectation(args[0], "i32")
		length, err := check(args[0])
		if err != nil {
			return "", err
		}
		if length != "i32" {
			return "", fmt.Errorf("%s: raw slice length must be i32", frontend.FormatPos(at))
		}
		name := "[]" + elem
		_, err = ensureTypeInfo(name, types)
		return name, err
	case "write":
		if !mutable {
			return "", fmt.Errorf("%s: cannot write through a *const pointer", frontend.FormatPos(at))
		}
		value, err := check(args[0])
		if err != nil {
			return "", err
		}
		if !typesCompatibleWithNullPtr(elem, value, args[0]) {
			return "", fmt.Errorf(
				"%s: pointer write expects '%s', got '%s'", frontend.FormatPos(at), elem, value,
			)
		}
		return "void", nil
	}
	return "", fmt.Errorf("%s: unsupported raw pointer operation '%s'", frontend.FormatPos(at), op)
}

func pointerOffsetType(name string) bool {
	// Int offsets from legacy callers widen to isize; offsets never narrow.
	return name == "isize" || name == "usize" || name == "i32"
}

func unionFieldPath(
	expr frontend.Expr, locals map[string]LocalInfo, globals map[string]GlobalInfo,
	types map[string]*TypeInfo,
) bool {
	root, fields, _, ok := splitFieldPath(expr)
	if !ok {
		return false
	}
	name := locals[root].TypeName
	if name == "" {
		name = globals[root].TypeName
	}
	for _, field := range fields {
		info := types[name]
		if info == nil {
			return false
		}
		if info.Kind == TypeUnion {
			return true
		}
		name = info.FieldMap[field].TypeName
	}
	return false
}
