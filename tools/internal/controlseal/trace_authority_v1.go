package controlseal

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
)

const (
	TraceRoleCandidate = uint32(5)
	TraceRoleWorker    = uint32(6)

	TraceRequestBytesV1     = 128
	TraceResponseBytesV1    = 512
	TraceFinalizeBytesV1    = 256
	TraceAttestationBytesV1 = 512
)

const (
	traceAuthorityKeyDomainV1         = "tetra.control-seal.trace-authority-key.v1\x00"
	traceAuthorityEndpointDomainV2    = "tetra.control-seal.trace-authority-endpoint.v2\x00"
	traceRequestDomainV1              = "tetra.control-seal.trace-request.v1\x00"
	traceRequestPairDomainV1          = "tetra.control-seal.trace-request-pair.v1\x00"
	traceExchangeDomainV1             = "tetra.control-seal.trace-exchange.v1\x00"
	traceFinalizeDomainV1             = "tetra.control-seal.trace-finalize.v1\x00"
	traceAttestationSignatureDomainV1 = "tetra.control-seal.trace-authority-attestation.v1\x00"
	traceAttestedExchangeDomainV1     = "tetra.control-seal.trace-attested-exchange.v1\x00"
)

// TraceRoleExchangeV1 preserves one exact request-response packet pair and
// both controller-side kernel observations.
type TraceRoleExchangeV1 struct {
	Request             [TraceRequestBytesV1]byte
	Response            [TraceResponseBytesV1]byte
	RequestObservation  PacketObservation
	ResponseObservation PacketObservation
	RequestSentNS       uint64
	ResponseReceivedNS  uint64
}

// TraceExchangeV1 is the controller-observed four-packet C5 exchange that the
// C6 finalization and signed provider attestation bind.
type TraceExchangeV1 struct {
	ContractSHA256          [32]byte
	AuthorityIdentitySHA256 [32]byte
	Peer                    PeerIdentity
	SocketCookie            uint64
	Candidate               TraceRoleExchangeV1
	Worker                  TraceRoleExchangeV1
}

// TraceAuthorityProviderObservationV1 contains the provider facts that are
// encoded in and signed by TetraTraceAuthorityAttestationV1.
type TraceAuthorityProviderObservationV1 struct {
	CandidateRequestCredential           PeerIdentity
	CandidateRequestCredentialsCmsgCount uint32
	WorkerRequestCredential              PeerIdentity
	WorkerRequestCredentialsCmsgCount    uint32
	CandidateRequestReceivedNS           uint64
	CandidateResponseSentNS              uint64
	WorkerRequestReceivedNS              uint64
	WorkerResponseSentNS                 uint64
}

// TraceAuthorityTranscriptV1 is the complete six-packet C6 transcript.
type TraceAuthorityTranscriptV1 struct {
	Exchange               TraceExchangeV1
	PublicKey              [ed25519.PublicKeySize]byte
	KeyID                  [32]byte
	Finalize               [TraceFinalizeBytesV1]byte
	FinalizeObservation    PacketObservation
	FinalizeSentNS         uint64
	Attestation            [TraceAttestationBytesV1]byte
	AttestationObservation PacketObservation
	AttestationReceivedNS  uint64
}

