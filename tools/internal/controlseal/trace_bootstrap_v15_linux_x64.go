//go:build linux && amd64

package controlseal

import "crypto/sha256"

type protectedTraceBootstrapDependenciesV15 struct {
	processIdentity func(ProtectedEndpointV1, uint32) ([32]byte, error)
	exchange        func(TraceAuthorityExchangeInputV15) (TraceAuthorityTranscriptV1, error)
}

// BootstrapProtectedTraceEndpointsV15 performs the exact C15 context, Hello,
// and trace-authority sequence before it returns either protected endpoint.
func BootstrapProtectedTraceEndpointsV15(
	input ProtectedTraceBootstrapInputV15,
) (ProtectedTraceBootstrapResultV15, error) {
	return bootstrapProtectedTraceEndpointsV15(input, protectedTraceBootstrapDependenciesV15{
		processIdentity: protectedTraceEndpointProcessIdentityV1,
		exchange:        ExchangeTraceAuthorityV15,
	})
}

func bootstrapProtectedTraceEndpointsV15(
	input ProtectedTraceBootstrapInputV15,
	dependencies protectedTraceBootstrapDependenciesV15,
) (result ProtectedTraceBootstrapResultV15, resultErr error) {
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
			"C15 protected trace bootstrap input is incomplete or aliased",
		)
	}
	if err := ValidateCaptureRuntimeInputDigestsV15(
		input.Closure.Contract,
		input.Closure.Inputs,
	); err != nil {
		return result, err
	}
	if err := ValidateControllerExecutableBytesV15(
		input.Closure.Contract,
		input.Closure.Inputs.CurrentExecutable,
	); err != nil {
		return result, err
	}
	now, err := monotonicNowV1()
	if err != nil || now >= input.DeadlineMonotonicNS {
		return result, failure(
			"CSE3001",
			"C15 protected trace bootstrap deadline is invalid or expired",
		)
	}

	candidateContext, workerContext, err := preTraceLaunchContextsV15(input.Closure.Contract)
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
			closeProtectedTraceBootstrapResultV15(&result)
		}
	}()
	result.Worker, resultErr = LaunchProtectedEndpointV1(
		int(workerExecutable.Fd()),
		"tetra-control-seal-worker-v15",
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.Candidate, resultErr = LaunchProtectedEndpointV1(
		int(candidateExecutable.Fd()),
		"tetra-control-seal-candidate-v15",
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
			"C15 pre-trace context and Hello order drifted",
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

	exchangeInput := TraceAuthorityExchangeInputV15{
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
	if resultErr = validateProtectedTraceBootstrapTranscriptV15(
		input.Closure.Contract,
		exchangeInput,
		result.Transcript,
	); resultErr != nil {
		return result, resultErr
	}
	if result.WorkerHelloReceivedNS > result.Transcript.Exchange.Candidate.RequestSentNS {
		return result, failure(
			"CSE3001",
			"C15 Hello completed after the first trace request",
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

func closeProtectedTraceBootstrapResultV15(result *ProtectedTraceBootstrapResultV15) {
	if result == nil {
		return
	}
	closeProtectedTraceEndpointV8(&result.Candidate)
	closeProtectedTraceEndpointV8(&result.Worker)
}
