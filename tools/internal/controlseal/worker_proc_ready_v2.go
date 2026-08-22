package controlseal

// WorkerProcReadyAuthorityV2 contains only values that the worker owns after
// the exact direct candidate-to-worker process-fd exchange.
type WorkerProcReadyAuthorityV2 struct {
	WorkerIdentitySHA256     [32]byte
	WorkerFilterSHA256       [32]byte
	ProcTransfer             CaptureFdTransferV1
	CandidateProcSourceClose CandidateProcSourceCloseV1
	ProcAdoptionAck          CaptureFdAdoptionAckV2
	ChannelCloseProofSHA256  [32]byte
}

// BuildWorkerProcReadyV2 reconstructs the direct transfer, source-close, and
// adoption chain before the worker reports readiness to the controller.
func BuildWorkerProcReadyV2(
	authority WorkerProcReadyAuthorityV2,
) (WorkerProcReadyV2, error) {
	if _, err := authority.ProcTransfer.MarshalBinary(); err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker direct proc transfer: %v", err)
	}
	if _, err := authority.CandidateProcSourceClose.MarshalBinary(); err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker source-close proof: %v", err)
	}
	transfer := authority.ProcTransfer
	sourceClose := authority.CandidateProcSourceClose
	if sourceClose.AttemptBindingSHA256 != transfer.AttemptBindingSHA256 ||
		sourceClose.ExecutionGenerationID != transfer.ExecutionGenerationID ||
		sourceClose.TransferSHA256 != transfer.TransferSHA256 {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker direct exchange linkage differs")
	}
	sourceCloseSHA256, err := sourceClose.DigestV1()
	if err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker source-close digest: %v", err)
	}
	procRootSHA256, err := ControlSealProcExchangeRootV1(
		transfer.TransferSHA256,
		sourceCloseSHA256,
		sourceClose.DelegatedTableSHA256,
	)
	if err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker proc-exchange root: %v", err)
	}
	if _, err := authority.ProcAdoptionAck.MarshalBinary(); err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker adoption ACK: %v", err)
	}
	if authority.ProcAdoptionAck.AttemptBindingSHA256 != transfer.AttemptBindingSHA256 ||
		authority.ProcAdoptionAck.ProcExchangeRootSHA256 != procRootSHA256 ||
		authority.ProcAdoptionAck.WorkerFilterSHA256 != authority.WorkerFilterSHA256 {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker adoption ACK linkage differs")
	}
	adoptionAckSHA256, err := authority.ProcAdoptionAck.DigestV2()
	if err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker adoption ACK digest: %v", err)
	}
	ready := WorkerProcReadyV2{
		AttemptBindingSHA256:    transfer.AttemptBindingSHA256,
		ExecutionGenerationID:   transfer.ExecutionGenerationID,
		WorkerIdentitySHA256:    authority.WorkerIdentitySHA256,
		ProcExchangeRootSHA256:  procRootSHA256,
		AdoptionAckV2SHA256:     adoptionAckSHA256,
		ProcTransferSHA256:      transfer.TransferSHA256,
		ChannelCloseProofSHA256: authority.ChannelCloseProofSHA256,
	}
	if _, err := ready.MarshalBinary(); err != nil {
		return WorkerProcReadyV2{}, failure("CSE3004", "worker readiness packet: %v", err)
	}
	return ready, nil
}

// ValidateWorkerCaptureActivationV2 makes the worker accept activation only
// when it names the exact direct packet and the exact V2 packet that it sent.
func ValidateWorkerCaptureActivationV2(
	activation CaptureWorkerStartV3,
	authority WorkerProcReadyAuthorityV2,
	sentReady WorkerProcReadyV2,
) error {
	wantReady, err := BuildWorkerProcReadyV2(authority)
	if err != nil {
		return failure("CSE3005", "worker readiness authority: %v", err)
	}
	if sentReady != wantReady {
		return failure("CSE3005", "sent WorkerProcReadyV2 differs from direct authority")
	}
	readySHA256, err := sentReady.DigestV2()
	if err != nil {
		return failure("CSE3005", "digest sent WorkerProcReadyV2: %v", err)
	}
	adoptionAckSHA256, err := authority.ProcAdoptionAck.DigestV2()
	if err != nil {
		return failure("CSE3005", "digest worker adoption ACK: %v", err)
	}
	transfer := authority.ProcTransfer
	if activation.AttemptBindingSHA256 != sentReady.AttemptBindingSHA256 ||
		activation.ExecutionGenerationID != sentReady.ExecutionGenerationID ||
		activation.WorkerProcReadySHA256 != readySHA256 ||
		activation.ProcBindingSHA256 != transfer.ProcBindingSHA256 ||
		activation.ProcTransferSHA256 != transfer.TransferSHA256 ||
		activation.ProcAdoptionAckSHA256 != adoptionAckSHA256 {
		return failure("CSE3005", "worker activation differs from direct authority")
	}
	if err := ValidateSnapshotContainerAuthorityBindingV1(activation); err != nil {
		return failure("CSE3005", "worker snapshot authority binding: %v", err)
	}
	return nil
}
