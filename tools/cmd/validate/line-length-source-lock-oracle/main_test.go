package main

import (
	"os"
	"runtime/debug"
	"testing"
)

func TestRuntimeSourceLockExactBuild(t *testing.T) {
	output, err := os.CreateTemp(t.TempDir(), "source-lock-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	if err := run(output); err != nil {
		t.Fatalf("exact executable build identity rejected: %v", err)
	}
}

func TestRuntimeSourceLockRejectsMutationMatrix(t *testing.T) {
	original := readBuildInfo
	t.Cleanup(func() { readBuildInfo = original })
	valid := &debug.Module{
		Path: xTextModule, Version: xTextVersion, Sum: xTextSum,
	}
	tests := map[string]func() (*debug.BuildInfo, bool){
		"missing": func() (*debug.BuildInfo, bool) { return nil, false },
		"replace": func() (*debug.BuildInfo, bool) {
			module := *valid
			module.Replace = &debug.Module{Path: "./local", Version: "(devel)"}
			return &debug.BuildInfo{Deps: []*debug.Module{&module}}, true
		},
		"version": func() (*debug.BuildInfo, bool) {
			module := *valid
			module.Version = "v0.21.0"
			return &debug.BuildInfo{Deps: []*debug.Module{&module}}, true
		},
		"sum": func() (*debug.BuildInfo, bool) {
			module := *valid
			module.Sum = "h1:wrong"
			return &debug.BuildInfo{Deps: []*debug.Module{&module}}, true
		},
		"duplicate": func() (*debug.BuildInfo, bool) {
			return &debug.BuildInfo{Deps: []*debug.Module{valid, valid}}, true
		},
	}
	for name, candidate := range tests {
		t.Run(name, func(t *testing.T) {
			readBuildInfo = candidate
			output, err := os.CreateTemp(t.TempDir(), "source-lock-*.json")
			if err != nil {
				t.Fatal(err)
			}
			defer output.Close()
			if err := run(output); err == nil {
				t.Fatal("mutated executable build identity was accepted")
			}
		})
	}
}
