package runtimeabi

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"
)

func controlSealTestDigest(label string) [32]byte {
	return sha256.Sum256([]byte(label))
}

func controlSealTestReady() CaptureReadyV1 {
	return CaptureReadyV1{
		AttemptBindingSHA256:        controlSealTestDigest("attempt"),
		ExecutionGenerationID:       controlSealTestDigest("generation"),
		CandidateIdentitySHA256:     controlSealTestDigest("candidate"),
		ControllerIdentitySHA256:    controlSealTestDigest("controller"),
		CandidateTraceReceiptSHA256: controlSealTestDigest("candidate-trace"),
		CaptureContractSHA256:       controlSealTestDigest("contract"),
		ControlPageSHA256:           controlSealTestDigest("control"),
		EvidencePageSHA256:          controlSealTestDigest("evidence"),
		PlanExtentSHA256:            controlSealTestDigest("plan"),
		TerminalStateSHA256:         controlSealTestDigest("terminal-state"),
		ReceiptSinkPolicySHA256:     controlSealTestDigest("sink-policy"),
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    14,
		TerminalDeadlineMonotonicNS: 50_000_000_000,
		ControlPageBase:             0x0000_0001_0000_0000,
		EvidencePageBase:            0x0000_0001_0000_2000,
		PlanExtentBase:              0x0000_0001_0010_0000,
		CaptureReadyCallsiteSHA256:  controlSealTestDigest("ready-callsite"),
	}
}

func TestControlSealV3CaptureReadyGoldenAndNegativeMutations(t *testing.T) {
	record := controlSealTestReady()
	wire, err := record.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != ControlSealCaptureReadyBytesV1 || string(wire[:8]) != "T4CSRDY1" {
		t.Fatalf("CaptureReadyV1 shape = %d/%q", len(wire), wire[:8])
	}
	parsed, err := ParseCaptureReadyV1(wire)
	if err != nil || parsed != record {
		t.Fatalf("CaptureReadyV1 round trip: %#v, %v", parsed, err)
	}
	digest, err := record.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(append([]byte("tetra.control-seal.capture-ready.v1\x00"), wire...))
	if digest != want {
		t.Fatal("CaptureReadyV1 digest domain drifted")
	}

	for name, offset := range map[string]int{
		"magic": 0, "flags": 16, "extent": 440, "reserved": 511,
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), wire...)
			mutated[offset] ^= 1
			if _, err := ParseCaptureReadyV1(mutated); ControlSealFailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
	overlap := record
	overlap.EvidencePageBase = overlap.ControlPageBase
	if _, err := overlap.MarshalBinary(); ControlSealFailureCode(err) != "CSE3001" {
		t.Fatalf("overlap failure = %v", err)
	}
}

func controlSealTestEnvelope(t *testing.T) ControlSealBootstrapCapabilityEnvelopeV1 {
	t.Helper()
	rows := CanonicalControlSealDescriptorRowsV1()
	for index := range rows {
		rows[index].RawFGetFD = 1
		rows[index].RawFGetFL = uint32(index + 2)
		rows[index].StMode = 0o100600
		rows[index].StUID = 1000
		rows[index].StGID = 1000
		rows[index].StNlink = 1
		rows[index].StDev = uint64(100 + index)
		rows[index].StIno = uint64(200 + index)
		rows[index].ObjectIdentitySHA256 = controlSealTestDigest(
			"object-" + string(rune('a'+index)),
		)
	}
	envelope := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256:        controlSealTestDigest("attempt"),
		ExecutionGenerationID:       controlSealTestDigest("generation"),
		CandidateTraceReceiptSHA256: controlSealTestDigest("candidate-trace"),
		WorkerTraceReceiptSHA256:    controlSealTestDigest("worker-trace"),
		TraceReceiptPairSHA256:      controlSealTestDigest("trace-pair"),
		CandidateIdentitySHA256:     controlSealTestDigest("candidate"),
		WorkerIdentitySHA256:        controlSealTestDigest("worker"),
		ControllerIdentitySHA256:    controlSealTestDigest("controller"),
		CaptureContractSHA256:       controlSealTestDigest("contract"),
		SourceTreeSHA256:            controlSealTestDigest("source"),
		HeadCommitSHA256:            controlSealTestDigest("commit"),
		TerminalDeadlineMonotonicNS: 50_000_000_000,
		ControllerPID:               101,
		ControllerTID:               101,
		CaptureReadySHA256:          controlSealTestDigest("ready"),
		Rows:                        rows,
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	return envelope
}

