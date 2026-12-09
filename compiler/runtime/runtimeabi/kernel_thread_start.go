package runtimeabi

import (
	"encoding/binary"
	"fmt"
)

const (
	KernelThreadStartABIV1   = 1
	KernelThreadStartBytesV1 = 64
	KernelThreadStartAlignV1 = 16
	KernelCPUStackBytesV1    = 2 * 1024 * 1024
	KernelAuxStackBytesV1    = 256 * 1024
)

type KernelThreadClassV1 uint32

const (
	KernelThreadClassCPUV1 KernelThreadClassV1 = iota + 1
	KernelThreadClassReactorV1
	KernelThreadClassBlockingV1
)

type KernelThreadStartV1 struct {
	ABIVersion              uint32
	StartBytes              uint32
	Class                   KernelThreadClassV1
	FixedShadowRowIndex     uint32
	ActivationGeneration    uint64
	ShadowContextPtr        uint64
	ShadowContextGeneration uint64
	WorkerLocalPtr          uint64
	NormalStackBase         uint64
	NormalStackSize         uint64
}

func NewKernelThreadStartV1(
	class KernelThreadClassV1,
	rowIndex uint32,
	activationGeneration uint64,
	shadowMappingBase uint64,
	shadowContextGeneration uint64,
	workerLocalPtr uint64,
	normalStackBase uint64,
) (KernelThreadStartV1, error) {
	stackSize, err := KernelThreadStackSizeV1(class)
	if err != nil {
		return KernelThreadStartV1{}, err
	}
	if shadowMappingBase > ^uint64(0)-uint64(rowIndex)*WorkerShadowContextBytesV1 {
		return KernelThreadStartV1{}, fmt.Errorf("KTHREADSTART1001 shadow row pointer overflows")
	}
	value := KernelThreadStartV1{
		ABIVersion:              KernelThreadStartABIV1,
		StartBytes:              KernelThreadStartBytesV1,
		Class:                   class,
		FixedShadowRowIndex:     rowIndex,
		ActivationGeneration:    activationGeneration,
		ShadowContextPtr:        shadowMappingBase + uint64(rowIndex)*WorkerShadowContextBytesV1,
		ShadowContextGeneration: shadowContextGeneration,
		WorkerLocalPtr:          workerLocalPtr,
		NormalStackBase:         normalStackBase,
		NormalStackSize:         stackSize,
	}
	if err := ValidateKernelThreadStartV1(value, shadowMappingBase); err != nil {
		return KernelThreadStartV1{}, err
	}
	return value, nil
}

func KernelThreadStackSizeV1(class KernelThreadClassV1) (uint64, error) {
	switch class {
	case KernelThreadClassCPUV1:
		return KernelCPUStackBytesV1, nil
	case KernelThreadClassReactorV1, KernelThreadClassBlockingV1:
		return KernelAuxStackBytesV1, nil
	default:
		return 0, fmt.Errorf("KTHREADSTART1002 unknown class %d", class)
	}
}

