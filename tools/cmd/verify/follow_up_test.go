//go:build linux

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
)

func followUpJob(names ...string) job {
	var tests []selector.Test
	for _, name := range names {
		tests = append(tests, selector.Test{Package: "./p", Name: name})
	}
	return job{packagePath: "./p", tests: tests}
}

func TestFollowUpPlanNamesLongFreshPassesWithoutProof(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	jobs := []job{followUpJob("TestLong"), followUpJob("TestLonger"), followUpJob("TestShort"),
		followUpJob("TestProven"), followUpJob("TestFailed"), followUpJob("TestA", "TestB"),
		followUpJob("TestParent/sub"), followUpJob("TestHuge")}
	results := []ledger.Result{
		{ID: "./p/TestLong", Status: "passed", Seconds: 50},
		{ID: "./p/TestLonger", Status: "passed", Seconds: 90},
		{ID: "./p/TestShort", Status: "passed", Seconds: 44.9},
		{ID: "./p/TestProven", Status: "passed", Seconds: 50},
		{ID: "./p/TestFailed", Status: "failed", Seconds: 50},
		{ID: "./p/TestA", Status: "passed", Seconds: 50},
		{ID: "./p/TestParent/sub", Status: "passed", Seconds: 50},
		{ID: "./p/TestHuge", Status: "passed", Seconds: 550},
		{ID: "./p/TestSkipped", Status: "skipped", Proof: string(proof.ExactRepeat)},
	}
	decisions := []proof.Decision{
		{Test: "./p/TestProven", Rule: proof.EqualOutput, WouldSkip: true},
		{Test: "./p/TestLong", Rule: proof.ExactRepeat},
		{Test: "./p/TestLong", Rule: proof.EqualOutput},
	}
	empty := followUpState{Tests: map[string]followUpAttempt{}}
	plan := planFollowUp(options{}, "passed", results, jobs, decisions, "image", empty, now)
	// Longest first; TestLonger does not fit beside TestHuge under the summed limit.
	if !reflect.DeepEqual(plan.tests, []string{"./p/TestHuge", "./p/TestLong"}) ||
		plan.budget != 10*time.Minute+4*600*time.Second {
		t.Fatalf("plan: %+v", plan)
	}
	for name, tc := range map[string]struct {
		opts   options
		status string
		image  string
	}{
		"record":   {options{Record: true}, "passed", "image"},
		"fresh":    {options{Fresh: true}, "passed", "image"},
		"mutate":   {options{Mutate: true}, "passed", "image"},
		"failed":   {options{}, "failed", "image"},
		"unsealed": {options{}, "passed", ""},
	} {
		got := planFollowUp(tc.opts, tc.status, results, jobs, decisions, tc.image, empty, now)
		if len(got.tests) != 0 || got.budget != 0 {
			t.Fatalf("%s: plan %+v", name, got)
		}
	}
	long := []ledger.Result{{ID: "./p/TestLong", Status: "passed", Seconds: 50}}
	for name, tc := range map[string]struct {
		attempt followUpAttempt
		want    bool
	}{
		"unrecordable yesterday": {followUpAttempt{Time: now.Add(-23 * time.Hour),
			Outcome: "unrecordable"}, false},
		"unrecordable long ago": {followUpAttempt{Time: now.Add(-25 * time.Hour),
			Outcome: "unrecordable"}, true},
		"recorded from this tree": {followUpAttempt{Time: now.Add(-time.Hour),
			Outcome: "recorded", Image: "image"}, false},
		"recorded from another tree": {followUpAttempt{Time: now.Add(-11 * time.Minute),
			Outcome: "recorded", Image: "other"}, true},
		"recorded a moment ago": {followUpAttempt{Time: now.Add(-9 * time.Minute),
			Outcome: "recorded", Image: "other"}, false},
		"missed a moment ago": {followUpAttempt{Time: now.Add(-9 * time.Minute),
			Outcome: "missed"}, false},
		"missed earlier": {followUpAttempt{Time: now.Add(-11 * time.Minute),
			Outcome: "missed"}, true},
	} {
		state := followUpState{Tests: map[string]followUpAttempt{"./p/TestLong": tc.attempt}}
		got := planFollowUp(options{}, "passed", long, jobs, nil, "image", state, now)
		if (len(got.tests) == 1) != tc.want {
			t.Fatalf("%s: plan %+v", name, got)
		}
	}
	if names := followUpNames([]string{"./p/TestLong", "./q/r/TestOther"}); names !=
		"TestLong, TestOther" {
		t.Fatalf("names: %s", names)
	}
}

