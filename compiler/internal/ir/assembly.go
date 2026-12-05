package ir

import "tetra_language/compiler/internal/scalar"

type AssemblyOperand struct {
	Mode     string
	Register string
	Kind     scalar.Kind
	Discard  bool
}

// InlineAssembly is immutable once lowering attaches it to an instruction.
type InlineAssembly struct {
	Template       string
	Operands       []AssemblyOperand
	NoMem          bool
	NoStack        bool
	PreservesFlags bool
	Volatile       bool
	ClobberC       bool
}
