//go:build linux

package command

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

const goFixturePkg = "tetra_language/tools/example"
const goFixtureCase = "./tools/example/TestExact"

func TestCanonicalGoSidecar(t *testing.T) {
	start := goFixtureEvent("start", goFixturePkg, "")
	run := goFixtureEvent("run", goFixturePkg, "TestExact")
	pass := goFixtureEvent("pass", goFixturePkg, "TestExact")
	pkgPass := goFixtureEvent("pass", goFixturePkg, "")
	failed := goFixtureEvent("fail", goFixturePkg, "TestExact")
	pkgFail := goFixtureEvent("fail", goFixturePkg, "")
	leaf := goFixtureEvent("run", goFixturePkg, "TestExact/leaf")
	leafPass := goFixtureEvent("pass", goFixturePkg, "TestExact/leaf")
	valid := start + run + leaf + leafPass + pass + pkgPass
	for _, tc := range []struct {
		name, raw, exit, rewrite, wantReason, wantCase, wantPackage, wantLeaf string
	}{
		{"fresh", valid, "0", "", "", "pass", "pass", "pass"},
		{"package-no-test-execution", start + pkgPass, "0", "", "", "incomplete", "incomplete", ""},
		{"package-only-unknown-case", start + goFixtureEvent("run", goFixturePkg, "TestOther") +
			goFixtureEvent("pass", goFixturePkg, "TestOther") + pkgPass,
			"0", "", "", "incomplete", "incomplete", ""},
		{"package-no-test-files", start + goFixtureEvent("skip", goFixturePkg, ""),
			"0", "", "", "incomplete", "incomplete", ""},
		{"build-failure", `{"Action":"build-fail","ImportPath":"tetra_language/tools/example"}` +
			"\n" + start + pkgFail, "1", "", "invocation-failed", "incomplete", "fail", ""},
		{"truncation", strings.TrimSuffix(valid, "\n"), "0", "", "stream-incomplete",
			"incomplete", "incomplete", ""},
		{"duplicate-case", start + run + pass + pass + pkgPass, "0", "", "stream-incomplete",
			"incomplete", "incomplete", ""},
		{"duplicate-package", valid + pkgPass, "0", "", "stream-incomplete",
			"incomplete", "incomplete", ""},
		{"duplicate-key", valid + `{"Action":"pass","Action":"fail"}` + "\n", "0", "",
			"stream-incomplete", "incomplete", "incomplete", ""},
		{"alias-key", valid + `{"action":"pass","Package":"tetra_language/tools/example"}` + "\n",
			"0", "", "stream-incomplete", "incomplete", "incomplete", ""},
		{"malformed-then-fail", start + run + "not-json\n" + failed + pass + pkgFail, "1",
			"", "stream-incomplete", "fail", "fail", ""},
		{"cached", start + run + pass + goFixtureCacheOutput() + pkgPass, "0", "", "",
			"incomplete", "incomplete", ""},
		{"cache-marker-cannot-mask-failure", start + run + failed + goFixtureCacheOutput() + pkgFail,
			"1", "", "invocation-failed", "fail", "fail", ""},
		{"skipped-subtest", start + run + leaf + goFixtureEvent("skip", goFixturePkg, "TestExact/leaf") +
			pass + pkgPass, "0", "", "", "incomplete", "pass", "incomplete"},
		{"unclosed-unknown-case", start + run + pass + goFixtureEvent("run", goFixturePkg, "TestLater") +
			pkgPass, "0", "", "stream-incomplete", "incomplete", "incomplete", ""},
		{"foreign", strings.ReplaceAll(valid, goFixturePkg, "foreign.example/tools/example"),
			"0", "", "", "incomplete", "incomplete", ""},
		{"wrong-env", valid, "0", "env", "environment-mismatch", "incomplete", "incomplete", ""},
		{"wrong-argv", valid, "0", "argv", "invocation-mismatch", "incomplete", "incomplete", ""},
		{"stale-stage", valid, "0", "stale", "stale-or-mismatched-stage", "incomplete", "incomplete", ""},
		{"duplicate-invocation", valid, "0", "duplicate", "duplicate-invocation",
			"incomplete", "incomplete", ""},
		{"duplicate-with-failure", start + run + failed + pkgFail, "1", "duplicate",
			"duplicate-invocation", "fail", "fail", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := writeCanonicalGoFixture(t, tc.raw, tc.exit, tc.rewrite)
			rows := map[string]canonicalGoRow{}
			for _, row := range obs.Terminals {
				if row.FamilyID != canonicalGoFamily || row.Package != goFixturePkg ||
					rows[row.ID].ID != "" {
					t.Fatalf("unexpected or duplicate row: %+v", row)
				}
				rows[row.ID] = row
			}
			pkg, justCase, child := rows["go-package/"+goFixturePkg], rows[goFixtureCase],
				rows[goFixtureCase+"/leaf"]
			if obs.Reason != tc.wantReason || pkg.Status != tc.wantPackage ||
				justCase.Status != tc.wantCase || (tc.wantLeaf != "" && child.Status != tc.wantLeaf) ||
				rows[goFixtureCase+"Missing"].Status != "incomplete" ||
				pkg.Test != "" || justCase.Test != "TestExact" || child.Test != "TestExact/leaf" {
				t.Fatalf("unexpected projection: %+v", obs)
			}
			if tc.wantCase == "fail" && justCase.Action != "fail" {
				t.Fatalf("bound fail lost to malformed or duplicate evidence: %+v", justCase)
			}
			if tc.rewrite == "env" && (!slices.Equal(obs.Unmatched, []string{"GOFLAGS"}) ||
				strings.Contains(fmt.Sprint(obs), "fixture-private")) {
				t.Fatalf("mismatched flags weren't redacted: %+v", obs)
			}
			if tc.rewrite != "argv" && tc.rewrite != "stale" {
				if obs.RawSHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(tc.raw))) ||
					!slices.Equal(obs.Argv, canonicalGoArgv) || obs.Exit == nil ||
					fmt.Sprint(*obs.Exit) != tc.exit {
					t.Fatalf("wrong raw digest, argv or process exit: %+v", obs)
				}
			}
		})
	}
}

