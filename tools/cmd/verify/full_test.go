//go:build linux

package main

import (
	"context"
	"strings"
	"testing"
)

func TestFullOptions(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		args                  []string
		cold, mutants, matrix bool
		bad                   bool
	}{
		{name: "ordinary"},
		{name: "cold", args: []string{"--cold"}, cold: true},
		{name: "mutants", args: []string{"--mutants", "--cold"}, cold: true, mutants: true},
		{name: "mutants without cold", args: []string{"--mutants"}, bad: true},
		{name: "detection matrix", args: []string{"--cold", "--detection-matrix"},
			cold: true, matrix: true},
		{name: "cold matrix alias", args: []string{"--cold", "--matrix"},
			cold: true, matrix: true},
		{name: "matrix alias", args: []string{"--matrix"}, bad: true},
		{name: "unknown", args: []string{"--release"}, bad: true},
		{name: "duplicate", args: []string{"--cold", "--cold"}, bad: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseColdExperiment(tc.args)
			if (err != nil) != tc.bad || (!tc.bad && (got.cold != tc.cold ||
				got.mutants != tc.mutants || got.matrix != tc.matrix)) {
				t.Fatalf("options=%+v err=%v", got, err)
			}
		})
	}
}

func TestFullMatrixRequiresCold(t *testing.T) {
	for _, flag := range []string{"--matrix", "--detection-matrix"} {
		_, err := parseColdExperiment([]string{flag})
		if err == nil || !strings.Contains(err.Error(), "requires --cold") {
			t.Fatalf("flag=%s error=%v", flag, err)
		}
	}
}

func TestFullFeaturesRequiringColdRefuseBeforeSetup(t *testing.T) {
	t.Setenv("TETRA_VERIFY_ROOT", t.TempDir())
	for _, args := range [][]string{
		{"full", "--mutants"},
		{"full", "--detection-matrix"},
		{"full", "--matrix"},
		{"accept-commit", "run-1"},
	} {
		if got := run(args); got != 4 {
			t.Fatalf("args=%v exit=%d", args, got)
		}
	}
}

func TestFullMapsRequireBoundLease(t *testing.T) {
	collector := &fullMaps{}
	for _, collect := range []func(context.Context) error{
		func(ctx context.Context) error {
			_, err := collector.Collect(ctx, nil, []string{"./sample/TestA"})
			return err
		},
		func(ctx context.Context) error {
			_, err := collector.CollectFresh(ctx, nil, []string{"./sample/TestA"})
			return err
		},
	} {
		if err := collect(context.Background()); err == nil {
			t.Fatal("unbound map collection was accepted")
		}
	}
}
