package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

type soakJobExecutor struct {
	t       *testing.T
	want    string
	present bool
}

func (e soakJobExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	value, present := recordingEnvironmentValue(job.Env, soakTierVariable)
	if present != e.present || value != e.want {
		e.t.Errorf("job tier=%q present=%t", value, present)
	}
	_, err := fmt.Fprintln(job.Stdout, `{"Action":"pass","Package":"tetra_language/p",`+
		`"Test":"TestOne","Elapsed":2}`)
	start := time.Now()
	return verifyexec.Outcome{StartedAt: start, EndedAt: start.Add(3 * time.Second),
		QueueWait: time.Minute}, err
}

func TestSoakHistoryMatchesActualJobForRecordAndMutationRequests(t *testing.T) {
	for _, tc := range []struct {
		name, tier string
		record     bool
		mutate     bool
		present    bool
	}{
		{"ordinary light", "light", false, false, true},
		{"record light", "light", true, false, true},
		{"mutate historical", "", false, true, true},
		{"old historical", "", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(soakTierVariable, tc.tier)
			if !tc.present {
				if err := os.Unsetenv(soakTierVariable); err != nil {
					t.Fatal(err)
				}
			}
			root := t.TempDir()
			log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			old := services
			services = verify.Services{Executor: soakJobExecutor{t: t, want: tc.tier,
				present: tc.present}}
			t.Cleanup(func() { services = old })
			test := selector.Test{Package: "./p", Name: "TestOne"}
			jobs, err := makeJobs([]selector.Test{test}, slot.Manifest{})
			if err != nil {
				t.Fatal(err)
			}
			req := spec{Root: root, ID: "test", Options: options{NoWait: true,
				Record: tc.record, Mutate: tc.mutate}}
			status, results, err := execute(context.Background(), req, root,
				&reservedSlot{path: root, number: 1}, jobs, log)
			if err != nil || status != "passed" || len(results) != 1 {
				t.Fatalf("status=%s results=%v error=%v", status, results, err)
			}
			costs, largest, err := ledger.Costs(filepath.Join(root, ".cache/verify/history.jsonl"),
				tc.tier)
			if err != nil || costs[test.ID()] != 2*time.Second || largest != 2*time.Second {
				t.Fatalf("costs=%v largest=%s error=%v", costs, largest, err)
			}
			h, err := ledger.ReadTimings(filepath.Join(root, ".cache/verify/history.jsonl"), tc.tier)
			if err != nil || h.Overhead[test.Package] != time.Second {
				t.Fatalf("process overhead must exclude queue and test time: %v, %v", h, err)
			}
		})
	}
}

func TestSoakRecordedEnvironmentBinding(t *testing.T) {
	root := t.TempDir()
	t.Setenv(soakTierVariable, "")
	if err := os.Unsetenv(soakTierVariable); err != nil {
		t.Fatal(err)
	}
	base := jobEnvironment(root, 1)
	historical := environmentDigest(base)
	light := environmentDigest(envWith(base, map[string]string{soakTierVariable: "light"}))
	for _, tc := range []struct {
		name, expected string
		explicit       bool
		want           string
		present        bool
		failed         bool
	}{
		{"old historical", historical, false, "", false, false},
		{"default light", light, false, "light", true, false},
		{"explicit empty", light, true, "", true, true},
		{"different environment", "sha256:unknown", false, "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(soakTierVariable, "")
			if !tc.explicit {
				if err := os.Unsetenv(soakTierVariable); err != nil {
					t.Fatal(err)
				}
			}
			restore, err := bindRecordedRunEnvironment(root, 1, tc.expected)
			value, present := os.LookupEnv(soakTierVariable)
			if (err != nil) != tc.failed || value != tc.want || present != tc.present {
				t.Fatalf("value=%q present=%t error=%v", value, present, err)
			}
			if restore != nil {
				restore()
			}
			value, present = os.LookupEnv(soakTierVariable)
			if present != tc.explicit || value != "" {
				t.Fatalf("environment was not restored: %q present=%t", value, present)
			}
		})
	}
}

