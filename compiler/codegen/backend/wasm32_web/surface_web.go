package wasm32_web

import (
	"fmt"
	"slices"

	"tetra_language/compiler/ir/model"
)

const (
	surfaceWebModule = "tetra_surface_web_v1"
	surfaceWebSymbol = "tetra_surface_web"
)

var surfaceWebSignature = wasmFunctionSignature{ParamSlots: 6, ReturnSlots: 1}

// Lower only the fixed browser command ABI. All other C operations still fail
// the Wasm core's C ABI check. This does not enable arbitrary Web imports.
func lowerSurfaceWebCalls(funcs []ir.IRFunc) ([]ir.IRFunc, error) {
	var out []ir.IRFunc
	for f, fn := range funcs {
		var instructions []ir.IRInstr
		for i, call := range fn.Instrs {
			if call.Kind != ir.IRCall || call.Name != surfaceWebSymbol {
				continue
			}
			if !isSurfaceWebCall(call) {
				return nil, fmt.Errorf("wasm32-web: invalid signature for %s", surfaceWebSymbol)
			}
			if instructions == nil {
				instructions = slices.Clone(fn.Instrs)
			}
			instructions[i].CABI = nil
		}
		if instructions != nil {
			if out == nil {
				out = slices.Clone(funcs)
			}
			out[f].Instrs = instructions
		}
	}
	if out == nil {
		return funcs, nil
	}
	return out, nil
}

func isSurfaceWebCall(call ir.IRInstr) bool {
	abi := call.CABI
	if abi == nil || call.CAddress || abi.Indirect || abi.Variadic ||
		call.ArgSlots != surfaceWebSignature.ParamSlots ||
		call.RetSlots != surfaceWebSignature.ReturnSlots ||
		abi.CheckSlots(call.ArgSlots, call.RetSlots) != nil ||
		abi.Return.Scalar != "i32" || abi.Return.Size != 4 {
		return false
	}
	for i, param := range abi.Params {
		if i%2 == 0 {
			if param.Scalar != "ptr" || param.Size != 4 && param.Size != 8 {
				return false
			}
		} else if param.Scalar != "i32" || param.Size != 4 {
			return false
		}
	}
	return true
}
