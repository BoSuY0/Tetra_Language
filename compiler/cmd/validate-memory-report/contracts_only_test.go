package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func memrtContractsRepositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller() failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

// memrtContractsFixtureRoot copies every declared V1-023A output from the
// repository into a private root so tests can drift files without touching
// the checkout.
func memrtContractsFixtureRoot(t *testing.T) string {
	t.Helper()
	source := memrtContractsRepositoryRoot(t)
	root := t.TempDir()
	for _, locator := range memrtContractExpectedLocators() {
		data, err := os.ReadFile(filepath.Join(source, filepath.FromSlash(locator)))
		if err != nil {
			t.Fatalf("read %s: %v", locator, err)
		}
		target := filepath.Join(root, filepath.FromSlash(locator))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func memrtContractsFixtureOutputs(t *testing.T, root string) []map[string]any {
	t.Helper()
	outputs := make([]map[string]any, 0, 12)
	for _, locator := range memrtContractExpectedLocators() {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(locator)))
		if err != nil {
			t.Fatalf("read %s: %v", locator, err)
		}
		digest := sha256.Sum256(data)
		outputs = append(outputs, map[string]any{
			"locator":   locator,
			"kind":      "FILE",
			"bytes_u64": strconv.Itoa(len(data)),
			"sha256":    hex.EncodeToString(digest[:]),
		})
	}
	return outputs
}

func memrtContractsSeal(t *testing.T, document map[string]any) []byte {
	t.Helper()
	document["envelope_root_sha256"] = strings.Repeat("0", 64)
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := memrtCanonicalJSON(encoded, memrtContractsMaxEnvelopeBytes)
	if err != nil {
		t.Fatal(err)
	}
	root := sha256.Sum256(append([]byte(memrtContractsEnvelopeRootDomain), canonical...))
	document["envelope_root_sha256"] = hex.EncodeToString(root[:])
	encoded, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err = memrtCanonicalJSON(encoded, memrtContractsMaxEnvelopeBytes)
	if err != nil {
		t.Fatal(err)
	}
	return append(canonical, '\n')
}

