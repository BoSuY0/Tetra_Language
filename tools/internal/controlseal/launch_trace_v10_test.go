package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCSE3009LaunchReceiptV10ReplaysC14ReservationAndReadback(t *testing.T) {
	contract, inputs, raw := launchReceiptV10ReservationFixture(t)
	if err := ValidateBootstrapReservationLaunchFieldsV10(
		contract,
		inputs,
		raw,
	); err != nil {
		t.Fatal(err)
	}

	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"old schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v9"
		},
		"old replay profile": func(value map[string]any) {
			profile := value["bootstrap_reservation_replay_profile"].(map[string]any)
			profile["name"] = "ControlSealBootstrapReservationReplayV3"
		},
		"digest-only readback": func(value map[string]any) {
			value["candidate_receipt_seal_readback_hex"] = strings.Repeat("0", 1536)
		},
		"readback digest": func(value map[string]any) {
			value["candidate_receipt_seal_readback_sha256"] = hexDigestV6([]byte("substituted-readback"))
		},
		"reservation digest": func(value map[string]any) {
			value["candidate_private_sink_reservation_sha256"] = hexDigestV6([]byte("substituted-reservation"))
		},
		"adoption digest": func(value map[string]any) {
			value["candidate_receipt_sink_adoption_sha256"] = hexDigestV6([]byte("substituted-adoption"))
		},
		"sink identity": func(value map[string]any) {
			rows := value["bootstrap_capability_identity_sha256s"].([]any)
			rows[0] = hexDigestV6([]byte("substituted-sink"))
		},
		"proc-open boundary": func(value map[string]any) {
			value["proc_binding_received_monotonic_ns_u64"] = "202"
		},
		"candidate program policy": func(value map[string]any) {
			value["candidate_seccomp_profile_sha256"] = hexDigestV6([]byte("substituted-policy"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, fields)
			mutate(mutated)
			if err := ValidateBootstrapReservationLaunchFieldsV10(
				contract,
				inputs,
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func launchReceiptV10ReservationFixture(
	t *testing.T,
) (CaptureContractV14, RuntimeInputBytesV14, []byte) {
	t.Helper()
	inputs := controlSealStaticSeccompFixtureV8(t)
	contractRaw := captureContractV14RuntimeFixture(
		t,
		runtimeInputBytesV6FromV8(inputs),
		inputs.CurrentExecutable,
	)
	contract, err := ParseCaptureContractV14(contractRaw)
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
	readback.SinkObjectIdentitySHA256 = bootstrapReservationTestDigest("v10-sink")
	readback.BootstrapCommitSHA256 = bootstrapReservationTestDigest("v10-commit")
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

	profile := launchReceiptV10ProfileFixture(t)
	identities := make([]string, 9)
	identities[0] = hex.EncodeToString(readback.SinkObjectIdentitySHA256[:])
	for index := 1; index < len(identities); index++ {
		value := bootstrapReservationTestDigest("v10-object-" + string(rune('0'+index)))
		identities[index] = hex.EncodeToString(value[:])
	}
	candidatePolicy, _ := contract.Digest("candidate_seccomp_profile_sha256")
	fields := map[string]any{
		"schema":                  "tetra.v1.control-seal-evidence-launch-receipt.v10",
		"attempt_binding_sha256":  hex.EncodeToString(identity.AttemptBindingSHA256[:]),
		"execution_generation_id": hex.EncodeToString(identity.ExecutionGenerationID[:]),
		"head_commit":             hex.EncodeToString(identity.HeadCommitSHA256[:]),
		"source_tree_sha256":      hex.EncodeToString(identity.SourceTreeSHA256[:]),
		"dirty":                   false,
		"capture_contract_sha256": hex.EncodeToString(contract.SHA256[:]),
		"candidate_private_sink_reservation_sha256": hex.EncodeToString(reservationSHA256[:]),
		"candidate_receipt_sink_adoption_sha256":    hex.EncodeToString(adoptionSHA256[:]),
		"candidate_receipt_seal_readback_hex":       hex.EncodeToString(readbackWire),
		"candidate_receipt_seal_readback_sha256":    hex.EncodeToString(readbackSHA256[:]),
		"bootstrap_capability_commit_sha256":        hex.EncodeToString(readback.BootstrapCommitSHA256[:]),
		"bootstrap_capability_identity_sha256s":     identities,
		"bootstrap_reservation_replay_profile":      profile,
		"bootstrap_capability_transaction_status":   "READY_ACCEPTED_BOTH_PREPARED_BOTH_COMMITTED",
		"bootstrap_capability_packet_order": []string{
			"CANDIDATE_CAPTURE_READY",
			"CONTROLLER_CAPTURE_READY_ACCEPTED",
			"CANDIDATE_PREPARE_WITH_ORDINALS_0_2",
			"WORKER_PREPARE_WITH_ORDINALS_3_8",
			"CANDIDATE_PREPARE_ACK",
			"WORKER_PREPARE_ACK",
			"CANDIDATE_COMMIT",
			"WORKER_COMMIT",
		},
		"candidate_receipt_sealed_before_proc_open":           true,
		"proc_binding_received_monotonic_ns_u64":              "300",
		"candidate_seccomp_profile_sha256":                    hex.EncodeToString(candidatePolicy[:]),
		"terminal_callsite_manifest_sha256":                   hex.EncodeToString(manifestSHA256[:]),
		"candidate_control_channel_closed_before_receipt_use": true,
	}
	return contract, inputs, canonicalJSONV6(t, fields)
}

func launchReceiptV10ProfileFixture(t *testing.T) any {
	t.Helper()
	raw, err := os.ReadFile(
		"../../../docs/contracts/release/control-seal-evidence-launch-receipt.v10.schema.json",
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
	return schema.Properties["bootstrap_reservation_replay_profile"].Const
}
