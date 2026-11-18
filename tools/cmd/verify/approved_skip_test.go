package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/skips"
	"tetra_language/tools/internal/verify/slot"
)

func TestApprovedSkipUsesJobTargetPlatform(t *testing.T) {
	entry := skips.Entry{Package: "./p", Test: "TestOne", Reason: "unsupported host",
		When: skips.Condition{Kind: "host_os_not", OS: []string{"linux"}}}
	detail := approvedSkipDetail([]skips.Entry{entry}, "./p", "TestOne", "unsupported host",
		[]string{"GOOS=darwin"})
	if detail != "unsupported host (host_os_not: GOOS=darwin)" {
		t.Fatalf("detail=%q", detail)
	}
	if detail := approvedSkipDetail([]skips.Entry{entry}, "./p", "TestOne", "unsupported host",
		[]string{"GOOS=linux"}); detail != "" {
		t.Fatalf("false target condition was accepted: %q", detail)
	}
}

func TestApprovedSkipDescendantCannotBecomeProofSource(t *testing.T) {
	test := selector.Test{Package: "./p", Name: "TestOne"}
	results := []ledger.Result{{ID: test.ID(), Status: "passed", Seconds: 20},
		{ID: test.ID() + "/child", Status: "approved-skip", Detail: "fixture missing"}}
	branches := approvedSkipBranches(results)
	if !branches[test.ID()] || !branches[test.ID()+"/child"] || branches["./p/TestOther"] {
		t.Fatalf("skip branches=%v", branches)
	}
	warnings, err := recordSelected(context.Background(), spec{}, nil, slot.Image{Sealed: true},
		[]job{{tests: []selector.Test{test}}}, results, nil)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "no pass record") {
		t.Fatalf("warnings=%v error=%v", warnings, err)
	}
	fresh := map[string]ledger.Result{}
	for _, result := range results {
		fresh[result.ID] = result
	}
	selected, omitted := selectColdRecordings([]string{test.ID()}, fresh)
	if len(selected) != 0 || len(omitted) != 1 ||
		!strings.Contains(omitted[0].Reason, "approved skip") {
		t.Fatalf("selected=%v omitted=%+v", selected, omitted)
	}
	if !shadowComplete(&ledger.Receipt{Status: "passed", Results: results}) ||
		shadowComplete(&ledger.Receipt{Status: "incomplete", Results: results[1:]}) {
		t.Fatal("approved skips were confused with passes or incomplete runs")
	}
}

func TestExecuteApprovedSkipsUseObservedMessageAndJobEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name, message, env, status, skipStatus string
		pass, child, wrongPackage              bool
	}{
		{"matching with pass", "fixture missing", "", "passed", "approved-skip", true, false, false},
		{"all approved", "fixture missing", "", "incomplete", "approved-skip", false, false, false},
		{"different message", "other", "", "incomplete", "skipped (no proof)", true, false, false},
		{"false condition", "fixture missing", "1", "incomplete", "skipped (no proof)",
			true, false, false},
		{"wrong package", "fixture missing", "", "incomplete", "skipped (no proof)", true, false, true},
		{"approved child", "fixture missing", "", "passed", "approved-skip", true, true, false},
		{"unapproved child", "other", "", "incomplete", "skipped (no proof)", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TETRA_VERIFY_LOCK_TEST_HELPER", tc.env)
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "scripts/ci"), 0o700); err != nil {
				t.Fatal(err)
			}
			testName := "TestOne"
			if tc.child {
				testName += "/child"
			}
			inventory := `{"approved_skips":[{"package":"./p","test":"` + testName +
				`","reason":"fixture missing","when":{"kind":"env_unset",` +
				`"names":["TETRA_VERIFY_LOCK_TEST_HELPER"]}}]}`
			if err := os.WriteFile(filepath.Join(root, "scripts/ci/test-tiers.json"),
				[]byte(inventory), 0o600); err != nil {
				t.Fatal(err)
			}
			pkg := "tetra_language/p"
			if tc.wrongPackage {
				pkg = "tetra_language/other"
			}
			events := `{"Action":"output","Package":"` + pkg + `","Test":"` + testName +
				`","Output":"    p_test.go:12: ` + tc.message + `\n"}` + "\n" +
				`{"Action":"skip","Package":"` + pkg + `","Test":"` + testName + `"}` + "\n"
			tests := []selector.Test{{Package: "./p", Name: "TestOne"}}
			if tc.pass {
				pass := "TestPass"
				if tc.child {
					pass = "TestOne"
				} else {
					tests = append(tests, selector.Test{Package: "./p", Name: pass})
				}
				events += `{"Action":"pass","Package":"tetra_language/p","Test":"` + pass + `"}` + "\n"
			}
			log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			old := services
			services = verify.Services{Executor: fakeExecutor{output: events}}
			defer func() { services = old }()
			j := job{packagePath: "./p", tests: tests, pattern: "fixture"}
			status, results, err := execute(context.Background(), spec{Root: root,
				Options: options{NoWait: true}}, root, &reservedSlot{path: root, number: 1}, []job{j}, log)
			if err != nil || status != tc.status {
				t.Fatalf("status=%s results=%+v error=%v", status, results, err)
			}
			found := false
			for _, result := range results {
				if result.ID == "./p/"+testName {
					found = result.Status == tc.skipStatus && result.Proof == ""
					if tc.skipStatus == "approved-skip" {
						found = found && result.Detail ==
							"fixture missing (env_unset: TETRA_VERIFY_LOCK_TEST_HELPER empty)"
					}
				}
			}
			if !found {
				t.Fatalf("expected skip was not reported: %+v", results)
			}
		})
	}
}

func TestShowApprovedSkipSaysNothingRan(t *testing.T) {
	root := t.TempDir()
	id := "20261108T123456-1234567890abcdef"
	dir, err := runDir(root, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"owner.lock": "", "ledger.jsonl": `{"kind":"end","status":"incomplete"}` + "\n",
		"results.jsonl": `{"Action":"output","Package":"tetra_language/p","Test":"TestOne",` +
			`"Output":"    p_test.go:1: fixture missing\n"}` + "\n" +
			`{"Action":"skip","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "incomplete",
		Results: []ledger.Result{{ID: "./p/TestOne", Status: "approved-skip",
			Detail: "fixture missing (env_unset: FIXTURE empty)"}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	for _, compact := range []bool{false, true} {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		original := os.Stdout
		os.Stdout = writer
		code := showReceipt(root, id, false, false, false, compact)
		os.Stdout = original
		_ = writer.Close()
		data, err := io.ReadAll(reader)
		_ = reader.Close()
		output := string(data)
		if err != nil || code != 2 || !strings.Contains(output, "nothing ran") ||
			!strings.Contains(output, "approved-skip — fixture missing (env_unset: FIXTURE empty)") ||
			strings.Contains(output, "skipped: none") {
			t.Fatalf("code=%d output=%q error=%v", code, output, err)
		}
	}
}
