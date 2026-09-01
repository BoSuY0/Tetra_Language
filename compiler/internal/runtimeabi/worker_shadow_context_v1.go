package runtimeabi

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

const (
	WorkerShadowContextBytesV1  = 64
	WorkerShadowContextAlignV1  = 64
	WorkerShadowMappingBytesV1  = 8192
	WorkerShadowMappingAlignV1  = 4096
	WorkerShadowRowCountV1      = 69
	WorkerShadowUsedBytesV1     = WorkerShadowRowCountV1 * WorkerShadowContextBytesV1
	WorkerShadowZeroTailBytesV1 = WorkerShadowMappingBytesV1 -
		WorkerShadowUsedBytesV1

	WorkerShadowMainRowV1          = 0
	WorkerShadowFirstCPURowV1      = 1
	WorkerShadowLastCPURowV1       = 63
	WorkerShadowReactorRowV1       = 64
	WorkerShadowFirstBlockingRowV1 = 65
	WorkerShadowLastBlockingRowV1  = 68
)

type WorkerShadowStateV1 uint64

const (
	WorkerShadowFreeV1 WorkerShadowStateV1 = iota
	WorkerShadowPreparingV1
	WorkerShadowTokenReadyV1
	WorkerShadowActiveNoTokenV1
	WorkerShadowClosingV1
	WorkerShadowClosedV1
)

type WorkerShadowRoleV1 uint8

const (
	WorkerShadowRoleMainV1 WorkerShadowRoleV1 = iota + 1
	WorkerShadowRoleCPUV1
	WorkerShadowRoleReactorV1
	WorkerShadowRoleBlockingV1
)

// WorkerShadowContextV1 is the exact 64-byte little-endian runtime row. The
// state field is manipulated atomically by the native provider; this Go type
// owns wire construction and independent validation, not the live CAS.
type WorkerShadowContextV1 struct {
	WorkerGeneration  uint64
	PhysicalID        uint64
	ShadowBase        uint64
	ShadowExtent      uint64
	SavedSSP          uint64
	RestoreTokenAddr  uint64
	ContextGeneration uint64
	StateFlags        uint64
}

type WorkerShadowTerminalIdentityV1 struct {
	WorkerGeneration uint64
	PhysicalID       uint64
}

func WorkerShadowRoleForIndexV1(index uint32) (WorkerShadowRoleV1, error) {
	switch {
	case index == WorkerShadowMainRowV1:
		return WorkerShadowRoleMainV1, nil
	case index >= WorkerShadowFirstCPURowV1 && index <= WorkerShadowLastCPURowV1:
		return WorkerShadowRoleCPUV1, nil
	case index == WorkerShadowReactorRowV1:
		return WorkerShadowRoleReactorV1, nil
	case index >= WorkerShadowFirstBlockingRowV1 && index <= WorkerShadowLastBlockingRowV1:
		return WorkerShadowRoleBlockingV1, nil
	default:
		return 0, fmt.Errorf("WORKERSHADOW1001 row index %d is outside the fixed mapping", index)
	}
}

func ValidWorkerShadowTransitionV1(from, to WorkerShadowStateV1) bool {
	switch from {
	case WorkerShadowFreeV1:
		return to == WorkerShadowPreparingV1
	case WorkerShadowPreparingV1:
		return to == WorkerShadowActiveNoTokenV1 || to == WorkerShadowFreeV1
	case WorkerShadowTokenReadyV1:
		return to == WorkerShadowActiveNoTokenV1 || to == WorkerShadowClosingV1
	case WorkerShadowActiveNoTokenV1:
		return to == WorkerShadowTokenReadyV1 || to == WorkerShadowClosingV1
	case WorkerShadowClosingV1:
		return to == WorkerShadowClosedV1
	default:
		return false
	}
}

func EncodeWorkerShadowContextV1(value WorkerShadowContextV1) [WorkerShadowContextBytesV1]byte {
	var wire [WorkerShadowContextBytesV1]byte
	fields := [...]uint64{
		value.WorkerGeneration,
		value.PhysicalID,
		value.ShadowBase,
		value.ShadowExtent,
		value.SavedSSP,
		value.RestoreTokenAddr,
		value.ContextGeneration,
		value.StateFlags,
	}
	for index, field := range fields {
		binary.LittleEndian.PutUint64(wire[index*8:(index+1)*8], field)
	}
	return wire
}