// TraceAuthorityExchangeInputV1 contains the exact live C6 fd4 exchange
// authority. The two pidfds remain owned by the caller.
type TraceAuthorityExchangeInputV1 struct {
	Contract                     CaptureContractV6
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityExchangeInputV8 contains the same exact six-packet exchange
// inputs but binds them to the active C8 contract lineage.
type TraceAuthorityExchangeInputV8 struct {
	Contract                     CaptureContractV8
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityExchangeInputV9 binds the same six-packet exchange to the C9
// pre-trace launch-context lineage.
type TraceAuthorityExchangeInputV9 struct {
	Contract                     CaptureContractV9
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityExchangeInputV10 binds the unchanged six-packet exchange to
// the causal C10 bootstrap-reservation lineage.
type TraceAuthorityExchangeInputV10 struct {
	Contract                     CaptureContractV10
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityExchangeInputV11 binds the unchanged six-packet exchange to
// the C11 post-Ready bootstrap-resource lineage.
type TraceAuthorityExchangeInputV11 struct {
	Contract                     CaptureContractV11
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityExchangeInputV14 binds the unchanged six-packet exchange to
// the active C14 candidate-sink callsite lineage.
type TraceAuthorityExchangeInputV14 struct {
	Contract                     CaptureContractV14
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityExchangeInputV15 binds the unchanged trace exchange to the
// C15 Ready-authority lineage.
type TraceAuthorityExchangeInputV15 struct {
	Contract                     CaptureContractV15
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

type traceAuthorityExchangeInputCoreV1 struct {
	Contract                     captureContractFieldsV6
	ConstantProjectionSHA256     [32]byte
	ContractLabel                string
	ExpectedAttemptBindingSHA256 [32]byte
	AuthorityFD                  int
	CandidatePIDFD               int
	WorkerPIDFD                  int
	AttemptBindingSHA256         [32]byte
	CandidateTraceHelloSHA256    [32]byte
	WorkerTraceHelloSHA256       [32]byte
	CandidatePIDFDIdentitySHA256 [32]byte
	WorkerPIDFDIdentitySHA256    [32]byte
	DeadlineMonotonicNS          uint64
}

// TraceAuthorityTranscriptDigestsV1 contains all offline replay roots.
type TraceAuthorityTranscriptDigestsV1 struct {
	CandidateRequestSHA256  [32]byte
	WorkerRequestSHA256     [32]byte
	RequestPairSHA256       [32]byte
	CandidateResponseSHA256 [32]byte
	WorkerResponseSHA256    [32]byte
	ResponsePairSHA256      [32]byte
	ExchangeSHA256          [32]byte
	FinalizeSHA256          [32]byte
	AttestationSHA256       [32]byte
	AttestedExchangeSHA256  [32]byte
}

type traceRequestFactsV1 struct {
	Role                 uint32
	Sequence             uint32
	AttemptBindingSHA256 [32]byte
	TraceHelloSHA256     [32]byte
	PIDFDIdentitySHA256  [32]byte
}

// TraceAuthorityKeyIDV1 derives the exact contract key identifier.
func TraceAuthorityKeyIDV1(publicKey [ed25519.PublicKeySize]byte) [32]byte {
	return traceDomainDigest(traceAuthorityKeyDomainV1, publicKey[:])
}

// TraceAuthorityEndpointIdentityV2 binds the provider key to one kernel Unix
// socket endpoint instance.
func TraceAuthorityEndpointIdentityV2(
	keyID [32]byte,
	peer PeerIdentity,
	socketCookie uint64,
) [32]byte {
	var scalars [24]byte
	binary.LittleEndian.PutUint32(scalars[0:4], peer.PID)
	binary.LittleEndian.PutUint32(scalars[4:8], peer.UID)
	binary.LittleEndian.PutUint32(scalars[8:12], peer.GID)
	binary.LittleEndian.PutUint64(scalars[16:24], socketCookie)
	return traceDomainDigest(traceAuthorityEndpointDomainV2, keyID[:], scalars[:])
}

// BuildTraceRequestV1 materializes one exact 128-byte pidfd request.
func BuildTraceRequestV1(
	role uint32,
	sequence uint32,
	attemptBindingSHA256 [32]byte,
	traceHelloSHA256 [32]byte,
	pidfdIdentitySHA256 [32]byte,
) ([TraceRequestBytesV1]byte, error) {
	var raw [TraceRequestBytesV1]byte
	if (role != TraceRoleCandidate || sequence != 0) &&
		(role != TraceRoleWorker || sequence != 1) {
		return raw, failure("CSE3001", "trace request role or sequence drifted")
	}
	if digestIsZero(attemptBindingSHA256) || digestIsZero(traceHelloSHA256) ||
		digestIsZero(pidfdIdentitySHA256) {
		return raw, failure("CSE3001", "trace request contains a zero authority digest")
	}
	copy(raw[0:8], "T4CSTRQ1")
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], TraceRequestBytesV1)
	binary.LittleEndian.PutUint32(raw[16:20], role)
	binary.LittleEndian.PutUint32(raw[20:24], sequence)
	copy(raw[24:56], attemptBindingSHA256[:])
	copy(raw[56:88], traceHelloSHA256[:])
	copy(raw[88:120], pidfdIdentitySHA256[:])
	return raw, nil
}

func parseTraceRequestV1(raw [TraceRequestBytesV1]byte) (traceRequestFactsV1, error) {
	facts := traceRequestFactsV1{
		Role:                 binary.LittleEndian.Uint32(raw[16:20]),
		Sequence:             binary.LittleEndian.Uint32(raw[20:24]),
		AttemptBindingSHA256: digestAt(raw[:], 24),
		TraceHelloSHA256:     digestAt(raw[:], 56),
		PIDFDIdentitySHA256:  digestAt(raw[:], 88),
	}
	if string(raw[0:8]) != "T4CSTRQ1" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != TraceRequestBytesV1 ||
		((facts.Role != TraceRoleCandidate || facts.Sequence != 0) &&
			(facts.Role != TraceRoleWorker || facts.Sequence != 1)) ||
		digestIsZero(facts.AttemptBindingSHA256) ||
		digestIsZero(facts.TraceHelloSHA256) ||
		digestIsZero(facts.PIDFDIdentitySHA256) ||
		!allZero(raw[120:128]) {
		return traceRequestFactsV1{}, failure(
			"CSE3001",
			"trace request fixed bytes or authority fields mismatch",
		)
	}
	return facts, nil
}

func validateTracePacketV1(
	observation PacketObservation,
	want PeerIdentity,
	payload uint64,
	rights uint32,
) error {
	if want.PID == 0 || observation.PayloadBytes != payload ||
		observation.RightsCount != rights || len(observation.Credentials) != 1 ||
		observation.Credentials[0] != want ||
		observation.ReceiveFlags != MessageCmsgCloexec ||
		observation.MessageFlags != 0 {
		return failure(
			"CSE3001",
			"trace packet kernel observation mismatch: payload=%d rights=%d credentials=%v receive=%#x message=%#x want=%v/%d/%d",
			observation.PayloadBytes,
			observation.RightsCount,
			observation.Credentials,
			observation.ReceiveFlags,
			observation.MessageFlags,
			want,
			payload,
			rights,
		)
	}
	return nil
}

func validateTraceExchangeV1(
	exchange TraceExchangeV1,
) (TraceAuthorityTranscriptDigestsV1, traceRequestFactsV1, traceRequestFactsV1, error) {
	var digests TraceAuthorityTranscriptDigestsV1
	if digestIsZero(exchange.ContractSHA256) ||
		digestIsZero(exchange.AuthorityIdentitySHA256) ||
		exchange.Peer.PID == 0 || exchange.SocketCookie == 0 {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "trace exchange endpoint authority is incomplete")
	}
	candidateRequest, err := parseTraceRequestV1(exchange.Candidate.Request)
	if err != nil || candidateRequest.Role != TraceRoleCandidate || candidateRequest.Sequence != 0 {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "candidate trace request is invalid")
	}
	workerRequest, err := parseTraceRequestV1(exchange.Worker.Request)
	if err != nil || workerRequest.Role != TraceRoleWorker || workerRequest.Sequence != 1 ||
		workerRequest.AttemptBindingSHA256 != candidateRequest.AttemptBindingSHA256 {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "worker trace request is invalid")
	}
	controller := firstTraceCredential(exchange.Candidate.RequestObservation)
	if controller.PID == 0 ||
		firstTraceCredential(exchange.Worker.RequestObservation) != controller {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "trace request credentials are not one controller")
	}
	for _, row := range []struct {
		observation PacketObservation
		want        PeerIdentity
		payload     uint64
		rights      uint32
	}{
		{exchange.Candidate.RequestObservation, controller, TraceRequestBytesV1, 1},
		{exchange.Candidate.ResponseObservation, exchange.Peer, TraceResponseBytesV1, 0},
		{exchange.Worker.RequestObservation, controller, TraceRequestBytesV1, 1},
		{exchange.Worker.ResponseObservation, exchange.Peer, TraceResponseBytesV1, 0},
	} {
		if err := validateTracePacketV1(row.observation, row.want, row.payload, row.rights); err != nil {
			return digests, traceRequestFactsV1{}, traceRequestFactsV1{}, err
		}
	}
	if !(exchange.Candidate.RequestSentNS > 0 &&
		exchange.Candidate.RequestSentNS < exchange.Candidate.ResponseReceivedNS &&
		exchange.Candidate.ResponseReceivedNS < exchange.Worker.RequestSentNS &&
		exchange.Worker.RequestSentNS < exchange.Worker.ResponseReceivedNS) {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "trace exchange controller monotonic order mismatch")
	}
	candidateRole, candidateAttempt, err := validateTraceReceiptV1(exchange.Candidate.Response[:])
	if err != nil || candidateRole != TraceRoleCandidate ||
		candidateAttempt != candidateRequest.AttemptBindingSHA256 ||
		digestAt(exchange.Candidate.Response[:], 160) != candidateRequest.PIDFDIdentitySHA256 {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "candidate trace response does not bind its request")
	}
	workerRole, workerAttempt, err := validateTraceReceiptV1(exchange.Worker.Response[:])
	if err != nil || workerRole != TraceRoleWorker ||
		workerAttempt != workerRequest.AttemptBindingSHA256 ||
		digestAt(exchange.Worker.Response[:], 160) != workerRequest.PIDFDIdentitySHA256 {
		return digests, traceRequestFactsV1{}, traceRequestFactsV1{},
			failure("CSE3001", "worker trace response does not bind its request")
	}
	digests.CandidateRequestSHA256 = traceDomainDigest(
		traceRequestDomainV1, exchange.Candidate.Request[:],
	)
	digests.WorkerRequestSHA256 = traceDomainDigest(
		traceRequestDomainV1, exchange.Worker.Request[:],
	)
	digests.RequestPairSHA256 = traceDomainDigest(
		traceRequestPairDomainV1,
		exchange.Candidate.Request[:], exchange.Worker.Request[:],
	)
	digests.CandidateResponseSHA256 = sha256.Sum256(exchange.Candidate.Response[:])
	digests.WorkerResponseSHA256 = sha256.Sum256(exchange.Worker.Response[:])
	digests.ResponsePairSHA256 = tracePlainDigest(
		exchange.Candidate.Response[:], exchange.Worker.Response[:],
	)
	digests.ExchangeSHA256 = traceExchangeDigestV1(exchange, digests, controller)
	return digests, candidateRequest, workerRequest, nil
}