func memrtContractsFixtureEnvelope(
	t *testing.T,
	root string,
	mutate func(document map[string]any),
) string {
	t.Helper()
	binding := []map[string]any{{"id": "fixture", "sha256": strings.Repeat("1", 64)}}
	document := map[string]any{
		"schema":                   memrtContractsEnvelopeSchema,
		"task_id":                  "V1-023A",
		"run_id":                   "fixture-run",
		"source_commit":            strings.Repeat("a", 40),
		"source_tree_sha256":       strings.Repeat("b", 64),
		"source_worktree_clean":    true,
		"scoped_input_root_sha256": strings.Repeat("c", 64),
		"producer_identity":        "validate-memory-report-test",
		"argv":                     []string{"fixture"},
		"environment_bindings":     binding,
		"decision_bindings":        binding,
		"abi_bindings":             binding,
		"schema_bindings":          binding,
		"toolchain_bindings":       binding,
		"profile_bindings":         binding,
		"outputs":                  memrtContractsFixtureOutputs(t, root),
		"parent_evidence_sha256":   []string{},
		"raw_evidence_root_sha256": strings.Repeat("d", 64),
		"verdict":                  "PASS",
		"nonclaims":                []string{"fixture envelope proves nothing about a release"},
	}
	if mutate != nil {
		mutate(document)
	}
	path := filepath.Join(t.TempDir(), "memrt-v2-contracts.json")
	if err := os.WriteFile(path, memrtContractsSeal(t, document), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func memrtContractsRewriteFixtureFile(
	t *testing.T,
	root string,
	locator string,
	edit func([]byte) []byte,
) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(locator))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := edit(data)
	if string(edited) == string(data) {
		t.Fatalf("edit of %s changed nothing", locator)
	}
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestMemrtContractExpectedLocatorsAreClosedAndSorted(t *testing.T) {
	locators := memrtContractExpectedLocators()
	if len(locators) != 12 {
		t.Fatalf("expected locators = %d, want 12: %v", len(locators), locators)
	}
	seen := map[string]bool{}
	for index, locator := range locators {
		if index > 0 && locators[index-1] >= locator {
			t.Fatalf("locators are not sorted at %q", locator)
		}
		if seen[locator] {
			t.Fatalf("duplicate locator %q", locator)
		}
		seen[locator] = true
	}
	for _, leaf := range runtimeabi.MemrtSuccessorContractLeavesV3() {
		if leaf.ProjectionFile != "" && !seen[memrtContractProjectionDir+leaf.ProjectionFile] {
			t.Fatalf("projection %q is not an expected locator", leaf.ProjectionFile)
		}
	}
	if !seen[memrtContractGeneratedGoLocator] || !seen[memrtContractTLSControlLocator] {
		t.Fatal("generated table or TLS control locator is missing")
	}
}

func TestValidateMemrtContractsEnvelopeAcceptsCheckoutProducts(t *testing.T) {
	root := memrtContractsRepositoryRoot(t)
	envelope := memrtContractsFixtureEnvelope(t, root, nil)
	count, err := validateMemrtContractsEnvelope(root, envelope)
	if err != nil {
		t.Fatalf("validateMemrtContractsEnvelope: %v", err)
	}
	if count != 12 {
		t.Fatalf("validated %d outputs, want 12", count)
	}
	withoutLF := memrtContractsFixtureEnvelope(t, root, nil)
	raw, err := os.ReadFile(withoutLF)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(withoutLF, raw[:len(raw)-1], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := validateMemrtContractsEnvelope(root, withoutLF); err != nil {
		t.Fatalf("envelope without trailing LF: %v", err)
	}
}

func TestValidateMemrtContractsEnvelopeRejectsEnvelopeDrift(t *testing.T) {
	root := memrtContractsFixtureRoot(t)
	tests := []struct {
		name   string
		mutate func(document map[string]any)
		want   string
	}{
		{
			name:   "verdict",
			mutate: func(d map[string]any) { d["verdict"] = "REJECTED_FAIL_CLOSED" },
			want:   "verdict",
		},
		{
			name:   "dirty worktree",
			mutate: func(d map[string]any) { d["source_worktree_clean"] = false },
			want:   "source_worktree_clean",
		},
		{
			name:   "schema",
			mutate: func(d map[string]any) { d["schema"] = "tetra.release.evidence-envelope.v0" },
			want:   "schema",
		},
		{
			name: "missing output",
			mutate: func(d map[string]any) {
				outputs := d["outputs"].([]map[string]any)
				d["outputs"] = outputs[1:]
			},
			want: "is not declared",
		},
		{
			name: "extra output",
			mutate: func(d map[string]any) {
				outputs := d["outputs"].([]map[string]any)
				d["outputs"] = append(outputs, map[string]any{
					"locator":   "docs/contracts/memory/zz-extra.json",
					"kind":      "FILE",
					"bytes_u64": "1",
					"sha256":    strings.Repeat("0", 64),
				})
			},
			want: "not a declared V1-023A contract output",
		},
		{
			name: "unsorted outputs",
			mutate: func(d map[string]any) {
				outputs := d["outputs"].([]map[string]any)
				outputs[0], outputs[1] = outputs[1], outputs[0]
			},
			want: "locator-sorted",
		},
		{
			name: "wrong digest",
			mutate: func(d map[string]any) {
				d["outputs"].([]map[string]any)[0]["sha256"] = strings.Repeat("0", 64)
			},
			want: "sha256 is",
		},
		{
			name: "wrong size",
			mutate: func(d map[string]any) {
				d["outputs"].([]map[string]any)[0]["bytes_u64"] = "7"
			},
			want: "bytes_u64 is 7",
		},
		{
			name: "non-canonical size",
			mutate: func(d map[string]any) {
				output := d["outputs"].([]map[string]any)[0]
				output["bytes_u64"] = "0" + output["bytes_u64"].(string)
			},
			want: "canonical decimal",
		},
		{
			name: "tree output kind",
			mutate: func(d map[string]any) {
				d["outputs"].([]map[string]any)[0]["kind"] = "TREE"
			},
			want: "want FILE",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			envelope := memrtContractsFixtureEnvelope(t, root, test.mutate)
			_, err := validateMemrtContractsEnvelope(root, envelope)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestValidateMemrtContractsEnvelopeRejectsBrokenEnvelopeBytes(t *testing.T) {
	root := memrtContractsFixtureRoot(t)
	sealed := memrtContractsFixtureEnvelope(t, root, nil)
	raw, err := os.ReadFile(sealed)
	if err != nil {
		t.Fatal(err)
	}
	var pretty map[string]any
	if err := json.Unmarshal(raw, &pretty); err != nil {
		t.Fatal(err)
	}
	indented, err := json.MarshalIndent(pretty, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	stale := strings.Replace(string(raw), `"verdict":"PASS"`, `"verdict":"PASS"`, 1)
	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{name: "pretty printed", raw: indented, want: "canonical"},
		{name: "truncated", raw: raw[:len(raw)/2], want: "envelope"},
		{name: "empty", raw: nil, want: "envelope"},
		{
			name: "stale root",
			raw: []byte(strings.Replace(
				stale, `"envelope_root_sha256":"`, `"envelope_root_sha256":"0`, 1,
			)[:len(stale)]),
			want: "envelope",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "envelope.json")
			if err := os.WriteFile(path, test.raw, 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := validateMemrtContractsEnvelope(root, path)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	document["envelope_root_sha256"] = strings.Repeat("e", 64)
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := memrtCanonicalJSON(encoded, memrtContractsMaxEnvelopeBytes)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "wrong-root.json")
	if err := os.WriteFile(path, canonical, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = validateMemrtContractsEnvelope(root, path)
	if err == nil || !strings.Contains(err.Error(), "envelope_root_sha256 is") {
		t.Fatalf("wrong root error = %v", err)
	}
}

// TestValidateMemrtContractsEnvelopeRejectsProductDriftBehindConsistentEnvelope
// is the independence proof: an envelope that is internally consistent with
// drifted product bytes still fails because the compiled contract tables, not
// the envelope, decide what the products must contain.
func TestValidateMemrtContractsEnvelopeRejectsProductDriftBehindConsistentEnvelope(
	t *testing.T,
) {
	tests := []struct {
		name    string
		locator string
		edit    func([]byte) []byte
		want    string
	}{
		{
			name:    "projection source line",
			locator: memrtContractProjectionDir + "memrt-lifecycle-binding.v1.json",
			edit: func(data []byte) []byte {
				return []byte(strings.Replace(
					string(data), `"source_lines":["`, `"source_lines":["x`, 1,
				))
			},
			want: "differs from the compiled projection",
		},
		{
			name:    "projection trailing bytes",
			locator: memrtContractProjectionDir + "memory-runtime-v2-full-provider.v1.json",
			edit:    func(data []byte) []byte { return append(data, '\n') },
			want:    "exactly one LF",
		},
		{
			name:    "worker TLS control",
			locator: memrtContractTLSControlLocator,
			edit: func(data []byte) []byte {
				return []byte(strings.Replace(string(data), `"bytes":8388608`, `"bytes":8388609`, 1))
			},
			want: "compiled worker TLS control projection",
		},
		{
			name:    "generated table header",
			locator: memrtContractGeneratedGoLocator,
			edit: func(data []byte) []byte {
				return []byte(strings.Replace(
					string(data), "// Full-provider leaf SHA-256: 7", "// Full-provider leaf SHA-256: 8", 1,
				))
			},
			want: "does not bind the compiled full-provider leaf",
		},
		{
			name:    "source file drift is bound by the envelope only",
			locator: memrtContractSourceLocators[0],
			edit:    func(data []byte) []byte { return append(data, "\n// drift\n"...) },
			want:    "",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := memrtContractsFixtureRoot(t)
			memrtContractsRewriteFixtureFile(t, root, test.locator, test.edit)
			consistent := memrtContractsFixtureEnvelope(t, root, nil)
			_, err := validateMemrtContractsEnvelope(root, consistent)
			if test.want == "" {
				if err != nil {
					t.Fatalf("source drift with a consistent envelope must pass: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestValidateMemrtContractsEnvelopeRejectsMissingAndIrregularOutputs(t *testing.T) {
	root := memrtContractsFixtureRoot(t)
	envelope := memrtContractsFixtureEnvelope(t, root, nil)
	target := filepath.Join(root, filepath.FromSlash(memrtContractTLSControlLocator))
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	_, err := validateMemrtContractsEnvelope(root, envelope)
	if err == nil || !strings.Contains(err.Error(), memrtContractTLSControlLocator) {
		t.Fatalf("missing output error = %v", err)
	}
	if err := os.Symlink(filepath.Join(
		memrtContractsRepositoryRoot(t), filepath.FromSlash(memrtContractTLSControlLocator),
	), target); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, err = validateMemrtContractsEnvelope(root, envelope)
	if err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("symlink output error = %v", err)
	}
}

func TestMemrtCanonicalJSONFollowsRFC8785StringEscaping(t *testing.T) {
	raw := []byte(`{"b":"<a&b>\u00e9\u0001\"\\","a":[1,true,null,{"z":"x","y":"\n"}]}`)
	got, err := memrtCanonicalJSON(raw, 1<<10)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"a\":[1,true,null,{\"y\":\"\\n\",\"z\":\"x\"}],\"b\":\"<a&b>\u00e9\\u0001\\\"\\\\\"}"
	if string(got) != want {
		t.Fatalf("canonical = %s, want %s", got, want)
	}
	for _, bad := range []string{`{"n":1.5}`, `{"n":-1}`, `{"n":9007199254740992}`, `[`, ""} {
		if _, err := memrtCanonicalJSON([]byte(bad), 1<<10); err == nil {
			t.Fatalf("memrtCanonicalJSON(%q) accepted invalid input", bad)
		}
	}
}