func TestBootstrapCapabilityEnvelopeV1GoldenAndCollisionDenial(t *testing.T) {
	envelope := controlSealTestEnvelope(t)
	wire, err := envelope.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != ControlSealBootstrapEnvelopeBytesV1 || string(wire[:8]) != "T4CSBSP1" {
		t.Fatalf("bootstrap envelope shape = %d/%q", len(wire), wire[:8])
	}
	parsed, err := ParseControlSealBootstrapCapabilityEnvelopeV1(wire)
	if err != nil || parsed != envelope {
		t.Fatalf("bootstrap round trip failed: %v", err)
	}

	collision := envelope
	collision.Rows[1].TargetFD = collision.Rows[0].TargetFD
	collision.DescriptorTableSHA256 = collision.DescriptorTableDigestV1()
	if _, err := collision.MarshalBinary(); ControlSealFailureCode(err) != "CSE3002" {
		t.Fatalf("collision failure = %v, want CSE3002", err)
	}
	mutated := append([]byte(nil), wire...)
	mutated[1664] = 1
	if _, err := ParseControlSealBootstrapCapabilityEnvelopeV1(mutated); ControlSealFailureCode(
		err,
	) != "CSE3002" {
		t.Fatalf("tail failure = %v, want CSE3002", err)
	}
}

