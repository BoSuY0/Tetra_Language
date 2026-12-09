package runtimeabi

import (
	"bytes"
	"encoding/binary"
)

func ParseCandidateControlCloseProofV1(
	wire []byte,
) (CandidateControlCloseProofV1, error) {
	if len(wire) != ControlSealCandidateControlCloseBytesV1 ||
		string(wire[:8]) != "T4CSCCL1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealCandidateControlCloseBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 3 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 9 ||
		binary.LittleEndian.Uint64(wire[24:32]) != 1 {
		return CandidateControlCloseProofV1{}, newControlSealError(
			"CSE3003", "candidate control-close proof fixed bytes mismatch",
		)
	}
	record := CandidateControlCloseProofV1{
		AttemptBindingSHA256:    controlSealDigestAt(wire, 32),
		FD3ChannelBindingSHA256: controlSealDigestAt(wire, 64),
		BootstrapCommitSHA256:   controlSealDigestAt(wire, 96),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CandidateControlCloseProofV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CandidateControlCloseProofV1{}, newControlSealError(
			"CSE3003", "candidate control-close proof is not canonical",
		)
	}
	return record, nil
}

func (record CandidateControlCloseProofV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.candidate-control-close.v1\x00", wire), nil
}

type CaptureFdTransferV1 struct {
	AttemptBindingSHA256             [32]byte
	ExecutionGenerationID            [32]byte
	ProcBindingSHA256                [32]byte
	CandidateImageSHA256             [32]byte
	WorkerImageSHA256                [32]byte
	CandidateTGID                    uint32
	WorkerTGID                       uint32
	CandidateStarttime               uint64
	OrderedFDIdentitySHA256          [7][32]byte
	TransferSHA256                   [32]byte
	ChannelPairSHA256                [32]byte
	CandidateControlCloseProofSHA256 [32]byte
}

func (record CaptureFdTransferV1) marshalWithTransferDigest(digest [32]byte) []byte {
	wire := make([]byte, ControlSealProcTransferBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], 512)
	binary.LittleEndian.PutUint32(wire[8:12], 7)
	binary.LittleEndian.PutUint32(wire[12:16], 7)
	putControlSealDigest(wire, 16, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 48, record.ExecutionGenerationID)
	putControlSealDigest(wire, 80, record.ProcBindingSHA256)
	putControlSealDigest(wire, 112, record.CandidateImageSHA256)
	putControlSealDigest(wire, 144, record.WorkerImageSHA256)
	binary.LittleEndian.PutUint32(wire[176:180], record.CandidateTGID)
	binary.LittleEndian.PutUint32(wire[180:184], record.WorkerTGID)
	binary.LittleEndian.PutUint64(wire[184:192], record.CandidateStarttime)
	for index, value := range record.OrderedFDIdentitySHA256 {
		putControlSealDigest(wire, 192+index*32, value)
	}
	putControlSealDigest(wire, 416, digest)
	putControlSealDigest(wire, 448, record.ChannelPairSHA256)
	putControlSealDigest(wire, 480, record.CandidateControlCloseProofSHA256)
	return wire
}

func (record CaptureFdTransferV1) ComputedTransferSHA256V1() [32]byte {
	return controlSealDigest(
		"tetra.control-seal.proc-fd-transfer.v1\x00",
		record.marshalWithTransferDigest([32]byte{}),
	)
}

func (record CaptureFdTransferV1) validate() error {
	digests := [][32]byte{
		record.AttemptBindingSHA256, record.ExecutionGenerationID, record.ProcBindingSHA256,
		record.CandidateImageSHA256, record.WorkerImageSHA256, record.TransferSHA256,
		record.ChannelPairSHA256, record.CandidateControlCloseProofSHA256,
	}
	for _, digest := range record.OrderedFDIdentitySHA256 {
		digests = append(digests, digest)
	}
	if err := requireControlSealDigests("CSE3003", digests...); err != nil {
		return err
	}
	if record.CandidateTGID == 0 || record.WorkerTGID == 0 ||
		record.CandidateTGID == record.WorkerTGID || record.CandidateStarttime == 0 ||
		record.TransferSHA256 != record.ComputedTransferSHA256V1() {
		return newControlSealError("CSE3003", "proc transfer identity or self digest mismatch")
	}
	seen := map[[32]byte]struct{}{}
	for _, digest := range record.OrderedFDIdentitySHA256 {
		if _, duplicate := seen[digest]; duplicate {
			return newControlSealError("CSE3003", "delegated descriptor identity is duplicated")
		}
		seen[digest] = struct{}{}
	}
	return nil
}

