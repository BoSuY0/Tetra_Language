package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func bootstrapResourceTestDigest(label string) [32]byte {
	return sha256.Sum256([]byte("control-seal-bootstrap-resource-v11/" + label))
}

func TestCSE3002BootstrapCapabilityResourceReceiptV1IndependentReplay(t *testing.T) {
	rows := CanonicalControlSealDescriptorRowsV1()
	for index := range rows {
		rows[index].RawFGetFL = uint32(index + 2)
		rows[index].RawFGetFD = 1
		rows[index].StMode = 0o100600
		rows[index].StUID = 1000
		rows[index].StGID = 1000
		rows[index].StNlink = 1
		rows[index].StDev = uint64(100 + index)
		rows[index].StIno = uint64(200 + index)
	}
	rows[1].StMode = 0o040500
	rows[2].StMode = 0o140600
	rows[8].StMode = 0o140600

	envelope := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256:        bootstrapResourceTestDigest("attempt"),
		ExecutionGenerationID:       bootstrapResourceTestDigest("generation"),
		CandidateTraceReceiptSHA256: bootstrapResourceTestDigest("candidate-trace"),
		WorkerTraceReceiptSHA256:    bootstrapResourceTestDigest("worker-trace"),
		TraceReceiptPairSHA256:      bootstrapResourceTestDigest("trace-pair"),
		CandidateIdentitySHA256:     bootstrapResourceTestDigest("candidate"),
		WorkerIdentitySHA256:        bootstrapResourceTestDigest("worker"),
		ControllerIdentitySHA256:    bootstrapResourceTestDigest("controller"),
		CaptureContractSHA256:       bootstrapResourceTestDigest("contract"),
		SourceTreeSHA256:            bootstrapResourceTestDigest("source-tree"),
		HeadCommitSHA256:            bootstrapResourceTestDigest("head"),
		TerminalDeadlineMonotonicNS: 50_000_000,
		ControllerPID:               101,
		ControllerTID:               101,
		CaptureReadySHA256:          bootstrapResourceTestDigest("ready"),
		Rows:                        rows,
	}
	receipt := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:               envelope.AttemptBindingSHA256,
		ExecutionGenerationID:              envelope.ExecutionGenerationID,
		CaptureReadyAcceptedSHA256:         bootstrapResourceTestDigest("ready-accepted"),
		ControllerIdentitySHA256:           envelope.ControllerIdentitySHA256,
		CandidateIdentitySHA256:            envelope.CandidateIdentitySHA256,
		ReadyAcceptedSentMonotonicNS:       1_000,
		ResourceCreationStartedMonotonicNS: 1_001,
		EnvelopeFrozenMonotonicNS:          1_010,
		ControllerPID:                      envelope.ControllerPID,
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
	candidateELF := bootstrapResourceTestDigest("candidate-elf")
	rtmLinkEvidence := bootstrapResourceTestDigest("rtm-link-evidence")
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
		envelope.Rows[index].ObjectIdentitySHA256, err =
			ControlSealBootstrapObjectIdentityDigestV1(
				envelope.AttemptBindingSHA256,
				envelope.ExecutionGenerationID,
				envelope.Rows[index],
				receipt.ObjectExtensions[index],
			)
		if err != nil {
			t.Fatalf("row %d identity: %v", index, err)
		}
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	receipt.DescriptorTableSHA256 = envelope.DescriptorTableSHA256
	receipt.BootstrapEnvelopeSHA256, err = envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}

	wire, err := receipt.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != ControlSealBootstrapResourceReceiptBytesV1 || string(wire[:8]) != "T4CSRES1" {
		t.Fatalf("resource receipt shape = %d/%q", len(wire), wire[:8])
	}
	parsed, err := ParseControlSealBootstrapResourceReceiptV1(wire)
	if err != nil || parsed != receipt {
		t.Fatalf("resource receipt round trip: %#v, %v", parsed, err)
	}
	if err := ValidateControlSealBootstrapResourceClosureV1(
		parsed,
		envelope,
		candidateELF,
		rtmLinkEvidence,
	); err != nil {
		t.Fatal(err)
	}

	digest, err := receipt.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	wantDigest := sha256.Sum256(append(
		[]byte("tetra.control-seal.bootstrap-resource-receipt.v1\x00"),
		wire...,
	))
	if digest != wantDigest {
		t.Fatal("resource receipt digest domain drifted")
	}

	for name, mutate := range map[string]func([]byte){
		"reserved":          func(raw []byte) { raw[len(raw)-1] = 1 },
		"class-flags":       func(raw []byte) { raw[568+8] = 1 },
		"creation-boundary": func(raw []byte) { copy(raw[328:336], raw[320:328]) },
	} {
		t.Run(name, func(t *testing.T) {
			mutated := append([]byte(nil), wire...)
			mutate(mutated)
			if _, err := ParseControlSealBootstrapResourceReceiptV1(mutated); FailureCode(
				err,
			) != "CSE3002" {
				t.Fatalf("failure = %v, want CSE3002", err)
			}
		})
	}

	if err := ValidateControlSealBootstrapResourceClosureV1(
		receipt,
		envelope,
		bootstrapResourceTestDigest("substituted-candidate-elf"),
		rtmLinkEvidence,
	); FailureCode(err) != "CSE3002" {
		t.Fatalf("candidate ELF substitution failure = %v, want CSE3002", err)
	}
}

