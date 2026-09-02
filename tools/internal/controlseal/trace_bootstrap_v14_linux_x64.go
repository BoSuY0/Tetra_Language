//go:build linux && amd64

package controlseal

import "crypto/sha256"

type protectedTraceBootstrapDependenciesV14 struct {
	processIdentity func(ProtectedEndpointV1, uint32) ([32]byte, error)
	exchange        func(TraceAuthorityExchangeInputV14) (TraceAuthorityTranscriptV1, error)
}

// BootstrapProtectedTraceEndpointsV14 performs the exact C14 context, Hello,
// and trace-authority sequence before it returns either protected endpoint.
func BootstrapProtectedTraceEndpointsV14(
	input ProtectedTraceBootstrapInputV14,
) (ProtectedTraceBootstrapResultV14, error) {
	return bootstrapProtectedTraceEndpointsV14(input, protectedTraceBootstrapDependenciesV14{
		processIdentity: protectedTraceEndpointProcessIdentityV1,
		exchange:        ExchangeTraceAuthorityV14,
	})
}

func bootstrapProtectedTraceEndpointsV14(
	input ProtectedTraceBootstrapInputV14,
	dependencies protectedTraceBootstrapDependenciesV14,
) (result ProtectedTraceBootstrapResultV14, resultErr error) {
	result.Candidate.PIDFD, result.Candidate.ControlFD = -1, -1
	result.Worker.PIDFD, result.Worker.ControlFD = -1, -1
	if dependencies.processIdentity == nil || dependencies.exchange == nil ||
		input.AuthorityFD < 0 || input.CandidateELFFD < 0 || input.WorkerELFFD < 0 ||
		input.AuthorityFD == input.CandidateELFFD ||
		input.AuthorityFD == input.WorkerELFFD ||
		input.CandidateELFFD == input.WorkerELFFD ||
		input.DeadlineMonotonicNS == 0 {
		return result, failure(
			"CSE3001",
			"C14 protected trace bootstrap input is incomplete or aliased",
		)
	}
	if err := ValidateCaptureRuntimeInputDigestsV14(
		input.Closure.Contract,
		input.Closure.Inputs,
	); err != nil {
		return result, err
	}
	if err := ValidateControllerExecutableBytesV14(
		input.Closure.Contract,
		input.Closure.Inputs.CurrentExecutable,
	); err != nil {
		return result, err
	}
	now, err := monotonicNowV1()
	if err != nil || now >= input.DeadlineMonotonicNS {
		return result, failure(
			"CSE3001",
			"C14 protected trace bootstrap deadline is invalid or expired",
		)
	}

	candidateContext, workerContext, err := preTraceLaunchContextsV14(input.Closure.Contract)
	if err != nil {
		return result, err
	}
	candidateExecutable, err := MaterializeSealedExecutableV1(
		input.CandidateELFFD,
		candidateContext.RoleELFSHA256,
	)
	if err != nil {
		return result, err
	}
	defer candidateExecutable.Close()
	workerExecutable, err := MaterializeSealedExecutableV1(
		input.WorkerELFFD,
		workerContext.RoleELFSHA256,
	)
	if err != nil {
		return result, err
	}
	defer workerExecutable.Close()

	defer func() {
		if resultErr != nil {
			closeProtectedTraceBootstrapResultV14(&result)
		}
	}()
	result.Worker, resultErr = LaunchProtectedEndpointV1(
		int(workerExecutable.Fd()),
		"tetra-control-seal-worker-v14",
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.Candidate, resultErr = LaunchProtectedEndpointV1(
		int(candidateExecutable.Fd()),
		"tetra-control-seal-candidate-v14",
	)
	if resultErr != nil {
		return result, resultErr
	}

	result.CandidateLaunchContext, result.CandidateLaunchContextSentNS, resultErr =
		sendProtectedTraceLaunchContextV1(
			result.Candidate,
			candidateContext,
			input.DeadlineMonotonicNS,
		)
	if resultErr != nil {
		return result, resultErr
	}
	result.WorkerLaunchContext, result.WorkerLaunchContextSentNS, resultErr =
		sendProtectedTraceLaunchContextV1(
			result.Worker,
			workerContext,
			input.DeadlineMonotonicNS,
		)
	if resultErr != nil {
		return result, resultErr
	}

	attempt := candidateContext.AttemptBindingSHA256
	result.CandidateHello, result.CandidateHelloObservation,
		result.CandidateHelloReceivedNS, resultErr = receiveProtectedTraceHelloObservationV1(
		result.Candidate,
		TraceRoleCandidate,
		attempt,
		input.DeadlineMonotonicNS,
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.WorkerHello, result.WorkerHelloObservation,
		result.WorkerHelloReceivedNS, resultErr = receiveProtectedTraceHelloObservationV1(
		result.Worker,
		TraceRoleWorker,
		attempt,
		input.DeadlineMonotonicNS,
	)
	if resultErr != nil {
		return result, resultErr
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS) {
		return result, failure(
			"CSE3001",
			"C14 pre-trace context and Hello order drifted",
		)
	}

	result.CandidateProcessIdentitySHA256, resultErr = dependencies.processIdentity(
		result.Candidate,
		TraceRoleCandidate,
	)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}
	result.WorkerProcessIdentitySHA256, resultErr = dependencies.processIdentity(
		result.Worker,
		TraceRoleWorker,
	)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}

	exchangeInput := TraceAuthorityExchangeInputV14{
		Contract:                     input.Closure.Contract,
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               result.Candidate.PIDFD,
		WorkerPIDFD:                  result.Worker.PIDFD,
		AttemptBindingSHA256:         attempt,
		CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
		CandidatePIDFDIdentitySHA256: result.CandidateProcessIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    result.WorkerProcessIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	}
	result.Transcript, resultErr = dependencies.exchange(exchangeInput)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}
	if resultErr = validateProtectedTraceBootstrapTranscriptV14(
		input.Closure.Contract,
		exchangeInput,
		result.Transcript,
	); resultErr != nil {
		return result, resultErr
	}
	if result.WorkerHelloReceivedNS > result.Transcript.Exchange.Candidate.RequestSentNS {
		return result, failure(
			"CSE3001",
			"C14 Hello completed after the first trace request",
		)
	}
	if resultErr = sendProtectedTraceReceiptV1(
		result.Candidate,
		TraceRoleCandidate,
		attempt,
		result.CandidateProcessIdentitySHA256,
		result.Transcript.Exchange.Candidate.Response,
		input.DeadlineMonotonicNS,
	); resultErr != nil {
		return result, resultErr
	}
	if resultErr = sendProtectedTraceReceiptV1(
		result.Worker,
		TraceRoleWorker,
		attempt,
		result.WorkerProcessIdentitySHA256,
		result.Transcript.Exchange.Worker.Response,
		input.DeadlineMonotonicNS,
	); resultErr != nil {
		return result, resultErr
	}
	return result, nil
}

func validateProtectedTraceBootstrapTranscriptV14(
	contract CaptureContractV14,
	input TraceAuthorityExchangeInputV14,
	transcript TraceAuthorityTranscriptV1,
) error {
	if _, err := ValidateTraceAuthorityTranscriptV1(transcript); err != nil {
		return err
	}
	identity, identityOK := contract.Digest("trace_authority_identity_sha256")
	if !trustedCaptureContractV14(contract) || !identityOK ||
		transcript.Exchange.ContractSHA256 != contract.SHA256 ||
		transcript.Exchange.AuthorityIdentitySHA256 != identity ||
		transcript.PublicKey != contract.TraceAuthorityPublicKey ||
		transcript.KeyID != contract.TraceAuthorityKeyID {
		return failure(
			"CSE3001",
			"protected trace transcript differs from C14 authority",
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
			"protected trace C14 transcript request projection drifted",
		)
	}
	return nil
}

func closeProtectedTraceBootstrapResultV14(result *ProtectedTraceBootstrapResultV14) {
	if result == nil {
		return
	}
	closeProtectedTraceEndpointV8(&result.Candidate)
	closeProtectedTraceEndpointV8(&result.Worker)
}
