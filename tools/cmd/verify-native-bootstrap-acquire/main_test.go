package main

import "testing"

func TestParseOptionsRequiresExactProfile(t *testing.T) {
	args := []string{"--phase-p-root-fd=10", "--acquire-fd=11", "--qualification-fd=12", "--source-lock-fd=13"}
	if _, err := parseOptions(args); err != nil {
		t.Fatal(err)
	}
	args[1] = "--acquire-fd=9"
	if _, err := parseOptions(args); err == nil {
		t.Fatal("wrong output accepted")
	}
}

func TestTopologicalRejectsCycle(t *testing.T) {
	nodes := map[string]graphNode{"a": {"a", "TEST", "a"}, "b": {"b", "TEST", "b"}}
	edges := []graphEdge{{"a", "b", "READS", "x"}, {"b", "a", "READS", "y"}}
	if _, _, err := topological(nodes, edges); err == nil {
		t.Fatal("cycle accepted")
	}
}
