package controlseal

// BootstrapResourceMaterializationInputV11 binds all dynamic facts needed to
// create the exact C11 bootstrap object set after ReadyAccepted.
type BootstrapResourceMaterializationInputV11 struct {
	Closure                      RuntimeInputClosureV11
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

// BootstrapResourceMaterializationResultV11 owns every controller-side
// descriptor returned by MaterializeBootstrapResourcesV11. Close releases all
// descriptors in reverse creation order.
type BootstrapResourceMaterializationResultV11 struct {
	Envelope ControlSealBootstrapCapabilityEnvelopeV1
	Receipt  ControlSealBootstrapResourceReceiptV1

	CandidateRights [3]int
	WorkerRights    [6]int

	ReceiptMonitorFD           int
	SnapshotContainerMonitorFD int
	SnapshotReceiptMonitorFD   int

	ownedFDs []int
}

// OwnedFDs returns a copy of the currently owned descriptor set.
func (result *BootstrapResourceMaterializationResultV11) OwnedFDs() []int {
	if result == nil {
		return nil
	}
	return append([]int(nil), result.ownedFDs...)
}

// Close releases every descriptor once and preserves the first close error.
func (result *BootstrapResourceMaterializationResultV11) Close() error {
	if result == nil {
		return nil
	}
	var first error
	for index := len(result.ownedFDs) - 1; index >= 0; index-- {
		if err := closeBootstrapResourceFDV11(result.ownedFDs[index]); err != nil && first == nil {
			first = err
		}
	}
	result.ownedFDs = nil
	return first
}
