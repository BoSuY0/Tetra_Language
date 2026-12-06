package goshard

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

func fixtureFile(t *testing.T, root, name, contents string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixtureMemory() (memoryState, error) {
	return memoryState{Available: reserveBytes + 16*1024*1024*1024}, nil
}

func TestStandaloneFourCompilerSlotsKeepEvidenceLimit(t *testing.T) {
	t.Setenv("GOWORK", "off")
	opts := Options{
		Root: fixtureModule(t), Out: t.TempDir(), Patterns: []string{"./ok"},
		MaxHeavy: 5, MaxSlots: 4, Timeout: time.Minute,
		Stream: io.Discard, memoryState: fixtureMemory,
	}
	if err := Run(opts); err != nil {
		t.Fatalf("standalone run with four slots: %v", err)
	}
	opts.Class, opts.Out = "cold", t.TempDir()
	if err := Run(opts); err == nil || !strings.Contains(err.Error(), "must be 0 to 3") {
		t.Fatalf("evidence run accepted four slots: %v", err)
	}
}

func TestDevelopmentShardsReuseOnlyGoTestResults(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GODEBUG", "")
	root := t.TempDir()
	fixtureFile(t, root, "go.mod", "module example.test/cachefixture\n\ngo 1.25.0\n")
	fixtureFile(t, root, "empty/empty.go", "package empty\n")
	fixtureFile(t, root, "cache_test.go", `package cachefixture
import ("fmt"; "os"; "testing")
func TestMain(m *testing.M) { os.Exit(m.Run()) }
func TestFixture(t *testing.T) { t.Log("ran the fixture") }
func Testhelper() {}
func FuzzSeed(f *testing.F) {
	f.Add("seed")
	f.Fuzz(func(t *testing.T, input string) {})
}
func Example() {
	fmt.Println("fixture example")
	// Output: fixture example
}
func Example_playable() {}
`)
	fixtureFile(t, root, "external_test.go", `package cachefixture_test
import "testing"
func TestExternal(t *testing.T) {}
`)
	fixtureFile(t, root, "excluded_test.go", `//go:build not_a_fixture_tag

package cachefixture
import "testing"
func TestExcluded(t *testing.T) {}
`)
	for _, check := range []struct {
		name       string
		use, reuse bool
	}{
		{"cold development", true, false},
		{"warm development", true, true},
		{"fresh", false, false},
	} {
		t.Run(check.name, func(t *testing.T) {
			var output bytes.Buffer
			out := t.TempDir()
			err := Run(Options{Root: root, Out: out, Patterns: []string{"./..."}, Development: true,
				MaxHeavy: 1, Timeout: time.Minute, CacheResults: check.use,
				Stream: &output, memoryState: fixtureMemory})
			if err != nil || !strings.Contains(output.String(), "ran the fixture") ||
				strings.Contains(output.String(), "(cached)") != check.reuse {
				t.Fatalf("case %q: %v\n%s", check.name, err, output.String())
			}
			var inventory testsFile
			want := []string{"Example", "FuzzSeed", "TestExternal", "TestFixture"}
			err = readJSON(filepath.Join(out, "tests.json"), &inventory)
			if got := inventory.Packages["example.test/cachefixture"]; err != nil ||
				!reflect.DeepEqual(got, want) {
				t.Fatalf("test inventory: %v, got %v, want %v", err, got, want)
			}
		})
	}
	err := Run(Options{CacheResults: true, WriteDurations: "durations.json"})
	if err == nil || !strings.Contains(err.Error(), "without evidence or timing output") {
		t.Fatalf("cached results were accepted as duration measurements: %v", err)
	}
	fixtureFile(t, root, "skip_test.go", `package cachefixture
import "testing"
func TestIllegalSkip(t *testing.T) { t.Skip("unapproved skip") }
`)
	out := t.TempDir()
	err = Run(Options{Root: root, Out: out, Patterns: []string{"./..."},
		MaxHeavy: 1, Timeout: time.Minute, CacheResults: true, Stream: io.Discard,
		memoryState: fixtureMemory})
	if err == nil {
		t.Fatal("development batch accepted an unapproved skip")
	}
	var results runResults
	if err := readJSON(filepath.Join(out, "results.json"), &results); err != nil ||
		len(results.Packages) != 2 || results.Packages[1].Outcome != "skip" ||
		!reflect.DeepEqual(results.Packages[0].Failures, []string{"unapproved skip: TestIllegalSkip"}) {
		t.Fatalf("missing skip rejection: %v, %+v", err, results.Packages)
	}
}

func TestFreshDevelopmentRejectsVetAndMissingTests(t *testing.T) {
	t.Setenv("GOWORK", "off")
	out := t.TempDir()
	root := fixtureModule(t)
	fixtureFile(t, root, "bypass/bypass_test.go", `package bypass
import ("os"; "testing")
func TestMain(m *testing.M) { os.Exit(0) }
func TestUnrun(t *testing.T) {}
`)
	opts := Options{Root: root, Out: out, Patterns: []string{"./badvet", "./bypass"},
		MaxHeavy: 2, Timeout: time.Minute, Development: true, Stream: io.Discard,
		memoryState: fixtureMemory}
	if err := Run(opts); err == nil {
		t.Fatal("development accepted an invalid or incomplete package run")
	}
	var result runResults
	if err := readJSON(filepath.Join(out, "results.json"), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Packages) != 2 || result.Packages[0].Outcome != "fail" ||
		result.Packages[1].Outcome != "fail" ||
		!slices.Contains(result.Packages[1].Failures, "missing terminal result: TestUnrun") {
		t.Fatalf("development failures: %+v", result.Packages)
	}
}

func fixtureModule(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	fixtureFile(t, root, "go.mod", "module example.test/fixture\n\ngo 1.25.0\n")
	fixtureFile(t, root, "empty/empty.go", "package empty\n")
	fixtureFile(t, root, "ok/testdata/value", "fixture\n")
	fixtureFile(t, root, "ok/ok.go", "package ok\nfunc Value() string { return \"fixture\" }\n")
	fixtureFile(t, root, "ok/ok_test.go", `package ok
import ("fmt"; "os"; "testing")
func TestWorkingDirectory(t *testing.T) {
  b, err := os.ReadFile("testdata/value")
  if err != nil || string(b) != "fixture\n" { t.Fatal(err) }
}
func TestPassing(t *testing.T) { t.Run("nested", func(t *testing.T) {}) }
func ExampleValue() { fmt.Println(Value()); // Output: fixture
}
func FuzzValue(f *testing.F) {
  f.Add("fixture")
  f.Fuzz(func(t *testing.T, value string) { if value == "" { t.Fatal("empty") } })
}
func BenchmarkValue(b *testing.B) { for i := 0; i < b.N; i++ { Value() } }
`)
	fixtureFile(t, root, "badexample/example_test.go", `package badexample
import "fmt"
func Example() { fmt.Println("actual"); // Output: expected
}
`)
	fixtureFile(t, root, "badfuzz/fuzz_test.go", `package badfuzz
import "testing"
func FuzzSeed(f *testing.F) {
  f.Add("bad")
  f.Fuzz(func(t *testing.T, s string) { if s == "bad" { t.Fatal("seed") } })
}
`)
	fixtureFile(t, root, "badsub/sub_test.go", `package badsub
import "testing"
func TestParent(t *testing.T) { t.Run("child", func(t *testing.T) { t.Fatal("subtest") }) }
`)
	fixtureFile(t, root, "skips/skip_test.go", `package skips
import "testing"
func TestSkipped(t *testing.T) { t.Skip("fixture") }
func TestHasSkip(t *testing.T) { t.Run("inner", func(t *testing.T) { t.Skip("fixture") }) }
`)
	fixtureFile(t, root, "exit/exit_test.go", `package exit
import ("os"; "testing")
func TestExit(t *testing.T) { os.Exit(0) }
`)
	fixtureFile(t, root, "badbuild/bad_test.go", `package badbuild
import "testing"
func TestBuild(t *testing.T) { _ = undefinedSymbol }
`)
	fixtureFile(t, root, "badvet/bad_test.go", `package badvet
import ("fmt"; "testing")
func TestVet(t *testing.T) { fmt.Printf("%d", "not a number") }
`)
	fixtureFile(t, root, "mainfail/main_test.go", `package mainfail
import ("os"; "testing")
func TestMain(m *testing.M) { os.Exit(1) }
func TestNever(t *testing.T) {}
`)
	fixtureFile(t, root, "panic/panic_test.go", `package paniccase
import "testing"
func TestPanic(t *testing.T) { panic("fixture panic") }
`)
	fixtureFile(t, root, "timeout/timeout_test.go", `package timeout
import ("testing"; "time")
func TestTimeout(t *testing.T) { time.Sleep(30 * time.Second) }
`)
	return root
}

func goTestFailures(t *testing.T, root, name string,
	timeout time.Duration, onTimeoutStart func(),
) (bool, []string, []string) {
	t.Helper()
	ctx := context.Background()
	var cancel context.CancelFunc
	if onTimeoutStart != nil {
		// Bound a stuck Go command independently of the fixture's test deadline.
		ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "go", "test", "-json", "-p=1", "-count=1",
		"-timeout="+timeout.String(), "./"+name)
	cmd.Dir = root
	var output []byte
	var err error
	if onTimeoutStart == nil {
		output, err = cmd.CombinedOutput()
	} else {
		output, err = goTestDuringFixtureTimeout(t, ctx, cancel, cmd, onTimeoutStart)
	}
	var failures []string
	var terminalTop []string
	scan := bufio.NewScanner(strings.NewReader(string(output)))
	for scan.Scan() {
		var event testEvent
		if json.Unmarshal(scan.Bytes(), &event) != nil || event.Test == "" {
			continue
		}
		if event.Action == "pass" || event.Action == "fail" || event.Action == "skip" {
			if !strings.Contains(event.Test, "/") {
				terminalTop = append(terminalTop, event.Test)
			}
			if event.Action == "fail" {
				failures = append(failures, event.Test)
			}
		}
	}
	if err != nil {
		failures = append(failures, "<package>")
	}
	sort.Strings(failures)
	sort.Strings(terminalTop)
	return err != nil, failures, terminalTop
}

// fixtureTimeoutOutput captures combined Go output and signals the first run
// event for the timeout fixture. The command continues to drain while Run works.
type fixtureTimeoutOutput struct {
	buffer  bytes.Buffer
	line    []byte
	started chan struct{}
}

func (out *fixtureTimeoutOutput) Write(data []byte) (int, error) {
	n, err := out.buffer.Write(data)
	for out.started != nil && len(data) != 0 {
		line, rest, complete := bytes.Cut(data, []byte("\n"))
		out.line = append(out.line, line...)
		if !complete {
			break
		}
		var event struct {
			testEvent
			Package string
		}
		if json.Unmarshal(out.line, &event) == nil && event.Action == "run" &&
			event.Package == "example.test/fixture/timeout" && event.Test == "TestTimeout" {
			close(out.started)
			out.started = nil
		}
		out.line = out.line[:0]
		data = rest
	}
	return n, err
}

func goTestDuringFixtureTimeout(t *testing.T, ctx context.Context, cancel context.CancelFunc,
	cmd *exec.Cmd, onStart func(),
) ([]byte, error) {
	t.Helper()
	started := make(chan struct{})
	out := &fixtureTimeoutOutput{started: started}
	cmd.Stdout, cmd.Stderr = out, out
	cmd.WaitDelay = time.Second
	if err := cmd.Start(); err != nil {
		t.Fatalf("start fixture go test: %v", err)
	}
	done := make(chan struct{})
	var err error
	go func() {
		err = cmd.Wait()
		close(done)
	}()
	defer func() {
		cancel()
		<-done
	}()
	select {
	case <-started:
	case <-done:
		select {
		case <-started:
		default:
			t.Fatalf("fixture go test exited without starting TestTimeout: %v; supervision: %v\n%s",
				err, ctx.Err(), out.buffer.Bytes())
		}
	}
	if ctx.Err() == nil {
		onStart()
	}
	<-done
	var exitErr *exec.ExitError
	if ctx.Err() != nil || (err != nil && !errors.As(err, &exitErr)) {
		t.Fatalf("fixture go test stopped unexpectedly: supervision: %v; wait: %v\n%s",
			ctx.Err(), err, out.buffer.Bytes())
	}
	return out.buffer.Bytes(), err
}

func TestGoTestParityFixture(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	for _, test := range []struct {
		name string
		fail bool
	}{
		{"empty", false}, {"ok", false}, {"badvet", true}, {"badbuild", true},
		{"mainfail", true}, {"panic", true}, {"timeout", true},
		{"badexample", true}, {"badfuzz", true}, {"badsub", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			timeout := 12 * time.Second
			out := filepath.Join(root, "out-"+test.name)
			var err error
			run := func() {
				err = Run(Options{Root: root, Out: out, Patterns: []string{"./" + test.name},
					MaxHeavy: 1, Timeout: timeout, memoryState: fixtureMemory})
			}
			var onStart func()
			if test.name == "timeout" {
				onStart = run
			}
			goFailed, want, wantTop := goTestFailures(t, root, test.name, timeout, onStart)
			if goFailed != test.fail {
				t.Fatalf("fixture go test failed=%v, want %v", goFailed, test.fail)
			}
			if onStart == nil {
				run()
			}
			var report runResults
			if readErr := readJSON(filepath.Join(out, "results.json"), &report); readErr != nil {
				t.Fatal(readErr)
			}
			if len(report.Packages) != 1 || (report.Packages[0].Outcome == "fail") != test.fail {
				t.Fatalf("fixture package outcome: %+v (runner error %v)", report.Packages, err)
			}
			if test.name == "ok" {
				var inventory testsFile
				if err := readJSON(filepath.Join(out, "tests.json"), &inventory); err != nil {
					t.Fatal(err)
				}
				planned := inventory.Packages["example.test/fixture/ok"]
				sort.Strings(planned)
				if !reflect.DeepEqual(wantTop, planned) {
					t.Fatalf("go test inventory %v, shard inventory %v", wantTop, planned)
				}
				var ran []string
				for _, result := range report.Packages[0].Tests {
					if !strings.Contains(result.Name, "/") {
						ran = append(ran, result.Name)
					}
				}
				sort.Strings(ran)
				if !reflect.DeepEqual(wantTop, ran) {
					t.Fatalf("go test terminals %v, shard terminals %v", wantTop, ran)
				}
			}
			if test.name == "timeout" {
				stream := filepath.Join(out, "shards", "example_test_fixture_timeout-0.jsonl")
				data, readErr := os.ReadFile(stream)
				if readErr != nil || !strings.Contains(string(data), `"Test":"TestTimeout"`) {
					t.Fatalf("timeout test did not start: %v; runner error %v", readErr, err)
				}
			}
			var got []string
			for _, pkg := range report.Packages {
				for _, test := range pkg.Tests {
					if test.Outcome == "fail" {
						got = append(got, test.Name)
					}
				}
			}
			if err != nil {
				got = append(got, "<package>")
			}
			sort.Strings(got)
			if goFailed != (err != nil) || !reflect.DeepEqual(want, got) {
				t.Fatalf("go test failed=%v failures=%v; runner err=%v failures=%v report=%+v",
					goFailed, want, err, got, report)
			}
		})
	}
}

