//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"testing"
)

const captureWorkerActivationHelperEnvironmentV15 = "TETRA_CAPTURE_WORKER_ACTIVATION_HELPER_V15"

func TestCSE3005CaptureWorkerActivationV15AcceptsBothArrivalOrders(
	t *testing.T,
) {
	for _, readyFirst := range []bool{false, true} {
		name := "stop-first"
		if readyFirst {
			name = "ready-first"
		}
		t.Run(name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			fixture := newCaptureWorkerActivationFixtureV15(t)
			defer fixture.close(t)
			if err := ValidateCaptureWorkerActivationInputV15(
				fixture.input,
			); err != nil {
				t.Fatal(err)
			}

			if readyFirst {
				fixture.sendWorkerReady(t)
				fixture.stopCandidate(t)
			} else {
				fixture.stopCandidate(t)
				fixture.sendWorkerReady(t)
			}

			result, err := runCaptureWorkerActivationV15(
				fixture.input,
				captureWorkerActivationDependenciesV15{
					candidateState: func(
						endpoint ProtectedEndpointV1,
					) (captureWorkerActivationCandidateStateV15, error) {
						if endpoint.Process == nil ||
							endpoint.Process.Pid != fixture.candidate.Process.Pid {
							return captureWorkerActivationCandidateStateV15{},
								failure("CSE3005", "test candidate differs")
						}
						return captureWorkerActivationCandidateStateV15{
							PIDFDIdentitySHA256: fixture.candidateIdentity,
							StarttimeTicks:      fixture.candidateStarttime,
							TGID: uint32(
								fixture.candidate.Process.Pid,
							),
							RealUID:   uint32(os.Getuid()),
							TaskCount: 1,
						}, nil
					},
				},
			)
			if err != nil {
				t.Fatal(err)
			}
			defer syscall.Close(result.TimerFD)
			if result.WorkerProcReady != fixture.workerReady ||
				result.Activation.WorkerProcReadySHA256 !=
					result.WorkerProcReadySHA256 ||
				result.Activation.StopObservationSHA256 !=
					result.StopObservationSHA256 ||
				result.Activation.CaptureDeadlineMonotonicNS !=
					result.StopObservation.StopObservedMonotonicNS+
						30_000_000_000 {
				t.Fatalf("activation result is not causally closed: %+v", result)
			}
			if err := ValidateSnapshotContainerAuthorityBindingV1(
				result.Activation,
			); err != nil {
				t.Fatal(err)
			}
			if err := ValidateWorkerCaptureActivationV2(
				result.Activation,
				fixture.workerAuthority,
				fixture.workerReady,
			); err != nil {
				t.Fatal(err)
			}
			var expiration [8]byte
			if n, err := syscall.Read(result.TimerFD, expiration[:]); n != -1 ||
				err != syscall.EAGAIN {
				t.Fatalf(
					"fresh absolute timer read = n=%d err=%v, want EAGAIN",
					n,
					err,
				)
			}
			if err := fixture.waitWorker(t); err != nil {
				t.Fatal(err)
			}
			fixture.continueCandidate(t)
		})
	}
}

func TestCSE3005CaptureWorkerActivationV15RejectsBrokenPredecessorLinks(
	t *testing.T,
) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	fixture := newCaptureWorkerActivationFixtureV15(t)
	defer fixture.close(t)
	if err := ValidateCaptureWorkerActivationInputV15(fixture.input); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*CaptureWorkerActivationInputV15){
		"envelope worker identity": func(value *CaptureWorkerActivationInputV15) {
			value.Envelope.WorkerIdentitySHA256 =
				testDigest("substituted-worker")
		},
		"commit envelope": func(value *CaptureWorkerActivationInputV15) {
			value.Commit.EnvelopeSHA256 = testDigest("substituted-envelope")
		},
		"worker filter": func(value *CaptureWorkerActivationInputV15) {
			value.WorkerFilterSHA256 = testDigest("substituted-worker-filter")
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := fixture.input
			mutate(&mutated)
			if err := ValidateCaptureWorkerActivationInputV15(mutated); FailureCode(
				err,
			) != "CSE3005" {
				t.Fatalf("failure = %v, want CSE3005", err)
			}
		})
	}
}

