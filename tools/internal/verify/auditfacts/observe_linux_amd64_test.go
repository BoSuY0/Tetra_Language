//go:build linux && amd64

package auditfacts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"tetra_language/tools/internal/verify/answer"
	"tetra_language/tools/internal/verify/testallplan"
)

func TestObservePinnedOwnershipAudit(t *testing.T) {
	source := []byte("# Ownership audit fixture\n\nStatus: not achieved.\n")
	req := auditFixture(t, source)
	pinned := req
	var successful Observation
	t.Run("real retained failure", func(t *testing.T) {
		t.Setenv("UNRELATED_AUDIT_FIXTURE_ENV", "must-not-be-inherited")
		var err error
		successful, err = Observe(context.Background(), req)
		f := successful.Facts
		if err != nil || f.Status != "failed" || f.Reason != "" || f.Input == nil ||
			f.Launch == nil || f.Terminal == nil || f.Diagnostic == nil {
			t.Fatalf("real known failure was not bound: %+v, %v", f, err)
		}
		if f.TestAllIdentity != req.Identity || f.Step != answer.TestAllAuditStep ||
			f.ResultMode != testallplan.ResultGate || f.Target != answer.TestAllAuditTarget ||
			f.Launch.Path != executableFDPath || !slices.Equal(f.Launch.Argv, answer.TestAllAuditArgv()) ||
			!slices.Equal(f.Launch.Env, answer.TestAllAuditEnv()) ||
			f.Launch.Executable.SHA256 != req.AuditBinarySHA ||
			f.Launch.Toolchain != answer.TestAllAuditToolchain {
			t.Fatalf("actual invocation identity differs: %+v", f)
		}
		if f.Input.LogicalPath != answer.TestAllAuditPath || f.Input.Artifact.SHA256 != digest(source) ||
			f.Input.Read != "sealed-inode-open-access-close" || !gitOID.MatchString(f.Input.GitBlob) {
			t.Fatalf("actual immutable document not bound: %+v", f.Input)
		}
		if f.Terminal.ExitCode != 1 || f.Terminal.MonotonicDurationNS <= 0 ||
			f.Terminal.StartedAt.IsZero() || f.Terminal.EndedAt.Before(f.Terminal.StartedAt) {
			t.Fatalf("no observed clock/exit: %+v", f.Terminal)
		}
		for _, artifact := range []Artifact{f.Launch.Executable, f.Input.Artifact, *f.Diagnostic} {
			if !retainedMatch(successful.Directory, artifact, limitTool) {
				t.Fatalf("retained bytes don't match their digest: %+v", artifact)
			}
		}
		diagnostic := fixtureRead(t, filepath.Join(successful.Directory, diagnosticName))
		if !bytes.Contains(diagnostic, []byte("audit status = not-achieved, want achieved")) {
			t.Fatalf("did not run the stock semantic validator: %q", diagnostic)
		}
		raw := fixtureRead(t, filepath.Join(successful.Directory, FactsFile))
		if bytes.Contains(raw, []byte("must-not-be-inherited")) {
			t.Fatal("receipt retained ambient environment data")
		}
		if err := os.Remove(filepath.Join(successful.Directory, diagnosticName)); err != nil {
			t.Fatal(err)
		}
		if retainedMatch(successful.Directory, *f.Diagnostic, limitDocument) {
			t.Fatal("missing diagnostics still available")
		}
		var disk Facts
		if err := json.Unmarshal(fixtureRead(t, filepath.Join(successful.Directory, FactsFile)),
			&disk); err != nil || !reflect.DeepEqual(disk, f) {
			t.Fatalf("bound terminal changed with unrelated diagnostic loss: %+v %v", disk, err)
		}
		t.Logf("actual exit=%d start=%s end=%s monotonic_ns=%d "+
			"input=%s (%d bytes) diagnostic=%s (%d bytes)",
			f.Terminal.ExitCode, f.Terminal.StartedAt.Format(time.RFC3339Nano),
			f.Terminal.EndedAt.Format(time.RFC3339Nano), f.Terminal.MonotonicDurationNS,
			f.Input.Artifact.SHA256, f.Input.Artifact.Bytes, f.Diagnostic.SHA256, f.Diagnostic.Bytes)
	})
	if successful.Facts.Status == "failed" {
		t.Run("no replay or repair after claim", func(t *testing.T) {
			repeat, err := Observe(context.Background(), pinned)
			if err == nil || repeat.Directory != "" || repeat.Facts.Launch != nil {
				t.Fatalf("a used attempt was launched again: %+v %v", repeat, err)
			}
			if _, err := os.Lstat(filepath.Join(successful.Directory, diagnosticName)); !os.IsNotExist(err) {
				t.Fatalf("duplicate call remade diagnostics: %v", err)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		reason string
		set    func(*testing.T, *Request)
	}{
		{"wrong executable pin", "inputs-unavailable", func(t *testing.T, req *Request) {
			req.AuditBinarySHA = strings.Repeat("e", 64)
		}},
		{"nonvalidator with matching digest", "inputs-unavailable", func(t *testing.T, req *Request) {
			req.AuditBinary = filepath.Join(t.TempDir(), answer.TestAllAuditExecutable)
			raw := []byte("not a validator")
			fixtureWrite(t, req.AuditBinary, raw)
			req.AuditBinarySHA = digest(raw)
		}},
		{"executable comes from output root", "invalid-context", func(t *testing.T, req *Request) {
			path := filepath.Join(req.PrivateScratch, answer.TestAllAuditExecutable)
			if err := os.Link(req.AuditBinary, path); err != nil {
				t.Fatal(err)
			}
			req.AuditBinary = path
		}},
		{"changed worktree input", "inputs-unavailable", func(t *testing.T, req *Request) {
			path := filepath.Join(req.Repository, answer.TestAllAuditPath)
			fixtureWrite(t, path, []byte("different"))
			t.Cleanup(func() { fixtureWrite(t, path, source) })
		}},
		{"symlink even with exact bytes", "inputs-unavailable", func(t *testing.T, req *Request) {
			path := filepath.Join(req.Repository, answer.TestAllAuditPath)
			other := filepath.Join(t.TempDir(), "same.md")
			fixtureWrite(t, other, source)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(other, path); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				fixtureWrite(t, path, source)
			})
		}},
		{"wrong expected tree", "inputs-unavailable", func(t *testing.T, req *Request) {
			req.Identity.CandidateTree = strings.Repeat("f", 40)
		}},
		{"other route", "invalid-context", func(t *testing.T, req *Request) {
			req.Identity.Mode = "stabilization"
		}},
		{"shared scratch", "invalid-context", func(t *testing.T, req *Request) {
			req.PrivateScratch = t.TempDir()
			if err := os.Chmod(req.PrivateScratch, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := pinned
			req.Identity.AttemptID = "fixture-" + strings.ReplaceAll(tc.name, " ", "-")
			tc.set(t, &req)
			obs, err := Observe(context.Background(), req)
			if err == nil || obs.Facts.Status != "incomplete" || obs.Facts.Reason != tc.reason ||
				obs.Facts.Launch != nil || obs.Facts.Terminal != nil || obs.Facts.Input != nil {
				t.Fatalf("invented a launch or executed input: %+v %v", obs, err)
			}
		})
	}
	t.Run("abandoned claim", func(t *testing.T) {
		req := pinned
		req.Identity.AttemptID = "fixture-crashed-before-terminal"
		dir := filepath.Join(req.PrivateScratch, "audit-"+digest([]byte(req.Identity.AttemptID)))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		obs, err := Observe(context.Background(), req)
		if err == nil || obs.Facts.Status != "incomplete" || obs.Facts.Terminal != nil ||
			obs.Directory != "" {
			t.Fatalf("an abandoned claim acquired a terminal: %+v %v", obs, err)
		}
		if _, err := os.Lstat(filepath.Join(dir, FactsFile)); !os.IsNotExist(err) {
			t.Fatalf("abandoned attempt invented a receipt: %v", err)
		}
	})
}

func TestAuditObserverRefusesUncertainFacts(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Millisecond)
	if measuredTerminal(now, later, 1) == nil || measuredTerminal(now, now, 0) != nil ||
		measuredTerminal(now.Round(0), later, 0) != nil || measuredTerminal(later, now, 0) != nil ||
		measuredTerminal(now, later, -1) != nil || measuredTerminal(time.Time{}, later, 0) != nil {
		t.Fatal("missing clock, missing exit or backwards interval qualified")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	facts := Facts{}
	for _, ctx := range []context.Context{ctx, context.Background()} {
		_, err := runAudit(ctx, dir, []byte("not an executable"), []byte("input"), Artifact{}, &facts)
		if err == nil || facts.Launch != nil || facts.Terminal != nil {
			t.Fatalf("pre-launch failure invented a terminal: %+v %v", facts, err)
		}
	}
	sealed, err := sealAuditFile(documentName, []byte("input"), 0o400)
	if err != nil {
		t.Fatal(err)
	}
	defer sealed.Close()
	queue, watch, err := watchAuditInput(sealed)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(queue)
	if observedAuditRead(queue, watch) {
		t.Fatal("the staged sealed input was treated as read without a read event")
	}
	path := fmt.Sprintf("/proc/self/fd/%d", sealed.Fd())
	for range 2 {
		_ = fixtureRead(t, path)
	}
	if observedAuditRead(queue, watch) {
		t.Fatal("an ambiguous read stream qualified")
	}
	var out boundedOutput
	big := bytes.NewBuffer(make([]byte, limitDocument+1))
	if _, err := io.Copy(&out, big); err != nil || !out.exceeded || len(out.Bytes()) > limitDocument {
		t.Fatal("over-limit diagnostic was not bounded")
	}
	input, err := retain(dir, documentName, []byte("input"))
	if err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(dir, documentName)
	if err := os.Chmod(saved, 0o600); err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, saved, []byte("other"))
	if err := os.Chmod(saved, 0o400); err != nil {
		t.Fatal(err)
	}
	if retainedMatch(dir, input, limitDocument) {
		t.Fatal("changed artifact bytes remained eligible")
	}
}

func auditFixture(t *testing.T, raw []byte) Request {
	t.Helper()
	repo, scratch, dir := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Chmod(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(dir, answer.TestAllAuditExecutable)
	checkout, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-buildvcs=false", "-o", executable,
		"./tools/internal/repocmd/validate-ownership-audit")
	build.Dir = checkout
	build.Env = append(os.Environ(), "GOTOOLCHAIN=go1.26.5", "GOEXPERIMENT=nodwarf5",
		"GOPROXY=off", "GOSUMDB=off", "GOFLAGS=", "CGO_ENABLED=0", "GOAMD64=v1")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build exactly the checked-in validator: %v\n%s", err, output)
	}
	doc := filepath.Join(repo, answer.TestAllAuditPath)
	if err := os.MkdirAll(filepath.Dir(doc), 0o700); err != nil {
		t.Fatal(err)
	}
	fixtureWrite(t, doc, raw)
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("/usr/bin/git", args...)
		cmd.Dir, cmd.Stdin = repo, strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("fixture Git: %v: %s", err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-q", "--object-format=sha1")
	git("", "add", "--", answer.TestAllAuditPath)
	tree := git("", "write-tree")
	stamp := "fixture <fixture@example.test> 1700000000 +0000\n"
	commit := git("tree "+tree+"\nauthor "+stamp+"committer "+stamp+"\naudit fixture\n",
		"hash-object", "-w", "-t", "commit", "--stdin")
	git("", "update-ref", "HEAD", commit)
	return Request{Identity: answer.TestAllIdentity{CandidateSHA: commit, CandidateTree: tree,
		AttemptID: "fixture-once", Profile: testallplan.FullProfile, Mode: "full",
		PlanSHA256: digest([]byte("fixture context only"))}, Repository: repo,
		PrivateScratch: scratch, AuditBinary: executable,
		AuditBinarySHA: digest(fixtureRead(t, executable))}
}

func fixtureRead(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func fixtureWrite(t *testing.T, path string, raw []byte) {
	t.Helper()
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
