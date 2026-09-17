package lower

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
)

type canonicalRawLoanV1 struct {
	local  int
	owner  string
	scope  string
	parent string
}

type canonicalRawLoanGroupV1 struct {
	instrs []ir.IRInstr
	birth  string
	clear  string
}

func (f *canonicalReleaseFunction) installRawLoanLocalsV1(l *lowerer) error {
	f.rawLoansV1 = map[string]canonicalRawLoanV1{}
	for _, op := range f.rawLoanOpsV1 {
		if !f.rawTryV1 || !l.inheritedMemoryCallABIV3 || op.RawBorrow == nil || len(op.Outputs) != 1 {
			return fmt.Errorf("lower: raw loan lacks canonical source ownership")
		}
		id := op.Outputs[0]
		local, exists := l.locals[strings.TrimPrefix(id, "local:")]
		owner := f.bindings[op.RawBorrow.BindingID]
		if !exists || !strings.HasPrefix(id, "local:") || local.TypeName != "ptr" ||
			local.SlotCount != 1 || local.Base < 2 ||
			owner.storage != canonicalReleaseStorageRawAllocation || owner.slots != 5 {
			return fmt.Errorf("lower: raw loan local differs from its source binding")
		}
		if _, duplicate := f.rawLoansV1[id]; duplicate {
			return fmt.Errorf("lower: repeated raw loan output")
		}
		f.rawLoansV1[id] = canonicalRawLoanV1{
			local: local.Base, owner: owner.binding.ID,
			scope: op.RawBorrow.Scope, parent: op.RawBorrow.Parent,
		}
	}
	return nil
}

func (l *lowerer) lowerRawLoanLetV1(stmt *frontend.LetStmt) (bool, error) {
	f := l.canonicalRelease
	if f == nil {
		return false, nil
	}
	source := releaseSource(stmt.At)
	call, isCall := stmt.Value.(*frontend.CallExpr)
	if isCall {
		call = lowerCallExprWithBuiltinAlias(call)
		source = releaseSource(call.At)
	}
	op, exists := f.rawLoanOpsV1[source]
	if !exists {
		return false, nil
	}
	id := "local:" + stmt.Name
	loan, exists := f.rawLoansV1[id]
	if !exists || len(op.Outputs) != 1 || op.Outputs[0] != id {
		return true, fmt.Errorf("lower: raw loan output differs from its planned local")
	}
	input := f.bindings[loan.owner].local
	if loan.parent == "" {
		if !isCall || call.Name != "core.borrow_raw" || len(call.Args) != 1 ||
			rawLoanArgumentPathV1(call.Args[0]) != f.bindings[loan.owner].localName {
			return true, fmt.Errorf("lower: raw projection differs from its live owner")
		}
	} else {
		parent, ok := f.rawLoansV1[loan.parent]
		if !ok || isCall || parent.owner != loan.owner ||
			rawLoanArgumentPathV1(stmt.Value) != strings.TrimPrefix(loan.parent, "local:") {
			return true, fmt.Errorf("lower: raw alias differs from its live parent")
		}
		input = parent.local
	}
	start := len(l.instrs)
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: input, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: loan.local, Pos: stmt.At})
	return true, l.freezeRawLoanGroupV1(op.ID, start, id, "")
}

func (l *lowerer) lowerRawLoanAccessV1(call *frontend.CallExpr) (int, error) {
	f := l.canonicalRelease
	op := f.rawAccessOpsV1[releaseSource(call.At)]
	if !f.rawTryV1 || !l.inheritedMemoryCallABIV3 || op.RawAccess == nil ||
		op.CallTarget != call.Name || len(call.Args) != len(op.Inputs) {
		return 0, fmt.Errorf("lower: raw access differs from its source proof")
	}
	loan, exists := f.rawLoansV1[op.RawAccess.Borrow]
	if !exists {
		return 0, fmt.Errorf("lower: raw access has no local loan")
	}
	for i, arg := range call.Args {
		if path := rawLoanArgumentPathV1(arg); path == "" || path != op.Inputs[i] {
			return 0, fmt.Errorf("lower: raw access operand differs from its source proof")
		}
	}
	kinds := map[string]ir.IRInstrKind{
		"core.load_i32": ir.IRRawLoadI32V1, "core.store_i32": ir.IRRawStoreI32V1,
		"core.load_u8": ir.IRRawLoadU8V1, "core.store_u8": ir.IRRawStoreU8V1,
	}
	kind, exists := kinds[call.Name]
	if !exists {
		return 0, fmt.Errorf("lower: unsupported raw scalar access")
	}
	owner := f.bindings[loan.owner]
	start := len(l.instrs)
	for _, local := range []int{owner.local, owner.local + 2, loan.local} {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: local, Pos: call.At})
	}
	for _, arg := range call.Args[1:] {
		slots, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if slots != 1 {
			return 0, fmt.Errorf("lower: raw scalar access operand width differs")
		}
	}
	l.emit(ir.IRInstr{Kind: kind, Pos: call.At})
	return 1, l.freezeRawLoanGroupV1(op.ID, start, "", "")
}

