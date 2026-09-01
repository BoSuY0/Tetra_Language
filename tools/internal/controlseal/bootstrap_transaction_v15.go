package controlseal

// BootstrapCapabilityTransactionInputV15 binds the unchanged resource
// transaction to the active C15 runtime-input closure.
type BootstrapCapabilityTransactionInputV15 struct {
	Closure         RuntimeInputClosureV15
	Envelope        ControlSealBootstrapCapabilityEnvelopeV1
	ResourceReceipt ControlSealBootstrapResourceReceiptV1

	CandidateControlFD int
	WorkerControlFD    int
	CandidatePeer      PeerIdentity
	WorkerPeer         PeerIdentity
	CandidateRights    []int
	WorkerRights       []int

	CandidatePrivateSinkReservation CandidatePrivateSinkReservationV2
	CandidateFD3BindingSHA256       [32]byte
	WorkerFD3BindingSHA256          [32]byte
	DeadlineMonotonicNS             uint64
}

type BootstrapCapabilityTransactionResultV15 = BootstrapCapabilityTransactionResultV14

func bootstrapCapabilityTransactionInputV14FromV15(
	input BootstrapCapabilityTransactionInputV15,
) BootstrapCapabilityTransactionInputV14 {
	return BootstrapCapabilityTransactionInputV14{
		Closure: RuntimeInputClosureV14{
			Contract: CaptureContractV14{
				captureContractFieldsV6: input.Closure.Contract.captureContractFieldsV6,
			},
			Inputs: input.Closure.Inputs,
		},
		Envelope:                        input.Envelope,
		ResourceReceipt:                 input.ResourceReceipt,
		CandidateControlFD:              input.CandidateControlFD,
		WorkerControlFD:                 input.WorkerControlFD,
		CandidatePeer:                   input.CandidatePeer,
		WorkerPeer:                      input.WorkerPeer,
		CandidateRights:                 input.CandidateRights,
		WorkerRights:                    input.WorkerRights,
		CandidatePrivateSinkReservation: input.CandidatePrivateSinkReservation,
		CandidateFD3BindingSHA256:       input.CandidateFD3BindingSHA256,
		WorkerFD3BindingSHA256:          input.WorkerFD3BindingSHA256,
		DeadlineMonotonicNS:             input.DeadlineMonotonicNS,
	}
}
