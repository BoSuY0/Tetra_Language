package semantics

import "tetra_language/compiler/internal/frontend"

func (a *canonicalAggregateAdmissionV1) inoutAllocationAssignmentV1(
	stmt *frontend.AssignStmt, sig FuncSig,
) bool {
	target, targetOK := stmt.Target.(*frontend.IdentExpr)
	source, sourceOK := stmt.Value.(*frontend.IdentExpr)
	if !targetOK || !sourceOK || target.Name == source.Name {
		return false
	}
	targetIndex, sourceIndex := -1, -1
	for index, param := range a.fn.Decl.Params {
		if param.Name == target.Name && param.Ownership == "inout" {
			targetIndex = index
		}
		if param.Name == source.Name && param.Ownership == "consume" {
			sourceIndex = index
		}
	}
	return targetIndex >= 0 && sourceIndex >= 0 &&
		targetIndex < len(sig.ParamReleaseDescriptors) &&
		sourceIndex < len(sig.ParamReleaseDescriptors) &&
		sig.ParamReleaseDescriptors[targetIndex] != nil &&
		sig.ParamReleaseDescriptors[sourceIndex] != nil &&
		sig.ParamReleaseDescriptors[targetIndex].DescriptorID ==
			sig.ParamReleaseDescriptors[sourceIndex].DescriptorID &&
		a.aggregate(sig.ParamTypes[targetIndex])
}
