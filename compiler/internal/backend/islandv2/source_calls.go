package islandv2

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func validateSourceCallsV2(funcs []ir.IRFunc) error {
	reject := func(name string) error {
		if runtimeabi.IsIslandPrivateSymbolV2(name) {
			return fmt.Errorf("ISLANDV2002 compiler-private Island symbol %q cannot be named by source IR",
				name)
		}
		return nil
	}
	for _, fn := range funcs {
		if err := reject(fn.Name); err != nil {
			return err
		}
		if err := reject(fn.ExportName); err != nil {
			return err
		}
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRCall || instr.Kind == ir.IRSymAddr {
				if err := reject(instr.Name); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
