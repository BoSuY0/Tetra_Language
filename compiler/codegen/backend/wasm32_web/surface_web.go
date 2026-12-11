package wasm32_web

import (
	"fmt"
	"slices"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

const (
	surfaceWebModule = "tetra_surface_web_v1"
	surfaceWebSymbol = runtimeabi.SurfaceWebDispatchSymbol
	surfaceWebPoll   = runtimeabi.SurfaceWebPollSymbol
)

var surfaceWebImports = [...]wasmImportSpec{
	{Module: surfaceWebModule, Name: surfaceWebSymbol, ParamSlots: 6, ReturnSlots: 1},
	{Module: surfaceWebModule, Name: surfaceWebPoll, ParamSlots: 1, ReturnSlots: 1},
}

// HasSurfaceFrameLoop reports whether the program waits for browser frames.
func HasSurfaceFrameLoop(obj *Object) bool {
	return hasSurfaceImport(obj, surfaceWebPoll)
}

// HasSurfaceDispatch reports whether the program sends browser host packets.
func HasSurfaceDispatch(obj *Object) bool {
	return hasSurfaceImport(obj, surfaceWebSymbol)
}

func hasSurfaceImport(obj *Object, name string) bool {
	for _, fn := range obj.Functions {
		for _, instr := range fn.Instrs {
			if instr.Kind == ir.IRCall && instr.Name == name {
				return true
			}
		}
	}
	return false
}

func wasmSurfaceWebSignature(name string) (wasmFunctionSignature, bool) {
	for _, spec := range surfaceWebImports {
		if name == spec.Name {
			return wasmFunctionSignature{ParamSlots: spec.ParamSlots, ReturnSlots: spec.ReturnSlots},
				true
		}
	}
	return wasmFunctionSignature{}, false
}

// Lower only the fixed browser host ABI. All other C operations still fail
// the Wasm core's C ABI check. This does not enable arbitrary Web imports.
func lowerSurfaceWebCalls(funcs []ir.IRFunc) ([]ir.IRFunc, error) {
	var out []ir.IRFunc
	for f, fn := range funcs {
		var instructions []ir.IRInstr
		for i, call := range fn.Instrs {
			sig, ok := wasmSurfaceWebSignature(call.Name)
			if call.Kind != ir.IRCall || !ok {
				continue
			}
			if !isSurfaceWebCall(call, sig) {
				return nil, fmt.Errorf("wasm32-web: invalid signature for %s", call.Name)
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

func isSurfaceWebCall(call ir.IRInstr, sig wasmFunctionSignature) bool {
	abi := call.CABI
	if abi == nil || call.CAddress || abi.Indirect || abi.Variadic ||
		call.ArgSlots != sig.ParamSlots || call.RetSlots != sig.ReturnSlots ||
		abi.CheckSlots(call.ArgSlots, call.RetSlots) != nil ||
		abi.Return.Scalar != "i32" || abi.Return.Size != 4 {
		return false
	}
	for i, param := range abi.Params {
		if call.Name == surfaceWebSymbol && i%2 == 0 {
			if param.Scalar != "ptr" || param.Size != 4 && param.Size != 8 {
				return false
			}
		} else if param.Scalar != "i32" || param.Size != 4 {
			return false
		}
	}
	return true
}