func TestBootstrapCapabilityResourceReceiptV1ClosesFixedIdentityInputs(t *testing.T) {
	envelope := controlSealTestEnvelope(t)
	envelope.Rows[1].StMode = 0o040500
	receipt := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:               envelope.AttemptBindingSHA256,
		ExecutionGenerationID:              envelope.ExecutionGenerationID,
		CaptureReadyAcceptedSHA256:         controlSealTestDigest("ready-accepted"),
		ControllerIdentitySHA256:           envelope.ControllerIdentitySHA256,
		CandidateIdentitySHA256:            envelope.CandidateIdentitySHA256,
		ReadyAcceptedSentMonotonicNS:       1_000,
		ResourceCreationStartedMonotonicNS: 1_001,
		EnvelopeFrozenMonotonicNS:          1_010,
		ControllerPID:                      101,
		ControllerTID:                      envelope.ControllerTID,
		CandidateTGID:                      201,
		CandidateStarttime:                 301,
		ProcFSMagic:                        0x9fa0,
		ProcMountNamespaceDev:              401,
		ProcMountNamespaceIno:              402,
		ProcDirectoryStDev:                 envelope.Rows[1].StDev,
		ProcDirectoryStIno:                 envelope.Rows[1].StIno,
		ProcDirectoryStMode:                envelope.Rows[1].StMode,
		ProcDirectoryStUID:                 envelope.Rows[1].StUID,
		ProcDirectoryStGID:                 envelope.Rows[1].StGID,
		ProcDirectoryStNlink:               envelope.Rows[1].StNlink,
		CandidateSocketCookie:              501,
		WorkerSocketCookie:                 502,
		CandidateSocketStDev:               envelope.Rows[2].StDev,
		CandidateSocketStIno:               envelope.Rows[2].StIno,
		WorkerSocketStDev:                  envelope.Rows[8].StDev,
		WorkerSocketStIno:                  envelope.Rows[8].StIno,
		SocketDomain:                       1,
		SocketType:                         5,
		CandidatePasscred:                  1,
		WorkerPasscred:                     1,
		OrderedRawObjectCreationMonotonicNS: [8]uint64{
			1_002, 1_003, 1_004, 1_004, 1_005, 1_006, 1_007, 1_008,
		},
	}
	procBinding, err := receipt.BoundProcDirectoryDigestV1(envelope.Rows[1])
	if err != nil {
		t.Fatal(err)
	}
	channelPair, err := receipt.ProcTransferChannelPairDigestV1()
	if err != nil {
		t.Fatal(err)
	}
	candidateELF := controlSealTestDigest("candidate-elf-content")
	rtmLinkEvidence := controlSealTestDigest("rtm-link-evidence-content")
	receipt.ProcBindingSHA256 = procBinding
	receipt.ProcTransferChannelPairSHA256 = channelPair
	receipt.ObjectExtensions = CanonicalControlSealBootstrapObjectExtensionsV1(
		procBinding,
		channelPair,
		candidateELF,
		rtmLinkEvidence,
		envelope.CaptureContractSHA256,
	)
	for index := range envelope.Rows {
		identity, identityErr := ControlSealBootstrapObjectIdentityDigestV1(
			envelope.AttemptBindingSHA256,
			envelope.ExecutionGenerationID,
			envelope.Rows[index],
			receipt.ObjectExtensions[index],
		)
		if identityErr != nil {
			t.Fatalf("row %d identity: %v", index, identityErr)
		}
		envelope.Rows[index].ObjectIdentitySHA256 = identity
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	envelopeSHA256, err := envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	receipt.BootstrapEnvelopeSHA256 = envelopeSHA256
	receipt.DescriptorTableSHA256 = envelope.DescriptorTableSHA256

	wire, err := receipt.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != ControlSealBootstrapResourceReceiptBytesV1 ||
		string(wire[:8]) != "T4CSRES1" {
		t.Fatalf("resource receipt shape = %d/%q", len(wire), wire[:8])
	}
	parsed, err := ParseControlSealBootstrapResourceReceiptV1(wire)
	if err != nil || parsed != receipt {
		t.Fatalf("resource receipt round trip: %#v, %v", parsed, err)
	}
	if err := ValidateControlSealBootstrapResourceClosureV1(
		parsed, envelope, candidateELF, rtmLinkEvidence,
	); err != nil {
		t.Fatal(err)
	}
	digest, err := receipt.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	wantDigest := sha256.Sum256(append(
		[]byte("tetra.control-seal.bootstrap-resource-receipt.v1\x00"), wire...,
	))
	if digest != wantDigest {
		t.Fatal("resource receipt digest domain drifted")
	}

	for name, mutate := range map[string]func([]byte){
		"reserved": func(raw []byte) { raw[len(raw)-1] = 1 },
		"class-flags": func(raw []byte) {
			raw[568+8] = 1
		},
		"zero-extension": func(raw []byte) {
			raw[568+16] = 1
		},
		"creation-boundary": func(raw []byte) {
			copy(raw[328:336], raw[320:328])
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), wire...)
			mutate(mutated)
			if _, err := ParseControlSealBootstrapResourceReceiptV1(mutated); ControlSealFailureCode(
				err,
			) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}

	mutatedEnvelope := envelope
	mutatedEnvelope.Rows[1].StIno++
	mutatedEnvelope.Rows[1].ObjectIdentitySHA256, err =
		ControlSealBootstrapObjectIdentityDigestV1(
			mutatedEnvelope.AttemptBindingSHA256,
			mutatedEnvelope.ExecutionGenerationID,
			mutatedEnvelope.Rows[1],
			receipt.ObjectExtensions[1],
		)
	if err != nil {
		t.Fatal(err)
	}
	mutatedEnvelope.DescriptorTableSHA256 = mutatedEnvelope.DescriptorTableDigestV1()
	if err := ValidateControlSealBootstrapResourceClosureV1(
		receipt, mutatedEnvelope, candidateELF, rtmLinkEvidence,
	); ControlSealFailureCode(err) != "CSE3002" {
		t.Fatalf("proc-row substitution failure = %v, want CSE3002", err)
	}
}

