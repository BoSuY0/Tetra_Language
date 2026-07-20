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
