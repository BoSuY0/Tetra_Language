package callabi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/internal/strictjson"
)

// DecodeLinuxX64CallABIV3 validates an untrusted serialized contract before a
// consumer may select code. Whitespace and object-key order are immaterial;
// exact field names, field presence, nested values, schema and digests are not.
func DecodeLinuxX64CallABIV3(raw []byte) (LinuxX64CallABIV3, error) {
	var wire any
	limits := strictjson.DefaultLimits()
	limits.MaxArrayItems = LinuxX64PhysicalResultSlotLimitV2
	limits.MaxObjectKeys = 32 // The largest object is the top-level contract.
	limits.MaxDepth = 16
	if err := strictjson.DecodeUseNumber(raw, &wire, limits); err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf("callabi: linux-x64 v3 JSON: %w", err)
	}
	if err := validateLinuxX64CallABIWireArraysV3(wire); err != nil {
		return LinuxX64CallABIV3{}, err
	}
	var abi LinuxX64CallABIV3
	if err := json.Unmarshal(raw, &abi); err != nil {
		return LinuxX64CallABIV3{}, fmt.Errorf("callabi: linux-x64 v3 fields: %w", err)
	}
	if err := ValidateLinuxX64CallABIV3(abi); err != nil {
		return LinuxX64CallABIV3{}, err
	}
	canonical, err := json.Marshal(abi)
	if err != nil {
		return LinuxX64CallABIV3{}, err
	}
	var expected any
	decoder := json.NewDecoder(bytes.NewReader(canonical))
	decoder.UseNumber()
	if err := decoder.Decode(&expected); err != nil {
		return LinuxX64CallABIV3{}, err
	}
	// encoding/json accepts case aliases, unknown keys and missing zero-valued
	// fields. Compare the complete decoded tree to close those alternatives.
	if !reflect.DeepEqual(wire, expected) {
		return LinuxX64CallABIV3{}, fmt.Errorf("callabi: linux-x64 v3 JSON fields are not canonical")
	}
	return abi, nil
}

func validateLinuxX64CallABIWireArraysV3(wire any) error {
	root, ok := wire.(map[string]any)
	if !ok {
		return fmt.Errorf("callabi: linux-x64 v3 JSON must be an object")
	}
	// Reject aliases before typed decoding can allocate their corresponding
	// arrays. Derive the exact key set from the same struct used for encoding.
	typeOfABI := reflect.TypeOf(LinuxX64CallABIV3{})
	keys := make(map[string]bool, typeOfABI.NumField())
	for index := 0; index < typeOfABI.NumField(); index++ {
		key, _, _ := strings.Cut(typeOfABI.Field(index).Tag.Get("json"), ",")
		keys[key] = true
	}
	for key := range root {
		if !keys[key] {
			return fmt.Errorf("callabi: linux-x64 v3 unknown JSON field %q", key)
		}
	}
	for _, field := range []struct {
		name  string
		limit int
	}{
		{"param_layouts", LinuxX64SourceParamLimitV2},
		{"param_token_slots", OwnerTokenLaneLimitV1},
		{"result_slots", LinuxX64PhysicalResultSlotLimitV2},
	} {
		if array, ok := root[field.name].([]any); ok && len(array) > field.limit {
			return fmt.Errorf("callabi: linux-x64 v3 JSON %s exceeds slot limit", field.name)
		}
	}
	if owners, ok := root["owner_tokens"].(map[string]any); ok {
		for key, value := range owners {
			if key != "schema" && key != "lanes" && key != "digest" {
				return fmt.Errorf("callabi: linux-x64 v3 unknown owner-token field %q", key)
			}
			if key == "lanes" {
				if array, ok := value.([]any); ok && len(array) > OwnerTokenLaneLimitV1 {
					return fmt.Errorf("callabi: linux-x64 v3 JSON owner lanes exceed slot limit")
				}
			}
		}
	}
	return nil
}