func rawLoanArgumentPathV1(expr frontend.Expr) string {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		return e.Name
	case *frontend.NumberExpr:
		return fmt.Sprintf("%d", e.Value)
	case *frontend.UnaryExpr:
		if number, ok := e.X.(*frontend.NumberExpr); ok && e.Op == frontend.TokenMinus {
			return fmt.Sprintf("-%d", number.Value)
		}
	}
	return ""
}

func (l *lowerer) emitRawLoanCleanupV1(edge string, pos frontend.Position) error {
	f := l.canonicalRelease
	var ids []string
	for id, loan := range f.rawLoansV1 {
		if edge != "block" || loan.scope == releaseSource(pos) {
			ids = append(ids, id)
		}
	}
	return l.emitRawLoanClearsV1(ids, edge, pos)
}

func (l *lowerer) emitRawOwnerLoanCleanupV1(owner, edge string, pos frontend.Position) error {
	var ids []string
	for id, loan := range l.canonicalRelease.rawLoansV1 {
		if loan.owner == owner {
			ids = append(ids, id)
		}
	}
	return l.emitRawLoanClearsV1(ids, "owner-"+edge, pos)
}

func (l *lowerer) emitRawLoanClearsV1(ids []string, edge string, pos frontend.Position) error {
	f := l.canonicalRelease
	sort.Strings(ids)
	for _, id := range ids {
		start := len(l.instrs)
		l.emit(ir.IRInstr{Kind: ir.IRConstU64, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: f.rawLoansV1[id].local, Pos: pos})
		group := "raw-loan-clear:" + edge + ":" + releaseSource(pos) + ":" + id
		if err := l.freezeRawLoanGroupV1(group, start, "", id); err != nil {
			return err
		}
	}
	return nil
}

func (l *lowerer) freezeRawLoanGroupV1(id string, start int, birth, clear string) error {
	f := l.canonicalRelease
	if f.rawLoanGroupsV1 == nil {
		f.rawLoanGroupsV1 = map[string]canonicalRawLoanGroupV1{}
	}
	if id == "" || start >= len(l.instrs) || len(f.rawLoanGroupsV1[id].instrs) != 0 {
		return fmt.Errorf("lower: repeated or empty raw loan instruction group")
	}
	for index := start; index < len(l.instrs); index++ {
		instr := &l.instrs[index]
		if instr.HasReleaseAuthorityV1() && !instr.Kind.IsRawScalarAccessV1() ||
			instr.Kind == ir.IRLabel || instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero ||
			instr.Kind == ir.IRReturn || instr.Kind == ir.IRCall {
			return fmt.Errorf("lower: raw loan instruction group is not closed")
		}
		instr.RawLoanGroupV1 = id
	}
	f.rawLoanGroupsV1[id] = canonicalRawLoanGroupV1{
		instrs: append([]ir.IRInstr(nil), l.instrs[start:]...), birth: birth, clear: clear,
	}
	f.rawLoanGroupOrderV1 = append(f.rawLoanGroupOrderV1, id)
	return nil
}

// Exact groups protect the complete pointer/extent/capability operand sequence,
// not just the final dereference opcode. Their authority markers also anchor
// them in the final function's source-derived control-flow skeleton.
func (f *canonicalReleaseFunction) verifyRawLoanGroupsV1(fn ir.IRFunc) (map[int]bool, error) {
	fail := func() (map[int]bool, error) {
		return nil, fmt.Errorf("lower: %s raw loan instruction proof differs", fn.Name)
	}
	locals := map[int]bool{}
	for _, loan := range f.rawLoansV1 {
		if locals[loan.local] || loan.local < 2 || loan.local < fn.ParamSlots ||
			loan.local >= fn.LocalSlots {
			return fail()
		}
		locals[loan.local] = true
		for _, binding := range f.bindings {
			if loan.local >= binding.local && loan.local < binding.local+binding.slots {
				return fail()
			}
		}
	}
	covered, seen := map[int]bool{}, map[string]bool{}
	order := 0
	for index := 0; index < len(fn.Instrs); index++ {
		instr := fn.Instrs[index]
		id := instr.RawLoanGroupV1
		if id == "" {
			if instr.Kind.IsRawScalarAccessV1() || locals[instr.Local] &&
				(instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal) {
				return fail()
			}
			continue
		}
		group := f.rawLoanGroupsV1[id]
		end := index + len(group.instrs)
		if !f.rawTryV1 || !fn.UsesInheritedMemoryBindingV3 || seen[id] ||
			len(group.instrs) == 0 || end > len(fn.Instrs) || order >= len(f.rawLoanGroupOrderV1) ||
			f.rawLoanGroupOrderV1[order] != id || !reflect.DeepEqual(fn.Instrs[index:end], group.instrs) {
			return fail()
		}
		seen[id] = true
		order++
		for i := index; i < end; i++ {
			covered[i] = true
		}
		index = end - 1
	}
	if order != len(f.rawLoanGroupOrderV1) {
		return fail()
	}
	for _, ops := range []map[string]plir.Operation{f.rawLoanOpsV1, f.rawAccessOpsV1} {
		for _, op := range ops {
			if !seen[op.ID] {
				return fail()
			}
		}
	}
	return covered, nil
}
