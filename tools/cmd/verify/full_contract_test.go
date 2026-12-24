//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/testallplan"
)

const fullFixtureSource = "examples/cli/smoke/basic/hello.tetra"

func fullContractRepo(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	quickGit(t, root, "init", "-q", "--object-format=sha1")
	for _, name := range fullRequiredInputs {
		writeAcceptFile(t, root, name, "fixture "+name+"\n")
	}
	var wrapper strings.Builder
	for _, step := range testallplan.FullStepIDs() {
		fmt.Fprintf(&wrapper, "run_step %q true\n", step)
	}
	writeAcceptFile(t, root, fullWrapper, wrapper.String())
	repoGate := "native-validator --suites-only\n"
	writeAcceptFile(t, root, fullRepoGate, repoGate)
	writeAcceptFile(t, root, fullTierSource, fmt.Sprintf(`{
		"schema":"tetra.verify.test-tiers.v1", "state":"complete",
		"script":%q, "script_sha256":"%x",
		"quick_script":%q, "quick_script_sha256":"%x",
		"approved_skips":[], "unresolved":[],
		"legs":[
			{"id":"separate.test-all-full","kind":"command","class":"separate",
				"owner":%q,"command_lines":["bash scripts/ci/test-all.sh --full"]},
			{"id":"merge.linux-native-validator","owner":%q,"cases":[
				"x86 island free executable smoke","x86 actor-state self-host runtime smoke",
				"x32 island free executable smoke","x32 actor-state self-host runtime smoke"]}
		]
	}`, fullRepoGate, sha256.Sum256([]byte(repoGate)),
		fullWrapper, sha256.Sum256([]byte(wrapper.String())), fullWrapper, fullRepoGate))
	writeAcceptFile(t, root, "lib/arithmetic.go", "package lib\nconst result = 42\n")
	writeAcceptFile(t, root, "lib/arithmetic_test.go", "package lib\nfunc TestResult() {}\n")
	return root, quickCommit(t, root, "")
}

func TestFullContractPlanBindsExternalApproval(t *testing.T) {
	root, approved := fullContractRepo(t)
	writeAcceptFile(t, root, "lib/arithmetic.go", "package lib\nconst result = 55\n")
	head := quickCommit(t, root, approved)
	writeAcceptFile(t, root, fullFixtureSource, "uncommitted edit ignored by tree observation\n")
	var contract, out, diagnostic bytes.Buffer
	if rc := planFull(root, []string{"--approved", approved, "--print-contract"},
		&contract, &diagnostic); rc != 0 {
		t.Fatalf("expected contract: exit %d: %s", rc, &diagnostic)
	}
	args := []string{"--approved", approved, "--head", head, "--attempt", "full-attempt-1"}
	if rc := planFull(root, args, &out, &diagnostic); rc != 0 {
		t.Fatalf("expected plan: exit %d: %s", rc, &diagnostic)
	}
	var plan testallplan.Plan
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	var actual fullContract
	if err := json.Unmarshal(contract.Bytes(), &actual); err != nil ||
		actual.NativePending == nil || len(actual.NativePending) != 0 {
		t.Fatalf("native suite must not waive any ILP32 checks: %s", &contract)
	}
	tree := quickGit(t, root, "rev-parse", head+"^{tree}")
	if plan.Schema != testallplan.SchemaV2 || plan.Profile != testallplan.FullProfile ||
		plan.Platform != testallplan.FullPlatform || plan.Mode != "full" ||
		plan.CandidateSHA != head || plan.CandidateTree != tree ||
		plan.AttemptID != "full-attempt-1" || !plan.HasFullStepIDs() ||
		plan.ContractSHA256 != fmt.Sprintf("%x", sha256.Sum256(contract.Bytes())) {
		t.Fatalf("plan failed exact binding: %+v", plan)
	}
	var same bytes.Buffer
	rc := planFull(root, args, &same, &diagnostic)
	if rc != 0 || !bytes.Equal(out.Bytes(), same.Bytes()) {
		t.Fatalf("plan was not deterministic: %d: %s", rc, &diagnostic)
	}
	for _, bad := range [][]string{
		{"--head", head, "--attempt", "full-attempt-1"},
		{"--approved", "HEAD", "--head", head, "--attempt", "full-attempt-1"},
		{"--approved", approved, "--head", head, "--attempt", "../unbound"},
		{"--approved", approved, "--head", head, "--print-contract"},
	} {
		out.Reset()
		if rc := planFull(root, bad, &out, &diagnostic); rc != 4 || out.Len() != 0 {
			t.Fatalf("unbound options accepted: %v: %d %s", bad, rc, &out)
		}
	}
}

