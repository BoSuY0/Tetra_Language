package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

var errSelfExecArgsCaptured = errors.New("test arguments captured")

type selfExecArgsProbe struct{ argv []string }

func (p *selfExecArgsProbe) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	p.argv = append([]string(nil), job.Argv...)
	return verifyexec.Outcome{}, errSelfExecArgsCaptured
}

func TestSelfExecInitialArgumentsHaveNoBareSeparator(t *testing.T) {
	for _, traced := range []bool{false, true} {
		name := "untraced"
		if traced {
			name = "traced"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			work := filepath.Join(root, ".cache", "work")
			telemetry := filepath.Join(work, "telemetry")
			if err := os.MkdirAll(telemetry, 0o700); err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(root, "test-binary")
			if err := os.WriteFile(binary, []byte("binary"), 0o600); err != nil {
				t.Fatal(err)
			}
			store, err := evidence.NewStore(root)
			if err != nil {
				t.Fatal(err)
			}
			probe := &selfExecArgsProbe{}
			req := evidence.RecordRequest{
				RunID: "run", ImageRoot: root, Binary: binary, TraceBinary: "/bin/true",
				LedgerPath: filepath.Join(work, "ledger"), TestLogPath: filepath.Join(work, "testlog"),
				TracePath: filepath.Join(work, "trace"),
				Test:      selector.Test{Package: "./compiler/example", Name: "TestA"},
				Image: slot.Image{Digest: "sha256:" + evidence.Digest([]byte("image")),
					Level: slot.Quick, Sealed: true},
				Environment:        []string{"PATH=/bin", "TEST_TELEMETRY_DIR=" + telemetry},
				BuildConfiguration: []byte("configuration"), Class: "interactive", Untraced: !traced,
			}
			_, err = evidence.Record(context.Background(), probe, store, req)
			if !errors.Is(err, errSelfExecArgsCaptured) {
				t.Fatalf("record did not reach the executor: %v", err)
			}
			args := probe.argv
			if traced {
				if len(args) < 5 || args[0] != req.TraceBinary || args[1] != "-report" ||
					args[2] != req.TracePath || args[3] != "--" {
					t.Fatalf("unexpected tracer prefix: %q", args)
				}
				args = args[4:]
			}
			assertSelfExecArguments(t, args, binary)
			if len(args) != 5 || args[1] != "-test.run=^TestA$" || args[2] != "-test.count=1" ||
				args[3] != "-test.v" || !strings.HasPrefix(args[4], "-test.testlogfile=") {
				t.Fatalf("unexpected test arguments: %q", args)
			}
		})
	}

	t.Run("shadow", func(t *testing.T) {
		root := t.TempDir()
		binary := filepath.Join(root, "test-binary")
		if err := os.WriteFile(binary, []byte("binary"), 0o600); err != nil {
			t.Fatal(err)
		}
		probe := &selfExecArgsProbe{}
		executor := shadowTestExecutor{inner: probe, imagePath: root,
			binaries: map[string]shadowBinary{
				"./pkg": {path: binary, digest: evidence.Digest([]byte("binary"))},
			}}
		for _, pattern := range []string{"^(TestOne)$", "--"} {
			job := verifyexec.Job{Argv: []string{"go", "test", "-json", "-count=1", "-p=1",
				"-run", pattern, "./pkg"}, Env: []string{"PATH=" + os.Getenv("PATH")}}
			if _, err := executor.Run(context.Background(), job); !errors.Is(err, errSelfExecArgsCaptured) {
				t.Fatalf("shadow did not reach the executor: %v", err)
			}
			if len(probe.argv) != 12 || probe.argv[6] != binary ||
				probe.argv[7] != "-test.paniconexit0" || probe.argv[8] != "-test.v=test2json" ||
				probe.argv[9] != "-test.timeout=10m0s" || probe.argv[10] != "-test.count=1" ||
				probe.argv[11] != "-test.run="+pattern {
				t.Fatalf("unexpected shadow command: %q", probe.argv)
			}
			assertSelfExecArguments(t, probe.argv[6:], binary)
		}
	})
}

func assertSelfExecArguments(t *testing.T, args []string, binary string) {
	t.Helper()
	if len(args) == 0 || args[0] != binary {
		t.Fatalf("unexpected test command: %q", args)
	}
	for _, arg := range args {
		if arg == "--" {
			t.Fatalf("test process has a bare separator: %q", args)
		}
	}
}

func TestRecordingRejectsUnsafeInitialArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		ok   bool
	}{
		{"direct", []string{"binary", "-test.run=TestOne"}, true},
		{"traced", []string{"tracer", "-report", "report", "--", "binary", "-test.v"}, true},
		{"direct separator", []string{"binary", "--", "child"}, false},
		{"traced separator", []string{"tracer", "-report", "report", "--", "binary", "--"}, false},
		{"wrong tracer", []string{"other", "-report", "report", "--", "binary"}, false},
		{"wrong handoff", []string{"tracer", "-report", "report", "child", "binary"}, false},
		{"wrong binary", []string{"tracer", "-report", "report", "--", "other"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &selfExecArgsProbe{}
			recorder := measuredExecutor{inner: probe, binary: "binary", tracer: "tracer",
				tracePath: "report"}
			_, err := recorder.Run(context.Background(), verifyexec.Job{Class: "cold", Argv: tc.args})
			if tc.ok {
				if !errors.Is(err, errSelfExecArgsCaptured) {
					t.Fatalf("valid invocation did not reach executor: %v", err)
				}
			} else if !errors.Is(err, errSelfExecInitialArgs) || probe.argv != nil {
				t.Fatalf("unsafe invocation reached executor: %v, %v", probe.argv, err)
			}
		})
	}
}
