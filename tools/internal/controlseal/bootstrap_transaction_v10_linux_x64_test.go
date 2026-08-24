//go:build linux && amd64

package controlseal

import (
	"encoding/hex"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
)

func TestCSE3002BootstrapTransactionV10UsesExactCredentialledOrder(t *testing.T) {
	rows := CanonicalControlSealDescriptorRowsV1()
	for index := range rows {
		rows[index].RawFGetFD = syscall.FD_CLOEXEC
		rows[index].ObjectIdentitySHA256 = testDigest(
			"bootstrap-transaction-row-" + strconv.Itoa(index),
		)
	}
	envelope := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256:        testDigest("bootstrap-transaction-attempt"),
		ExecutionGenerationID:       testDigest("bootstrap-transaction-generation"),
		CandidateTraceReceiptSHA256: testDigest("bootstrap-transaction-candidate-trace"),
		WorkerTraceReceiptSHA256:    testDigest("bootstrap-transaction-worker-trace"),
		TraceReceiptPairSHA256:      testDigest("bootstrap-transaction-trace-pair"),
		CandidateIdentitySHA256:     testDigest("bootstrap-transaction-candidate"),
		WorkerIdentitySHA256:        testDigest("bootstrap-transaction-worker"),
		ControllerIdentitySHA256:    testDigest("bootstrap-transaction-controller"),
		CaptureContractSHA256:       testDigest("bootstrap-transaction-contract"),
		SourceTreeSHA256:            testDigest("bootstrap-transaction-tree"),
		HeadCommitSHA256:            testDigest("bootstrap-transaction-head"),
		TerminalDeadlineMonotonicNS: bootstrapTransactionDeadlineV10(t),
		ControllerPID:               uint32(os.Getpid()),
		ControllerTID:               uint32(syscall.Gettid()),
		CaptureReadySHA256:          testDigest("bootstrap-transaction-ready"),
		Rows:                        rows,
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          envelope.AttemptBindingSHA256,
		ExecutionGenerationID:         envelope.ExecutionGenerationID,
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               int32(syscall.EBADF),
		PrePrepareFcntlCallsiteSHA256: testDigest("bootstrap-transaction-fcntl"),
	}
	fd3Candidate := testDigest("bootstrap-transaction-candidate-fd3")
	fd3Worker := testDigest("bootstrap-transaction-worker-fd3")
	probe := BootstrapCapabilityTransactionInputV10{
		Envelope:                        envelope,
		CandidatePrivateSinkReservation: reservation,
		CandidateFD3BindingSHA256:       fd3Candidate,
		WorkerFD3BindingSHA256:          fd3Worker,
		DeadlineMonotonicNS:             envelope.TerminalDeadlineMonotonicNS,
	}
	envelopeSHA256, candidateSubset, workerSubset, _, err :=
		validateBootstrapTransactionInputV10(withBootstrapTestDescriptorsV10(t, probe))
	if err == nil {
		t.Fatal("descriptor-free bootstrap probe unexpectedly passed")
	}
	envelopeSHA256, err = envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	var candidateExtension [64]byte
	copy(candidateExtension[:32], reservationSHA256[:])
	copy(candidateExtension[32:], fd3Candidate[:])
	var workerExtension [64]byte
	copy(workerExtension[32:], fd3Worker[:])
	candidateSubset, err = controlSealAdoptedSubsetDigestV1(
		envelopeSHA256, ControlSealRecipientCandidateV1, rows, candidateExtension,
	)
	if err != nil {
		t.Fatal(err)
	}
	workerSubset, err = controlSealAdoptedSubsetDigestV1(
		envelopeSHA256, ControlSealRecipientWorkerV1, rows, workerExtension,
	)
	if err != nil {
		t.Fatal(err)
	}

	candidateController, candidateChild, candidateCommand := startBootstrapEndpointTestV10(
		t, ControlSealRecipientCandidateV1, candidateSubset,
	)
	defer syscall.Close(candidateController)
	defer candidateChild.Close()
	workerController, workerChild, workerCommand := startBootstrapEndpointTestV10(
		t, ControlSealRecipientWorkerV1, workerSubset,
	)
	defer syscall.Close(workerController)
	defer workerChild.Close()

	rights := make([]*os.File, 9)
	for index := range rights {
		file, openErr := os.Open("/dev/null")
		if openErr != nil {
			t.Fatal(openErr)
		}
		rights[index] = file
		defer file.Close()
	}
	input := BootstrapCapabilityTransactionInputV10{
		Envelope:           envelope,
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
		CandidateFD3BindingSHA256:       fd3Candidate,
		WorkerFD3BindingSHA256:          fd3Worker,
		DeadlineMonotonicNS:             envelope.TerminalDeadlineMonotonicNS,
	}
	result, err := RunBootstrapCapabilityTransactionV10(input)
	if err != nil {
		t.Fatal(err)
	}
	if result.EnvelopeSHA256 != envelopeSHA256 ||
		result.CandidateSubsetSHA256 != candidateSubset ||
		result.WorkerSubsetSHA256 != workerSubset ||
		result.CandidateAck.EndpointRole != ControlSealRecipientCandidateV1 ||
		result.WorkerAck.EndpointRole != ControlSealRecipientWorkerV1 ||
		digestIsZero(result.CommitSHA256) {
		t.Fatalf("bootstrap transaction result drifted: %+v", result)
	}
	if err := candidateCommand.Wait(); err != nil {
		t.Fatalf("candidate endpoint: %v", err)
	}
	if err := workerCommand.Wait(); err != nil {
		t.Fatalf("worker endpoint: %v", err)
	}

	bad := input
	bad.CandidatePrivateSinkReservation.PrePrepareEBADF = 0
	if _, err := RunBootstrapCapabilityTransactionV10(bad); FailureCode(err) != "CSE3002" {
		t.Fatalf("non-EBADF reservation failure = %v, want CSE3002", err)
	}
}

