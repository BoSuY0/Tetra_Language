package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateResultsTerminalFailureIndex(t *testing.T) {
	const parent = "./p/TestParent"
	const child = parent + "/branch"
	const leaf = child + "/leaf"
	fail := func(id string) Result { return Result{ID: id, Status: "failed"} }
	const parentPass = `{"Action":"pass","Package":"tetra_language/p","Test":"TestParent"}` + "\n"
	const parentFail = `{"Action":"fail","Package":"tetra_language/p","Test":"TestParent"}` + "\n"
	const leafPass = `{"Action":"pass","Package":"tetra_language/p",` +
		`"Test":"TestParent/branch/leaf"}` + "\n"
	const leafFail = `{"Action":"fail","Package":"tetra_language/p",` +
		`"Test":"TestParent/branch/leaf"}` + "\n"
	const lookalike = `{"Action":"fail","Package":"tetra_language/p",` +
		`"Test":"TestParenting/branch"}` + "\n"
	const otherPackage = `{"Action":"fail","Package":"tetra_language/q",` +
		`"Test":"TestParent/branch"}` + "\n"
	const skipOutput = `{"Action":"output","Package":"tetra_language/p","Test":"TestSkip",` +
		`"Output":"fixture_test.go:10: feature not available"}` + "\n"
	const skip = `{"Action":"skip","Package":"tetra_language/p","Test":"TestSkip"}` + "\n"
	const missing = "terminal failure missing for "
	for _, tc := range []struct {
		name, events, want string
		results            []Result
	}{
		{"exact terminal failure", leafFail + leafPass + parentFail, "", []Result{fail(parent)}},
		{"nested failure after parent pass", leafFail + parentPass, "",
			[]Result{fail(parent), fail(child)}},
		{"late failure reclassifies pass", leafPass + leafFail, "", []Result{fail(parent), fail(leaf)}},
		{"late pass reclassifies failure", leafFail + leafPass, missing + parent, []Result{fail(parent)}},
		{"slash boundary and package identity", lookalike + otherPackage,
			missing + parent, []Result{fail(parent)}},
		{"first bad result", parentFail, missing + child,
			[]Result{fail(parent), fail(child), fail(leaf)}},
		{"malformed log after failure", parentFail + "{\n", "invalid result JSON:",
			[]Result{fail(parent)}},
		{"full approved skip mismatch", leafFail + skipOutput + skip + leafPass,
			"observed approved skip missing or different for ./p/TestSkip", []Result{
				{ID: "./p/TestSkip", Status: "approved-skip", Detail: "wrong reason (condition: fixture)"},
				fail(parent),
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "results.jsonl")
			if err := os.WriteFile(path, []byte(tc.events), 0o600); err != nil {
				t.Fatal(err)
			}
			err := validateResults(path, Receipt{CheckClass: "full", Status: "failed", Results: tc.results})
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || (err.Error() != tc.want &&
				!(tc.want == "invalid result JSON:" && strings.HasPrefix(err.Error(), tc.want))) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestFullCommandFailureCannotHideInvalidResults(t *testing.T) {
	const id = "20261111T120000-0000000000000001"
	const pass = `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
	passed := Result{ID: "./p/TestOne", Status: "passed"}
	failed := Result{ID: "./p/TestTwo", Status: "failed"}
	for _, tc := range []struct {
		name, events, want string
		results            []Result
		goFailed           bool
	}{
		{"command-only failure is valid", pass, "", []Result{passed}, false},
		{"missing failed test stays invalid", pass,
			"partial results: terminal failure missing for ./p/TestTwo",
			[]Result{passed, failed}, true},
		{"malformed log stays invalid", pass + "{\n", "partial results: invalid result JSON:",
			[]Result{passed}, false},
		{"truncated log stays invalid", strings.TrimSuffix(pass, "\n"),
			"partial results: truncated JSON line: EOF",
			[]Result{passed}, false},
		{"Go leg cannot rely on command failure", pass, "partial results: no test failure recorded",
			[]Result{passed}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			r := Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "failed", Results: tc.results}
			if err := WriteReceipt(dir, r); err != nil {
				t.Fatal(err)
			}
			type leg struct{ ID, Kind, Status string }
			legs := []leg{{"command", "command", "failed"}}
			if tc.goFailed {
				legs = append(legs, leg{"go", "go", "failed"})
			}
			full, err := json.Marshal(struct {
				Schema string `json:"schema"`
				Run    string `json:"run"`
				Legs   []leg  `json:"legs"`
			}{"tetra.verify.full-result.v1", id, legs})
			if err != nil {
				t.Fatal(err)
			}
			for name, raw := range map[string][]byte{"full.json": full, "results.jsonl": []byte(tc.events),
				"ledger.jsonl": []byte("{\"kind\":\"end\",\"status\":\"failed\"}\n")} {
				if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := ReadReceipt(dir)
			if tc.want == "" {
				if err != nil || got.Status != "failed" {
					t.Fatalf("valid full receipt: %v, %v", got, err)
				}
			} else if err == nil || (err.Error() != tc.want &&
				!(strings.HasSuffix(tc.want, "JSON:") && strings.HasPrefix(err.Error(), tc.want))) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}
