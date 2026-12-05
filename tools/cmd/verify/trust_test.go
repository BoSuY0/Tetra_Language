package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/trust"
)

func TestQuickTrustChecksTestDependenciesWithoutChangingWorkspace(t *testing.T) {
	root := t.TempDir()
	packagePath := "compiler/internal/frontend"
	work := "go 1.26.0\nuse .\n"
	write := func(path, value string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.work", work)
	write("go.mod", "module tetra_language\ngo 1.26.0\n")
	write(packagePath+"/frontend.go", "package frontend\n")
	write("compiler/internal/runtimeobjecttrust/trust.go", "package runtimeobjecttrust\n")
	hook := slotTrust{
		goBinary:   filepath.Join(runtime.GOROOT(), "bin/go"),
		quickTests: []selector.Test{{Package: "./" + packagePath, Name: "TestSelected"}},
	}
	cache, tmp := t.TempDir(), t.TempDir()
	if !hook.unrelatedQuickTrust(t.Context(), root, cache, tmp) {
		t.Fatal("the selected package has no trust or subprocess dependency")
	}
	for _, dep := range []string{"tetra_language/compiler/internal/runtimeobjecttrust", "os/exec"} {
		write(packagePath+"/frontend_test.go", "package frontend\nimport _ \""+dep+"\"\n")
		if hook.unrelatedQuickTrust(t.Context(), root, cache, tmp) {
			t.Fatalf("derived trust was skipped with test dependency %s", dep)
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, "go.work")); err != nil || string(data) != work {
		t.Fatalf("workspace metadata changed: %q, %v", data, err)
	}
}

func TestWorkspaceMetadataFailureExplainsGoWorkSum(t *testing.T) {
	var diagnostic workspaceMetadataDiagnostic
	for _, part := range []string{"standalone static V2: workspace metadata: ",
		"source record content changed"} {
		if _, err := diagnostic.Write([]byte(part)); err != nil {
			t.Fatal(err)
		}
	}
	err := diagnostic.annotate(errors.New("trust generator exited 1"))
	for _, text := range []string{"go.work", "go.work.sum", "go list -m all", "committed file"} {
		if err == nil || !strings.Contains(err.Error(), text) {
			t.Fatalf("missing %q in %v", text, err)
		}
	}
	var other workspaceMetadataDiagnostic
	original := errors.New("another failure")
	if got := other.annotate(original); got != original {
		t.Fatalf("unrelated error changed: %v", got)
	}
}

func TestTrustPlanShowsUnknownsAndLock(t *testing.T) {
	var output bytes.Buffer
	code := printTrustPlan(&output, trust.Plan{ChangedInputs: []string{"compiler/input.go"},
		AffectedOutputs: []string{"compiler/generated.go"}, Unverified: []string{"module inputs"},
		Lock: "held; progress is not available", FixedPoint: "not checked"})
	for _, want := range []string{"compiler/input.go", "compiler/generated.go", "module inputs",
		"progress is not available", "not checked"} {
		if code != 0 || !strings.Contains(output.String(), want) {
			t.Fatalf("code=%d output=%s; missing %q", code, output.String(), want)
		}
	}
}
