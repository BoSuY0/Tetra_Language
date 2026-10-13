//go:build linux

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestClassify(t *testing.T) {
	for _, test := range []struct {
		name             string
		auto, v2, legacy bool
		want             string
	}{
		{"all three", true, true, true, "all3"},
		{"v2 only", false, true, false, "v2-only"},
		{"auto and legacy", true, false, true, "auto-not-v2"},
		{"auto only", true, false, false, "auto-not-v2"},
		{"none", false, false, false, "none"},
		{"auto and v2", true, true, false, "other"},
		{"v2 and legacy", false, true, true, "other"},
		{"legacy only", false, false, true, "other"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := classify(test.auto, test.v2, test.legacy); got != test.want {
				t.Fatalf("classify(%v,%v,%v) = %s; want %s", test.auto, test.v2, test.legacy, got, test.want)
			}
		})
	}
}

func TestEnumerateMains(t *testing.T) {
	root := t.TempDir()
	for _, test := range []struct {
		path, source string
	}{
		{"examples/z.tetra", "func main() -> Int:\n    return 0\n"},
		{"examples/a/main.t4", "func main () -> Int:\n    return 0\n"},
		{"examples/library.tetra", "// func main() -> Int\nfunc helper() -> Int:\n    return 0\n"},
		{"examples/.tetra_cache/cache.tetra", "func main() -> Int:\n    return 0\n"},
	} {
		path := filepath.Join(root, test.path)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(test.source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(
		filepath.Join(root, "examples/z.tetra"), filepath.Join(root, "examples/link.tetra"),
	); err != nil {
		t.Fatal(err)
	}
	got, err := enumerateMains(root, "examples")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"examples/a/main.t4", "examples/z.tetra"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("enumerateMains = %v; want %v", got, want)
	}
}

func testMeasurement() measurement {
	report := measurement{SchemaVersion: schemaVersion, Root: "/old/root", WorkDir: "/old/work"}
	row := exampleResult{Path: "examples/a.tetra", SourceSHA256: "source", Bucket: "all3"}
	row.Lanes = map[string]laneResult{}
	for _, lane := range lanes {
		run := processResult{ExitCode: 0, Stdout: "hello\n", StdoutSHA256: bytesSHA256([]byte("hello\n"))}
		row.Lanes[lane] = laneResult{
			Built: true, Build: processResult{ExitCode: 0, Stdout: "Built: /old/work/program\n"}, Run: &run,
		}
	}
	report.Examples = []exampleResult{row}
	return report
}

func TestCompareMeasurements(t *testing.T) {
	for _, test := range []struct {
		name                                           string
		change                                         func(*measurement)
		added, removed, sources, buckets, builds, runs int
	}{
		{"same", func(*measurement) {}, 0, 0, 0, 0, 0, 0},
		{"timing and paths", func(report *measurement) {
			report.Root, report.WorkDir = "/new/root", "/new/work"
			result := report.Examples[0].Lanes["auto"]
			result.Command = []string{"other CLI path"}
			result.Build.Stdout = "Built: /new/work/program\n"
			result.Build.Seconds, result.Run.Seconds, result.Run.ResumeSignals = 3, 4, 5
			report.Examples[0].Lanes["auto"] = result
		}, 0, 0, 0, 0, 0, 0},
		{"added", func(report *measurement) {
			row := testMeasurement().Examples[0]
			row.Path = "examples/b.tetra"
			report.Examples = append(report.Examples, row)
		}, 1, 0, 0, 0, 0, 0},
		{"removed", func(report *measurement) { report.Examples = nil }, 0, 1, 0, 0, 0, 0},
		{"source", func(report *measurement) {
			report.Examples[0].SourceSHA256 = "new"
		}, 0, 0, 1, 0, 0, 0},
		{"admission", func(report *measurement) {
			result := report.Examples[0].Lanes["v2"]
			result.Built, result.Build.ExitCode, result.Run = false, 1, nil
			report.Examples[0].Lanes["v2"] = result
		}, 0, 0, 0, 1, 1, 1},
		{"exit", func(report *measurement) {
			report.Examples[0].Lanes["v2"].Run.ExitCode = 7
		}, 0, 0, 0, 0, 0, 1},
		{"stdout", func(report *measurement) {
			report.Examples[0].Lanes["legacy"].Run.Stdout = "different\n"
		}, 0, 0, 0, 0, 0, 1},
		{"raw stdout", func(report *measurement) {
			report.Examples[0].Lanes["auto"].Run.StdoutBase64 = "/w=="
		}, 0, 0, 0, 0, 0, 1},
		{"timeout status", func(report *measurement) {
			report.Examples[0].Lanes["auto"].Run.TimedOut = true
		}, 0, 0, 0, 0, 0, 1},
		{"process error", func(report *measurement) {
			report.Examples[0].Lanes["auto"].Run.Error = "cannot capture output"
		}, 0, 0, 0, 0, 0, 1},
		{"diagnostic", func(report *measurement) {
			result := report.Examples[0].Lanes["auto"]
			result.Build.Stderr = "new warning\n"
			report.Examples[0].Lanes["auto"] = result
		}, 0, 0, 0, 0, 1, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			before, after := testMeasurement(), testMeasurement()
			test.change(&after)
			got := compareMeasurements(before, after)
			counts := []int{len(got.Added), len(got.Removed), len(got.SourceChanged),
				len(got.BucketChanges), len(got.BuildChanges), len(got.RuntimeChanges)}
			want := []int{test.added, test.removed, test.sources, test.buckets, test.builds, test.runs}
			if !reflect.DeepEqual(counts, want) {
				t.Fatalf("change counts = %v; want %v\ndiff: %+v", counts, want, got)
			}
		})
	}
}