func ValidateKernelThreadStartV1(value KernelThreadStartV1, shadowMappingBase uint64) error {
	if value.ABIVersion != KernelThreadStartABIV1 || value.StartBytes != KernelThreadStartBytesV1 {
		return fmt.Errorf("KTHREADSTART1003 ABI header mismatch")
	}
	if shadowMappingBase == 0 || shadowMappingBase%WorkerShadowMappingAlignV1 != 0 {
		return fmt.Errorf("KTHREADSTART1004 shadow mapping base is not page aligned")
	}
	if value.ActivationGeneration == 0 || value.ShadowContextGeneration == 0 {
		return fmt.Errorf("KTHREADSTART1005 generation is zero")
	}
	if _, err := WorkerShadowRoleForIndexV1(value.FixedShadowRowIndex); err != nil {
		return err
	}
	if shadowMappingBase > ^uint64(0)-uint64(value.FixedShadowRowIndex)*WorkerShadowContextBytesV1 ||
		value.ShadowContextPtr != shadowMappingBase+
			uint64(value.FixedShadowRowIndex)*WorkerShadowContextBytesV1 {
		return fmt.Errorf("KTHREADSTART1006 shadow row pointer is not exact")
	}
	wantStack, err := KernelThreadStackSizeV1(value.Class)
	if err != nil {
		return err
	}
	if value.NormalStackBase == 0 || value.NormalStackBase%WorkerShadowMappingAlignV1 != 0 ||
		value.NormalStackSize != wantStack || value.NormalStackBase > ^uint64(0)-wantStack {
		return fmt.Errorf("KTHREADSTART1007 normal stack geometry mismatch")
	}
	switch value.Class {
	case KernelThreadClassCPUV1:
		if value.FixedShadowRowIndex < WorkerShadowFirstCPURowV1 ||
			value.FixedShadowRowIndex > WorkerShadowLastCPURowV1 || value.WorkerLocalPtr == 0 ||
			value.WorkerLocalPtr%WorkerShadowContextAlignV1 != 0 {
			return fmt.Errorf("KTHREADSTART1008 CPU class row or WorkerLocal mismatch")
		}
	case KernelThreadClassReactorV1:
		if value.FixedShadowRowIndex != WorkerShadowReactorRowV1 || value.WorkerLocalPtr != 0 {
			return fmt.Errorf("KTHREADSTART1009 reactor row or WorkerLocal mismatch")
		}
	case KernelThreadClassBlockingV1:
		if value.FixedShadowRowIndex < WorkerShadowFirstBlockingRowV1 ||
			value.FixedShadowRowIndex > WorkerShadowLastBlockingRowV1 || value.WorkerLocalPtr != 0 {
			return fmt.Errorf("KTHREADSTART1010 blocking row or WorkerLocal mismatch")
		}
	default:
		return fmt.Errorf("KTHREADSTART1011 unknown class %d", value.Class)
	}
	return nil
}

func EncodeKernelThreadStartV1(value KernelThreadStartV1) [KernelThreadStartBytesV1]byte {
	var wire [KernelThreadStartBytesV1]byte
	binary.LittleEndian.PutUint32(wire[0:4], value.ABIVersion)
	binary.LittleEndian.PutUint32(wire[4:8], value.StartBytes)
	binary.LittleEndian.PutUint32(wire[8:12], uint32(value.Class))
	binary.LittleEndian.PutUint32(wire[12:16], value.FixedShadowRowIndex)
	binary.LittleEndian.PutUint64(wire[16:24], value.ActivationGeneration)
	binary.LittleEndian.PutUint64(wire[24:32], value.ShadowContextPtr)
	binary.LittleEndian.PutUint64(wire[32:40], value.ShadowContextGeneration)
	binary.LittleEndian.PutUint64(wire[40:48], value.WorkerLocalPtr)
	binary.LittleEndian.PutUint64(wire[48:56], value.NormalStackBase)
	binary.LittleEndian.PutUint64(wire[56:64], value.NormalStackSize)
	return wire
}

func DecodeKernelThreadStartV1(wire []byte) (KernelThreadStartV1, error) {
	if len(wire) != KernelThreadStartBytesV1 {
		return KernelThreadStartV1{}, fmt.Errorf(
			"KTHREADSTART1012 bytes = %d, want %d",
			len(wire),
			KernelThreadStartBytesV1,
		)
	}
	return KernelThreadStartV1{
		ABIVersion:              binary.LittleEndian.Uint32(wire[0:4]),
		StartBytes:              binary.LittleEndian.Uint32(wire[4:8]),
		Class:                   KernelThreadClassV1(binary.LittleEndian.Uint32(wire[8:12])),
		FixedShadowRowIndex:     binary.LittleEndian.Uint32(wire[12:16]),
		ActivationGeneration:    binary.LittleEndian.Uint64(wire[16:24]),
		ShadowContextPtr:        binary.LittleEndian.Uint64(wire[24:32]),
		ShadowContextGeneration: binary.LittleEndian.Uint64(wire[32:40]),
		WorkerLocalPtr:          binary.LittleEndian.Uint64(wire[40:48]),
		NormalStackBase:         binary.LittleEndian.Uint64(wire[48:56]),
		NormalStackSize:         binary.LittleEndian.Uint64(wire[56:64]),
	}, nil
}