func TestRunSoakEnvironmentPresenceAndReceipt(t *testing.T) {
	for _, tc := range []struct {
		name string
		base []string
		want string
	}{
		{"absent", nil, "light"},
		{"empty", []string{soakTierVariable + "="}, "light"},
		{"short", []string{soakTierVariable + "=short"}, "short"},
		{"light", []string{soakTierVariable + "=light"}, "light"},
		{"full", []string{soakTierVariable + "=full"}, "full"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := runEnvironment(tc.base)
			value, present := recordingEnvironmentValue(env, soakTierVariable)
			if !present || value != tc.want || len(env) != 1 {
				t.Fatalf("environment=%v", env)
			}
			t.Setenv(soakTierVariable, value)
			if got := selectedSoakForm([]selector.Test{{Package: "./p"}}); got != "" {
				t.Fatalf("unrelated package has form %q", got)
			}
			got := selectedSoakForm([]selector.Test{{Package: "./compiler/tests/memory"}})
			if got != soakFormName(tc.want) {
				t.Fatalf("selected form %q", got)
			}
			raw, err := json.Marshal(ledger.Receipt{SoakForm: got})
			if err != nil || !strings.Contains(string(raw), `"memory_soak_form":"`+got+`"`) {
				t.Fatalf("receipt=%s error=%v", raw, err)
			}
		})
	}
}