func TestMissingTerminalResultAndNamedSkips(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	for _, tc := range []struct {
		name     string
		path     string
		approved []string
		want     string
	}{
		{name: "exit zero", path: "exit", want: "TestExit"},
		{name: "unapproved skips", path: "skips", want: "unapproved skip: TestSkipped"},
		{name: "approved skips", path: "skips", approved: []string{"TestSkipped", "TestHasSkip/inner"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(root, "out-"+strings.ReplaceAll(tc.name, " ", "-"))
			config := configFile{Schema: configSchema, Packages: map[string]packageConfig{
				"example.test/fixture/" + tc.path: {ApprovedSkips: tc.approved},
			}}
			configPath := filepath.Join(root, "config-"+strings.ReplaceAll(tc.name, " ", "-")+".json")
			if err := writeJSON(configPath, config); err != nil {
				t.Fatal(err)
			}
			err := Run(Options{Root: root, Out: out, Config: configPath,
				Patterns: []string{"./" + tc.path}, MaxHeavy: 1, Timeout: time.Minute,
				memoryState: fixtureMemory})
			if (err != nil) != (tc.want != "") {
				t.Fatalf("run error = %v, want failure %t", err, tc.want != "")
			}
			var report runResults
			if err := readJSON(filepath.Join(out, "results.json"), &report); err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && !strings.Contains(strings.Join(report.Packages[0].Failures, " "), tc.want) {
				t.Fatalf("missing %q in %+v", tc.want, report.Packages[0])
			}
		})
	}
}

