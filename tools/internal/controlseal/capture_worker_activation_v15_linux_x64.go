//go:build linux && amd64

package controlseal

import (
	"bytes"
	"crypto/sha256"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	captureWorkerTimerFDCreateSyscallV15  = uintptr(283)
	captureWorkerTimerFDSettimeSyscallV15 = uintptr(286)
	captureWorkerClockMonotonicV15        = uintptr(1)
	captureWorkerTimerAbsoluteV15         = uintptr(1)
)

type captureWorkerActivationCandidateStateV15 struct {
	PIDFDIdentitySHA256 [32]byte
	StarttimeTicks      uint64
	TGID                uint32
	RealUID             uint32
	TaskCount           uint32
}

type captureWorkerActivationDependenciesV15 struct {
	candidateState func(
		ProtectedEndpointV1,
	) (captureWorkerActivationCandidateStateV15, error)
}

// ValidateCaptureWorkerActivationInputV15 replays every static and dynamic
// predecessor link before the controller waits for either terminal event.
func ValidateCaptureWorkerActivationInputV15(
	input CaptureWorkerActivationInputV15,
) error {
	if err := validateCaptureWorkerActivationInputV15(input); err != nil {
		return failure("CSE3005", "capture activation predecessor closure: %v", err)
	}
	return nil
}