func TestCSE3005CaptureWorkerActivationProcessHelperV15(t *testing.T) {
	mode := os.Getenv(captureWorkerActivationHelperEnvironmentV15)
	switch mode {
	case "":
		return
	case "candidate":
		control := os.NewFile(3, "candidate-control")
		defer control.Close()
		var trigger [1]byte
		if _, err := io.ReadFull(control, trigger[:]); err != nil || trigger[0] != 1 {
			t.Fatalf("read candidate trigger: %v", err)
		}
		if err := syscall.Kill(os.Getpid(), syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
		// Keep the child alive even if this thread reaches the read before
		// the kernel stops the process.
		if _, err := io.ReadFull(control, trigger[:]); err != nil || trigger[0] != 2 {
			t.Fatalf("read candidate continuation: %v", err)
		}
	case "worker":
		ready := make([]byte, ControlSealWorkerProcReadyBytesV2)
		if _, err := io.ReadFull(os.NewFile(4, "worker-trigger"), ready); err != nil {
			t.Fatalf("read WorkerProcReady: %v", err)
		}
		if _, err := ParseWorkerProcReadyV2(ready); err != nil {
			t.Fatal(err)
		}
		if written, err := syscall.SendmsgN(3, ready, nil, nil, 0); err != nil ||
			written != len(ready) {
			t.Fatalf("send WorkerProcReady: n=%d err=%v", written, err)
		}
		if _, err := syscall.Write(5, []byte{1}); err != nil {
			t.Fatalf("ack WorkerProcReady send: %v", err)
		}
		deadline, err := monotonicNowV1()
		if err != nil {
			t.Fatal(err)
		}
		raw, observation, _, err := receiveTraceAuthorityPacketV1(
			3,
			ControlSealWorkerStartBytesV3,
			deadline+10_000_000_000,
		)
		if err != nil {
			t.Fatal(err)
		}
		controllerPID, err := strconv.ParseUint(
			os.Getenv("TETRA_CAPTURE_ACTIVATION_CONTROLLER_PID"),
			10,
			32,
		)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateCredentialledPacket(
			observation,
			PeerIdentity{
				PID: uint32(controllerPID),
				UID: uint32(os.Getuid()),
				GID: uint32(os.Getgid()),
			},
			ControlSealWorkerStartBytesV3,
			0,
		); err != nil {
			t.Fatal(err)
		}
		activation, err := ParseCaptureWorkerStartV3(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSnapshotContainerAuthorityBindingV1(activation); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("unknown helper mode %q", mode)
	}
}

type captureWorkerActivationFixtureV15 struct {
	input CaptureWorkerActivationInputV15

	candidate          ProtectedEndpointV1
	worker             ProtectedEndpointV1
	candidateCommand   *exec.Cmd
	workerCommand      *exec.Cmd
	workerTrigger      *os.File
	workerReadyAck     *os.File
	candidateIdentity  [32]byte
	candidateStarttime uint64
	workerAuthority    WorkerProcReadyAuthorityV2
	workerReady        WorkerProcReadyV2
	candidateWaited    bool
	workerWaited       bool
}

func newCaptureWorkerActivationFixtureV15(
	t *testing.T,
) *captureWorkerActivationFixtureV15 {
	t.Helper()
	candidateControllerFD, candidateChildFD :=
		captureWorkerActivationSocketpairV15(t)
	workerControllerFD, workerChildFD := captureWorkerActivationSocketpairV15(t)
	workerTriggerRead, workerTriggerWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	workerAckRead, workerAckWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	candidatePIDFD := -1
	candidateCommand := exec.Command(
		os.Args[0],
		"-test.run=^TestCSE3005CaptureWorkerActivationProcessHelperV15$",
	)
	candidateCommand.Env = append(
		os.Environ(),
		captureWorkerActivationHelperEnvironmentV15+"=candidate",
	)
	candidateCommand.ExtraFiles = []*os.File{
		os.NewFile(uintptr(candidateChildFD), "candidate-control-child"),
	}
	candidateCommand.SysProcAttr = &syscall.SysProcAttr{PidFD: &candidatePIDFD}
	if err := candidateCommand.Start(); err != nil {
		t.Fatal(err)
	}
	_ = candidateCommand.ExtraFiles[0].Close()

	workerPIDFD := -1
	workerCommand := exec.Command(
		os.Args[0],
		"-test.run=^TestCSE3005CaptureWorkerActivationProcessHelperV15$",
	)
	workerCommand.Env = append(
		os.Environ(),
		captureWorkerActivationHelperEnvironmentV15+"=worker",
		"TETRA_CAPTURE_ACTIVATION_CONTROLLER_PID="+
			strconv.Itoa(os.Getpid()),
	)
	workerCommand.ExtraFiles = []*os.File{
		os.NewFile(uintptr(workerChildFD), "worker-control-child"),
		workerTriggerRead,
		workerAckWrite,
	}
	workerCommand.SysProcAttr = &syscall.SysProcAttr{PidFD: &workerPIDFD}
	if err := workerCommand.Start(); err != nil {
		_ = candidateCommand.Process.Kill()
		_, _ = candidateCommand.Process.Wait()
		t.Fatal(err)
	}
	for _, file := range workerCommand.ExtraFiles {
		_ = file.Close()
	}

	fixture := &captureWorkerActivationFixtureV15{
		candidate: ProtectedEndpointV1{
			Process:   candidateCommand.Process,
			PIDFD:     candidatePIDFD,
			ControlFD: candidateControllerFD,
		},
		worker: ProtectedEndpointV1{
			Process:   workerCommand.Process,
			PIDFD:     workerPIDFD,
			ControlFD: workerControllerFD,
		},
		candidateCommand: candidateCommand,
		workerCommand:    workerCommand,
		workerTrigger:    workerTriggerWrite,
		workerReadyAck:   workerAckRead,
	}

	inputs := activeStaticSeccompFixtureV15(t)
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	contract := protectedTraceContractFixtureV15(
		t,
		runtimeInputBytesV6FromV8(inputs),
		inputs.CurrentExecutable,
		publicKey,
		testDigest("activation-attempt"),
	)
	identity := contract.ExecutionIdentityV1()
	candidateContext, workerContext, err := preTraceLaunchContextsV15(contract)
	if err != nil {
		t.Fatal(err)
	}
	candidateContextWire, err := candidateContext.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	workerContextWire, err := workerContext.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	candidateHello, err := ProtectedTraceHelloFromLaunchContextV1(candidateContext)
	if err != nil {
		t.Fatal(err)
	}
	workerHello, err := ProtectedTraceHelloFromLaunchContextV1(workerContext)
	if err != nil {
		t.Fatal(err)
	}
	fixture.candidateIdentity = testDigest("activation-candidate-identity")
	workerIdentity := testDigest("activation-worker-identity")
	fixture.candidateStarttime = captureReadyProcessStarttimeV15(
		t,
		candidateCommand.Process.Pid,
	)
	workerStarttime := captureReadyProcessStarttimeV15(
		t,
		workerCommand.Process.Pid,
	)
	transcript := protectedTraceTranscriptFixtureV15(
		t,
		TraceAuthorityExchangeInputV15{
			Contract:                     contract,
			AttemptBindingSHA256:         identity.AttemptBindingSHA256,
			CandidateTraceHelloSHA256:    sha256.Sum256(candidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(workerHello[:]),
			CandidatePIDFDIdentitySHA256: fixture.candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		publicKey,
		privateKey,
		fixture.candidateStarttime,
		workerStarttime,
	)
	base := transcript.Exchange.Candidate.RequestSentNS
	bootstrap := ProtectedTraceBootstrapResultV15{
		Candidate:                      fixture.candidate,
		Worker:                         fixture.worker,
		CandidateHello:                 candidateHello,
		WorkerHello:                    workerHello,
		CandidateLaunchContextSentNS:   base - 40,
		WorkerLaunchContextSentNS:      base - 30,
		CandidateHelloReceivedNS:       base - 20,
		WorkerHelloReceivedNS:          base - 10,
		CandidateProcessIdentitySHA256: fixture.candidateIdentity,
		WorkerProcessIdentitySHA256:    workerIdentity,
		CandidateHelloObservation: launchHelloObservationV14(
			candidateCommand.Process.Pid,
		),
		WorkerHelloObservation: launchHelloObservationV14(
			workerCommand.Process.Pid,
		),
		Transcript: transcript,
	}
	copy(bootstrap.CandidateLaunchContext[:], candidateContextWire)
	copy(bootstrap.WorkerLaunchContext[:], workerContextWire)

	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	ready := CaptureReadyAdmissionResultV15{
		CaptureReadyAdmissionResultV10: CaptureReadyAdmissionResultV10{
			Ready: CaptureReadyV1{
				TerminalDeadlineMonotonicNS: now + 10_000_000_000,
			},
			ReadySHA256:             testDigest("activation-ready"),
			Accepted:                CaptureReadyAcceptedV1{},
			AcceptedSHA256:          testDigest("activation-ready-accepted"),
			AcceptedSentMonotonicNS: now - 1_000,
		},
	}
	envelope, resourceReceipt := activeBootstrapResourceFixtureV15(
		t,
		contract,
		bootstrap,
		ready,
		fixture.candidateStarttime,
	)
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	commit := ControlSealBootstrapCommitV1{
		AttemptBindingSHA256: identity.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA256,
		PrepareAckPairSHA256: testDigest("activation-prepare-ack-pair"),
	}

	candidateELF, _ := contract.Digest("candidate_elf_sha256")
	workerELF, _ := contract.Digest("worker_elf_sha256")
	transfer := CaptureFdTransferV1{
		AttemptBindingSHA256:             identity.AttemptBindingSHA256,
		ExecutionGenerationID:            identity.ExecutionGenerationID,
		ProcBindingSHA256:                resourceReceipt.ProcBindingSHA256,
		CandidateImageSHA256:             candidateELF,
		WorkerImageSHA256:                workerELF,
		CandidateTGID:                    uint32(candidateCommand.Process.Pid),
		WorkerTGID:                       uint32(workerCommand.Process.Pid),
		CandidateStarttime:               fixture.candidateStarttime,
		ChannelPairSHA256:                resourceReceipt.ProcTransferChannelPairSHA256,
		CandidateControlCloseProofSHA256: testDigest("activation-control-close"),
	}
	for index := range transfer.OrderedFDIdentitySHA256 {
		transfer.OrderedFDIdentitySHA256[index] =
			testDigest("activation-fd-" + strconv.Itoa(index))
	}
	transfer.TransferSHA256 = transfer.ComputedTransferSHA256V1()
	sourceClose := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           identity.AttemptBindingSHA256,
		ExecutionGenerationID:          identity.ExecutionGenerationID,
		CandidateIdentitySHA256:        fixture.candidateIdentity,
		TransferSHA256:                 transfer.TransferSHA256,
		DelegatedTableSHA256:           testDigest("activation-delegated-table"),
		OrderedSourceIdentitySetSHA256: testDigest("activation-source-identities"),
		CloseCallsiteSHA256:            testDigest("activation-close-callsite"),
	}
	sourceCloseSHA256, err := sourceClose.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	procRootSHA256, err := ControlSealProcExchangeRootV1(
		transfer.TransferSHA256,
		sourceCloseSHA256,
		sourceClose.DelegatedTableSHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	staticClosure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	adoption := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   identity.AttemptBindingSHA256,
		ProcExchangeRootSHA256: procRootSHA256,
		WorkerFilterSHA256:     staticClosure.FinalProgramSHA256["C6_W2"],
	}
	fixture.workerAuthority = WorkerProcReadyAuthorityV2{
		WorkerIdentitySHA256:     workerIdentity,
		WorkerFilterSHA256:       adoption.WorkerFilterSHA256,
		ProcTransfer:             transfer,
		CandidateProcSourceClose: sourceClose,
		ProcAdoptionAck:          adoption,
		ChannelCloseProofSHA256:  testDigest("activation-channel-close"),
	}
	fixture.workerReady, err = BuildWorkerProcReadyV2(fixture.workerAuthority)
	if err != nil {
		t.Fatal(err)
	}
	fixture.input = CaptureWorkerActivationInputV15{
		Closure: RuntimeInputClosureV15{
			Contract: contract,
			Inputs:   inputs,
		},
		Bootstrap:          bootstrap,
		Envelope:           envelope,
		ResourceReceipt:    resourceReceipt,
		Commit:             commit,
		WorkerFilterSHA256: adoption.WorkerFilterSHA256,
	}
	return fixture
}

func captureWorkerActivationSocketpairV15(t *testing.T) (int, int) {
	t.Helper()
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, fd := range pair {
		if err := syscall.SetsockoptInt(
			fd,
			syscall.SOL_SOCKET,
			syscall.SO_PASSCRED,
			1,
		); err != nil {
			t.Fatal(err)
		}
	}
	return pair[0], pair[1]
}

func (fixture *captureWorkerActivationFixtureV15) stopCandidate(t *testing.T) {
	t.Helper()
	if _, err := syscall.Write(fixture.candidate.ControlFD, []byte{1}); err != nil {
		t.Fatal(err)
	}
	waitForStoppedProcessStateV1(t, fixture.candidate.Process.Pid)
}

func (fixture *captureWorkerActivationFixtureV15) sendWorkerReady(t *testing.T) {
	t.Helper()
	raw, err := fixture.workerReady.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fixture.workerTrigger.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := fixture.workerTrigger.Close(); err != nil {
		t.Fatal(err)
	}
	fixture.workerTrigger = nil
	var ack [1]byte
	if _, err := io.ReadFull(fixture.workerReadyAck, ack[:]); err != nil || ack[0] != 1 {
		t.Fatalf("wait WorkerProcReady send: %v", err)
	}
}

func (fixture *captureWorkerActivationFixtureV15) waitWorker(t *testing.T) error {
	t.Helper()
	if fixture.workerWaited {
		return nil
	}
	fixture.workerWaited = true
	return fixture.workerCommand.Wait()
}

func (fixture *captureWorkerActivationFixtureV15) continueCandidate(t *testing.T) {
	t.Helper()
	if fixture.candidateWaited {
		return
	}
	if err := fixture.candidate.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if _, err := syscall.Write(fixture.candidate.ControlFD, []byte{2}); err != nil {
		t.Fatal(err)
	}
	fixture.candidateWaited = true
	if err := fixture.candidateCommand.Wait(); err != nil {
		t.Fatal(err)
	}
}

func (fixture *captureWorkerActivationFixtureV15) close(t *testing.T) {
	t.Helper()
	if fixture.workerTrigger != nil {
		_ = fixture.workerTrigger.Close()
	}
	if fixture.workerReadyAck != nil {
		_ = fixture.workerReadyAck.Close()
	}
	if !fixture.candidateWaited {
		_ = fixture.candidate.Process.Signal(syscall.SIGCONT)
		_ = fixture.candidate.Process.Kill()
		_, _ = fixture.candidate.Process.Wait()
		fixture.candidateWaited = true
	}
	if !fixture.workerWaited {
		_ = fixture.worker.Process.Kill()
		_, _ = fixture.worker.Process.Wait()
		fixture.workerWaited = true
	}
	for _, fd := range []int{
		fixture.candidate.ControlFD,
		fixture.candidate.PIDFD,
		fixture.worker.ControlFD,
		fixture.worker.PIDFD,
	} {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	}
}
