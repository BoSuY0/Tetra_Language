package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

func TestCSE3009LaunchReceiptV13ReplaysC15BootstrapResources(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-v15-resource-replay")
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		inputs,
		currentExecutable,
	))
	if err != nil {
		t.Fatal(err)
	}
	envelope, receipt := bootstrapResourceLaunchFixtureV15(t, contract)
	fields, err := BootstrapResourceLaunchFieldsV13(contract, envelope, receipt)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v13"
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["dirty"] = false
	fields["capture_contract_sha256"] = hex.EncodeToString(contract.SHA256[:])
	fields["candidate_trace_receipt_sha256"] = hex.EncodeToString(envelope.CandidateTraceReceiptSHA256[:])
	fields["worker_trace_receipt_sha256"] = hex.EncodeToString(envelope.WorkerTraceReceiptSHA256[:])
	fields["trace_receipt_pair_sha256"] = hex.EncodeToString(envelope.TraceReceiptPairSHA256[:])
	fields["capture_ready_sha256"] = hex.EncodeToString(envelope.CaptureReadySHA256[:])
	fields["capture_ready_accepted_sha256"] = hex.EncodeToString(receipt.CaptureReadyAcceptedSHA256[:])
	fields["capture_ready_accepted_sent_monotonic_ns_u64"] = "1000"
	fields["terminal_deadline_monotonic_ns_u64"] = "50000000"
	fields["pre_envelope_sensitive_rights_count"] = 0
	fields["capability_release_stage"] = "AFTER_CAPTURE_READY_ACCEPTED"
	fields["bootstrap_capability_envelope_sha256"] = hex.EncodeToString(receipt.BootstrapEnvelopeSHA256[:])
	fields["bootstrap_capability_descriptor_table_sha256"] = hex.EncodeToString(receipt.DescriptorTableSHA256[:])
	identities := make([]string, len(envelope.Rows))
	for index, row := range envelope.Rows {
		identities[index] = hex.EncodeToString(row.ObjectIdentitySHA256[:])
	}
	fields["bootstrap_capability_identity_sha256s"] = identities
	fields["controller_identity_sha256"] = hex.EncodeToString(envelope.ControllerIdentitySHA256[:])
	fields["capture_worker_identity_sha256"] = hex.EncodeToString(envelope.WorkerIdentitySHA256[:])
	fields["candidate_identity_sha256"] = hex.EncodeToString(envelope.CandidateIdentitySHA256[:])
	fields["proc_binding_sha256"] = hex.EncodeToString(receipt.ProcBindingSHA256[:])
	fields["proc_transfer_channel_pair_sha256"] = hex.EncodeToString(receipt.ProcTransferChannelPairSHA256[:])
	if err := ValidateBootstrapResourceLaunchFieldsV13(
		contract,
		canonicalJSONV6(t, fields),
	); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"old schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v10"
		},
		"resource receipt": func(value map[string]any) {
			value["bootstrap_resource_receipt_sha256"] = hexDigestV6([]byte("substituted-v15-resource"))
		},
		"ready accepted": func(value map[string]any) {
			value["capture_ready_accepted_sha256"] = hexDigestV6([]byte("substituted-v15-accepted"))
		},
		"self-reported extension": func(value map[string]any) {
			profile := value["bootstrap_resource_replay_profile"].(map[string]any)
			profile["self_reported_extension"] = "ALLOWED"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, fields)
			mutate(mutated)
			if err := ValidateBootstrapResourceLaunchFieldsV13(
				contract,
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func TestCSE3009LaunchReceiptV13ReplaysC15ReservationAndReadback(t *testing.T) {
	contract, inputs, fields := launchReceiptV13ReservationFixture(t)
	if err := ValidateBootstrapReservationLaunchFieldsV13(
		contract,
		inputs,
		canonicalJSONV6(t, fields),
	); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"old schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v10"
		},
		"readback": func(value map[string]any) {
			value["candidate_receipt_seal_readback_sha256"] = hexDigestV6([]byte("substituted-v15-readback"))
		},
		"reservation": func(value map[string]any) {
			value["candidate_private_sink_reservation_sha256"] = hexDigestV6([]byte("substituted-v15-reservation"))
		},
		"adoption": func(value map[string]any) {
			value["candidate_receipt_sink_adoption_sha256"] = hexDigestV6([]byte("substituted-v15-adoption"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, fields)
			mutate(mutated)
			if err := ValidateBootstrapReservationLaunchFieldsV13(
				contract,
				inputs,
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func bootstrapResourceLaunchFixtureV15(
	t *testing.T,
	contract CaptureContractV15,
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
		CandidateTraceReceiptSHA256: bootstrapResourceTestDigest("v15-candidate-trace"),
		WorkerTraceReceiptSHA256:    bootstrapResourceTestDigest("v15-worker-trace"),
		TraceReceiptPairSHA256:      bootstrapResourceTestDigest("v15-trace-pair"),
		CandidateIdentitySHA256:     bootstrapResourceTestDigest("v15-candidate"),
		WorkerIdentitySHA256:        bootstrapResourceTestDigest("v15-worker"),
		ControllerIdentitySHA256:    controllerIdentity,
		CaptureContractSHA256:       contract.SHA256,
		SourceTreeSHA256:            identity.SourceTreeSHA256,
		HeadCommitSHA256:            identity.HeadCommitSHA256,
		TerminalDeadlineMonotonicNS: 50_000_000,
		ControllerPID:               101,
		ControllerTID:               101,
		CaptureReadySHA256:          bootstrapResourceTestDigest("v15-ready"),
		Rows:                        rows,
	}
	receipt := ControlSealBootstrapResourceReceiptV1{
		AttemptBindingSHA256:               envelope.AttemptBindingSHA256,
		ExecutionGenerationID:              envelope.ExecutionGenerationID,
		CaptureReadyAcceptedSHA256:         bootstrapResourceTestDigest("v15-ready-accepted"),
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

func launchReceiptV13ReservationFixture(
	t *testing.T,
) (CaptureContractV15, RuntimeInputBytesV15, map[string]any) {
	t.Helper()
	inputs := controlSealStaticSeccompFixtureV8(t)
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		runtimeInputBytesV6FromV8(inputs),
		inputs.CurrentExecutable,
	))
	if err != nil {
		t.Fatal(err)
	}
	closure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	candidateDigests, err := ControlSealCandidateSinkCallsiteDigestsV1(closure, inputs)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          identity.AttemptBindingSHA256,
		ExecutionGenerationID:         identity.ExecutionGenerationID,
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: candidateDigests[0],
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	readback := receiptSealReadbackV2Fixture()
	readback.AttemptBindingSHA256 = identity.AttemptBindingSHA256
	readback.ExecutionGenerationID = identity.ExecutionGenerationID
	readback.SinkObjectIdentitySHA256 = bootstrapReservationTestDigest("v13-sink")
	readback.BootstrapCommitSHA256 = bootstrapReservationTestDigest("v13-commit")
	readback.PrivateSinkReservationSHA256 = reservationSHA256
	readback.ControllerIdentitySHA256, _ = contract.Digest("controller_identity_sha256")
	readback.C7R2ProgramSHA256 = closure.FinalProgramSHA256["C7_R2"]
	manifestSHA256 := sha256.Sum256(inputs.CallsiteManifest)
	readback.TerminalCallsiteManifestSHA256 = manifestSHA256
	controllerDigests, err := ControlSealReceiptReadbackCallsiteDigestsV1(closure, inputs)
	if err != nil {
		t.Fatal(err)
	}
	readback.BeforeFstatCallsiteSHA256 = controllerDigests[0]
	readback.Pread64CallsiteSHA256 = controllerDigests[1]
	readback.AfterFstatCallsiteSHA256 = controllerDigests[2]
	readback.SealReadbackCallsiteSHA256 = controllerDigests[3]
	readbackWire, err := readback.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	readbackSHA256, err := readback.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	adoption := CandidateReceiptSinkAdoptionV2{
		AttemptBindingSHA256:         identity.AttemptBindingSHA256,
		ExecutionGenerationID:        identity.ExecutionGenerationID,
		PrivateSinkReservationSHA256: reservationSHA256,
		BootstrapCommitSHA256:        readback.BootstrapCommitSHA256,
		SinkObjectIdentitySHA256:     readback.SinkObjectIdentitySHA256,
		ReceiptSealReadbackSHA256:    readbackSHA256,
		CandidateProgramSHA256:       closure.FinalProgramSHA256["C5_R2"],
		PreDup3FcntlCallsiteSHA256:   candidateDigests[1],
		Dup3CallsiteSHA256:           candidateDigests[2],
		CloseSourceCallsiteSHA256:    candidateDigests[3],
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	adoptionSHA256, err := adoption.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	identities := make([]string, 9)
	identities[0] = hex.EncodeToString(readback.SinkObjectIdentitySHA256[:])
	for index := 1; index < len(identities); index++ {
		value := bootstrapReservationTestDigest(string(rune('a' + index)))
		identities[index] = hex.EncodeToString(value[:])
	}
	candidatePolicy, _ := contract.Digest("candidate_seccomp_profile_sha256")
	return contract, inputs, map[string]any{
		"schema":                  "tetra.v1.control-seal-evidence-launch-receipt.v13",
		"attempt_binding_sha256":  hex.EncodeToString(identity.AttemptBindingSHA256[:]),
		"execution_generation_id": hex.EncodeToString(identity.ExecutionGenerationID[:]),
		"head_commit":             hex.EncodeToString(identity.HeadCommitSHA256[:]),
		"source_tree_sha256":      hex.EncodeToString(identity.SourceTreeSHA256[:]),
		"dirty":                   false,
		"capture_contract_sha256": hex.EncodeToString(contract.SHA256[:]),
		"candidate_private_sink_reservation_sha256":           hex.EncodeToString(reservationSHA256[:]),
		"candidate_receipt_sink_adoption_sha256":              hex.EncodeToString(adoptionSHA256[:]),
		"candidate_receipt_seal_readback_hex":                 hex.EncodeToString(readbackWire),
		"candidate_receipt_seal_readback_sha256":              hex.EncodeToString(readbackSHA256[:]),
		"bootstrap_capability_commit_sha256":                  hex.EncodeToString(readback.BootstrapCommitSHA256[:]),
		"bootstrap_capability_identity_sha256s":               identities,
		"bootstrap_reservation_replay_profile":                launchReceiptV13ProfileFixture(t, "bootstrap_reservation_replay_profile"),
		"bootstrap_capability_transaction_status":             "READY_ACCEPTED_BOTH_PREPARED_BOTH_COMMITTED",
		"bootstrap_capability_packet_order":                   append([]string(nil), bootstrapCapabilityPacketOrderV10...),
		"candidate_receipt_sealed_before_proc_open":           true,
		"proc_binding_received_monotonic_ns_u64":              "300",
		"candidate_seccomp_profile_sha256":                    hex.EncodeToString(candidatePolicy[:]),
		"terminal_callsite_manifest_sha256":                   hex.EncodeToString(manifestSHA256[:]),
		"candidate_control_channel_closed_before_receipt_use": true,
	}
}

func launchReceiptV13ProfileFixture(t *testing.T, name string) any {
	t.Helper()
	raw, err := os.ReadFile(
		"../../../docs/contracts/release/control-seal-evidence-launch-receipt.v13.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Const any `json:"const"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	return schema.Properties[name].Const
}