func (record CaptureFdTransferV1) MarshalBinary() ([]byte, error) {
	if err := record.validate(); err != nil {
		return nil, err
	}
	return record.marshalWithTransferDigest(record.TransferSHA256), nil
}

func ParseCaptureFdTransferV1(wire []byte) (CaptureFdTransferV1, error) {
	if len(wire) != 512 || binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(
			wire[4:8],
		) != 512 || binary.LittleEndian.Uint32(wire[8:12]) != 7 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 7 {
		return CaptureFdTransferV1{}, newControlSealError(
			"CSE3003",
			"proc transfer fixed bytes mismatch",
		)
	}
	record := CaptureFdTransferV1{
		AttemptBindingSHA256: controlSealDigestAt(
			wire,
			16,
		), ExecutionGenerationID: controlSealDigestAt(wire, 48),
		ProcBindingSHA256: controlSealDigestAt(
			wire,
			80,
		), CandidateImageSHA256: controlSealDigestAt(wire, 112),
		WorkerImageSHA256: controlSealDigestAt(
			wire,
			144,
		), CandidateTGID: binary.LittleEndian.Uint32(wire[176:180]),
		WorkerTGID: binary.LittleEndian.Uint32(
			wire[180:184],
		), CandidateStarttime: binary.LittleEndian.Uint64(wire[184:192]),
		TransferSHA256: controlSealDigestAt(
			wire,
			416,
		), ChannelPairSHA256: controlSealDigestAt(wire, 448),
		CandidateControlCloseProofSHA256: controlSealDigestAt(wire, 480),
	}
	for index := range record.OrderedFDIdentitySHA256 {
		record.OrderedFDIdentitySHA256[index] = controlSealDigestAt(wire, 192+index*32)
	}
	if err := record.validate(); err != nil {
		return CaptureFdTransferV1{}, err
	}
	canonical, _ := record.MarshalBinary()
	if !bytes.Equal(wire, canonical) {
		return CaptureFdTransferV1{}, newControlSealError(
			"CSE3003",
			"proc transfer is not canonical",
		)
	}
	return record, nil
}

type CandidateProcSourceCloseV1 struct {
	AttemptBindingSHA256           [32]byte
	ExecutionGenerationID          [32]byte
	CandidateIdentitySHA256        [32]byte
	TransferSHA256                 [32]byte
	DelegatedTableSHA256           [32]byte
	OrderedSourceIdentitySetSHA256 [32]byte
	CloseCallsiteSHA256            [32]byte
}

func (record CandidateProcSourceCloseV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3003", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.CandidateIdentitySHA256, record.TransferSHA256,
		record.DelegatedTableSHA256, record.OrderedSourceIdentitySetSHA256,
		record.CloseCallsiteSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealSourceCloseBytesV1)
	copy(wire[:8], "T4CSCLS1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 256)
	binary.LittleEndian.PutUint32(wire[16:20], 7)
	binary.LittleEndian.PutUint32(wire[20:24], 0x7f)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256}, {56, record.ExecutionGenerationID},
		{88, record.CandidateIdentitySHA256}, {120, record.TransferSHA256},
		{152, record.DelegatedTableSHA256}, {184, record.OrderedSourceIdentitySetSHA256},
		{216, record.CloseCallsiteSHA256},
	} {
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 1)
	return wire, nil
}

func ParseCandidateProcSourceCloseV1(
	wire []byte,
) (CandidateProcSourceCloseV1, error) {
	if len(wire) != ControlSealSourceCloseBytesV1 ||
		string(wire[:8]) != "T4CSCLS1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealSourceCloseBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 7 ||
		binary.LittleEndian.Uint32(wire[20:24]) != 0x7f ||
		binary.LittleEndian.Uint64(wire[248:256]) != 1 {
		return CandidateProcSourceCloseV1{}, newControlSealError(
			"CSE3006", "candidate proc-source close fixed bytes mismatch",
		)
	}
	record := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           controlSealDigestAt(wire, 24),
		ExecutionGenerationID:          controlSealDigestAt(wire, 56),
		CandidateIdentitySHA256:        controlSealDigestAt(wire, 88),
		TransferSHA256:                 controlSealDigestAt(wire, 120),
		DelegatedTableSHA256:           controlSealDigestAt(wire, 152),
		OrderedSourceIdentitySetSHA256: controlSealDigestAt(wire, 184),
		CloseCallsiteSHA256:            controlSealDigestAt(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CandidateProcSourceCloseV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CandidateProcSourceCloseV1{}, newControlSealError(
			"CSE3006", "candidate proc-source close is not canonical",
		)
	}
	return record, nil
}

