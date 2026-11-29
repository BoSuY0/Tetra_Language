//go:build linux

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/mutate"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestImageHeadroomRetriesRetention(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	for _, tc := range []struct {
		name, second string
		refused      bool
	}{
		{"recovered", "Metadata, DUP: total=3GiB, used=1GiB", false},
		{"measurement lost", "unparseable", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, err := os.MkdirTemp(base, "headroom-cli-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(root) })
			if err := os.Mkdir(filepath.Join(root, ".cache"), 0o700); err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			state := filepath.Join(bin, "measured")
			script := fmt.Sprintf(`#!/bin/sh
if [ -e %q ]; then
  printf '%%s\n' %q
else
  : > %q
  printf 'Metadata, DUP: total=2GiB, used=1GiB\n'
fi
printf 'GlobalReserve, single: total=512MiB, used=0B\n'
`, state, tc.second, state)
			if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			err = requireImageHeadroom(context.Background(), root, root)
			var low *slot.MetadataHeadroomError
			if errors.As(err, &low) != tc.refused {
				t.Fatalf("refused=%v error=%v", tc.refused, err)
			}
			if _, err := os.Lstat(imageInventory(root)); err != nil {
				t.Fatalf("retention was not attempted: %v", err)
			}
		})
	}
}

func TestFullModuleCacheRefusesLowHeadroom(t *testing.T) {
	image := t.TempDir()
	cache := filepath.Join(image, ".cache")
	if err := os.Mkdir(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	lease := &fullLease{reserved: &reservedSlot{path: image}}
	calls := 0
	ctx := slot.WithMetadataHeadroomCheck(context.Background(),
		func(_ context.Context, path string) error {
			calls++
			if path != cache {
				t.Errorf("checked path %s", path)
			}
			return &slot.MetadataHeadroomError{Bytes: 1}
		})
	err := lease.seedModuleCache(ctx)
	var low *slot.MetadataHeadroomError
	if !errors.As(err, &low) || calls != 1 || lease.moduleCreated {
		t.Fatalf("error=%v checks=%d created=%t", err, calls, lease.moduleCreated)
	}
	if _, err := os.Lstat(filepath.Join(cache, "gomodcache")); !os.IsNotExist(err) {
		t.Fatalf("module cache was created: %v", err)
	}
}

func TestOwnerSlotHeadroomRefusalWritesReceipt(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	root, err := os.MkdirTemp(base, "owner-low-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	for _, dir := range []string{".cache/v", "scripts/ci", "run"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[]}`
	if err := os.WriteFile(filepath.Join(root, "scripts/ci/verify-slot-manifest.json"),
		[]byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	scripts := map[string]string{
		"git": "#!/bin/sh\nexit 0\n",
		"btrfs": "#!/bin/sh\nprintf 'Metadata, DUP: total=2GiB, used=1GiB\\n" +
			"GlobalReserve, single: total=512MiB, used=0B\\n'\n",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	dir := filepath.Join(root, "run")
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: "run", Status: "incomplete"}
	runOwner(context.Background(), spec{Root: root, ID: "run",
		Tests: []selector.Test{{Package: "./p", Name: "TestOne"}}}, dir, log, &r)
	if err := log.Append(ledger.Event{Time: time.Now(), Kind: "end", Status: r.Status}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ledger.WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	got, err := ledger.ReadReceipt(dir)
	if err != nil || got.Status != "incomplete" || ownerExitCode(got.Status) != 2 ||
		!strings.Contains(strings.Join(got.Warnings, " "), "remove finished verify images") {
		t.Fatalf("receipt=%+v error=%v", got, err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".cache/v/1")); !os.IsNotExist(err) {
		t.Fatalf("slot was created: %v", err)
	}
}

func TestColdExperimentCarriesRequestedCap(t *testing.T) {
	settings := coldExperimentOptions{mutationTime: 17 * time.Second}
	config := coldMutationExperiment(t.TempDir(), "run", nil, settings, io.Discard)
	if config == nil || config.Run == nil || config.RetryMetadataHeadroom == nil ||
		config.TimeLimit != settings.mutationTime {
		t.Fatalf("cold experiment configuration: %+v", config)
	}
}

func TestMutationHeadroomMakesReceiptIncomplete(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		err          error
		code         int
	}{
		{"headroom", "incomplete", fmt.Errorf("clone: %w", &slot.MetadataHeadroomError{Bytes: 1}), 2},
		{"other error", "passed", errors.New("ordinary mutation failure"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: "run", Status: "passed",
				Results: []ledger.Result{{ID: "./p/TestOne", Status: "passed"}}}
			reportMutationOutcome(&r, "one trial", tc.err)
			if r.Status != tc.status || ownerExitCode(r.Status) != tc.code || len(r.Warnings) != 2 {
				t.Fatalf("receipt=%+v exit=%d", r, ownerExitCode(r.Status))
			}
			persistHeadroomReceipt(t, r)
			if tc.code == 2 && !strings.Contains(strings.Join(r.Warnings, " "),
				"remove finished verify images") {
				t.Fatalf("missing cleanup guidance: %v", r.Warnings)
			}
		})
	}
}

func TestReplayHeadroomRunsFreshWithReceiptWarning(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	root, err := os.MkdirTemp(base, "replay-low-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'Metadata, DUP: total=2GiB, used=1GiB\\n" +
		"GlobalReserve, single: total=512MiB, used=0B\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	runDir := filepath.Join(root, ".cache/verify/runs/run")
	if err := os.MkdirAll(filepath.Join(runDir, "replay"), 0o700); err != nil {
		t.Fatal(err)
	}
	replay := &shadowReplay{root: root}
	_, err = replay.sealReplayModules(context.Background(), &replayRecorder{runDir: runDir}, "")
	var low *slot.MetadataHeadroomError
	if !errors.As(err, &low) {
		t.Fatalf("sealed replay modules did not refuse: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(runDir, "replay/sealed-modules")); !os.IsNotExist(err) {
		t.Fatalf("sealed replay modules were created: %v", err)
	}
	const id = "./p/TestOne"
	old := proof.ImageEvidence{Image: "old", Sealed: true, BoundToImage: true,
		Binary: "binary", Environment: "env", BuildConfiguration: "build", NonCompiler: "inputs",
		Inputs: maps.InputSet{Digest: "inputs", Complete: true}}
	current := old
	current.Image = "current"
	facts := proof.TestEvidence{Previous: proof.PreviousPass{TestID: id, RunID: "prior", Fresh: true,
		Passed: true, ImageEvidence: old}, Current: current, Kind: "go", Class: "ordinary",
		ClassificationKnown: true, Deterministic: true, NativeKnown: true}
	engine, err := proof.New(proof.Config{Named: []string{id}, Mode: "run",
		Evidence: map[string]proof.TestEvidence{id: facts},
		Enforce:  map[proof.Rule]bool{proof.ExactRepeat: true},
		Disabled: map[proof.Rule]bool{proof.EqualOutput: true}})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := engine.Skip(context.Background(), id); err != nil || got == "" {
		t.Fatalf("test needs an otherwise valid skip: %q, %v", got, err)
	}
	shadow, err := newShadowRun(root, "run", []selector.Test{{Package: "./p", Name: "TestOne"}},
		slot.Image{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	shadow.engine, shadow.replay = engine, replay
	shadow.disabled = map[proof.Rule]bool{proof.EqualOutput: true}
	shadow.passes[id] = evidence.Pass{OutputDigest: evidence.Digest([]byte("pass"))}
	got, err := shadow.Skip(context.Background(), id)
	if err != nil || got != "" {
		t.Fatalf("replay shortage did not force a fresh test: %q, %v", got, err)
	}
	r := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: "run", Status: "passed",
		Results: []ledger.Result{{ID: id, Status: "passed"}}}
	recordShadowReason(&r, shadow, id)
	if len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Btrfs metadata headroom") ||
		!strings.Contains(r.Warnings[0], "remove finished verify images") ||
		ownerExitCode(r.Status) != 0 {
		t.Fatalf("replay fallback receipt: %+v", r)
	}
	persistHeadroomReceipt(t, r)
}

func persistHeadroomReceipt(t *testing.T, r ledger.Receipt) {
	t.Helper()
	dir := t.TempDir()
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ledger.Event{Time: time.Now(), Kind: "end", Status: r.Status}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	result := `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(result), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ledger.WriteReceipt(dir, r); err != nil {
		t.Fatal(err)
	}
	got, err := ledger.ReadReceipt(dir)
	if err != nil || got.Status != r.Status || strings.Join(got.Warnings, "|") !=
		strings.Join(r.Warnings, "|") {
		t.Fatalf("read receipt: %+v, %v", got, err)
	}
}

func TestUncertainDuplicateMutantRemainsProtected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mutant-duplicate")
	state := &artifactRun{trials: map[string]mutate.Trial{}, duplicate: map[string]bool{},
		uncertain: map[string]bool{}, report: true}
	state.addTrials([]mutate.Trial{
		{Status: "invalid", RetainedAt: path, ScopeUncertain: true},
		{Status: "invalid", RetainedAt: path},
	})
	warnings, err := os.CreateTemp(t.TempDir(), "warnings-")
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = warnings
	item := retainedMutant(context.Background(), path, filepath.Dir(path),
		map[string]*artifactRun{"run": state})
	os.Stderr = previous
	if err := warnings.Close(); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(warnings.Name())
	if err != nil || item.eligible || !strings.Contains(string(text), path) ||
		!strings.Contains(string(text), "uncertain mutant image") {
		t.Fatalf("protected=%v warning=%q error=%v", !item.eligible, text, err)
	}
}

func TestAdditionalInventoryProtectsUnknownArtifacts(t *testing.T) {
	root := t.TempDir()
	run := "20261108T120000-0000000000000001"
	paths := []string{
		filepath.Join(root, ".cache/v/1"),
		filepath.Join(root, ".cache/v/mutant-unknown"),
		filepath.Join(root, ".cache/verify/mutations/unrecorded"),
		filepath.Join(root, ".cache/verify/runs", run),
	}
	for _, path := range paths {
		if err := os.MkdirAll(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(root, "outside")
	if err := os.Mkdir(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "keep"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, ".cache/verify/runs", run, "replay")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	artifacts, items, err := additionalImageInventory(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || len(artifacts) != 3 {
		t.Fatalf("got %d items and %d artifacts, want three of each", len(items), len(artifacts))
	}
	for _, item := range items {
		if !item.Protected || artifacts[item.ID].path == filepath.Join(root, ".cache/v/1") {
			t.Errorf("unexpected item: %+v", item)
		}
	}
	journal := imageInventory(root)
	if err := os.MkdirAll(filepath.Dir(journal), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(journal, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	err = pruneImageInventory(context.Background(), root, f,
		slot.RetentionLimits{Count: 1, Bytes: 1}, filepath.Join(root, "cold.lock"))
	if err == nil || !strings.Contains(err.Error(), "bounds exceeded") {
		t.Fatalf("protected inventory must report the limit: %v", err)
	}
	for _, path := range append(paths, link, filepath.Join(outside, "keep")) {
		if _, err := os.Lstat(path); err != nil {
			t.Errorf("protected path %s: %v", path, err)
		}
	}
}

func TestAdditionalImageRetentionFixture(t *testing.T) {
	base := os.Getenv("TETRA_RETAIN_FIXTURE")
	if base == "" {
		t.Skip("set TETRA_RETAIN_FIXTURE for the real Btrfs fixture")
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(base, "case-")
	if err != nil {
		t.Fatal(err)
	}
	var created []string
	t.Cleanup(func() {
		for _, path := range created {
			if _, err := os.Lstat(path); os.IsNotExist(err) {
				continue
			}
			identity, err := slot.RetainedIdentity(context.Background(), path)
			if err == nil {
				err = slot.CleanupRetained(context.Background(), path, identity, nil)
			}
			if err != nil {
				t.Errorf("clean fixture image %s: %v", path, err)
			}
		}
		if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return os.Chmod(path, info.Mode().Perm()|0o700)
		}); err != nil {
			t.Error(err)
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	command := func(args ...string) {
		t.Helper()
		if output, err := exec.Command("btrfs", args...).CombinedOutput(); err != nil {
			t.Fatalf("btrfs %v: %v: %s", args, err, output)
		}
	}
	makeImage := func(path string, manifest bool) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		command("subvolume", "create", path)
		created = append(created, path)
		if manifest {
			if err := os.MkdirAll(filepath.Join(path, "scripts/ci"), 0o700); err != nil {
				t.Fatal(err)
			}
			data := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[]}`
			if err := os.WriteFile(filepath.Join(path, "scripts/ci/verify-slot-manifest.json"),
				[]byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		readonly := filepath.Join(path, "readonly")
		if err := os.Mkdir(readonly, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(readonly, "data"), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(readonly, 0o555); err != nil {
			t.Fatal(err)
		}
		identity, err := slot.RetainedIdentity(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		command("property", "set", "-ts", path, "ro", "true")
		return identity
	}
	makeRun := func(n int, trial *mutate.Trial, moduleIdentity string, terminal bool) string {
		t.Helper()
		id := fmt.Sprintf("20261108T12%04d-%016x", n, n)
		dir, err := runDir(root, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "owner.lock"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if trial != nil {
			payload := struct {
				Report mutate.Report `json:"report"`
			}{mutate.Report{Trials: []mutate.Trial{*trial}}}
			raw, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "mutation.json"), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if !terminal {
			return id
		}
		started := time.Date(2026, 11, 8, 12, n, 0, 0, time.UTC)
		log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if moduleIdentity != "" {
			detail, _ := json.Marshal(map[string]string{"subvolume_identity": moduleIdentity,
				"content_sha256": "sha256:fixture"})
			if err := log.Append(ledger.Event{Time: started, Kind: "replay_modules",
				Status: "sealed", Detail: string(detail)}); err != nil {
				t.Fatal(err)
			}
		}
		if err := log.Append(ledger.Event{Time: started, Kind: "end", Status: "passed"}); err != nil {
			t.Fatal(err)
		}
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
		result := `{"Action":"pass","Package":"tetra_language/fixture","Test":"TestPass"}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(result), 0o600); err != nil {
			t.Fatal(err)
		}
		receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: id, Status: "passed",
			Image: "fixture-image", Started: started,
			Results: []ledger.Result{{ID: "./fixture/TestPass", Status: "passed"}}}
		if err := ledger.WriteReceipt(dir, receipt); err != nil {
			t.Fatal(err)
		}
		if _, err := ledger.ReadReceipt(dir); err != nil {
			t.Fatal(err)
		}
		return id
	}
	image := func(name string) string {
		t.Helper()
		path := filepath.Join(root, ".cache/v", "mutant-"+name)
		makeImage(path, true)
		return path
	}
	old, cancelled, newest := image("old"), image("cancelled"), image("newest")
	uncertain, locked, pending, unknown := image("uncertain"), image("locked"),
		image("pending"), image("unknown")
	nestedID := fmt.Sprintf("20261108T12%04d-%016x", 0, 0)
	nested := filepath.Join(root, ".cache/verify/mutations", nestedID, "mutant-nested/image")
	makeImage(nested, true)
	makeRun(0, &mutate.Trial{Status: "invalid", RetainedAt: nested}, "", true)
	orphan := filepath.Join(root, ".cache/verify/mutations", "orphan", "trust-gotmp/image")
	makeImage(orphan, true)
	oldRun := makeRun(1, &mutate.Trial{Status: "invalid", RetainedAt: old}, "", true)
	makeRun(2, &mutate.Trial{Status: "incomplete", RetainedAt: cancelled}, "", true)
	makeRun(3, &mutate.Trial{Status: "invalid", RetainedAt: uncertain, ScopeUncertain: true},
		"", true)
	lockedRun := makeRun(4, &mutate.Trial{Status: "caught", RetainedAt: locked}, "", true)
	newRun := makeRun(5, &mutate.Trial{Status: "caught", RetainedAt: newest}, "", true)
	makeRun(6, &mutate.Trial{Status: "incomplete", RetainedAt: pending}, "", false)
	for _, id := range []string{oldRun, newRun} {
		work := filepath.Join(root, ".cache/verify/mutations", id, "trust-gotmp")
		if err := os.MkdirAll(work, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, "data"), []byte("work"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(work, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	replayID := fmt.Sprintf("20261108T12%04d-%016x", 7, 7)
	replay := filepath.Join(root, ".cache/verify/runs", replayID, "replay/sealed-modules")
	moduleIdentity := makeImage(replay, false)
	makeRun(7, nil, moduleIdentity, true)
	production := filepath.Join(root, ".cache/v/1")
	if err := os.MkdirAll(production, 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(filepath.Join(root, ".cache/verify/runs", lockedRun, "owner.lock"),
		os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	artifacts, items, err := additionalImageInventory(context.Background(), root)
	if err != nil || len(items) != 14 || len(artifacts) != 14 {
		t.Fatalf("inventory: %d items, %d artifacts, %v", len(items), len(artifacts), err)
	}
	for _, item := range items {
		if strings.Contains(item.ID, ".cache/v/1") {
			t.Fatalf("production slot counted: %+v", item)
		}
	}
	// Simulate a crash after removing the manifest but before removing the root.
	// The durable retirement record must still identify the mutant on the next pass.
	oldArtifact := artifacts["mutant:"+old]
	if !oldArtifact.eligible {
		t.Fatal("old mutant is not eligible for the interruption fixture")
	}
	if err := writeMutantRetirement(oldArtifact); err != nil {
		t.Fatal(err)
	}
	command("property", "set", "-ts", old, "ro", "false")
	for _, path := range []string{"scripts/ci/verify-slot-manifest.json", "scripts/ci", "scripts"} {
		if err := os.Remove(filepath.Join(old, path)); err != nil {
			t.Fatal(err)
		}
	}
	// Also cover interruption after the image is gone but before record cleanup.
	cancelledArtifact := artifacts["mutant:"+cancelled]
	if err := writeMutantRetirement(cancelledArtifact); err != nil {
		t.Fatal(err)
	}
	if err := slot.CleanupRetained(context.Background(), cancelled, cancelledArtifact.identity,
		cancelledArtifact.scratch); err != nil {
		t.Fatal(err)
	}
	journal := imageInventory(root)
	file, err := os.OpenFile(journal, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer syscall.Flock(int(file.Fd()), syscall.LOCK_UN)
	err = pruneImageInventory(context.Background(), root, file,
		slot.RetentionLimits{Count: 100, Bytes: ^uint64(0)}, filepath.Join(root, "cold.lock"))
	if err != nil {
		t.Fatalf("defer interrupted cleanup below limits: %v", err)
	}
	for _, path := range []string{old, oldArtifact.retirement, cancelledArtifact.retirement, replay} {
		if _, err := os.Lstat(path); err != nil {
			t.Fatalf("request removed a deferred artifact %s: %v", path, err)
		}
	}
	cleanupContext := context.WithValue(context.Background(), artifactCleanupKey{}, true)
	cleanupContext = context.WithValue(cleanupContext, detachedArtifactCleanupKey{}, true)
	originalCleanup := cleanupRetentionArtifact
	cleanups := 0
	cleanupRetentionArtifact = func(ctx context.Context, artifact retentionArtifact) error {
		probe, err := os.OpenFile(journal, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		defer probe.Close()
		if err := syscall.Flock(int(probe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			return fmt.Errorf("cleaner held inventory while deleting: %w", err)
		}
		_ = syscall.Flock(int(probe.Fd()), syscall.LOCK_UN)
		cleanups++
		return originalCleanup(ctx, artifact)
	}
	t.Cleanup(func() { cleanupRetentionArtifact = originalCleanup })
	pruneDetached := func(limits slot.RetentionLimits) error {
		for {
			err := pruneImageInventory(cleanupContext, root, file, limits,
				filepath.Join(root, "cold.lock"))
			if !errors.Is(err, errArtifactCleaned) {
				return err
			}
		}
	}
	err = pruneDetached(slot.RetentionLimits{Count: 100, Bytes: ^uint64(0)})
	if err != nil {
		t.Fatalf("resume interrupted cleanup below limits: %v", err)
	}
	for _, path := range []string{old, oldArtifact.retirement, cancelledArtifact.retirement} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("interrupted cleanup did not finish below limits: %s: %v", path, err)
		}
	}
	warningFile, err := os.Create(filepath.Join(root, "warnings.log"))
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = warningFile
	err = pruneDetached(slot.RetentionLimits{Count: 1, Bytes: 1})
	os.Stderr = stderr
	_ = warningFile.Close()
	if err == nil || !strings.Contains(err.Error(), "bounds exceeded") {
		t.Fatalf("protected images must exceed the limit: %v", err)
	}
	if cleanups == 0 {
		t.Fatal("detached artifact cleanup did not run")
	}
	warnings, err := os.ReadFile(filepath.Join(root, "warnings.log"))
	if err != nil || !strings.Contains(string(warnings), "uncertain mutant image "+uncertain) ||
		!strings.Contains(string(warnings), "after confirming all related processes stopped") {
		t.Fatalf("missing actionable uncertainty warning: %s, %v", warnings, err)
	}
	for _, path := range []string{nested, old, cancelled, replay,
		filepath.Join(root, ".cache/verify/mutations", oldRun)} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Errorf("eligible artifact remains: %s: %v", path, err)
		}
	}
	if _, err := os.Lstat(oldArtifact.retirement); !os.IsNotExist(err) {
		t.Errorf("completed mutant retirement record remains: %v", err)
	}
	if _, err := os.Lstat(cancelledArtifact.retirement); !os.IsNotExist(err) {
		t.Errorf("orphaned mutant retirement record remains: %v", err)
	}
	for _, path := range []string{uncertain, locked, pending, unknown, orphan, newest, production,
		filepath.Join(root, ".cache/verify/mutations", newRun)} {
		if _, err := os.Lstat(path); err != nil {
			t.Errorf("protected artifact missing: %s: %v", path, err)
		}
	}
	log, err := os.ReadFile(filepath.Join(root, ".cache/verify/runs", replayID, "ledger.jsonl"))
	if err != nil || !strings.Contains(string(log), moduleIdentity) ||
		!strings.Contains(string(log), "sha256:fixture") {
		t.Fatalf("replay identity or digest was lost: %s, %v", log, err)
	}
	t.Logf("fixture %s: counted 14 artifacts; removed nested, old, cancelled, old work and replay; "+
		"protected pending, locked, uncertain, unknown and newest; production slot excluded", root)
}

func TestMutantRetirementRecordSafety(t *testing.T) {
	dir := t.TempDir()
	a := retentionArtifact{run: "run", path: "/owned/mutant", identity: "123:456",
		scratch: []string{".cache"}}
	a.retirement = mutantRetirementPath(dir, a.path)
	if err := writeMutantRetirement(a); err != nil {
		t.Fatal(err)
	}
	if err := writeMutantRetirement(a); err != nil {
		t.Fatalf("same retirement was not resumable: %v", err)
	}
	changed := a
	changed.identity = "123:other"
	if err := writeMutantRetirement(changed); err == nil {
		t.Fatal("changed subvolume identity was accepted")
	}
	if err := removeMutantRetirement(a.retirement); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(a.retirement); !os.IsNotExist(err) {
		t.Fatalf("retirement record remains: %v", err)
	}
}
