package wasmcore

import (
	"fmt"

	"tetra_language/compiler/ir/model"
)

// The Web linker defines one private linear memory. All ordinary loads, stores,
// and slice allocation use memory index 0. A call cannot replace that domain
// or carry authority from a native Memory Runtime ABI.
func validateInstanceMemoryFunction(fn ir.IRFunc) error {
	if fn.RequiresMemDomain || fn.RequiresPrivacyContext ||
		fn.RequiresCallABIDigest || fn.CallABIDigest != "" {
		return instanceMemoryError(fn.Name)
	}
	for _, param := range fn.OwnedParams {
		if param.HasOwnerToken {
			return instanceMemoryError(fn.Name)
		}
	}
	return validateInstanceMemoryInstructions(fn.Name, fn.Instrs)
}

func validateInstanceMemoryInstructions(name string, body []ir.IRInstr) error {
	for _, i := range body {
		if i.RequiresMemDomain || i.RequiresPrivacyContext || i.CallABIDigest != "" ||
			i.HasOwnerToken || i.HasGuardedConsumeTransportV2 ||
			i.ReacquiresProcessRootMemoryBinding {
			return instanceMemoryError(name)
		}
	}
	return nil
}

func instanceMemoryError(name string) error {
	return fmt.Errorf("wasm32-web: function %q requires a native memory or owner-token ABI", name)
}