func (record CandidateProcSourceCloseV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.proc-source-close.v1\x00", wire), nil
}

type CaptureFdAdoptionAckV2 struct {
	AttemptBindingSHA256   [32]byte
	ProcExchangeRootSHA256 [32]byte
	WorkerFilterSHA256     [32]byte
}

func (record CaptureFdAdoptionAckV2) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3004", record.AttemptBindingSHA256,
		record.ProcExchangeRootSHA256, record.WorkerFilterSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealAdoptionAckBytesV2)
	binary.LittleEndian.PutUint32(wire[0:4], 2)
	binary.LittleEndian.PutUint32(wire[4:8], 128)
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 7)
	putControlSealDigest(wire, 16, record.AttemptBindingSHA256)
	putControlSealDigest(wire, 48, record.ProcExchangeRootSHA256)
	putControlSealDigest(wire, 80, record.WorkerFilterSHA256)
	return wire, nil
}

func ParseCaptureFdAdoptionAckV2(wire []byte) (CaptureFdAdoptionAckV2, error) {
	if len(wire) != ControlSealAdoptionAckBytesV2 ||
		binary.LittleEndian.Uint32(wire[0:4]) != 2 ||
		binary.LittleEndian.Uint32(wire[4:8]) != ControlSealAdoptionAckBytesV2 ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 7 ||
		!allZeroV3(wire[112:128]) {
		return CaptureFdAdoptionAckV2{}, newControlSealError(
			"CSE3004", "proc adoption ACK fixed bytes mismatch",
		)
	}
	record := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   controlSealDigestAt(wire, 16),
		ProcExchangeRootSHA256: controlSealDigestAt(wire, 48),
		WorkerFilterSHA256:     controlSealDigestAt(wire, 80),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return CaptureFdAdoptionAckV2{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return CaptureFdAdoptionAckV2{}, newControlSealError(
			"CSE3004", "proc adoption ACK is not canonical",
		)
	}
	return record, nil
}

func (record CaptureFdAdoptionAckV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.proc-adoption-ack.v2\x00", wire), nil
}

type WorkerProcReadyV1 struct {
	AttemptBindingSHA256    [32]byte
	ExecutionGenerationID   [32]byte
	WorkerIdentitySHA256    [32]byte
	ProcExchangeRootSHA256  [32]byte
	AdoptionAckV2SHA256     [32]byte
	WorkerFilterSHA256      [32]byte
	ChannelCloseProofSHA256 [32]byte
}

func (record WorkerProcReadyV1) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests("CSE3004", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.WorkerIdentitySHA256, record.ProcExchangeRootSHA256,
		record.AdoptionAckV2SHA256, record.WorkerFilterSHA256, record.ChannelCloseProofSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealWorkerProcReadyBytesV1)
	copy(wire[:8], "T4CSWPR1")
	binary.LittleEndian.PutUint32(wire[8:12], 1)
	binary.LittleEndian.PutUint32(wire[12:16], 256)
	binary.LittleEndian.PutUint32(wire[16:20], 0x0f)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256}, {56, record.ExecutionGenerationID},
		{88, record.WorkerIdentitySHA256}, {120, record.ProcExchangeRootSHA256},
		{152, record.AdoptionAckV2SHA256}, {184, record.WorkerFilterSHA256},
		{216, record.ChannelCloseProofSHA256},
	} {
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 0x7f)
	return wire, nil
}

func ParseWorkerProcReadyV1(wire []byte) (WorkerProcReadyV1, error) {
	if len(wire) != ControlSealWorkerProcReadyBytesV1 ||
		string(wire[:8]) != "T4CSWPR1" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 1 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealWorkerProcReadyBytesV1 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		return WorkerProcReadyV1{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV1 fixed bytes mismatch",
		)
	}
	record := WorkerProcReadyV1{
		AttemptBindingSHA256:    controlSealDigestAt(wire, 24),
		ExecutionGenerationID:   controlSealDigestAt(wire, 56),
		WorkerIdentitySHA256:    controlSealDigestAt(wire, 88),
		ProcExchangeRootSHA256:  controlSealDigestAt(wire, 120),
		AdoptionAckV2SHA256:     controlSealDigestAt(wire, 152),
		WorkerFilterSHA256:      controlSealDigestAt(wire, 184),
		ChannelCloseProofSHA256: controlSealDigestAt(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return WorkerProcReadyV1{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return WorkerProcReadyV1{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV1 is not canonical",
		)
	}
	return record, nil
}

func (record WorkerProcReadyV1) DigestV1() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.worker-proc-ready.v1\x00", wire), nil
}