func TestProcTransferV1SelfDigestAndSourceCloseOrdering(t *testing.T) {
	transfer := CaptureFdTransferV1{
		AttemptBindingSHA256:             controlSealTestDigest("attempt"),
		ExecutionGenerationID:            controlSealTestDigest("generation"),
		ProcBindingSHA256:                controlSealTestDigest("proc-binding"),
		CandidateImageSHA256:             controlSealTestDigest("candidate-image"),
		WorkerImageSHA256:                controlSealTestDigest("worker-image"),
		CandidateTGID:                    201,
		WorkerTGID:                       202,
		CandidateStarttime:               9,
		ChannelPairSHA256:                controlSealTestDigest("channel"),
		CandidateControlCloseProofSHA256: controlSealTestDigest("fd3-close"),
	}
	for index := range transfer.OrderedFDIdentitySHA256 {
		transfer.OrderedFDIdentitySHA256[index] = controlSealTestDigest(
			"fd-" + string(rune('a'+index)),
		)
	}
	transfer.TransferSHA256 = transfer.ComputedTransferSHA256V1()
	wire, err := transfer.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseCaptureFdTransferV1(wire)
	if err != nil || parsed != transfer {
		t.Fatalf("transfer round trip: %v", err)
	}
	mutated := append([]byte(nil), wire...)
	mutated[200] ^= 1
	if _, err := ParseCaptureFdTransferV1(mutated); ControlSealFailureCode(err) != "CSE3003" {
		t.Fatalf("transfer mutation = %v", err)
	}

	closeRecord := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           transfer.AttemptBindingSHA256,
		ExecutionGenerationID:          transfer.ExecutionGenerationID,
		CandidateIdentitySHA256:        controlSealTestDigest("candidate"),
		TransferSHA256:                 transfer.TransferSHA256,
		DelegatedTableSHA256:           controlSealTestDigest("delegated-table"),
		OrderedSourceIdentitySetSHA256: controlSealTestDigest("source-set"),
		CloseCallsiteSHA256:            controlSealTestDigest("close-callsite"),
	}
	closeWire, err := closeRecord.MarshalBinary()
	if err != nil || len(closeWire) != ControlSealSourceCloseBytesV1 {
		t.Fatalf("source close = %d, %v", len(closeWire), err)
	}
}

func TestControlSealV3WorkerActivationAndMemrtReceipt(t *testing.T) {
	activation := CaptureWorkerStartV3{
		AttemptBindingSHA256:                    controlSealTestDigest("attempt"),
		ExecutionGenerationID:                   controlSealTestDigest("generation"),
		CandidateIdentitySHA256:                 controlSealTestDigest("candidate"),
		WorkerProcReadySHA256:                   controlSealTestDigest("worker-ready"),
		ControllerIdentitySHA256:                controlSealTestDigest("controller"),
		TraceReceiptPairSHA256:                  controlSealTestDigest("trace-pair"),
		BootstrapEnvelopeSHA256:                 controlSealTestDigest("envelope"),
		BootstrapCommitSHA256:                   controlSealTestDigest("commit"),
		ProcBindingSHA256:                       controlSealTestDigest("proc-binding"),
		ProcTransferSHA256:                      controlSealTestDigest("transfer"),
		ProcAdoptionAckSHA256:                   controlSealTestDigest("ack"),
		StopObservationSHA256:                   controlSealTestDigest("stop"),
		CaptureContractSHA256:                   controlSealTestDigest("contract"),
		CaptureDeadlineMonotonicNS:              80_000_000_000,
		SnapshotContainerAuthorityBindingSHA256: controlSealTestDigest("snapshot-authority"),
	}
	wire, err := activation.MarshalBinary()
	if err != nil || len(wire) != ControlSealWorkerStartBytesV3 {
		t.Fatalf("activation = %d, %v", len(wire), err)
	}
	if parsed, err := ParseCaptureWorkerStartV3(wire); err != nil || parsed != activation {
		t.Fatalf("activation round trip: %v", err)
	}

	receipt := MemrtControlSealReceiptV1{
		LifecycleGeneration: 1,
		RootGeneration:      1,
		TerminalControl:     0x0000_0000_0001_000c,
		ControlBase:         0x1000_0000,
		Sequence:            2,
		ControlSHA256:       controlSealTestDigest("control"),
		EvidenceSHA256:      controlSealTestDigest("evidence"),
		PlanExtentSHA256:    controlSealTestDigest("plan"),
	}
	receiptWire, err := receipt.MarshalBinary()
	if err != nil || len(receiptWire) != ControlSealMemrtReceiptBytesV1 {
		t.Fatalf("memrt receipt = %d, %v", len(receiptWire), err)
	}
	if parsed, err := ParseMemrtControlSealReceiptV1(receiptWire); err != nil || parsed != receipt {
		t.Fatalf("memrt receipt round trip: %v", err)
	}
}