func TestCanonicalGoRetainsBoundOriginal(t *testing.T) {
	raw := goFixtureEvent("start", goFixturePkg, "") +
		goFixtureEvent("run", goFixturePkg, "TestExact") +
		goFixtureEvent("pass", goFixturePkg, "TestExact") +
		goFixtureEvent("pass", goFixturePkg, "")
	for _, tc := range []struct {
		name, mode, enabled string
		duplicate, want     bool
	}{
		{name: "original survives source removal", mode: "full", enabled: "1", want: true},
		{name: "duplicate keeps no original", mode: "full", enabled: "1", duplicate: true},
		{name: "other mode keeps no original", mode: "quick", enabled: "1"},
		{name: "disabled keeps no original", mode: "full", enabled: "0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS", tc.enabled)
			state, source := newCanonicalGoFixture(t, raw, "")
			state.Plan.Schema, state.Plan.Mode = testallplan.SchemaV3, tc.mode
			state.Plan.Profile, state.Plan.Platform = testallplan.FullProfile, testallplan.FullPlatform
			state.PlanSHA = strings.Repeat("a", 64)
			args := append([]string{"0"}, canonicalGoArgv...)
			if err := captureCanonicalGo(state, "nested-go", args); err != nil {
				t.Fatal(err)
			}
			if tc.duplicate && captureCanonicalGo(state, "nested-go", args) == nil {
				t.Fatal("duplicate invocation was accepted")
			}
			if err := os.Remove(source); err != nil {
				t.Fatal(err)
			}
			result := t.TempDir()
			if err := finishCanonicalGo(result, state); err != nil {
				t.Fatal(err)
			}
			original, err := os.ReadFile(filepath.Join(result, canonicalGoOriginalStream))
			if tc.want {
				if err != nil || string(original) != raw {
					t.Fatal("the original stream was not retained exactly")
				}
			} else if !os.IsNotExist(err) {
				t.Fatal("retained or could not check an unapproved original stream")
			}
			var observation canonicalGoReceipt
			if _, err := readShadowJSON(filepath.Join(result, canonicalGoObservation),
				&observation); err != nil {
				t.Fatal(err)
			}
			if tc.duplicate && observation.Reason != "duplicate-invocation" {
				t.Fatal("the observation did not report the duplicate invocation")
			}
		})
	}
}

