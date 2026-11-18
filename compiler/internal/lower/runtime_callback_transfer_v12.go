package lower

import (
	"fmt"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) runtimeCallbackTransferOperationV12(
	call *frontend.CallExpr,
) (plir.Operation, *plir.RuntimeCallbackTransferProofV12, bool, error) {
	if l == nil || call == nil || l.canonicalRelease == nil {
		return plir.Operation{}, nil, false, nil
	}
	source := releaseSource(call.At)
	var operation plir.Operation
	var proof *plir.RuntimeCallbackTransferProofV12
	for _, candidate := range l.canonicalRelease.operations {
		if candidate.Source != source || candidate.RuntimeCallbackTransferV12 == nil {
			continue
		}
		if proof != nil {
			return plir.Operation{}, nil, false, fmt.Errorf(
				"%s: runtime callback transfer has ambiguous PLIR operations",
				frontend.FormatPos(call.At),
			)
		}
		operation = candidate
		proof = candidate.RuntimeCallbackTransferV12
	}
	if proof == nil {
		return plir.Operation{}, nil, false, nil
	}
	if proof.CallableName != call.Name || proof.OperationID != operation.ID ||
		proof.OperationSource != source {
		return plir.Operation{}, nil, false, fmt.Errorf(
			"%s: runtime callback transfer PLIR identity changed",
			frontend.FormatPos(call.At),
		)
	}
	return operation, proof, true, nil
}

func (l *lowerer) validateRuntimeCallbackTargetSetV12(
	call *frontend.CallExpr,
	local semantics.LocalInfo,
	targets []string,
) error {
	operation, proof, found, err := l.runtimeCallbackTransferOperationV12(call)
	if err != nil || !found {
		return err
	}
	if operation.CallDispatch != plir.CallDispatchIndirect ||
		len(operation.ReleaseUses) != 1 ||
		operation.ReleaseUses[0].Role != plir.ReleaseUseConsume ||
		operation.ReleaseUses[0].BindingID != proof.BindingID {
		return fmt.Errorf(
			"%s: runtime callback transfer consume proof changed",
			frontend.FormatPos(call.At),
		)
	}
	if len(targets) != 1 {
		return fmt.Errorf(
			("%s: runtime callback transfer requires one authenticated unowned target; " +
				"target set has %d entries"),
			frontend.FormatPos(call.At),
			len(targets),
		)
	}
	if !local.FunctionTypeValue || local.Mutable || local.FunctionValue != "" ||
		local.GenericFunctionValue || local.FunctionHandleValue ||
		local.FunctionEnumPayload || len(local.FunctionCaptures) != 0 ||
		len(local.FunctionEscapeCaptures) != 0 ||
		local.FunctionTouchesMutableGlobals {
		return fmt.Errorf(
			"%s: runtime callback transfer target storage is not unowned",
			frontend.FormatPos(call.At),
		)
	}
	localDigest, err := runtimeCallbackCallableDigestV12(
		local.FunctionParamTypes,
		local.FunctionParamOwnership,
		local.FunctionReturnType,
		local.FunctionReturnOwnership,
		local.FunctionThrowsType,
		local.FunctionEffects,
	)
	if err != nil || localDigest != proof.CallableContractDigest {
		return fmt.Errorf(
			"%s: runtime callback transfer local callable contract changed",
			frontend.FormatPos(call.At),
		)
	}
	target := targets[0]
	sig, found := l.funcs[target]
	if !found || !sig.ReleaseContractLocal || sig.Async || sig.Generic ||
		sig.ThrowsType != "" || sig.TouchesMutableGlobals || len(sig.Effects) != 0 ||
		len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		sig.ParamTypes[0] != proof.SourceType || sig.ParamOwnership[0] != "consume" ||
		sig.ReturnType != "i32" || sig.ReturnOwnership != "" ||
		sig.ReleaseLifecycleUnsupported != "" ||
		len(sig.ParamReleaseDescriptors) != 1 ||
		sig.ParamReleaseDescriptors[0] == nil ||
		sig.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete ||
		sig.ParamReleaseDescriptors[0].DescriptorID != proof.RootDescriptorID {
		return fmt.Errorf(
			"%s: runtime callback target %q lacks the exact consume contract",
			frontend.FormatPos(call.At),
			target,
		)
	}
	targetDigest, err := runtimeCallbackCallableDigestV12(
		sig.ParamTypes,
		sig.ParamOwnership,
		sig.ReturnType,
		sig.ReturnOwnership,
		sig.ThrowsType,
		sig.Effects,
	)
	if err != nil || targetDigest != proof.CallableContractDigest {
		return fmt.Errorf(
			"%s: runtime callback target %q contract digest changed",
			frontend.FormatPos(call.At),
			target,
		)
	}
	return nil
}