func TestSummarize(t *testing.T) {
	for _, test := range []struct {
		name       string
		change     func(*measurement)
		wantDiffs  int
		wantExit   bool
		wantStdout bool
	}{
		{"equal", func(*measurement) {}, 0, false, false},
		{"exit", func(report *measurement) {
			report.Examples[0].Lanes["v2"].Run.ExitCode = 7
		}, 2, true, false},
		{"stdout", func(report *measurement) {
			report.Examples[0].Lanes["legacy"].Run.Stdout = "different\n"
		}, 2, false, true},
		{"auto without v2 still compared", func(report *measurement) {
			result := report.Examples[0].Lanes["v2"]
			result.Built, result.Run = false, nil
			report.Examples[0].Lanes["v2"] = result
			report.Examples[0].Bucket = "auto-not-v2"
			report.Examples[0].Lanes["legacy"].Run.ExitCode = 7
		}, 1, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := testMeasurement()
			test.change(&report)
			summarize(&report)
			if len(report.RuntimeDifferences) != test.wantDiffs {
				t.Fatalf("runtime differences = %+v; want %d", report.RuntimeDifferences, test.wantDiffs)
			}
			for _, diff := range report.RuntimeDifferences {
				if diff.ExitCodeDifference != test.wantExit || diff.StdoutDifference != test.wantStdout {
					t.Fatalf("unexpected difference: %+v", diff)
				}
			}
			if report.BucketCounts[report.Examples[0].Bucket] != 1 {
				t.Fatal("bucket count missing")
			}
		})
	}
}

func TestRunProcessSIGCONT(t *testing.T) {
	for _, test := range []struct {
		mode, wantStdout string
		wantExit         int
	}{
		{"self-stop", "before\nafter\n", 0},
		{"child-stop", "before\nafter\n", 0},
		{"repeat-stop", "first\nsecond\nthird\n", 7},
	} {
		t.Run(test.mode, func(t *testing.T) {
			result := runProcess(helperCommand(test.mode), 5*time.Second, true)
			if result.TimedOut || result.Error != "" || result.ExitCode != test.wantExit {
				t.Fatalf("stopped program did not finish: %+v", result)
			}
			if result.Stdout != test.wantStdout || result.ResumeSignals == 0 {
				t.Fatalf("SIGCONT/output evidence missing: %+v", result)
			}
		})
	}
}

func TestRunProcessTimeoutAndFailure(t *testing.T) {
	for _, test := range []struct {
		mode      string
		resume    bool
		exit      int
		timedOut  bool
		wantError bool
	}{
		{"self-stop", false, 124, true, false},
		{"sleep", true, 124, true, false},
		{"signal", true, -int(syscall.SIGTERM), false, false},
		{"not-found", false, -1, false, true},
	} {
		t.Run(test.mode, func(t *testing.T) {
			cmd := helperCommand(test.mode)
			if test.mode == "not-found" {
				cmd = exec.Command(filepath.Join(t.TempDir(), "missing-program"))
			}
			result := runProcess(cmd, 250*time.Millisecond, test.resume)
			if result.ExitCode != test.exit || result.TimedOut != test.timedOut ||
				(result.Error != "") != test.wantError {
				t.Fatalf("result = %+v; want exit %d timeout %v error %v",
					result, test.exit, test.timedOut, test.wantError)
			}
		})
	}
}