func TestControlSealV3RemainingRecordsRoundTripAndRejectMutation(t *testing.T) {
	ready := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             controlSealTestDigest("attempt"),
		CaptureReadySHA256:               controlSealTestDigest("ready"),
		ControllerReauthenticationSHA256: controlSealTestDigest("reauth"),
	}
	readyWire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseCaptureReadyAcceptedV1(readyWire); err != nil || parsed != ready {
		t.Fatalf("ready accepted round trip: %#v, %v", parsed, err)
	}

	acks := []ControlSealBootstrapPrepareAckV1{
		{
			EndpointRole: 1, AttemptBindingSHA256: ready.AttemptBindingSHA256,
			EnvelopeSHA256:      controlSealTestDigest("envelope"),
			AdoptedSubsetSHA256: controlSealTestDigest("candidate-subset"),
		},
		{
			EndpointRole: 2, AttemptBindingSHA256: ready.AttemptBindingSHA256,
			EnvelopeSHA256:      controlSealTestDigest("envelope"),
			AdoptedSubsetSHA256: controlSealTestDigest("worker-subset"),
		},
	}
	for _, ack := range acks {
		wire, err := ack.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		if parsed, err := ParseControlSealBootstrapPrepareAckV1(wire); err != nil || parsed != ack {
			t.Fatalf("prepare ACK round trip: %#v, %v", parsed, err)
		}
	}

	commit := ControlSealBootstrapCommitV1{
		AttemptBindingSHA256: ready.AttemptBindingSHA256,
		EnvelopeSHA256:       controlSealTestDigest("envelope"),
		PrepareAckPairSHA256: controlSealTestDigest("ack-pair"),
	}
	commitWire, err := commit.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseControlSealBootstrapCommitV1(commitWire); err != nil ||
		parsed != commit {
		t.Fatalf("commit round trip: %#v, %v", parsed, err)
	}

	closeProof := CandidateControlCloseProofV1{
		AttemptBindingSHA256:    ready.AttemptBindingSHA256,
		FD3ChannelBindingSHA256: controlSealTestDigest("fd3"),
		BootstrapCommitSHA256:   controlSealTestDigest("commit"),
	}
	closeWire, err := closeProof.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseCandidateControlCloseProofV1(closeWire); err != nil ||
		parsed != closeProof {
		t.Fatalf("control close round trip: %#v, %v", parsed, err)
	}

	sourceClose := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           ready.AttemptBindingSHA256,
		ExecutionGenerationID:          controlSealTestDigest("generation"),
		CandidateIdentitySHA256:        controlSealTestDigest("candidate"),
		TransferSHA256:                 controlSealTestDigest("transfer"),
		DelegatedTableSHA256:           controlSealTestDigest("table"),
		OrderedSourceIdentitySetSHA256: controlSealTestDigest("source-set"),
		CloseCallsiteSHA256:            controlSealTestDigest("callsite"),
	}
	sourceWire, err := sourceClose.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseCandidateProcSourceCloseV1(sourceWire); err != nil ||
		parsed != sourceClose {
		t.Fatalf("source close round trip: %#v, %v", parsed, err)
	}

	adoption := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   ready.AttemptBindingSHA256,
		ProcExchangeRootSHA256: controlSealTestDigest("exchange"),
		WorkerFilterSHA256:     controlSealTestDigest("filter"),
	}
	adoptionWire, err := adoption.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseCaptureFdAdoptionAckV2(adoptionWire); err != nil || parsed != adoption {
		t.Fatalf("adoption ACK round trip: %#v, %v", parsed, err)
	}

	workerReady := WorkerProcReadyV2{
		AttemptBindingSHA256:    ready.AttemptBindingSHA256,
		ExecutionGenerationID:   controlSealTestDigest("generation"),
		WorkerIdentitySHA256:    controlSealTestDigest("worker"),
		ProcExchangeRootSHA256:  adoption.ProcExchangeRootSHA256,
		AdoptionAckV2SHA256:     controlSealTestDigest("ack"),
		ProcTransferSHA256:      sourceClose.TransferSHA256,
		ChannelCloseProofSHA256: controlSealTestDigest("channel-close"),
	}
	workerWire, err := workerReady.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if parsed, err := ParseWorkerProcReadyV2(workerWire); err != nil || parsed != workerReady {
		t.Fatalf("worker ready round trip: %#v, %v", parsed, err)
	}

	for name, test := range map[string]struct {
		wire  []byte
		at    int
		parse func([]byte) error
		code  string
	}{
		"ready": {readyWire, 24, func(raw []byte) error {
			_, err := ParseCaptureReadyAcceptedV1(raw)
			return err
		}, "CSE3001"},
		"commit": {commitWire, 20, func(raw []byte) error {
			_, err := ParseControlSealBootstrapCommitV1(raw)
			return err
		}, "CSE3002"},
		"adoption-tail": {adoptionWire, 127, func(raw []byte) error {
			_, err := ParseCaptureFdAdoptionAckV2(raw)
			return err
		}, "CSE3004"},
		"worker-ready": {workerWire, 248, func(raw []byte) error {
			_, err := ParseWorkerProcReadyV2(raw)
			return err
		}, "CSE3004"},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), test.wire...)
			mutated[test.at] ^= 1
			if err := test.parse(mutated); ControlSealFailureCode(err) != test.code {
				t.Fatalf("mutation failure = %v, want %s", err, test.code)
			}
		})
	}
}