func DecodeWorkerShadowContextV1(wire []byte) (WorkerShadowContextV1, error) {
	if len(wire) != WorkerShadowContextBytesV1 {
		return WorkerShadowContextV1{}, fmt.Errorf(
			"WORKERSHADOW1002 row bytes = %d, want %d",
			len(wire),
			WorkerShadowContextBytesV1,
		)
	}
	return WorkerShadowContextV1{
		WorkerGeneration:  binary.LittleEndian.Uint64(wire[0:8]),
		PhysicalID:        binary.LittleEndian.Uint64(wire[8:16]),
		ShadowBase:        binary.LittleEndian.Uint64(wire[16:24]),
		ShadowExtent:      binary.LittleEndian.Uint64(wire[24:32]),
		SavedSSP:          binary.LittleEndian.Uint64(wire[32:40]),
		RestoreTokenAddr:  binary.LittleEndian.Uint64(wire[40:48]),
		ContextGeneration: binary.LittleEndian.Uint64(wire[48:56]),
		StateFlags:        binary.LittleEndian.Uint64(wire[56:64]),
	}, nil
}

func ValidateWorkerShadowContextV1(
	rowIndex uint32,
	value WorkerShadowContextV1,
	hardwareSSP uint64,
	restoreTokenWord uint64,
) error {
	role, err := WorkerShadowRoleForIndexV1(rowIndex)
	if err != nil {
		return err
	}
	if value.StateFlags&^uint64(0xff) != 0 {
		return fmt.Errorf("WORKERSHADOW1003 state has nonzero reserved bits")
	}
	state := WorkerShadowStateV1(value.StateFlags)
	if state > WorkerShadowClosedV1 {
		return fmt.Errorf("WORKERSHADOW1004 unknown state %d", state)
	}
	if state == WorkerShadowFreeV1 {
		if value != (WorkerShadowContextV1{}) || hardwareSSP != 0 || restoreTokenWord != 0 {
			return fmt.Errorf("WORKERSHADOW1005 FREE row is not all zero")
		}
		return nil
	}
	if value.WorkerGeneration == 0 {
		return fmt.Errorf("WORKERSHADOW1006 used row has zero generation")
	}
	if role == WorkerShadowRoleMainV1 || role == WorkerShadowRoleCPUV1 {
		if value.PhysicalID == 0 || value.PhysicalID&(uint64(1)<<63) != 0 {
			return fmt.Errorf("WORKERSHADOW1007 CPU row has invalid physical ID")
		}
	} else if value.PhysicalID != 0 {
		return fmt.Errorf("WORKERSHADOW1008 auxiliary row has a physical ID")
	}

	if state == WorkerShadowPreparingV1 {
		if value.ShadowBase != 0 || value.ShadowExtent != 0 || value.SavedSSP != 0 ||
			value.RestoreTokenAddr != 0 || value.ContextGeneration != 0 ||
			hardwareSSP != 0 || restoreTokenWord != 0 {
			return fmt.Errorf("WORKERSHADOW1009 PREPARING row exposes shadow payload")
		}
		return nil
	}
	if state == WorkerShadowClosedV1 {
		if value.ShadowBase != 0 || value.ShadowExtent != 0 || value.SavedSSP != 0 ||
			value.RestoreTokenAddr != 0 || value.ContextGeneration != 0 ||
			hardwareSSP != 0 || restoreTokenWord != 0 {
			return fmt.Errorf("WORKERSHADOW1010 CLOSED row retains shadow payload")
		}
		return nil
	}
	end, err := workerShadowRangeEndV1(value.ShadowBase, value.ShadowExtent)
	if err != nil {
		return err
	}
	wantExtent := uint64(KernelAuxStackBytesV1)
	if role == WorkerShadowRoleMainV1 || role == WorkerShadowRoleCPUV1 {
		wantExtent = KernelCPUStackBytesV1
	}
	if value.ShadowExtent != wantExtent {
		return fmt.Errorf(
			"WORKERSHADOW1026 shadow extent %d does not match row class %d",
			value.ShadowExtent,
			role,
		)
	}
	if value.ContextGeneration == 0 {
		return fmt.Errorf("WORKERSHADOW1011 live row has zero context generation")
	}
	if value.SavedSSP <= value.ShadowBase || value.SavedSSP > end || value.SavedSSP&7 != 0 {
		return fmt.Errorf("WORKERSHADOW1012 saved SSP is outside the exact shadow extent")
	}

	switch state {
	case WorkerShadowActiveNoTokenV1:
		if value.RestoreTokenAddr != 0 || restoreTokenWord != 0 {
			return fmt.Errorf("WORKERSHADOW1013 ACTIVE_NO_TOKEN row carries a token")
		}
		if hardwareSSP <= value.ShadowBase || hardwareSSP > end || hardwareSSP&7 != 0 {
			return fmt.Errorf("WORKERSHADOW1014 hardware SSP is outside the active row")
		}
	case WorkerShadowTokenReadyV1, WorkerShadowClosingV1:
		if hardwareSSP != 0 {
			return fmt.Errorf("WORKERSHADOW1015 inactive shadow range still owns hardware SSP")
		}
		if value.SavedSSP < 8 || value.RestoreTokenAddr != value.SavedSSP-8 ||
			value.RestoreTokenAddr < value.ShadowBase || restoreTokenWord != value.SavedSSP|1 ||
			restoreTokenWord&2 != 0 {
			return fmt.Errorf("WORKERSHADOW1016 restore token is not exact")
		}
	default:
		return fmt.Errorf("WORKERSHADOW1017 state %d has no live-row contract", state)
	}
	return nil
}