// BuildTraceFinalizeV1 produces the exact controller finalization record.
func BuildTraceFinalizeV1(
	exchange TraceExchangeV1,
) ([TraceFinalizeBytesV1]byte, [32]byte, error) {
	var raw [TraceFinalizeBytesV1]byte
	digests, _, _, err := validateTraceExchangeV1(exchange)
	if err != nil {
		return raw, [32]byte{}, err
	}
	candidateResponseCredential := firstTraceCredential(exchange.Candidate.ResponseObservation)
	workerResponseCredential := firstTraceCredential(exchange.Worker.ResponseObservation)
	copy(raw[0:8], "T4CSTFN1")
	binary.LittleEndian.PutUint32(raw[8:12], 1)
	binary.LittleEndian.PutUint32(raw[12:16], TraceFinalizeBytesV1)
	copy(raw[16:48], exchange.ContractSHA256[:])
	copy(raw[48:80], digests.ExchangeSHA256[:])
	copy(raw[80:112], exchange.AuthorityIdentitySHA256[:])
	binary.LittleEndian.PutUint64(raw[112:120], exchange.Candidate.RequestSentNS)
	binary.LittleEndian.PutUint64(raw[120:128], exchange.Candidate.ResponseReceivedNS)
	binary.LittleEndian.PutUint64(raw[128:136], exchange.Worker.RequestSentNS)
	binary.LittleEndian.PutUint64(raw[136:144], exchange.Worker.ResponseReceivedNS)
	putTraceCredential(raw[144:160], candidateResponseCredential, 0)
	putTraceCredential(raw[160:176], workerResponseCredential, 0)
	copy(raw[176:208], digests.CandidateResponseSHA256[:])
	copy(raw[208:240], digests.WorkerResponseSHA256[:])
	digest := traceDomainDigest(traceFinalizeDomainV1, raw[:])
	return raw, digest, nil
}

