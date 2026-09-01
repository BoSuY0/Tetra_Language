//go:build linux && amd64

package controlseal

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

const (
	linuxSOCKCookieV1       = 57
	linuxSysPIDFDSendSignal = 424

	pollInV1   = int16(0x0001)
	pollOutV1  = int16(0x0004)
	pollErrV1  = int16(0x0008)
	pollHupV1  = int16(0x0010)
	pollNvalV1 = int16(0x0020)
)

type tracePollFDV1 struct {
	FD      int32
	Events  int16
	REvents int16
}

// ExchangeTraceAuthorityV1 performs the exact six-packet C6 fd4 transaction.
func ExchangeTraceAuthorityV1(
	input TraceAuthorityExchangeInputV1,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V6,
		ContractLabel:                "C6",
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

// ExchangeTraceAuthorityV8 performs the exact live six-packet exchange under
// the active C8 contract and execution-identity lineage.
func ExchangeTraceAuthorityV8(
	input TraceAuthorityExchangeInputV8,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V8,
		ContractLabel:                "C8",
		ExpectedAttemptBindingSHA256: input.Contract.digests["attempt_binding_sha256"],
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

// ExchangeTraceAuthorityV9 performs the exact live exchange under C9.
func ExchangeTraceAuthorityV9(
	input TraceAuthorityExchangeInputV9,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V9,
		ContractLabel:                "C9",
		ExpectedAttemptBindingSHA256: input.Contract.digests["attempt_binding_sha256"],
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

// ExchangeTraceAuthorityV10 performs the exact live exchange under C10.
func ExchangeTraceAuthorityV10(
	input TraceAuthorityExchangeInputV10,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V10,
		ContractLabel:                "C10",
		ExpectedAttemptBindingSHA256: input.Contract.digests["attempt_binding_sha256"],
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

// ExchangeTraceAuthorityV11 performs the exact live exchange under C11.
func ExchangeTraceAuthorityV11(
	input TraceAuthorityExchangeInputV11,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V11,
		ContractLabel:                "C11",
		ExpectedAttemptBindingSHA256: input.Contract.digests["attempt_binding_sha256"],
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

// ExchangeTraceAuthorityV14 performs the exact live exchange under C14.
func ExchangeTraceAuthorityV14(
	input TraceAuthorityExchangeInputV14,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V14,
		ContractLabel:                "C14",
		ExpectedAttemptBindingSHA256: input.Contract.digests["attempt_binding_sha256"],
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

// ExchangeTraceAuthorityV15 performs the unchanged live exchange under C15.
func ExchangeTraceAuthorityV15(
	input TraceAuthorityExchangeInputV15,
) (TraceAuthorityTranscriptV1, error) {
	return exchangeTraceAuthorityCoreV1(traceAuthorityExchangeInputCoreV1{
		Contract:                     input.Contract.captureContractFieldsV6,
		ConstantProjectionSHA256:     captureContractConstantProjectionSHA256V15,
		ContractLabel:                "C15",
		ExpectedAttemptBindingSHA256: input.Contract.digests["attempt_binding_sha256"],
		AuthorityFD:                  input.AuthorityFD,
		CandidatePIDFD:               input.CandidatePIDFD,
		WorkerPIDFD:                  input.WorkerPIDFD,
		AttemptBindingSHA256:         input.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    input.CandidateTraceHelloSHA256,
		WorkerTraceHelloSHA256:       input.WorkerTraceHelloSHA256,
		CandidatePIDFDIdentitySHA256: input.CandidatePIDFDIdentitySHA256,
		WorkerPIDFDIdentitySHA256:    input.WorkerPIDFDIdentitySHA256,
		DeadlineMonotonicNS:          input.DeadlineMonotonicNS,
	})
}

func exchangeTraceAuthorityCoreV1(
	input traceAuthorityExchangeInputCoreV1,
) (TraceAuthorityTranscriptV1, error) {
	peer, cookie, controller, err := validateTraceAuthoritySocketInputV1(input)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	candidateRequest, err := BuildTraceRequestV1(
		TraceRoleCandidate,
		0,
		input.AttemptBindingSHA256,
		input.CandidateTraceHelloSHA256,
		input.CandidatePIDFDIdentitySHA256,
	)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	workerRequest, err := BuildTraceRequestV1(
		TraceRoleWorker,
		1,
		input.AttemptBindingSHA256,
		input.WorkerTraceHelloSHA256,
		input.WorkerPIDFDIdentitySHA256,
	)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	candidateSentNS, err := sendTraceAuthorityPacketV1(
		input.AuthorityFD,
		candidateRequest[:],
		[]int{input.CandidatePIDFD},
		input.DeadlineMonotonicNS,
	)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	candidateResponseRaw, candidateObservation, candidateReceivedNS, err :=
		receiveTraceAuthorityPacketV1(
			input.AuthorityFD,
			TraceResponseBytesV1,
			input.DeadlineMonotonicNS,
		)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	var candidateResponse [TraceResponseBytesV1]byte
	copy(candidateResponse[:], candidateResponseRaw)
	workerSentNS, err := sendTraceAuthorityPacketV1(
		input.AuthorityFD,
		workerRequest[:],
		[]int{input.WorkerPIDFD},
		input.DeadlineMonotonicNS,
	)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	workerResponseRaw, workerObservation, workerReceivedNS, err :=
		receiveTraceAuthorityPacketV1(
			input.AuthorityFD,
			TraceResponseBytesV1,
			input.DeadlineMonotonicNS,
		)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	var workerResponse [TraceResponseBytesV1]byte
	copy(workerResponse[:], workerResponseRaw)
	identity, ok := input.Contract.digests["trace_authority_identity_sha256"]
	if !ok {
		return TraceAuthorityTranscriptV1{},
			failure("CSE3001", "C6 trace-authority identity is absent")
	}
	exchange := TraceExchangeV1{
		ContractSHA256:          input.Contract.SHA256,
		AuthorityIdentitySHA256: identity,
		Peer:                    peer,
		SocketCookie:            cookie,
		Candidate: TraceRoleExchangeV1{
			Request:  candidateRequest,
			Response: candidateResponse,
			RequestObservation: PacketObservation{
				PayloadBytes: TraceRequestBytesV1,
				RightsCount:  1,
				Credentials:  []PeerIdentity{controller},
				ReceiveFlags: MessageCmsgCloexec,
			},
			ResponseObservation: candidateObservation,
			RequestSentNS:       candidateSentNS,
			ResponseReceivedNS:  candidateReceivedNS,
		},
		Worker: TraceRoleExchangeV1{
			Request:  workerRequest,
			Response: workerResponse,
			RequestObservation: PacketObservation{
				PayloadBytes: TraceRequestBytesV1,
				RightsCount:  1,
				Credentials:  []PeerIdentity{controller},
				ReceiveFlags: MessageCmsgCloexec,
			},
			ResponseObservation: workerObservation,
			RequestSentNS:       workerSentNS,
			ResponseReceivedNS:  workerReceivedNS,
		},
	}
	finalize, _, err := BuildTraceFinalizeV1(exchange)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	finalizeSentNS, err := sendTraceAuthorityPacketV1(
		input.AuthorityFD,
		finalize[:],
		nil,
		input.DeadlineMonotonicNS,
	)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	attestationRaw, attestationObservation, attestationReceivedNS, err :=
		receiveTraceAuthorityPacketV1(
			input.AuthorityFD,
			TraceAttestationBytesV1,
			input.DeadlineMonotonicNS,
		)
	if err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	var attestation [TraceAttestationBytesV1]byte
	copy(attestation[:], attestationRaw)
	transcript := TraceAuthorityTranscriptV1{
		Exchange:  exchange,
		PublicKey: input.Contract.TraceAuthorityPublicKey,
		KeyID:     input.Contract.TraceAuthorityKeyID,
		Finalize:  finalize,
		FinalizeObservation: PacketObservation{
			PayloadBytes: TraceFinalizeBytesV1,
			RightsCount:  0,
			Credentials:  []PeerIdentity{controller},
			ReceiveFlags: MessageCmsgCloexec,
		},
		FinalizeSentNS:         finalizeSentNS,
		Attestation:            attestation,
		AttestationObservation: attestationObservation,
		AttestationReceivedNS:  attestationReceivedNS,
	}
	if _, err := ValidateTraceAuthorityTranscriptV1(transcript); err != nil {
		return TraceAuthorityTranscriptV1{}, err
	}
	return transcript, nil
}

func validateTraceAuthoritySocketInputV1(
	input traceAuthorityExchangeInputCoreV1,
) (PeerIdentity, uint64, PeerIdentity, error) {
	if input.AuthorityFD < 0 || input.CandidatePIDFD < 0 || input.WorkerPIDFD < 0 ||
		input.AuthorityFD == input.CandidatePIDFD ||
		input.AuthorityFD == input.WorkerPIDFD ||
		input.CandidatePIDFD == input.WorkerPIDFD ||
		input.DeadlineMonotonicNS == 0 ||
		digestIsZero(input.AttemptBindingSHA256) ||
		digestIsZero(input.CandidateTraceHelloSHA256) ||
		digestIsZero(input.WorkerTraceHelloSHA256) ||
		digestIsZero(input.CandidatePIDFDIdentitySHA256) ||
		digestIsZero(input.WorkerPIDFDIdentitySHA256) {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 live trace input is incomplete or aliased")
	}
	if !digestIsZero(input.ExpectedAttemptBindingSHA256) &&
		input.AttemptBindingSHA256 != input.ExpectedAttemptBindingSHA256 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "%s live trace attempt differs from contract", input.ContractLabel)
	}
	if input.Contract.SHA256 == ([32]byte{}) ||
		input.Contract.TraceAuthorityPublicKey == ([32]byte{}) ||
		input.Contract.TraceAuthorityKeyID != TraceAuthorityKeyIDV1(
			input.Contract.TraceAuthorityPublicKey,
		) || input.Contract.constantProjectionSHA256 != input.ConstantProjectionSHA256 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "%s live trace contract is not trusted", input.ContractLabel)
	}
	now, err := monotonicNowV1()
	if err != nil || now >= input.DeadlineMonotonicNS {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace exchange deadline is invalid or expired")
	}
	for _, fd := range []int{input.AuthorityFD, input.CandidatePIDFD, input.WorkerPIDFD} {
		flags, err := fcntlGetV6(fd, syscall.F_GETFD)
		if err != nil || flags&syscall.FD_CLOEXEC == 0 {
			return PeerIdentity{}, 0, PeerIdentity{},
				failure("CSE3001", "C6 trace descriptor is not close-on-exec")
		}
	}
	for _, pidfd := range []int{input.CandidatePIDFD, input.WorkerPIDFD} {
		_, _, errno := syscall.Syscall6(
			linuxSysPIDFDSendSignal,
			uintptr(pidfd),
			0,
			0,
			0,
			0,
			0,
		)
		if errno != 0 {
			return PeerIdentity{}, 0, PeerIdentity{},
				failure("CSE3001", "C6 trace right is not a live pidfd: %v", errno)
		}
	}
	var status syscall.Stat_t
	if err := syscall.Fstat(input.AuthorityFD, &status); err != nil ||
		status.Mode&syscall.S_IFMT != syscall.S_IFSOCK {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority fd is not a socket")
	}
	socketType, err := syscall.GetsockoptInt(
		input.AuthorityFD, syscall.SOL_SOCKET, syscall.SO_TYPE,
	)
	if err != nil || socketType != syscall.SOCK_SEQPACKET {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority socket type mismatch")
	}
	protocol, err := syscall.GetsockoptInt(
		input.AuthorityFD, syscall.SOL_SOCKET, syscall.SO_PROTOCOL,
	)
	if err != nil || protocol != 0 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority socket protocol mismatch")
	}
	if _, ok := mustUnixSockaddrV1(syscall.Getsockname(input.AuthorityFD)); !ok {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority local family is not AF_UNIX")
	}
	if _, ok := mustUnixSockaddrV1(syscall.Getpeername(input.AuthorityFD)); !ok {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority peer family is not AF_UNIX")
	}
	if err := syscall.SetsockoptInt(
		input.AuthorityFD, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1,
	); err != nil {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "enable C6 trace authority PASSCRED: %v", err)
	}
	passcred, err := syscall.GetsockoptInt(
		input.AuthorityFD, syscall.SOL_SOCKET, syscall.SO_PASSCRED,
	)
	if err != nil || passcred != 1 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority PASSCRED readback mismatch")
	}
	ucred, err := syscall.GetsockoptUcred(
		input.AuthorityFD, syscall.SOL_SOCKET, syscall.SO_PEERCRED,
	)
	if err != nil || ucred.Pid <= 0 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority peer credential is invalid")
	}
	peer := PeerIdentity{PID: uint32(ucred.Pid), UID: ucred.Uid, GID: ucred.Gid}
	cookie, err := socketCookieV1(input.AuthorityFD)
	if err != nil || cookie == 0 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority socket cookie is invalid")
	}
	identity, ok := input.Contract.digests["trace_authority_identity_sha256"]
	if !ok || identity != TraceAuthorityEndpointIdentityV2(
		input.Contract.TraceAuthorityKeyID, peer, cookie,
	) {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 trace authority endpoint identity mismatch")
	}
	controller := PeerIdentity{
		PID: uint32(os.Getpid()), UID: uint32(os.Getuid()), GID: uint32(os.Getgid()),
	}
	if controller.PID == 0 {
		return PeerIdentity{}, 0, PeerIdentity{},
			failure("CSE3001", "C6 controller credential is invalid")
	}
	return peer, cookie, controller, nil
}

