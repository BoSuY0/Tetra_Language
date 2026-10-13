package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// CheckedOptionalConsumeReturnV4 proves a single, unchanged optional owner
// crosses the existing consume/result token ABI. It authorizes no conversion,
// partial move, unwind, allocation, or additional return path.
func CheckedOptionalConsumeReturnV4(
	fn CheckedFunc, funcs map[string]FuncSig, types map[string]*TypeInfo,
) (string, string, bool) {
	sig, found := funcs[fn.Name]
	if !found || !fn.ExplicitMemoryRuntimeV2 || fn.Decl == nil || fn.Async || sig.Async ||
		sig.Generic || fn.ThrowsType != "" || sig.ThrowsType != "" ||
		sig.ReleaseLifecycleUnsupported != "" || !sig.ReleaseContractLocal ||
		len(fn.Decl.Params) != 1 || len(fn.Decl.Body) != 1 || len(sig.ParamTypes) != 1 ||
		len(sig.ParamOwnership) != 1 || sig.ParamOwnership[0] != "consume" ||
		len(sig.ParamReleaseDescriptors) != 1 || sig.ReturnOwnership == "borrow" {
		return "", "", false
	}
	param := fn.Decl.Params[0]
	info := types[sig.ParamTypes[0]]
	if param.Name == "" || param.Ownership != "consume" || info == nil ||
		info.Kind != TypeOptional || info.SlotCount != 3 ||
		!ownedAllocationSliceType(info.ElemType) || sig.ReturnType != info.Name {
		return "", "", false
	}
	incoming, outgoing := sig.ParamReleaseDescriptors[0], sig.ReturnReleaseDescriptor
	if incoming == nil || outgoing == nil || incoming.Kind != releasecontract.DescriptorRefConcrete ||
		outgoing.Kind != releasecontract.DescriptorRefConcrete || incoming.DescriptorID == "" ||
		incoming.DescriptorID != outgoing.DescriptorID {
		return "", "", false
	}
	ret, returned := fn.Decl.Body[0].(*frontend.ReturnStmt)
	if !returned {
		return "", "", false
	}
	value, direct := ret.Value.(*frontend.IdentExpr)
	local, declared := fn.Locals[param.Name]
	if !direct || value.Name != param.Name || !declared || local.TypeName != info.Name ||
		local.SlotCount != 3 {
		return "", "", false
	}
	return param.Name, incoming.DescriptorID, true
}