// BuildTraceAuthorityAttestationV1 produces the exact signed provider record.
func BuildTraceAuthorityAttestationV1(
	exchange TraceExchangeV1,
	finalize [TraceFinalizeBytesV1]byte,
	keyID [32]byte,
	provider TraceAuthorityProviderObservationV1,
	privateKey ed25519.PrivateKey,
) ([TraceAttestationBytesV1]byte, [32]byte, error) {
	var raw [TraceAttestationBytesV1]byte
	digests, _, _, err := validateTraceExchangeV1(exchange)
	if err != nil {
		return raw, [32]byte{}, err
	}
	wantFinalize, finalizeDigest, err := BuildTraceFinalizeV1(exchange)
	if err != nil || !bytes.Equal(finalize[:], wantFinalize[:]) {
		return raw, [32]byte{}, failure("CSE3001", "trace finalization record mismatch")
	}
	if len(privateKey) != ed25519.PrivateKeySize {
		return raw, [32]byte{}, failure("CSE3001", "trace authority private key size mismatch")
	}
	var publicKey [ed25519.PublicKeySize]byte
	copy(publicKey[:], privateKey[ed25519.SeedSize:])
	if keyID == ([32]byte{}) || keyID != TraceAuthorityKeyIDV1(publicKey) {
		return raw, [32]byte{}, failure(
			"CSE3001",
			"trace authority signing key identifier mismatch",
		)
	}
	controller := firstTraceCredential(exchange.Candidate.RequestObservation)
	if provider.CandidateRequestCredential != controller ||
		provider.WorkerRequestCredential != controller ||
		provider.CandidateRequestCredentialsCmsgCount != 1 ||
		provider.WorkerRequestCredentialsCmsgCount != 1 ||
		!providerTimesAreExact(exchange, provider) {
		return raw, [32]byte{}, failure("CSE3001", "trace authority provider observation mismatch")
	}
	copy(raw[0:16], []byte("T4CSTRACEAUTHV1\x00"))
	binary.LittleEndian.PutUint32(raw[16:20], TraceAttestationBytesV1)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], 31)
	binary.LittleEndian.PutUint32(raw[28:32], 2)
	copy(raw[32:64], exchange.ContractSHA256[:])
	copy(raw[64:96], exchange.AuthorityIdentitySHA256[:])
	copy(raw[96:128], keyID[:])
	copy(raw[128:160], digests.RequestPairSHA256[:])
	copy(raw[160:192], digests.ResponsePairSHA256[:])
	copy(raw[192:224], digests.ExchangeSHA256[:])
	copy(raw[224:256], finalizeDigest[:])
	copy(raw[256:288], digests.CandidateRequestSHA256[:])
	copy(raw[288:320], digests.WorkerRequestSHA256[:])
	copy(raw[320:352], digests.CandidateResponseSHA256[:])
	copy(raw[352:384], digests.WorkerResponseSHA256[:])
	putTraceCredential(
		raw[384:400], provider.CandidateRequestCredential,
		provider.CandidateRequestCredentialsCmsgCount,
	)
	putTraceCredential(
		raw[400:416], provider.WorkerRequestCredential,
		provider.WorkerRequestCredentialsCmsgCount,
	)
	binary.LittleEndian.PutUint64(raw[416:424], provider.CandidateRequestReceivedNS)
	binary.LittleEndian.PutUint64(raw[424:432], provider.CandidateResponseSentNS)
	binary.LittleEndian.PutUint64(raw[432:440], provider.WorkerRequestReceivedNS)
	binary.LittleEndian.PutUint64(raw[440:448], provider.WorkerResponseSentNS)
	message := append([]byte(traceAttestationSignatureDomainV1), raw[:448]...)
	copy(raw[448:512], ed25519.Sign(privateKey, message))
	return raw, sha256.Sum256(raw[:]), nil
}

