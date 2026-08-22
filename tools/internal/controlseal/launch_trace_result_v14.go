package controlseal

import "crypto/sha256"

func validateLaunchContextResultV14(
	contract CaptureContractV14,
	result ProtectedTraceBootstrapResultV14,
) (ControlSealPreTraceLaunchContextV1, ControlSealPreTraceLaunchContextV1, error) {
	wantCandidate, wantWorker, err := preTraceLaunchContextsV14(contract)
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			err
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:],
		TraceRoleCandidate,
	)
	if err != nil ||
		ValidateControlSealPreTraceLaunchContextV1(candidate, wantCandidate) != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L10 candidate launch context differs from C14")
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:],
		TraceRoleWorker,
	)
	if err != nil ||
		ValidateControlSealPreTraceLaunchContextV1(worker, wantWorker) != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L10 worker launch context differs from C14")
	}
	wantCandidateHello, err := ProtectedTraceHelloFromLaunchContextV1(candidate)
	if err != nil || result.CandidateHello != wantCandidateHello {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L10 candidate Hello differs from its context")
	}
	wantWorkerHello, err := ProtectedTraceHelloFromLaunchContextV1(worker)
	if err != nil || result.WorkerHello != wantWorkerHello {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L10 worker Hello differs from its context")
	}
	if !validLaunchHelloObservationV5(result.CandidateHelloObservation) ||
		!validLaunchHelloObservationV5(result.WorkerHelloObservation) ||
		result.CandidateHelloObservation.Credentials[0].PID ==
			result.WorkerHelloObservation.Credentials[0].PID {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L10 Hello credential observation is invalid")
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS &&
		result.WorkerHelloReceivedNS <= result.Transcript.Exchange.Candidate.RequestSentNS) {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure("CSE3009", "L10 context and Hello time order drifted")
	}
	exchangeInput := TraceAuthorityExchangeInputV14{
		Contract:                     contract,
		AttemptBindingSHA256:         candidate.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    sha256.Sum256(result.CandidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(result.WorkerHello[:]),
		CandidatePIDFDIdentitySHA256: result.CandidateProcessIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    result.WorkerProcessIdentitySHA256,
	}
	if err := validateProtectedTraceBootstrapTranscriptV14(
		contract,
		exchangeInput,
		result.Transcript,
	); err != nil {
		return ControlSealPreTraceLaunchContextV1{},
			ControlSealPreTraceLaunchContextV1{},
			failure(
				"CSE3009",
				"L10 trace transcript differs from its context exchange: %v",
				err,
			)
	}
	return candidate, worker, nil
}
