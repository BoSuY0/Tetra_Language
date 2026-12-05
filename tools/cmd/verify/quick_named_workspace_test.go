package main

import (
	"context"
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestQuickNamedWorkspaceFollowsExecutorJob(t *testing.T) {
	const head = "a551c968f8e54a0d0b856a57c0a967e2776f5fa5"
	const tree = "1ad6f2d75b845060b9bc8bc8a70b02bfda9cba2b"
	const descriptor = "go 1.26.0\n\nuse (\n\t.\n\t./compiler\n\t./cli\n\t./tools\n)\n"
	const workspaceOID = "21689cb2169600ee80c21bebb5a1caff764c4e38"
	if got := fmt.Sprintf("%x", sha1.Sum([]byte(fmt.Sprintf("blob %d\x00%s", len(descriptor),
		descriptor)))); got != workspaceOID {
		t.Fatalf("fixture descriptor does not match its Git blob: %s", got)
	}
	root := t.TempDir()
	work := filepath.Join(root, "go.work")
	if err := os.WriteFile(work, []byte(descriptor), 0o400); err != nil {
		t.Fatal(err)
	}
	test := selector.Test{Package: "./internal/strictjson",
		File: "internal/strictjson/strictjson_test.go",
		Name: "TestValidateLimitsAtBoundary"}
	binding := &quickRunBinding{Head: head, Tree: tree, Tests: []selector.Test{test},
		ObserveNamed: true}
	req := spec{ID: "quick-workspace-fixture", Options: options{
		Fresh: true, QuickRun: binding, Selectors: []string{test.ID()},
	}}
	jobs, err := makeJobs(binding.Tests, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	image := slot.Image{GitTree: tree, Level: slot.Full, Sealed: true}
	checked := binding.checkedNamedInput(root, image, verifyfull.TreeEntry{
		Path: []byte(test.File), Mode: "100644", OID: "ca464706b3497457f8e8093224146853afd89124",
	}).withWorkspace(image, verifyfull.TreeEntry{Path: []byte("go.work"), Mode: "100644",
		OID: workspaceOID})
	checked.attach(req.ID, jobs)
	j := jobs[0]
	prepared := prepareNamedWorkspace(root)
	launch := verifyexec.Job{RunKey: req.ID, Name: test.Package, Dir: root,
		Argv: namedJobArgv(j), Env: []string{"GOWORK=" + prepared.value}}
	executor := auditExecutorFunc(func(_ context.Context, actual verifyexec.Job) (
		verifyexec.Outcome, error) {
		if actual.RunKey != req.ID || actual.Name != test.Package || actual.Dir != root ||
			!slices.Equal(actual.Env, []string{"GOWORK=" + work}) {
			t.Fatal("fake executor did not receive the prepared workspace for the same named job")
		}
		return verifyexec.Outcome{ExitCode: 0}, nil
	})
	outcome, supplied, err := runNamedExecutor(t.Context(), req, j, launch, prepared, executor)
	if err != nil {
		t.Fatal(err)
	}
	got := observeQuickNamedJob(req, j, launch, outcome,
		[]ledger.Result{{ID: test.ID(), Status: "passed"}}, supplied)
	want := quickNamedWorkspaceIdentity{
		Scope: "sealed-candidate-git-workspace-file.v1", BlobOID: workspaceOID, Size: int64(len(
			descriptor)),
	}
	if got == nil || got.Schema != "tetra.verify.quick-named-observation.v3" ||
		got.CheckedInput == nil || got.CheckedWorkspace == nil || *got.CheckedWorkspace != want ||
		got.Run != req.ID || got.Head != head || got.Tree != tree || got.PlannedID != test.ID() ||
		got.Directory != root || got.Environment["GOWORK"] != work || got.ModuleClosure != "unavailable" {
		t.Fatalf("unexpected checked workspace observation: %+v", got)
	}
}
