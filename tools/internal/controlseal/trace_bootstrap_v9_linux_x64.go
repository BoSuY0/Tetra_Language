//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"os"
	"syscall"
)

type protectedTraceBootstrapDependenciesV9 struct {
	processIdentity func(ProtectedEndpointV1, uint32) ([32]byte, error)
	exchange        func(TraceAuthorityExchangeInputV9) (TraceAuthorityTranscriptV1, error)
}

// BootstrapProtectedTraceEndpointsV9 performs the exact C9 context, Hello,
// and trace-authority sequence before it returns either protected endpoint.
func BootstrapProtectedTraceEndpointsV9(
	input ProtectedTraceBootstrapInputV9,
) (ProtectedTraceBootstrapResultV9, error) {
	return bootstrapProtectedTraceEndpointsV9(input, protectedTraceBootstrapDependenciesV9{
		processIdentity: protectedTraceEndpointProcessIdentityV1,
		exchange:        ExchangeTraceAuthorityV9,
	})
}

func bootstrapProtectedTraceEndpointsV9(
	input ProtectedTraceBootstrapInputV9,
	dependencies protectedTraceBootstrapDependenciesV9,
) (result ProtectedTraceBootstrapResultV9, resultErr error) {
	result.Candidate.PIDFD, result.Candidate.ControlFD = -1, -1
	result.Worker.PIDFD, result.Worker.ControlFD = -1, -1
	if dependencies.processIdentity == nil || dependencies.exchange == nil ||
		input.AuthorityFD < 0 || input.CandidateELFFD < 0 || input.WorkerELFFD < 0 ||
		input.AuthorityFD == input.CandidateELFFD ||
		input.AuthorityFD == input.WorkerELFFD ||
		input.CandidateELFFD == input.WorkerELFFD ||
		input.DeadlineMonotonicNS == 0 {
		return result, failure("CSE3001", "C9 protected trace bootstrap input is incomplete or aliased")
	}
	if err := ValidateCaptureRuntimeInputDigestsV9(
		input.Closure.Contract, input.Closure.Inputs,
	); err != nil {
		return result, err
	}
	if err := ValidateControllerExecutableBytesV9(
		input.Closure.Contract, input.Closure.Inputs.CurrentExecutable,
	); err != nil {
		return result, err
	}
	now, err := monotonicNowV1()
	if err != nil || now >= input.DeadlineMonotonicNS {
		return result, failure("CSE3001", "C9 protected trace bootstrap deadline is invalid or expired")
	}

	candidateContext, workerContext, err := preTraceLaunchContextsV1(input.Closure.Contract)
	if err != nil {
		return result, err
	}
	candidateExecutable, err := MaterializeSealedExecutableV1(
		input.CandidateELFFD, candidateContext.RoleELFSHA256,
	)
	if err != nil {
		return result, err
	}
	defer candidateExecutable.Close()
	workerExecutable, err := MaterializeSealedExecutableV1(
		input.WorkerELFFD, workerContext.RoleELFSHA256,
	)
	if err != nil {
		return result, err
	}
	defer workerExecutable.Close()

	defer func() {
		if resultErr != nil {
			closeProtectedTraceBootstrapResultV9(&result)
		}
	}()
	result.Worker, resultErr = LaunchProtectedEndpointV1(
		int(workerExecutable.Fd()), "tetra-control-seal-worker-v9",
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.Candidate, resultErr = LaunchProtectedEndpointV1(
		int(candidateExecutable.Fd()), "tetra-control-seal-candidate-v9",
	)
	if resultErr != nil {
		return result, resultErr
	}

	result.CandidateLaunchContext, result.CandidateLaunchContextSentNS, resultErr =
		sendProtectedTraceLaunchContextV1(
			result.Candidate, candidateContext, input.DeadlineMonotonicNS,
		)
	if resultErr != nil {
		return result, resultErr
	}
	result.WorkerLaunchContext, result.WorkerLaunchContextSentNS, resultErr =
		sendProtectedTraceLaunchContextV1(
			result.Worker, workerContext, input.DeadlineMonotonicNS,
		)
	if resultErr != nil {
		return result, resultErr
	}

	attempt := candidateContext.AttemptBindingSHA256
	result.CandidateHello, result.CandidateHelloObservation,
		result.CandidateHelloReceivedNS, resultErr = receiveProtectedTraceHelloObservationV1(
		result.Candidate, TraceRoleCandidate, attempt, input.DeadlineMonotonicNS,
	)
	if resultErr != nil {
		return result, resultErr
	}
	result.WorkerHello, result.WorkerHelloObservation,
		result.WorkerHelloReceivedNS, resultErr = receiveProtectedTraceHelloObservationV1(
		result.Worker, TraceRoleWorker, attempt, input.DeadlineMonotonicNS,
	)
	if resultErr != nil {
		return result, resultErr
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS) {
		return result, failure("CSE3001", "C9 pre-trace context and Hello order drifted")
	}

	result.CandidateProcessIdentitySHA256, resultErr = dependencies.processIdentity(
		result.Candidate, TraceRoleCandidate,
	)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}
	result.WorkerProcessIdentitySHA256, resultErr = dependencies.processIdentity(
		result.Worker, TraceRoleWorker,
	)
	if resultErr != nil {
		return result, asProtectedTraceFailureV1(resultErr)
	}

	exchangeInput := TraceAuthorityExchangeInputV9{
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
	if resultErr = validateProtectedTraceBootstrapTranscriptV9(
		input.Closure.Contract, exchangeInput, result.Transcript,
	); resultErr != nil {
		return result, resultErr
	}
	if result.WorkerHelloReceivedNS > result.Transcript.Exchange.Candidate.RequestSentNS {
		return result, failure("CSE3001", "C9 Hello completed after the first trace request")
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

func sendProtectedTraceLaunchContextV1(
	endpoint ProtectedEndpointV1,
	context ControlSealPreTraceLaunchContextV1,
	deadline uint64,
) ([ControlSealPreTraceLaunchContextBytesV1]byte, uint64, error) {
	var result [ControlSealPreTraceLaunchContextBytesV1]byte
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return result, 0, err
	}
	wire, err := context.MarshalBinary()
	if err != nil {
		return result, 0, err
	}
	sentNS, err := sendTraceAuthorityPacketV1(endpoint.ControlFD, wire, nil, deadline)
	if err != nil {
		return result, 0, err
	}
	copy(result[:], wire)
	return result, sentNS, nil
}

// ReceiveProtectedTraceLaunchContextV1 authenticates the controller through
// both SCM_CREDENTIALS and SO_PEERCRED before it returns the exact C9 packet.
func ReceiveProtectedTraceLaunchContextV1(
	controlFD int,
	wantRole uint32,
	deadline uint64,
) (ControlSealPreTraceLaunchContextV1, PacketObservation, uint64, error) {
	if controlFD < 0 ||
		(wantRole != TraceRoleCandidate && wantRole != TraceRoleWorker) ||
		deadline == 0 {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0,
			failure("CSE3001", "pre-trace launch-context receiver input is invalid")
	}
	socketType, err := syscall.GetsockoptInt(controlFD, syscall.SOL_SOCKET, syscall.SO_TYPE)
	if err != nil || socketType != syscall.SOCK_SEQPACKET {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0,
			failure("CSE3001", "pre-trace launch-context fd is not SOCK_SEQPACKET")
	}
	passcred, err := syscall.GetsockoptInt(controlFD, syscall.SOL_SOCKET, syscall.SO_PASSCRED)
	if err != nil || passcred != 1 {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0,
			failure("CSE3001", "pre-trace launch-context fd lacks SO_PASSCRED")
	}
	peer, err := syscall.GetsockoptUcred(controlFD, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if err != nil || peer.Pid <= 0 {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0,
			failure("CSE3001", "pre-trace launch-context peer is invalid")
	}
	raw, observation, receivedNS, err := receiveTraceAuthorityPacketV1(
		controlFD, ControlSealPreTraceLaunchContextBytesV1, deadline,
	)
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0, err
	}
	wantCredential := PeerIdentity{
		PID: uint32(peer.Pid), UID: peer.Uid, GID: peer.Gid,
	}
	if observation.PayloadBytes != ControlSealPreTraceLaunchContextBytesV1 ||
		observation.RightsCount != 0 ||
		len(observation.Credentials) != 1 ||
		observation.Credentials[0] != wantCredential ||
		observation.ReceiveFlags != MessageCmsgCloexec ||
		observation.MessageFlags != 0 {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0,
			failure("CSE3001", "pre-trace launch-context credential or ancillary shape drifted")
	}
	context, err := ParseControlSealPreTraceLaunchContextV1(raw, wantRole)
	if err != nil {
		return ControlSealPreTraceLaunchContextV1{}, PacketObservation{}, 0, err
	}
	return context, observation, receivedNS, nil
}

func validateProtectedTraceBootstrapTranscriptV9(
	contract CaptureContractV9,
	input TraceAuthorityExchangeInputV9,
	transcript TraceAuthorityTranscriptV1,
) error {
	if _, err := ValidateTraceAuthorityTranscriptV1(transcript); err != nil {
		return err
	}
	identity, identityOK := contract.Digest("trace_authority_identity_sha256")
	if !trustedCaptureContractV9(contract) || !identityOK ||
		transcript.Exchange.ContractSHA256 != contract.SHA256 ||
		transcript.Exchange.AuthorityIdentitySHA256 != identity ||
		transcript.PublicKey != contract.TraceAuthorityPublicKey ||
		transcript.KeyID != contract.TraceAuthorityKeyID {
		return failure("CSE3001", "protected trace transcript differs from C9 authority")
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
		return failure("CSE3001", "protected trace C9 transcript request projection drifted")
	}
	return nil
}

func receiveProtectedTraceHelloObservationV1(
	endpoint ProtectedEndpointV1,
	role uint32,
	attempt [32]byte,
	deadline uint64,
) ([ProtectedTraceHelloBytesV1]byte, PacketObservation, uint64, error) {
	var result [ProtectedTraceHelloBytesV1]byte
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return result, PacketObservation{}, 0, err
	}
	raw, observation, receivedNS, err := receiveTraceAuthorityPacketV1(
		endpoint.ControlFD, ProtectedTraceHelloBytesV1, deadline,
	)
	if err != nil {
		return result, PacketObservation{}, 0, err
	}
	wantCredential := PeerIdentity{
		PID: uint32(endpoint.Process.Pid),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
	if observation.PayloadBytes != ProtectedTraceHelloBytesV1 ||
		observation.RightsCount != 0 ||
		len(observation.Credentials) != 1 ||
		observation.Credentials[0] != wantCredential ||
		observation.ReceiveFlags != MessageCmsgCloexec ||
		observation.MessageFlags != 0 {
		return result, PacketObservation{}, 0,
			failure("CSE3001", "protected trace Hello credential or ancillary shape drifted")
	}
	result, err = parseProtectedTraceHelloV1(raw, role, attempt)
	if err != nil {
		return result, PacketObservation{}, 0, err
	}
	return result, observation, receivedNS, nil
}

func closeProtectedTraceBootstrapResultV9(result *ProtectedTraceBootstrapResultV9) {
	if result == nil {
		return
	}
	closeProtectedTraceEndpointV8(&result.Candidate)
	closeProtectedTraceEndpointV8(&result.Worker)
}
