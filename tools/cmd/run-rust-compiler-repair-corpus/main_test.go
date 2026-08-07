package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "__tetra_execveat" {
		if err := execveatHelper(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(127)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestParseOptionsRequiresExactDescriptorProfile(t *testing.T) {
	args := []string{
		"--cell-receipt-fd=3", "--source-tree-fd=4", "--stage2-rustc-fd=5",
		"--stage3-rustc-fd=6", "--cell-llvm-bin-root-fd=7", "--corpus-fd=8",
		"--result-fd=9", "--jobs=1",
	}
	if _, err := parseOptions(args); err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = "--jobs=2"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("parallel corpus execution accepted")
	}
}

func TestExecDescriptorUsesEmptyPathExecution(t *testing.T) {
	executable, err := os.Open("/bin/echo")
	if err != nil {
		t.Fatal(err)
	}
	defer executable.Close()
	stdout, stderr, exit, err := execDescriptor(executable, []string{"echo", "descriptor-bound"}, nil, nil)
	if err != nil {
		t.Fatalf("execveat failed: %v exit=%d stdout=%q stderr=%q", err, exit, stdout, stderr)
	}
	if exit != 0 || stdout != "descriptor-bound\n" || stderr != "" {
		t.Fatalf("execveat result exit=%d stdout=%q stderr=%q", exit, stdout, stderr)
	}
}

func TestSemanticSourceChecksAreExact(t *testing.T) {
	if err := semanticSourceCheck("RUST_IR_SCALAR_RANGE", []byte("Scalar::Initialized { valid_range: WrappingRange { start: 0, end: 2 } }")); err == nil {
		t.Fatal("wrong scalar range accepted")
	}
	if err := semanticSourceCheck("RUST_ABI_BOOL_RANGE", []byte("WrappingRange { start: 0, end: 1 }")); err != nil {
		t.Fatal(err)
	}
}

func TestResultRowUsesNonemptyCanonicalStreamDescriptors(t *testing.T) {
	test := map[string]any{"row_id": strings.Repeat("a", 64)}
	row := resultRow(0, test, "SOURCE", "INTERNAL", 0, "", "", "PASS")
	if row["stdout"] != "SHA256=e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855;BYTES=0" {
		t.Fatalf("unexpected stdout descriptor: %v", row["stdout"])
	}
	if row["stderr"] == "" || row["row_id"] == "" {
		t.Fatal("closed row emitted an empty required field")
	}
}

func TestExpectedOutputUsesExactOrderedByteStrings(t *testing.T) {
	test := map[string]any{
		"expected_stdout": []any{"None", "\n"},
		"expected_stderr": []any{},
	}
	if !matchesExpectedOutput(test, "None\n", "") {
		t.Fatal("exact output rejected")
	}
	if matchesExpectedOutput(test, "None", "") {
		t.Fatal("truncated output accepted")
	}
}