// WorkerProcReadyV2 is the exact C16 worker-to-controller readiness packet.
type WorkerProcReadyV2 struct {
	AttemptBindingSHA256    [32]byte
	ExecutionGenerationID   [32]byte
	WorkerIdentitySHA256    [32]byte
	ProcExchangeRootSHA256  [32]byte
	AdoptionAckV2SHA256     [32]byte
	ProcTransferSHA256      [32]byte
	ChannelCloseProofSHA256 [32]byte
}

func (record WorkerProcReadyV2) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests(
		"CSE3004", record.AttemptBindingSHA256,
		record.ExecutionGenerationID, record.WorkerIdentitySHA256,
		record.ProcExchangeRootSHA256, record.AdoptionAckV2SHA256,
		record.ProcTransferSHA256, record.ChannelCloseProofSHA256,
	); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealWorkerProcReadyBytesV2)
	copy(wire[:8], "T4CSWPR2")
	binary.LittleEndian.PutUint32(wire[8:12], 2)
	binary.LittleEndian.PutUint32(wire[12:16], ControlSealWorkerProcReadyBytesV2)
	binary.LittleEndian.PutUint32(wire[16:20], 0x0f)
	binary.LittleEndian.PutUint32(wire[20:24], 1)
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{24, record.AttemptBindingSHA256}, {56, record.ExecutionGenerationID},
		{88, record.WorkerIdentitySHA256}, {120, record.ProcExchangeRootSHA256},
		{152, record.AdoptionAckV2SHA256}, {184, record.ProcTransferSHA256},
		{216, record.ChannelCloseProofSHA256},
	} {
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[248:256], 0x7f)
	return wire, nil
}

func ParseWorkerProcReadyV2(wire []byte) (WorkerProcReadyV2, error) {
	if len(wire) != ControlSealWorkerProcReadyBytesV2 ||
		string(wire[:8]) != "T4CSWPR2" ||
		binary.LittleEndian.Uint32(wire[8:12]) != 2 ||
		binary.LittleEndian.Uint32(wire[12:16]) != ControlSealWorkerProcReadyBytesV2 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		return WorkerProcReadyV2{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV2 fixed bytes mismatch",
		)
	}
	record := WorkerProcReadyV2{
		AttemptBindingSHA256:    controlSealDigestAt(wire, 24),
		ExecutionGenerationID:   controlSealDigestAt(wire, 56),
		WorkerIdentitySHA256:    controlSealDigestAt(wire, 88),
		ProcExchangeRootSHA256:  controlSealDigestAt(wire, 120),
		AdoptionAckV2SHA256:     controlSealDigestAt(wire, 152),
		ProcTransferSHA256:      controlSealDigestAt(wire, 184),
		ChannelCloseProofSHA256: controlSealDigestAt(wire, 216),
	}
	canonical, err := record.MarshalBinary()
	if err != nil {
		return WorkerProcReadyV2{}, err
	}
	if !bytes.Equal(wire, canonical) {
		return WorkerProcReadyV2{}, newControlSealError(
			"CSE3004", "WorkerProcReadyV2 is not canonical",
		)
	}
	return record, nil
}

func (record WorkerProcReadyV2) DigestV2() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.worker-proc-ready.v2\x00", wire), nil
}

type CaptureWorkerStartV3 struct {
	AttemptBindingSHA256                    [32]byte
	ExecutionGenerationID                   [32]byte
	CandidateIdentitySHA256                 [32]byte
	WorkerProcReadySHA256                   [32]byte
	ControllerIdentitySHA256                [32]byte
	TraceReceiptPairSHA256                  [32]byte
	BootstrapEnvelopeSHA256                 [32]byte
	BootstrapCommitSHA256                   [32]byte
	ProcBindingSHA256                       [32]byte
	ProcTransferSHA256                      [32]byte
	ProcAdoptionAckSHA256                   [32]byte
	StopObservationSHA256                   [32]byte
	CaptureContractSHA256                   [32]byte
	CaptureDeadlineMonotonicNS              uint64
	SnapshotContainerAuthorityBindingSHA256 [32]byte
}

