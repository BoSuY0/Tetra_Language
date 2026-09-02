package controlseal

// CaptureReadyExpectationV14 contains only controller-held facts that exist
// before the candidate Ready packet is accepted under C14.
type CaptureReadyExpectationV14 struct {
	Contract  CaptureContractV14
	Bootstrap ProtectedTraceBootstrapResultV14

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

// CaptureReadyAdmissionResultV14 retains the unchanged Ready/Accepted wire
// result while binding its admission to C14.
type CaptureReadyAdmissionResultV14 = CaptureReadyAdmissionResultV10