func TestFollowUpOutcomeReadsTheRecordingRun(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	tests := []string{"./p/TestGood", "./p/TestPartial", "./p/TestBlind", "./p/TestRefused",
		"./p/TestAbsent"}
	write := func(id, status string) {
		dir := filepath.Join(root, ".cache/verify/runs", id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		for _, event := range []ledger.Event{
			{Kind: "recorded_pass", Test: "./p/TestGood", Detail: "{}"},
			{Kind: "record_input_map", Test: "./p/TestGood", Status: "complete"},
			{Kind: "recorded_pass", Test: "./p/TestPartial", Detail: "{}"},
			{Kind: "record_input_map", Test: "./p/TestPartial", Status: "partial (detached)"},
			{Kind: "recorded_pass", Test: "./p/TestBlind", Detail: "{}"},
			{Kind: "record_input_map", Test: "./p/TestBlind", Status: "incomplete"},
			{Kind: "record_refused", Test: "./p/TestRefused", Detail: "ledger too large"},
			{Kind: "end", Status: status},
		} {
			if err := log.Append(event); err != nil {
				t.Fatal(err)
			}
		}
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
		var results []ledger.Result
		var lines string
		for _, test := range tests {
			results = append(results, ledger.Result{ID: test, Status: status, Seconds: 1})
			action := "pass"
			if status == "failed" {
				action = "fail"
			}
			lines += `{"Action":"` + action + `","Package":"tetra_language/p","Test":"` +
				filepath.Base(test) + "\"}\n"
		}
		r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: status,
			CheckClass: "quick", Sealed: true, Image: "sha256:recorded", Results: results}
		if err := ledger.WriteReceipt(dir, r); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(lines), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const passed, failed = "20261110T010203-0123456789abcdef", "20261110T010204-0123456789abcdef"
	write(passed, "passed")
	write(failed, "failed")
	got := followUpOutcome(root, passed, tests, 0, now)
	want := map[string]string{"./p/TestGood": "recorded", "./p/TestPartial": "recorded",
		"./p/TestBlind": "unrecordable", "./p/TestRefused": "unrecordable",
		"./p/TestAbsent": "missed"}
	for test, outcome := range want {
		attempt := got[test]
		if attempt.Outcome != outcome || attempt.Run != passed || !attempt.Time.Equal(now) ||
			attempt.Image != "sha256:recorded" {
			t.Fatalf("%s: %+v, want %s", test, attempt, outcome)
		}
	}
	if got["./p/TestRefused"].Detail != "ledger too large" {
		t.Fatalf("refusal detail: %+v", got["./p/TestRefused"])
	}
	// A recording run that did not pass proves nothing, whatever its ledger says.
	for _, run := range []string{failed, "", "20261110T010205-0123456789abcdef"} {
		for test, attempt := range followUpOutcome(root, run, tests, 2, now) {
			if attempt.Outcome != "missed" || attempt.Detail == "" || attempt.Image != "" {
				t.Fatalf("run %q %s: %+v", run, test, attempt)
			}
		}
	}
}

func TestFollowUpStateKeepsRecentAttemptsAndOneRecorder(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	if state := readFollowUpState(root); len(state.Tests) != 0 || followUpBusy(root) {
		t.Fatalf("empty root: %+v", state)
	}
	if err := os.MkdirAll(followUpDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	state := readFollowUpState(root)
	state.Tests["./p/TestNew"] = followUpAttempt{Time: now.Add(-time.Hour), Run: "run",
		Image: "image", Outcome: "recorded"}
	state.Tests["./p/TestOld"] = followUpAttempt{Time: now.Add(-8 * 24 * time.Hour),
		Outcome: "unrecordable", Detail: "old"}
	if err := writeFollowUpState(root, state, now); err != nil {
		t.Fatal(err)
	}
	stored := readFollowUpState(root)
	if len(stored.Tests) != 1 || stored.Tests["./p/TestNew"].Outcome != "recorded" ||
		stored.Tests["./p/TestNew"].Image != "image" {
		t.Fatalf("stored state: %+v", stored)
	}
	path := filepath.Join(followUpDir(root), "state.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if state := readFollowUpState(root); len(state.Tests) != 0 {
		t.Fatalf("broken state was read: %+v", state)
	}
	fd, err := syscall.Open(filepath.Join(followUpDir(root), "lock"),
		syscall.O_CREAT|syscall.O_RDWR|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if followUpBusy(root) {
		t.Fatal("an unheld lock reads as busy")
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if !followUpBusy(root) {
		t.Fatal("a held lock does not read as busy")
	}
	if !followUpDisabled([]string{"A=b", "TETRA_VERIFY_FOLLOW_UP=off"}) ||
		followUpDisabled([]string{"TETRA_VERIFY_FOLLOW_UP=on"}) {
		t.Fatal("follow-up switch")
	}
}
