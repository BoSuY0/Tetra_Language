package lower

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

const (
	futureEntryPrefix = "__tetra_future_entry."
	futureStartPrefix = "__tetra_future_start."
	threadEntryPrefix = "__tetra_thread_entry."
)

func (l *lowerer) futureTarget(pos frontend.Position) error {
	if !runtimeabi.HasNativeActorAsync(l.target) {
		return fmt.Errorf("%s: scoped futures require Linux or macOS x64", frontend.FormatPos(pos))
	}
	return nil
}

func (l *lowerer) nativeRuntimeScratch(slots int) int {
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

func (l *lowerer) lowerFutureStart(e *frontend.CallExpr, thread bool) (int, error) {
	if err := l.futureTarget(e.At); err != nil {
		return 0, err
	}
	if len(e.Args) != 2 {
		return 0, fmt.Errorf("lower: %s requires a scope and a call", e.Name)
	}
	call, ok := e.Args[1].(*frontend.CallExpr)
	if !ok || l.funcs[call.Name].Async == thread {
		return 0, fmt.Errorf("lower: %s requires a checked target", e.Name)
	}
	sig := l.funcs[call.Name]
	prefix := futureEntryPrefix
	if thread {
		if l.target != "linux-x64" || !l.explicitMemoryRuntimeV2 || l.memoryDomainLocal < 0 ||
			l.allocatorAuthorityLocal < 0 || !functionRequiresMemoryDomain(sig) {
			return 0, fmt.Errorf("lower: start_thread requires the Linux x64 Memory binding")
		}
		prefix = threadEntryPrefix
	}
	const header = 5
	base := l.nativeRuntimeScratch(header + sig.ParamSlots)
	staged, err := l.lowerExpr(e.Args[0])
	if err != nil {
		return 0, err
	}
	if staged != 2 {
		return 0, fmt.Errorf("lower: invalid TaskScope layout")
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: e.At})
	l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: prefix + call.Name, Pos: e.At})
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
	start := ir.IRInstr{
		Kind: ir.IRCall, Name: runtimeabi.ActorFutureStartSymbol, ArgSlots: 1, RetSlots: 1, Pos: e.At,
	}
	if !thread && l.target == "linux-x64" {
		// Select the frame after lowering the target. Keep this symbol stable
		// across incremental builds, even if the target changes its frame.
		start.Name = futureStartPrefix + call.Name
	}
	if thread {
		// Send these as private dispatcher arguments, outside the capture record.
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.memoryDomainLocal, Pos: e.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.allocatorAuthorityLocal, Pos: e.At})
		start.Name = runtimeabi.ActorThreadStartSymbol
		start.ArgSlots = 3
		start.RequirementUses = ir.IRRequirementUsesMemoryV1
	}
	l.emit(start)
	return 1, nil
}

func (l *lowerer) lowerScopedThreadJoin(e *frontend.CallExpr) (int, error) {
	if l.target != "linux-x64" || !l.explicitMemoryRuntimeV2 || len(e.Args) != 2 {
		return 0, fmt.Errorf("lower: join_thread requires a Linux x64 Memory scope and handle")
	}
	for index, arg := range e.Args {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if slots != 2-index {
			return 0, fmt.Errorf("lower: invalid argument layout for join_thread")
		}
	}
	l.emit(ir.IRInstr{
		Kind: ir.IRCall, Name: runtimeabi.ActorThreadJoinSymbol,
		ArgSlots: 3, RetSlots: 2, Pos: e.At,
	})
	return 2, nil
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
	base := l.nativeRuntimeScratch(payload)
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
	base := l.nativeRuntimeScratch(1 + count)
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
	funcs []ir.IRFunc, checked *semantics.CheckedProgram, triple string,
	record func(string, ir.IRFunc),
) error {
	targets := map[string]ir.IRFunc{}
	threads := map[string]bool{}
	for _, fn := range funcs {
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRSymAddr {
				continue
			}
			if target, future := strings.CutPrefix(instr.Name, futureEntryPrefix); future {
				targets[target] = ir.IRFunc{}
			} else if target, thread := strings.CutPrefix(instr.Name, threadEntryPrefix); thread {
				targets[target] = ir.IRFunc{}
				threads[target] = true
			}
		}
	}
	if len(targets) == 0 {
		return nil
	}
	callees := compactCallees{
		functions: make(map[string]ir.IRFunc, len(funcs)), signatures: checked.FuncSigs,
		modules: make(map[string]string, len(checked.Funcs)),
	}
	for _, fn := range checked.Funcs {
		callees.modules[fn.Name] = fn.Module
	}
	var names []string
	for _, fn := range funcs {
		callees.functions[fn.Name] = fn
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
		thread := threads[name]
		params := sig.ParamSlots
		if thread {
			params += 2
		}
		if target.RequiresMemDomain != thread || target.RequiresPrivacyContext ||
			target.ParamSlots != params || target.ReturnSlots != sig.ReturnSlots ||
			thread && (sig.Async || target.SourceValueBaseLocal != 2) {
			return fmt.Errorf("lower: unsupported scoped entry ABI for %q", name)
		}
		module := callees.modules[name]
		var binding *linuxX64OwnerTokenLoweringABI
		if thread {
			entry := semantics.FuncSig{
				Effects: []string{"mem"}, ReturnType: "i32", ReturnSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			}
			var err error
			binding, err = deriveLinuxX64OwnerTokenLoweringABI(
				threadEntryPrefix+name, entry, checked.Types, nil, "linux-x64", true,
			)
			if err != nil {
				return err
			}
		}
		fn := lowerFutureEntry(target, binding)
		if !thread && triple == "linux-x64" {
			compact, words, ok := lowerCompactFuture(target, sig, callees)
			if ok {
				fn = compact
			}
			start := lowerFutureStartEntry(target.Name, words, ok)
			if err := VerifyFunc(start); err != nil {
				return err
			}
			record(module, start)
		}
		if err := VerifyFunc(fn); err != nil {
			return err
		}
		record(module, fn)
	}
	return nil
}