func TestCanonicalGoOwnerRetainsOriginalAtClose(t *testing.T) {
	raw := goFixtureEvent("start", goFixturePkg, "") +
		goFixtureEvent("run", goFixturePkg, "TestExact") +
		goFixtureEvent("fail", goFixturePkg, "TestExact") +
		goFixtureEvent("fail", goFixturePkg, "")
	for _, change := range []string{"unchanged", "replaced"} {
		t.Run(change, func(t *testing.T) {
			t.Setenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS", "0")
			state, source := newCanonicalGoFixture(t, raw, "")
			state.Plan.Schema, state.Plan.Mode = testallplan.SchemaV3, "full"
			state.Plan.Profile, state.Plan.Platform = testallplan.FullProfile, testallplan.FullPlatform
			state.PlanSHA = strings.Repeat("a", 64)
			if err := captureCanonicalGo(state, "nested-go", append([]string{"1"},
				canonicalGoArgv...)); err != nil {
				t.Fatal(err)
			}
			t.Setenv("TETRA_TEST_ALL_CAPTURE_GO_ORIGINALS", "1")
			if change == "replaced" {
				if err := os.WriteFile(source, []byte(raw+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			result := t.TempDir()
			finishErr := finishCanonicalGo(result, state)
			original, err := os.ReadFile(filepath.Join(result, canonicalGoOriginalStream))
			if change == "replaced" {
				if finishErr == nil || !os.IsNotExist(err) {
					t.Fatalf("replaced original accepted: close %v, retained read %v", finishErr, err)
				}
				return
			}
			if finishErr != nil || err != nil || string(original) != raw {
				t.Fatalf("bound original lost: close %v, retained read %v", finishErr, err)
			}
		})
	}
}

func goFixtureEvent(action, pkg, test string) string {
	raw, _ := json.Marshal(struct {
		Action, Package string
		Test            string `json:",omitempty"`
	}{action, pkg, test})
	return string(raw) + "\n"
}

func goFixtureCacheOutput() string {
	raw, _ := json.Marshal(map[string]string{"Action": "output", "Package": goFixturePkg,
		"Output": "ok  \t" + goFixturePkg + "\t(cached)\n"})
	return string(raw) + "\n"
}

func newCanonicalGoFixture(t *testing.T, raw, rewrite string) (captureState, string) {
	t.Helper()
	scratch := t.TempDir()
	t.Setenv("TETRA_TEST_ALL_NESTED_SCRATCH", scratch)
	for k, v := range canonicalGoEnv {
		if strings.HasPrefix(k, "TETRA_") || k == "GOWORK" || k == "GOENV" {
			t.Setenv(k, v)
		}
	}
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(scratch, "canonical-go")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"GOVERSION": "go1.26.5"}
	for key, value := range canonicalGoEnv {
		env[key] = value
	}
	env["GOWORK"] = filepath.Join(root, "go.work")
	env["GOENV"] = ""
	if rewrite == "env" {
		env["GOFLAGS"] = "-tags=fixture-private"
	}
	if err := captureWrite(dir, "environment.json", env); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "stdout.jsonl")
	if err := os.WriteFile(source, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	family := testallplan.ChildFamily{ID: canonicalGoFamily, ParentStep: "repo test script",
		Protocol: "go-list-and-test-binary.v1", Environment: canonicalGoEnv,
		Coverage: "known-subset", SnapshotSHA256: strings.Repeat("c", 64)}
	family.Required = append(family.Required, testallplan.Child{ID: "go-package/" + goFixturePkg,
		ResultMode: canonicalGoPackage, Target: testallplan.FullPlatform})
	for _, name := range []string{goFixtureCase, goFixtureCase + "/leaf", goFixtureCase + "Missing"} {
		family.Required = append(family.Required, testallplan.Child{ID: name,
			ResultMode: testallplan.ResultRun, Target: testallplan.FullPlatform,
			Assertion: "tools/example/example_test.go"})
	}
	family.RevisionSHA256, err = family.Digest()
	if err != nil {
		t.Fatal(err)
	}
	state := captureState{Plan: testallplan.Plan{
		Identity: testallplan.Identity{AttemptID: "current", CandidateTree: "tree"}},
		PlanSHA: "pinned",
		Nested:  &testallplan.NestedInventory{Families: []testallplan.ChildFamily{family}}}
	return state, source
}

func writeCanonicalGoFixture(t *testing.T, raw, exit, rewrite string) canonicalGoReceipt {
	t.Helper()
	state, _ := newCanonicalGoFixture(t, raw, rewrite)
	args := append([]string{exit}, canonicalGoArgv...)
	if rewrite == "argv" {
		args[len(args)-1] = "-timeout=wrong"
	}
	if rewrite == "stale" {
		stale := state
		stale.Plan.AttemptID = "stale"
		if err := captureCanonicalGo(stale, "nested-go", args); err != nil {
			t.Fatal(err)
		}
	} else if err := captureCanonicalGo(state, "nested-go", args); err != nil {
		t.Fatal(err)
	}
	if rewrite == "duplicate" && captureCanonicalGo(state, "nested-go", args) == nil {
		t.Fatal("duplicate invocation was accepted")
	}
	result := t.TempDir()
	if err := finishCanonicalGo(result, state); err != nil {
		t.Fatal(err)
	}
	var observed canonicalGoReceipt
	_, err := readShadowJSON(filepath.Join(result, canonicalGoObservation), &observed)
	if err != nil || observed.captureIdentity != state.identity() ||
		observed.FamilyRevision != state.Nested.Families[0].RevisionSHA256 {
		t.Fatalf("receipt identity does not bind current attempt: %+v: %v", observed, err)
	}
	return observed
}
