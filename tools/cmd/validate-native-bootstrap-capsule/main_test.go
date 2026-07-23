package main

import "testing"

func TestParseOptionsRequiresExactRegistryProfile(t *testing.T) {
	args := []string{
		"--source-lock-fd=3", "--recipe-fd=4", "--matrix-fd=5",
		"--patch-set-fd=6", "--capsule-fd=7", "--phase-p-root-fd=8",
		"--report-fd=9", "--expected-decision-id=" + expectedDecision,
		"--expected-cell-count=8",
	}
	o, err := parseOptions(args)
	if err != nil {
		t.Fatal(err)
	}
	if o.expectedCells != 8 || o.reportFD != 9 {
		t.Fatalf("unexpected options: %+v", o)
	}
	args[len(args)-1] = "--expected-cell-count=7"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("noncanonical cell count accepted")
	}
}