// ValidateTraceAuthorityTranscriptV1 independently replays the complete C6
// binary transcript and verifies its contract-bound Ed25519 signature.
func ValidateTraceAuthorityTranscriptV1(
	transcript TraceAuthorityTranscriptV1,
) (TraceAuthorityTranscriptDigestsV1, error) {
	digests, _, _, err := validateTraceExchangeV1(transcript.Exchange)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if transcript.PublicKey == ([ed25519.PublicKeySize]byte{}) ||
		transcript.KeyID != TraceAuthorityKeyIDV1(transcript.PublicKey) ||
		transcript.KeyID == ([32]byte{}) ||
		transcript.Exchange.AuthorityIdentitySHA256 != TraceAuthorityEndpointIdentityV2(
			transcript.KeyID, transcript.Exchange.Peer, transcript.Exchange.SocketCookie,
		) {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3001", "trace authority key or endpoint identity mismatch")
	}
	wantFinalize, finalizeDigest, err := BuildTraceFinalizeV1(transcript.Exchange)
	if err != nil || !bytes.Equal(transcript.Finalize[:], wantFinalize[:]) {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3001", "trace finalization record is not exact")
	}
	controller := firstTraceCredential(transcript.Exchange.Candidate.RequestObservation)
	if err := validateTracePacketV1(
		transcript.FinalizeObservation, controller, TraceFinalizeBytesV1, 0,
	); err != nil || transcript.FinalizeSentNS <= transcript.Exchange.Worker.ResponseReceivedNS {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3001", "trace finalization packet or order mismatch")
	}
	provider, err := validateTraceAttestationV1(
		transcript.Attestation, transcript.PublicKey, transcript.KeyID,
		transcript.Exchange, transcript.Finalize, digests, finalizeDigest,
	)
	if err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	if provider.WorkerResponseSentNS >= transcript.FinalizeSentNS ||
		transcript.AttestationReceivedNS <= transcript.FinalizeSentNS ||
		transcript.AttestationReceivedNS <= provider.WorkerResponseSentNS {
		return TraceAuthorityTranscriptDigestsV1{},
			failure("CSE3001", "trace finalize or attestation monotonic order mismatch")
	}
	if err := validateTracePacketV1(
		transcript.AttestationObservation,
		transcript.Exchange.Peer,
		TraceAttestationBytesV1,
		0,
	); err != nil {
		return TraceAuthorityTranscriptDigestsV1{}, err
	}
	digests.FinalizeSHA256 = finalizeDigest
	digests.AttestationSHA256 = sha256.Sum256(transcript.Attestation[:])
	digests.AttestedExchangeSHA256 = traceDomainDigest(
		traceAttestedExchangeDomainV1,
		digests.ExchangeSHA256[:],
		digests.FinalizeSHA256[:],
		digests.AttestationSHA256[:],
	)
	return digests, nil
}

