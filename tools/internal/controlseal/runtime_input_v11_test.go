package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"tetra_language/tools/internal/releasefixture"
)

func TestCSE3001CaptureContractV11BindsBootstrapResourceMaterialization(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v11")
	raw := captureContractV11RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV11(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V11 {
		t.Fatal("C11 constant projection marker drifted")
	}
	if err := ValidateCaptureRuntimeInputDigestsV11(
		contract,
		runtimeInputBytesV8FromV6(inputs, currentExecutable),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseCaptureContractV10(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C11 contract accepted by C10 parser: %v", err)
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"raw object count": func(root map[string]any) {
			profile := root["bootstrap_resource_materialization_profile"].(map[string]any)
			profile["raw_object_count"] = float64(7)
		},
		"creation boundary": func(root map[string]any) {
			profile := root["bootstrap_resource_materialization_profile"].(map[string]any)
			profile["creation_boundary"] = "BEFORE_CAPTURE_READY_ACCEPTED_SEND"
		},
		"old producer argv": func(root map[string]any) {
			argv := root["producer_argv"].([]any)
			argv[0] = "tetra-control-seal-capture-v10"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, value)
			mutate(mutated)
			if _, err := ParseCaptureContractV11(
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

func captureContractV11RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) []byte {
	t.Helper()
	schemaRaw, err := releasefixture.Read(
		"control-seal-capture-contract.v11.schema.json",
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
		"controller_identity_sha256":          []byte("controller-identity-v11"),
		"receipt_sink_policy_sha256":          []byte("receipt-sink-policy-v11"),
		"capture_ready_callsite_sha256":       []byte("capture-ready-callsite-v11"),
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