func sendTraceAuthorityPacketV1(
	fd int,
	payload []byte,
	rights []int,
	deadline uint64,
) (uint64, error) {
	if err := waitTraceAuthorityFDV1(fd, pollOutV1, deadline); err != nil {
		return 0, err
	}
	sentNS, err := monotonicNowV1()
	if err != nil || sentNS >= deadline {
		return 0, failure("CSE3001", "C6 trace send deadline expired")
	}
	var ancillary []byte
	if len(rights) != 0 {
		ancillary = syscall.UnixRights(rights...)
	}
	written, err := syscall.SendmsgN(fd, payload, ancillary, nil, syscall.MSG_DONTWAIT)
	if err != nil || written != len(payload) {
		return 0, failure("CSE3001", "send exact C6 trace packet: %v", err)
	}
	return sentNS, nil
}

func receiveTraceAuthorityPacketV1(
	fd int,
	payloadBytes int,
	deadline uint64,
) ([]byte, PacketObservation, uint64, error) {
	if err := waitTraceAuthorityFDV1(fd, pollInV1, deadline); err != nil {
		return nil, PacketObservation{}, 0, err
	}
	payload := make([]byte, payloadBytes)
	ancillary := make([]byte, syscall.CmsgSpace(16)+syscall.CmsgSpace(syscall.SizeofUcred))
	n, oobn, flags, _, err := syscall.Recvmsg(
		fd,
		payload,
		ancillary,
		syscall.MSG_DONTWAIT|syscall.MSG_CMSG_CLOEXEC,
	)
	receivedNS, clockErr := monotonicNowV1()
	if err != nil || clockErr != nil || n != payloadBytes || receivedNS >= deadline ||
		flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return nil, PacketObservation{}, 0,
			failure("CSE3001", "receive exact C6 trace packet: n=%d flags=%d err=%v", n, flags, err)
	}
	rights, credentials, parseErr := parseTraceAuthorityAncillaryV1(ancillary[:oobn])
	for _, receivedFD := range rights {
		_ = syscall.Close(receivedFD)
	}
	if parseErr != nil || len(rights) != 0 || len(credentials) != 1 {
		return nil, PacketObservation{}, 0,
			failure("CSE3001", "C6 trace response ancillary shape mismatch")
	}
	return payload, PacketObservation{
		PayloadBytes: uint64(n),
		RightsCount:  uint32(len(rights)),
		Credentials:  credentials,
		ReceiveFlags: MessageCmsgCloexec,
		MessageFlags: uint32(flags &^ syscall.MSG_CMSG_CLOEXEC),
	}, receivedNS, nil
}