func TestSynthesizedPassWithoutTerminalOutputFails(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "shards"), 0o755); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "unfinished")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf '=== RUN   TestEarlyExit\\n'\n"),
		0o755); err != nil {
		t.Fatal(err)
	}
	result := runShard(context.Background(), root, Options{Timeout: time.Minute, Stream: io.Discard},
		shard{Package: goPackage{ImportPath: "example/unfinished", Dir: root},
			Binary: binary, Names: []string{"TestEarlyExit"}})
	want := "missing terminal output: TestEarlyExit"
	if !strings.Contains(strings.Join(result.Failures, " "), want) {
		t.Fatalf("synthesized pass was accepted: %+v", result)
	}
}

func TestSelectionLogsCoverageAndDurations(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	selected := []string{"TestWorkingDirectory"}
	selection := selectionFile{Schema: selectionSchema, Packages: []selectionPackage{{
		ImportPath: "example.test/fixture/ok", Dir: "ok", Tests: &selected,
	}}}
	selectionPath := filepath.Join(root, "select.json")
	if err := writeJSON(selectionPath, selection); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "out")
	durationPath := filepath.Join(root, "durations.json")
	err := Run(Options{Root: root, Out: out, Select: selectionPath, MaxHeavy: 1,
		Timeout: time.Minute, TestLog: true, PerTestCover: true, WriteDurations: durationPath,
		memoryState: fixtureMemory})
	if err != nil {
		t.Fatal(err)
	}
	var report runResults
	if err := readJSON(filepath.Join(out, "results.json"), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Packages) != 1 || len(report.Packages[0].Tests) != 1 ||
		report.Packages[0].Tests[0].Name != selected[0] {
		t.Fatalf("selection not respected: %+v", report.Packages)
	}
	slug := slug("example.test/fixture/ok")
	for _, path := range []string{
		filepath.Join(out, "shards", slug+"-0.jsonl"),
		filepath.Join(out, "testlog", slug+"-0.log"),
		durationPath,
	} {
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			t.Errorf("missing or empty output %s: %v", path, err)
		}
	}
	cover := filepath.Join(out, "cover", slug, selected[0])
	files, err := os.ReadDir(cover)
	if err != nil || len(files) == 0 {
		t.Fatalf("no per-test coverage in %s: %v", cover, err)
	}
	var meta, counters bool
	for _, file := range files {
		meta = meta || strings.HasPrefix(file.Name(), "covmeta.")
		counters = counters || strings.HasPrefix(file.Name(), "covcounters.")
	}
	if !meta || !counters {
		t.Fatalf("coverage is missing metadata or counters: %v", files)
	}
	var durations durationsFile
	if err := readJSON(durationPath, &durations); err != nil {
		t.Fatal(err)
	}
	if _, ok := durations.Packages["example.test/fixture/ok"][selected[0]]; !ok {
		t.Fatal(fmt.Errorf("selected test duration was not written"))
	}
}
