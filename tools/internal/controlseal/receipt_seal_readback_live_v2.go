package controlseal

// ControlSealReceiptSealReadbackInputV2 binds the controller-retained receipt
// monitor to the exact C7_R2 authority that produced the live observation.
type ControlSealReceiptSealReadbackInputV2 struct {
	ReceiptMonitorFD int
	ReceiptSinkRow   ControlSealBootstrapDescriptorRowV1

	AttemptBindingSHA256           [32]byte
	ExecutionGenerationID          [32]byte
	BootstrapCommitSHA256          [32]byte
	PrivateSinkReservationSHA256   [32]byte
	ControllerIdentitySHA256       [32]byte
	C7R2ProgramSHA256              [32]byte
	TerminalCallsiteManifestSHA256 [32]byte
	CallsiteSHA256                 [4][32]byte

	CandidatePeer                     PeerIdentity
	CandidateReceiptSealedObservation CandidateReceiptSealedObservationV1
	WorkerCommitSentMonotonicNS       uint64
	CandidateCommitSentMonotonicNS    uint64
}