func (record CaptureWorkerStartV3) MarshalBinary() ([]byte, error) {
	if err := requireControlSealDigests(
		"CSE3005", record.AttemptBindingSHA256, record.ExecutionGenerationID,
		record.CandidateIdentitySHA256, record.WorkerProcReadySHA256,
		record.ControllerIdentitySHA256, record.TraceReceiptPairSHA256,
		record.BootstrapEnvelopeSHA256, record.BootstrapCommitSHA256,
		record.ProcBindingSHA256, record.ProcTransferSHA256,
		record.ProcAdoptionAckSHA256, record.StopObservationSHA256,
		record.CaptureContractSHA256, record.SnapshotContainerAuthorityBindingSHA256,
	); err != nil {
		return nil, err
	}
	if record.CaptureDeadlineMonotonicNS == 0 {
		return nil, newControlSealError("CSE3005", "capture deadline is zero")
	}
	wire := make([]byte, ControlSealWorkerStartBytesV3)
	copy(wire[:8], "T4CSACT3")
	for offset, value := range map[int]uint32{8: 3, 12: 512, 16: 0x0f, 20: 7, 24: 2, 28: 11} {
		binary.LittleEndian.PutUint32(wire[offset:offset+4], value)
	}
	for _, item := range []struct {
		offset int
		value  [32]byte
	}{
		{32, record.AttemptBindingSHA256}, {64, record.ExecutionGenerationID},
		{96, record.CandidateIdentitySHA256}, {128, record.WorkerProcReadySHA256},
		{160, record.ControllerIdentitySHA256}, {192, record.TraceReceiptPairSHA256},
		{224, record.BootstrapEnvelopeSHA256}, {256, record.BootstrapCommitSHA256},
		{288, record.ProcBindingSHA256}, {320, record.ProcTransferSHA256},
		{352, record.ProcAdoptionAckSHA256}, {384, record.StopObservationSHA256},
		{416, record.CaptureContractSHA256}, {464, record.SnapshotContainerAuthorityBindingSHA256},
	} {
		putControlSealDigest(wire, item.offset, item.value)
	}
	binary.LittleEndian.PutUint64(wire[448:456], record.CaptureDeadlineMonotonicNS)
	binary.LittleEndian.PutUint64(wire[456:464], 1)
	return wire, nil
}

func ParseCaptureWorkerStartV3(wire []byte) (CaptureWorkerStartV3, error) {
	if len(wire) != 512 || string(wire[:8]) != "T4CSACT3" ||
		binary.LittleEndian.Uint32(
			wire[8:12],
		) != 3 || binary.LittleEndian.Uint32(wire[12:16]) != 512 ||
		binary.LittleEndian.Uint32(
			wire[16:20],
		) != 0x0f || binary.LittleEndian.Uint32(wire[20:24]) != 7 ||
		binary.LittleEndian.Uint32(
			wire[24:28],
		) != 2 || binary.LittleEndian.Uint32(wire[28:32]) != 11 ||
		binary.LittleEndian.Uint64(wire[456:464]) != 1 || !allZeroV3(wire[496:512]) {
		return CaptureWorkerStartV3{}, newControlSealError(
			"CSE3005",
			"worker activation fixed bytes mismatch",
		)
	}
	record := CaptureWorkerStartV3{
		AttemptBindingSHA256: controlSealDigestAt(
			wire,
			32,
		), ExecutionGenerationID: controlSealDigestAt(wire, 64),
		CandidateIdentitySHA256: controlSealDigestAt(
			wire,
			96,
		), WorkerProcReadySHA256: controlSealDigestAt(wire, 128),
		ControllerIdentitySHA256: controlSealDigestAt(
			wire,
			160,
		), TraceReceiptPairSHA256: controlSealDigestAt(wire, 192),
		BootstrapEnvelopeSHA256: controlSealDigestAt(
			wire,
			224,
		), BootstrapCommitSHA256: controlSealDigestAt(wire, 256),
		ProcBindingSHA256: controlSealDigestAt(
			wire,
			288,
		), ProcTransferSHA256: controlSealDigestAt(wire, 320),
		ProcAdoptionAckSHA256: controlSealDigestAt(
			wire,
			352,
		), StopObservationSHA256: controlSealDigestAt(wire, 384),
		CaptureContractSHA256: controlSealDigestAt(
			wire,
			416,
		), CaptureDeadlineMonotonicNS: binary.LittleEndian.Uint64(wire[448:456]),
		SnapshotContainerAuthorityBindingSHA256: controlSealDigestAt(wire, 464),
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		if err != nil {
			return CaptureWorkerStartV3{}, err
		}
		return CaptureWorkerStartV3{}, newControlSealError(
			"CSE3005",
			"worker activation is not canonical",
		)
	}
	return record, nil
}