func parseTraceAuthorityAncillaryV1(
	raw []byte,
) ([]int, []PeerIdentity, error) {
	messages, err := syscall.ParseSocketControlMessage(raw)
	if err != nil {
		return nil, nil, err
	}
	var rights []int
	var credentials []PeerIdentity
	for _, message := range messages {
		if message.Header.Level != syscall.SOL_SOCKET {
			return rights, credentials, fmt.Errorf("unexpected ancillary level %d", message.Header.Level)
		}
		switch message.Header.Type {
		case syscall.SCM_RIGHTS:
			values, err := syscall.ParseUnixRights(&message)
			if err != nil {
				return rights, credentials, err
			}
			rights = append(rights, values...)
		case syscall.SCM_CREDENTIALS:
			value, err := syscall.ParseUnixCredentials(&message)
			if err != nil || value.Pid <= 0 {
				return rights, credentials, fmt.Errorf("invalid kernel credential")
			}
			credentials = append(credentials, PeerIdentity{
				PID: uint32(value.Pid), UID: value.Uid, GID: value.Gid,
			})
		default:
			return rights, credentials, fmt.Errorf(
				"unexpected ancillary type %d", message.Header.Type,
			)
		}
	}
	return rights, credentials, nil
}

func waitTraceAuthorityFDV1(fd int, events int16, deadline uint64) error {
	for {
		now, err := monotonicNowV1()
		if err != nil || now >= deadline {
			return failure("CSE3001", "C6 trace exchange deadline expired")
		}
		remaining := deadline - now
		timeout := syscall.Timespec{
			Sec:  int64(remaining / 1_000_000_000),
			Nsec: int64(remaining % 1_000_000_000),
		}
		pollFD := tracePollFDV1{FD: int32(fd), Events: events}
		count, _, errno := syscall.Syscall6(
			syscall.SYS_PPOLL,
			uintptr(unsafe.Pointer(&pollFD)),
			1,
			uintptr(unsafe.Pointer(&timeout)),
			0,
			0,
			0,
		)
		if errno == syscall.EINTR {
			continue
		}
		if errno != 0 || count == 0 {
			return failure("CSE3001", "wait for exact C6 trace packet: %v", errno)
		}
		if pollFD.REvents&(pollErrV1|pollHupV1|pollNvalV1) != 0 ||
			pollFD.REvents&events == 0 {
			return failure("CSE3001", "C6 trace channel closed or changed state")
		}
		return nil
	}
}

func monotonicNowV1() (uint64, error) {
	var value syscall.Timespec
	_, _, errno := syscall.Syscall(
		syscall.SYS_CLOCK_GETTIME,
		uintptr(1),
		uintptr(unsafe.Pointer(&value)),
		0,
	)
	if errno != 0 || value.Sec < 0 || value.Nsec < 0 {
		return 0, errno
	}
	return uint64(value.Sec)*1_000_000_000 + uint64(value.Nsec), nil
}

func socketCookieV1(fd int) (uint64, error) {
	var value uint64
	length := uint32(8)
	_, _, errno := syscall.Syscall6(
		syscall.SYS_GETSOCKOPT,
		uintptr(fd),
		uintptr(syscall.SOL_SOCKET),
		uintptr(linuxSOCKCookieV1),
		uintptr(unsafe.Pointer(&value)),
		uintptr(unsafe.Pointer(&length)),
		0,
	)
	if errno != 0 || length != 8 {
		return 0, errno
	}
	return value, nil
}

func mustUnixSockaddrV1(address syscall.Sockaddr, err error) (*syscall.SockaddrUnix, bool) {
	if err != nil {
		return nil, false
	}
	value, ok := address.(*syscall.SockaddrUnix)
	return value, ok
}
