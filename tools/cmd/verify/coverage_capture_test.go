//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/selector"
)

func TestCoverageCaptureRequiresExactCompilerTest(t *testing.T) {
	good := "./compiler/internal/example/TestExact"
	if id, err := coverageSelector([]string{good}); id != good || err != nil {
		t.Fatalf("exact selector: %q, %v", id, err)
	}
	for _, bad := range [][]string{
		nil, {good, good}, {"TestExact"}, {"./compiler"}, {good + "/child"},
		{"./compiler/.../TestExact"}, {"./compiler/../tools/TestExact"},
		{"./tools/cmd/verify/TestExact"}, {"./compiler/pkg/Test.*"},
	} {
		if _, err := coverageSelector(bad); err == nil {
			t.Errorf("accepted non-exact selector %q", bad)
		}
	}
}

type coverageFixtureExecutor func(context.Context, verifyexec.Job) (verifyexec.Outcome, error)

func (executor coverageFixtureExecutor) Run(ctx context.Context, job verifyexec.Job) (
	verifyexec.Outcome, error,
) {
	return executor(ctx, job)
}

func TestCoverageCaptureBindsProfileToPassingTestAndStableSources(t *testing.T) {
	const id = "20261011T000000-0000000000000001"
	const name = "compiler/example/reached.go"
	const source = "package example\nfunc Reached() int {\n\treturn 1\n}\n"
	const out = `{"Action":"run","Package":"tetra_language/compiler/example","Test":"TestExact"}
{"Action":"pass","Package":"tetra_language/compiler/example","Test":"TestExact"}
{"Action":"pass","Package":"tetra_language/compiler/example"}
`
	test := selector.Test{Package: "./compiler/example", Name: "TestExact"}
	for _, scenario := range []struct {
		name, output string
		mutate       bool
		want         string
	}{
		{name: "matching pass", output: out},
		{name: "no matching test", output: strings.ReplaceAll(out, "TestExact", "TestSuffix"),
			want: "no matching"},
		{name: "skipped", output: strings.Replace(out, `"pass"`, `"skip"`, 1), want: "ended with skip"},
		{name: "source changed", output: out, mutate: true, want: "source changed"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			root, scratch := t.TempDir(), t.TempDir()
			path := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			executor := coverageFixtureExecutor(func(_ context.Context, job verifyexec.Job) (
				verifyexec.Outcome, error,
			) {
				want := []string{"-p=1", "-count=1", "-covermode=set", "-run=^TestExact$", test.Package}
				for _, arg := range want {
					if !slices.Contains(job.Argv, arg) {
						t.Errorf("missing %q in %v", arg, job.Argv)
					}
				}
				if job.Dir != root || job.CompilerWeight != 1 {
					t.Errorf("unexpected job directory or weight: %s, %d", job.Dir, job.CompilerWeight)
				}
				if _, err := fmt.Fprint(job.Stdout, scenario.output); err != nil {
					return verifyexec.Outcome{}, err
				}
				if scenario.mutate {
					if err := os.WriteFile(path, []byte(strings.Replace(source, "1", "2", 1)), 0o600); err != nil {
						return verifyexec.Outcome{}, err
					}
				}
				profile := "mode: set\ntetra_language/" + name + ":2.20,4.2 1 1\n"
				path := filepath.Join(scratch, "cover.out")
				return verifyexec.Outcome{}, os.WriteFile(path, []byte(profile), 0o600)
			})
			record, err := observeCoverageJob(context.Background(), executor, root, scratch, id, test, nil)
			if scenario.want != "" {
				if err == nil || !strings.Contains(err.Error(), scenario.want) || record.Observed != nil {
					t.Fatalf("got %+v, %v; want refusal %q", record, err, scenario.want)
				}
				return
			}
			if err != nil || record.Observed == nil || !record.Observed.Files[name] ||
				!record.Observed.Functions[name+":0"] || !record.Observed.NamedFunctions[name+":Reached"] {
				t.Fatalf("capture: %+v, %v", record, err)
			}
			if err := os.MkdirAll(filepath.Dir(coverageObservationDir(root)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := writeCoverageObservation(root, record); err != nil {
				t.Fatal(err)
			}
			got, err := readCoverageObservations(root)
			if err != nil || len(got) != 1 || got[0].SourceDigest != record.SourceDigest ||
				!got[0].Observed.NamedFunctions[name+":Reached"] {
				t.Fatalf("read observation: %+v, %v", got, err)
			}
			if _, err := os.Stat(filepath.Join(root, ".cache/verify/runs")); !os.IsNotExist(err) {
				t.Errorf("capture touched the normal receipt store: %v", err)
			}
			record.Observed.Files[name] = false
			if err := validateCoverageObservation(record.Run, record); err == nil {
				t.Error("accepted a negative observation")
			}
			invalid := filepath.Join(coverageObservationDir(root), "20261011T000000-0000000000000002.json")
			if err := os.WriteFile(invalid, []byte("{}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err = readCoverageObservations(root)
			if err != nil || len(got) != 2 || got[0].Observed == nil || got[1].Observed != nil {
				t.Fatalf("malformed record obscured a valid observation: %+v, %v", got, err)
			}
		})
	}
}
