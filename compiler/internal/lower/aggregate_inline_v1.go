package lower

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// Inline allocation headers need distinct storage while their containing
// aggregate is still being evaluated, including during an overwrite.
func canonicalInlineAllocationBindingV1(
	checked semantics.CheckedFunc, fn plir.Function,
	binding releasecontract.ReleaseBindingV1, types map[string]*semantics.TypeInfo,
) bool {
	valuePath := strings.TrimPrefix(binding.ValueID, "alloc_intent:")
	name, source, inline := strings.Cut(valuePath, "$inline")
	line, column, positioned := strings.Cut(source, "_")
	lineNumber, lineErr := strconv.Atoi(line)
	columnNumber, columnErr := strconv.Atoi(column)
	if !inline || !positioned || lineErr != nil || columnErr != nil ||
		lineNumber <= 0 || columnNumber <= 0 {
		return false
	}
	path := strings.Split(name, ".")
	if len(path) < 2 || !canonicalOwnedSliceType(binding.TypeName) {
		return false
	}
	local, ok := checked.Locals[path[0]]
	if !ok {
		return false
	}
	typeName := local.TypeName
	for _, segment := range path[1:] {
		info := types[typeName]
		if info == nil || info.Kind != semantics.TypeStruct {
			return false
		}
		typeName = ""
		for _, field := range info.Fields {
			if field.Name == segment {
				typeName = field.TypeName
				break
			}
		}
	}
	if typeName != binding.TypeName {
		return false
	}
	for _, op := range fn.Ops {
		for _, row := range op.AggregateConstructor {
			if row.SourceBindingID == binding.ID && row.SourceOrigin == "" &&
				len(binding.Tokens) == 1 && row.SourceTokenValueID == binding.Tokens[0].TokenValueID {
				return true
			}
		}
	}
	return false
}

func (l *lowerer) storeInlineAllocationHeaderV1(expr frontend.Expr) error {
	if l.canonicalRelease == nil || len(l.instrs) == 0 {
		return nil
	}
	call, isCall := expr.(*frontend.CallExpr)
	if !isCall {
		return nil
	}
	instr := l.instrs[len(l.instrs)-1]
	binding, tokenLocal, ok := l.canonicalRelease.bindingForRef(instr.ReleasePlan)
	if !ok || !binding.inline || instr.Pos != expr.Pos() {
		return nil
	}
	if binding.slots != 2 || binding.local < 0 {
		return fmt.Errorf("lower: inline allocation lacks an exact header store boundary")
	}
	l.callResultOwnerTokens[call] = tokenLocal
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + 1, Pos: expr.Pos()})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local, Pos: expr.Pos()})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: expr.Pos()})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + 1, Pos: expr.Pos()})
	return nil
}
