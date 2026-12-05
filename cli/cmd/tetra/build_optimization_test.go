package main

import (
	"flag"
	"io"
	"testing"

	"tetra_language/compiler"
)

func TestBuildOptimizationFlags(t *testing.T) {
	for _, tc := range []struct {
		flag string
		want compiler.OptimizationLevel
	}{
		{"-O0", compiler.OptimizeNone},
		{"-O1", compiler.OptimizeBasic},
		{"-O2", compiler.OptimizeRelease},
		{"-O3", compiler.OptimizeAggressive},
		{"-Os", compiler.OptimizeSize},
		{"--release", compiler.OptimizeRelease},
	} {
		fs := flag.NewFlagSet("build", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		levels := addBuildOptimizationFlags(fs)
		if err := fs.Parse([]string{tc.flag}); err != nil {
			t.Fatal(err)
		}
		if got, err := levels.level(); got != tc.want || err != nil {
			t.Fatalf("%s selected %q (%v); want %q", tc.flag, got, err, tc.want)
		}
	}
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	flags := addBuildOptimizationFlags(fs)
	if err := fs.Parse([]string{"-O1", "--release"}); err != nil {
		t.Fatal(err)
	}
	if _, err := flags.level(); err == nil {
		t.Fatal("conflicting levels were accepted")
	}
}
