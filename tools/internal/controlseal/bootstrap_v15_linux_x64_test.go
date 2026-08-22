//go:build linux && amd64

package controlseal

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func TestCSE3002BootstrapResourceMaterializationV15UsesActiveAuthority(
	t *testing.T,
) {
	child := exec.Command(os.Args[0], "-test.run=^TestBootstrapResourceV14Helper$")
	child.Env = append(os.Environ(), "TETRA_BOOTSTRAP_RESOURCE_HELPER=1")
	childInput, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = childInput.Close()
		_ = child.Wait()
	})

	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v15-resources")
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		inputs,
		currentExecutable,
	))
	if err != nil {
		t.Fatal(err)
	}
	closure := RuntimeInputClosureV15{
		Contract: contract,
		Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
	}
	identity := contract.ExecutionIdentityV1()
	ready := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             identity.AttemptBindingSHA256,
		CaptureReadySHA256:               testDigest("v15-live-ready"),
		ControllerReauthenticationSHA256: testDigest("v15-live-reauthentication"),
	}
	readySentNS, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	result, err := MaterializeBootstrapResourcesV15(
		BootstrapResourceMaterializationInputV15{
			Closure:                      closure,
			ReadyAccepted:                ready,
			ReadyAcceptedSentMonotonicNS: readySentNS,
			CandidateTGID:                uint32(child.Process.Pid),
			CandidateStarttime:           bootstrapResourceProcStarttimeV14(t, child.Process.Pid),
			CandidateIdentitySHA256:      testDigest("v15-live-candidate"),
			WorkerIdentitySHA256:         testDigest("v15-live-worker"),
			CandidateTraceReceiptSHA256:  testDigest("v15-live-candidate-trace"),
			WorkerTraceReceiptSHA256:     testDigest("v15-live-worker-trace"),
			TraceReceiptPairSHA256:       testDigest("v15-live-trace-pair"),
			TerminalDeadlineMonotonicNS:  readySentNS + 60_000_000_000,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	closed := false
	t.Cleanup(func() {
		if !closed {
			_ = result.Close()
		}
	})
	candidateELF, _ := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, _ := contract.Digest("rtm_link_evidence_sha256")
	if err := ValidateControlSealBootstrapResourceClosureV1(
		result.Receipt,
		result.Envelope,
		candidateELF,
		rtmLinkEvidence,
	); err != nil {
		t.Fatal(err)
	}
	if result.Receipt.ReadyAcceptedSentMonotonicNS != readySentNS ||
		result.Receipt.OrderedRawObjectCreationMonotonicNS[0] <= readySentNS ||
		len(result.CandidateRights) != 3 || len(result.WorkerRights) != 6 {
		t.Fatal("C15 resource creation order or right counts drifted")
	}
	owned := result.OwnedFDs()
	if err := result.Close(); err != nil {
		t.Fatal(err)
	}
	closed = true
	for _, fd := range owned {
		var stat syscall.Stat_t
		if err := syscall.Fstat(fd, &stat); err != syscall.EBADF {
			t.Fatalf("C15 resource fd %d survived Close: %v", fd, err)
		}
	}
}

func TestCSE3002BootstrapTransactionV15ReplaysActiveResourceAuthority(
	t *testing.T,
) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("bootstrap-transaction-controller-v15")
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		inputs,
		currentExecutable,
	))
	if err != nil {
		t.Fatal(err)
	}
	closure := RuntimeInputClosureV15{
		Contract: contract,
		Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
	}
	envelope, receipt := bootstrapResourceLaunchFixtureV15(t, contract)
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
		PrePrepareFcntlCallsiteSHA256: testDigest("bootstrap-transaction-v15-fcntl"),
	}
	legacyContract := CaptureContractV14{
		captureContractFieldsV6: contract.captureContractFieldsV6,
	}
	candidateController, candidateChild, candidateCommand, candidateFD3, candidateSubset :=
		startBootstrapEndpointTestV14(
			t,
			legacyContract,
			envelope,
			reservation,
			ControlSealRecipientCandidateV1,
		)
	defer syscall.Close(candidateController)
	defer candidateChild.Close()
	workerController, workerChild, workerCommand, workerFD3, workerSubset :=
		startBootstrapEndpointTestV14(
			t,
			legacyContract,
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
	input := BootstrapCapabilityTransactionInputV15{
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
	result, err := RunBootstrapCapabilityTransactionV15(input)
	if err != nil {
		t.Fatal(err)
	}
	if result.CandidateSubsetSHA256 != candidateSubset ||
		result.WorkerSubsetSHA256 != workerSubset ||
		digestIsZero(result.ResourceReceiptSHA256) {
		t.Fatalf("C17 bootstrap transaction result drifted: %+v", result)
	}
	if result.WorkerCommitSentNS >= result.CandidateCommitSentNS {
		t.Fatalf(
			"C17 COMMIT send order = candidate %d, worker %d",
			result.CandidateCommitSentNS,
			result.WorkerCommitSentNS,
		)
	}
	if err := candidateCommand.Wait(); err != nil {
		t.Fatalf("candidate endpoint: %v", err)
	}
	if err := workerCommand.Wait(); err != nil {
		t.Fatalf("worker endpoint: %v", err)
	}
}
