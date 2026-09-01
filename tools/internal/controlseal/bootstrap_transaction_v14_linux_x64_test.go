//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
)

func TestCSE3002BootstrapTransactionV14ReplaysResourceAuthorityBeforePrepare(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("bootstrap-transaction-controller-v14")
	contract, err := ParseCaptureContractV14(captureContractV14RuntimeFixture(
		t,
		inputs,
		currentExecutable,
	))
	if err != nil {
		t.Fatal(err)
	}
	closure := RuntimeInputClosureV14{
		Contract: contract,
		Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
	}
	envelope, receipt := bootstrapResourceLaunchFixtureV14(t, contract)
	deadline := bootstrapTransactionDeadlineV10(t)
	envelope.TerminalDeadlineMonotonicNS = deadline
	receipt.BootstrapEnvelopeSHA256, err = envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          envelope.AttemptBindingSHA256,
		ExecutionGenerationID:         envelope.ExecutionGenerationID,
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               int32(syscall.EBADF),
		PrePrepareFcntlCallsiteSHA256: testDigest("bootstrap-transaction-v14-fcntl"),
	}
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	candidateController, candidateChild, candidateCommand, candidateFD3, candidateSubset :=
		startBootstrapEndpointTestV14(
			t,
			contract,
			envelope,
			reservation,
			ControlSealRecipientCandidateV1,
		)
	defer syscall.Close(candidateController)
	defer candidateChild.Close()
	workerController, workerChild, workerCommand, workerFD3, workerSubset :=
		startBootstrapEndpointTestV14(
			t,
			contract,
			envelope,
			reservation,
			ControlSealRecipientWorkerV1,
		)
	defer syscall.Close(workerController)
	defer workerChild.Close()

	rights := make([]*os.File, ControlSealDescriptorRowCountV1)
	for index := range rights {
		rights[index], err = os.Open("/dev/null")
		if err != nil {
			t.Fatal(err)
		}
		defer rights[index].Close()
	}
	input := BootstrapCapabilityTransactionInputV14{
		Closure:            closure,
		Envelope:           envelope,
		ResourceReceipt:    receipt,
		CandidateControlFD: candidateController,
		WorkerControlFD:    workerController,
		CandidatePeer: PeerIdentity{
			PID: uint32(candidateCommand.Process.Pid),
			UID: uint32(os.Getuid()),
			GID: uint32(os.Getgid()),
		},
		WorkerPeer: PeerIdentity{
			PID: uint32(workerCommand.Process.Pid),
			UID: uint32(os.Getuid()),
			GID: uint32(os.Getgid()),
		},
		CandidateRights: []int{
			int(rights[0].Fd()), int(rights[1].Fd()), int(rights[2].Fd()),
		},
		WorkerRights: []int{
			int(rights[3].Fd()), int(rights[4].Fd()), int(rights[5].Fd()),
			int(rights[6].Fd()), int(rights[7].Fd()), int(rights[8].Fd()),
		},
		CandidatePrivateSinkReservation: reservation,
		CandidateFD3BindingSHA256:       candidateFD3,
		WorkerFD3BindingSHA256:          workerFD3,
		DeadlineMonotonicNS:             deadline,
	}
	badBinding := input
	badBinding.CandidateFD3BindingSHA256 = testDigest(
		"substituted-candidate-fd3-binding",
	)
	if _, _, err := validateBootstrapTransactionInputV14(badBinding); FailureCode(err) != "CSE3002" {
		t.Fatalf("self-reported fd3 binding failure = %v, want CSE3002", err)
	}
	result, err := RunBootstrapCapabilityTransactionV14(input)
	if err != nil {
		t.Fatal(err)
	}
	wantResourceSHA256, err := receipt.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	if result.ResourceReceiptSHA256 != wantResourceSHA256 ||
		result.EnvelopeSHA256 != envelopeSHA256 ||
		result.CandidateSubsetSHA256 != candidateSubset ||
		result.WorkerSubsetSHA256 != workerSubset {
		t.Fatalf("C14 bootstrap transaction result drifted: %+v", result)
	}
	if err := candidateCommand.Wait(); err != nil {
		t.Fatalf("candidate endpoint: %v", err)
	}
	if err := workerCommand.Wait(); err != nil {
		t.Fatalf("worker endpoint: %v", err)
	}

	bad := input
	bad.ResourceReceipt.ObjectExtensions[4].PrimarySHA256 = sha256.Sum256(
		[]byte("substituted-candidate-elf"),
	)
	if _, err := RunBootstrapCapabilityTransactionV14(bad); FailureCode(err) != "CSE3002" {
		t.Fatalf("resource substitution failure = %v, want CSE3002", err)
	}
}

func bootstrapResourceLaunchFixtureV14(
	t *testing.T,
	contract CaptureContractV14,
) (ControlSealBootstrapCapabilityEnvelopeV1, ControlSealBootstrapResourceReceiptV1) {
	t.Helper()
	return bootstrapResourceLaunchFixtureV11(
		t,
		CaptureContractV11{
			captureContractFieldsV6: contract.captureContractFieldsV6,
		},
	)
}

func startBootstrapEndpointTestV14(
	t *testing.T,
	contract CaptureContractV14,
	envelope ControlSealBootstrapCapabilityEnvelopeV1,
	reservation CandidatePrivateSinkReservationV2,
	recipient uint32,
) (int, *os.File, *exec.Cmd, [32]byte, [32]byte) {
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
	role := TraceRoleCandidate
	childIdentity := envelope.CandidateIdentitySHA256
	var extension [64]byte
	if recipient == ControlSealRecipientCandidateV1 {
		reservationSHA256, err := reservation.DigestV2()
		if err != nil {
			t.Fatal(err)
		}
		copy(extension[:32], reservationSHA256[:])
	} else if recipient == ControlSealRecipientWorkerV1 {
		role = TraceRoleWorker
		childIdentity = envelope.WorkerIdentitySHA256
	} else {
		t.Fatalf("invalid bootstrap endpoint recipient %d", recipient)
	}
	controllerIdentity, _ := contract.Digest("controller_identity_sha256")
	binding, err := ObserveControlChannelBindingV1(
		pair[0],
		envelope.AttemptBindingSHA256,
		envelope.ExecutionGenerationID,
		role,
		childIdentity,
		controllerIdentity,
	)
	if err != nil {
		t.Fatal(err)
	}
	bindingSHA256, err := binding.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	copy(extension[32:], bindingSHA256[:])
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	firstRole := recipient
	subset, err := controlSealAdoptedSubsetDigestV1(
		envelopeSHA256,
		firstRole,
		envelope.Rows,
		extension,
	)
	if err != nil {
		t.Fatal(err)
	}
	child := os.NewFile(uintptr(pair[1]), "bootstrap-endpoint-v14")
	command := exec.Command(os.Args[0])
	command.Env = append(
		os.Environ(),
		"TETRA_CONTROL_SEAL_BOOTSTRAP_ENDPOINT_TEST=1",
		"TETRA_CONTROL_SEAL_BOOTSTRAP_ROLE="+strconv.FormatUint(uint64(recipient), 10),
		"TETRA_CONTROL_SEAL_BOOTSTRAP_SUBSET="+hex.EncodeToString(subset[:]),
	)
	command.ExtraFiles = []*os.File{child}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_, _ = command.Process.Wait()
		}
	})
	return pair[0], child, command, bindingSHA256, subset
}
