package release_gate_wiring

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/internal/gatecontract"
)

func repoRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("repo root %s missing go.mod: %v", root, err)
	}
	return root
}

func loadSurfaceReleaseContract(t *testing.T, root string) gatecontract.Contract {
	t.Helper()
	contractPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"contracts",
		"surface-release-v1.json",
	)
	contract, err := gatecontract.Load(contractPath)
	if err != nil {
		t.Fatalf("load Surface release contract: %v", err)
	}
	return contract
}

func requiredReportPaths(contract gatecontract.Contract) []string {
	paths := make([]string, 0, len(contract.RequiredReports))
	for _, report := range contract.RequiredReports {
		paths = append(paths, report.Path)
	}
	return paths
}

func ciArtifactPaths(t *testing.T, contract gatecontract.Contract) []string {
	t.Helper()
	paths := make([]string, 0, len(contract.CIArtifacts))
	for _, artifact := range contract.CIArtifacts {
		if !artifact.Required {
			t.Fatalf(
				"Surface release contract ci_artifacts entry %q must be required",
				artifact.Path,
			)
		}
		paths = append(paths, artifact.Path)
	}
	return paths
}

func parseBashStringArray(t *testing.T, script, name string) []string {
	t.Helper()
	start := name + "=("
	inArray := false
	var values []string
	for lineNo, line := range strings.Split(script, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inArray {
			if trimmed == start {
				inArray = true
			}
			continue
		}
		if trimmed == ")" {
			return values
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		value, err := strconv.Unquote(trimmed)
		if err != nil {
			t.Fatalf("parse %s entry on line %d: %v", name, lineNo+1, err)
		}
		values = append(values, value)
	}
	if !inArray {
		t.Fatalf("missing bash array %s", name)
	}
	t.Fatalf("bash array %s is not closed", name)
	return nil
}

func assertEqualOrderedStrings(t *testing.T, got, want []string, label string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf(
			"%s length = %d, want %d\ngot:  %q\nwant: %q",
			label,
			len(got),
			len(want),
			got,
			want,
		)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf(
				"%s[%d] = %q, want %q\ngot:  %q\nwant: %q",
				label,
				i,
				got[i],
				want[i],
				got,
				want,
			)
		}
	}
}

func assertSurfaceReleaseContractValidators(
	t *testing.T,
	gate string,
	contract gatecontract.Contract,
	ids ...string,
) {
	t.Helper()
	validators := surfaceReleaseValidatorsByID(t, contract)
	for _, id := range ids {
		validator, ok := validators[id]
		if !ok {
			t.Fatalf("Surface release contract missing validator %q", id)
		}
		command := surfaceReleaseGateCommandFromContract(validator.Command)
		if !strings.Contains(gate, command) {
			t.Fatalf(
				"Surface final release gate missing command for contract validator %q: %q",
				id,
				command,
			)
		}
	}
}

func surfaceReleaseValidatorsByID(
	t *testing.T,
	contract gatecontract.Contract,
) map[string]gatecontract.Validator {
	t.Helper()
	validators := make(map[string]gatecontract.Validator, len(contract.Validators))
	for _, validator := range contract.Validators {
		if validator.ID == "" {
			t.Fatalf("Surface release contract contains validator with empty id")
		}
		if _, exists := validators[validator.ID]; exists {
			t.Fatalf("Surface release contract contains duplicate validator %q", validator.ID)
		}
		validators[validator.ID] = validator
	}
	return validators
}

func surfaceReleaseGateCommandFromContract(command string) string {
	command = strings.ReplaceAll(command, "$REPORT_DIR", "$report_dir")
	command = strings.ReplaceAll(command, "$REPO_ROOT", "$repo_root")
	return command
}

func assertOrderedFragments(t *testing.T, text string, fragments ...string) {
	t.Helper()
	last := -1
	for _, fragment := range fragments {
		idx := strings.Index(text, fragment)
		if idx < 0 {
			t.Fatalf("missing ordered fragment %q", fragment)
		}
		if idx < last {
			t.Fatalf("fragment %q appears out of order", fragment)
		}
		last = idx
	}
}

func normalizeShellContractText(text string) string {
	var out []string
	var current string
	for _, line := range strings.Split(text, "\n") {
		trimmedRight := strings.TrimRight(line, " \t")
		continued := strings.HasSuffix(trimmedRight, "\\")
		if continued {
			trimmedRight = strings.TrimRight(strings.TrimSuffix(trimmedRight, "\\"), " \t")
		}
		part := strings.TrimSpace(trimmedRight)
		if current == "" {
			current = part
		} else if part != "" {
			current += " " + part
		}
		if !continued {
			out = append(out, current)
			current = ""
		}
	}
	if current != "" {
		out = append(out, current)
	}
	normalized := strings.Join(out, "\n")
	normalized = strings.ReplaceAll(normalized, `>"$`, `> "$`)
	normalized = strings.ReplaceAll(normalized, `> "$`, `> "$`)
	return normalized
}
