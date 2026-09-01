//go:build linux && amd64

package controlseal

// RunBootstrapCapabilityTransactionV10 sends the identical frozen envelope
// in candidate-then-worker order, verifies both credentialled ACKs, and sends
// the identical COMMIT in candidate-then-worker order.
func RunBootstrapCapabilityTransactionV10(
	input BootstrapCapabilityTransactionInputV10,
) (BootstrapCapabilityTransactionResultV10, error) {
	return runBootstrapCapabilityTransactionV10(input, false)
}

// runBootstrapCapabilityTransactionV10 keeps the historical V10 transcript
// unchanged unless the active C17 caller selects worker-first COMMIT order.
func runBootstrapCapabilityTransactionV10(
	input BootstrapCapabilityTransactionInputV10,
	workerCommitFirst bool,
) (BootstrapCapabilityTransactionResultV10, error) {
	var result BootstrapCapabilityTransactionResultV10
	envelopeSHA256, candidateSubset, workerSubset, envelopeWire, err :=
		validateBootstrapTransactionInputV10(input)
	if err != nil {
		return result, err
	}
	result.EnvelopeSHA256 = envelopeSHA256
	result.CandidateSubsetSHA256 = candidateSubset
	result.WorkerSubsetSHA256 = workerSubset

	result.CandidateEnvelopeSentNS, err = sendTraceAuthorityPacketV1(
		input.CandidateControlFD,
		envelopeWire,
		input.CandidateRights,
		input.DeadlineMonotonicNS,
	)
	if err != nil {
		return result, bootstrapTransactionFailureV10("send candidate PREPARE", err)
	}
	result.WorkerEnvelopeSentNS, err = sendTraceAuthorityPacketV1(
		input.WorkerControlFD,
		envelopeWire,
		input.WorkerRights,
		input.DeadlineMonotonicNS,
	)
	if err != nil {
		return result, bootstrapTransactionFailureV10("send worker PREPARE", err)
	}

	candidateRaw, candidateObservation, candidateReceivedNS, err :=
		receiveTraceAuthorityPacketV1(
			input.CandidateControlFD,
			ControlSealPrepareAckBytesV1,
			input.DeadlineMonotonicNS,
		)
	if err != nil {
		return result, bootstrapTransactionFailureV10("receive candidate ACK", err)
	}
	if err := ValidateCredentialledPacket(
		candidateObservation,
		input.CandidatePeer,
		ControlSealPrepareAckBytesV1,
		0,
	); err != nil {
		return result, bootstrapTransactionFailureV10("authenticate candidate ACK", err)
	}
	candidateAck, err := ParseControlSealBootstrapPrepareAckV1(candidateRaw)
	if err != nil {
		return result, bootstrapTransactionFailureV10("parse candidate ACK", err)
	}
	wantCandidateAck := ControlSealBootstrapPrepareAckV1{
		EndpointRole:         ControlSealRecipientCandidateV1,
		AttemptBindingSHA256: input.Envelope.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA256,
		AdoptedSubsetSHA256:  candidateSubset,
	}
	if candidateAck != wantCandidateAck {
		return result, failure("CSE3002", "candidate PREPARE_ACK differs from causal subset")
	}

	workerRaw, workerObservation, workerReceivedNS, err := receiveTraceAuthorityPacketV1(
		input.WorkerControlFD,
		ControlSealPrepareAckBytesV1,
		input.DeadlineMonotonicNS,
	)
	if err != nil {
		return result, bootstrapTransactionFailureV10("receive worker ACK", err)
	}
	if err := ValidateCredentialledPacket(
		workerObservation,
		input.WorkerPeer,
		ControlSealPrepareAckBytesV1,
		0,
	); err != nil {
		return result, bootstrapTransactionFailureV10("authenticate worker ACK", err)
	}
	workerAck, err := ParseControlSealBootstrapPrepareAckV1(workerRaw)
	if err != nil {
		return result, bootstrapTransactionFailureV10("parse worker ACK", err)
	}
	wantWorkerAck := ControlSealBootstrapPrepareAckV1{
		EndpointRole:         ControlSealRecipientWorkerV1,
		AttemptBindingSHA256: input.Envelope.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA256,
		AdoptedSubsetSHA256:  workerSubset,
	}
	if workerAck != wantWorkerAck {
		return result, failure("CSE3002", "worker PREPARE_ACK differs from causal subset")
	}

	candidateAckSHA256, err := candidateAck.DigestV1()
	if err != nil {
		return result, err
	}
	workerAckSHA256, err := workerAck.DigestV1()
	if err != nil {
		return result, err
	}
	pairSHA256, err := ControlSealPrepareAckPairDigestV1(
		candidateAckSHA256, workerAckSHA256,
	)
	if err != nil {
		return result, err
	}
	commit := ControlSealBootstrapCommitV1{
		AttemptBindingSHA256: input.Envelope.AttemptBindingSHA256,
		EnvelopeSHA256:       envelopeSHA256,
		PrepareAckPairSHA256: pairSHA256,
	}
	commitWire, err := commit.MarshalBinary()
	if err != nil {
		return result, err
	}
	commitSHA256, err := commit.DigestV1()
	if err != nil {
		return result, err
	}
	var candidateCommitSentNS uint64
	var workerCommitSentNS uint64
	if workerCommitFirst {
		workerCommitSentNS, err = sendTraceAuthorityPacketV1(
			input.WorkerControlFD,
			commitWire,
			nil,
			input.DeadlineMonotonicNS,
		)
		if err != nil {
			return result, bootstrapTransactionFailureV10("send worker COMMIT", err)
		}
		candidateCommitSentNS, err = sendTraceAuthorityPacketV1(
			input.CandidateControlFD,
			commitWire,
			nil,
			input.DeadlineMonotonicNS,
		)
		if err != nil {
			return result, bootstrapTransactionFailureV10("send candidate COMMIT", err)
		}
	} else {
		candidateCommitSentNS, err = sendTraceAuthorityPacketV1(
			input.CandidateControlFD,
			commitWire,
			nil,
			input.DeadlineMonotonicNS,
		)
		if err != nil {
			return result, bootstrapTransactionFailureV10("send candidate COMMIT", err)
		}
		workerCommitSentNS, err = sendTraceAuthorityPacketV1(
			input.WorkerControlFD,
			commitWire,
			nil,
			input.DeadlineMonotonicNS,
		)
		if err != nil {
			return result, bootstrapTransactionFailureV10("send worker COMMIT", err)
		}
	}

	result.CandidateAck = candidateAck
	result.WorkerAck = workerAck
	result.CandidateAckSHA256 = candidateAckSHA256
	result.WorkerAckSHA256 = workerAckSHA256
	result.PrepareAckPairSHA256 = pairSHA256
	result.Commit = commit
	result.CommitSHA256 = commitSHA256
	result.CandidateAckReceivedNS = candidateReceivedNS
	result.WorkerAckReceivedNS = workerReceivedNS
	result.CandidateCommitSentNS = candidateCommitSentNS
	result.WorkerCommitSentNS = workerCommitSentNS
	result.CandidateAckObservation = candidateObservation
	result.WorkerAckObservation = workerObservation
	return result, nil
}

func bootstrapTransactionFailureV10(label string, err error) error {
	return failure("CSE3002", "%s: %v", label, err)
}
