package lower

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) lowerAssembly(e *frontend.CallExpr) error {
	spec, err := frontend.DecodeInlineAssembly(e)
	if err != nil {
		return err
	}
	asm := &ir.InlineAssembly{
		Template: spec.Template, ClobberC: spec.ClobberC, NoMem: spec.Options["nomem"],
		NoStack: spec.Options["nostack"], PreservesFlags: spec.Options["preserves_flags"],
		Volatile: spec.Options["volatile"],
	}
	var outputs []int
	inputs := 0
	for _, arg := range spec.Operands {
		operand := ir.AssemblyOperand{Mode: arg.Mode, Register: arg.Register}
		if arg.Mode == "in" {
			name, err := l.inferExprType(arg.Value)
			if err != nil {
				return err
			}
			operand.Kind = semantics.AssemblyScalar(name, l.types)
			slots, err := l.lowerExpr(arg.Value)
			if err != nil {
				return err
			}
			if slots != 1 {
				return fmt.Errorf("%s: asm register input needs one scalar", frontend.FormatPos(e.At))
			}
			inputs++
		} else if id := arg.Value.(*frontend.IdentExpr); id.Name == "_" {
			operand.Discard = true
		} else {
			local := l.locals[id.Name]
			operand.Kind = semantics.AssemblyScalar(local.TypeName, l.types)
			outputs = append(outputs, local.Base)
		}
		asm.Operands = append(asm.Operands, operand)
	}
	l.emit(ir.IRInstr{Kind: ir.IRInlineAssembly, Assembly: asm,
		ArgSlots: inputs, RetSlots: len(outputs), Pos: e.At})
	for i := len(outputs) - 1; i >= 0; i-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: outputs[i], Pos: e.At})
	}
	return nil
}