func helperCommand(mode string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestProcessHelper$")
	cmd.Env = append(os.Environ(), "MEMORY_LANE_PARITY_HELPER="+mode)
	return cmd
}

func TestProcessHelper(t *testing.T) {
	mode := os.Getenv("MEMORY_LANE_PARITY_HELPER")
	if mode == "" {
		return
	}
	stop := func() {
		if err := syscall.Kill(os.Getpid(), syscall.SIGSTOP); err != nil {
			os.Exit(99)
		}
	}
	switch mode {
	case "self-stop":
		_, _ = os.Stdout.WriteString("before\n")
		stop()
		_, _ = os.Stdout.WriteString("after\n")
	case "child-stop":
		cmd := helperCommand("self-stop")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			os.Exit(98)
		}
	case "repeat-stop":
		_, _ = os.Stdout.WriteString("first\n")
		stop()
		_, _ = os.Stdout.WriteString("second\n")
		stop()
		_, _ = os.Stdout.WriteString("third\n")
		os.Exit(7)
	case "sleep":
		time.Sleep(10 * time.Second)
	case "signal":
		_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
		time.Sleep(time.Second)
	default:
		os.Exit(97)
	}
	os.Exit(0)
}

func TestReadMeasurementAndWriteJSON(t *testing.T) {
	for _, test := range []struct {
		name    string
		change  func(*measurement)
		wantErr bool
	}{
		{"valid", func(*measurement) {}, false},
		{"schema", func(report *measurement) { report.SchemaVersion++ }, true},
		{"duplicate", func(report *measurement) {
			report.Examples = append(report.Examples, report.Examples[0])
		}, true},
		{"missing lane", func(report *measurement) { delete(report.Examples[0].Lanes, "v2") }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			report := testMeasurement()
			test.change(&report)
			path := filepath.Join(t.TempDir(), "result.json")
			if err := writeJSON(path, report); err != nil {
				t.Fatal(err)
			}
			_, err := readMeasurement(path)
			if (err != nil) != test.wantErr {
				t.Fatalf("readMeasurement error = %v; want error %v", err, test.wantErr)
			}
			if err := writeJSON(path, report); err == nil {
				t.Fatal("writeJSON overwrote an existing file")
			}
		})
	}
}

func TestReadMeasurementStrictJSON(t *testing.T) {
	encoded, err := json.Marshal(testMeasurement())
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name    string
		change  func(string) string
		wantErr bool
	}{
		{"valid", func(raw string) string { return raw }, false},
		{"duplicate field", func(raw string) string {
			return `{"schema_version":1,` + raw[1:]
		}, true},
		{"unknown field", func(raw string) string {
			return `{"unknown":0,` + raw[1:]
		}, true},
		{"nested duplicate field", func(raw string) string {
			return strings.Replace(raw, `"exit_code":0`, `"exit_code":0,"exit_code":0`, 1)
		}, true},
		{"nested unknown field", func(raw string) string {
			return strings.Replace(raw, `"exit_code":0`, `"unknown":0,"exit_code":0`, 1)
		}, true},
		{"trailing document", func(raw string) string { return raw + `{}` }, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "result.json")
			if err := os.WriteFile(path, []byte(test.change(string(encoded))), 0600); err != nil {
				t.Fatal(err)
			}
			_, err := readMeasurement(path)
			if (err != nil) != test.wantErr {
				t.Fatalf("readMeasurement error = %v; want error %v", err, test.wantErr)
			}
		})
	}
}

func TestFinishProcessInvalidUTF8(t *testing.T) {
	for _, data := range [][]byte{[]byte("hello\n"), {0xff, 0x00}, {0xfe, 0x00}} {
		result := finishProcess(processResult{}, data, data, time.Now())
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var decoded processResult
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		if stdoutIdentity(result) != stdoutIdentity(decoded) || result.StdoutSHA256 != bytesSHA256(data) {
			t.Fatal("raw stdout changed during JSON encoding")
		}
	}
}

