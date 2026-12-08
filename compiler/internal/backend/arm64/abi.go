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
	reg, stack, bytes int
	kind              scalar.Kind
}

func (p *program) arguments(sig Signature, count int) ([]location, int) {
	locs := make([]location, count)
	gpr, fp, stack := 0, 0, 0
	packed := p.config.Target == "macos-arm64"
	for i := range locs {
		a := location{reg: -1, stack: -1}
		if i < len(sig.Params) {
			a.kind = sig.Params[i]
		}
		if a.kind.Float() {
			if fp < 8 {
				a.reg = fp
				fp++
			}
		} else if gpr < 8 {
			a.reg = gpr
			gpr++
		}
		if a.reg < 0 {
			a.bytes = 8
			if width := a.kind.Bits(); packed && width != 0 {
				a.bytes = width / 8
			}
			stack = (stack + a.bytes - 1) &^ (a.bytes - 1)
			a.stack = stack
			stack += a.bytes
		}
		locs[i] = a
	}
	// Darwin packs individual arguments. The next frame slot still needs to
	// start at an eight-byte boundary. emit rounds the complete frame to 16 bytes.
	return locs, (stack + 7) &^ 7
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
