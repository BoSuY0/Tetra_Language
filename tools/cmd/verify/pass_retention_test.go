package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/compose"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestNoRetainPassOptionsAndRequest(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing fresh", nil, "requires --fresh"},
		{"record", []string{"--fresh", "--record"}, "cannot be combined"},
		{"mutate", []string{"--fresh", "--mutate"}, "cannot be combined"},
		{"own", []string{"--fresh", "--own", "p/p_test.go"}, "cannot be combined"},
		{"run ID", []string{"--fresh", "--run=20261118T010203-0123456789abcdef"}, "cannot be combined"},
		{"retain", []string{"--fresh", "--retain-pass"}, "cannot be combined"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"TestOne", "--no-retain-pass"}, tc.args...)
			if _, err := parseOptions(args); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted error about %s, got %v", tc.want, err)
			}
		})
	}
	args := []string{"TestOne", "--fresh", "--jsonl", "--no-wait", "--fail-fast"}
	plain, err := parseOptions(args)
	if err != nil || plain.NoRetainPass {
		t.Fatalf("default options changed: %+v, %v", plain, err)
	}
	plainRequest, err := json.Marshal(spec{Options: plain})
	if err != nil || strings.Contains(string(plainRequest), "no_retain_pass") {
		t.Fatalf("default request should omit the new option: %s, %v", plainRequest, err)
	}
	opts, err := parseOptions(append(args, "--no-retain-pass"))
	if err != nil || !opts.NoRetainPass || !opts.Fresh || !opts.JSONL ||
		!opts.NoWait || !opts.FailFast {
		t.Fatalf("options = %+v, %v", opts, err)
	}
	raw, err := json.Marshal(spec{Options: opts})
	var restored spec
	if err != nil || decodeJSON(raw, &restored) != nil || !restored.Options.NoRetainPass ||
		restored.Options.validatePassRetention() != nil {
		t.Fatalf("request lost the opt-in: %s, %v", raw, err)
	}
}

func TestRunRejectsEmptyRunID(t *testing.T) {
	const run = "20261118T010203-0123456789abcdef"
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"after opt-in", []string{"--fresh", "--no-retain-pass", "TestOne", "--run="}},
		{"before opt-in", []string{"--run=", "TestOne", "--no-retain-pass", "--fresh"}},
		{"without opt-in", []string{"TestOne", "--run="}},
		{"before another run ID", []string{"--run=", "--run=" + run}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseOptions(tc.args); err == nil || err.Error() != "--run requires a run ID" {
				t.Fatalf("empty run ID returned %v", err)
			}
		})
	}
	if opts, err := parseOptions([]string{"--run=" + run, "--jsonl"}); err != nil || opts.Run != run ||
		!opts.JSONL {
		t.Fatalf("valid run ID returned %+v, %v", opts, err)
	}
}

func TestNoRetainPassRefusesLiveTree(t *testing.T) {
	root := t.TempDir()
	writePassRetentionFixture(t, root)
	oldFS := filesystemIsBtrfs
	t.Cleanup(func() { filesystemIsBtrfs = oldFS })
	filesystemIsBtrfs = func(string) (bool, error) { return false, nil }
	opts := options{Fresh: true, NoRetainPass: true, Selectors: []string{"TestOne"}}
	var refusal *refused
	if _, _, _, _, err := checkInputs(root, opts); !errors.As(err, &refusal) ||
		refusal.Error() != noRetainPassNeedsSlot {
		t.Fatalf("preflight did not refuse live fallback: %v", err)
	}
	dir := t.TempDir()
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	r := ledger.Receipt{Status: "incomplete"}
	runOwner(context.Background(), spec{Root: root, Options: opts}, dir, log, &r)
	if r.Status != "refused" || r.Image != "" || len(r.Warnings) != 1 ||
		r.Warnings[0] != noRetainPassNeedsSlot {
		t.Fatalf("owner did not refuse live fallback: %+v", r)
	}
}

