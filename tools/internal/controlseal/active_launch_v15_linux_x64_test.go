//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"testing"

	"tetra_language/tools/internal/seccompc"
)

func TestCSE3009LaunchReceiptTraceAuthorityV15AcceptsCompleteL13(
	t *testing.T,
) {
	contract, inputs, fields, tracePair := activeLaunchReceiptFixtureV15(t)
	if _, err := ValidateLaunchReceiptTraceAuthorityV15(
		contract,
		inputs,
		canonicalJSONV6(t, fields),
		tracePair,
	); err != nil {
		t.Fatal(err)
	}
}

func TestCSE3010DomainVerdictV15AcceptsCompleteActiveLineage(
	t *testing.T,
) {
	contract, inputs, fields, tracePair := activeLaunchReceiptFixtureV15(t)
	envelope := activeRawEvidenceOutputEnvelopeV15(
		t,
		contract,
		fields,
		tracePair,
	)
	verdict, err := BuildDomainVerdictV15(contract, inputs, envelope)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := json.Unmarshal(verdict, &root); err != nil {
		t.Fatal(err)
	}
	if root["verdict"] != "PASS" ||
		root["technical_promotion_eligible"] != true ||
		root["external_publication_authorized"] != false {
		t.Fatalf("active V15 verdict is not a local PASS: %s", verdict)
	}
}

