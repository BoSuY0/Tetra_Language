package actornet

import (
	"context"
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestBrokerLauncherHandshakeAuthenticatesExactTranscript(t *testing.T) {
	ticket, binding := testBrokerLauncherTicketAndBindingV1()
	handshake, err := NewBrokerLauncherHandshakeV1(ticket, binding)
	if err != nil {
		t.Fatalf("new handshake: %v", err)
	}
	hello, err := handshake.StartV1(20, [32]byte{11})
	if err != nil {
		t.Fatalf("start handshake: %v", err)
	}
	if len(hello) != BrokerIPCHeaderBytesV1+96+BrokerIPCAuthTagBytesV1 {
		t.Fatalf("client hello bytes = %d", len(hello))
	}
	challenge := testBrokerServerChallengeV1(t, handshake, ticket)
	finish, err := handshake.AcceptChallengeV1(challenge)
	if err != nil {
		t.Fatalf("accept challenge: %v", err)
	}
	if len(finish) != BrokerIPCHeaderBytesV1+64+BrokerIPCAuthTagBytesV1 {
		t.Fatalf("client finish bytes = %d", len(finish))
	}
	serverFinish := testBrokerServerFinishV1(t, handshake)
	if err := handshake.AcceptServerFinishV1(serverFinish); err != nil {
		t.Fatalf("accept server finish: %v", err)
	}
	if !handshake.AuthenticatedV1() || handshake.sessionSecret != [32]byte{} {
		t.Fatalf("handshake did not authenticate or zeroize ticket secret")
	}
}

func TestBrokerLauncherHandshakeRejectsPeerSubstitution(t *testing.T) {
	ticket, binding := testBrokerLauncherTicketAndBindingV1()
	handshake, err := NewBrokerLauncherHandshakeV1(ticket, binding)
	if err != nil {
		t.Fatalf("new handshake: %v", err)
	}
	if _, err := handshake.StartV1(20, [32]byte{11}); err != nil {
		t.Fatalf("start handshake: %v", err)
	}
	challenge := testBrokerServerChallengeV1(t, handshake, ticket)
	challenge[BrokerIPCHeaderBytesV1+96] ^= 1
	if _, err := handshake.AcceptChallengeV1(challenge); err == nil {
		t.Fatalf("server process-epoch substitution was accepted")
	}
	if handshake.AuthenticatedV1() {
		t.Fatalf("failed handshake became authenticated")
	}
}

func TestBrokerLauncherSeqpacketRequiresKernelCredentials(t *testing.T) {
	fds, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatalf("socketpair: %v", err)
	}
	receiverFile := os.NewFile(uintptr(fds[0]), "broker-control-receiver")
	senderFile := os.NewFile(uintptr(fds[1]), "broker-control-sender")
	defer senderFile.Close()
	receiver, err := NewBrokerSeqpacketV1(receiverFile)
	if err != nil {
		t.Fatalf("new seqpacket: %v", err)
	}
	defer receiver.CloseV1()
	if _, err := syscall.SendmsgN(fds[1], []byte("packet"), nil, nil, 0); err != nil {
		t.Fatalf("send packet: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	packet, observed, err := receiver.ReceivePacketV1(ctx, 32)
	if err != nil {
		t.Fatalf("receive packet: %v", err)
	}
	if string(packet) != "packet" || observed.CredentialsCount != 1 ||
		observed.Credentials.PID != uint32(os.Getpid()) || observed.RightsCount != 0 {
		t.Fatalf("packet observation = %q %+v", packet, observed)
	}
}

func TestBrokerLauncherPassesOnlyVerifiedDescriptorToExecveat(t *testing.T) {
	imageRead, imageWrite, err := os.Pipe()
	if err != nil {
		t.Fatalf("image pipe: %v", err)
	}
	defer imageRead.Close()
	defer imageWrite.Close()
	controlRead, controlWrite, err := os.Pipe()
	if err != nil {
		t.Fatalf("control pipe: %v", err)
	}
	defer controlRead.Close()
	defer controlWrite.Close()
	ticketRead, ticketWrite, err := os.Pipe()
	if err != nil {
		t.Fatalf("ticket pipe: %v", err)
	}
	defer ticketRead.Close()
	defer ticketWrite.Close()
	executor := &recordingBrokerExecveatV1{
		image:   imageRead,
		control: controlRead,
		ticket:  ticketRead,
		process: &countedBrokerProcessV1{},
	}
	image := &BrokerExecutableV1{file: imageRead, sha256: [32]byte{1}, bytes: 1}
	process, err := LaunchBrokerCandidateV1(
		context.Background(),
		executor,
		image,
		controlRead,
		ticketRead,
	)
	if err != nil || process != executor.process || executor.calls != 1 {
		t.Fatalf("execveat launch = %v/%v calls=%d", process, err, executor.calls)
	}
}

func TestBrokerLauncherControlWireIsExact(t *testing.T) {
	request := BrokerControlRequestV1{
		Operation:              BrokerControlBeginDrainV1,
		RequestGeneration:      9,
		ExpectedRootGeneration: 3,
		OperationTimeoutNS:     BrokerDrainTimeoutNSV1,
		OperationBinding:       [32]byte{1},
	}
	raw, err := request.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	if len(raw) != BrokerControlBodyBytesV1 {
		t.Fatalf("request bytes = %d, want %d", len(raw), BrokerControlBodyBytesV1)
	}
	decoded, err := ParseBrokerControlRequestV1(raw)
	if err != nil {
		t.Fatalf("parse request: %v", err)
	}
	if decoded != request {
		t.Fatalf("decoded request = %+v, want %+v", decoded, request)
	}

	response := BrokerControlResponseV1{
		Status:            BrokerControlOKV1,
		RequestGeneration: 9,
		RootGeneration:    3,
		Lifecycle:         BrokerLifecycleReadyV1,
		ReadinessBits:     BrokerReadinessAllV1,
		MembershipVersion: 5,
		RouteVersion:      6,
		RevocationVersion: 7,
		ActiveNodes:       2,
		ActiveSessions:    3,
		ActiveStreams:     4,
		DeliveryRecords:   5,
		NetworkCommitted:  8,
		DedupCommitted:    9,
		EvidenceSequence:  10,
	}
	raw, err = response.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}
	decodedResponse, err := ParseBrokerControlResponseV1(raw)
	if err != nil {
		t.Fatalf("parse response: %v", err)
	}
	if decodedResponse != response || !decodedResponse.Ready() {
		t.Fatalf("decoded response = %+v, want ready %+v", decodedResponse, response)
	}
}

func TestBrokerLauncherAuthorityFDClosesAfterExactTransfer(t *testing.T) {
	closer := &countedBrokerCloserV1{}
	object := testBrokerControlObjectV1(BrokerAuthorityObjectV1, closer)
	transport := &scriptedBrokerControlTransportV1{
		peer: [32]byte{8},
		onReceive: func(index int) {
			if index == 0 && closer.count != 1 {
				t.Fatalf("authority sender close count = %d before response, want 1", closer.count)
			}
		},
		responses: []BrokerControlResponseV1{
			okBrokerResponseV1(1, BrokerLifecycleStartingV1, BrokerReadinessAuthorityV1),
		},
	}
	client, err := NewBrokerControlClientV1(transport, [32]byte{8}, 1)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	response, err := client.InstallAuthorityV1(context.Background(), object, 10)
	if err != nil {
		t.Fatalf("install authority: %v", err)
	}
	if response.Status != BrokerControlOKV1 || closer.count != 1 {
		t.Fatalf("response/close = %+v/%d, want OK/1", response, closer.count)
	}
	if len(transport.requests) != 1 ||
		transport.requests[0].Operation != BrokerControlInstallAuthorityV1 ||
		transport.requests[0].RequestGeneration != 1 {
		t.Fatalf("authority requests = %+v", transport.requests)
	}
}

func TestBrokerDeployCredentialClosePrecedesConfirm(t *testing.T) {
	closer := &countedBrokerCloserV1{}
	object := testBrokerControlObjectV1(BrokerCredentialObjectV1, closer)
	transport := &scriptedBrokerControlTransportV1{
		peer: [32]byte{7},
		onReceive: func(index int) {
			if index == 0 && closer.count != 0 {
				t.Fatalf("credential sender closed before operation 6 OK")
			}
		},
		onSend: func(index int, request BrokerControlRequestV1) {
			if index == 1 && closer.count != 1 {
				t.Fatalf("operation 7 sent before sender close")
			}
		},
		responses: []BrokerControlResponseV1{
			okBrokerResponseV1(2, BrokerLifecycleStartingV1, BrokerReadinessAuthorityV1),
			okBrokerResponseV1(
				3,
				BrokerLifecycleStartingV1,
				BrokerReadinessAuthorityV1|BrokerReadinessTLSCredentialV1,
			),
		},
	}
	client, err := NewBrokerControlClientV1(transport, [32]byte{7}, 1)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	client.requestGeneration = 1
	client.authorityInstalled = true
	response, err := client.AdoptCredentialV1(
		context.Background(),
		object,
		[32]byte{9},
		20,
	)
	if err != nil {
		t.Fatalf("adopt credential: %v", err)
	}
	if response.ReadinessBits&BrokerReadinessTLSCredentialV1 == 0 || closer.count != 1 {
		t.Fatalf("credential result = %+v close=%d", response, closer.count)
	}
	if len(transport.requests) != 2 ||
		transport.requests[0].Operation != BrokerControlInstallCredentialV1 ||
		transport.requests[1].Operation != BrokerControlConfirmCredentialCloseV1 {
		t.Fatalf("credential requests = %+v", transport.requests)
	}
	first := transport.requests[0]
	second := transport.requests[1]
	if first.ObjectBytes != second.ObjectBytes ||
		first.ObjectDigest != second.ObjectDigest ||
		first.OperationBinding != second.OperationBinding {
		t.Fatalf("operation 6/7 bindings differ")
	}
}

func TestBrokerDeployUncertainCredentialTransferReapsCandidate(t *testing.T) {
	closer := &countedBrokerCloserV1{}
	object := testBrokerControlObjectV1(BrokerCredentialObjectV1, closer)
	transport := &scriptedBrokerControlTransportV1{
		peer:         [32]byte{7},
		dispositions: []BrokerControlSendDispositionV1{BrokerControlSendUncertainV1},
	}
	client, err := NewBrokerControlClientV1(transport, [32]byte{7}, 1)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	process := &countedBrokerProcessV1{}
	if err := client.BindCandidateProcessV1(process); err != nil {
		t.Fatalf("bind candidate: %v", err)
	}
	client.requestGeneration = 1
	client.authorityInstalled = true
	_, err = client.AdoptCredentialV1(
		context.Background(),
		object,
		[32]byte{9},
		20,
	)
	if !errors.Is(err, ErrBrokerControlUncertainV1) {
		t.Fatalf("uncertain transfer error = %v", err)
	}
	if closer.count != 1 || process.reaps != 1 || !transport.closed {
		t.Fatalf(
			"uncertain cleanup close/reap/channel = %d/%d/%t",
			closer.count,
			process.reaps,
			transport.closed,
		)
	}
}

func TestBrokerDrainWaitsForZeroResources(t *testing.T) {
	transport := &scriptedBrokerControlTransportV1{
		peer: [32]byte{6},
		responses: []BrokerControlResponseV1{
			okBrokerResponseV1(1, BrokerLifecycleDrainingV1, 0),
			{
				Status:            BrokerControlOKV1,
				RequestGeneration: 2,
				RootGeneration:    1,
				Lifecycle:         BrokerLifecycleDrainingV1,
				ActiveSessions:    1,
				EvidenceSequence:  4,
			},
			{
				Status:            BrokerControlOKV1,
				RequestGeneration: 3,
				RootGeneration:    1,
				Lifecycle:         BrokerLifecycleDrainedV1,
				EvidenceSequence:  5,
			},
			{
				Status:            BrokerControlOKV1,
				RequestGeneration: 4,
				RootGeneration:    1,
				Lifecycle:         BrokerLifecycleShutdownV1,
				EvidenceSequence:  6,
			},
		},
	}
	client, err := NewBrokerControlClientV1(transport, [32]byte{6}, 1)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	client.lastResponse = okBrokerResponseV1(
		0,
		BrokerLifecycleReadyV1,
		BrokerReadinessAllV1,
	)
	client.lastResponse.RequestGeneration = 1
	if _, err := client.BeginDrainV1(context.Background(), [32]byte{5}, 30); err != nil {
		t.Fatalf("begin drain: %v", err)
	}
	first, err := client.DrainStatusV1(context.Background())
	if err != nil {
		t.Fatalf("first drain status: %v", err)
	}
	if first.Drained() {
		t.Fatalf("draining response with a live session reported drained")
	}
	second, err := client.DrainStatusV1(context.Background())
	if err != nil {
		t.Fatalf("second drain status: %v", err)
	}
	if !second.Drained() {
		t.Fatalf("zero-resource DRAINED response was not accepted: %+v", second)
	}
	if _, err := client.ShutdownDrainedV1(context.Background()); err != nil {
		t.Fatalf("shutdown drained broker: %v", err)
	}
}

func TestBrokerDeployPreflightFailurePreservesCurrent(t *testing.T) {
	current := BrokerDeploymentIdentityV1{
		ImageSHA256:       [32]byte{1},
		NodeEpoch:         10,
		MembershipVersion: 20,
		RouteVersion:      30,
	}
	machine, err := NewBrokerDeploymentMachineV1(current)
	if err != nil {
		t.Fatalf("new deployment machine: %v", err)
	}
	candidate := BrokerDeploymentIdentityV1{
		ImageSHA256:       [32]byte{2},
		NodeEpoch:         11,
		MembershipVersion: 21,
		RouteVersion:      31,
	}
	token, err := machine.BeginPreflightV1(candidate)
	if err != nil {
		t.Fatalf("begin preflight: %v", err)
	}
	machine.FailPreflightV1(token)
	if machine.CurrentV1() != current || machine.CurrentDrainStartedV1() {
		t.Fatalf("failed preflight changed or drained current broker")
	}
	if _, err := machine.BeginPreflightV1(BrokerDeploymentIdentityV1{
		ImageSHA256:       [32]byte{3},
		NodeEpoch:         10,
		MembershipVersion: 21,
		RouteVersion:      31,
	}); !errors.Is(err, ErrBrokerDeploymentRollbackV1) {
		t.Fatalf("stale candidate error = %v, want rollback rejection", err)
	}
}

func TestBrokerLauncherIntegrationReadyRequiresFullMask(t *testing.T) {
	if LegacyBrokerRoleV1 != "GO_DIAGNOSTIC_ONLY" {
		t.Fatalf("legacy Go broker role = %q", LegacyBrokerRoleV1)
	}
	response := okBrokerResponseV1(
		1,
		BrokerLifecycleReadyV1,
		BrokerReadinessAllV1&^BrokerReadinessAuditHealthyV1,
	)
	if response.Ready() {
		t.Fatalf("READY without a healthy audit writer was accepted")
	}
	response.ReadinessBits = BrokerReadinessAllV1
	if !response.Ready() {
		t.Fatalf("READY with the exact mask was rejected")
	}
	response.ActiveSessions = 1
	response.Lifecycle = BrokerLifecycleDrainedV1
	if response.Drained() {
		t.Fatalf("DRAINED with a live session was accepted")
	}
}

type countedBrokerCloserV1 struct {
	count int
}

func (c *countedBrokerCloserV1) Close() error {
	c.count++
	return nil
}

type scriptedBrokerControlTransportV1 struct {
	peer         [32]byte
	requests     []BrokerControlRequestV1
	objects      []*BrokerControlObjectV1
	responses    []BrokerControlResponseV1
	dispositions []BrokerControlSendDispositionV1
	sends        int
	receives     int
	closed       bool
	onSend       func(int, BrokerControlRequestV1)
	onReceive    func(int)
}

func (s *scriptedBrokerControlTransportV1) PeerBindingV1() [32]byte {
	return s.peer
}

func (s *scriptedBrokerControlTransportV1) SendV1(
	_ context.Context,
	request BrokerControlRequestV1,
	object *BrokerControlObjectV1,
) (BrokerControlSendDispositionV1, error) {
	if s.closed {
		return BrokerControlSendNotTransferredV1, errors.New("transport closed")
	}
	if s.onSend != nil {
		s.onSend(s.sends, request)
	}
	s.requests = append(s.requests, request)
	s.objects = append(s.objects, object)
	disposition := BrokerControlSendTransferredV1
	if s.sends < len(s.dispositions) {
		disposition = s.dispositions[s.sends]
	}
	s.sends++
	return disposition, nil
}

type countedBrokerProcessV1 struct {
	reaps int
}

type recordingBrokerExecveatV1 struct {
	image   *os.File
	control *os.File
	ticket  *os.File
	process BrokerCandidateProcessV1
	calls   int
}

func (e *recordingBrokerExecveatV1) ExecveatV1(
	_ context.Context,
	image *os.File,
	control *os.File,
	ticket *os.File,
) (BrokerCandidateProcessV1, error) {
	if image != e.image || control != e.control || ticket != e.ticket {
		return nil, errors.New("execveat descriptor substitution")
	}
	e.calls++
	return e.process, nil
}

func (p *countedBrokerProcessV1) KillAndReapV1(context.Context) error {
	p.reaps++
	return nil
}

func (s *scriptedBrokerControlTransportV1) ReceiveV1(
	_ context.Context,
	request BrokerControlRequestV1,
) (BrokerControlResponseV1, error) {
	if s.onReceive != nil {
		s.onReceive(s.receives)
	}
	if s.receives >= len(s.responses) {
		return BrokerControlResponseV1{}, errors.New("script exhausted")
	}
	response := s.responses[s.receives]
	s.receives++
	if response.RequestGeneration != request.RequestGeneration {
		return BrokerControlResponseV1{}, errors.New("script generation mismatch")
	}
	return response, nil
}

func (s *scriptedBrokerControlTransportV1) CloseV1() error {
	s.closed = true
	return nil
}

func testBrokerControlObjectV1(
	kind BrokerControlObjectKindV1,
	closer *countedBrokerCloserV1,
) *BrokerControlObjectV1 {
	return &BrokerControlObjectV1{
		kind:   kind,
		bytes:  64,
		digest: [32]byte{4},
		closer: closer,
	}
}

func okBrokerResponseV1(
	generation uint64,
	lifecycle BrokerLifecycleV1,
	readiness uint32,
) BrokerControlResponseV1 {
	return BrokerControlResponseV1{
		Status:            BrokerControlOKV1,
		RequestGeneration: generation,
		RootGeneration:    1,
		Lifecycle:         lifecycle,
		ReadinessBits:     readiness,
		EvidenceSequence:  generation,
	}
}

func testBrokerLauncherTicketAndBindingV1() (
	BrokerLauncherTicketV1,
	BrokerPeerBindingV1,
) {
	binding := BrokerPeerBindingV1{
		Client: BrokerProcessIdentityV1{
			Credentials:      BrokerCredentialsV1{UID: 1000, GID: 1000, PID: 2000},
			Starttime:        40,
			ProcessEpoch:     [16]byte{1},
			ExecutableSHA256: [32]byte{2},
		},
		Server: BrokerProcessIdentityV1{
			Credentials:      BrokerCredentialsV1{UID: 1000, GID: 1000, PID: 2001},
			Starttime:        41,
			ProcessEpoch:     [16]byte{3},
			ExecutableSHA256: [32]byte{4},
		},
		TicketID:               [16]byte{5},
		ProtocolDigest:         [32]byte{6},
		LauncherRegistryDigest: [32]byte{7},
	}
	ticket := BrokerLauncherTicketV1{
		TicketID:                  binding.TicketID,
		SessionSecret:             [32]byte{8},
		LocalProcessEpoch:         binding.Client.ProcessEpoch,
		ExpectedPeerProcessEpoch:  binding.Server.ProcessEpoch,
		ProtocolDigest:            binding.ProtocolDigest,
		ExpectedPeerBindingDigest: binding.DigestV1(),
		IssuedMonoNS:              10,
		ExpiresMonoNS:             10 + BrokerControlTimeoutNSV1,
	}
	return ticket, binding
}

func testBrokerServerChallengeV1(
	t *testing.T,
	handshake *BrokerLauncherHandshakeV1,
	ticket BrokerLauncherTicketV1,
) []byte {
	t.Helper()
	header := BrokerIPCHeaderV1{
		ChannelKind:     BrokerIPCLauncherChannelV1,
		MessageType:     BrokerIPCServerChallengeV1,
		PayloadBytes:    144,
		ConnectionEpoch: 9,
		Sequence:        1,
	}
	headerRaw, err := header.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal challenge header: %v", err)
	}
	payload := make([]byte, 144)
	copy(payload[0:32], handshake.clientNonce[:])
	copy(payload[32:64], []byte{12})
	for index := 32; index < 64; index++ {
		payload[index] = 12
	}
	copy(payload[64:96], ticket.ProtocolDigest[:])
	copy(payload[96:112], ticket.ExpectedPeerProcessEpoch[:])
	putBrokerUint64V1(payload[112:120], header.ConnectionEpoch)
	copy(payload[120:136], ticket.TicketID[:])
	transcript := handshake.transcriptDigestV1(headerRaw, payload)
	tag := brokerHMACV1(
		ticket.SessionSecret[:],
		[]byte("server-challenge\x00"),
		headerRaw,
		payload,
		transcript[:],
	)
	return joinBrokerPacketV1(headerRaw, payload, tag)
}

func testBrokerServerFinishV1(
	t *testing.T,
	handshake *BrokerLauncherHandshakeV1,
) []byte {
	t.Helper()
	header := BrokerIPCHeaderV1{
		ChannelKind:     BrokerIPCLauncherChannelV1,
		MessageType:     BrokerIPCServerFinishV1,
		PayloadBytes:    64,
		ConnectionEpoch: handshake.connectionEpoch,
		Sequence:        2,
	}
	headerRaw, err := header.MarshalBinary()
	if err != nil {
		t.Fatalf("marshal server finish header: %v", err)
	}
	payload := make([]byte, 64)
	copy(payload[0:32], handshake.transcriptDigest[:])
	copy(payload[32:64], handshake.peerBindingDigest[:])
	tag := brokerHMACV1(
		handshake.serverKey[:],
		[]byte("server-finish\x00"),
		headerRaw,
		payload,
	)
	return joinBrokerPacketV1(headerRaw, payload, tag)
}
