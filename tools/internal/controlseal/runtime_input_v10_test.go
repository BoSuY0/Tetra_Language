package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"tetra_language/tools/internal/releasefixture"
)

func TestCSE3001CaptureContractV10BindsCausalBootstrapReservation(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v10")
	raw := captureContractV10RuntimeFixture(t, inputs, currentExecutable)
	contract, err := ParseCaptureContractV10(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.constantProjectionSHA256 != captureContractConstantProjectionSHA256V10 {
		t.Fatal("C10 constant projection marker drifted")
	}
	if _, err := ParseCaptureContractV9(raw); FailureCode(err) != "CSE3001" {
		t.Fatalf("C10 contract accepted by C9 parser: %v", err)
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"future PREPARE observation": func(root map[string]any) {
			profiles := root["digest_preimage_profiles"].(map[string]any)
			adopted := profiles["bootstrap_adopted_subset"].(map[string]any)
			preimage := adopted["reservation_preimage"].([]any)
			adopted["reservation_preimage"] = append(
				preimage, "PRE_DUP3_EBADF_I32LE",
			)
		},
		"missing receipt readback": func(root map[string]any) {
			profiles := root["digest_preimage_profiles"].(map[string]any)
			adopted := profiles["bootstrap_adopted_subset"].(map[string]any)
			preimage := adopted["adoption_preimage"].([]any)
			filtered := make([]any, 0, len(preimage)-1)
			for _, field := range preimage {
				if field != "RECEIPT_SEAL_READBACK_SHA32" {
					filtered = append(filtered, field)
				}
			}
			adopted["adoption_preimage"] = filtered
		},
		"old reservation domain": func(root map[string]any) {
			profiles := root["digest_preimage_profiles"].(map[string]any)
			adopted := profiles["bootstrap_adopted_subset"].(map[string]any)
			adopted["reservation_domain"] =
				"tetra.control-seal.candidate-private-sink-reservation.v1\x00"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONMapV8(t, value)
			mutate(mutated)
			if _, err := ParseCaptureContractV10(
				canonicalJSONV6(t, mutated),
			); FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

func captureContractV10RuntimeFixture(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
) []byte {
	t.Helper()
	schemaRaw, err := releasefixture.Read(
		"control-seal-capture-contract.v10.schema.json",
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
		"controller_identity_sha256":          []byte("controller-identity-v10"),
		"receipt_sink_policy_sha256":          []byte("receipt-sink-policy-v10"),
		"capture_ready_callsite_sha256":       []byte("capture-ready-callsite-v10"),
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