func TestCSE3009BootstrapCapabilityResourceLaunchFieldsV7ReplayExactBytes(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	contractRaw := captureContractV11RuntimeFixture(
		t,
		inputs,
		[]byte("capture-producer-executable-v11"),
	)
	contract, err := ParseCaptureContractV11(contractRaw)
	if err != nil {
		t.Fatal(err)
	}
	envelope, receipt := bootstrapResourceLaunchFixtureV11(t, contract)
	fields, err := BootstrapResourceLaunchFieldsV7(contract, envelope, receipt)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v7"
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["dirty"] = false
	fields["capture_contract_sha256"] = hex.EncodeToString(contract.SHA256[:])
	fields["candidate_trace_receipt_sha256"] = hex.EncodeToString(
		envelope.CandidateTraceReceiptSHA256[:],
	)
	fields["worker_trace_receipt_sha256"] = hex.EncodeToString(envelope.WorkerTraceReceiptSHA256[:])
	fields["trace_receipt_pair_sha256"] = hex.EncodeToString(envelope.TraceReceiptPairSHA256[:])
	fields["capture_ready_sha256"] = hex.EncodeToString(envelope.CaptureReadySHA256[:])
	fields["capture_ready_accepted_sha256"] = hex.EncodeToString(
		receipt.CaptureReadyAcceptedSHA256[:],
	)
	fields["capture_ready_accepted_sent_monotonic_ns_u64"] = "1000"
	fields["terminal_deadline_monotonic_ns_u64"] = "50000000"
	fields["pre_envelope_sensitive_rights_count"] = 0
	fields["capability_release_stage"] = "AFTER_CAPTURE_READY_ACCEPTED"
	fields["bootstrap_capability_envelope_sha256"] = hex.EncodeToString(
		receipt.BootstrapEnvelopeSHA256[:],
	)
	fields["bootstrap_capability_descriptor_table_sha256"] = hex.EncodeToString(
		receipt.DescriptorTableSHA256[:],
	)
	identities := make([]string, len(envelope.Rows))
	for index, row := range envelope.Rows {
		identities[index] = hex.EncodeToString(row.ObjectIdentitySHA256[:])
	}
	fields["bootstrap_capability_identity_sha256s"] = identities
	fields["controller_identity_sha256"] = hex.EncodeToString(envelope.ControllerIdentitySHA256[:])
	fields["capture_worker_identity_sha256"] = hex.EncodeToString(envelope.WorkerIdentitySHA256[:])
	fields["candidate_identity_sha256"] = hex.EncodeToString(envelope.CandidateIdentitySHA256[:])
	fields["proc_binding_sha256"] = hex.EncodeToString(receipt.ProcBindingSHA256[:])
	fields["proc_transfer_channel_pair_sha256"] = hex.EncodeToString(
		receipt.ProcTransferChannelPairSHA256[:],
	)

	raw := canonicalJSONV6(t, fields)
	if err := ValidateBootstrapResourceLaunchFieldsV7(contract, raw); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"old schema": func(root map[string]any) {
			root["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v6"
		},
		"envelope byte": func(root map[string]any) {
			text := root["bootstrap_capability_envelope_hex"].(string)
			root["bootstrap_capability_envelope_hex"] = "0" + text[1:]
		},
		"resource receipt digest": func(root map[string]any) {
			root["bootstrap_resource_receipt_sha256"] = strings.Repeat("0", 64)
		},
		"proc binding equality": func(root map[string]any) {
			root["proc_binding_sha256"] = hexDigestV6([]byte("substituted-proc-binding"))
		},
		"self-reported extension": func(root map[string]any) {
			profile := root["bootstrap_resource_replay_profile"].(map[string]any)
			profile["self_reported_extension"] = "ALLOWED"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, fields)
			mutate(mutated)
			if err := ValidateBootstrapResourceLaunchFieldsV7(
				contract,
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func bootstrapResourceLaunchFixtureV11(
	t *testing.T,
	contract CaptureContractV11,
) (ControlSealBootstrapCapabilityEnvelopeV1, ControlSealBootstrapResourceReceiptV1) {
	t.Helper()
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, _ := contract.Digest("controller_identity_sha256")
	candidateELF, _ := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, _ := contract.Digest("rtm_link_evidence_sha256")
	rows := CanonicalControlSealDescriptorRowsV1()
	for index := range rows {
		rows[index].RawFGetFL = uint32(index + 2)
		rows[index].RawFGetFD = 1
		rows[index].StMode = 0o100600
		rows[index].StUID = 1000
		rows[index].StGID = 1000
		rows[index].StNlink = 1
		rows[index].StDev = uint64(100 + index)
		rows[index].StIno = uint64(200 + index)
	}
	rows[1].StMode = 0o040500
	rows[2].StMode = 0o140600
	rows[8].StMode = 0o140600
	envelope := ControlSealBootstrapCapabilityEnvelopeV1{
		AttemptBindingSHA256:        identity.AttemptBindingSHA256,
		ExecutionGenerationID:       identity.ExecutionGenerationID,
		CandidateTraceReceiptSHA256: bootstrapResourceTestDigest("candidate-trace"),
		WorkerTraceReceiptSHA256:    bootstrapResourceTestDigest("worker-trace"),
		TraceReceiptPairSHA256:      bootstrapResourceTestDigest("trace-pair"),
		CandidateIdentitySHA256:     bootstrapResourceTestDigest("candidate"),
		WorkerIdentitySHA256:        bootstrapResourceTestDigest("worker"),
		ControllerIdentitySHA256:    controllerIdentity,
		CaptureContractSHA256:       contract.SHA256,
		SourceTreeSHA256:            identity.SourceTreeSHA256,
		HeadCommitSHA256:            identity.HeadCommitSHA256,
		TerminalDeadlineMonotonicNS: 50_000_000,
		ControllerPID:               101,
		ControllerTID:               101,
		CaptureReadySHA256:          bootstrapResourceTestDigest("ready"),
		Rows:                        rows,
	}
	receipt := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:               envelope.AttemptBindingSHA256,
		ExecutionGenerationID:              envelope.ExecutionGenerationID,
		CaptureReadyAcceptedSHA256:         bootstrapResourceTestDigest("ready-accepted"),
		ControllerIdentitySHA256:           envelope.ControllerIdentitySHA256,
		CandidateIdentitySHA256:            envelope.CandidateIdentitySHA256,
		ReadyAcceptedSentMonotonicNS:       1_000,
		ResourceCreationStartedMonotonicNS: 1_001,
		EnvelopeFrozenMonotonicNS:          1_010,
		ControllerPID:                      envelope.ControllerPID,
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
	var err error
	receipt.ProcBindingSHA256, err = receipt.BoundProcDirectoryDigestV1(envelope.Rows[1])
	if err != nil {
		t.Fatal(err)
	}
	receipt.ProcTransferChannelPairSHA256, err = receipt.ProcTransferChannelPairDigestV1()
	if err != nil {
		t.Fatal(err)
	}
	receipt.ObjectExtensions = CanonicalControlSealBootstrapObjectExtensionsV1(
		receipt.ProcBindingSHA256,
		receipt.ProcTransferChannelPairSHA256,
		candidateELF,
		rtmLinkEvidence,
		contract.SHA256,
	)
	for index := range envelope.Rows {
		envelope.Rows[index].ObjectIdentitySHA256, err = ControlSealBootstrapObjectIdentityDigestV1(
			envelope.AttemptBindingSHA256,
			envelope.ExecutionGenerationID,
			envelope.Rows[index],
			receipt.ObjectExtensions[index],
		)
		if err != nil {
			t.Fatal(err)
		}
	}
	envelope.DescriptorTableSHA256 = envelope.DescriptorTableDigestV1()
	receipt.DescriptorTableSHA256 = envelope.DescriptorTableSHA256
	receipt.BootstrapEnvelopeSHA256, err = envelope.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	return envelope, receipt
}

func decodeBootstrapResourceLaunchFieldsV7(
	t *testing.T,
	raw []byte,
) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
