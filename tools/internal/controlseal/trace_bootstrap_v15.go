package controlseal

// ProtectedTraceBootstrapInputV15 is the closed C15 launch boundary for both
// protected endpoints and the live trace authority.
type ProtectedTraceBootstrapInputV15 struct {
	Closure             RuntimeInputClosureV15
	AuthorityFD         int
	CandidateELFFD      int
	WorkerELFFD         int
	DeadlineMonotonicNS uint64
}

// C15 changes no pre-trace wire or observation. The versioned alias prevents
// the Ready admission from accepting a C14 contract value.
type ProtectedTraceBootstrapResultV15 = ProtectedTraceBootstrapResultV14

func preTraceLaunchContextsV15(
	contract CaptureContractV15,
) (ControlSealPreTraceLaunchContextV1, ControlSealPreTraceLaunchContextV1, error) {
	if !trustedCaptureContractV15(contract) {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3001", "C15 launch-context contract is not trusted")
	}
	digest := func(name string) ([32]byte, error) {
		value, ok := contract.Digest(name)
		if !ok || digestIsZero(value) {
			return [32]byte{}, failure(
				"CSE3001", "C15 launch-context digest %s is absent", name,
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
			failure("CSE3001", "C15 candidate and worker ELF digests are not distinct")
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

func validateProtectedTraceBootstrapTranscriptV15(
	contract CaptureContractV15,
	input TraceAuthorityExchangeInputV15,
	transcript TraceAuthorityTranscriptV1,
) error {
	if _, err := ValidateTraceAuthorityTranscriptV1(transcript); err != nil {
		return err
	}
	identity, identityOK := contract.Digest("trace_authority_identity_sha256")
	if !trustedCaptureContractV15(contract) || !identityOK ||
		transcript.Exchange.ContractSHA256 != contract.SHA256 ||
		transcript.Exchange.AuthorityIdentitySHA256 != identity ||
		transcript.PublicKey != contract.TraceAuthorityPublicKey ||
		transcript.KeyID != contract.TraceAuthorityKeyID {
		return failure(
			"CSE3001",
			"protected trace transcript differs from C15 authority",
		)
	}
	candidate, candidateErr := parseTraceRequestV1(transcript.Exchange.Candidate.Request)
	worker, workerErr := parseTraceRequestV1(transcript.Exchange.Worker.Request)
	if candidateErr != nil || workerErr != nil ||
		candidate.Role != TraceRoleCandidate || candidate.Sequence != 0 ||
		worker.Role != TraceRoleWorker || worker.Sequence != 1 ||
		candidate.AttemptBindingSHA256 != input.AttemptBindingSHA256 ||
		worker.AttemptBindingSHA256 != input.AttemptBindingSHA256 ||
		candidate.TraceHelloSHA256 != input.CandidateTraceHelloSHA256 ||
		worker.TraceHelloSHA256 != input.WorkerTraceHelloSHA256 ||
		candidate.PIDFDIdentitySHA256 != input.CandidatePIDFDIdentitySHA256 ||
		worker.PIDFDIdentitySHA256 != input.WorkerPIDFDIdentitySHA256 {
		return failure(
			"CSE3001",
			"protected trace C15 transcript request projection drifted",
		)
	}
	return nil
}
