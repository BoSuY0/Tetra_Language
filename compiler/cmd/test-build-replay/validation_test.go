package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestValidationRejectsIncompleteRecordings(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger")
	snapshot := entryledger.EnvironmentSnapshot{
		Schema: entryledger.EnvironmentSchema, Values: []string{"PATH=/bin"}, LedgerPath: ledger,
		TestName: "./pkg/TestBuild", TestNameSet: true,
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	ref := &entryledger.EnvironmentReference{
		File: ".ledger.environment-fixture", Digest: entryledger.Digest(raw),
	}
	if err := os.WriteFile(filepath.Join(dir, ref.File), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	envRaw, err := json.Marshal(snapshot.Values)
	if err != nil {
		t.Fatal(err)
	}
	makeEntry := func() entryledger.Entry {
		return entryledger.Entry{
			Schema: entryledger.Schema, Test: "./pkg/TestBuild", Entry: "BuildFileWithStatsOpt",
			Unrecordable: true,
			Reason:       entryledger.ShadowReason, EnvDigest: entryledger.Digest(envRaw),
			OutputDigests: map[string]string{
				"error": entryledger.Digest(nil), "build_stats": entryledger.Digest(nil),
				"executable": entryledger.Digest([]byte("binary")),
			},
			Build: &entryledger.BuildInput{ImageRoot: dir, Environment: ref,
				ProcessArgs:      []string{"original.test", "-test.run=TestBuild"},
				GoRuntimeVersion: runtime.Version(),
				Files: []entryledger.InputFile{{Class: "compiler", Path: "/proc/self/exe",
					Digest: entryledger.Digest([]byte("compiler"))}}},
		}
	}
	for _, test := range []struct {
		name   string
		mutate func(*entryledger.Entry)
		taint  bool
		want   string
	}{
		{"complete preconditions", nil, false, ""},
		{"missing arguments", func(e *entryledger.Entry) {
			e.Build.ProcessArgs = nil
		}, false, "recorded process arguments unavailable"},
		{"conflicting arguments", func(e *entryledger.Entry) {
			e.Build.ProcessArgs = []string{"test", "-internal-tracer-fd"}
		}, false, "process arguments conflict"},
		{"cache reuse", func(e *entryledger.Entry) {
			e.Reason += "; build reused the compiler cache"
		}, false, "build reused the compiler cache"},
		{"environment changed", nil, true, "environment is incomplete or changed"},
		{"bad environment", func(e *entryledger.Entry) {
			e.EnvDigest = entryledger.Digest([]byte("other"))
		}, false, "environment snapshot aggregate differs"},
		{"missing compiler", func(e *entryledger.Entry) {
			e.Build.Files = []entryledger.InputFile{{Class: "captured"}}
		}, false, "compiler executable identity unavailable"},
		{"missing output", func(e *entryledger.Entry) {
			delete(e.OutputDigests, "executable")
		}, false, "recorded executable digest unavailable"},
		{"session constructor", func(e *entryledger.Entry) {
			e.Entry = "NewIncrementalBuildSession"
			e.OutputDigests["incremental_session"] = entryledger.Digest([]byte("empty session"))
			delete(e.OutputDigests, "executable")
		}, false, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry := makeEntry()
			if test.mutate != nil {
				test.mutate(&entry)
			}
			buildRaw, err := json.Marshal(entry.Build)
			if err != nil {
				t.Fatal(err)
			}
			entry.InputDigest = entryledger.Digest(buildRaw)
			tainted := map[string]bool{}
			if test.taint {
				tainted[ref.File] = true
			}
			_, reason := originalValidationRefusal(entry, ledger, dir, tainted)
			if !strings.Contains(reason, test.want) || (test.want == "" && reason != "") {
				t.Fatalf("reason = %q, want %q", reason, test.want)
			}
		})
	}
}

func TestValidationTaintsTheWholeProcess(t *testing.T) {
	ref := &entryledger.EnvironmentReference{File: ".ledger.environment-process"}
	for _, reason := range []string{
		"test changed the environment",
		"environment variable outside the allowlist: OUTSIDE_TOKEN",
		"recorder controls changed during test",
	} {
		entries := []entryledger.Entry{
			{Build: &entryledger.BuildInput{Environment: ref}},
			{Build: &entryledger.BuildInput{Environment: ref}, Reason: reason},
		}
		if !taintedEnvironments(entries)[ref.File] {
			t.Fatalf("process was not tainted: %s", reason)
		}
	}
}
