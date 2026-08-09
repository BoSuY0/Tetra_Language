package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCLIRequiresExplicitArgvSubcommand(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"sh -c echo ambient"}, &stdout, &stderr); code != 2 {
		t.Fatalf("shell-string command exit = %d, stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"policy"}, &stdout, &stderr); code != 0 {
		t.Fatalf("policy exit = %d, stderr=%s", code, stderr.String())
	}
}

func TestCLIRejectsIncompleteBootstrapCommands(t *testing.T) {
	t.Parallel()
	for _, argv := range [][]string{
		{"execute-bootstrap-task", "--task", "WK-EXE-02"},
		{"capture-bootstrap", "--task", "WK-EXE-02", "--raw-root", "/raw"},
	} {
		var stdout, stderr bytes.Buffer
		if code := run(argv, &stdout, &stderr); code != 2 {
			t.Fatalf("run(%q) exit = %d, stderr=%s", argv, code, stderr.String())
		}
	}
}

func TestCLIRecognizesCanonicalFutureBootstrapTaskSyntax(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := run([]string{"execute-bootstrap-task", "--task", "WK-EXE-03", "--private-stage", "/stage", "--provisional-receipt", "/receipt"}, &stdout, &stderr)
	if code == 2 {
		t.Fatalf("future bootstrap command was rejected as syntax: %s", stderr.String())
	}
}

func TestCLIDispatchesCanonicalMutationRunnerInterface(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"run-bootstrap-mutation-corpus", "--task", "WK-EXE-05", "--corpus", "/missing/corpus.json", "--private-stage", "/missing/stage", "--raw-result", "/missing/result.json"}, &stdout, &stderr)
	if code != 1 || strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestCLIDispatchesCanonicalProductTaskInterface(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"execute-task",
		"--task", "V1-000",
		"--graph", "docs/contracts/release/v1-roadmap-task-graph.v16.json",
		"--task-io", "docs/contracts/release/v1-roadmap-task-io.v16.json",
		"--proof-registry", "docs/contracts/release/v1-roadmap-proof-modules.v17.json",
		"--private-stage", "/missing/private-stage",
	}, &stdout, &stderr)
	if code != 1 || strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestCLIDispatchesCanonicalProductMutationInterface(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"run-product-mutation-case",
		"--authority-manifest", "missing-manifest.json",
		"--task-graph", "missing-graph.json",
		"--task-io", "missing-task-io.json",
		"--external-capabilities", "missing-capabilities.json",
		"--proof-registry", "missing-proof.json",
		"--evidence-contracts", "missing-evidence.json",
		"--proof-cases", "missing-cases.json",
		"--task", "V1-004",
		"--case", "V1-004.U01-PREDECESSOR.000001.deadbeef",
		"--private-stage", "/missing/private-stage",
		"--capability-receipt-root", "/missing/capability-receipts",
		"--raw-result", "/missing/result.json",
	}, &stdout, &stderr)
	if code != 1 || strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestCLIDispatchesCanonicalFreezeInterface(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"freeze",
		"--capsule", "/missing/capsule",
		"--verification-root", "/missing/verification-root",
	}, &stdout, &stderr)
	if code != 1 || strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestCLIDispatchesTrustReadyReleaseInterface(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"release-bootstrap-trust-ready",
		"--trust-inputs", "/missing/inputs.json",
		"--trust-bundle", "/missing/trust.json",
		"--proof-seal", "/missing/seal.json",
		"--out", "/missing/ready.json",
	}, &stdout, &stderr)
	if code != 1 || strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}

func TestCLIDispatchesTrustReadyAcquireInterface(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"acquire-bootstrap-trust-ready",
		"--trust-inputs", "/missing/inputs.json",
		"--trust-bundle", "/missing/trust.json",
		"--proof-seal", "/missing/seal.json",
		"--receipt", "/missing/ready.json",
	}, &stdout, &stderr)
	if code != 1 || strings.Contains(stderr.String(), "usage:") {
		t.Fatalf("code=%d stderr=%q", code, stderr.String())
	}
}
