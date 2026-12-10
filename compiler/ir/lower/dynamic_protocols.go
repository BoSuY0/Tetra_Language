package lower

import (
	"encoding/binary"
	"fmt"
	"slices"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
	"tetra_language/compiler/sema/semantics/model"
)

func (l *lowerer) lowerDynamicCast(
	e *frontend.CallExpr, source string, dynamic *model.DynamicProtocol,
) (int, error) {
	concrete, _, _ := semantics.RawPointerElement(source)
	id := slices.Index(dynamic.Implementations, concrete)
	if id < 0 {
		return 0, fmt.Errorf("%s: missing dynamic implementation for %s",
			frontend.FormatPos(e.At), concrete)
	}
	slots, err := l.lowerExpr(e.Args[0])
	if err != nil {
		return 0, err
	}
	if slots != 1 {
		return 0, fmt.Errorf("%s: dyn data requires one pointer", frontend.FormatPos(e.At))
	}
	table := make([]byte, max(1, len(dynamic.Methods))*4)
	for _, method := range dynamic.Methods {
		binary.LittleEndian.PutUint32(table[4*method.Ordinal:], uint32(id+1))
	}
	l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: table, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: e.At})
	return 2, nil
}

func (l *lowerer) lowerDynamicCall(
	e *frontend.CallExpr, dynamic *model.DynamicProtocol, method model.DynamicMethod,
) (int, error) {
	sig := l.funcs[e.Name]
	if len(e.Args) != len(sig.ParamTypes) || len(dynamic.Implementations) == 0 {
		return 0, fmt.Errorf("%s: no concrete implementation of %s in this build",
			frontend.FormatPos(e.At), e.Name)
	}
	data, concrete, err := l.lowerDynamicReceiver(e.Args[0], sig.ParamTypes[0], dynamic)
	if err != nil {
		return 0, err
	}
	args := make([]frontend.Expr, len(e.Args))
	for index, arg := range e.Args[1:] {
		name := sig.ParamTypes[index+1]
		slots, err := l.lowerExprAs(arg, name)
		if err != nil {
			return 0, err
		}
		base := l.saveStorageValue(name, slots, e.At)
		argument := l.dynamicArgument(name, base, e.At)
		args[index+1] = argument
		defer delete(l.locals, argument.Name)
	}
	if concrete != "" {
		return sig.ReturnSlots, l.lowerDynamicImplementation(e, args, concrete, method, data)
	}
	l.loadRawLane(data+1, 4*method.Ordinal, 4, false, e.At)
	id := l.saveStorageValue("u32", 1, e.At)
	result := l.storageScratch(method.ReturnType, sig.ReturnSlots)
	done := l.newLabel()
	for index, concrete := range dynamic.Implementations {
		next := l.newLabel()
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: id, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(index + 1), Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: next, Pos: e.At})
		if err := l.lowerDynamicImplementation(e, args, concrete, method, data); err != nil {
			return 0, err
		}
		for slot := sig.ReturnSlots - 1; slot >= 0; slot-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: result + slot, Pos: e.At})
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmp, Label: done, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: next, Pos: e.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRTrap, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: done, Pos: e.At})
	for slot := 0; slot < sig.ReturnSlots; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: result + slot, Pos: e.At})
	}
	return sig.ReturnSlots, nil
}

func (l *lowerer) lowerDynamicReceiver(
	receiver frontend.Expr, name string, dynamic *model.DynamicProtocol,
) (data int, concrete string, err error) {
	if ident, ok := receiver.(*frontend.IdentExpr); ok {
		concrete := l.dynamicDispatchTypes[ident.Name]
		if local, ok := l.locals[ident.Name]; ok && local.TypeName == name &&
			slices.Contains(dynamic.Implementations, concrete) {
			return local.Base, concrete, nil
		}
	}
	// The checked cast creates this receiver at the call site. There is no
	// intervening assignment or memory read that could change its target.
	if value := dynamicCastOperand(receiver, name); value != nil {
		source, err := l.inferExprType(value)
		if err != nil {
			return 0, "", err
		}
		if concrete := dynamicImplementation(source, dynamic); concrete != "" {
			slots, err := l.lowerExpr(value)
			if err != nil {
				return 0, "", err
			}
			if slots != 1 {
				return 0, "", lowerUnsupportedError(value.Pos(), "dyn data requires one pointer")
			}
			return l.saveStorageValue(source, 1, receiver.Pos()), concrete, nil
		}
	}
	slots, err := l.lowerExprAs(receiver, name)
	if err != nil {
		return 0, "", err
	}
	return l.saveStorageValue(name, slots, receiver.Pos()), "", nil
}

func dynamicCastOperand(expr frontend.Expr, name string) frontend.Expr {
	cast, ok := expr.(*frontend.CallExpr)
	if !ok || cast.Name != frontend.CastCall || cast.ResolvedType != name || len(cast.Args) != 1 {
		return nil
	}
	return cast.Args[0]
}

func dynamicImplementation(pointer string, dynamic *model.DynamicProtocol) string {
	if typ, _, ok := semantics.RawPointerElement(pointer); ok &&
		slices.Contains(dynamic.Implementations, typ) {
		return typ
	}
	return ""
}

func (l *lowerer) lowerDynamicImplementation(
	call *frontend.CallExpr, args []frontend.Expr, concrete string,
	method model.DynamicMethod, data int,
) error {
	if err := l.loadFromRaw(concrete, data, 0, call.At); err != nil {
		return err
	}
	base := l.saveStorageValue(concrete, l.types[concrete].SlotCount, call.At)
	self := l.dynamicArgument(concrete, base, call.At)
	defer delete(l.locals, self.Name)
	args[0] = self
	callee := &frontend.CallExpr{At: call.At, Name: concrete + "." + method.Name, Args: args}
	if _, err := l.lowerCallExpr(callee); err != nil {
		return err
	}
	if method.InoutSelf {
		return l.storeToRaw(concrete, data, 0, base, call.At)
	}
	return nil
}

func (l *lowerer) dynamicArgument(name string, base int, at frontend.Position) *frontend.IdentExpr {
	local := fmt.Sprintf("<dyn:%d>", base)
	l.locals[local] = semantics.LocalInfo{
		Base: base, SlotCount: l.types[name].SlotCount, TypeName: name, Mutable: true,
	}
	return &frontend.IdentExpr{At: at, Name: local}
}