func (record CaptureWorkerStartV3) DigestV3() ([32]byte, error) {
	wire, err := record.MarshalBinary()
	if err != nil {
		return [32]byte{}, err
	}
	return controlSealDigest("tetra.control-seal.capture-worker-start.v3\x00", wire), nil
}

// MemrtControlSealReceiptV1 is the exact 160-byte runtime terminal receipt.
type MemrtControlSealReceiptV1 struct {
	LifecycleGeneration uint64
	RootGeneration      uint64
	TerminalControl     uint64
	ControlBase         uint64
	Sequence            uint64
	ControlSHA256       [32]byte
	EvidenceSHA256      [32]byte
	PlanExtentSHA256    [32]byte
}

func (record MemrtControlSealReceiptV1) MarshalBinary() ([]byte, error) {
	if record.LifecycleGeneration != 1 || record.RootGeneration != 1 ||
		record.TerminalControl != 0x0000_0000_0001_000c ||
		record.ControlBase == 0 || record.ControlBase%4096 != 0 ||
		record.Sequence == 0 || record.Sequence&1 != 0 {
		return nil, newControlSealError("CSE3001", "memrt terminal receipt scalar mismatch")
	}
	if err := requireControlSealDigests("CSE3001", record.ControlSHA256,
		record.EvidenceSHA256, record.PlanExtentSHA256); err != nil {
		return nil, err
	}
	wire := make([]byte, ControlSealMemrtReceiptBytesV1)
	binary.LittleEndian.PutUint32(wire[0:4], 1)
	binary.LittleEndian.PutUint32(wire[4:8], 160)
	binary.LittleEndian.PutUint64(wire[8:16], record.LifecycleGeneration)
	binary.LittleEndian.PutUint64(wire[16:24], record.RootGeneration)
	binary.LittleEndian.PutUint64(wire[24:32], record.TerminalControl)
	binary.LittleEndian.PutUint64(wire[32:40], record.ControlBase)
	binary.LittleEndian.PutUint64(wire[40:48], 4096)
	binary.LittleEndian.PutUint32(wire[48:52], ControlSealRequiredSealsV1)
	binary.LittleEndian.PutUint64(wire[56:64], record.Sequence)
	putControlSealDigest(wire, 64, record.ControlSHA256)
	putControlSealDigest(wire, 96, record.EvidenceSHA256)
	putControlSealDigest(wire, 128, record.PlanExtentSHA256)
	return wire, nil
}

func ParseMemrtControlSealReceiptV1(wire []byte) (MemrtControlSealReceiptV1, error) {
	if len(wire) != 160 || binary.LittleEndian.Uint32(wire[0:4]) != 1 ||
		binary.LittleEndian.Uint32(
			wire[4:8],
		) != 160 || binary.LittleEndian.Uint64(wire[40:48]) != 4096 ||
		binary.LittleEndian.Uint32(wire[48:52]) != ControlSealRequiredSealsV1 ||
		binary.LittleEndian.Uint32(wire[52:56]) != 0 {
		return MemrtControlSealReceiptV1{}, newControlSealError(
			"CSE3001",
			"memrt terminal receipt fixed bytes mismatch",
		)
	}
	record := MemrtControlSealReceiptV1{
		LifecycleGeneration: binary.LittleEndian.Uint64(wire[8:16]),
		RootGeneration:      binary.LittleEndian.Uint64(wire[16:24]),
		TerminalControl:     binary.LittleEndian.Uint64(wire[24:32]),
		ControlBase:         binary.LittleEndian.Uint64(wire[32:40]),
		Sequence:            binary.LittleEndian.Uint64(wire[56:64]),
		ControlSHA256: controlSealDigestAt(
			wire,
			64,
		), EvidenceSHA256: controlSealDigestAt(wire, 96),
		PlanExtentSHA256: controlSealDigestAt(wire, 128),
	}
	canonical, err := record.MarshalBinary()
	if err != nil || !bytes.Equal(wire, canonical) {
		if err != nil {
			return MemrtControlSealReceiptV1{}, err
		}
		return MemrtControlSealReceiptV1{}, newControlSealError(
			"CSE3001",
			"memrt terminal receipt is not canonical",
		)
	}
	return record, nil
}
