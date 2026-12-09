package runtimeabi

import (
	"bytes"
	"encoding/binary"
)

// The v3 result cell is additive: it follows the last frame entry, so every
// claim, header, and entry offset is unchanged. Suspend requires the cell to
// be zero and the usable allocation to cover it. Only the resume claimant
// that won the claim CAS and the Task-owner query commits the child's 8-byte
// Int there, and it reads the value back before it publishes Running. Fail,
// cancel, and destroy never read the cell; their terminal scrub zeroes it
// with the rest of the usable bytes before the frame is released.
const (
	AsyncFrameResultSchemaV3       = "tetra.async-frame-result.v3"
	AsyncFrameResultCellBytesV3    = 16
	AsyncFrameResultValueOffsetV3  = 0
	AsyncFrameResultCommitOffsetV3 = 8
	AsyncFrameResultValueSlotsV3   = 1
	AsyncFrameResultReturnSlotV3   = 3
	AsyncFrameResultCommittedV3    = 1
)

// ResultCellOffsetV3 is the frame-relative offset of the result cell.
func (contract AsyncFrameNativeContractV3) ResultCellOffsetV3() uint32 {
	return contract.frameBytes
}

// AllocationBytesV3 is the minimum usable allocation for one v3 frame.
func (contract AsyncFrameNativeContractV3) AllocationBytesV3() uint32 {
	if contract.frameBytes == 0 {
		return 0
	}
	return contract.frameBytes + AsyncFrameResultCellBytesV3
}

func asyncFrameResultCanonicalV3(out *bytes.Buffer, frameBytes uint32) {
	asyncFrameNativeWriteStringV3(out, AsyncFrameResultSchemaV3)
	for _, value := range []uint32{
		frameBytes,
		AsyncFrameResultCellBytesV3,
		AsyncFrameResultValueOffsetV3,
		AsyncFrameResultCommitOffsetV3,
		AsyncFrameResultValueSlotsV3,
		AsyncFrameResultReturnSlotV3,
		AsyncFrameResultCommittedV3,
		frameBytes + AsyncFrameResultCellBytesV3,
	} {
		_ = binary.Write(out, binary.LittleEndian, value)
	}
}