func validateTraceAttestationV1(
	raw [TraceAttestationBytesV1]byte,
	publicKey [ed25519.PublicKeySize]byte,
	keyID [32]byte,
	exchange TraceExchangeV1,
	finalize [TraceFinalizeBytesV1]byte,
	digests TraceAuthorityTranscriptDigestsV1,
	finalizeDigest [32]byte,
) (TraceAuthorityProviderObservationV1, error) {
	provider := TraceAuthorityProviderObservationV1{
		CandidateRequestCredential: PeerIdentity{
			PID: binary.LittleEndian.Uint32(raw[384:388]),
			UID: binary.LittleEndian.Uint32(raw[388:392]),
			GID: binary.LittleEndian.Uint32(raw[392:396]),
		},
		CandidateRequestCredentialsCmsgCount: binary.LittleEndian.Uint32(raw[396:400]),
		WorkerRequestCredential: PeerIdentity{
			PID: binary.LittleEndian.Uint32(raw[400:404]),
			UID: binary.LittleEndian.Uint32(raw[404:408]),
			GID: binary.LittleEndian.Uint32(raw[408:412]),
		},
		WorkerRequestCredentialsCmsgCount: binary.LittleEndian.Uint32(raw[412:416]),
		CandidateRequestReceivedNS:        binary.LittleEndian.Uint64(raw[416:424]),
		CandidateResponseSentNS:           binary.LittleEndian.Uint64(raw[424:432]),
		WorkerRequestReceivedNS:           binary.LittleEndian.Uint64(raw[432:440]),
		WorkerResponseSentNS:              binary.LittleEndian.Uint64(raw[440:448]),
	}
	controller := firstTraceCredential(exchange.Candidate.RequestObservation)
	if string(raw[0:16]) != "T4CSTRACEAUTHV1\x00" ||
		binary.LittleEndian.Uint32(raw[16:20]) != TraceAttestationBytesV1 ||
		binary.LittleEndian.Uint32(raw[20:24]) != 1 ||
		binary.LittleEndian.Uint32(raw[24:28]) != 31 ||
		binary.LittleEndian.Uint32(raw[28:32]) != 2 ||
		digestAt(raw[:], 32) != exchange.ContractSHA256 ||
		digestAt(raw[:], 64) != exchange.AuthorityIdentitySHA256 ||
		digestAt(raw[:], 96) != keyID ||
		digestAt(raw[:], 128) != digests.RequestPairSHA256 ||
		digestAt(raw[:], 160) != digests.ResponsePairSHA256 ||
		digestAt(raw[:], 192) != digests.ExchangeSHA256 ||
		digestAt(raw[:], 224) != finalizeDigest ||
		digestAt(raw[:], 256) != digests.CandidateRequestSHA256 ||
		digestAt(raw[:], 288) != digests.WorkerRequestSHA256 ||
		digestAt(raw[:], 320) != digests.CandidateResponseSHA256 ||
		digestAt(raw[:], 352) != digests.WorkerResponseSHA256 ||
		provider.CandidateRequestCredential != controller ||
		provider.WorkerRequestCredential != controller ||
		provider.CandidateRequestCredentialsCmsgCount != 1 ||
		provider.WorkerRequestCredentialsCmsgCount != 1 ||
		!providerTimesAreExact(exchange, provider) {
		return TraceAuthorityProviderObservationV1{},
			failure("CSE3001", "trace authority attestation fields mismatch")
	}
	wantFinalize, _, err := BuildTraceFinalizeV1(exchange)
	if err != nil || !bytes.Equal(finalize[:], wantFinalize[:]) {
		return TraceAuthorityProviderObservationV1{},
			failure("CSE3001", "trace authority attestation finalization binding mismatch")
	}
	message := append([]byte(traceAttestationSignatureDomainV1), raw[:448]...)
	if allZero(raw[448:512]) || !ed25519.Verify(publicKey[:], message, raw[448:512]) {
		return TraceAuthorityProviderObservationV1{},
			failure("CSE3001", "trace authority attestation signature is invalid")
	}
	return provider, nil
}

