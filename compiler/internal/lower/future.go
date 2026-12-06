package lower

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

const futureEntryPrefix = "__tetra_future_entry."

func (l *lowerer) futureTarget(pos frontend.Position) error {
	if !runtimeabi.HasNativeActorAsync(l.target) {
		return fmt.Errorf("%s: scoped futures require Linux or macOS x64", frontend.FormatPos(pos))
	}
	return nil
}

func (l *lowerer) futureScratch(slots int) int {
	base := l.allocScratchSlots(slots)
	if l.storageScratchKinds == nil {
		l.storageScratchKinds = make(map[int]ir.IRScalarKindV1)
	}
	for i := range slots {
		l.storageScratchKinds[base+i] = ir.IRScalarI64V1
	}
	return base
}

func (l *lowerer) lowerScopeCall(
	e *frontend.CallExpr, symbol string, params, results int,
) (int, error) {
	if err := l.futureTarget(e.At); err != nil {
		return 0, err
	}
	if len(e.Args) != 1 {
		return 0, fmt.Errorf("lower: %q must have one argument", e.Name)
	}
	slots, err := l.lowerExpr(e.Args[0])
	if err != nil {
		return 0, err
	}
	if slots != params {
		return 0, fmt.Errorf("lower: wrong argument layout for %q", e.Name)
	}
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: symbol, ArgSlots: params, RetSlots: results, Pos: e.At})
	return results, nil
}

func (l *lowerer) lowerFutureStart(e *frontend.CallExpr) (int, error) {
	if err := l.futureTarget(e.At); err != nil {
		return 0, err
	}
	if len(e.Args) != 2 {
		return 0, fmt.Errorf("lower: start_async requires a scope and a call")
	}
	call, ok := e.Args[1].(*frontend.CallExpr)
	if !ok || !l.funcs[call.Name].Async {
		return 0, fmt.Errorf("lower: start_async requires a checked async target")
	}
	sig := l.funcs[call.Name]
	const header = 5
	base := l.futureScratch(header + sig.ParamSlots)
	staged, err := l.lowerExpr(e.Args[0])
	if err != nil {
		return 0, err
	}
	if staged != 2 {
		return 0, fmt.Errorf("lower: invalid TaskScope layout")
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: futureEntryPrefix + call.Name, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 2, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(sig.ParamSlots), Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 3, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(sig.ReturnSlots), Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 4, Pos: e.At})
	arguments := 0
	for _, arg := range call.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		for off := slots - 1; off >= 0; off-- {
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + header + arguments + off})
		}
		arguments += slots
	}
	if arguments != sig.ParamSlots {
		return 0, fmt.Errorf("lower: invalid argument layout for future of %q", call.Name)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: base, Pos: e.At})
	l.emit(ir.IRInstr{
		Kind: ir.IRCall, Name: runtimeabi.ActorFutureStartSymbol, ArgSlots: 1, RetSlots: 1, Pos: e.At,
	})
	return 1, nil
}

func (l *lowerer) lowerFutureWait(e *frontend.AwaitExpr, name string) (int, error) {
	if err := l.futureTarget(e.At); err != nil {
		return 0, err
	}
	info := l.types[name]
	if info == nil || info.SlotCount < 2 {
		return 0, fmt.Errorf("lower: invalid future result layout %q", name)
	}
	args, err := l.lowerExpr(e.X)
	if err != nil {
		return 0, err
	}
	if args != 1 {
		return 0, fmt.Errorf("lower: invalid future handle layout")
	}
	return info.SlotCount, l.lowerFuturePayload(e.At, info.SlotCount-1)
}

func (l *lowerer) lowerFuturePayload(pos frontend.Position, payload int) error {
	base := l.futureScratch(payload)
	for i := range payload {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + i, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: base, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(payload), Pos: pos})
	if err := l.lowerFutureSuspension(pos, runtimeabi.ActorFutureWaitSymbol, 3); err != nil {
		return err
	}
	for i := range payload {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + i, Pos: pos})
	}
	return nil
}

