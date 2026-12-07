package arm64

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
)

// Signature describes the legalized slot types that use the SIMD/FP bank.
// Other slots use the integer bank. Slots beyond either bank go on the stack.
type Signature struct {
	Params []scalar.Kind
	Result scalar.Kind
}

type location struct {
	reg, stack int
	floating   bool
	wide       bool
}

func arguments(sig Signature, count int) ([]location, int) {
	locs := make([]location, count)
	gpr, fp, stack := 0, 0, 0
	for i := range locs {
		a := location{reg: -1, stack: -1}
		if i < len(sig.Params) && sig.Params[i].Float() {
			a.floating, a.wide = true, sig.Params[i] == scalar.F64
			if fp < 8 {
				a.reg = fp
				fp++
			}
		} else if gpr < 8 {
			a.reg = gpr
			gpr++
		}
		if a.reg < 0 {
			a.stack = stack
			stack += 8
		}
		locs[i] = a
	}
	return locs, stack
}

func validateABI(fn ir.IRFunc) error {
	if fn.LocalSlots < fn.ParamSlots || fn.ParamSlots < 0 || fn.ReturnSlots < 0 ||
		fn.ReturnSlots > 2 || fn.ParamSlots > 256 || fn.LocalSlots > 3000 {
		return fmt.Errorf("unsupported ARM64 function frame or return size in %q", fn.Name)
	}
	if fn.RequiresCallABIDigest || fn.RequiresMemDomain || fn.RequiresPrivacyContext {
		return fmt.Errorf("ARM64 has no physical adapter for %q's protected call ABI", fn.Name)
	}
	if ir.UsesCABI(fn) {
		return fmt.Errorf("ARM64 executable backend does not yet link external C declarations")
	}
	return nil
}
