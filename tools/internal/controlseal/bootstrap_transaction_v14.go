package controlseal

import "crypto/sha256"

// BootstrapCapabilityTransactionInputV14 extends the unchanged bootstrap wire
// transaction with the exact C14 resource receipt and static input closure.
type BootstrapCapabilityTransactionInputV14 struct {
	Closure         RuntimeInputClosureV14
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

// BootstrapCapabilityTransactionResultV14 preserves the C14 resource receipt
// digest together with the complete unchanged PREPARE/ACK/COMMIT transcript.
type BootstrapCapabilityTransactionResultV14 struct {
	BootstrapCapabilityTransactionResultV10
	ResourceReceiptSHA256 [32]byte
}

func validateBootstrapTransactionInputV14(
	input BootstrapCapabilityTransactionInputV14,
) (BootstrapCapabilityTransactionInputV10, [32]byte, error) {
	return validateBootstrapTransactionInputV14WithAuthority(
		input,
		"C14",
		func() error {
			return ValidateCaptureRuntimeInputDigestsV14(
				input.Closure.Contract,
				input.Closure.Inputs,
			)
		},
	)
}

func validateBootstrapTransactionInputV14WithAuthority(
	input BootstrapCapabilityTransactionInputV14,
	contractLabel string,
	validateStatic func() error,
) (BootstrapCapabilityTransactionInputV10, [32]byte, error) {
	var transaction BootstrapCapabilityTransactionInputV10
	if validateStatic == nil {
		return transaction, [32]byte{}, failure(
			"CSE3002",
			"%s bootstrap transaction static authority is absent",
			contractLabel,
		)
	}
	if err := validateStatic(); err != nil {
		return transaction, [32]byte{}, failure(
			"CSE3002",
			"%s bootstrap transaction static closure is invalid: %v",
			contractLabel,
			err,
		)
	}
	identity := input.Closure.Contract.ExecutionIdentityV1()
	controllerIdentity, controllerOK := input.Closure.Contract.Digest(
		"controller_identity_sha256",
	)
	if !controllerOK ||
		input.Envelope.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		input.Envelope.ExecutionGenerationID != identity.ExecutionGenerationID ||
		input.Envelope.CaptureContractSHA256 != input.Closure.Contract.SHA256 ||
		input.Envelope.ControllerIdentitySHA256 != controllerIdentity ||
		input.Envelope.SourceTreeSHA256 != identity.SourceTreeSHA256 ||
		input.Envelope.HeadCommitSHA256 != identity.HeadCommitSHA256 ||
		input.DeadlineMonotonicNS != input.Envelope.TerminalDeadlineMonotonicNS {
		return transaction, [32]byte{}, failure(
			"CSE3002",
			"%s bootstrap transaction differs from contract authority",
			contractLabel,
		)
	}
	candidateBinding, err := ObserveControlChannelBindingV1(
		input.CandidateControlFD,
		identity.AttemptBindingSHA256,
		identity.ExecutionGenerationID,
		TraceRoleCandidate,
		input.Envelope.CandidateIdentitySHA256,
		controllerIdentity,
	)
	if err != nil {
		return transaction, [32]byte{}, err
	}
	workerBinding, err := ObserveControlChannelBindingV1(
		input.WorkerControlFD,
		identity.AttemptBindingSHA256,
		identity.ExecutionGenerationID,
		TraceRoleWorker,
		input.Envelope.WorkerIdentitySHA256,
		controllerIdentity,
	)
	if err != nil {
		return transaction, [32]byte{}, err
	}
	candidateFD3BindingSHA256, err := candidateBinding.DigestV1()
	if err != nil {
		return transaction, [32]byte{}, err
	}
	workerFD3BindingSHA256, err := workerBinding.DigestV1()
	if err != nil {
		return transaction, [32]byte{}, err
	}
	if candidateBinding.SocketCookie == workerBinding.SocketCookie ||
		candidateFD3BindingSHA256 != input.CandidateFD3BindingSHA256 ||
		workerFD3BindingSHA256 != input.WorkerFD3BindingSHA256 {
		return transaction, [32]byte{}, failure(
			"CSE3002",
			"%s bootstrap fd3 binding differs from live kernel authority",
			contractLabel,
		)
	}
	candidateELFSHA256 := sha256.Sum256(input.Closure.Inputs.CandidateELF)
	rtmLinkEvidenceSHA256 := sha256.Sum256(input.Closure.Inputs.RTMLinkEvidence)
	if err := ValidateControlSealBootstrapResourceClosureV1(
		input.ResourceReceipt,
		input.Envelope,
		candidateELFSHA256,
		rtmLinkEvidenceSHA256,
	); err != nil {
		return transaction, [32]byte{}, failure(
			"CSE3002",
			"%s bootstrap resource replay failed: %v",
			contractLabel,
			err,
		)
	}
	resourceReceiptSHA256, err := input.ResourceReceipt.DigestV1()
	if err != nil {
		return transaction, [32]byte{}, err
	}
	transaction = BootstrapCapabilityTransactionInputV10{
		Envelope:                        input.Envelope,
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
	if _, _, _, _, err := validateBootstrapTransactionInputV10(transaction); err != nil {
		return BootstrapCapabilityTransactionInputV10{}, [32]byte{}, err
	}
	return transaction, resourceReceiptSHA256, nil
}
