//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

type realMutationLease struct {
	path  string
	image slot.Image
}

func (l realMutationLease) Path() string                        { return l.path }
func (l realMutationLease) Image() slot.Image                   { return l.image }
func (l realMutationLease) Release(context.Context, bool) error { return nil }

func TestRealPackageThroughColdMutationPath(t *testing.T) {
	imagePath := os.Getenv("TETRA_MATRIX_LIVE_IMAGE")
	if imagePath == "" {
		t.Skip("set TETRA_MATRIX_LIVE_IMAGE to a task-owned sealed live-tree copy")
	}
	root := os.Getenv("TETRA_MUTATION_REPO")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	manifest, err := slot.ReadManifest(imagePath)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := slot.Hash(ctx, imagePath, manifest.Scratch)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := slot.LiveTree(ctx, imagePath)
	if err != nil {
		t.Fatal(err)
	}
	exceptions := map[string]slot.ExceptionState{}
	for _, name := range manifest.WritableInputExceptions {
		path := filepath.Join(imagePath, name)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			exceptions[name] = slot.ExceptionState{}
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("exception %s: %v", name, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		exceptions[name] = slot.ExceptionState{Exists: true, Mode: uint32(info.Mode().Perm()),
			Digest: "sha256:" + hex.EncodeToString(sum[:])}
	}
	image := slot.Image{Level: slot.Full, Sealed: true, Digest: digest,
		GitTree: tree, Exceptions: exceptions}
	if err := slot.CheckExceptions(imagePath, exceptions); err != nil {
		t.Fatal(err)
	}
	goRootRaw, err := exec.CommandContext(ctx, "go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	goRoot := strings.TrimSpace(string(goRootRaw))
	env := envWith(os.Environ(), map[string]string{"GOROOT": goRoot,
		"PATH": filepath.Join(goRoot, "bin") + string(os.PathListSeparator) + os.Getenv("PATH")})
	executor, err := admission.New(admission.Config{})
	if err != nil || executor.Limitation() != "" {
		t.Fatalf("scope admission unavailable: %v", err)
	}
	requestID := fmt.Sprintf("matrix-real-package-%d", os.Getpid())
	request, err := executor.RegisterRealRequest(requestID)
	if err != nil {
		t.Fatal(err)
	}
	defer request.Close()
	const pkg = "./compiler/internal/backend/x64"
	const name = "TestTargetFeatureCacheDiscriminatorIntelClaimDetectionIsSchemaBound"
	var stdout, stderr bytes.Buffer
	outcome, err := executor.Run(ctx, verifyexec.Job{RunKey: requestID, Name: "real package baseline",
		Class: "cold", Dir: imagePath, Env: env, CompilerWeight: 1,
		Argv:   []string{"go", "test", "-json", "-count=1", "-p=1", "-run", "^" + name + "$", pkg},
		Stdout: &stdout, Stderr: &stderr})
	if err != nil || outcome.ExitCode != 0 {
		t.Fatalf("baseline = %+v: %v: %s", outcome, err, stderr.String())
	}
	var seconds float64
	passed := false
	scanner := bufio.NewScanner(&stdout)
	for scanner.Scan() {
		var event struct {
			Action, Test string
			Elapsed      float64
		}
		if json.Unmarshal(scanner.Bytes(), &event) == nil && event.Test == name &&
			event.Action == "pass" {
			seconds, passed = event.Elapsed, true
		}
	}
	if err := scanner.Err(); err != nil || !passed {
		t.Fatalf("baseline test did not pass: %v", err)
	}
	receipt := ledger.Receipt{Run: requestID, Image: digest, GitTree: tree,
		Results: []ledger.Result{{ID: pkg + "/" + name, Status: "passed", Seconds: seconds}}}
	settings := coldExperimentOptions{mutants: true, maxMutants: 1, mutationTime: 8 * time.Minute,
		budget: time.Minute}
	var output bytes.Buffer
	runner := coldMutationExperimentWithin(root, requestID, executor, settings, &output,
		"compiler/internal/backend/x64")
	report, keep, err := runner(ctx, verifyfull.ExperimentInput{Lease: realMutationLease{
		path: imagePath, image: image}, Receipt: receipt, Env: env})
	if err != nil || keep || report.Abandoned || report.TimedOut || len(report.Trials) != 1 {
		t.Fatalf("real package report = %+v, keep=%t, error=%v", report, keep, err)
	}
	trial := report.Trials[0]
	if trial.Status != "caught" && trial.Status != "survived" {
		t.Fatalf("real package trial did not finish: %+v", trial)
	}
	if !strings.HasPrefix(trial.Mutant.Path, "compiler/internal/backend/x64/") {
		t.Fatalf("mutant is outside the measured package: %+v", trial)
	}
	if strings.Contains(trial.Detail, "RTM1011") || strings.Contains(trial.Detail, "RTM2008") {
		t.Fatalf("real mutant had an invalid trust diagnostic: %+v", trial)
	}
	t.Logf("sealed image=%s tree=%s baseline=%s measured=%.3fs", imagePath, tree, name, seconds)
	t.Logf("%s; mutant=%s:%d %q -> %q status=%s detail=%s retained=%s", output.String(),
		trial.Mutant.Path, trial.Mutant.Line, trial.Mutant.Before, trial.Mutant.After,
		trial.Status, trial.Detail, trial.RetainedAt)
}
