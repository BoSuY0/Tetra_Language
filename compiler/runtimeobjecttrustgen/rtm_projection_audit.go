package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"tetra_language/internal/strictjson"
)

// AuditStandaloneStaticRepositoryInputsV3 verifies every repository row. The
// two projection rows additionally require the complete current V1 binding.
// Module and source-view checks remain the responsibility of their validators.
func AuditStandaloneStaticRepositoryInputsV3(root string, raw []byte) (int, error) {
	var document map[string]json.RawMessage
	if err := strictjson.Decode(raw, &document, strictjson.DefaultLimits()); err != nil {
		return 0, err
	}
	canonical, err := strictjson.Canonicalize(raw)
	if err != nil || !bytes.Equal(canonical, raw) {
		return 0, fmt.Errorf("RTM projection V3: inventory is not canonical JSON")
	}
	schema, err := decodeRTMProjectionAuditSchemaV4(document["schema"])
	if err != nil ||
		schema != "tetra.runtime-object-trust-manifest.standalone-static.v2" {
		return 0, fmt.Errorf("RTM projection V3: inventory schema changed")
	}
	var records []struct {
		Path   string `json:"path"`
		Class  string `json:"class"`
		Kind   uint16 `json:"kind"`
		Bytes  uint64 `json:"bytes"`
		SHA256 string `json:"sha256"`
	}
	if err := strictjson.Decode(document["inputs"], &records, strictjson.DefaultLimits()); err != nil {
		return 0, err
	}
	if len(records) == 0 || len(records) > 8192 {
		return 0, fmt.Errorf("RTM projection V3: input count changed")
	}
	count, previous := 0, ""
	projectedRows := make(map[string]bool)
	for _, input := range records {
		if input.Path == "" || previous >= input.Path {
			return 0, fmt.Errorf("RTM projection V3: input path/order changed")
		}
		previous = input.Path
		selected := input.Path == rtmLinuxSourceV3 || input.Path == rtmDenialSourceV3
		if selected || input.Kind == RTMV1ProjectionKindV3 {
			if input.Class != "Repository" || !selected || input.Kind != RTMV1ProjectionKindV3 {
				return 0, fmt.Errorf("RTM projection V3: projection path/class/kind changed")
			}
		}
		if input.Class != "Repository" {
			continue
		}
		if !strings.HasPrefix(input.Path, "repo/") {
			return 0, fmt.Errorf("RTM projection V3: repository identity changed")
		}
		if selected != (input.Kind == RTMV1ProjectionKindV3) {
			return 0, fmt.Errorf("RTM projection V3: projection path/kind changed")
		}
		switch input.Kind {
		case 1, 2, 3, 4, 5, 6, RTMV1ProjectionKindV3:
		default:
			return 0, fmt.Errorf("RTM projection V3: unknown repository kind")
		}
		optional := input.Kind == 5 && input.Bytes == 0 &&
			input.SHA256 == "sha256:"+strings.Repeat("0", 64)
		record, err := standaloneStaticReadFileV2(root, input.Path[5:], input.Path,
			input.Kind, optional)
		if err != nil || record.Bytes != input.Bytes {
			return 0, fmt.Errorf("RTM projection V3: input extent changed: %s: %v", input.Path, err)
		}
		if selected {
			source, err := readProjectedSourceV3(root, input.Path)
			if err != nil {
				return 0, err
			}
			record.Digest = sha256.Sum256(source)
			projectedRows[input.Path] = true
		}
		if prefixedDigestV1(record.Digest) != input.SHA256 {
			return 0, fmt.Errorf("RTM projection V3: input digest changed: %s", input.Path)
		}
		count++
	}
	if len(projectedRows) != 2 {
		return 0, fmt.Errorf("RTM projection V3: both projection rows required")
	}
	if err := ValidateRTMV1GeneratedBindingV3(root); err != nil {
		return 0, err
	}
	return count, nil
}