func traceExchangeDigestV1(
	exchange TraceExchangeV1,
	digests TraceAuthorityTranscriptDigestsV1,
	controller PeerIdentity,
) [32]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(traceExchangeDomainV1))
	_, _ = hasher.Write(exchange.ContractSHA256[:])
	_, _ = hasher.Write(exchange.AuthorityIdentitySHA256[:])
	writeTraceCredential(hasher, exchange.Peer)
	var cookie [8]byte
	binary.LittleEndian.PutUint64(cookie[:], exchange.SocketCookie)
	_, _ = hasher.Write(cookie[:])
	writeTraceCredential(hasher, controller)
	writeTraceCredential(hasher, exchange.Peer)
	writeTraceCredential(hasher, controller)
	writeTraceCredential(hasher, exchange.Peer)
	for _, digest := range [][32]byte{
		digests.CandidateRequestSHA256,
		digests.WorkerRequestSHA256,
		digests.RequestPairSHA256,
		digests.CandidateResponseSHA256,
		digests.WorkerResponseSHA256,
		digests.ResponsePairSHA256,
	} {
		_, _ = hasher.Write(digest[:])
	}
	var times [32]byte
	binary.LittleEndian.PutUint64(times[0:8], exchange.Candidate.RequestSentNS)
	binary.LittleEndian.PutUint64(times[8:16], exchange.Candidate.ResponseReceivedNS)
	binary.LittleEndian.PutUint64(times[16:24], exchange.Worker.RequestSentNS)
	binary.LittleEndian.PutUint64(times[24:32], exchange.Worker.ResponseReceivedNS)
	_, _ = hasher.Write(times[:])
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}

