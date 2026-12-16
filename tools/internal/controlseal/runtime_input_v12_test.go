package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"tetra_language/tools/internal/releasefixture"
)

func TestCSE3001CaptureContractV12BindsReceiptSealReadback(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v12")
	raw := captureContractV12RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV12(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V12 {
		t.Fatal("C12 constant projection marker drifted")
	}
	if err := ValidateCaptureRuntimeInputDigestsV12(
		contract,
		runtimeInputBytesV8FromV6(inputs, currentExecutable),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCaptureContractV11(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C12 contract accepted by C11 parser: %v", err)
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"record bytes": func(root map[string]any) {
			profile := root["receipt_seal_readback_record_profile"].(map[string]any)
			profile["record_bytes"] = float64(767)
		},
		"observation boundary": func(root map[string]any) {
			profile := root["receipt_seal_readback_record_profile"].(map[string]any)
			profile["observation_boundary"] = "AFTER_FIRST_CANDIDATE_PROC_OPEN"
		},
		"old adoption domain": func(root map[string]any) {
			profiles := root["digest_preimage_profiles"].(map[string]any)
			adoption := profiles["bootstrap_adopted_subset"].(map[string]any)
			adoption["adoption_domain"] = "tetra.control-seal.candidate-receipt-sink-adoption.v1\\u0000"
		},
		"old producer argv": func(root map[string]any) {
			argv := root["producer_argv"].([]any)
			argv[0] = "tetra-control-seal-capture-v11"
		},
		"old validator argv": func(root map[string]any) {
			argv := root["validator_argv"].([]any)
			argv[0] = "tetra-control-seal-verify-v11"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, value)
			mutate(mutated)
			if _, err := ParseCaptureContractV12(
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

func captureContractV12RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) []byte {
	t.Helper()
	schemaRaw, err := releasefixture.Read(
		"control-seal-capture-contract.v12.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	digests := runtimeInputDigestStringsV6(inputs)
	for name, raw := range map[string][]byte{
		"attempt_binding_sha256":              []byte("attempt"),
		"execution_generation_id":             []byte("generation"),
		"head_commit":                         []byte("head"),
		"source_tree_sha256":                  []byte("source-tree"),
		"capture_producer_binding_sha256":     currentExecutable,
		"validator_executable_binding_sha256": []byte("validator-executable"),
		"controller_identity_sha256":          []byte("controller-identity-v12"),
		"receipt_sink_policy_sha256":          []byte("receipt-sink-policy-v12"),
		"capture_ready_callsite_sha256":       []byte("capture-ready-callsite-v12"),
	} {
		digests[name] = hexDigestV6(raw)
	}
	seed := sha256.Sum256([]byte("tetra trace authority runtime-input test key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	var publicKey [ed25519.PublicKeySize]byte
	copy(publicKey[:], privateKey[ed25519.SeedSize:])
	keyID := TraceAuthorityKeyIDV1(publicKey)
	value := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		property := schema.Properties[name]
		if constant, ok := property["const"]; ok {
			value[name] = constant
			continue
		}
		switch name {
		case "delegated_proc_fd_table":
			value[name] = delegatedProcFDTableV6Fixture()
		case "trace_authority_public_key_ed25519_hex":
			value[name] = hex.EncodeToString(publicKey[:])
		case "trace_authority_key_id_sha256":
			value[name] = hex.EncodeToString(keyID[:])
		default:
			if digest, ok := digests[name]; ok {
				value[name] = digest
			} else {
				value[name] = hexDigestV6([]byte("fixture:" + name))
			}
		}
	}
	return canonicalJSONV6(t, value)
}
