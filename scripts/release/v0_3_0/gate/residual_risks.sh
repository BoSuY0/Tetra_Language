#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v0_3_0/gate/residual_risks.sh

check_residual_risks() {
  local source_path="${TETRA_RESIDUAL_RISKS_JSON:-}"
  if [[ -n "$source_path" ]]; then
    if [[ ! -f "$source_path" ]]; then
      echo "release_v0_3_0_gate: residual-risks.json source missing: $source_path" >&2
      return 1
    fi
    cp -- "$source_path" "$residual_risks_json" || return
  else
    cat > "$residual_risks_json" << EOF
{
  "schema": "tetra.release.residual-risks.v1",
  "release_version": "$release_version",
  "artifact": "residual-risks.json",
  "risks": []
}
EOF
  fi

  if [[ ! -s "$residual_risks_json" ]]; then
    echo "release_v0_3_0_gate: residual-risks.json is empty" >&2
    return 1
  fi

  local validator_go="$tmp_dir/validate_residual_risks.go"
  cat > "$validator_go" << 'GO'
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

const residualRiskPrefix = "release_v0_3_0_gate: residual-risks.json "

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "release_v0_3_0_gate: residual-risks.json validator usage error")
		os.Exit(2)
	}

	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "release_v0_3_0_gate: residual-risks.json read failed: %v\n", err)
		os.Exit(1)
	}

	var root map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&root); err != nil {
		fmt.Fprintf(os.Stderr, "release_v0_3_0_gate: residual-risks.json malformed JSON: %v\n", err)
		os.Exit(1)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		fmt.Fprintln(os.Stderr, "release_v0_3_0_gate: residual-risks.json malformed JSON: trailing data")
		os.Exit(1)
	}
	if root == nil {
		fmt.Fprintln(
			os.Stderr,
			residualRiskPrefix+"invalid JSON structure: top-level object required",
		)
		os.Exit(1)
	}

	var schema string
	if rawSchema, ok := root["schema"]; !ok {
		fmt.Fprintln(
			os.Stderr,
			residualRiskPrefix+"missing schema tetra.release.residual-risks.v1",
		)
		os.Exit(1)
	} else if err := json.Unmarshal(rawSchema, &schema); err != nil ||
		schema != "tetra.release.residual-risks.v1" {
		fmt.Fprintln(
			os.Stderr,
			residualRiskPrefix+"missing schema tetra.release.residual-risks.v1",
		)
		os.Exit(1)
	}

	expectedReleaseVersion := os.Args[2]
	var releaseVersion string
	if rawReleaseVersion, ok := root["release_version"]; !ok {
		fmt.Fprintf(
			os.Stderr,
			residualRiskPrefix+"missing release_version %s\n",
			expectedReleaseVersion,
		)
		os.Exit(1)
	} else if err := json.Unmarshal(rawReleaseVersion, &releaseVersion); err != nil ||
		releaseVersion != expectedReleaseVersion {
		fmt.Fprintf(
			os.Stderr,
			residualRiskPrefix+"release_version must be %s, got %q\n",
			expectedReleaseVersion,
			releaseVersion,
		)
		os.Exit(1)
	}

	rawRisks, ok := root["risks"]
	if !ok {
		fmt.Fprintln(os.Stderr, "release_v0_3_0_gate: residual-risks.json missing risks array")
		os.Exit(1)
	}
	if trimmedRisks := bytes.TrimSpace(rawRisks); len(trimmedRisks) == 0 || trimmedRisks[0] != '[' {
		fmt.Fprintln(
			os.Stderr,
			residualRiskPrefix+"invalid JSON structure: risks array required",
		)
		os.Exit(1)
	}
	var risks []json.RawMessage
	if err := json.Unmarshal(rawRisks, &risks); err != nil {
		fmt.Fprintln(
			os.Stderr,
			residualRiskPrefix+"invalid JSON structure: risks array required",
		)
		os.Exit(1)
	}

	failed := false
	for idx, rawRisk := range risks {
		var risk map[string]json.RawMessage
		if err := json.Unmarshal(rawRisk, &risk); err != nil || risk == nil {
			fmt.Fprintf(
				os.Stderr,
				residualRiskPrefix+"malformed risk object at index %d\n",
				idx,
			)
			failed = true
			continue
		}

		id := optionalString(risk, "id")
		if id == "" {
			id = fmt.Sprintf("<index %d>", idx)
		}

		for _, field := range []string{"id", "severity", "owner", "status"} {
			if _, ok := risk[field]; !ok {
				fmt.Fprintf(
					os.Stderr,
					residualRiskPrefix+"risk %s missing required field %s\n",
					id,
					field,
				)
				failed = true
				continue
			}
			if _, ok := requiredString(risk, field, id); !ok {
				failed = true
			}
		}

		severity, ok := requiredString(risk, "severity", id)
		if !ok {
			failed = true
			continue
		}
		severity = strings.ToLower(strings.TrimSpace(severity))
		if severity == "" {
			fmt.Fprintf(os.Stderr, "release_v0_3_0_gate: residual-risks.json risk %s missing severity\n", id)
			failed = true
			continue
		}
		if !knownSeverity(severity) {
			fmt.Fprintf(
				os.Stderr,
				residualRiskPrefix+"risk %s has unknown severity %s\n",
				id,
				severity,
			)
			failed = true
			continue
		}

		owner := optionalString(risk, "owner")
		status := optionalString(risk, "status")
		requiresKnownOwner := severity == "high" ||
			severity == "medium" ||
			severity == "critical"
		if requiresKnownOwner && (missingOrUnknown(owner) || missingOrUnknown(status)) {
			fmt.Fprintf(
				os.Stderr,
				residualRiskPrefix+
					"%s residual risk %s requires known status and owner "+
					"(owner=%s, status=%s)\n",
				severity,
				id,
				owner,
				status,
			)
			failed = true
		}
	}

	if failed {
		os.Exit(1)
	}
}

func optionalString(risk map[string]json.RawMessage, field string) string {
	value, ok := risk[field]
	if !ok {
		return ""
	}
	var out string
	if err := json.Unmarshal(value, &out); err != nil {
		return ""
	}
	return out
}

func requiredString(risk map[string]json.RawMessage, field, id string) (string, bool) {
	value, ok := risk[field]
	if !ok {
		return "", false
	}
	var out string
	if err := json.Unmarshal(value, &out); err != nil {
		fmt.Fprintf(
			os.Stderr,
			residualRiskPrefix+"risk %s field %s must be a string\n",
			id,
			field,
		)
		return "", false
	}
	return out, true
}

func knownSeverity(severity string) bool {
	switch severity {
	case "none", "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

func missingOrUnknown(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "unknown", "unowned", "todo", "tbd":
		return true
	default:
		return false
	}
}
GO
  go run "$validator_go" "$residual_risks_json" "$release_version"
}