func providerTimesAreExact(
	exchange TraceExchangeV1,
	provider TraceAuthorityProviderObservationV1,
) bool {
	return exchange.Candidate.RequestSentNS <= provider.CandidateRequestReceivedNS &&
		provider.CandidateRequestReceivedNS < provider.CandidateResponseSentNS &&
		provider.CandidateResponseSentNS <= exchange.Candidate.ResponseReceivedNS &&
		exchange.Candidate.ResponseReceivedNS < exchange.Worker.RequestSentNS &&
		exchange.Worker.RequestSentNS <= provider.WorkerRequestReceivedNS &&
		provider.WorkerRequestReceivedNS < provider.WorkerResponseSentNS &&
		provider.WorkerResponseSentNS <= exchange.Worker.ResponseReceivedNS
}

func firstTraceCredential(observation PacketObservation) PeerIdentity {
	if len(observation.Credentials) != 1 {
		return PeerIdentity{}
	}
	return observation.Credentials[0]
}

func putTraceCredential(raw []byte, credential PeerIdentity, fourth uint32) {
	binary.LittleEndian.PutUint32(raw[0:4], credential.PID)
	binary.LittleEndian.PutUint32(raw[4:8], credential.UID)
	binary.LittleEndian.PutUint32(raw[8:12], credential.GID)
	binary.LittleEndian.PutUint32(raw[12:16], fourth)
}

type traceHashWriter interface {
	Write([]byte) (int, error)
}

func writeTraceCredential(writer traceHashWriter, credential PeerIdentity) {
	var raw [16]byte
	putTraceCredential(raw[:], credential, 0)
	_, _ = writer.Write(raw[:])
}

func traceDomainDigest(domain string, chunks ...[]byte) [32]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(domain))
	for _, chunk := range chunks {
		_, _ = hasher.Write(chunk)
	}
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}

func tracePlainDigest(chunks ...[]byte) [32]byte {
	hasher := sha256.New()
	for _, chunk := range chunks {
		_, _ = hasher.Write(chunk)
	}
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}
