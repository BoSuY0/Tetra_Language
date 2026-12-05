package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
	"tetra_language/compiler/internal/semantics"
	ctarget "tetra_language/compiler/target"
)

func cExportABI(
	fn semantics.CheckedFunc, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
	target string, params, returns int,
) (*ir.CCallABI, error) {
	if fn.Decl.ExportName == "" || fn.Decl.Driver.Interrupt || fn.Decl.Driver.Naked ||
		strings.HasPrefix(fn.Decl.ExportName, "__tetra_") ||
		!ctarget.HasNativeCABI(target) {
		return nil, nil
	}
	abi := &ir.CCallABI{Fixed: len(sig.ParamTypes), Params: make([]ir.CValue, len(sig.ParamTypes))}
	for i, name := range sig.ParamTypes {
		value, err := cABIValue(name, types)
		if err != nil {
			return nil, err
		}
		abi.Params[i] = value
	}
	ret, err := cABIValue(sig.ReturnType, types)
	if err != nil {
		return nil, err
	}
	abi.Return = ret
	if err := abi.CheckSlots(params, returns); err != nil {
		return nil, fmt.Errorf("C export %q has an incompatible signature: %w", fn.Decl.ExportName, err)
	}
	return abi, nil
}

func (l *lowerer) lowerCCall(call *frontend.CallExpr, shape semantics.COperation) (int, error) {
	abi := &ir.CCallABI{Variadic: shape.Variadic, Fixed: shape.Fixed, Indirect: shape.Receiver != nil}
	args := 0
	if shape.Receiver != nil {
		var err error
		args, err = l.lowerExpr(shape.Receiver)
		if err != nil {
			return 0, err
		}
	}
	for index, arg := range call.Args {
		name := shape.Args[index]
		param, err := cABIValue(name, l.types)
		if err != nil {
			return 0, err
		}
		abi.Params = append(abi.Params, param)
		slots, err := l.lowerExprAs(arg, name)
		if err != nil {
			return 0, err
		}
		args += slots
		if index >= shape.Fixed {
			source, err := l.inferExprType(arg)
			if err != nil {
				return 0, err
			}
			if source != name {
				from, to := semantics.ScalarKind(source, l.types), semantics.ScalarKind(name, l.types)
				if from != scalar.Invalid && to != scalar.Invalid {
					l.emit(ir.ScalarInstruction(ir.ScalarCast, from, to, arg.Pos()))
				}
			}
		}
	}
	result, err := cABIValue(shape.Result, l.types)
	if err != nil {
		return 0, err
	}
	abi.Return = result
	symbol := shape.Symbol
	if abi.Indirect {
		symbol = "<c-callback>"
	}
	returns := len(result.Leaves)
	if err := abi.CheckSlots(args, returns); err != nil {
		return 0, err
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRCall, Name: symbol, ArgSlots: args, RetSlots: returns, CABI: abi, Pos: call.At,
	})
	return returns, nil
}

func cABIValue(name string, types map[string]*semantics.TypeInfo) (ir.CValue, error) {
	layout, err := semantics.LayoutOf(name, types)
	if err != nil {
		return ir.CValue{}, err
	}
	value := ir.CValue{Size: layout.Size, Align: layout.Align}
	if name == "void" {
		return value, nil
	}
	info := types[name]
	if info.Kind != semantics.TypeStruct {
		value.Scalar = cABIScalarName(info)
		value.Leaves = []ir.CLeaf{{Type: value.Scalar, Size: layout.Size}}
		return value, nil
	}
	for _, field := range layout.Fields {
		child, err := cABIValue(field.Type, types)
		if err != nil {
			return ir.CValue{}, err
		}
		for _, leaf := range child.Leaves {
			leaf.Offset += field.ByteOffset
			value.Leaves = append(value.Leaves, leaf)
		}
	}
	if len(value.Leaves) != info.SlotCount {
		return ir.CValue{}, fmt.Errorf("C record %q has incompatible logical slots", name)
	}
	return value, nil
}

func cABIScalarName(info *semantics.TypeInfo) string {
	if info.Kind == semantics.TypePtr {
		return "ptr"
	}
	if info.Name == "char" {
		return "u32"
	}
	return info.Name
}

func (l *lowerer) emitCAddress(symbol string, at frontend.Position) {
	l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: symbol, CAddress: true, Pos: at})
}

func (l *lowerer) cStaticStorage(expr frontend.Expr) (
	symbol, name string, offset int, err error,
) {
	path := simpleExprPath(expr)
	if path == "" {
		return "", "", 0, nil
	}
	root, rest, _ := strings.Cut(path, ".")
	if _, local := l.locals[root]; local {
		return "", "", 0, nil
	}
	global := l.globals[root]
	if global.Extern == "" {
		return "", "", 0, nil
	}
	name = global.TypeName
	for part := range strings.SplitSeq(rest, ".") {
		if part == "" {
			continue
		}
		layout, err := semantics.LayoutOf(name, l.types)
		if err != nil {
			return "", "", 0, err
		}
		found := false
		for _, field := range layout.Fields {
			if field.Name == part {
				offset += field.ByteOffset
				name, found = field.Type, true
				break
			}
		}
		if !found {
			return "", "", 0, fmt.Errorf("unknown C static field %q", part)
		}
	}
	return global.Extern, name, offset, nil
}

func (l *lowerer) lowerCStaticStore(stmt *frontend.AssignStmt) (bool, error) {
	symbol, name, offset, err := l.cStaticStorage(stmt.Target)
	if err != nil || symbol == "" {
		return false, err
	}
	slots, err := l.lowerExprAs(stmt.Value, name)
	if err != nil {
		return true, err
	}
	value := l.saveStorageValue(name, slots, stmt.At)
	l.emitCAddress(symbol, stmt.At)
	address := l.saveStorageValue("ptr", 1, stmt.At)
	return true, l.storeToRaw(name, address, offset, value, stmt.At)
}
