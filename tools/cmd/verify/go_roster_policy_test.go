//go:build linux

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

func TestGoEnumerationPolicyForms(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	script, err := os.ReadFile(filepath.Join(root, fullRepoGate))
	if err != nil {
		t.Fatal(err)
	}
	if approved := os.Getenv("TETRA_GO_ENUMERATION_APPROVED_COMMIT"); approved != "" {
		committed, err := gitRead(t.Context(), root, nil, "show", approved+":"+fullRepoGate)
		if err != nil || !bytes.Equal(committed, script) {
			t.Fatalf("working runner differs from approved commit %s: %v", approved, err)
		}
		script = committed
		var out, diagnostic bytes.Buffer
		args := []string{"--approved", approved, "--head", approved, "--attempt", "swo71-static",
			"--nested"}
		if rc := planFull(root, args, &out, &diagnostic); rc != 0 {
			t.Fatalf("approved commit could not be planned read-only: exit %d: %s", rc, &diagnostic)
		}
		var plan testallplan.NestedPlan
		if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
			t.Fatal(err)
		}
		pending := 0
		for _, family := range plan.NestedInventory.Families {
			if family.ID == testallplan.GoRosterFamily {
				t.Fatal("recognizing a policy must not attach a Go roster")
			}
			pending += len(family.Pending)
		}
		if pending != 0 ||
			!slices.Contains(plan.NestedInventory.Unresolved, testallplan.GoRosterTopLevelGap) {
			t.Fatalf("approved plan hid pending or unresolved work: %+v", plan.NestedInventory)
		}
		t.Logf("read-only plan at %s: %d pending; %s", approved, pending,
			testallplan.GoRosterTopLevelGap)
	}
	patterns := []string{"./...", "./compiler/...", "./cli/...", "./tools/..."}
	for _, tc := range []struct {
		name   string
		script []byte
	}{
		{"legacy", []byte(enumerationFixturePolicy)},
		{"observed", script},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := goEnumerationPatterns(tc.script)
			if err != nil || !slices.Equal(got, patterns) {
				t.Fatalf("recognize %s policy: %v, %v", tc.name, got, err)
			}
		})
	}
	for _, tc := range []struct{ name, before, after string }{
		{"different environment", "GOAMD64=v1\n", "GOAMD64=v3\n"},
		{"sharded guard", `"${TETRA_GO_SHARDS:-0}" != "1"`, `"${TETRA_GO_SHARDS:-0}" == "1"`},
		{"unbound policy prefix", "\n    python3 -B scripts/ci/authority_lock_seed.py\n",
			"\n    python3 -B scripts/ci/authority_lock_seed.py\n    echo decoy\n"},
		{"different enabling guard", "if [[ -n \"$nested_tool\" ]] &&\n",
			"if [[ -n \"$nested_tool\" ]] ||\n"},
		{"different enabling capture", "capture-test-all nested-go-enabled",
			"capture-test-all nested-go"},
		{"different capture root", `nested-go-enabled "$nested_report"; then`,
			`nested-go-enabled "$nested_scratch"; then`},
		{"sharder instead of observer", "\n        run_observed_canonical_go\n",
			"\n        go run ./tools/cmd/go-shard\n"},
		{"different dispatch fallback",
			"\n          -p=4 \"${test_count[@]}\" -timeout=45m",
			"\n          -p=2 \"${test_count[@]}\" -timeout=45m"},
		{"non-reporting fallback flag", "go_output+=(-json)", "go_output+=(-race)"},
		{"cached captured fallback", "\n  fresh=1\nelse\n", "\n  fresh=0\nelse\n"},
		{"different scratch handoff", `nested_scratch="${TETRA_TEST_ALL_NESTED_SCRATCH:-}"`,
			`nested_scratch="${TETRA_TEST_ALL_NESTED_REPORT:-}"`},
		{"wrong observation sink", `local sink="$nested_scratch/canonical-go"`,
			`local sink="$nested_report/canonical-go"`},
		{"wrong stdout path", `{fd}>"$sink/stdout.jsonl"`, `{fd}>"$sink/other.jsonl"`},
		{"suppressed pending capture", "observe_nested nested-go-unresolved sink-unavailable",
			"observe_nested nested-go-unresolved sharded"},
		{"different sink fallback",
			"\n    go test ./... ./compiler/... ./cli/... ./tools/... -p=4",
			"\n    go test ./... ./compiler/... ./cli/... ./tools/... -p=2"},
		{"missing observed json flag", "local argv=(go test -json ./...",
			"local argv=(go test ./..."},
		{"extra observed flag", "local argv=(go test -json ./...",
			"local argv=(go test -json -race ./..."},
		{"different observed patterns", "local argv=(go test -json ./... ./compiler/... ./cli/...",
			"local argv=(go test -json ./... ./cli/... ./compiler/..."},
		{"different observed timeout", "\n    -p=4 -count=1 -timeout=45m)\n",
			"\n    -p=4 -count=1 -timeout=5m)\n"},
		{"wrong environment path", `GOWORK >"$sink/environment.tmp"`,
			`GOWORK >"$nested_report/environment.tmp"`},
		{"wrong captured argv", `observe_nested nested-go "$code" "${argv[@]}"`,
			`observe_nested nested-go 0 "${argv[@]}"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := strings.Replace(string(script), tc.before, tc.after, 1)
			if changed == string(script) {
				t.Fatalf("control did not alter the committed form: %q", tc.before)
			}
			if got, err := goEnumerationPatterns([]byte(changed)); err == nil || got != nil {
				t.Fatalf("unsupported runtime form admitted: %v, %v", got, err)
			}
		})
	}
	t.Run("legacy sharded command under the unsharded guard", func(t *testing.T) {
		changed := strings.Replace(enumerationFixturePolicy, "go test ./...",
			"go run ./tools/cmd/go-shard ./...", 1)
		if got, err := goEnumerationPatterns([]byte(changed)); err == nil || got != nil {
			t.Fatalf("sharded runtime form admitted: %v, %v", got, err)
		}
	})
}