func runtimeCallbackCallableDigestV12(
	params []string,
	ownership []string,
	result string,
	resultOwnership string,
	throws string,
	effects []string,
) (string, error) {
	return callabi.DeriveCallableTypeContractDigestV3(
		callabi.CallableTypeContractRequestV3{
			ParamTypes:      params,
			ParamOwnership:  ownership,
			ReturnType:      result,
			ReturnOwnership: resultOwnership,
			ThrowsType:      throws,
			Effects:         effects,
		},
	)
}

func (l *lowerer) emitRuntimeCallbackTransferCallV12(
	call *frontend.CallExpr,
	target string,
	sig semantics.FuncSig,
	instruction ir.IRInstr,
) (bool, error) {
	operation, proof, found, err := l.runtimeCallbackTransferOperationV12(call)
	if err != nil || !found {
		return false, err
	}
	if err := l.validateRuntimeCallbackTargetSetV12(
		call,
		l.locals[call.Name],
		[]string{target},
	); err != nil {
		return false, err
	}
	consume, produce, _, hasProduceToken, err := l.canonicalRelease.takeCallPlans(call.At)
	if err != nil {
		return false, err
	}
	remaining := l.canonicalRelease.takeRemainingCallLeafPlansV1(call.At)
	if consume.PlanID == "" || consume.ActionID != operation.ID ||
		consume.ActionSource != operation.Source ||
		consume.Role != string(plir.ReleaseUseConsume) ||
		consume.BindingID != proof.BindingID ||
		consume.BindingDigest != proof.BindingDigest ||
		consume.DescriptorID != proof.LeafDescriptorID ||
		produce.PlanID != "" || hasProduceToken || len(remaining) != 0 {
		return false, fmt.Errorf(
			"%s: runtime callback transfer release plan changed",
			frontend.FormatPos(call.At),
		)
	}
	binding, tokenLocal, found := l.canonicalRelease.bindingForRef(consume)
	if !found || binding.composite ||
		binding.storage != canonicalReleaseStorageAllocation ||
		binding.binding.ID != proof.BindingID ||
		binding.binding.Digest != proof.BindingDigest ||
		binding.binding.ValueID != proof.BindingValueID ||
		binding.binding.DescriptorID != proof.LeafDescriptorID || tokenLocal < 0 {
		return false, fmt.Errorf(
			"%s: runtime callback transfer owner token changed",
			frontend.FormatPos(call.At),
		)
	}
	if len(sig.ParamReleaseDescriptors) != 1 ||
		sig.ParamReleaseDescriptors[0] == nil ||
		sig.ParamReleaseDescriptors[0].DescriptorID != proof.RootDescriptorID {
		return false, fmt.Errorf(
			"%s: runtime callback transfer target release root changed",
			frontend.FormatPos(call.At),
		)
	}
	instruction.ReleaseConsumePlan = consume
	instruction.ConsumeOwnerTokenLocal = tokenLocal
	instruction.HasConsumeOwnerToken = true
	l.emitWithLeafPlansV1(instruction, nil)
	return true, nil
}
