package controlseal

// ProtectedTraceBootstrapInputV11 is the closed C11 launch boundary for both
// protected endpoints and the live trace authority. Executable descriptors
// remain owned by the caller.
type ProtectedTraceBootstrapInputV11 struct {
	Closure             RuntimeInputClosureV11
	AuthorityFD         int
	CandidateELFFD      int
	WorkerELFFD         int
	DeadlineMonotonicNS uint64
}

// ProtectedTraceBootstrapResultV11 preserves the exact C11 pre-trace context
// and Hello exchange together with the authenticated trace transcript.
type ProtectedTraceBootstrapResultV11 struct {
	Candidate ProtectedEndpointV1
	Worker    ProtectedEndpointV1

	CandidateLaunchContext [ControlSealPreTraceLaunchContextBytesV1]byte
	WorkerLaunchContext    [ControlSealPreTraceLaunchContextBytesV1]byte
	CandidateHello         [ProtectedTraceHelloBytesV1]byte
	WorkerHello            [ProtectedTraceHelloBytesV1]byte

	CandidateHelloObservation PacketObservation
	WorkerHelloObservation    PacketObservation

	CandidateLaunchContextSentNS uint64
	WorkerLaunchContextSentNS    uint64
	CandidateHelloReceivedNS     uint64
	WorkerHelloReceivedNS        uint64

	CandidateProcessIdentitySHA256 [32]byte
	WorkerProcessIdentitySHA256    [32]byte
	Transcript                     TraceAuthorityTranscriptV1
}

func preTraceLaunchContextsV11(
	contract CaptureContractV11,
) (ControlSealPreTraceLaunchContextV1, ControlSealPreTraceLaunchContextV1, error) {
	if !trustedCaptureContractV11(contract) {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3001", "C11 launch-context contract is not trusted")
	}
	digest := func(name string) ([32]byte, error) {
		value, ok := contract.Digest(name)
		if !ok || digestIsZero(value) {
			return [32]byte{}, failure(
				"CSE3001", "C11 launch-context digest %s is absent", name,
			)
		}
		return value, nil
	}
	attempt, err := digest("attempt_binding_sha256")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	generation, err := digest("execution_generation_id")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	candidateELF, err := digest("candidate_elf_sha256")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	workerELF, err := digest("worker_elf_sha256")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	if candidateELF == workerELF {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3001", "C11 candidate and worker ELF digests are not distinct")
	}
	controller, err := digest("controller_identity_sha256")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	receiptSink, err := digest("receipt_sink_policy_sha256")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	captureReadyCallsite, err := digest("capture_ready_callsite_sha256")
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	base := ControlSealPreTraceLaunchContextV1{
		AttemptBindingSHA256:       attempt,
		ExecutionGenerationID:      generation,
		ControllerIdentitySHA256:   controller,
		CaptureContractSHA256:      contract.SHA256,
		ReceiptSinkPolicySHA256:    receiptSink,
		CaptureReadyCallsiteSHA256: captureReadyCallsite,
	}
	candidate := base
	candidate.ImageRole = TraceRoleCandidate
	candidate.RoleELFSHA256 = candidateELF
	worker := base
	worker.ImageRole = TraceRoleWorker
	worker.Sequence = 1
	worker.RoleELFSHA256 = workerELF
	if _, err := candidate.MarshalBinary(); err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	if _, err := worker.MarshalBinary(); err != nil {
		return ControlSealPreTraceLaunchContextV1{}, ControlSealPreTraceLaunchContextV1{}, err
	}
	return candidate, worker, nil
}