func TestControlSealV3FailureCodeUsesStableTypedErrors(t *testing.T) {
	err := newControlSealError("CSE3010", "golden drift")
	var typed *ControlSealError
	if !errors.As(err, &typed) || typed.Code != "CSE3010" ||
		ControlSealFailureCode(errors.New("plain")) != "" ||
		!bytes.Contains([]byte(err.Error()), []byte("CSE3010")) {
		t.Fatalf("stable failure error = %#v", err)
	}
}

func TestControlSealV3PreTraceLaunchContextV1MatchesLiteralABI(t *testing.T) {
	record := ControlSealPreTraceLaunchContextV1{
		ImageRole:                  ControlSealImageRoleCandidateV1,
		Sequence:                   0,
		AttemptBindingSHA256:       controlSealTestDigest("launch-attempt"),
		ExecutionGenerationID:      controlSealTestDigest("launch-generation"),
		RoleELFSHA256:              controlSealTestDigest("launch-candidate-elf"),
		ControllerIdentitySHA256:   controlSealTestDigest("launch-controller"),
		CaptureContractSHA256:      controlSealTestDigest("launch-contract"),
		ReceiptSinkPolicySHA256:    controlSealTestDigest("launch-sink-policy"),
		CaptureReadyCallsiteSHA256: controlSealTestDigest("launch-callsite"),
	}
	wire, err := record.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != ControlSealPreTraceLaunchContextBytesV1 ||
		string(wire[:8]) != "T4CSLCX1" {
		t.Fatalf("pre-trace launch context shape = %d/%q", len(wire), wire[:8])
	}
	parsed, err := ParseControlSealPreTraceLaunchContextV1(
		wire, ControlSealImageRoleCandidateV1,
	)
	if err != nil || parsed != record {
		t.Fatalf("pre-trace launch context round trip: %#v, %v", parsed, err)
	}
	wire[32] ^= 1
	parsed, err = ParseControlSealPreTraceLaunchContextV1(
		wire, ControlSealImageRoleCandidateV1,
	)
	if err == nil {
		err = ValidateControlSealPreTraceLaunchContextV1(parsed, record)
	}
	if ControlSealFailureCode(err) != "CSE3001" {
		t.Fatalf("attempt mutation failure = %v, want CSE3001", err)
	}
}