func TestSoakFormSeparatesActualSharingKeys(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "go", "bin")
	for _, path := range []string{bin, filepath.Join(root, "go", "pkg/tool/linux_amd64"),
		filepath.Join(root, ".cache/v/1")} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("fixture go"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	log, err := ledger.Open(filepath.Join(root, "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	tests := []selector.Test{{Package: "./compiler/tests/memory", Name: "TestOne"}}
	keys := func(tier string) []string {
		t.Helper()
		t.Setenv(soakTierVariable, tier)
		result, _, err := shareKeys(context.Background(), spec{Root: root},
			slot.Image{Digest: "image"}, slot.Manifest{}, tests, 1, log)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	light, historical := keys("light"), keys("")
	store := admission.Sharing{Root: filepath.Join(root, "sharing")}
	register := func(id string, keys []string) admission.ShareView {
		t.Helper()
		view, err := store.RegisterMatching(admission.ShareRequest{ID: id, Key: keys[0],
			Image: "image", Subscriber: id, Class: "interactive"}, keys)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	if first := register("first", light); !first.StartOwner {
		t.Fatalf("first=%+v", first)
	}
	if same := register("same", light); same.StartOwner || same.Run != "first" {
		t.Fatalf("same=%+v", same)
	}
	if other := register("other", historical); !other.StartOwner || other.Run != "other" {
		t.Fatalf("different forms joined: %+v", other)
	}
}

func TestSoakFormSeparatesJoinedReceipt(t *testing.T) {
	root := t.TempDir()
	id := "20261108T123456-1234567890abcdef"
	dir, err := runDir(root, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ledger.jsonl"),
		[]byte("{\"kind\":\"end\",\"status\":\"passed\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(
		`{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}`+"\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	test := selector.Test{Package: "./p", Name: "TestOne"}
	t.Setenv(soakTierVariable, "light")
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
		Image: "image", Sealed: true, EnvironmentDigest: environmentDigest(jobEnvironment(root, 1)),
		Results: []ledger.Result{{ID: test.ID(), Status: "passed"}}}
	if err := ledger.WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, tier string
		accepted   bool
	}{{"same form", "light", true}, {"historical form", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(soakTierVariable, tc.tier)
			env := environmentDigest(jobEnvironment(root, 1))
			view := admission.ShareView{Run: id, Image: "image", Status: "passed"}
			_, err := readJoinedReceipt(root, view, []selector.Test{test},
				map[string]bool{env: true}, t.TempDir())
			if (err == nil) != tc.accepted {
				t.Fatalf("accepted=%t error=%v", tc.accepted, err)
			}
		})
	}
}

func TestSoakFormSeparatesProofIdentity(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("go"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	test := selector.Test{Package: "./p", Name: "TestOne"}
	digest := func(tier string) string {
		t.Helper()
		t.Setenv(soakTierVariable, tier)
		env, err := currentRecordingEnvironment(root, &reservedSlot{path: root, number: 1}, test)
		if err != nil {
			t.Fatal(err)
		}
		return recordingEnvironmentDigest(env)
	}
	light, historical := digest("light"), digest("")
	if light == historical {
		t.Fatal("recorded environments have the same identity")
	}
	scan, err := proof.ReadProcessScan(strings.NewReader(
		`{"schema":"tetra.test.process-behavior-scan.v1","entries":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := proof.ReadReplay(strings.NewReader(fmt.Sprintf(
		`{"schema":"tetra.test.build-replay.v1","mode":"replay","tests":[`+
			`{"test":%q,"inside_record":true,"reason":"","entries":[{"index":0,`+
			`"entry":"BuildFileWithStatsOpt","status":"equal","unrecordable":false,`+
			`"reason":""}]}]}`,
		test.ID())))
	if err != nil {
		t.Fatal(err)
	}
	oldSources := maps.Sources{Digest: "old", Files: map[string]maps.SourceFile{
		"compiler/a.go": {Outer: "same", Functions: []maps.Function{{ID: "f", Body: "old"}}},
	}}
	newSources := maps.Sources{Digest: "new", Files: map[string]maps.SourceFile{
		"compiler/a.go": {Outer: "same", Functions: []maps.Function{{ID: "f", Body: "new"}}},
	}}
	old := proof.ImageEvidence{Image: "image1", Sealed: true, BoundToImage: true,
		Binary: "binary", Environment: light, BuildConfiguration: "build", NonCompiler: "other",
		CompilerNonGo: "compiler", Inputs: maps.InputSet{Digest: "inputs", Complete: true},
		Sources: oldSources}
	current := old
	current.Image, current.Sources = "image2", newSources
	x := proof.TestEvidence{Previous: proof.PreviousPass{TestID: test.ID(), RunID: "run",
		Fresh: true, Passed: true, OutputDigest: "output", ImageEvidence: old}, Current: current,
		Reachability: maps.Reachability{TestID: test.ID(), Image: "image1", SourceDigest: "old",
			Reached: map[string]bool{}, Complete: true}, Replay: replay, Kind: "go", Class: "ordinary",
		ClassificationKnown: true, Deterministic: true, NativeKnown: true, ProcessClassKnown: true,
		ProcessScan: scan, ProcessScanImage: "image2"}
	for _, rule := range []proof.Rule{proof.ExactRepeat, proof.Unreached, proof.EqualOutput} {
		t.Run(string(rule), func(t *testing.T) {
			for _, tc := range []struct {
				name, environment string
				want              bool
			}{{"same", light, true}, {"different", historical, false}} {
				t.Run(tc.name, func(t *testing.T) {
					value := x
					value.Current.Environment = tc.environment
					engine, err := proof.New(proof.Config{Mode: "run", Named: []string{test.ID()},
						Evidence: map[string]proof.TestEvidence{test.ID(): value},
						Enforce:  map[proof.Rule]bool{rule: true}})
					if err != nil {
						t.Fatal(err)
					}
					got, err := engine.Skip(context.Background(), test.ID())
					if err != nil || (got != "") != tc.want {
						t.Fatalf("proof=%q error=%v decisions=%+v", got, err, engine.Decisions())
					}
				})
			}
		})
	}
}

func TestSoakBudgetChargesFormAndSetup(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".cache/verify/history.jsonl")
	test := selector.Test{Package: "./compiler/tests/memory", Name: "TestOne"}
	for _, event := range []ledger.Event{
		{Kind: "test_end", Test: test.ID(), Status: "passed", Seconds: 85},
		{Kind: "test_end", Test: test.ID(), Status: "passed", Seconds: 85, SoakForm: "full"},
		{Kind: "test_end", Test: test.ID(), Status: "passed", Seconds: 3, SoakForm: "light"},
	} {
		if err := ledger.RecordHistory(path, event); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, tier string
		budget     time.Duration
		refuse     bool
	}{
		{"light fits", "light", 50 * time.Second, false},
		{"setup exceeds", "light", 45 * time.Second, true},
		{"empty is light", "", 50 * time.Second, false},
		{"full exceeds", "full", 120 * time.Second, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(soakTierVariable, tc.tier)
			err := budget(root, []selector.Test{test}, slot.Manifest{}, tc.budget)
			if (err != nil) != tc.refuse {
				t.Fatalf("error=%v", err)
			}
			if tc.refuse && (!strings.Contains(err.Error(), soakFormName(tc.tier)) ||
				!strings.Contains(err.Error(), "setup") || !strings.Contains(err.Error(), test.ID())) {
				t.Fatalf("refusal=%v", err)
			}
		})
	}
}

func TestCompactWarningsKeepMachineAndSummaryDetails(t *testing.T) {
	warnings := []string{"shadow ./p/TestOne: no authenticated fresh baseline record",
		"shadow ./p/TestTwo: no authenticated fresh baseline record; replay not consulted: " +
			"replay provenance or execution inputs are incomplete: no recorded pass; " +
			"test import closure is unavailable; process classification is unavailable " +
			"(test 0.000s, replay 0.000s)",
		"shadow ./p/TestThree: replay unavailable: Btrfs metadata headroom is low",
		"shadow ./p/TestFour: a proof failed",
		"shadow ./p/TestFive: a previously unknown machine warning",
		"shadow N1 exact repeat: 2 candidates, 2 compared, differences: 0",
		"shadow N2 changed code not reached: 0 candidates, 0 compared, differences: not compared",
		"shadow N3 equal output: 2 candidates, 2 compared, differences: 1",
		"disk is low", "failed proof"}
	for _, compact := range []bool{false, true} {
		var out bytes.Buffer
		printReceiptWarnings(&out, warnings, "run-id", compact)
		text := out.String()
		if !strings.Contains(text, "disk is low") || !strings.Contains(text, "failed proof") ||
			!strings.Contains(text, "shadow N3 equal output:") ||
			!strings.Contains(text, "shadow ./p/TestThree: replay unavailable:") ||
			!strings.Contains(text, "shadow ./p/TestFour: a proof failed") ||
			!strings.Contains(text, "shadow ./p/TestFive: a previously unknown machine warning") {
			t.Fatalf("warnings=%q", text)
		}
		if compact && (!strings.Contains(text, "2 shadow test details; see verify show run-id") ||
			strings.Contains(text, "shadow ./p/TestOne:") ||
			strings.Contains(text, "shadow N1 exact repeat:") ||
			strings.Contains(text, "shadow N2 changed code not reached:")) {
			t.Fatalf("compact warnings=%q", text)
		}
		if !compact && (!strings.Contains(text, "shadow ./p/TestOne:") ||
			!strings.Contains(text, "shadow N1 exact repeat:") ||
			!strings.Contains(text, "shadow N2 changed code not reached:")) {
			t.Fatalf("full warnings=%q", text)
		}
	}
}

func TestSoakReceiptDisplayKeepsDetailsInShowAndJSONL(t *testing.T) {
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
		"owner.lock":   "",
		"ledger.jsonl": `{"kind":"end","status":"passed"}` + "\n",
		"results.jsonl": `{"Action":"pass","Package":"tetra_language/compiler/tests/memory",` +
			`"Test":"TestOne"}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
		Image: "image", SoakForm: "light", Results: []ledger.Result{
			{ID: "./compiler/tests/memory/TestOne", Status: "passed"}}, Warnings: []string{
			"shadow ./compiler/tests/memory/TestOne: no authenticated fresh baseline record",
			"shadow N1 exact repeat: 1 candidates, 1 compared, differences: 0"}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		jsonl, compact bool
	}{
		{"normal", false, true},
		{"show", false, false},
		{"jsonl", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			original := os.Stdout
			os.Stdout = writer
			code := showReceipt(root, id, false, tc.jsonl, false, tc.compact)
			os.Stdout = original
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			out, err := io.ReadAll(reader)
			_ = reader.Close()
			if err != nil || code != 0 {
				t.Fatalf("code=%d output=%s error=%v", code, out, err)
			}
			text := string(out)
			if tc.jsonl {
				var got ledger.Receipt
				if err := json.Unmarshal(out, &got); err != nil || got.SoakForm != "light" ||
					len(got.Warnings) != 2 {
					t.Fatalf("JSON receipt=%s error=%v", out, err)
				}
				return
			}
			if strings.Count(text, "memory soak: light") != 1 {
				t.Fatalf("form not stated once: %s", text)
			}
			if tc.compact {
				if strings.Contains(text, "no authenticated fresh baseline record") ||
					!strings.Contains(text, "1 shadow test detail; see verify show "+id) {
					t.Fatalf("compact output: %s", text)
				}
			} else if !strings.Contains(text, "no authenticated fresh baseline record") ||
				!strings.Contains(text, "shadow N1 exact repeat:") {
				t.Fatalf("show output: %s", text)
			}
		})
	}
}
