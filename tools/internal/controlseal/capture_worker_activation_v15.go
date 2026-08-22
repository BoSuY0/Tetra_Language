package controlseal

// CaptureWorkerActivationInputV15 contains the complete authenticated
// predecessor closure for the one C15 worker activation.
type CaptureWorkerActivationInputV15 struct {
	Closure         RuntimeInputClosureV15
	Bootstrap       ProtectedTraceBootstrapResultV15
	Envelope        ControlSealBootstrapCapabilityEnvelopeV1
	ResourceReceipt ControlSealBootstrapResourceReceiptV1
	Commit          ControlSealBootstrapCommitV1

	WorkerFilterSHA256 [32]byte
}

// CaptureWorkerActivationResultV15 owns TimerFD after success. The caller
// must close it only after the full capture and continuation transaction.
type CaptureWorkerActivationResultV15 struct {
	WorkerProcReady            WorkerProcReadyV2
	WorkerProcReadySHA256      [32]byte
	WorkerProcReadyWire        [ControlSealWorkerProcReadyBytesV2]byte
	WorkerProcReadyObservation PacketObservation
	WorkerProcReadyReceivedNS  uint64
	ProcAdoptionAck            CaptureFdAdoptionAckV2
	ProcAdoptionAckSHA256      [32]byte

	StopObservation       InitialWStoppedObservationV1
	StopObservationSHA256 [32]byte

	Activation                CaptureWorkerStartV3
	ActivationSHA256          [32]byte
	ActivationWire            [ControlSealWorkerStartBytesV3]byte
	ActivationSentMonotonicNS uint64

	TimerFD int
}