func writePassRetentionFixture(t *testing.T, root string) {
	t.Helper()
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[".cache"],` +
		`"writable_input_exceptions":[".cache/.ignore"]}`
	for name, body := range map[string]string{
		".gitignore":                           "/.cache/\n",
		".cache/.ignore":                       "fixture exception\n",
		"go.mod":                               "module tetra_language\n\ngo 1.20\n",
		"scripts/ci/verify-slot-manifest.json": manifest,
		"scripts/ci/test-tiers.json":           `{"schema":"tetra.verify.test-tiers.v1"}`,
		"p/p_test.go": "package p\nimport \"testing\"\n" +
			"func TestOne(t *testing.T) {}\n" +
			"func TestBroken(t *testing.T) { t.Fatal(\"fixture failure\") }\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		cmd.Env = envWith(os.Environ(), map[string]string{
			"GIT_CONFIG_GLOBAL":   "/dev/null",
			"GIT_CONFIG_NOSYSTEM": "1",
		})
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	git("init", "-q", "--template=")
	git("add", ".")
	git("add", "-f", ".cache/.ignore")
	git(
		"-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "Fixture",
	)
}

type privatePassRetentionExecutor struct{ moduleCache string }

func (e privatePassRetentionExecutor) Run(
	ctx context.Context, job verifyexec.Job,
) (verifyexec.Outcome, error) {
	job.Argv[0] = filepath.Join(runtime.GOROOT(), "bin/go")
	job.Env = envWith(job.Env, map[string]string{"GOMODCACHE": e.moduleCache, "GOWORK": "off"})
	return (verifyexec.Direct{}).Run(ctx, job)
}

func TestNoRetainPassSealedReceiptsAndFailureImage(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set TETRA_MUTATION_TEST_DIR to a private Btrfs fixture directory")
	}
	root, err := os.MkdirTemp(base, "pass-retention-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	writePassRetentionFixture(t, root)
	for _, rel := range []string{
		".cache/verify/gocache/1", ".cache/verify/gotmp/1",
		".cache/private-module-cache",
	} {
		if err := os.MkdirAll(filepath.Join(root, rel), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest, err := slot.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	oldServices, oldColdLock := services, imageRetentionColdLock
	t.Cleanup(func() { services, imageRetentionColdLock = oldServices, oldColdLock })
	services = verify.Services{
		Executor: privatePassRetentionExecutor{filepath.Join(root, ".cache/private-module-cache")},
	}
	imageRetentionColdLock = filepath.Join(root, ".cache/private-cold.lock")
	clean := func(t *testing.T, path string) {
		t.Helper()
		t.Cleanup(func() {
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				return
			} else if err != nil {
				t.Error(err)
				return
			}
			identity, err := slot.RetainedIdentity(context.Background(), path)
			if err == nil {
				err = slot.CleanupRetained(context.Background(), path, identity, manifest.Scratch)
			}
			if err != nil {
				t.Errorf("remove private fixture %s: %v", path, err)
			}
		})
	}
	// The unarchived pass already has the shared change. The failure notice
	// includes it only when it compares against the earlier retained pass.
	wantChanged := []string{"p/failure-change.txt", "p/shared-change.txt"}
	var retainedGreen, previousImage string
	for i, tc := range []struct {
		name, test, wantStatus, addedPath string
		optOut, wantImage                 bool
	}{
		{"retain passing image by request", "TestOne", "passed", "", false, true},
		{"omit passing image by default", "TestOne", "passed", "p/shared-change.txt", false, false},
		{"opt-in retains failing image", "TestBroken", "failed", "p/failure-change.txt", true, true},
	} {
		id := fmt.Sprintf("20261118T010203-%016x", i)
		dest := filepath.Join(root, ".cache/verify/images", id)
		clean(t, dest)
		t.Run(tc.name, func(t *testing.T) {
			if tc.addedPath != "" {
				if err := os.WriteFile(
					filepath.Join(root, tc.addedPath), []byte("fixture change\n"), 0o600,
				); err != nil {
					t.Fatal(err)
				}
			}
			var greenInventory []byte
			if !tc.wantImage && tc.wantStatus == "passed" {
				var err error
				greenInventory, err = os.ReadFile(imageInventory(root))
				if err != nil {
					t.Fatal(err)
				}
			}
			dir, _ := runDir(root, id)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "owner.lock"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			source := filepath.Join(root, ".cache/v/1")
			clean(t, source)
			request := spec{Root: root, ID: id, Subscriber: "fixture", Manifest: &manifest, Options: options{
				Selectors: []string{tc.test}, Fresh: true, NoRetainPass: tc.optOut,
				RetainPass: tc.wantImage && tc.wantStatus == "passed",
				NoWait:     true, Budget: 2 * time.Minute,
			}}
			var err error
			request.Tests, _, err = selected(root, request.Options)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "request.json"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			ctx, cancel := context.WithTimeout(context.Background(), request.Options.Budget)
			defer cancel()
			r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", CheckClass: "quick", Run: id,
				Owner: request.Subscriber, Status: "incomplete", Started: time.Now()}
			runOwner(ctx, request, dir, log, &r)
			omitted := !tc.wantImage && tc.wantStatus == "passed"
			if !r.Sealed || r.Status != tc.wantStatus || r.PassImageOmitted != omitted ||
				(r.RetainedImage != "") != tc.wantImage || r.ScratchInventoryDigest == "" ||
				len(r.Results) != 1 || r.Results[0].Status != tc.wantStatus || len(r.EnforcedRules) != 0 {
				stderr, _ := os.ReadFile(filepath.Join(dir, "stderr.log"))
				results, _ := os.ReadFile(filepath.Join(dir, "results.jsonl"))
				t.Fatalf("unexpected %s receipt: %s; results=%+v; warnings=%v\n%s\n%s",
					tc.wantStatus, r.Status, r.Results, r.Warnings, stderr, results)
			}
			if r.Image == "" || r.Image == previousImage {
				t.Fatalf("expected a distinct sealed image: %q", r.Image)
			}
			previousImage = r.Image
			if tc.wantStatus == "passed" && !omitted {
				retainedGreen = id
			}
			if tc.wantStatus == "failed" {
				preparePassRetentionNotice(t, ctx, request, r, log, retainedGreen, wantChanged)
			}
			if err := log.Append(ledger.Event{Kind: "end", Status: r.Status}); err != nil {
				t.Fatal(err)
			}
			if err := publishQuickReceipt(root, dir, &r, false); err != nil {
				t.Fatal(err)
			}
			if got, err := ledger.ReadReceipt(dir); err != nil || got.PassImageOmitted != omitted {
				t.Fatalf("durable receipt: %+v, %v", got, err)
			}
			if tc.wantStatus == "failed" {
				checkPassRetentionNotice(t, request, r, dir, wantChanged)
			}
			output, code := captureShow(t, root, id, false, false)
			const note = "note: passing image was not retained"
			if code != ownerExitCode(tc.wantStatus) || strings.Contains(output, note) != omitted {
				t.Fatalf("show code %d: %s", code, output)
			}
			output, _ = captureShow(t, root, id, false, true)
			if strings.Contains(output, `"pass_image_omitted":true`) != omitted {
				t.Fatalf("JSON receipt: %s", output)
			}
			if omitted {
				if _, err := os.Lstat(dest); !os.IsNotExist(err) {
					t.Fatalf("unneeded artifact was created: %s: %v", dest, err)
				}
				if raw, err := os.ReadFile(imageInventory(root)); err != nil ||
					!bytes.Equal(raw, greenInventory) {
					t.Fatalf("omitting an image changed the previous green inventory: %v", err)
				}
				checkNoRetainPassIntegrity(t, request, r, source, manifest)
			} else {
				if err := compose.VerifyImage(ctx, dest, r, manifest); err != nil {
					t.Fatalf("retained image cannot be verified: %v", err)
				}
				raw, err := os.ReadFile(imageInventory(root))
				if err != nil || !strings.Contains(string(raw), id) {
					t.Fatalf("inventory does not include retained image: %v", err)
				}
			}
			if tc.wantStatus == "failed" {
				restored := filepath.Join(root, ".cache/private-repro-slot")
				clean(t, restored)
				s := reservedSlot{path: restored, marker: filepath.Join(root, ".cache/private-repro.marker")}
				if err := prepareReproSlot(ctx, &s, r, manifest); err != nil {
					t.Fatalf("could not restore the retained failure: %v", err)
				}
				if err := compose.VerifyImage(ctx, s.path, r, manifest); err != nil {
					t.Fatalf("restored failure changed identity: %v", err)
				}
			}
		})
	}
}

func preparePassRetentionNotice(t *testing.T, ctx context.Context, req spec, r ledger.Receipt,
	log *ledger.Writer, green string, want []string,
) {
	t.Helper()
	// In production the process holds this lease until exit. Release this
	// fixture's lease before removing the private images.
	key := filepath.Join(req.Root, ".cache/verify/image-leases", green+".lock")
	t.Cleanup(func() {
		imageLeases.Lock()
		defer imageLeases.Unlock()
		if lease := imageLeases.files[key]; lease != nil {
			if err := lease.Close(); err != nil {
				t.Error(err)
			}
			delete(imageLeases.files, key)
		}
	})
	changed, err := changedSinceGreen(ctx, req, r)
	if err != nil || !slices.Equal(changed, want) {
		t.Fatalf("changes since retained green %s = %v, want %v: %v", green, changed, want, err)
	}
	if err := prepareFailureNotices(req, r, false, changed, log); err != nil {
		t.Fatal(err)
	}
}

func checkPassRetentionNotice(t *testing.T, req spec, r ledger.Receipt, dir string, want []string) {
	t.Helper()
	if err := recoverNotices(req.Root, req.ID); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(req.Root, ".cache/verify/notice-recovery", req.ID+".json")
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatalf("failure notice recovery marker remains: %v", err)
	}
	store := noticeStore(req.Root)
	pending, err := store.Pending(req.Subscriber)
	if err != nil || len(pending) != 1 {
		t.Fatalf("pending notices = %v: %v", pending, err)
	}
	n := pending[0]
	if n.ID != req.ID+":"+r.Results[0].ID || n.Test != r.Results[0].ID || n.Image != r.Image ||
		n.Evidence != filepath.Join(dir, "results.jsonl") || !slices.Equal(n.ChangedFiles, want) {
		t.Fatalf("unexpected stored failure notice: %+v", n)
	}
	var output bytes.Buffer
	if err := replayNotices(req.Root, req.Subscriber, &output, false); err != nil ||
		!strings.HasSuffix(
			output.String(), "changed files since last green: "+strings.Join(want, ", ")+"\n",
		) {
		t.Fatalf("failure notice replay = %q: %v", output.String(), err)
	}
	if remaining, err := store.Pending(req.Subscriber); err != nil || len(remaining) != 0 {
		t.Fatalf("replayed notices remain = %v: %v", remaining, err)
	}
}

func checkNoRetainPassIntegrity(t *testing.T, req spec, r ledger.Receipt,
	source string, manifest slot.Manifest,
) {
	t.Helper()
	for _, invalid := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		check := r
		check.PassImageOmitted = false
		if invalid {
			check.Image = "sha256:wrong"
		} else {
			cancel()
		}
		log, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.jsonl"))
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		finalizeQuickImage(ctx, req, source, manifest, log, &check)
		cancel()
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
		if check.Status != "incomplete" || check.PassImageOmitted || check.RetainedImage != "" ||
			!strings.Contains(strings.Join(check.Warnings, "\n"), "passing image verification incomplete:") {
			t.Fatalf("unverified image was accepted: %+v", check)
		}
	}
}
