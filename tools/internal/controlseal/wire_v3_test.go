package controlseal

import (
	"bytes"
	"crypto/sha256"
	"testing"
)

func TestCSE3001ControlSealWireV3IndependentRoundTrips(t *testing.T) {
	digest := func(label string) [32]byte {
		return sha256.Sum256([]byte("control-seal-wire-v3/" + label))
	}
	ready := CaptureReadyV1{
		AttemptBindingSHA256:        digest("attempt"),
		ExecutionGenerationID:       digest("generation"),
		CandidateIdentitySHA256:     digest("candidate"),
		ControllerIdentitySHA256:    digest("controller"),
		CandidateTraceReceiptSHA256: digest("candidate-trace"),
		CaptureContractSHA256:       digest("contract"),
		ControlPageSHA256:           digest("control-page"),
		EvidencePageSHA256:          digest("evidence-page"),
		PlanExtentSHA256:            digest("plan"),
		TerminalStateSHA256:         digest("terminal-state"),
		ReceiptSinkPolicySHA256:     digest("sink-policy"),
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    2,
		TerminalDeadlineMonotonicNS: 1_000_000,
		ControlPageBase:             0x1000,
		EvidencePageBase:            0x3000,
		PlanExtentBase:              0x100000,
		CaptureReadyCallsiteSHA256:  digest("ready-callsite"),
	}
	readyWire := mustControlSealWireV3(t, ready.MarshalBinary)
	parsedReady, err := ParseCaptureReadyV1(readyWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, readyWire, mustControlSealWireV3(t, parsedReady.MarshalBinary))
	readySHA := mustControlSealDigestV3(t, ready.DigestV1)

	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA,
		ControllerReauthenticationSHA256: digest("ready-reauthentication"),
	}
	acceptedWire := mustControlSealWireV3(t, accepted.MarshalBinary)
	parsedAccepted, err := ParseCaptureReadyAcceptedV1(acceptedWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, acceptedWire, mustControlSealWireV3(t, parsedAccepted.MarshalBinary))

	rows := CanonicalControlSealDescriptorRowsV1()
	for index := range rows {
		rows[index].RawFGetFD = 1
		rows[index].ObjectIdentitySHA256 = digest("descriptor-" + string(rune('0'+index)))
	}
	envelope := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256:        ready.AttemptBindingSHA256,
		ExecutionGenerationID:       ready.ExecutionGenerationID,
		CandidateTraceReceiptSHA256: ready.CandidateTraceReceiptSHA256,
		WorkerTraceReceiptSHA256:    digest("worker-trace"),
		TraceReceiptPairSHA256:      digest("trace-pair"),
		CandidateIdentitySHA256:     ready.CandidateIdentitySHA256,
		WorkerIdentitySHA256:        digest("worker"),
		ControllerIdentitySHA256:    ready.ControllerIdentitySHA256,
		CaptureContractSHA256:       ready.CaptureContractSHA256,
		SourceTreeSHA256:            digest("source-tree"),
		HeadCommitSHA256:            digest("head"),
		TerminalDeadlineMonotonicNS: ready.TerminalDeadlineMonotonicNS,
		ControllerPID:               401,
		ControllerTID:               401,
		CaptureReadySHA256:          readySHA,
		Rows:                        rows,
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	envelopeWire := mustControlSealWireV3(t, envelope.MarshalBinary)
	parsedEnvelope, err := ParseControlSealBootstrapCapabilityEnvelopeV1(envelopeWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, envelopeWire, mustControlSealWireV3(t, parsedEnvelope.MarshalBinary))
	envelopeSHA := mustControlSealDigestV3(t, envelope.DigestV1)

	candidateAck := ControlSealBootstrapPrepareAckV1{
		EndpointRole:         1,
		AttemptBindingSHA256: ready.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA,
		AdoptedSubsetSHA256:  digest("candidate-subset"),
	}
	workerAck := candidateAck
	workerAck.EndpointRole = 2
	workerAck.AdoptedSubsetSHA256 = digest("worker-subset")
	for _, ack := range []ControlSealBootstrapPrepareAckV1{candidateAck, workerAck} {
		wire := mustControlSealWireV3(t, ack.MarshalBinary)
		parsed, parseErr := ParseControlSealBootstrapPrepareAckV1(wire)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		assertControlSealWireV3(t, wire, mustControlSealWireV3(t, parsed.MarshalBinary))
	}
	candidateAckSHA := mustControlSealDigestV3(t, candidateAck.DigestV1)
	workerAckSHA := mustControlSealDigestV3(t, workerAck.DigestV1)
	preparePairSHA := controlSealWireDigestV3(
		"tetra.control-seal.bootstrap-prepare-ack-pair.v1\x00",
		candidateAckSHA[:], workerAckSHA[:],
	)
	commit := ControlSealBootstrapCommitV1{
		AttemptBindingSHA256: ready.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA,
		PrepareAckPairSHA256: preparePairSHA,
	}
	commitWire := mustControlSealWireV3(t, commit.MarshalBinary)
	parsedCommit, err := ParseControlSealBootstrapCommitV1(commitWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, commitWire, mustControlSealWireV3(t, parsedCommit.MarshalBinary))
	commitSHA := mustControlSealDigestV3(t, commit.DigestV1)

	closeProof := CandidateControlCloseProofV1{
		AttemptBindingSHA256:    ready.AttemptBindingSHA256,
		FD3ChannelBindingSHA256: digest("candidate-fd3"),
		BootstrapCommitSHA256:   commitSHA,
	}
	closeWire := mustControlSealWireV3(t, closeProof.MarshalBinary)
	parsedClose, err := ParseCandidateControlCloseProofV1(closeWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, closeWire, mustControlSealWireV3(t, parsedClose.MarshalBinary))
	closeSHA := mustControlSealDigestV3(t, closeProof.DigestV1)

	transfer := CaptureFdTransferV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		ExecutionGenerationID:            ready.ExecutionGenerationID,
		ProcBindingSHA256:                digest("proc-binding"),
		CandidateImageSHA256:             digest("candidate-image"),
		WorkerImageSHA256:                digest("worker-image"),
		CandidateTGID:                    402,
		WorkerTGID:                       403,
		CandidateStarttime:               404,
		ChannelPairSHA256:                digest("channel-pair"),
		CandidateControlCloseProofSHA256: closeSHA,
	}
	for index := range transfer.OrderedFDIdentitySHA256 {
		transfer.OrderedFDIdentitySHA256[index] = digest("proc-fd-" + string(rune('0'+index)))
	}
	transfer.TransferSHA256 = transfer.ComputedTransferSHA256V1()
	transferWire := mustControlSealWireV3(t, transfer.MarshalBinary)
	parsedTransfer, err := ParseCaptureFdTransferV1(transferWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, transferWire, mustControlSealWireV3(t, parsedTransfer.MarshalBinary))

	sourceClose := CandidateProcSourceCloseV1{
		AttemptBindingSHA256:           ready.AttemptBindingSHA256,
		ExecutionGenerationID:          ready.ExecutionGenerationID,
		CandidateIdentitySHA256:        ready.CandidateIdentitySHA256,
		TransferSHA256:                 transfer.TransferSHA256,
		DelegatedTableSHA256:           digest("delegated-table"),
		OrderedSourceIdentitySetSHA256: digest("source-close-set"),
		CloseCallsiteSHA256:            digest("source-close-callsite"),
	}
	sourceCloseWire := mustControlSealWireV3(t, sourceClose.MarshalBinary)
	parsedSourceClose, err := ParseCandidateProcSourceCloseV1(sourceCloseWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(
		t,
		sourceCloseWire,
		mustControlSealWireV3(t, parsedSourceClose.MarshalBinary),
	)

	adoption := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   ready.AttemptBindingSHA256,
		ProcExchangeRootSHA256: digest("proc-exchange"),
		WorkerFilterSHA256:     digest("worker-filter"),
	}
	adoptionWire := mustControlSealWireV3(t, adoption.MarshalBinary)
	parsedAdoption, err := ParseCaptureFdAdoptionAckV2(adoptionWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, adoptionWire, mustControlSealWireV3(t, parsedAdoption.MarshalBinary))
	adoptionSHA := mustControlSealDigestV3(t, adoption.DigestV2)

	workerReady := WorkerProcReadyV2{
		AttemptBindingSHA256:    ready.AttemptBindingSHA256,
		ExecutionGenerationID:   ready.ExecutionGenerationID,
		WorkerIdentitySHA256:    envelope.WorkerIdentitySHA256,
		ProcExchangeRootSHA256:  adoption.ProcExchangeRootSHA256,
		AdoptionAckV2SHA256:     adoptionSHA,
		ProcTransferSHA256:      transfer.TransferSHA256,
		ChannelCloseProofSHA256: digest("channel-close"),
	}
	workerReadyWire := mustControlSealWireV3(t, workerReady.MarshalBinary)
	parsedWorkerReady, err := ParseWorkerProcReadyV2(workerReadyWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(
		t,
		workerReadyWire,
		mustControlSealWireV3(t, parsedWorkerReady.MarshalBinary),
	)
	workerReadySHA := mustControlSealDigestV3(t, workerReady.DigestV2)

	start := CaptureWorkerStartV3{
		AttemptBindingSHA256:                    ready.AttemptBindingSHA256,
		ExecutionGenerationID:                   ready.ExecutionGenerationID,
		CandidateIdentitySHA256:                 ready.CandidateIdentitySHA256,
		WorkerProcReadySHA256:                   workerReadySHA,
		ControllerIdentitySHA256:                ready.ControllerIdentitySHA256,
		TraceReceiptPairSHA256:                  envelope.TraceReceiptPairSHA256,
		BootstrapEnvelopeSHA256:                 envelopeSHA,
		BootstrapCommitSHA256:                   commitSHA,
		ProcBindingSHA256:                       transfer.ProcBindingSHA256,
		ProcTransferSHA256:                      transfer.TransferSHA256,
		ProcAdoptionAckSHA256:                   adoptionSHA,
		StopObservationSHA256:                   digest("stop-observation"),
		CaptureContractSHA256:                   ready.CaptureContractSHA256,
		CaptureDeadlineMonotonicNS:              2_000_000,
		SnapshotContainerAuthorityBindingSHA256: digest("snapshot-authority"),
	}
	startWire := mustControlSealWireV3(t, start.MarshalBinary)
	parsedStart, err := ParseCaptureWorkerStartV3(startWire)
	if err != nil {
		t.Fatal(err)
	}
	assertControlSealWireV3(t, startWire, mustControlSealWireV3(t, parsedStart.MarshalBinary))
}

