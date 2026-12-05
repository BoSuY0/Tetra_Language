package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestQuickNamedCheckedInputFollowsExecutorJob(t *testing.T) {
	const root = "/fixture/sealed-slot"
	const head = "403afd42c94384fa202493724addb50efcb2d200"
	const tree = "e409ede3e7ed01a083ab81190369e1448a05fd9a"
	const blob = "ca464706b3497457f8e8093224146853afd89124"
	test := selector.Test{Package: "./internal/strictjson",
		File: "internal/strictjson/strictjson_test.go",
		Name: "TestValidateLimitsAtBoundary"}
	binding := &quickRunBinding{Head: head, Tree: tree, Tests: []selector.Test{test},
		ObserveNamed: true}
	req := spec{ID: "quick-fixture", Options: options{
		Fresh: true, QuickRun: binding, Selectors: []string{test.ID()},
	}}
	jobs, err := makeJobs(binding.Tests, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	checked := binding.checkedNamedInput(root, slot.Image{GitTree: tree, Level: slot.Full,
		Sealed: true},
		verifyfull.TreeEntry{Path: []byte(test.File), Mode: "100644", OID: blob})
	checked.attach(req.ID, jobs)
	j := jobs[0]
	launch := verifyexec.Job{RunKey: req.ID, Name: j.packagePath, Dir: root, Argv: namedJobArgv(j)}
	called := false
	executor := auditExecutorFunc(func(_ context.Context, got verifyexec.Job) (verifyexec.Outcome,
		error) {
		want := []string{"go", "test", "-json", "-count=1", "-p=1", "-run",
			"^(TestValidateLimitsAtBoundary)$", "./internal/strictjson"}
		if got.RunKey != req.ID || got.Name != test.Package || got.Dir != root || !slices.Equal(
			got.Argv, want) {
			t.Fatalf("unexpected named executor job: %s %s %v", got.RunKey, got.Dir, got.Argv)
		}
		called = true
		return verifyexec.Outcome{ExitCode: 0}, nil
	})
	outcome, supplied, err := runNamedExecutor(t.Context(), req, j, launch,
		preparedNamedWorkspace{}, executor)
	if err != nil || !called {
		t.Fatalf("inert named executor did not run: called=%v error=%v", called, err)
	}
	got := observeQuickNamedJob(req, j, launch, outcome,
		[]ledger.Result{{ID: test.ID(), Status: "passed"}}, supplied)
	const scope = "sealed-candidate-git-named-test-file.v1"
	tuple := "internal/strictjson/strictjson_test.go\x00100644\x00" + blob + "\x00"
	want := quickNamedInputIdentity{Scope: scope,
		TupleSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(scope+"\x00"+tuple)))}
	if got == nil || got.Schema != "tetra.verify.quick-named-observation.v2" ||
		got.CheckedInput == nil || *got.CheckedInput != want ||
		got.Run != req.ID || got.Head != head || got.Tree != tree || got.PlannedID != test.ID() ||
		got.Directory != root || got.ModuleClosure != "unavailable" || got.Executable != "unavailable" ||
		got.IndependentOrigin != "unavailable" || got.ComparableTime != "unavailable" {
		t.Fatalf("unexpected named observation: %+v", got)
	}
}
