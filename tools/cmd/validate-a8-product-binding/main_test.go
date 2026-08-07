package main

import "testing"

func TestParseOptionsRequiresProductUnionArm(t *testing.T) {
	args := []string{
		"--candidate-binding-fd=3", "--qualification-fd=4",
		"--architecture-review-set-fd=5", "--production-review-set-fd=6",
		"--source-digest-set-fd=7", "--report-fd=8",
		"--expected-gate-kind=" + productGate,
		"--expected-decision-id=" + productDecision,
	}
	if _, err := parseOptions(args); err != nil {
		t.Fatal(err)
	}
	args[len(args)-2] = "--expected-gate-kind=A8-AUTHORING"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("authoring union arm accepted")
	}
}
