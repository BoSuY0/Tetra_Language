package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"tetra_language/tools/internal/releasefixture"
)

func TestCSE3001CaptureContractV14BindsCandidateSinkCallsites(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v14")
	raw := captureContractV14RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV14(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V14 {
		t.Fatal("C14 constant projection marker drifted")
	}
	if err := ValidateCaptureRuntimeInputDigestsV14(
		contract,
		runtimeInputBytesV8FromV6(inputs, currentExecutable),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCaptureContractV13(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C14 contract accepted by C13 parser: %v", err)
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"digest domain": func(root map[string]any) {
			profile := root["candidate_sink_callsite_binding_profile"].(map[string]any)
			profile["digest_domain"] = "tetra.control-seal.candidate-sink-callsite.v0\\u0000"
		},
		"operation ordinal": func(root map[string]any) {
			profile := root["candidate_sink_callsite_binding_profile"].(map[string]any)
			rows := profile["callsites"].([]any)
			rows[1].(map[string]any)["operation_ordinal_u32"] = float64(0)
		},
		"shared manifest callsite": func(root map[string]any) {
			profile := root["candidate_sink_callsite_binding_profile"].(map[string]any)
			rows := profile["callsites"].([]any)
			rows[1].(map[string]any)["manifest_callsite_id"] = "C5_ADOPTION_TUPLES_01"
		},
		"syscall number": func(root map[string]any) {
			profile := root["candidate_sink_callsite_binding_profile"].(map[string]any)
			rows := profile["callsites"].([]any)
			rows[2].(map[string]any)["syscall_nr_u32"] = float64(72)
		},
		"producer resolved row": func(root map[string]any) {
			profile := root["candidate_sink_callsite_binding_profile"].(map[string]any)
			profile["resolved_row_source"] = "PRODUCER_SUPPLIED"
		},
		"old producer argv": func(root map[string]any) {
			argv := root["producer_argv"].([]any)
			argv[0] = "tetra-control-seal-capture-v13"
		},
		"old validator argv": func(root map[string]any) {
			argv := root["validator_argv"].([]any)
			argv[0] = "tetra-control-seal-verify-v13"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, value)
			mutate(mutated)
			if _, err := ParseCaptureContractV14(
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

func captureContractV14RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) []byte {
	t.Helper()
	schemaRaw, err := releasefixture.Read(
		"control-seal-capture-contract.v14.schema.json",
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
		"controller_identity_sha256":          []byte("controller-identity-v14"),
		"receipt_sink_policy_sha256":          []byte("receipt-sink-policy-v14"),
		"capture_ready_callsite_sha256":       []byte("capture-ready-callsite-v14"),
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