func validateCaptureWorkerActivationInputV15(
	input CaptureWorkerActivationInputV15,
) error {
	contract := input.Closure.Contract
	bootstrap := input.Bootstrap
	if !trustedCaptureContractV15(contract) {
		return failure("CSE3005", "C15 capture contract is not trusted")
	}
	if err := ValidateCaptureRuntimeInputDigestsV15(
		contract,
		input.Closure.Inputs,
	); err != nil {
		return err
	}
	if _, _, err := validateLaunchContextResultV15(contract, bootstrap); err != nil {
		return err
	}
	if bootstrap.Candidate.Process == nil || bootstrap.Worker.Process == nil ||
		bootstrap.Candidate.Process.Pid <= 0 || bootstrap.Worker.Process.Pid <= 0 ||
		bootstrap.Candidate.Process.Pid == bootstrap.Worker.Process.Pid {
		return failure("CSE3005", "capture activation endpoints are incomplete")
	}
	if err := validateProtectedTraceEndpointV1(bootstrap.Candidate); err != nil {
		return err
	}
	if err := validateProtectedTraceEndpointV1(bootstrap.Worker); err != nil {
		return err
	}
	if len(bootstrap.CandidateHelloObservation.Credentials) != 1 ||
		len(bootstrap.WorkerHelloObservation.Credentials) != 1 {
		return failure("CSE3005", "launch credential authority is incomplete")
	}
	candidatePeer := bootstrap.CandidateHelloObservation.Credentials[0]
	workerPeer := bootstrap.WorkerHelloObservation.Credentials[0]
	currentUID := uint32(os.Getuid())
	currentGID := uint32(os.Getgid())
	if candidatePeer.PID != uint32(bootstrap.Candidate.Process.Pid) ||
		workerPeer.PID != uint32(bootstrap.Worker.Process.Pid) ||
		candidatePeer.UID != currentUID || candidatePeer.GID != currentGID ||
		workerPeer.UID != currentUID || workerPeer.GID != currentGID {
		return failure("CSE3005", "launch credentials differ from live cohort")
	}

	identity := contract.ExecutionIdentityV1()
	controllerIdentity, controllerOK := contract.Digest(
		"controller_identity_sha256",
	)
	candidateELF, candidateELFOK := contract.Digest("candidate_elf_sha256")
	_, workerELFOK := contract.Digest("worker_elf_sha256")
	rtmLinkEvidence, rtmLinkOK := contract.Digest("rtm_link_evidence_sha256")
	if !controllerOK || !candidateELFOK || !workerELFOK || !rtmLinkOK {
		return failure("CSE3005", "C15 activation digest authority is absent")
	}
	candidateTraceSHA256 := sha256.Sum256(
		bootstrap.Transcript.Exchange.Candidate.Response[:],
	)
	workerTraceSHA256 := sha256.Sum256(
		bootstrap.Transcript.Exchange.Worker.Response[:],
	)
	tracePair := make([]byte, 0, 2*TraceResponseBytesV1)
	tracePair = append(
		tracePair,
		bootstrap.Transcript.Exchange.Candidate.Response[:]...,
	)
	tracePair = append(
		tracePair,
		bootstrap.Transcript.Exchange.Worker.Response[:]...,
	)
	tracePairSHA256 := sha256.Sum256(tracePair)
	envelope := input.Envelope
	if envelope.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		envelope.ExecutionGenerationID != identity.ExecutionGenerationID ||
		envelope.CandidateTraceReceiptSHA256 != candidateTraceSHA256 ||
		envelope.WorkerTraceReceiptSHA256 != workerTraceSHA256 ||
		envelope.TraceReceiptPairSHA256 != tracePairSHA256 ||
		envelope.CandidateIdentitySHA256 !=
			bootstrap.CandidateProcessIdentitySHA256 ||
		envelope.WorkerIdentitySHA256 != bootstrap.WorkerProcessIdentitySHA256 ||
		envelope.ControllerIdentitySHA256 != controllerIdentity ||
		envelope.CaptureContractSHA256 != contract.SHA256 ||
		envelope.SourceTreeSHA256 != identity.SourceTreeSHA256 ||
		envelope.HeadCommitSHA256 != identity.HeadCommitSHA256 ||
		envelope.ControllerPID != uint32(os.Getpid()) ||
		envelope.ControllerTID != uint32(syscall.Gettid()) {
		return failure("CSE3005", "bootstrap envelope differs from C15 authority")
	}
	if _, err := ObserveControlChannelBindingV1(
		bootstrap.Candidate.ControlFD,
		identity.AttemptBindingSHA256,
		identity.ExecutionGenerationID,
		TraceRoleCandidate,
		bootstrap.CandidateProcessIdentitySHA256,
		controllerIdentity,
	); err != nil {
		return err
	}
	if _, err := ObserveControlChannelBindingV1(
		bootstrap.Worker.ControlFD,
		identity.AttemptBindingSHA256,
		identity.ExecutionGenerationID,
		TraceRoleWorker,
		bootstrap.WorkerProcessIdentitySHA256,
		controllerIdentity,
	); err != nil {
		return err
	}
	if err := ValidateControlSealBootstrapResourceClosureV1(
		input.ResourceReceipt,
		envelope,
		candidateELF,
		rtmLinkEvidence,
	); err != nil {
		return err
	}
	if input.ResourceReceipt.CandidateTGID !=
		uint32(bootstrap.Candidate.Process.Pid) ||
		input.ResourceReceipt.CandidateIdentitySHA256 !=
			bootstrap.CandidateProcessIdentitySHA256 ||
		input.ResourceReceipt.ControllerPID != envelope.ControllerPID ||
		input.ResourceReceipt.ControllerTID != envelope.ControllerTID {
		return failure("CSE3005", "bootstrap resource identity differs")
	}
	now, err := monotonicNowV1()
	if err != nil || now >= envelope.TerminalDeadlineMonotonicNS {
		return failure("CSE3005", "terminal predecessor deadline expired")
	}

	envelopeSHA256, err := envelope.DigestV1()
	if err != nil {
		return err
	}
	if _, err := input.Commit.MarshalBinary(); err != nil {
		return err
	}
	if input.Commit.AttemptBindingSHA256 != identity.AttemptBindingSHA256 ||
		input.Commit.EnvelopeSHA256 != envelopeSHA256 {
		return failure("CSE3005", "bootstrap COMMIT link differs")
	}
	if _, err := input.Commit.DigestV1(); err != nil {
		return err
	}

	staticClosure, err := ValidateSeccompStaticInputsV8(input.Closure.Inputs)
	if err != nil {
		return err
	}
	if digestIsZero(input.WorkerFilterSHA256) ||
		input.WorkerFilterSHA256 != staticClosure.FinalProgramSHA256["C6_W2"] {
		return failure("CSE3005", "fixed C6 worker filter differs")
	}
	return nil
}

