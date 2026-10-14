package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A checked, non-consuming bare-Island alias return names the original claim.
// It does not adopt a second birth or retire the caller's capability.
func (b *builder) bindIslandAliasCallResultV10(
	call *frontend.CallExpr, target string, sig semantics.FuncSig,
) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.frameIsReleaseQuarantinedV1() || call == nil || len(call.Args) != 1 || target == "" ||
		!sig.ReleaseContractLocal || sig.Async || sig.ThrowsType != "" ||
		sig.ReleaseLifecycleUnsupported != "" || sig.ReturnType != "island" ||
		sig.ReturnOwnership != "" || len(sig.ParamTypes) != 1 || sig.ParamTypes[0] != "island" ||
		len(sig.ParamOwnership) != 1 || sig.ParamOwnership[0] != "" ||
		sig.ReturnResourceParam != 0 || sig.ReturnResourcePath != "" {
		return false
	}
	for path, sources := range sig.ReturnResourceSummary {
		if path != "" || len(sources) != 1 || sources[0].ParamIndex != 0 ||
			sources[0].ParamPath != "" {
			return false
		}
	}
	input := exprPath(call.Args[0])
	binding, held := b.releaseBindingForValue(input)
	if !held || binding.TypeName != "island" || b.typeNameForValuePath(target) != "island" {
		return false
	}
	if ref := sig.ReturnReleaseDescriptor; ref != nil &&
		(ref.Kind != releasecontract.DescriptorRefConcrete || ref.DescriptorID != binding.DescriptorID) {
		return false
	}
	b.bindAggregateReleaseAliasV1(target, input)
	b.rememberIslandTokenAlias(target, call.Args[0])
	return true
}