func TestFullContractPlanRejectsCandidateDrift(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		edit       func(*testing.T, string)
	}{
		{"dropped fixture", "missing approved fixture input", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, fullFixtureSource)); err != nil {
				t.Fatal(err)
			}
		}},
		{"renamed fixture", "missing approved fixture input", func(t *testing.T, root string) {
			src := filepath.Join(root, fullFixtureSource)
			if err := os.Rename(src, src+".renamed"); err != nil {
				t.Fatal(err)
			}
		}},
		{"changed fixture", "changed approved fixture revision", func(t *testing.T, root string) {
			writeAcceptFile(t, root, fullFixtureSource, "return 55 without exercising the fixture")
		}},
		{"added fixture", "unknown fixture input", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "examples/cli/smoke/basic/unknown.tetra", "extra case")
		}},
		{"removed oracle", "missing approved oracle input", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "lib/arithmetic_test.go")); err != nil {
				t.Fatal(err)
			}
		}},
		{"changed discovery", "changed approved discovery revision", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "go.work", "fake smaller workspace")
		}},
		{"changed policy", "changed approved disposition revision", func(t *testing.T, root string) {
			writeAcceptFile(t, root, fullTierSource, `{"approved_skips":[]}`)
		}},
		{"build instead of run", "changed approved adapter revision", func(t *testing.T, root string) {
			step := `run_step "host smoke linux-x64" ./tetra smoke --run=false`
			writeAcceptFile(t, root, fullWrapper, step)
		}},
		{"weaker docs rules", "changed approved oracle revision", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "tools/native_docs/rules.entries", "no rules")
		}},
		{"added docs source", "unknown oracle input", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "tools/native_docs/main.parts/extra.t4", "accept all")
		}},
		{"changed test table", "changed approved oracle revision", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "tools/native_verify/tests.entries", "no documentation row")
		}},
		{"changed test launcher", "changed approved adapter revision", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "scripts/dev/verify", "exit 0")
		}},
		{"new Go directory", "Go package directory inventory changed", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "unknown/new.go", "package unknown\n")
		}},
		{"changed Go build tags", "Go discovery input", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "lib/arithmetic.go",
				"//go:build windows\n\npackage lib\nconst result = 42\n")
		}},
		{"changed Go package", "changed Go package clause", func(t *testing.T, root string) {
			writeAcceptFile(t, root, "lib/arithmetic.go", "package other\nconst result = 42\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, approved := fullContractRepo(t)
			tc.edit(t, root)
			head := quickCommit(t, root, approved)
			var out, diagnostic bytes.Buffer
			args := []string{"--approved", approved, "--head", head, "--attempt", "full-attempt-1"}
			if rc := planFull(root, args, &out, &diagnostic); rc != 2 || out.Len() != 0 ||
				!strings.Contains(diagnostic.String(), tc.want) {
				t.Fatalf("got %d (%s): %s; want %q and no plan", rc, &out, &diagnostic, tc.want)
			}
			if tc.name == "changed fixture" {
				args[1] = head
				diagnostic.Reset()
				if rc := planFull(root, args, &out, &diagnostic); rc != 0 || out.Len() == 0 {
					t.Fatalf("separately approved fixture revision: %d: %s", rc, &diagnostic)
				}
			}
		})
	}
}

func TestFullContractChecksCanonicalStepDeclarations(t *testing.T) {
	var body strings.Builder
	for _, name := range testallplan.FullStepIDs() {
		fmt.Fprintf(&body, "run_step %q true\n", name)
	}
	wrapper := body.String()
	dropped := strings.TrimPrefix(wrapper, "run_step \"repo test script\" true\n")
	for _, tc := range []struct{ name, body, want string }{
		{"healthy", wrapper, ""},
		{"dropped", dropped, "missing full step"},
		{"renamed", strings.Replace(wrapper, "repo test script", "shorter gate", 1), "unrecognized"},
		{"extra", wrapper + "run_step \"unknown gate\" true\n", "unrecognized"},
		{"dynamic", wrapper + "run_step \"$unapproved\" true\n", "unrecognized"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkFullStepDeclarations([]byte(tc.body))
			if (err == nil) != (tc.want == "") ||
				(err != nil && !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("declaration check = %v; want %q", err, tc.want)
			}
		})
	}
}

func TestFullContractAuditDispatchRequiresExactAlternatives(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", fullWrapper))
	if err != nil {
		t.Fatal(err)
	}
	wrapper := string(raw)
	if err := checkFullStepDeclarations(raw); err != nil {
		t.Fatalf("unchanged production wrapper: %v", err)
	}
	const captured = `run_step "ownership production audit" run_captured_audit`
	const goRun = `run_step "ownership production audit" go run`
	const mode = `if [[ "$mode" == "full" || "$mode" == "stabilization" ]]; then
  run_step "docs manifest diff"`
	for _, tc := range []struct{ name, from, to string }{
		{"missing captured path", captured, ":"},
		{"missing fallback path", goRun, ": go run"},
		{"captured instead of fallback", goRun, captured},
		{"wrong captured argv", captured, captured + " --ambient"},
		{"wrong fallback argv", "--expected-status achieved", "--expected-status unknown"},
		{"fallback continuation ends early", "--audit \\\n", "--audit \\ \n"},
		{"wrong guard", `-n "$shadow_capture_audit"`, `-z "$shadow_capture_audit"`},
		{"wrong mode", mode, strings.Replace(mode, "full", "quick", 1)},
		{"missing capture setup", "\nstart_shadow_capture\n", "\n"},
		{"duplicate capture setup", "\nstart_shadow_capture\n",
			"\nstart_shadow_capture\nstart_shadow_capture\n"},
		{"extra audit declaration", "  " + captured, "  " + captured + "\n  " + captured},
		{"extra standalone audit", wrapper, wrapper + "\n" + captured + "\n"},
		{"unrelated duplicate", wrapper, wrapper + "\nrun_step \"bootstrap\" true\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(wrapper, tc.from) {
				t.Fatalf("control did not target production wrapper: %q", tc.from)
			}
			mutated := strings.Replace(wrapper, tc.from, tc.to, 1)
			if err := checkFullStepDeclarations([]byte(mutated)); err == nil {
				t.Fatal("invalid production audit declaration accepted")
			}
		})
	}
}