func withBootstrapTestDescriptorsV10(
	t *testing.T,
	input BootstrapCapabilityTransactionInputV10,
) BootstrapCapabilityTransactionInputV10 {
	t.Helper()
	input.CandidateControlFD = -1
	input.WorkerControlFD = -1
	return input
}

func startBootstrapEndpointTestV10(
	t *testing.T,
	role uint32,
	subset [32]byte,
) (int, *os.File, *exec.Cmd) {
	t.Helper()
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, fd := range pair {
		if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1); err != nil {
			t.Fatal(err)
		}
	}
	child := os.NewFile(uintptr(pair[1]), "bootstrap-endpoint")
	command := exec.Command(os.Args[0])
	command.Env = append(os.Environ(),
		"TETRA_CONTROL_SEAL_BOOTSTRAP_ENDPOINT_TEST=1",
		"TETRA_CONTROL_SEAL_BOOTSTRAP_ROLE="+strconv.FormatUint(uint64(role), 10),
		"TETRA_CONTROL_SEAL_BOOTSTRAP_SUBSET="+hex.EncodeToString(subset[:]),
	)
	command.ExtraFiles = []*os.File{child}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	return pair[0], child, command
}

func runBootstrapEndpointTestHelperV10() int {
	roleRaw, err := strconv.ParseUint(os.Getenv("TETRA_CONTROL_SEAL_BOOTSTRAP_ROLE"), 10, 32)
	if err != nil {
		return 91
	}
	subsetRaw, err := hex.DecodeString(os.Getenv("TETRA_CONTROL_SEAL_BOOTSTRAP_SUBSET"))
	if err != nil || len(subsetRaw) != 32 {
		return 92
	}
	var subset [32]byte
	copy(subset[:], subsetRaw)
	wantRights := 3
	if uint32(roleRaw) == ControlSealRecipientWorkerV1 {
		wantRights = 6
	} else if uint32(roleRaw) != ControlSealRecipientCandidateV1 {
		return 93
	}
	payload := make([]byte, ControlSealBootstrapEnvelopeBytesV1)
	oob := make([]byte, syscall.CmsgSpace(wantRights*4)+syscall.CmsgSpace(syscall.SizeofUcred))
	n, oobn, flags, _, err := syscall.Recvmsg(3, payload, oob, syscall.MSG_CMSG_CLOEXEC)
	if err != nil || n != len(payload) || flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		return 94
	}
	rights, credentials, err := parseTraceAuthorityAncillaryV1(oob[:oobn])
	for _, fd := range rights {
		_ = syscall.Close(fd)
	}
	if err != nil || len(rights) != wantRights || len(credentials) != 1 {
		return 95
	}
	envelope, err := ParseControlSealBootstrapCapabilityEnvelopeV1(payload)
	if err != nil {
		return 96
	}
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil {
		return 97
	}
	ack := ControlSealBootstrapPrepareAckV1{
		EndpointRole:         uint32(roleRaw),
		AttemptBindingSHA256: envelope.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA256,
		AdoptedSubsetSHA256:  subset,
	}
	ackWire, err := ack.MarshalBinary()
	if err != nil {
		return 98
	}
	if written, err := syscall.SendmsgN(3, ackWire, nil, nil, 0); err != nil ||
		written != len(ackWire) {
		return 99
	}
	commitRaw := make([]byte, ControlSealCommitBytesV1)
	commitOOB := make([]byte, syscall.CmsgSpace(syscall.SizeofUcred))
	n, oobn, flags, _, err = syscall.Recvmsg(
		3, commitRaw, commitOOB, syscall.MSG_CMSG_CLOEXEC,
	)
	commitRights, commitCredentials, ancillaryErr := parseTraceAuthorityAncillaryV1(
		commitOOB[:oobn],
	)
	for _, fd := range commitRights {
		_ = syscall.Close(fd)
	}
	if err != nil {
		return 100
	}
	if ancillaryErr != nil {
		return 102
	}
	if n != len(commitRaw) {
		return 103
	}
	if flags&^syscall.MSG_CMSG_CLOEXEC != 0 {
		return 104
	}
	if len(commitRights) != 0 || len(commitCredentials) != 1 {
		return 105
	}
	if commitCredentials[0].PID != uint32(os.Getppid()) {
		return 106
	}
	commit, err := ParseControlSealBootstrapCommitV1(commitRaw)
	if err != nil || commit.EnvelopeSHA256 != envelopeSHA256 ||
		commit.AttemptBindingSHA256 != envelope.AttemptBindingSHA256 {
		return 101
	}
	return 0
}

func bootstrapTransactionDeadlineV10(t *testing.T) uint64 {
	t.Helper()
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	return now + 5_000_000_000
}