func activeLaunchReceiptFixtureV15(
	t *testing.T,
) (CaptureContractV15, RuntimeInputBytesV15, map[string]any, []byte) {
	t.Helper()
	inputs := activeStaticSeccompFixtureV15(t)
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	attempt := testDigest("attempt")
	contract := protectedTraceContractFixtureV15(
		t,
		runtimeInputBytesV6FromV8(inputs),
		inputs.CurrentExecutable,
		publicKey,
		attempt,
	)
	identity := contract.ExecutionIdentityV1()
	endpoint := startCaptureReadyEndpointTestV10(t, false)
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
	candidateIdentity := testDigest("active-v15-candidate-identity")
	workerIdentity := testDigest("active-v15-worker-identity")
	candidateStarttime := captureReadyProcessStarttimeV15(
		t,
		endpoint.command.Process.Pid,
	)
	workerStarttime := captureReadyProcessStarttimeV15(t, os.Getpid())
	transcript := protectedTraceTranscriptFixtureV15(
		t,
		TraceAuthorityExchangeInputV15{
			Contract:                     contract,
			AttemptBindingSHA256:         identity.AttemptBindingSHA256,
			CandidateTraceHelloSHA256:    sha256.Sum256(candidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(workerHello[:]),
			CandidatePIDFDIdentitySHA256: candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		publicKey,
		privateKey,
		candidateStarttime,
		workerStarttime,
	)
	workerProcess, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	base := transcript.Exchange.Candidate.RequestSentNS
	bootstrap := ProtectedTraceBootstrapResultV15{
		Candidate: ProtectedEndpointV1{
			Process:   endpoint.command.Process,
			PIDFD:     endpoint.pidfd,
			ControlFD: endpoint.controllerFD,
		},
		Worker: ProtectedEndpointV1{
			Process:   workerProcess,
			PIDFD:     -1,
			ControlFD: -1,
		},
		CandidateHello:                 candidateHello,
		WorkerHello:                    workerHello,
		CandidateLaunchContextSentNS:   base - 40,
		WorkerLaunchContextSentNS:      base - 30,
		CandidateHelloReceivedNS:       base - 20,
		WorkerHelloReceivedNS:          base - 10,
		CandidateProcessIdentitySHA256: candidateIdentity,
		WorkerProcessIdentitySHA256:    workerIdentity,
		Transcript:                     transcript,
		CandidateHelloObservation: launchHelloObservationV14(
			endpoint.command.Process.Pid,
		),
		WorkerHelloObservation: launchHelloObservationV14(os.Getpid()),
	}
	copy(bootstrap.CandidateLaunchContext[:], candidateContextWire)
	copy(bootstrap.WorkerLaunchContext[:], workerContextWire)

	configuration := testDigest("active-v15-plan-configuration")
	plan := captureReadyDeferredPlanV13(configuration, false)
	planLogicalSHA256 := sha256.Sum256(plan)
	planExtent := make([]byte, ControlSealPlanExtentBytesV1)
	copy(planExtent, plan)
	evidencePage := captureReadyDeferredEvidenceV13(
		planLogicalSHA256,
		configuration,
		0x0030_0000,
		false,
	)
	controlPage := make([]byte, 4096)
	binary.LittleEndian.PutUint64(controlPage[0:8], captureReadyTerminalControlV1)
	binary.LittleEndian.PutUint64(controlPage[40:48], 1)
	binary.LittleEndian.PutUint64(controlPage[192:200], 14)
	deadline := bootstrapTransactionDeadlineV10(t)
	controllerIdentity, _ := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, _ := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	ready := CaptureReadyV1{
		AttemptBindingSHA256:        identity.AttemptBindingSHA256,
		ExecutionGenerationID:       identity.ExecutionGenerationID,
		CandidateIdentitySHA256:     candidateIdentity,
		ControllerIdentitySHA256:    controllerIdentity,
		CandidateTraceReceiptSHA256: sha256.Sum256(transcript.Exchange.Candidate.Response[:]),
		CaptureContractSHA256:       contract.SHA256,
		ControlPageSHA256:           sha256.Sum256(controlPage),
		EvidencePageSHA256:          sha256.Sum256(evidencePage),
		PlanExtentSHA256:            sha256.Sum256(planExtent),
		ReceiptSinkPolicySHA256:     receiptSinkPolicy,
		MemoryRootGeneration:        1,
		LifecycleGeneration:         1,
		TerminalEvidenceSequence:    14,
		TerminalDeadlineMonotonicNS: deadline,
		ControlPageBase:             0x0010_0000,
		EvidencePageBase:            0x0020_0000,
		PlanExtentBase:              0x0030_0000,
		CaptureReadyCallsiteSHA256:  captureReadyCallsite,
	}
	ready.TerminalStateSHA256, err = captureReadyTerminalStateDigestV1(ready)
	if err != nil {
		t.Fatal(err)
	}
	readyWire, err := ready.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	readySHA256, err := ready.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	receivedNS := transcript.AttestationReceivedNS + 100
	reauthenticationSHA256, err := captureReadyReauthenticationDigestV1(
		ready.AttemptBindingSHA256,
		ready.ExecutionGenerationID,
		readySHA256,
		candidateIdentity,
		candidateStarttime,
		candidateIdentity,
		controllerIdentity,
		receivedNS,
	)
	if err != nil {
		t.Fatal(err)
	}
	accepted := CaptureReadyAcceptedV1{
		AttemptBindingSHA256:             ready.AttemptBindingSHA256,
		CaptureReadySHA256:               readySHA256,
		ControllerReauthenticationSHA256: reauthenticationSHA256,
	}
	acceptedWire, err := accepted.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	acceptedSHA256, err := accepted.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	credential := bootstrap.CandidateHelloObservation.Credentials[0]
	readyResult := CaptureReadyAdmissionResultV15{
		CaptureReadyAdmissionResultV10: CaptureReadyAdmissionResultV10{
			Ready:                            ready,
			ReadySHA256:                      readySHA256,
			ReadyObservation:                 tracePacketObservation(512, 0, credential),
			ReadyReceivedMonotonicNS:         receivedNS,
			ControllerReauthenticationSHA256: reauthenticationSHA256,
			Accepted:                         accepted,
			AcceptedSHA256:                   acceptedSHA256,
			AcceptedSentMonotonicNS:          receivedNS + 10,
		},
		CandidatePIDFDIdentitySHA256: candidateIdentity,
		CandidateStarttimeTicks:      candidateStarttime,
		CandidateTraceStateSHA256:    candidateIdentity,
	}
	copy(readyResult.ReadyWire[:], readyWire)
	copy(readyResult.AcceptedWire[:], acceptedWire)

	resourceEnvelope, resourceReceipt := activeBootstrapResourceFixtureV15(
		t,
		contract,
		bootstrap,
		readyResult,
		candidateStarttime,
	)
	resourceFields, err := BootstrapResourceLaunchFieldsV13(
		contract,
		resourceEnvelope,
		resourceReceipt,
	)
	if err != nil {
		t.Fatal(err)
	}
	identities := make([]string, len(resourceEnvelope.Rows))
	for index, row := range resourceEnvelope.Rows {
		identities[index] = hex.EncodeToString(row.ObjectIdentitySHA256[:])
	}
	reservationFields := activeBootstrapReservationFieldsV15(
		t,
		contract,
		inputs,
		identities,
	)
	traceFields, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	contextFields, err := TraceLaunchContextFieldsV13(contract, bootstrap)
	if err != nil {
		t.Fatal(err)
	}
	readyFields, err := CaptureReadyLaunchFieldsV13(contract, bootstrap, readyResult)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{
		"schema":                  "tetra.v1.control-seal-evidence-launch-receipt.v13",
		"status":                  "TRACE_READY_BOOTSTRAP_PROC_EXCHANGE_CLOSED",
		"protocol_abi":            3,
		"attempt_binding_sha256":  digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id": digestTextV1(identity.ExecutionGenerationID),
		"head_commit":             digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":      digestTextV1(identity.SourceTreeSHA256),
		"dirty":                   false,
		"capture_contract_sha256": digestTextV1(contract.SHA256),
		"promotion_eligible":      false,
		"bootstrap_capability_envelope_sha256": digestTextV1(
			resourceReceipt.BootstrapEnvelopeSHA256,
		),
		"bootstrap_capability_descriptor_table_sha256": digestTextV1(
			resourceReceipt.DescriptorTableSHA256,
		),
		"bootstrap_capability_identity_sha256s": identities,
		"controller_identity_sha256":            digestTextV1(resourceEnvelope.ControllerIdentitySHA256),
		"capture_worker_identity_sha256":        digestTextV1(resourceEnvelope.WorkerIdentitySHA256),
		"candidate_identity_sha256":             digestTextV1(resourceEnvelope.CandidateIdentitySHA256),
		"proc_binding_sha256":                   digestTextV1(resourceReceipt.ProcBindingSHA256),
		"proc_transfer_channel_pair_sha256":     digestTextV1(resourceReceipt.ProcTransferChannelPairSHA256),
		"pre_envelope_sensitive_rights_count":   0,
		"capability_release_stage":              "AFTER_CAPTURE_READY_ACCEPTED",
	}
	for _, source := range []map[string]any{
		traceFields,
		contextFields,
		readyFields,
		resourceFields,
		reservationFields,
	} {
		for name, value := range source {
			if current, duplicate := fields[name]; duplicate {
				if string(canonicalJSONV6(t, current)) != string(canonicalJSONV6(t, value)) {
					t.Fatalf("active L13 field %s differs across producers", name)
				}
				continue
			}
			fields[name] = value
		}
	}
	transferSHA256 := testDigest("active-v15-proc-transfer")
	sourceCloseSHA256 := testDigest("active-v15-proc-source-close")
	delegatedTableSHA256 := testDigest("active-v15-delegated-table")
	procExchangeRootSHA256, err := ControlSealProcExchangeRootV1(
		transferSHA256,
		sourceCloseSHA256,
		delegatedTableSHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	staticClosure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	workerFilterSHA256 := staticClosure.FinalProgramSHA256["C6_W2"]
	adoptionAck := CaptureFdAdoptionAckV2{
		AttemptBindingSHA256:   identity.AttemptBindingSHA256,
		ProcExchangeRootSHA256: procExchangeRootSHA256,
		WorkerFilterSHA256:     workerFilterSHA256,
	}
	adoptionAckSHA256, err := adoptionAck.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	channelCloseSHA256 := testDigest("active-v15-proc-channel-close")
	workerReady := WorkerProcReadyV2{
		AttemptBindingSHA256:    identity.AttemptBindingSHA256,
		ExecutionGenerationID:   identity.ExecutionGenerationID,
		WorkerIdentitySHA256:    workerIdentity,
		ProcExchangeRootSHA256:  procExchangeRootSHA256,
		AdoptionAckV2SHA256:     adoptionAckSHA256,
		ProcTransferSHA256:      transferSHA256,
		ChannelCloseProofSHA256: channelCloseSHA256,
	}
	workerReadySHA256, err := workerReady.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	fields["proc_fd_transfer_sha256"] = digestTextV1(transferSHA256)
	fields["candidate_proc_source_close_proof_sha256"] = digestTextV1(sourceCloseSHA256)
	fields["proc_exchange_root_sha256"] = digestTextV1(procExchangeRootSHA256)
	fields["proc_fd_adoption_ack_sha256"] = digestTextV1(adoptionAckSHA256)
	fields["proc_transfer_channel_close_proof_sha256"] = digestTextV1(channelCloseSHA256)
	fields["worker_proc_ready_sha256"] = digestTextV1(workerReadySHA256)
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	return contract, inputs, fields, tracePair
}

func activeRawEvidenceOutputEnvelopeV15(
	t *testing.T,
	contract CaptureContractV15,
	launchFields map[string]any,
	tracePair []byte,
) RawEvidenceOutputEnvelopeV1 {
	t.Helper()
	identity := contract.ExecutionIdentityV1()
	readyWire, err := hex.DecodeString(
		activeLaunchTextV15(t, launchFields, "capture_ready_hex"),
	)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := ParseCaptureReadyV1(readyWire)
	if err != nil {
		t.Fatal(err)
	}
	readySHA256, err := ready.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	if activeLaunchTextV15(t, launchFields, "capture_ready_sha256") !=
		digestTextV1(readySHA256) {
		t.Fatal("active L13 Ready digest differs from its wire")
	}

	configuration := testDigest("active-v15-plan-configuration")
	plan := captureReadyDeferredPlanV13(configuration, false)
	planLogicalSHA256 := sha256.Sum256(plan)
	planExtent := make([]byte, ControlSealPlanExtentBytesV1)
	copy(planExtent, plan)
	planExtentSHA256 := sha256.Sum256(planExtent)
	evidencePage := captureReadyDeferredEvidenceV13(
		planLogicalSHA256,
		configuration,
		ready.PlanExtentBase,
		false,
	)
	evidencePageSHA256 := sha256.Sum256(evidencePage)
	controlPage := make([]byte, 4096)
	binary.LittleEndian.PutUint64(controlPage[0:8], captureReadyTerminalControlV1)
	binary.LittleEndian.PutUint64(controlPage[40:48], ready.MemoryRootGeneration)
	binary.LittleEndian.PutUint64(
		controlPage[192:200],
		ready.TerminalEvidenceSequence,
	)
	controlPageSHA256 := sha256.Sum256(controlPage)
	if ready.ControlPageSHA256 != controlPageSHA256 ||
		ready.EvidencePageSHA256 != evidencePageSHA256 ||
		ready.PlanExtentSHA256 != planExtentSHA256 {
		t.Fatal("active L13 Ready page claims differ from the full capture fixture")
	}
	maps := []byte(fmt.Sprintf(
		"%08x-%08x r--p 00000000 00:00 0\n"+
			"%08x-%08x r--p 00000000 00:00 0\n"+
			"%08x-%08x r--p 00000000 00:00 0\n",
		ready.ControlPageBase,
		ready.ControlPageBase+4096,
		ready.EvidencePageBase,
		ready.EvidencePageBase+4096,
		ready.PlanExtentBase,
		ready.PlanExtentBase+ControlSealPlanExtentBytesV1,
	))
	mapsSHA256 := sha256.Sum256(maps)
	memrt := captureReadyDeferredMemrtV13(
		ready.ControlPageBase,
		ready.TerminalEvidenceSequence,
		controlPageSHA256,
		evidencePageSHA256,
		planExtentSHA256,
	)
	snapshotContainer, err := BuildSnapshotContainerV1(SnapshotInputV1{
		AttemptBindingSHA256:  identity.AttemptBindingSHA256,
		ExecutionGenerationID: identity.ExecutionGenerationID,
		ActivationSHA256:      testDigest("active-v15-activation"),
		CaptureContractSHA256: contract.SHA256,
		CandidateELFSHA256: mustContractDigestV13(
			t,
			contract,
			"candidate_elf_sha256",
		),
		Objects: [9][]byte{
			maps,
			maps,
			memrt,
			controlPage,
			evidencePage,
			planExtent,
			controlPage,
			evidencePage,
			planExtent,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	traceSHA256 := sha256.Sum256(tracePair)
	launchRaw := canonicalJSONV6(t, launchFields)
	launchSHA256 := sha256.Sum256(launchRaw)
	captureReadyText := digestTextV1(readySHA256)
	procExchangeText := activeLaunchTextV15(
		t,
		launchFields,
		"proc_exchange_root_sha256",
	)
	workerProcReadyText := activeLaunchTextV15(
		t,
		launchFields,
		"worker_proc_ready_sha256",
	)
	descriptorCloseSHA256 := testDigest("active-v15-descriptor-close")
	oldMMRevocationSHA256 := testDigest("active-v15-old-mm-revocation")
	snapshotReceipt := canonicalJSONV6(t, map[string]any{
		"schema":                               "tetra.v1.control-seal-snapshot-receipt.v3",
		"status":                               "SNAPSHOT_CAPTURED_AND_PROC_FDS_CLOSED",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(identity.ExecutionGenerationID),
		"head_commit":                          digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"dirty":                                false,
		"control_seal_capture_contract_sha256": digestTextV1(contract.SHA256),
		"controller_launch_receipt_sha256":     digestTextV1(launchSHA256),
		"trace_receipt_pair_sha256":            digestTextV1(traceSHA256),
		"capture_ready_sha256":                 captureReadyText,
		"terminal_deadline_monotonic_ns_u64":   strconv.FormatUint(ready.TerminalDeadlineMonotonicNS, 10),
		"worker_control_channel_closed_before_capture": true,
		"proc_exchange_root_sha256":                    procExchangeText,
		"worker_proc_ready_sha256":                     workerProcReadyText,
		"direct_proc_channel_closed_before_activation": true,
		"proc_mem_fmode_bit":                           30,
		"proc_mem_read_only":                           true,
		"proc_mem_write_probe_errno":                   "EBADF",
		"proc_mem_write_probe_no_change":               true,
		"old_mm_revoked_bit":                           33,
		"old_mm_revocation_probe_sha256":               digestTextV1(oldMMRevocationSHA256),
		"proc_mem_pread64_passes":                      2,
		"proc_mem_pread64_successful_read_count":       22,
		"proc_mem_pread64_syscall_attempt_count":       22,
		"proc_mem_pread64_bytes_u64":                   "1073152",
		"proc_mem_pread64_retry":                       "FORBIDDEN",
		"plan_entry_count":                             5,
		"plan_serialized_bytes":                        704,
		"plan_tail_zero":                               true,
		"plan_logical_sha256":                          digestTextV1(planLogicalSHA256),
		"first_maps_snapshot_sha256":                   digestTextV1(mapsSHA256),
		"second_maps_snapshot_sha256":                  digestTextV1(mapsSHA256),
		"control_page_pass1_sha256":                    digestTextV1(controlPageSHA256),
		"control_page_pass2_sha256":                    digestTextV1(controlPageSHA256),
		"evidence_page_pass1_sha256":                   digestTextV1(evidencePageSHA256),
		"evidence_page_pass2_sha256":                   digestTextV1(evidencePageSHA256),
		"plan_page_pass1_sha256":                       digestTextV1(planExtentSHA256),
		"plan_page_pass2_sha256":                       digestTextV1(planExtentSHA256),
		"capture_timeout_ns_u64":                       "30000000000",
		"capture_deadline_monotonic_ns_u64":            "31000000000",
		"capture_started_monotonic_ns_u64":             "1000000000",
		"capture_finished_monotonic_ns_u64":            "2000000000",
		"candidate_source_fds_closed":                  true,
		"worker_target_fds_closed":                     true,
		"proc_capability_live_after_capture":           false,
		"descriptor_close_proof_sha256":                digestTextV1(descriptorCloseSHA256),
		"promotion_eligible":                           false,
	})
	snapshotSHA256 := sha256.Sum256(snapshotReceipt)
	exitReceipt := canonicalJSONV6(t, map[string]any{"schema": "E"})
	exitSHA256 := sha256.Sum256(exitReceipt)
	captureReceipt := canonicalJSONV6(t, map[string]any{
		"schema":                               "tetra.v1.control-seal-capture-receipt.v3",
		"status":                               "CAPTURE_CLOSED_NONPROMOTABLE_PENDING_VERDICT",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(identity.ExecutionGenerationID),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"control_seal_capture_contract_sha256": digestTextV1(contract.SHA256),
		"controller_launch_receipt_sha256":     digestTextV1(launchSHA256),
		"control_seal_snapshot_receipt_sha256": digestTextV1(snapshotSHA256),
		"candidate_exit_receipt_sha256":        digestTextV1(exitSHA256),
		"trace_receipt_pair_sha256":            digestTextV1(traceSHA256),
		"capture_ready_sha256":                 captureReadyText,
		"proc_exchange_root_sha256":            procExchangeText,
		"worker_proc_ready_sha256":             workerProcReadyText,
		"candidate_source_fds_closed":          true,
		"worker_target_fds_closed":             true,
		"descriptor_close_proof_sha256":        digestTextV1(descriptorCloseSHA256),
		"old_mm_revocation_probe_sha256":       digestTextV1(oldMMRevocationSHA256),
		"old_mm_revocation_replayed":           true,
		"proc_capability_live_after_capture":   false,
		"promotion_eligible":                   false,
	})
	bundle, rawEvidenceRootSHA256, err := BuildRawBundleV2(RawBundleInputV2{
		SnapshotContainer:     snapshotContainer,
		TraceReceiptPair:      tracePair,
		LaunchReceipt:         launchRaw,
		SnapshotReceipt:       snapshotReceipt,
		ExitReceipt:           exitReceipt,
		CaptureReceipt:        captureReceipt,
		AttemptBindingSHA256:  identity.AttemptBindingSHA256,
		ExecutionGenerationID: identity.ExecutionGenerationID,
		CaptureContractSHA256: contract.SHA256,
	})
	if err != nil {
		t.Fatal(err)
	}
	y2 := canonicalJSONV6(t, map[string]any{
		"schema":                               "tetra.v1.control-seal-raw-evidence-receipt.v2",
		"status":                               "RAW_EVIDENCE_SEALED_PENDING_SEPARATE_VERDICT",
		"protocol_abi":                         3,
		"attempt_binding_sha256":               digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id":              digestTextV1(identity.ExecutionGenerationID),
		"head_commit":                          digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":                   digestTextV1(identity.SourceTreeSHA256),
		"dirty":                                false,
		"capture_producer_binding_sha256":      digestTextV1(identity.CaptureProducerBindingSHA256),
		"control_seal_capture_contract_sha256": digestTextV1(contract.SHA256),
		"trace_receipt_pair_sha256":            digestTextV1(digestAt(bundle, 208)),
		"capture_ready_sha256":                 captureReadyText,
		"proc_exchange_root_sha256":            procExchangeText,
		"worker_proc_ready_sha256":             workerProcReadyText,
		"controller_launch_receipt_sha256":     digestTextV1(digestAt(bundle, 240)),
		"raw_runtime_receipt_sha256":           digestTextV1(digestAt(bundle, 272)),
		"control_seal_snapshot_receipt_sha256": digestTextV1(digestAt(bundle, 304)),
		"candidate_exit_receipt_sha256":        digestTextV1(digestAt(bundle, 336)),
		"control_seal_capture_receipt_sha256":  digestTextV1(digestAt(bundle, 368)),
		"declared_output_receipts":             []string{"TRACE", "L", "M", "S", "E", "X"},
		"raw_bundle_sha256":                    hexDigestV6(bundle),
		"raw_bundle_bytes_u64":                 "3510272",
		"raw_logical_bytes_u64":                strconv.FormatUint(binary.LittleEndian.Uint64(bundle[64:72]), 10),
		"raw_object_count":                     14,
		"raw_evidence_root_sha256":             digestTextV1(rawEvidenceRootSHA256),
		"raw_bundle_final_state_sha256":        hexDigestV6([]byte("active-v15-bundle-final")),
		"capture_report_final_state_sha256":    hexDigestV6([]byte("active-v15-capture-final")),
		"descriptor_close_proof_sha256":        digestTextV1(descriptorCloseSHA256),
		"old_mm_revocation_probe_sha256":       digestTextV1(oldMMRevocationSHA256),
		"raw_evidence_sealed_before_verdict":   true,
		"domain_verdict_emitted":               false,
		"captured_monotonic_ns_u64":            "1",
		"promotion_eligible":                   false,
	})
	raw, _, err := BuildRawEvidenceOutputEnvelopeV15(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := ParseRawEvidenceOutputEnvelopeV15(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	return envelope
}

func activeLaunchTextV15(
	t *testing.T,
	fields map[string]any,
	name string,
) string {
	t.Helper()
	value, ok := fields[name].(string)
	if !ok || value == "" {
		t.Fatalf("active L13 field %s is not text", name)
	}
	return value
}

func activeStaticSeccompFixtureV15(t *testing.T) RuntimeInputBytesV15 {
	t.Helper()
	template, templateRaw, err := seccompc.ControlSealPolicyTemplateV3()
	if err != nil {
		t.Fatal(err)
	}
	schemaRaw := readControlSealStaticFixtureV8(
		t,
		"..",
		"..",
		"..",
		"docs",
		"contracts",
		"release",
		"seccomp-policy-template.v3.schema.json",
	)
	bundle, err := seccompc.Compile(templateRaw, seccompc.CompileOptions{
		SchemaSHA256: sha256.Sum256(schemaRaw),
	})
	if err != nil {
		t.Fatal(err)
	}
	manifestRaw := readControlSealStaticFixtureV8(
		t,
		"..",
		"..",
		"..",
		"docs",
		"contracts",
		"release",
		"control-seal-seccomp-callsite-manifest.v1.json",
	)
	baseELF := readControlSealStaticFixtureV8(
		t,
		"..",
		"..",
		"scriptstest",
		"release_v10",
		"testdata",
		"control_seal_v3_runtime",
		"control-seal-callsites.elf",
	)
	roleELFs := [3][]byte{
		append(append([]byte(nil), baseELF...), []byte("candidate-role")...),
		append(append([]byte(nil), baseELF...), []byte("worker-role")...),
		append(append([]byte(nil), baseELF...), []byte("controller-role")...),
	}
	roleSHA256 := [3][32]byte{
		sha256.Sum256(roleELFs[0]),
		sha256.Sum256(roleELFs[1]),
		sha256.Sum256(roleELFs[2]),
	}
	elfSetSHA256, err := ControlSealFinalELFSetSHA256V2(
		roleSHA256[0],
		roleSHA256[1],
		roleSHA256[2],
	)
	if err != nil {
		t.Fatal(err)
	}
	var manifestRoot map[string]any
	if err := json.Unmarshal(manifestRaw, &manifestRoot); err != nil {
		t.Fatal(err)
	}
	roles := manifestRoot["roles"].([]any)
	for index, rawRole := range roles {
		role := rawRole.(map[string]any)
		owner := role["elf_owner"].(map[string]any)
		owner["sha256"] = digestTextV1(roleSHA256[index])
		owner["elf_set_sha256"] = digestTextV1(elfSetSHA256)
	}
	manifestRaw, err = seccompc.MarshalCanonical(manifestRoot)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := seccompc.ParseCallsiteManifest(manifestRaw)
	if err != nil {
		t.Fatal(err)
	}
	policyByVariant := make(map[uint8]*seccompc.ResolvedPolicy, 8)
	policyRaw := make([][]byte, 3)
	for index, role := range manifest.Roles {
		policy, err := seccompc.ResolveManifestRoleBytes(
			template,
			bundle,
			role,
			roleELFs[index],
		)
		if err != nil {
			t.Fatal(err)
		}
		policyByVariant[role.Variant] = policy
		policyRaw[index], err = seccompc.MarshalCanonical(policy)
		if err != nil {
			t.Fatal(err)
		}
	}
	for variant := uint8(0); variant <= 4; variant++ {
		policy, _, err := seccompc.BuildSyntheticResolvedPolicy(template, bundle, variant)
		if err != nil {
			t.Fatal(err)
		}
		policyByVariant[variant] = policy
	}
	finalRoots := make(map[string][32]byte, seccompc.ProgramCount)
	for _, artifact := range bundle.Programs {
		values, err := seccompc.ResolutionFromPolicy(
			template,
			policyByVariant[artifact.Variant],
		)
		if err != nil {
			t.Fatal(err)
		}
		_, root, err := seccompc.MaterializeProgram(artifact.Object, values)
		if err != nil {
			t.Fatal(err)
		}
		finalRoots[artifact.Name] = root
	}
	objectBundle, err := seccompc.MarshalProgramObjectBundle(bundle)
	if err != nil {
		t.Fatal(err)
	}
	compilerReceipt := buildStaticCompilerReceiptV8(
		t,
		bundle,
		manifestRaw,
		policyRaw,
		finalRoots,
	)
	var compilerRoot map[string]any
	if err := json.Unmarshal(compilerReceipt, &compilerRoot); err != nil {
		t.Fatal(err)
	}
	compilerRoot["final_elf_set_sha256"] = digestTextV1(elfSetSHA256)
	compilerReceipt, err = seccompc.MarshalCanonical(compilerRoot)
	if err != nil {
		t.Fatal(err)
	}
	finalReceipt := buildStaticFinalReceiptV8(
		t,
		bundle,
		manifest,
		manifestRaw,
		policyRaw,
		finalRoots,
		compilerReceipt,
	)
	return RuntimeInputBytesV15{
		CandidateELF:        roleELFs[0],
		WorkerELF:           roleELFs[1],
		ControllerELF:       roleELFs[2],
		PolicyTemplate:      templateRaw,
		CallsiteManifest:    manifestRaw,
		CompilerReceipt:     compilerReceipt,
		SeccompObjectBundle: objectBundle,
		CandidatePolicy:     policyRaw[0],
		WorkerPolicy:        policyRaw[1],
		ControllerPolicy:    policyRaw[2],
		SeccompFinal:        finalReceipt,
		RTMManifest:         []byte(`{"schema":"rtm-fixture"}`),
		RTMLinkEvidence:     []byte(`{"schema":"rtm-link-fixture"}`),
		CurrentExecutable:   []byte("current-executable-fixture"),
	}
}

func activeBootstrapResourceFixtureV15(
	t *testing.T,
	contract CaptureContractV15,
	bootstrap ProtectedTraceBootstrapResultV15,
	ready CaptureReadyAdmissionResultV15,
	candidateStarttime uint64,
) (ControlSealBootstrapCapabilityEnvelopeV1, ControlSealBootstrapResourceReceiptV1) {
	t.Helper()
	envelope, receipt := bootstrapResourceLaunchFixtureV15(t, contract)
	trace := bootstrap.Transcript
	tracePair := append(
		append([]byte(nil), trace.Exchange.Candidate.Response[:]...),
		trace.Exchange.Worker.Response[:]...,
	)
	envelope.CandidateTraceReceiptSHA256 = sha256.Sum256(trace.Exchange.Candidate.Response[:])
	envelope.WorkerTraceReceiptSHA256 = sha256.Sum256(trace.Exchange.Worker.Response[:])
	envelope.TraceReceiptPairSHA256 = sha256.Sum256(tracePair)
	envelope.CandidateIdentitySHA256 = bootstrap.CandidateProcessIdentitySHA256
	envelope.WorkerIdentitySHA256 = bootstrap.WorkerProcessIdentitySHA256
	envelope.TerminalDeadlineMonotonicNS = ready.Ready.TerminalDeadlineMonotonicNS
	envelope.ControllerPID = uint32(os.Getpid())
	envelope.ControllerTID = uint32(syscall.Gettid())
	envelope.CaptureReadySHA256 = ready.ReadySHA256
	receipt.CaptureReadyAcceptedSHA256 = ready.AcceptedSHA256
	receipt.ControllerIdentitySHA256 = envelope.ControllerIdentitySHA256
	receipt.CandidateIdentitySHA256 = envelope.CandidateIdentitySHA256
	receipt.ReadyAcceptedSentMonotonicNS = ready.AcceptedSentMonotonicNS
	receipt.ResourceCreationStartedMonotonicNS = ready.AcceptedSentMonotonicNS + 1
	receipt.EnvelopeFrozenMonotonicNS = ready.AcceptedSentMonotonicNS + 10
	receipt.ControllerPID = envelope.ControllerPID
	receipt.ControllerTID = envelope.ControllerTID
	receipt.CandidateTGID = uint32(bootstrap.Candidate.Process.Pid)
	receipt.CandidateStarttime = candidateStarttime
	for index := range receipt.OrderedRawObjectCreationMonotonicNS {
		receipt.OrderedRawObjectCreationMonotonicNS[index] =
			receipt.ResourceCreationStartedMonotonicNS + uint64(index)
	}
	receipt.OrderedRawObjectCreationMonotonicNS[3] =
		receipt.OrderedRawObjectCreationMonotonicNS[2]
	var err error
	receipt.ProcBindingSHA256, err = receipt.BoundProcDirectoryDigestV1(envelope.Rows[1])
	if err != nil {
		t.Fatal(err)
	}
	receipt.ProcTransferChannelPairSHA256, err = receipt.ProcTransferChannelPairDigestV1()
	if err != nil {
		t.Fatal(err)
	}
	candidateELF, _ := contract.Digest("candidate_elf_sha256")
	rtmLinkEvidence, _ := contract.Digest("rtm_link_evidence_sha256")
	receipt.ObjectExtensions = CanonicalControlSealBootstrapObjectExtensionsV1(
		receipt.ProcBindingSHA256,
		receipt.ProcTransferChannelPairSHA256,
		candidateELF,
		rtmLinkEvidence,
		contract.SHA256,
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

func activeBootstrapReservationFieldsV15(
	t *testing.T,
	contract CaptureContractV15,
	inputs RuntimeInputBytesV15,
	identities []string,
) map[string]any {
	t.Helper()
	closure, err := ValidateSeccompStaticInputsV8(inputs)
	if err != nil {
		t.Fatal(err)
	}
	candidateDigests, err := ControlSealCandidateSinkCallsiteDigestsV1(
		closure,
		inputs,
	)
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
	sinkIdentity, err := decodeDigestV6(identities[0])
	if err != nil {
		t.Fatal(err)
	}
	readback.SinkObjectIdentitySHA256 = sinkIdentity
	readback.BootstrapCommitSHA256 = testDigest("active-v15-bootstrap-commit")
	readback.PrivateSinkReservationSHA256 = reservationSHA256
	readback.ControllerIdentitySHA256, _ = contract.Digest("controller_identity_sha256")
	readback.C7R2ProgramSHA256 = closure.FinalProgramSHA256["C7_R2"]
	manifestSHA256 := sha256.Sum256(inputs.CallsiteManifest)
	readback.TerminalCallsiteManifestSHA256 = manifestSHA256
	controllerDigests, err := ControlSealReceiptReadbackCallsiteDigestsV1(
		closure,
		inputs,
	)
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
	candidatePolicy, _ := contract.Digest("candidate_seccomp_profile_sha256")
	return map[string]any{
		"candidate_private_sink_reservation_sha256":           digestTextV1(reservationSHA256),
		"candidate_receipt_sink_adoption_sha256":              digestTextV1(adoptionSHA256),
		"candidate_receipt_seal_readback_hex":                 hex.EncodeToString(readbackWire),
		"candidate_receipt_seal_readback_sha256":              digestTextV1(readbackSHA256),
		"bootstrap_capability_commit_sha256":                  digestTextV1(readback.BootstrapCommitSHA256),
		"bootstrap_capability_identity_sha256s":               append([]string(nil), identities...),
		"bootstrap_reservation_replay_profile":                launchReceiptV13ProfileFixture(t, "bootstrap_reservation_replay_profile"),
		"bootstrap_capability_transaction_status":             "READY_ACCEPTED_BOTH_PREPARED_BOTH_COMMITTED",
		"bootstrap_capability_packet_order":                   append([]string(nil), bootstrapCapabilityPacketOrderV10...),
		"candidate_receipt_sealed_before_proc_open":           true,
		"proc_binding_received_monotonic_ns_u64":              strconv.FormatUint(readback.ObservationCompletedNS+1, 10),
		"candidate_seccomp_profile_sha256":                    digestTextV1(candidatePolicy),
		"terminal_callsite_manifest_sha256":                   digestTextV1(manifestSHA256),
		"candidate_control_channel_closed_before_receipt_use": true,
	}
}