func TestCSE3001ControlSealWireV3RejectsFixedAndSelfDigestMutations(t *testing.T) {
	digest := func(label string) [32]byte { return sha256.Sum256([]byte(label)) }
	ready := CaptureReadyV1{
		AttemptBindingSHA256: digest("a"), ExecutionGenerationID: digest("b"),
		CandidateIdentitySHA256: digest("c"), ControllerIdentitySHA256: digest("d"),
		CandidateTraceReceiptSHA256: digest("e"), CaptureContractSHA256: digest("f"),
		ControlPageSHA256: digest("g"), EvidencePageSHA256: digest("h"),
		PlanExtentSHA256: digest("i"), TerminalStateSHA256: digest("j"),
		ReceiptSinkPolicySHA256: digest("k"), CaptureReadyCallsiteSHA256: digest("l"),
		MemoryRootGeneration: 1, LifecycleGeneration: 1, TerminalEvidenceSequence: 2,
		TerminalDeadlineMonotonicNS: 1, ControlPageBase: 0x1000,
		EvidencePageBase: 0x3000, PlanExtentBase: 0x100000,
	}
	readyWire := mustControlSealWireV3(t, ready.MarshalBinary)
	readyWire[511] = 1
	if _, err := ParseCaptureReadyV1(readyWire); FailureCode(err) != "CSE3001" {
		t.Fatalf("reserved-byte mutation failure = %v", err)
	}

	transfer := CaptureFdTransferV1{
		AttemptBindingSHA256: digest("m"), ExecutionGenerationID: digest("n"),
		ProcBindingSHA256: digest("o"), CandidateImageSHA256: digest("p"),
		WorkerImageSHA256: digest("q"), CandidateTGID: 1, WorkerTGID: 2,
		CandidateStarttime: 3, ChannelPairSHA256: digest("r"),
		CandidateControlCloseProofSHA256: digest("s"),
	}
	for index := range transfer.OrderedFDIdentitySHA256 {
		transfer.OrderedFDIdentitySHA256[index] = digest(string(rune('t' + index)))
	}
	transfer.TransferSHA256 = transfer.ComputedTransferSHA256V1()
	transferWire := mustControlSealWireV3(t, transfer.MarshalBinary)
	transferWire[200] ^= 1
	if _, err := ParseCaptureFdTransferV1(transferWire); FailureCode(err) != "CSE3003" {
		t.Fatalf("transfer self-digest mutation failure = %v", err)
	}
}

func mustControlSealWireV3(t *testing.T, build func() ([]byte, error)) []byte {
	t.Helper()
	raw, err := build()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mustControlSealDigestV3(t *testing.T, build func() ([32]byte, error)) [32]byte {
	t.Helper()
	value, err := build()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func assertControlSealWireV3(t *testing.T, want, got []byte) {
	t.Helper()
	if !bytes.Equal(want, got) {
		t.Fatal("control-seal wire round trip changed bytes")
	}
}

func controlSealWireDigestV3(domain string, parts ...[]byte) [32]byte {
	hasher := sha256.New()
	_, _ = hasher.Write([]byte(domain))
	for _, part := range parts {
		_, _ = hasher.Write(part)
	}
	var result [32]byte
	copy(result[:], hasher.Sum(nil))
	return result
}
