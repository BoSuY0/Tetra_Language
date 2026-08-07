package main

import (
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "__tetra_exec_mapped" {
		if err := execMappedHelper(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(127)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
func TestParseOptionsRequiresExactProfile(t *testing.T) {
	args := []string{"--recipe-fd=3", "--source-lock-fd=4", "--matrix-fd=5", "--patch-root-fd=10", "--output-root-fd=11", "--jobs", "1"}
	if _, err := parseOptions(args); err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = "2"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("parallel build accepted")
	}
}
func TestContainsShellRejectsAmbientExecutable(t *testing.T) {
	row := map[string]any{"argv": []any{"cc", "x.c"}, "executable": map[string]any{"path": "cc"}}
	if !containsShell(row) {
		t.Fatal("PATH executable accepted")
	}
}

func TestExecMappedUsesDescriptorExecutable(t *testing.T) {
	executable, err := os.Open("/bin/echo")
	if err != nil {
		t.Fatal(err)
	}
	defer executable.Close()
	stdout, stderr, exit, err := execMapped(executable, []string{"echo", "mapped"}, []string{"LC_ALL=C"}, nil)
	if err != nil || exit != 0 || stdout != "mapped\n" || stderr != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q err=%v", exit, stdout, stderr, err)
	}
}