// RunCaptureWorkerActivationV15 joins authenticated WorkerProcReady and the
// retained initial WSTOPPED event, arms one deadline, and sends one activation.
func RunCaptureWorkerActivationV15(
	input CaptureWorkerActivationInputV15,
) (CaptureWorkerActivationResultV15, error) {
	return runCaptureWorkerActivationV15(
		input,
		captureWorkerActivationDependenciesV15{
			candidateState: protectedCaptureWorkerActivationCandidateStateV15,
		},
	)
}

func runCaptureWorkerActivationV15(
	input CaptureWorkerActivationInputV15,
	dependencies captureWorkerActivationDependenciesV15,
) (CaptureWorkerActivationResultV15, error) {
	result := CaptureWorkerActivationResultV15{TimerFD: -1}
	if dependencies.candidateState == nil {
		return result, failure("CSE3005", "capture activation dependency is absent")
	}
	if err := ValidateCaptureWorkerActivationInputV15(input); err != nil {
		return result, err
	}
	bootstrap := input.Bootstrap
	workerPeer := bootstrap.WorkerHelloObservation.Credentials[0]
	raw, observation, receivedNS, err := receiveTraceAuthorityPacketV1(
		bootstrap.Worker.ControlFD,
		ControlSealWorkerProcReadyBytesV2,
		input.Envelope.TerminalDeadlineMonotonicNS,
	)
	if err != nil {
		return result, failure("CSE3005", "receive WorkerProcReady: %v", err)
	}
	if err := ValidateCredentialledPacket(
		observation,
		workerPeer,
		ControlSealWorkerProcReadyBytesV2,
		0,
	); err != nil {
		return result, failure("CSE3005", "authenticate WorkerProcReady: %v", err)
	}
	workerReady, err := ParseWorkerProcReadyV2(raw)
	if err != nil {
		return result, failure("CSE3005", "parse WorkerProcReady: %v", err)
	}
	if workerReady.AttemptBindingSHA256 != input.Envelope.AttemptBindingSHA256 ||
		workerReady.ExecutionGenerationID != input.Envelope.ExecutionGenerationID ||
		workerReady.WorkerIdentitySHA256 != input.Envelope.WorkerIdentitySHA256 {
		return result, failure("CSE3005", "WorkerProcReady identity differs from authority")
	}
	procAdoptionAck := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   input.Envelope.AttemptBindingSHA256,
		ProcExchangeRootSHA256: workerReady.ProcExchangeRootSHA256,
		WorkerFilterSHA256:     input.WorkerFilterSHA256,
	}
	adoptionAckSHA256, err := procAdoptionAck.DigestV2()
	if err != nil {
		return result, failure("CSE3005", "digest proc adoption ACK: %v", err)
	}
	if workerReady.AdoptionAckV2SHA256 != adoptionAckSHA256 {
		return result, failure("CSE3005", "WorkerProcReady adoption ACK differs from authority")
	}
	workerReadySHA256, err := workerReady.DigestV2()
	if err != nil {
		return result, failure("CSE3005", "digest WorkerProcReady: %v", err)
	}
	if err := validateProtectedTraceEndpointV1(bootstrap.Worker); err != nil {
		return result, failure("CSE3005", "worker identity drifted: %v", err)
	}

	candidatePeer := bootstrap.CandidateHelloObservation.Credentials[0]
	if err := waitForInitialCandidateStopV15(
		bootstrap.Candidate,
		candidatePeer.UID,
		input.Envelope.TerminalDeadlineMonotonicNS,
	); err != nil {
		return result, err
	}
	candidateState, err := dependencies.candidateState(bootstrap.Candidate)
	if err != nil ||
		candidateState.PIDFDIdentitySHA256 !=
			bootstrap.CandidateProcessIdentitySHA256 ||
		candidateState.StarttimeTicks != input.ResourceReceipt.CandidateStarttime ||
		candidateState.TGID != input.ResourceReceipt.CandidateTGID ||
		candidateState.RealUID != candidatePeer.UID ||
		candidateState.TaskCount != 1 {
		return result, failure(
			"CSE3005",
			"candidate stop identity or task count drifted: %v",
			err,
		)
	}
	stopObservedNS, err := monotonicNowV1()
	if err != nil || stopObservedNS >= input.Envelope.TerminalDeadlineMonotonicNS {
		return result, failure("CSE3005", "candidate stop missed terminal deadline")
	}
	stopObservation := InitialWStoppedObservationV1{
		AttemptBindingSHA256:         input.Envelope.AttemptBindingSHA256,
		ExecutionGenerationID:        input.Envelope.ExecutionGenerationID,
		CandidatePIDFDIdentitySHA256: candidateState.PIDFDIdentitySHA256,
		CandidateStarttimeTicks:      candidateState.StarttimeTicks,
		CandidateTGID:                candidateState.TGID,
		CandidateRealUID:             candidateState.RealUID,
		CandidateTaskCount:           candidateState.TaskCount,
		StopObservedMonotonicNS:      stopObservedNS,
	}
	stopObservationSHA256, err := stopObservation.DigestV1()
	if err != nil {
		return result, err
	}
	captureDeadlineNS, err := stopObservation.CaptureDeadlineV1()
	if err != nil {
		return result, err
	}
	timerFD, err := createCaptureWorkerDeadlineTimerFDV15(captureDeadlineNS)
	if err != nil {
		return result, err
	}
	keepTimer := false
	defer func() {
		if !keepTimer {
			_ = syscall.Close(timerFD)
		}
	}()

	commitSHA256, err := input.Commit.DigestV1()
	if err != nil {
		return result, failure("CSE3005", "digest bootstrap COMMIT: %v", err)
	}
	activation := CaptureWorkerStartV3{
		AttemptBindingSHA256:       input.Envelope.AttemptBindingSHA256,
		ExecutionGenerationID:      input.Envelope.ExecutionGenerationID,
		CandidateIdentitySHA256:    input.Envelope.CandidateIdentitySHA256,
		WorkerProcReadySHA256:      workerReadySHA256,
		ControllerIdentitySHA256:   input.Envelope.ControllerIdentitySHA256,
		TraceReceiptPairSHA256:     input.Envelope.TraceReceiptPairSHA256,
		BootstrapEnvelopeSHA256:    input.ResourceReceipt.BootstrapEnvelopeSHA256,
		BootstrapCommitSHA256:      commitSHA256,
		ProcBindingSHA256:          input.ResourceReceipt.ProcBindingSHA256,
		ProcTransferSHA256:         workerReady.ProcTransferSHA256,
		ProcAdoptionAckSHA256:      adoptionAckSHA256,
		StopObservationSHA256:      stopObservationSHA256,
		CaptureContractSHA256:      input.Closure.Contract.SHA256,
		CaptureDeadlineMonotonicNS: captureDeadlineNS,
	}
	activation.SnapshotContainerAuthorityBindingSHA256, err =
		SnapshotContainerAuthorityBindingV1(activation)
	if err != nil {
		return result, err
	}
	activationWire, err := activation.MarshalBinary()
	if err != nil {
		return result, err
	}
	activationSHA256, err := activation.DigestV3()
	if err != nil {
		return result, err
	}
	activationSentNS, err := sendTraceAuthorityPacketV1(
		bootstrap.Worker.ControlFD,
		activationWire,
		nil,
		captureDeadlineNS,
	)
	if err != nil {
		return result, failure("CSE3005", "send CaptureWorkerStartV3: %v", err)
	}

	result.WorkerProcReady = workerReady
	result.WorkerProcReadySHA256 = workerReadySHA256
	copy(result.WorkerProcReadyWire[:], raw)
	result.WorkerProcReadyObservation = observation
	result.WorkerProcReadyReceivedNS = receivedNS
	result.ProcAdoptionAck = procAdoptionAck
	result.ProcAdoptionAckSHA256 = adoptionAckSHA256
	result.StopObservation = stopObservation
	result.StopObservationSHA256 = stopObservationSHA256
	result.Activation = activation
	result.ActivationSHA256 = activationSHA256
	copy(result.ActivationWire[:], activationWire)
	result.ActivationSentMonotonicNS = activationSentNS
	result.TimerFD = timerFD
	keepTimer = true
	return result, nil
}

