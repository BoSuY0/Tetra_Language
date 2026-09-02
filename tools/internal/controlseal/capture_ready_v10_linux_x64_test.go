//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"io"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
)

func TestCSE3001CaptureReadyV10UsesCredentialledKernelAdmission(t *testing.T) {
	endpoint := startCaptureReadyEndpointTestV10(t, false)
	expectation, ready := captureReadyExpectationFixtureV10(t, endpoint)
	writeCaptureReadyFixtureV10(t, endpoint, ready)

	result, err := receiveAndAcceptCaptureReadyV10(
		expectation,
		captureReadyDependenciesV10{
			processIdentity: captureReadyProcessIdentityFixtureV10(
				t, endpoint, expectation.Bootstrap.CandidateProcessIdentitySHA256,
			),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Ready != ready ||
		result.ReadyObservation.RightsCount != 0 ||
		len(result.ReadyObservation.Credentials) != 1 ||
		result.ReadyObservation.Credentials[0].PID != uint32(endpoint.command.Process.Pid) ||
		result.Accepted.AttemptBindingSHA256 != ready.AttemptBindingSHA256 ||
		result.Accepted.CaptureReadySHA256 != result.ReadySHA256 ||
		result.Accepted.ControllerReauthenticationSHA256 !=
			result.ControllerReauthenticationSHA256 ||
		digestIsZero(result.ControllerReauthenticationSHA256) ||
		result.ReadyReceivedMonotonicNS == 0 ||
		result.ReadyReceivedMonotonicNS >= result.AcceptedSentMonotonicNS {
		t.Fatalf("capture Ready admission drifted: %+v", result)
	}
	if err := endpoint.command.Wait(); err != nil {
		t.Fatalf("candidate Ready endpoint: %v", err)
	}
}

func TestCSE3001CaptureReadyV10RejectsAuthorityAndRightsDrift(t *testing.T) {
	tests := map[string]struct {
		sendRight bool
		mutate    func(*CaptureReadyV1)
	}{
		"callsite": {
			mutate: func(ready *CaptureReadyV1) {
				ready.CaptureReadyCallsiteSHA256 = testDigest("ready-substitute-callsite")
			},
		},
		"control page": {
			mutate: func(ready *CaptureReadyV1) {
				ready.ControlPageSHA256 = testDigest("ready-substitute-control-page")
			},
		},
		"deadline": {
			mutate: func(ready *CaptureReadyV1) {
				ready.TerminalDeadlineMonotonicNS++
			},
		},
		"unexpected right": {sendRight: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			endpoint := startCaptureReadyEndpointTestV10(t, test.sendRight)
			expectation, ready := captureReadyExpectationFixtureV10(t, endpoint)
			if test.mutate != nil {
				test.mutate(&ready)
			}
			writeCaptureReadyFixtureV10(t, endpoint, ready)
			_, err := receiveAndAcceptCaptureReadyV10(
				expectation,
				captureReadyDependenciesV10{
					processIdentity: captureReadyProcessIdentityFixtureV10(
						t, endpoint, expectation.Bootstrap.CandidateProcessIdentitySHA256,
					),
				},
			)
			if FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

type captureReadyEndpointFixtureV10 struct {
	controllerFD int
	readyWrite   *os.File
	pidfd        int
	command      *exec.Cmd
}

func startCaptureReadyEndpointTestV10(
	t *testing.T,
	sendRight bool,
) *captureReadyEndpointFixtureV10 {
	t.Helper()
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	failed := true
	defer func() {
		if failed {
			_ = syscall.Close(pair[0])
			_ = syscall.Close(pair[1])
		}
	}()
	for _, fd := range pair {
		if err := syscall.SetsockoptInt(
			fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1,
		); err != nil {
			t.Fatal(err)
		}
	}
	childSocket := os.NewFile(uintptr(pair[1]), "capture-ready-control")
	readyRead, readyWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	pidfd := -1
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(), "TETRA_CONTROL_SEAL_CAPTURE_READY_TEST=1")
	if sendRight {
		command.Env = append(command.Env, "TETRA_CONTROL_SEAL_CAPTURE_READY_SEND_RIGHT=1")
	}
	command.ExtraFiles = []*os.File{childSocket, readyRead}
	command.SysProcAttr = &syscall.SysProcAttr{
		Pdeathsig: syscall.SIGKILL,
		PidFD:     &pidfd,
	}
	if err := command.Start(); err != nil {
		_ = childSocket.Close()
		_ = readyRead.Close()
		_ = readyWrite.Close()
		t.Fatal(err)
	}
	_ = childSocket.Close()
	_ = readyRead.Close()
	endpoint := &captureReadyEndpointFixtureV10{
		controllerFD: pair[0],
		readyWrite:   readyWrite,
		pidfd:        pidfd,
		command:      command,
	}
	t.Cleanup(func() {
		if endpoint.controllerFD >= 0 {
			_ = syscall.Shutdown(endpoint.controllerFD, syscall.SHUT_RDWR)
			_ = syscall.Close(endpoint.controllerFD)
			endpoint.controllerFD = -1
		}
		if endpoint.readyWrite != nil {
			_ = endpoint.readyWrite.Close()
			endpoint.readyWrite = nil
		}
		if endpoint.command.Process != nil && endpoint.command.ProcessState == nil {
			_ = endpoint.command.Process.Kill()
			_ = endpoint.command.Wait()
		}
		if endpoint.pidfd >= 0 {
			_ = syscall.Close(endpoint.pidfd)
			endpoint.pidfd = -1
		}
	})
	failed = false
	return endpoint
}

func captureReadyExpectationFixtureV10(
	t *testing.T,
	endpoint *captureReadyEndpointFixtureV10,
) (CaptureReadyExpectationV10, CaptureReadyV1) {
	t.Helper()
	contract, _, bootstrap := launchReceiptV6Fixture(t)
	candidateIdentity := testDigest("capture-ready-candidate-pidfd-identity")
	workerIdentity := bootstrap.WorkerProcessIdentitySHA256
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	identity := contract.ExecutionIdentityV1()
	transcript := protectedTraceTranscriptFixtureV10(
		t,
		TraceAuthorityExchangeInputV10{
			Contract:                     contract,
			AttemptBindingSHA256:         identity.AttemptBindingSHA256,
			CandidateTraceHelloSHA256:    sha256.Sum256(bootstrap.CandidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(bootstrap.WorkerHello[:]),
			CandidatePIDFDIdentitySHA256: candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		publicKey,
		privateKey,
	)
	base := transcript.Exchange.Candidate.RequestSentNS
	bootstrap.Candidate = ProtectedEndpointV1{
		Process:   endpoint.command.Process,
		PIDFD:     endpoint.pidfd,
		ControlFD: endpoint.controllerFD,
	}
	workerProcess, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	bootstrap.Worker = ProtectedEndpointV1{
		Process:   workerProcess,
		PIDFD:     -1,
		ControlFD: -1,
	}
	bootstrap.CandidateProcessIdentitySHA256 = candidateIdentity
	bootstrap.Transcript = transcript
	bootstrap.CandidateLaunchContextSentNS = base - 40
	bootstrap.WorkerLaunchContextSentNS = base - 30
	bootstrap.CandidateHelloReceivedNS = base - 20
	bootstrap.WorkerHelloReceivedNS = base - 10
	bootstrap.CandidateHelloObservation.Credentials = []PeerIdentity{{
		PID: uint32(endpoint.command.Process.Pid),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}}
	bootstrap.WorkerHelloObservation.Credentials = []PeerIdentity{{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}}
	statRaw, err := readBoundedProcFileV1(
		"/proc/"+strconv.Itoa(endpoint.command.Process.Pid)+"/stat", 8<<10,
	)
	if err != nil {
		t.Fatal(err)
	}
	starttime, err := parseProtectedTraceStarttimeV1(statRaw)
	if err != nil {
		t.Fatal(err)
	}
	deadline := bootstrapTransactionDeadlineV10(t)
	expectation := CaptureReadyExpectationV10{
		Contract:                    contract,
		Bootstrap:                   bootstrap,
		ControlPageSHA256:           testDigest("capture-ready-control-page"),
		EvidencePageSHA256:          testDigest("capture-ready-evidence-page"),
		PlanExtentSHA256:            testDigest("capture-ready-plan-extent"),
		TerminalStateSHA256:         testDigest("capture-ready-terminal-state"),
		TerminalDeadlineMonotonicNS: deadline,
		ControlPageBase:             0x10_0000,
		EvidencePageBase:            0x20_0000,
		PlanExtentBase:              0x30_0000,
		CandidateStarttime:          starttime,
		CandidateTraceStateSHA256:   testDigest("capture-ready-trace-state"),
	}
	controllerIdentity, _ := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, _ := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	ready := CaptureReadyV1{
		AttemptBindingSHA256:        identity.AttemptBindingSHA256,
		ExecutionGenerationID:       identity.ExecutionGenerationID,
		CandidateIdentitySHA256:     candidateIdentity,
		ControllerIdentitySHA256:    controllerIdentity,
		CandidateTraceReceiptSHA256: sha256.Sum256(transcript.Exchange.Candidate.Response[:]),
		CaptureContractSHA256:       contract.SHA256,
		ControlPageSHA256:           expectation.ControlPageSHA256,
		EvidencePageSHA256:          expectation.EvidencePageSHA256,
		PlanExtentSHA256:            expectation.PlanExtentSHA256,
		TerminalStateSHA256:         expectation.TerminalStateSHA256,
		ReceiptSinkPolicySHA256:     receiptSinkPolicy,
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    2,
		TerminalDeadlineMonotonicNS: deadline,
		ControlPageBase:             expectation.ControlPageBase,
		EvidencePageBase:            expectation.EvidencePageBase,
		PlanExtentBase:              expectation.PlanExtentBase,
		CaptureReadyCallsiteSHA256:  captureReadyCallsite,
	}
	return expectation, ready
}

func captureReadyProcessIdentityFixtureV10(
	t *testing.T,
	endpoint *captureReadyEndpointFixtureV10,
	want [32]byte,
) func(ProtectedEndpointV1, uint32) ([32]byte, error) {
	t.Helper()
	return func(got ProtectedEndpointV1, role uint32) ([32]byte, error) {
		if got.Process == nil || got.Process.Pid != endpoint.command.Process.Pid ||
			got.PIDFD != endpoint.pidfd || got.ControlFD != endpoint.controllerFD ||
			role != TraceRoleCandidate {
			return [32]byte{}, failure("CSE3001", "capture Ready test endpoint drifted")
		}
		if err := validateProtectedTraceEndpointV1(got); err != nil {
			return [32]byte{}, err
		}
		return want, nil
	}
}

func writeCaptureReadyFixtureV10(
	t *testing.T,
	endpoint *captureReadyEndpointFixtureV10,
	ready CaptureReadyV1,
) {
	t.Helper()
	wire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	written, err := endpoint.readyWrite.Write(wire)
	if err != nil || written != len(wire) {
		t.Fatalf("write Ready fixture: %d, %v", written, err)
	}
	if err := endpoint.readyWrite.Close(); err != nil {
		t.Fatal(err)
	}
	endpoint.readyWrite = nil
}

func runCaptureReadyEndpointTestHelperV10() int {
	readyFile := os.NewFile(4, "capture-ready-input")
	if readyFile == nil {
		return 81
	}
	defer readyFile.Close()
	readyRaw := make([]byte, ControlSealCaptureReadyBytesV1)
	if _, err := io.ReadFull(readyFile, readyRaw); err != nil {
		return 82
	}
	ready, err := ParseCaptureReadyV1(readyRaw)
	if err != nil {
		return 83
	}
	var oob []byte
	var right *os.File
	if os.Getenv("TETRA_CONTROL_SEAL_CAPTURE_READY_SEND_RIGHT") != "" {
		right, err = os.Open("/dev/null")
		if err != nil {
			return 84
		}
		defer right.Close()
		oob = syscall.UnixRights(int(right.Fd()))
	}
	written, err := syscall.SendmsgN(3, readyRaw, oob, nil, 0)
	if err != nil || written != len(readyRaw) {
		return 85
	}
	acceptedRaw := make([]byte, ControlSealReadyAcceptedBytesV1)
	acceptedOOB := make([]byte, syscall.CmsgSpace(syscall.SizeofUcred))
	n, oobn, flags, _, err := syscall.Recvmsg(
		3, acceptedRaw, acceptedOOB, syscall.MSG_CMSG_CLOEXEC,
	)
	if err != nil || n != len(acceptedRaw) ||
		flags&^syscall.MSG_CMSG_CLOEXEC != 0 {
		return 86
	}
	rights, credentials, err := parseTraceAuthorityAncillaryV1(acceptedOOB[:oobn])
	for _, fd := range rights {
		_ = syscall.Close(fd)
	}
	if err != nil || len(rights) != 0 || len(credentials) != 1 ||
		credentials[0].PID != uint32(os.Getppid()) {
		return 87
	}
	accepted, err := ParseCaptureReadyAcceptedV1(acceptedRaw)
	if err != nil {
		return 88
	}
	readySHA256, err := ready.DigestV1()
	if err != nil || accepted.AttemptBindingSHA256 != ready.AttemptBindingSHA256 ||
		accepted.CaptureReadySHA256 != readySHA256 ||
		digestIsZero(accepted.ControllerReauthenticationSHA256) {
		return 89
	}
	return 0
}
