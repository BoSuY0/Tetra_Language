//go:build linux && amd64

package controlseal

import (
	"crypto/ed25519"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestCSE3001TraceAuthoritySocketV1UsesSixExactCredentialledPackets(t *testing.T) {
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	clientFD, providerFD := pair[0], pair[1]
	defer syscall.Close(clientFD)
	defer syscall.Close(providerFD)
	if err := syscall.SetsockoptInt(
		providerFD, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1,
	); err != nil {
		t.Fatal(err)
	}
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	contract := liveTraceAuthorityContractFixture(t, clientFD, publicKey)
	candidatePIDFD := openSelfPIDFDV1(t)
	defer syscall.Close(candidatePIDFD)
	workerPIDFD := openSelfPIDFDV1(t)
	defer syscall.Close(workerPIDFD)
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	input := TraceAuthorityExchangeInputV1{
		Contract: contract, AuthorityFD: clientFD,
		CandidatePIDFD: candidatePIDFD, WorkerPIDFD: workerPIDFD,
		AttemptBindingSHA256:         testDigest("live-trace-attempt"),
		CandidateTraceHelloSHA256:    testDigest("live-candidate-hello"),
		WorkerTraceHelloSHA256:       testDigest("live-worker-hello"),
		CandidatePIDFDIdentitySHA256: testDigest("live-candidate-pidfd"),
		WorkerPIDFDIdentitySHA256:    testDigest("live-worker-pidfd"),
		DeadlineMonotonicNS:          now + uint64((5 * time.Second).Nanoseconds()),
	}
	providerResult := make(chan error, 1)
	go func() {
		providerResult <- runTraceAuthorityProviderFixture(
			providerFD, contract, input, privateKey,
		)
	}()
	transcript, err := ExchangeTraceAuthorityV1(input)
	if err != nil {
		_ = syscall.Shutdown(clientFD, syscall.SHUT_RDWR)
		t.Fatal(err)
	}
	if err := <-providerResult; err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateTraceAuthorityTranscriptV1(transcript); err != nil {
		t.Fatal(err)
	}
	if transcript.Exchange.Candidate.RequestObservation.RightsCount != 1 ||
		transcript.Exchange.Worker.RequestObservation.RightsCount != 1 ||
		transcript.FinalizeObservation.RightsCount != 0 ||
		transcript.AttestationObservation.RightsCount != 0 {
		t.Fatal("six-packet rights profile drifted")
	}
}

func liveTraceAuthorityContractFixture(
	t *testing.T,
	clientFD int,
	publicKey [ed25519.PublicKeySize]byte,
) CaptureContractV6 {
	t.Helper()
	peer, err := syscall.GetsockoptUcred(clientFD, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if err != nil {
		t.Fatal(err)
	}
	cookie, err := socketCookieV1(clientFD)
	if err != nil {
		t.Fatal(err)
	}
	identity := TraceAuthorityEndpointIdentityV2(
		TraceAuthorityKeyIDV1(publicKey),
		PeerIdentity{PID: uint32(peer.Pid), UID: peer.Uid, GID: peer.Gid},
		cookie,
	)
	raw := captureContractV6AuthorityFixture(t, publicKey)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	value["trace_authority_identity_sha256"] = hex.EncodeToString(identity[:])
	contract, err := ParseCaptureContractV6(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func runTraceAuthorityProviderFixture(
	fd int,
	contract CaptureContractV6,
	input TraceAuthorityExchangeInputV1,
	privateKey ed25519.PrivateKey,
) error {
	candidateRequest, candidateCredential, candidateReceivedNS, err :=
		receiveTraceProviderRequestFixture(fd)
	if err != nil {
		return err
	}
	candidateFacts, err := parseTraceRequestV1(candidateRequest)
	if err != nil {
		return err
	}
	candidateResponse := traceResponseFixture(
		TraceRoleCandidate,
		candidateFacts.AttemptBindingSHA256,
		candidateFacts.PIDFDIdentitySHA256,
	)
	candidateSentNS, err := monotonicNowV1()
	if err != nil {
		return err
	}
	if _, err := syscall.SendmsgN(fd, candidateResponse[:], nil, nil, 0); err != nil {
		return err
	}
	workerRequest, workerCredential, workerReceivedNS, err :=
		receiveTraceProviderRequestFixture(fd)
	if err != nil {
		return err
	}
	workerFacts, err := parseTraceRequestV1(workerRequest)
	if err != nil {
		return err
	}
	workerResponse := traceResponseFixture(
		TraceRoleWorker,
		workerFacts.AttemptBindingSHA256,
		workerFacts.PIDFDIdentitySHA256,
	)
	workerSentNS, err := monotonicNowV1()
	if err != nil {
		return err
	}
	if _, err := syscall.SendmsgN(fd, workerResponse[:], nil, nil, 0); err != nil {
		return err
	}
	finalize, finalizeCredential, err := receiveTraceProviderFinalizeFixture(fd)
	if err != nil {
		return err
	}
	if finalizeCredential != candidateCredential || finalizeCredential != workerCredential {
		return fmt.Errorf("finalize credential differs from request credential")
	}
	identity, ok := contract.Digest("trace_authority_identity_sha256")
	if !ok {
		return fmt.Errorf("contract trace-authority identity is absent")
	}
	peer := PeerIdentity{
		PID: uint32(os.Getpid()), UID: uint32(os.Getuid()), GID: uint32(os.Getgid()),
	}
	cookie, err := socketCookieV1(input.AuthorityFD)
	if err != nil {
		return err
	}
	exchange := TraceExchangeV1{
		ContractSHA256:          contract.SHA256,
		AuthorityIdentitySHA256: identity,
		Peer:                    peer,
		SocketCookie:            cookie,
		Candidate: TraceRoleExchangeV1{
			Request: candidateRequest, Response: candidateResponse,
			RequestObservation: launchPacketObservationV4(
				TraceRequestBytesV1, 1, candidateCredential,
			),
			ResponseObservation: launchPacketObservationV4(
				TraceResponseBytesV1, 0, peer,
			),
			RequestSentNS:      binary.LittleEndian.Uint64(finalize[112:120]),
			ResponseReceivedNS: binary.LittleEndian.Uint64(finalize[120:128]),
		},
		Worker: TraceRoleExchangeV1{
			Request: workerRequest, Response: workerResponse,
			RequestObservation: launchPacketObservationV4(
				TraceRequestBytesV1, 1, workerCredential,
			),
			ResponseObservation: launchPacketObservationV4(
				TraceResponseBytesV1, 0, peer,
			),
			RequestSentNS:      binary.LittleEndian.Uint64(finalize[128:136]),
			ResponseReceivedNS: binary.LittleEndian.Uint64(finalize[136:144]),
		},
	}
	provider := TraceAuthorityProviderObservationV1{
		CandidateRequestCredential:           candidateCredential,
		CandidateRequestCredentialsCmsgCount: 1,
		WorkerRequestCredential:              workerCredential,
		WorkerRequestCredentialsCmsgCount:    1,
		CandidateRequestReceivedNS:           candidateReceivedNS,
		CandidateResponseSentNS:              candidateSentNS,
		WorkerRequestReceivedNS:              workerReceivedNS,
		WorkerResponseSentNS:                 workerSentNS,
	}
	attestation, _, err := BuildTraceAuthorityAttestationV1(
		exchange, finalize, contract.TraceAuthorityKeyID, provider, privateKey,
	)
	if err != nil {
		return err
	}
	_, err = syscall.SendmsgN(fd, attestation[:], nil, nil, 0)
	return err
}

func receiveTraceProviderRequestFixture(
	fd int,
) ([TraceRequestBytesV1]byte, PeerIdentity, uint64, error) {
	var request [TraceRequestBytesV1]byte
	oob := make([]byte, syscall.CmsgSpace(4)+syscall.CmsgSpace(syscall.SizeofUcred))
	n, oobn, flags, _, err := syscall.Recvmsg(
		fd, request[:], oob, syscall.MSG_CMSG_CLOEXEC,
	)
	if err != nil || n != len(request) || flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return request, PeerIdentity{}, 0, fmt.Errorf(
			"receive trace request: n=%d flags=%d err=%v",
			n,
			flags,
			err,
		)
	}
	rights, credential, err := parseTraceProviderAncillaryFixture(oob[:oobn])
	for _, receivedFD := range rights {
		_ = syscall.Close(receivedFD)
	}
	if err != nil || len(rights) != 1 {
		return request, PeerIdentity{}, 0, fmt.Errorf("trace request ancillary: %v", err)
	}
	now, err := monotonicNowV1()
	return request, credential, now, err
}

func receiveTraceProviderFinalizeFixture(
	fd int,
) ([TraceFinalizeBytesV1]byte, PeerIdentity, error) {
	var finalize [TraceFinalizeBytesV1]byte
	oob := make([]byte, syscall.CmsgSpace(4)+syscall.CmsgSpace(syscall.SizeofUcred))
	n, oobn, flags, _, err := syscall.Recvmsg(
		fd, finalize[:], oob, syscall.MSG_CMSG_CLOEXEC,
	)
	if err != nil || n != len(finalize) || flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return finalize, PeerIdentity{}, fmt.Errorf(
			"receive finalize: n=%d flags=%d err=%v",
			n,
			flags,
			err,
		)
	}
	rights, credential, err := parseTraceProviderAncillaryFixture(oob[:oobn])
	for _, receivedFD := range rights {
		_ = syscall.Close(receivedFD)
	}
	if err != nil || len(rights) != 0 {
		return finalize, PeerIdentity{}, fmt.Errorf("finalize ancillary: %v", err)
	}
	return finalize, credential, nil
}

func parseTraceProviderAncillaryFixture(raw []byte) ([]int, PeerIdentity, error) {
	messages, err := syscall.ParseSocketControlMessage(raw)
	if err != nil {
		return nil, PeerIdentity{}, err
	}
	var rights []int
	var credential PeerIdentity
	credentialCount := 0
	for _, message := range messages {
		switch message.Header.Type {
		case syscall.SCM_RIGHTS:
			values, err := syscall.ParseUnixRights(&message)
			if err != nil {
				return rights, PeerIdentity{}, err
			}
			rights = append(rights, values...)
		case syscall.SCM_CREDENTIALS:
			value, err := syscall.ParseUnixCredentials(&message)
			if err != nil {
				return rights, PeerIdentity{}, err
			}
			credential = PeerIdentity{
				PID: uint32(value.Pid), UID: value.Uid, GID: value.Gid,
			}
			credentialCount++
		default:
			return rights, PeerIdentity{}, fmt.Errorf(
				"unexpected ancillary type %d",
				message.Header.Type,
			)
		}
	}
	if credentialCount != 1 {
		return rights, PeerIdentity{}, fmt.Errorf("credential count = %d", credentialCount)
	}
	return rights, credential, nil
}

func openSelfPIDFDV1(t *testing.T) int {
	t.Helper()
	fd, _, errno := syscall.Syscall(434, uintptr(os.Getpid()), 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	return int(fd)
}