func waitForInitialCandidateStopV15(
	endpoint ProtectedEndpointV1,
	wantUID uint32,
	deadline uint64,
) error {
	if endpoint.Process == nil || endpoint.Process.Pid <= 0 || deadline == 0 {
		return failure("CSE3005", "candidate stop wait input is incomplete")
	}
	path := "/proc/" + strconv.Itoa(endpoint.Process.Pid) + "/status"
	for {
		now, err := monotonicNowV1()
		if err != nil || now >= deadline {
			return failure("CSE3005", "candidate did not stop before deadline")
		}
		raw, err := readBoundedProcFileV1(
			path,
			protectedTraceMaximumProcBytesV1,
		)
		if err != nil {
			return failure("CSE3005", "read candidate stop state: %v", err)
		}
		stopped, err := captureWorkerActivationStatusStoppedV15(raw)
		if err != nil {
			return err
		}
		if stopped {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := waitInitialWStoppedPIDFDV1(
		endpoint.PIDFD,
		uint32(endpoint.Process.Pid),
		wantUID,
	); err != nil {
		return err
	}
	return nil
}

func captureWorkerActivationStatusStoppedV15(raw []byte) (bool, error) {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' ||
		bytes.Contains(raw, []byte{'\r'}) {
		return false, failure("CSE3005", "candidate status framing is invalid")
	}
	seen := false
	stopped := false
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		name, value, found := strings.Cut(line, ":")
		if !found || name != "State" {
			continue
		}
		fields := strings.Fields(value)
		if seen || len(fields) == 0 {
			return false, failure("CSE3005", "candidate State row is malformed")
		}
		seen = true
		stopped = fields[0] == "T"
	}
	if !seen {
		return false, failure("CSE3005", "candidate State row is absent")
	}
	return stopped, nil
}

func protectedCaptureWorkerActivationCandidateStateV15(
	endpoint ProtectedEndpointV1,
) (captureWorkerActivationCandidateStateV15, error) {
	var result captureWorkerActivationCandidateStateV15
	identity, err := protectedTraceEndpointProcessIdentityV1(
		endpoint,
		TraceRoleCandidate,
	)
	if err != nil {
		return result, err
	}
	prefix := "/proc/" + strconv.Itoa(endpoint.Process.Pid)
	statusRaw, err := readBoundedProcFileV1(
		prefix+"/status",
		protectedTraceMaximumProcBytesV1,
	)
	if err != nil {
		return result, err
	}
	statRaw, err := readBoundedProcFileV1(prefix+"/stat", 8<<10)
	if err != nil {
		return result, err
	}
	starttime, err := parseProtectedTraceStarttimeV1(statRaw)
	if err != nil {
		return result, err
	}
	tgid, realUID, taskCount, err :=
		parseCaptureWorkerActivationCandidateStatusV15(statusRaw)
	if err != nil {
		return result, err
	}
	if err := validateProtectedTraceEndpointV1(endpoint); err != nil {
		return result, err
	}
	return captureWorkerActivationCandidateStateV15{
		PIDFDIdentitySHA256: identity,
		StarttimeTicks:      starttime,
		TGID:                tgid,
		RealUID:             realUID,
		TaskCount:           taskCount,
	}, nil
}

func parseCaptureWorkerActivationCandidateStatusV15(
	raw []byte,
) (uint32, uint32, uint32, error) {
	if len(raw) == 0 || raw[len(raw)-1] != '\n' ||
		bytes.Contains(raw, []byte{'\r'}) {
		return 0, 0, 0, failure("CSE3005", "candidate status framing is invalid")
	}
	values := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		name, value, found := strings.Cut(line, ":")
		if !found || (name != "State" && name != "Tgid" &&
			name != "Uid" && name != "Threads") {
			continue
		}
		if _, duplicate := values[name]; duplicate {
			return 0, 0, 0, failure(
				"CSE3005",
				"candidate status row %s is duplicated",
				name,
			)
		}
		values[name] = strings.Fields(value)
	}
	if len(values) != 4 || len(values["State"]) == 0 ||
		values["State"][0] != "T" || len(values["Tgid"]) != 1 ||
		len(values["Threads"]) != 1 || len(values["Uid"]) != 4 {
		return 0, 0, 0, failure("CSE3005", "candidate stopped status is incomplete")
	}
	parseU32 := func(value string) (uint32, error) {
		parsed, err := strconv.ParseUint(value, 10, 32)
		return uint32(parsed), err
	}
	tgid, err := parseU32(values["Tgid"][0])
	if err != nil || tgid == 0 {
		return 0, 0, 0, failure("CSE3005", "candidate TGID is invalid")
	}
	threads, err := parseU32(values["Threads"][0])
	if err != nil || threads != 1 {
		return 0, 0, 0, failure("CSE3005", "candidate task count is not one")
	}
	realUID, err := parseU32(values["Uid"][0])
	if err != nil {
		return 0, 0, 0, failure("CSE3005", "candidate UID is invalid")
	}
	for _, value := range values["Uid"][1:] {
		parsed, parseErr := parseU32(value)
		if parseErr != nil || parsed != realUID {
			return 0, 0, 0, failure("CSE3005", "candidate credentials drifted")
		}
	}
	return tgid, realUID, threads, nil
}

