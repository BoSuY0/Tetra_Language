package model

import (
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

type surfaceTextCertificateV1 = runtimeabi.SurfaceTextIntrinsicCertificateV1

func BindFuncSigSurfaceTextIntrinsicV1(
	name string,
	registry string,
	sig *FuncSig,
	types map[string]*TypeInfo,
) error {
	if sig == nil {
		return fmt.Errorf("Surface Text function %q has no signature", name)
	}
	shape, err := surfaceTextFunctionShapeFromFuncSigV1(name, registry, *sig, nil, types)
	if err != nil {
		return err
	}
	certificate, err := runtimeabi.BindSurfaceTextIntrinsicCertificateV1(shape)
	if err != nil {
		return err
	}
	sig.SurfaceTextIntrinsicV1 = certificate
	return validateFuncSigSurfaceTextIntrinsicV1(name, *sig)
}

func validateFuncSigSurfaceTextIntrinsicV1(name string, sig FuncSig) error {
	certificate := sig.SurfaceTextIntrinsicV1
	if certificate == nil {
		return nil
	}
	if sig.ParamSlots != certificate.ParamSlots || sig.ReturnSlots != certificate.ReturnSlots {
		return fmt.Errorf(
			"%s: Surface Text slot contract mismatch params=%d/%d returns=%d/%d",
			name,
			sig.ParamSlots,
			certificate.ParamSlots,
			sig.ReturnSlots,
			certificate.ReturnSlots,
		)
	}
	shape, err := surfaceTextFunctionShapeFromFuncSigV1(
		name,
		certificate.Registry,
		sig,
		certificate,
		nil,
	)
	if err != nil {
		return err
	}
	if err := runtimeabi.ValidateSurfaceTextIntrinsicCertificateForShapeV1(
		*certificate,
		shape,
	); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

func validateFunctionContractSurfaceTextIntrinsicV1(contract FunctionContractV1) error {
	certificate := contract.SurfaceTextIntrinsicV1
	if certificate == nil {
		return nil
	}
	shape := runtimeabi.SurfaceTextFunctionShapeV1{
		Function:        contract.Name,
		Registry:        certificate.Registry,
		Public:          contract.Public,
		ParamNames:      make([]string, len(contract.Params)),
		ParamTypes:      make([]string, len(contract.Params)),
		ParamOwnership:  make([]string, len(contract.Params)),
		ParamSlots:      make([]int, len(certificate.Params)),
		ReturnType:      contract.Result.Type,
		ReturnOwnership: unnormalizeOwnership(contract.Result.Ownership),
		ReturnSlots:     certificate.ReturnSlots,
		Effects:         sortedEffectsCopy(contract.Effects),
	}
	if len(contract.Params) != len(certificate.Params) {
		return fmt.Errorf(
			"%s: Surface Text contract parameter count mismatch",
			contract.Name,
		)
	}
	for index, param := range contract.Params {
		shape.ParamNames[index] = param.Name
		shape.ParamTypes[index] = param.Type
		shape.ParamOwnership[index] = unnormalizeOwnership(param.Ownership)
		shape.ParamSlots[index] = certificate.Params[index].Slots
	}
	if err := runtimeabi.ValidateSurfaceTextIntrinsicCertificateForShapeV1(
		*certificate,
		shape,
	); err != nil {
		return fmt.Errorf("%s: %w", contract.Name, err)
	}
	return nil
}

func surfaceTextFunctionShapeFromFuncSigV1(
	name string,
	registry string,
	sig FuncSig,
	certificate *runtimeabi.SurfaceTextIntrinsicCertificateV1,
	types map[string]*TypeInfo,
) (runtimeabi.SurfaceTextFunctionShapeV1, error) {
	shape := runtimeabi.SurfaceTextFunctionShapeV1{
		Function:        name,
		Registry:        registry,
		Public:          sig.Public,
		ParamNames:      append([]string(nil), sig.ParamNames...),
		ParamTypes:      append([]string(nil), sig.ParamTypes...),
		ParamOwnership:  append([]string(nil), sig.ParamOwnership...),
		ParamSlots:      make([]int, len(sig.ParamTypes)),
		ReturnType:      sig.ReturnType,
		ReturnOwnership: sig.ReturnOwnership,
		ReturnSlots:     sig.ReturnSlots,
		Effects:         sortedEffectsCopy(sig.Effects),
	}
	if len(shape.ParamNames) != len(shape.ParamTypes) ||
		len(shape.ParamOwnership) != len(shape.ParamTypes) {
		return runtimeabi.SurfaceTextFunctionShapeV1{}, fmt.Errorf(
			"%s: Surface Text signature parameter metadata is incomplete",
			name,
		)
	}
	for index, typeName := range sig.ParamTypes {
		if types != nil {
			info := types[typeName]
			if info == nil || info.SlotCount <= 0 {
				return runtimeabi.SurfaceTextFunctionShapeV1{}, fmt.Errorf(
					"%s: Surface Text parameter %d type %q has no slot layout",
					name,
					index,
					typeName,
				)
			}
			shape.ParamSlots[index] = info.SlotCount
			continue
		}
		if certificate == nil || index >= len(certificate.Params) {
			return runtimeabi.SurfaceTextFunctionShapeV1{}, fmt.Errorf(
				"%s: Surface Text certificate parameter layout is incomplete",
				name,
			)
		}
		shape.ParamSlots[index] = certificate.Params[index].Slots
	}
	return shape, nil
}
