package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/runtimeabi"
)

type AsyncFrameNativeCallKindV3 uint8

const (
	AsyncFrameNativeCallSuspendV3 AsyncFrameNativeCallKindV3 = iota + 1
	AsyncFrameNativeCallResumeV3
	AsyncFrameNativeCallFailV3
	AsyncFrameNativeCallCancelV3
	AsyncFrameNativeCallDestroyV3
)

type AsyncFrameNativeCallRequestV3 struct {
	Kind       AsyncFrameNativeCallKindV3
	LocalCount int
	// LocalSlots follows the runtimeabi endpoint order. The final two suspend
	// slots hold the transient pair for the private Task-owner query.
	LocalSlots   [11]int
	StackAligned bool
}

// EmitAsyncFrameNativeCallV3 emits one unselected call site for the closed P2
// operations. It does not add the call to ordinary lowering or select a route.
func EmitAsyncFrameNativeCallV3(
	e *x64.Emitter,
	contract runtimeabi.AsyncFrameNativeContractV3,
	request AsyncFrameNativeCallRequestV3,
) (x64obj.CallPatch, error) {
	if e == nil {
		return x64obj.CallPatch{}, fmt.Errorf(
			"x64 async frame native v3: emitter is absent",
		)
	}
	if err := runtimeabi.ValidateAsyncFrameNativeContractV3(contract); err != nil {
		return x64obj.CallPatch{}, err
	}
	if !request.StackAligned {
		return x64obj.CallPatch{}, fmt.Errorf(
			"x64 async frame native v3: caller stack alignment is unproved",
		)
	}
	params, symbol, err := asyncFrameNativeCallShapeV3(request.Kind)
	if err != nil {
		return x64obj.CallPatch{}, err
	}
	if request.LocalCount < params {
		return x64obj.CallPatch{}, fmt.Errorf(
			"x64 async frame native v3: operation needs %d locals, has %d",
			params,
			request.LocalCount,
		)
	}
	for index := 0; index < params; index++ {
		if request.LocalSlots[index] < 0 || request.LocalSlots[index] >= request.LocalCount ||
			request.LocalSlots[index] > (1<<31-1)/8-1 {
			return x64obj.CallPatch{}, fmt.Errorf(
				"x64 async frame native v3: local %d is invalid",
				request.LocalSlots[index],
			)
		}
		for prior := 0; prior < index; prior++ {
			if request.LocalSlots[prior] == request.LocalSlots[index] {
				return x64obj.CallPatch{}, fmt.Errorf(
					"x64 async frame native v3: local %d is duplicated",
					request.LocalSlots[index],
				)
			}
		}
	}
	load := func(index int) {
		e.MovRaxFromRbpDisp(-int32((request.LocalSlots[index] + 1) * 8))
		switch index {
		case 0:
			e.MovRdiRax()
		case 1:
			e.MovRsiRax()
		case 2:
			e.MovRdxRax()
		case 3:
			e.MovRcxRax()
		case 4:
			e.MovR8Rax()
		case 5:
			e.MovR9Rax()
		}
	}
	for index := 0; index < params && index < 6; index++ {
		load(index)
	}
	if request.Kind == AsyncFrameNativeCallSuspendV3 {
		e.SubRspImm32(48)
		for index := 6; index < 11; index++ {
			e.MovRaxFromRbpDisp(-int32((request.LocalSlots[index] + 1) * 8))
			asyncFrameNativeStoreStackV3(e, (index-6)*8)
		}
	}
	patch := x64obj.CallPatch{At: e.CallRel32(), Name: symbol}
	if request.Kind == AsyncFrameNativeCallSuspendV3 {
		e.AddRspImm32(48)
	}
	return patch, nil
}

func asyncFrameNativeCallShapeV3(
	kind AsyncFrameNativeCallKindV3,
) (int, string, error) {
	switch kind {
	case AsyncFrameNativeCallSuspendV3:
		return runtimeabi.AsyncFrameNativeSuspendParamsV3,
			runtimeabi.AsyncFrameNativeSuspendV3Symbol, nil
	case AsyncFrameNativeCallResumeV3:
		return runtimeabi.AsyncFrameNativeResumeParamsV3,
			runtimeabi.AsyncFrameNativeResumeV3Symbol, nil
	case AsyncFrameNativeCallFailV3:
		return runtimeabi.AsyncFrameNativeTerminalParamsV3,
			runtimeabi.AsyncFrameNativeFailV3Symbol, nil
	case AsyncFrameNativeCallCancelV3:
		return runtimeabi.AsyncFrameNativeTerminalParamsV3,
			runtimeabi.AsyncFrameNativeCancelV3Symbol, nil
	case AsyncFrameNativeCallDestroyV3:
		return runtimeabi.AsyncFrameNativeTerminalParamsV3,
			runtimeabi.AsyncFrameNativeDestroyV3Symbol, nil
	default:
		return 0, "", fmt.Errorf(
			"x64 async frame native v3: operation %d is invalid",
			kind,
		)
	}
}

func asyncFrameNativeStoreStackV3(e *x64.Emitter, offset int) {
	switch offset {
	case 0:
		e.Emit(0x48, 0x89, 0x04, 0x24)
	case 8:
		e.Emit(0x48, 0x89, 0x44, 0x24, 0x08)
	case 16:
		e.Emit(0x48, 0x89, 0x44, 0x24, 0x10)
	case 24:
		e.Emit(0x48, 0x89, 0x44, 0x24, 0x18)
	case 32:
		e.Emit(0x48, 0x89, 0x44, 0x24, 0x20)
	default:
		panic("invalid async frame native stack argument")
	}
}
