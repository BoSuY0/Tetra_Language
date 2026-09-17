package runtimeabi

import (
	"encoding/binary"
	"fmt"
)

const (
	TaskTerminalSuccessV1 uint32 = iota
	TaskTerminalErrorV1
	TaskTerminalCanceledV1
)

const TaskResultHasErrorV1 uint32 = 1

// TaskResultHeaderV1 describes the canonical value-region header only. It does
// not contain the CallABI owner-token suffix, nor confer result ownership.
type TaskResultHeaderV1 struct {
	Terminal    uint32
	Flags       uint32
	Value       int32
	CancelCause uint32
	ErrorOffset uint32
	TotalBytes  uint32
	Reserved    uint64
}

func (h TaskResultHeaderV1) Validate(errorBytes, errorAlign uint32) error {
	invalid := func() error {
		return fmt.Errorf("actor full-v1: corrupt TaskResultHeaderV1")
	}
	if h.Reserved != 0 {
		return invalid()
	}
	switch h.Terminal {
	case TaskTerminalSuccessV1:
		if h.Flags != 0 || h.CancelCause != 0 || h.ErrorOffset != 0 ||
			h.TotalBytes != TaskResultHeaderSizeV1 {
			return invalid()
		}
	case TaskTerminalErrorV1:
		if h.Flags != TaskResultHasErrorV1 || h.CancelCause != 0 ||
			errorBytes > TaskResultBytesMaxV1 {
			return invalid()
		}
		offset, total, err := ActorDynamicLayoutV1(
			TaskResultHeaderSizeV1, uint64(errorBytes), uint64(errorAlign),
		)
		if err != nil || h.ErrorOffset != offset || h.TotalBytes != total {
			return invalid()
		}
	case TaskTerminalCanceledV1:
		if h.Flags != 0 || h.Value != 0 || h.CancelCause < 1 || h.CancelCause > 7 ||
			h.ErrorOffset != 0 || h.TotalBytes != TaskResultHeaderSizeV1 {
			return invalid()
		}
	default:
		return invalid()
	}
	return nil
}

// MarshalBinary encodes only the header after validating the descriptor-derived
// dynamic layout. The caller supplies and owns any error payload separately.
func (h TaskResultHeaderV1) MarshalBinary(
	errorBytes, errorAlign uint32,
) ([TaskResultHeaderSizeV1]byte, error) {
	var out [TaskResultHeaderSizeV1]byte
	if err := h.Validate(errorBytes, errorAlign); err != nil {
		return out, err
	}
	binary.LittleEndian.PutUint32(out[0:4], h.Terminal)
	binary.LittleEndian.PutUint32(out[4:8], h.Flags)
	binary.LittleEndian.PutUint32(out[8:12], uint32(h.Value))
	binary.LittleEndian.PutUint32(out[12:16], h.CancelCause)
	binary.LittleEndian.PutUint32(out[16:20], h.ErrorOffset)
	binary.LittleEndian.PutUint32(out[20:24], h.TotalBytes)
	return out, nil
}

// DecodeTaskResultHeaderV1 requires the complete value span, before an optional
// CallABI token suffix. It checks bounds before reading or exposing the header.
func DecodeTaskResultHeaderV1(
	data []byte, errorBytes, errorAlign uint32,
) (TaskResultHeaderV1, error) {
	if len(data) < TaskResultHeaderSizeV1 {
		return TaskResultHeaderV1{}, fmt.Errorf("actor full-v1: truncated TaskResultHeaderV1")
	}
	h := TaskResultHeaderV1{
		Terminal:    binary.LittleEndian.Uint32(data[0:4]),
		Flags:       binary.LittleEndian.Uint32(data[4:8]),
		Value:       int32(binary.LittleEndian.Uint32(data[8:12])),
		CancelCause: binary.LittleEndian.Uint32(data[12:16]),
		ErrorOffset: binary.LittleEndian.Uint32(data[16:20]),
		TotalBytes:  binary.LittleEndian.Uint32(data[20:24]),
		Reserved:    binary.LittleEndian.Uint64(data[24:32]),
	}
	if err := h.Validate(errorBytes, errorAlign); err != nil {
		return TaskResultHeaderV1{}, err
	}
	if uint64(len(data)) != uint64(h.TotalBytes) {
		return TaskResultHeaderV1{}, fmt.Errorf("actor full-v1: TaskResult span size mismatch")
	}
	return h, nil
}
