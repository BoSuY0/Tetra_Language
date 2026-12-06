package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/scalar"
)

func AssemblyScalar(name string, types map[string]*TypeInfo) scalar.Kind {
	if _, _, pointer := RawPointerElement(name); pointer || isRawAddress(name) {
		return ScalarKind("usize", types)
	}
	if name == "bool" {
		return scalar.U8
	}
	return ScalarKind(name, types)
}

func checkAssembly(
	e *frontend.CallExpr, locals map[string]LocalInfo, types map[string]*TypeInfo,
	check func(frontend.Expr) (string, error),
) error {
	spec, err := frontend.DecodeInlineAssembly(e)
	if err != nil {
		return err
	}
	outputs := make(map[string]bool)
	for _, operand := range spec.Operands {
		var name string
		if operand.Mode == "in" {
			name, err = check(operand.Value)
			if err != nil {
				return err
			}
		} else {
			id, ok := operand.Value.(*frontend.IdentExpr)
			if !ok {
				return fmt.Errorf("%s: asm output needs a mutable local or _",
					frontend.FormatPos(operand.Value.Pos()))
			}
			if id.Name == "_" {
				if operand.Register == "reg" {
					return fmt.Errorf("%s: a discarded asm output needs a fixed register",
						frontend.FormatPos(id.At))
				}
				continue
			}
			info, exists := locals[id.Name]
			if !exists || !info.Mutable || info.ActorField || outputs[id.Name] {
				return fmt.Errorf("%s: asm output %q must be a distinct mutable local",
					frontend.FormatPos(id.At), id.Name)
			}
			outputs[id.Name] = true
			name = info.TypeName
		}
		if !AssemblyScalar(name, types).Integer() {
			return fmt.Errorf("%s: asm register operands need integer or raw pointer values",
				frontend.FormatPos(operand.Value.Pos()))
		}
	}
	return nil
}
