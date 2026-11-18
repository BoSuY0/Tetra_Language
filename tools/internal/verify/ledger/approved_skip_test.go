package ledger

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReceiptApprovedSkipRequiresObservedMessageAndTerminal(t *testing.T) {
	const output = `{"Action":"output","Package":"tetra_language/p","Test":"TestSkip",` +
		`"Output":"    p_test.go:12: fixture missing\n"}` + "\n"
	const terminal = `{"Action":"skip","Package":"tetra_language/p","Test":"TestSkip"}` + "\n"
	const pass = `{"Action":"pass","Package":"tetra_language/p","Test":"TestPass"}` + "\n"
	approved := Result{ID: "./p/TestSkip", Status: "approved-skip",
		Detail: "fixture missing (env_unset: FIXTURE empty)"}
	const laterPass = `{"Action":"pass","Package":"tetra_language/p","Test":"TestSkip"}` + "\n"
	both := []Result{approved, {ID: "./p/TestPass", Status: "passed"}}
	for _, tc := range []struct {
		name, status, events string
		results              []Result
		valid                bool
		class                string
	}{
		// A full run appends each leg; a skip in one leg stays approved after a pass in another.
		{"skip then pass in a later leg", "passed", output + terminal + laterPass + pass, both,
			true, ""},
		{"quick run needs the last terminal", "passed", output + terminal + laterPass + pass, both,
			false, "quick"},
		{"message from an earlier leg is not reused", "passed", output + laterPass + terminal + pass,
			both, false, ""},
		{"matching", "passed", output + terminal + pass,
			[]Result{approved, {ID: "./p/TestPass", Status: "passed"}}, true, ""},
		{"missing terminal", "passed", output + pass,
			[]Result{approved, {ID: "./p/TestPass", Status: "passed"}}, false, ""},
		{"missing message", "passed", terminal + pass,
			[]Result{approved, {ID: "./p/TestPass", Status: "passed"}}, false, ""},
		{"different message", "passed", output + terminal + pass,
			[]Result{{ID: approved.ID, Status: approved.Status,
				Detail: "other (env_unset: FIXTURE empty)"}, {ID: "./p/TestPass", Status: "passed"}},
			false, ""},
		{"proof is not a skip", "passed", output + terminal + pass,
			[]Result{{ID: approved.ID, Status: approved.Status, Detail: approved.Detail,
				Proof: "N1 exact repeat"}, {ID: "./p/TestPass", Status: "passed"}}, false, ""},
		{"all approved cannot pass", "passed", output + terminal, []Result{approved}, false, ""},
		{"all approved incomplete", "incomplete", output + terminal, []Result{approved}, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
				[]byte(`{"kind":"end","status":"`+tc.status+`"}`+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "results.jsonl"),
				[]byte(tc.events), 0o600); err != nil {
				t.Fatal(err)
			}
			receipt := Receipt{Schema: "tetra.verify.receipt.v1", Run: "run", Status: tc.status,
				CheckClass: tc.class, Results: tc.results}
			if err := WriteReceipt(dir, receipt); err != nil {
				t.Fatal(err)
			}
			_, err := ReadReceipt(dir)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t error=%v", tc.valid, err)
			}
		})
	}
}
