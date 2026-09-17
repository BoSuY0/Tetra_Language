package semantics

import "tetra_language/compiler/internal/frontend"

// IsMemoryRawOwnerCallV3 admits direct local calls with named arguments. This
// source shape still requires an independent lifetime and callee contract proof.
func IsMemoryRawOwnerCallV3(call *frontend.CallExpr, funcs map[string]FuncSig) bool {
	if call == nil {
		return false
	}
	sig, ok := funcs[call.Name]
	if !ok || !sig.ReleaseContractLocal || len(call.Args) != len(sig.ParamTypes) {
		return false
	}
	contract, err := ProjectFunctionContractV1(call.Name, sig)
	if err != nil || !MemoryRawOwnerCallContractV3(contract, false) {
		return false
	}
	for _, arg := range call.Args {
		if name, ok := arg.(*frontend.IdentExpr); !ok || name.Name == "" {
			return false
		}
	}
	return true
}

// MemoryRawOwnerCallContractV3 describes the nonthrowing raw owner boundary.
// Source checking can precede root materialization; PLIR requires every root.
func MemoryRawOwnerCallContractV3(contract FunctionContractV1, requireRoots bool) bool {
	if contract.Async || contract.Generic || contract.Throws != nil ||
		contract.ReleaseLifecycleUnsupported != "" || !memoryRawCallScalarV3(contract.Result.Type) ||
		contract.Result.Ownership != "owned" || contract.Result.ReleaseDescriptor != nil ||
		contract.Result.Callable != nil || len(contract.InoutSliceOwnerSummary) != 0 {
		return false
	}
	mem, owned := false, false
	for _, effect := range contract.Effects {
		mem = mem || effect == "mem"
	}
	for _, param := range contract.Params {
		if param.Callable != nil {
			return false
		}
		switch param.Type {
		case "raw.Allocator", "raw.Allocation":
			if param.Ownership == "borrow" && param.Type == "raw.Allocator" {
				if param.ReleaseDescriptor != nil {
					return false
				}
				continue
			}
			if param.Ownership != "consume" ||
				(requireRoots || param.ReleaseDescriptor != nil) &&
					!MemoryRawReleaseReferenceMatchesV1(param.Type, param.ReleaseDescriptor) {
				return false
			}
			owned = true
		case "cap.mem", "Int", "Bool", "bool", "u8", "u16", "i32", "u64":
			if param.Ownership != "owned" || param.ReleaseDescriptor != nil {
				return false
			}
		default:
			return false
		}
	}
	return mem && owned
}

func memoryRawCallScalarV3(name string) bool {
	switch name {
	case "Int", "Bool", "bool", "u8", "u16", "i32", "u64":
		return true
	default:
		return false
	}
}