type captureWorkerItimerspecV15 struct {
	Interval syscall.Timespec
	Value    syscall.Timespec
}

func createCaptureWorkerDeadlineTimerFDV15(deadline uint64) (int, error) {
	if deadline == 0 {
		return -1, failure("CSE3005", "capture timer deadline is zero")
	}
	fdValue, _, errno := syscall.RawSyscall(
		captureWorkerTimerFDCreateSyscallV15,
		captureWorkerClockMonotonicV15,
		uintptr(syscall.O_NONBLOCK|syscall.O_CLOEXEC),
		0,
	)
	if errno != 0 {
		return -1, failure("CSE3005", "create capture timerfd: %v", errno)
	}
	fd := int(fdValue)
	spec := captureWorkerItimerspecV15{
		Value: syscall.Timespec{
			Sec:  int64(deadline / 1_000_000_000),
			Nsec: int64(deadline % 1_000_000_000),
		},
	}
	_, _, errno = syscall.RawSyscall6(
		captureWorkerTimerFDSettimeSyscallV15,
		uintptr(fd),
		captureWorkerTimerAbsoluteV15,
		uintptr(unsafe.Pointer(&spec)),
		0,
		0,
		0,
	)
	if errno != 0 {
		_ = syscall.Close(fd)
		return -1, failure("CSE3005", "arm capture timerfd: %v", errno)
	}
	flags, err := fcntlGetV6(fd, syscall.F_GETFL)
	if err != nil || flags&syscall.O_NONBLOCK == 0 {
		_ = syscall.Close(fd)
		return -1, failure("CSE3005", "capture timerfd status flags drifted")
	}
	fdFlags, err := fcntlGetV6(fd, syscall.F_GETFD)
	if err != nil || fdFlags&syscall.FD_CLOEXEC == 0 {
		_ = syscall.Close(fd)
		return -1, failure("CSE3005", "capture timerfd descriptor flags drifted")
	}
	return fd, nil
}
