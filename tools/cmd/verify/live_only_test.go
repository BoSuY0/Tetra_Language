package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
)

func TestReadLiveOnlyAndExcludeNamedTests(t *testing.T) {
	tests := []struct {
		name    string
		content string
		valid   bool
	}{
		{"extensible tiers", `{"schema":"tetra.verify.test-tiers.v1","other":true,
			"live_only":[{"package":"./p","test":"TestLive","reason":"needs live tree",
			"inputs":["p/source"]}]}`, true},
		{"unknown entry field", `{"schema":"tetra.verify.test-tiers.v1",
			"live_only":[{"package":"./p","test":"TestLive","reason":"live",
			"inputs":[],"extra":true}]}`, false},
		{"duplicate member", `{"schema":"tetra.verify.test-tiers.v1",
			"live_only":[{"package":"./p","test":"TestLive","reason":"live","inputs":[]},
			{"package":"./p","test":"TestLive","reason":"live","inputs":[]}]}`, false},
		{"unsafe input", `{"schema":"tetra.verify.test-tiers.v1",
			"live_only":[{"package":"./p","test":"TestLive","reason":"live",
			"inputs":["../outside"]}]}`, false},
		{"malformed JSON", `{"schema":`, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "scripts/ci/test-tiers.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			entries, err := readLiveOnly(root)
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
			if err != nil {
				return
			}
			selection := []selector.Test{{Package: "./p", Name: "TestLive/part"},
				{Package: "./p", Name: "TestLiveExtra"}, {Package: "./q", Name: "TestLive"}}
			runnable, incomplete := excludeLiveOnly(selection, entries)
			if len(runnable) != 2 || len(incomplete) != 1 ||
				incomplete[0].Status != "incomplete" ||
				!strings.Contains(incomplete[0].Detail, "needs live tree") ||
				!strings.Contains(incomplete[0].Detail, "go test -count=1 -run '^TestLive$/^part$' ./p") {
				t.Fatalf("runnable=%+v incomplete=%+v", runnable, incomplete)
			}
			index := []selector.Test{{Package: "./p", Name: "TestLive"},
				{Package: "./p", Name: "TestLiveExtra"}, {Package: "./q", Name: "TestLive"}}
			packageTests, err := selector.Resolve(index, []string{"./p"})
			if err != nil {
				t.Fatal(err)
			}
			packageRunnable, packageIncomplete := excludeLiveOnly(packageTests, entries)
			if len(packageRunnable) != 1 || packageRunnable[0].Name != "TestLiveExtra" ||
				len(packageIncomplete) != 1 || packageIncomplete[0].ID != "./p/TestLive" {
				t.Fatalf("package runnable=%+v incomplete=%+v", packageRunnable, packageIncomplete)
			}
		})
	}
}

func TestLiveOnlyResultsCannotPass(t *testing.T) {
	for _, tc := range []struct {
		status, want string
	}{
		{"passed", "incomplete"},
		{"failed", "failed"},
		{"incomplete", "incomplete"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			omitted := []ledger.Result{{ID: "./p/TestLive", Status: "incomplete"}}
			status, results := includeLiveOnlyResults(tc.status, nil, omitted)
			if status != tc.want || len(results) != 1 || results[0].Status != "incomplete" {
				t.Fatalf("status=%q results=%+v", status, results)
			}
		})
	}
}

func TestLiveOnlyDoesNotRequireRunnablePreflight(t *testing.T) {
	// Preflight checks repository free space. The test TMPDIR can be a small tmpfs.
	base, err := filepath.Abs("../../../.cache")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(base, "verify-live-preflight-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove live-only fixture: %v", err)
		}
	})
	writeLiveFixture(t, root)
	oldFS := filesystemIsBtrfs
	t.Cleanup(func() { filesystemIsBtrfs = oldFS })
	filesystemIsBtrfs = func(string) (bool, error) { return true, nil }
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "")
	tiers := `{"schema":"tetra.verify.test-tiers.v1","live_only":[` +
		`{"package":"./sample","test":"TestLive","reason":"live tree",` +
		`"inputs":["sample/sample_test.go"]}]}`
	if err := os.WriteFile(filepath.Join(root, "scripts/ci/test-tiers.json"),
		[]byte(tiers), 0o600); err != nil {
		t.Fatal(err)
	}
	tests, _, liveOnly, _, err := checkRequest(root,
		options{Selectors: []string{"TestLive"}, Budget: time.Minute})
	if err != nil || len(tests) != 1 || len(liveOnly) != 1 {
		t.Fatalf("tests=%+v live-only=%+v error=%v", tests, liveOnly, err)
	}
}