func (l *lowerer) lowerFutureSuspension(pos frontend.Position, name string, params int) error {
	point := ir.IRAsyncSuspendPointV1{
		Schema: ir.IRAsyncSuspendPointSchemaV1, ResumeOwnerSource: ir.IRAsyncResumeOwnerSourceV1,
	}
	if err := l.canonicalRelease.bindAsyncFrameV1(&point, releaseSource(pos)); err != nil {
		return err
	}
	if l.physicalOwnerTokenABI != nil && l.physicalOwnerTokenABI.contract.RequiresMemDomain {
		return fmt.Errorf("%s: scoped future cannot move a memory binding", frontend.FormatPos(pos))
	}
	l.emit(ir.IRInstr{
		Kind:                 ir.IRCall,
		Name:                 name,
		ArgSlots:             params,
		RetSlots:             1,
		Pos:                  pos,
		HasAsyncSuspendPoint: true,
		AsyncSuspendPoint:    point,
		RequirementUses:      ir.IRRequirementTaskResultV1,
	})
	return nil
}

func (l *lowerer) lowerFutureComposition(e *frontend.CallExpr) (int, error) {
	if err := l.futureTarget(e.At); err != nil {
		return 0, err
	}
	count := len(e.Args)
	base := l.futureScratch(1 + count)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(count), Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
	for i, arg := range e.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if slots != 1 {
			return 0, fmt.Errorf("lower: invalid future selector operand")
		}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1 + i, Pos: e.At})
	}
	if e.Name == "core.select" {
		l.emit(ir.IRInstr{Kind: ir.IRLocalAddr, Local: base, Pos: e.At})
		return 1, l.lowerFutureSuspension(e.At, runtimeabi.ActorFutureSelectSymbol, 1)
	}
	info := l.types[e.ResolvedType]
	if info == nil || len(info.Fields) != count {
		return 0, fmt.Errorf("lower: invalid join_all result layout %q", e.ResolvedType)
	}
	for i, field := range info.Fields {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: base + 1 + i, Pos: e.At})
		if err := l.lowerFuturePayload(e.At, field.SlotCount-1); err != nil {
			return 0, err
		}
	}
	return info.SlotCount, nil
}

func lowerFutureEntries(
	funcs []ir.IRFunc, checked *semantics.CheckedProgram, record func(string, ir.IRFunc),
) error {
	targets := map[string]ir.IRFunc{}
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if target, future := strings.CutPrefix(instr.Name, futureEntryPrefix); future &&
				instr.Kind == ir.IRSymAddr {
				targets[target] = ir.IRFunc{}
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	var names []string
	for _, fn := range funcs {
		if _, ok := targets[fn.Name]; ok {
			targets[fn.Name] = fn
			names = append(names, fn.Name)
		}
	}
	if len(names) != len(targets) {
		return fmt.Errorf("lower: missing future target")
	}
	sort.Strings(names)
	for _, name := range names {
		target, sig := targets[name], checked.FuncSigs[name]
		if target.RequiresMemDomain || target.RequiresPrivacyContext ||
			target.ParamSlots != sig.ParamSlots || target.ReturnSlots != sig.ReturnSlots {
			return fmt.Errorf("lower: unsupported async task ABI for %q", name)
		}
		module := ""
		for _, fn := range checked.Funcs {
			if fn.Name == name {
				module = fn.Module
				break
			}
		}
		fn := lowerFutureEntry(target)
		if err := VerifyFunc(fn); err != nil {
			return err
		}
		record(module, fn)
	}
	return nil
}

func lowerFutureEntry(target ir.IRFunc) ir.IRFunc {
	fn := ir.IRFunc{
		Name: futureEntryPrefix + target.Name, ReturnSlots: 1, LocalSlots: target.ReturnSlots,
		LocalScalarKinds: make([]ir.IRScalarKindV1, target.ReturnSlots),
	}
	for i := range fn.LocalScalarKinds {
		fn.LocalScalarKinds[i] = ir.IRScalarI64V1
	}
	for i := range target.ParamSlots {
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i)},
			ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.ActorFutureArgumentSymbol,
				ArgSlots: 1, RetSlots: 1})
	}
	fn.Instrs = append(fn.Instrs, ir.IRInstr{
		Kind: ir.IRCall, Name: target.Name, ArgSlots: target.ParamSlots, RetSlots: target.ReturnSlots,
		CallABIDigest: target.CallABIDigest, LogicalCallABIDigest: target.LogicalCallABIDigest,
	})
	for i := target.ReturnSlots - 1; i >= 0; i-- {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: i})
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLocalAddr},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(target.ReturnSlots)},
		ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.ActorFutureCompleteSymbol, ArgSlots: 2},
		ir.IRInstr{Kind: ir.IRConstI32},
		ir.IRInstr{Kind: ir.IRReturn})
	return fn
}