func lowerFutureStartEntry(name string, words int, compact bool) ir.IRFunc {
	entry := ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.ActorFutureStartSymbol,
		ArgSlots: 1, RetSlots: 1}
	body := []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 0}}
	if compact {
		entry.Name, entry.ArgSlots = runtimeabi.ActorCompactFutureStartSymbol, 2
		body = append(body, ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(words)})
	}
	return ir.IRFunc{
		Name: futureStartPrefix + name, ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		ParamScalarKinds:  []ir.IRScalarKindV1{ir.IRScalarI64V1},
		LocalScalarKinds:  []ir.IRScalarKindV1{ir.IRScalarI64V1},
		ReturnScalarKinds: []ir.IRScalarKindV1{ir.IRScalarI64V1},
		Instrs:            append(body, entry, ir.IRInstr{Kind: ir.IRReturn}),
	}
}

func lowerFutureEntry(target ir.IRFunc, binding *linuxX64OwnerTokenLoweringABI) ir.IRFunc {
	params := physicalParamSlots(0, binding)
	fn := ir.IRFunc{
		Name: futureEntryPrefix + target.Name, ReturnSlots: 1, ParamSlots: params,
		LocalSlots:       params + target.ReturnSlots,
		LocalScalarKinds: make([]ir.IRScalarKindV1, params+target.ReturnSlots),
	}
	for i := range fn.LocalScalarKinds {
		fn.LocalScalarKinds[i] = ir.IRScalarI64V1
	}
	if binding != nil {
		fn.Name = threadEntryPrefix + target.Name
		fn.RequiresMemDomain = true
		fn.RequiresCallABIDigest = true
		fn.ExplicitMemoryRuntimeV2 = true
		fn.SourceValueBaseLocal = physicalSourceValueBaseSlot(binding)
		fn.CallABIDigest = physicalCallABIDigest(binding)
		fn.LogicalCallABIDigest = logicalCallABIDigest(binding)
		fn.MemoryDomainLocal = physicalMetadataLocalSlot(binding, binding.contract.MemoryDomainSlot)
		fn.AllocatorAuthorityLocal = physicalMetadataLocalSlot(
			binding, binding.contract.AllocatorAuthoritySlot,
		)
		markLinuxX64CallABIMetadataScalarKindsV3(fn.LocalScalarKinds, binding)
		fn.ParamScalarKinds = fn.LocalScalarKinds[:params]
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: fn.MemoryDomainLocal},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: fn.AllocatorAuthorityLocal},
		)
	}
	for i := range target.ParamSlots - params {
		fn.Instrs = append(fn.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i)},
			ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.ActorFutureArgumentSymbol,
				ArgSlots: 1, RetSlots: 1})
	}
	call := ir.IRInstr{
		Kind: ir.IRCall, Name: target.Name, ArgSlots: target.ParamSlots, RetSlots: target.ReturnSlots,
		CallABIDigest: target.CallABIDigest, LogicalCallABIDigest: target.LogicalCallABIDigest,
	}
	if binding != nil {
		call.RequiresMemDomain = true
		call.MemoryDomainLocal = fn.MemoryDomainLocal
		call.AllocatorAuthorityLocal = fn.AllocatorAuthorityLocal
	}
	fn.Instrs = append(fn.Instrs, call)
	for i := target.ReturnSlots - 1; i >= 0; i-- {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: params + i})
	}
	fn.Instrs = append(fn.Instrs,
		ir.IRInstr{Kind: ir.IRLocalAddr, Local: params},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(target.ReturnSlots)},
		ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.ActorFutureCompleteSymbol, ArgSlots: 2},
		ir.IRInstr{Kind: ir.IRConstI32},
		ir.IRInstr{Kind: ir.IRReturn})
	return fn
}
