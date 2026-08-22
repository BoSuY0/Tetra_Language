package controlseal

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"reflect"
	"testing"
)

func TestCSE3005CaptureWorkerActivationInputV15KeepsDirectTransferWorkerOwned(
	t *testing.T,
) {
	typeOfInput := reflect.TypeOf(CaptureWorkerActivationInputV15{})
	for _, forbidden := range []string{
		"ProcTransfer",
		"CandidateProcSourceClose",
		"ProcAdoptionAck",
		"ProcTransferChannelCloseProofSHA256",
	} {
		if _, found := typeOfInput.FieldByName(forbidden); found {
			t.Errorf("controller input exposes worker-owned %s", forbidden)
		}
	}
	if _, found := typeOfInput.FieldByName("WorkerFilterSHA256"); !found {
		t.Error("controller input lacks fixed C6 worker-filter authority")
	}
}

func TestCSE3004WorkerProcReadyV2IsExactAndRejectsV1(t *testing.T) {
	ready := WorkerProcReadyV2{
		AttemptBindingSHA256:    testDigest("v2-attempt"),
		ExecutionGenerationID:   testDigest("v2-generation"),
		WorkerIdentitySHA256:    testDigest("v2-worker"),
		ProcExchangeRootSHA256:  testDigest("v2-root"),
		AdoptionAckV2SHA256:     testDigest("v2-ack"),
		ProcTransferSHA256:      testDigest("v2-transfer"),
		ChannelCloseProofSHA256: testDigest("v2-close"),
	}
	wire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != 256 || !bytes.Equal(wire[:8], []byte("T4CSWPR2")) ||
		binary.LittleEndian.Uint32(wire[8:12]) != 2 ||
		binary.LittleEndian.Uint32(wire[12:16]) != 256 ||
		binary.LittleEndian.Uint32(wire[16:20]) != 0x0f ||
		binary.LittleEndian.Uint32(wire[20:24]) != 1 ||
		controlSealDigestAtV3(wire, 184) != ready.ProcTransferSHA256 ||
		binary.LittleEndian.Uint64(wire[248:256]) != 0x7f {
		t.Fatalf("WorkerProcReadyV2 wire differs: %x", wire)
	}
	parsed, err := ParseWorkerProcReadyV2(wire)
	if err != nil || parsed != ready {
		t.Fatalf("WorkerProcReadyV2 round trip = %#v, %v", parsed, err)
	}
	preimage := append([]byte("tetra.control-seal.worker-proc-ready.v2\x00"), wire...)
	wantDigest := sha256.Sum256(preimage)
	if got, err := ready.DigestV2(); err != nil || got != wantDigest {
		t.Fatalf("WorkerProcReadyV2 digest = %x, %v; want %x", got, err, wantDigest)
	}
	legacy := WorkerProcReadyV1{
		AttemptBindingSHA256:    ready.AttemptBindingSHA256,
		ExecutionGenerationID:   ready.ExecutionGenerationID,
		WorkerIdentitySHA256:    ready.WorkerIdentitySHA256,
		ProcExchangeRootSHA256:  ready.ProcExchangeRootSHA256,
		AdoptionAckV2SHA256:     ready.AdoptionAckV2SHA256,
		WorkerFilterSHA256:      testDigest("v1-filter"),
		ChannelCloseProofSHA256: ready.ChannelCloseProofSHA256,
	}
	legacyWire, err := legacy.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseWorkerProcReadyV2(legacyWire); FailureCode(err) != "CSE3004" {
		t.Fatalf("V1 rejection = %v, want CSE3004", err)
	}
}

