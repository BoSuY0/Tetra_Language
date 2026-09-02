package controlseal

// CaptureReadyExpectationV11 contains only controller-held facts that exist
// before the candidate Ready packet is accepted under C11.
type CaptureReadyExpectationV11 struct {
	Contract  CaptureContractV11
	Bootstrap ProtectedTraceBootstrapResultV11

	ControlPageSHA256           [32]byte
	EvidencePageSHA256          [32]byte
	PlanExtentSHA256            [32]byte
	TerminalStateSHA256         [32]byte
	TerminalDeadlineMonotonicNS uint64
	ControlPageBase             uint64
	EvidencePageBase            uint64
	PlanExtentBase              uint64
	CandidateStarttime          uint64
	CandidateTraceStateSHA256   [32]byte
}

// CaptureReadyAdmissionResultV11 retains the unchanged Ready/Accepted wire
// result while binding its admission to C11.
type CaptureReadyAdmissionResultV11 = CaptureReadyAdmissionResultV10
