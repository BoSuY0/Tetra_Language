package controlseal

// BootstrapResourceMaterializationInputV15 binds the unchanged post-Ready
// resource transaction to the active C15 contract.
type BootstrapResourceMaterializationInputV15 struct {
	Closure                      RuntimeInputClosureV15
	ReadyAccepted                CaptureReadyAcceptedV1
	ReadyAcceptedSentMonotonicNS uint64
	CandidateTGID                uint32
	CandidateStarttime           uint64
	CandidateIdentitySHA256      [32]byte
	WorkerIdentitySHA256         [32]byte
	CandidateTraceReceiptSHA256  [32]byte
	WorkerTraceReceiptSHA256     [32]byte
	TraceReceiptPairSHA256       [32]byte
	TerminalDeadlineMonotonicNS  uint64
}

type BootstrapResourceMaterializationResultV15 = BootstrapResourceMaterializationResultV14
