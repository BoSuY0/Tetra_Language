package controlseal

import "encoding/binary"

const captureReadyTerminalControlV1 = uint64(0x0000_0000_0001_000c)
const captureReadyDeadlineRemainingMaxNSV15 = uint64(30_000_000_000)

// CaptureReadyExpectationV15 contains only controller-held facts that exist
// before the C15 Ready packet is received. Candidate terminal claims are
// intentionally absent.
type CaptureReadyExpectationV15 struct {
	Contract  CaptureContractV15
	Bootstrap ProtectedTraceBootstrapResultV15

	AdmissionDeadlineMonotonicNS uint64
	CandidateStarttime           uint64
	CandidateTraceStateSHA256    [32]byte
}

// CaptureReadyAdmissionResultV15 preserves the exact Ready observation and
// the current process-state inputs used for controller reauthentication.
type CaptureReadyAdmissionResultV15 struct {
	CaptureReadyAdmissionResultV10

	CandidatePIDFDIdentitySHA256 [32]byte
	CandidateStarttimeTicks      uint64
	CandidateTraceStateSHA256    [32]byte
}

type captureReadyProcessStateV15 struct {
	PIDFDIdentitySHA256 [32]byte
	Starttime           uint64
	TraceStateSHA256    [32]byte
}

// captureReadyTerminalStateDigestV1 recomputes the exact internal
// TerminalStateV1 digest from fixed terminal control and candidate claims.
func captureReadyTerminalStateDigestV1(record CaptureReadyV1) ([32]byte, error) {
	if err := requireControlSealDigestsV3(
		"CSE3001",
		record.ControlPageSHA256,
		record.EvidencePageSHA256,
		record.PlanExtentSHA256,
	); err != nil {
		return [32]byte{}, err
	}
	if record.MemoryRootGeneration != 1 || record.LifecycleGeneration != 1 ||
		record.TerminalEvidenceSequence == 0 ||
		record.TerminalEvidenceSequence&1 != 0 ||
		record.TerminalDeadlineMonotonicNS == 0 {
		return [32]byte{}, failure(
			"CSE3001",
			"terminal-state generation, sequence, or deadline is invalid",
		)
	}
	var scalars [40]byte
	binary.LittleEndian.PutUint64(scalars[0:8], captureReadyTerminalControlV1)
	binary.LittleEndian.PutUint64(scalars[8:16], record.MemoryRootGeneration)
	binary.LittleEndian.PutUint64(scalars[16:24], record.LifecycleGeneration)
	binary.LittleEndian.PutUint64(scalars[24:32], record.TerminalEvidenceSequence)
	binary.LittleEndian.PutUint64(scalars[32:40], record.TerminalDeadlineMonotonicNS)
	return controlSealDigestV3(
		"tetra.control-seal.terminal-state.v1\x00",
		scalars[:],
		record.ControlPageSHA256[:],
		record.EvidencePageSHA256[:],
		record.PlanExtentSHA256[:],
	), nil
}
