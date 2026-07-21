package main

import (
	"bytes"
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