func TestScanCLIRejectsUnsafeOptions(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"zero jobs", []string{"--jobs", "0"}, "--jobs must be 1..4"},
		{"too many jobs", []string{"--jobs", "5"}, "--jobs must be 1..4"},
		{"negative timeout", []string{"--run-timeout", "-1s"}, "must be positive"},
		{"outside examples", []string{"--examples", "../other"}, "inside the repository"},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := []string{"--tetra", "unused", "--out", "unused.json", "--work", "unused"}
			args = append(args, test.args...)
			if err := scanCLI(args); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("scanCLI error = %v; want %q", err, test.want)
			}
		})
	}
}

func TestScanWithFakeCLI(t *testing.T) {
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bubblewrap is not installed")
	}
	prlimit, err := exec.LookPath("prlimit")
	if err != nil {
		t.Skip("prlimit is not installed")
	}
	for _, jobs := range []int{1, 2, 4} {
		t.Run(fmt.Sprintf("%d workers", jobs), func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range []string{"examples/nested/.tetra_cache", ".tetra_cache"} {
				if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(
					filepath.Join(root, dir, "seed"), []byte("existing cache"), 0644,
				); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"all.t4", "only.tetra", "auto.tetra", "none.tetra"} {
				path := filepath.Join(root, "examples/nested", name)
				if err := os.WriteFile(path, []byte("func main() -> Int:\n    return 0\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			// Check flag position and fresh caches from inside the actual build sandbox.
			fake := `#!/bin/sh
test "$1" = build || exit 91
shift
lane=auto
out=
source=
while test "$#" -gt 0; do
    case "$1" in
        --target) test "$2" = linux-x64 || exit 92; shift 2 ;;
        --jobs) test "$2" = 1 || exit 93; shift 2 ;;
        --memory-runtime-v2) lane=v2; shift ;;
        --legacy-memory-runtime) lane=legacy; shift ;;
        -o) out=$2; shift 2 ;;
        -*) exit 94 ;;
        *) test "$#" = 1 || exit 95; source=$1; shift ;;
    esac
done
test -n "$out" && test -n "$source" || exit 96
test ! -e .tetra_cache/seed || exit 97
test ! -e examples/nested/.tetra_cache/seed || exit 98
printf fresh > .tetra_cache/touch
case "$source" in
    */only.tetra) test "$lane" = v2 || exit 1 ;;
    */auto.tetra) test "$lane" != v2 || exit 1 ;;
    */none.tetra) exit 1 ;;
esac
cp /bin/true "$out"
`
			tetra := filepath.Join(root, "fake-tetra")
			if err := os.WriteFile(tetra, []byte(fake), 0755); err != nil {
				t.Fatal(err)
			}
			report, err := scan(scanOptions{
				root: root, examples: "examples", tetra: tetra, work: filepath.Join(root, "work"), jobs: jobs,
				buildTimeout: 5 * time.Second, runTimeout: 5 * time.Second, memoryLimitKiB: 1600000,
				bwrap: bwrap, prlimit: prlimit,
			})
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]int{"all3": 1, "v2-only": 1, "auto-not-v2": 1, "none": 1, "other": 0}
			if !reflect.DeepEqual(report.BucketCounts, want) {
				t.Fatalf(
					"bucket counts = %v; want %v; results: %+v", report.BucketCounts, want, report.Examples,
				)
			}
			if len(report.RuntimeDifferences)+len(report.RunTimeouts)+len(report.ProcessErrors) != 0 {
				t.Fatalf("unexpected run failures: %+v", report)
			}
			for index, row := range report.Examples {
				for _, lane := range lanes {
					result := row.Lanes[lane]
					if result.Built && (result.Run == nil || result.Run.ExitCode != 0) {
						t.Fatalf("built program was not run successfully: %+v", result)
					}
					if _, err := os.Lstat(result.CacheDir); !os.IsNotExist(err) {
						t.Fatalf("build cache was not removed: %s, error %v", result.CacheDir, err)
					}
				}
				path := filepath.Join(report.WorkDir, fmt.Sprintf("%04d", index), "result.json")
				if _, err := os.Stat(path); err != nil {
					t.Fatal("per-example evidence missing:", err)
				}
			}
			for _, dir := range []string{"examples/nested/.tetra_cache", ".tetra_cache"} {
				if _, err := os.Stat(filepath.Join(root, dir, "seed")); err != nil {
					t.Fatal("pre-existing cache changed:", err)
				}
				if _, err := os.Lstat(filepath.Join(root, dir, "touch")); !os.IsNotExist(err) {
					t.Fatal("sandbox wrote to a pre-existing cache")
				}
			}
		})
	}
}