func ValidateTerminalWorkerShadowMappingV1(
	mapping []byte,
	used map[uint32]WorkerShadowTerminalIdentityV1,
) ([32]byte, error) {
	if len(mapping) != WorkerShadowMappingBytesV1 {
		return [32]byte{}, fmt.Errorf(
			"WORKERSHADOW1018 mapping bytes = %d, want %d",
			len(mapping),
			WorkerShadowMappingBytesV1,
		)
	}
	for index := uint32(0); index < WorkerShadowRowCountV1; index++ {
		start := int(index) * WorkerShadowContextBytesV1
		row, err := DecodeWorkerShadowContextV1(mapping[start : start+WorkerShadowContextBytesV1])
		if err != nil {
			return [32]byte{}, err
		}
		identity, isUsed := used[index]
		if !isUsed {
			if err := ValidateWorkerShadowContextV1(index, row, 0, 0); err != nil {
				return [32]byte{}, fmt.Errorf("WORKERSHADOW1019 inactive row %d: %w", index, err)
			}
			continue
		}
		if identity.WorkerGeneration == 0 || row.WorkerGeneration != identity.WorkerGeneration ||
			row.PhysicalID != identity.PhysicalID ||
			WorkerShadowStateV1(row.StateFlags) != WorkerShadowClosedV1 {
			return [32]byte{}, fmt.Errorf(
				"WORKERSHADOW1020 terminal row %d identity mismatch",
				index,
			)
		}
		if err := ValidateWorkerShadowContextV1(index, row, 0, 0); err != nil {
			return [32]byte{}, fmt.Errorf("WORKERSHADOW1021 terminal row %d: %w", index, err)
		}
	}
	for _, value := range mapping[WorkerShadowUsedBytesV1:] {
		if value != 0 {
			return [32]byte{}, fmt.Errorf("WORKERSHADOW1022 mapping has a nonzero zero tail")
		}
	}
	for index := range used {
		if index >= WorkerShadowRowCountV1 {
			return [32]byte{}, fmt.Errorf(
				"WORKERSHADOW1023 used row %d is outside the mapping",
				index,
			)
		}
	}
	return sha256.Sum256(mapping), nil
}

func workerShadowRangeEndV1(base, extent uint64) (uint64, error) {
	if base < uint64(1)<<32 || base%WorkerShadowMappingAlignV1 != 0 ||
		extent == 0 || extent%WorkerShadowMappingAlignV1 != 0 {
		return 0, fmt.Errorf("WORKERSHADOW1024 shadow range geometry is invalid")
	}
	end := base + extent
	if end <= base {
		return 0, fmt.Errorf("WORKERSHADOW1025 shadow range overflows")
	}
	return end, nil
}