func TestCSE3004WorkerProcReadyV2BindsDirectTransferAndActivation(t *testing.T) {
	authority := workerProcReadyAuthorityFixtureV2(t)
	ready, err := BuildWorkerProcReadyV2(authority)
	if err != nil {
		t.Fatal(err)
	}
	readySHA256, err := ready.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	adoptionSHA256, err := authority.ProcAdoptionAck.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	activation := CaptureWorkerStartV3{
		AttemptBindingSHA256:       ready.AttemptBindingSHA256,
		ExecutionGenerationID:      ready.ExecutionGenerationID,
		CandidateIdentitySHA256:    testDigest("v2-candidate"),
		WorkerProcReadySHA256:      readySHA256,
		ControllerIdentitySHA256:   testDigest("v2-controller"),
		TraceReceiptPairSHA256:     testDigest("v2-trace-pair"),
		BootstrapEnvelopeSHA256:    testDigest("v2-envelope"),
		BootstrapCommitSHA256:      testDigest("v2-commit"),
		ProcBindingSHA256:          authority.ProcTransfer.ProcBindingSHA256,
		ProcTransferSHA256:         authority.ProcTransfer.TransferSHA256,
		ProcAdoptionAckSHA256:      adoptionSHA256,
		StopObservationSHA256:      testDigest("v2-stop"),
		CaptureContractSHA256:      testDigest("v2-contract"),
		CaptureDeadlineMonotonicNS: 30_000_000_000,
	}
	activation.SnapshotContainerAuthorityBindingSHA256, err =
		SnapshotContainerAuthorityBindingV1(activation)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateWorkerCaptureActivationV2(activation, authority, ready); err != nil {
		t.Fatal(err)
	}

	mutatedAuthority := authority
	mutatedAuthority.ProcTransfer.TransferSHA256 = testDigest("substituted-transfer")
	if _, err := BuildWorkerProcReadyV2(mutatedAuthority); FailureCode(err) != "CSE3004" {
		t.Fatalf("direct transfer mutation = %v, want CSE3004", err)
	}
	mutatedAuthority = authority
	mutatedAuthority.WorkerFilterSHA256 = testDigest("substituted-filter")
	if _, err := BuildWorkerProcReadyV2(mutatedAuthority); FailureCode(err) != "CSE3004" {
		t.Fatalf("fixed filter mutation = %v, want CSE3004", err)
	}
	mutatedActivation := activation
	mutatedActivation.ProcTransferSHA256 = testDigest("substituted-activation-transfer")
	mutatedActivation.SnapshotContainerAuthorityBindingSHA256, err =
		SnapshotContainerAuthorityBindingV1(mutatedActivation)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateWorkerCaptureActivationV2(
		mutatedActivation,
		authority,
		ready,
	); FailureCode(err) != "CSE3005" {
		t.Fatalf("activation transfer mutation = %v, want CSE3005", err)
	}
	mutatedReady := ready
	mutatedReady.ProcTransferSHA256 = testDigest("substituted-ready-transfer")
	if err := ValidateWorkerCaptureActivationV2(
		activation,
		authority,
		mutatedReady,
	); FailureCode(err) != "CSE3005" {
		t.Fatalf("sent readiness mutation = %v, want CSE3005", err)
	}
}

func workerProcReadyAuthorityFixtureV2(t *testing.T) WorkerProcReadyAuthorityV2 {
	t.Helper()
	transfer := CaptureFdTransferV1{
		AttemptBindingSHA256:             testDigest("v2-attempt"),
		ExecutionGenerationID:            testDigest("v2-generation"),
		ProcBindingSHA256:                testDigest("v2-proc-binding"),
		CandidateImageSHA256:             testDigest("v2-candidate-image"),
		WorkerImageSHA256:                testDigest("v2-worker-image"),
		CandidateTGID:                    4001,
		WorkerTGID:                       4002,
		CandidateStarttime:               4003,
		ChannelPairSHA256:                testDigest("v2-channel-pair"),
		CandidateControlCloseProofSHA256: testDigest("v2-control-close"),
	}
	for index := range transfer.OrderedFDIdentitySHA256 {
		transfer.OrderedFDIdentitySHA256[index] =
			testDigest(string(rune('a' + index)))
	}
	transfer.TransferSHA256 = transfer.ComputedTransferSHA256V1()
	sourceClose := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           transfer.AttemptBindingSHA256,
		ExecutionGenerationID:          transfer.ExecutionGenerationID,
		CandidateIdentitySHA256:        testDigest("v2-candidate"),
		TransferSHA256:                 transfer.TransferSHA256,
		DelegatedTableSHA256:           testDigest("v2-delegated-table"),
		OrderedSourceIdentitySetSHA256: testDigest("v2-source-set"),
		CloseCallsiteSHA256:            testDigest("v2-source-close-callsite"),
	}
	sourceCloseSHA256, err := sourceClose.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	procRoot, err := ControlSealProcExchangeRootV1(
		transfer.TransferSHA256,
		sourceCloseSHA256,
		sourceClose.DelegatedTableSHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	workerFilter := testDigest("v2-worker-filter")
	return WorkerProcReadyAuthorityV2{
		WorkerIdentitySHA256:     testDigest("v2-worker"),
		WorkerFilterSHA256:       workerFilter,
		ProcTransfer:             transfer,
		CandidateProcSourceClose: sourceClose,
		ProcAdoptionAck: CaptureFdAdoptionAckV2{
			AttemptBindingSHA256:   transfer.AttemptBindingSHA256,
			ProcExchangeRootSHA256: procRoot,
			WorkerFilterSHA256:     workerFilter,
		},
		ChannelCloseProofSHA256: testDigest("v2-channel-close"),
	}
}
