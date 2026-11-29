package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
	"tetra_language/internal/compilergate"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && (os.Args[1] == "-internal-tracer-fd" ||
		os.Args[1] == compilergate.ReplayTracerArgument) {
		if err := traceWorkerDescriptor(os.Args[1] == compilergate.ReplayTracerArgument); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if handled, err := runWorkerDescriptor(); handled {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) == 4 && os.Args[1] == "-namespace-probe" {
		if err := namespaceProbe(os.Args[2], os.Args[3]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) == 4 && os.Args[1] == "-namespace-env" {
		value := "default"
		if os.Args[2] == "changed" && os.Getenv("TETRA_ORACLE_ENV_CONTROL") == "enabled" {
			value = "changed"
		}
		if err := os.WriteFile(os.Args[3], []byte(value), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestReplayNamespacePreservesFutureEnvironmentRead(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 replay")
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bwrap is unavailable")
	}
	values := []string{"TETRA_ORACLE_ENV_CONTROL=enabled"}
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	env, err := replayEnvironment(entryledger.Entry{EnvDigest: entryledger.Digest(raw),
		Build: &entryledger.BuildInput{}}, entryledger.EnvironmentSnapshot{
		Schema: entryledger.EnvironmentSchema, Values: values,
	})
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	imageDir, outputDir := t.TempDir(), t.TempDir()
	output := filepath.Join(outputDir, "out")
	for _, test := range []struct {
		mode string
		want string
	}{{"original", "default"}, {"changed", "changed"}} {
		t.Run(test.mode, func(t *testing.T) {
			paths := replayPaths{root: t.TempDir(), imageRoot: imageDir,
				build: &entryledger.BuildInput{ImageRoot: imageDir, WorkDir: imageDir, Output: output}}
			args, err := paths.hermeticArgs(binary)
			if err != nil {
				t.Fatal(err)
			}
			args = append(args, "--", binary, "-namespace-env", test.mode, output)
			cmd := exec.Command(bwrap, args...)
			cmd.Env = env
			if result, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("environment fixture: %v: %s", err, result)
			}
			result, err := os.ReadFile(paths.mapPath(output))
			if err != nil || string(result) != test.want {
				t.Fatalf("environment fixture output = %q, %v", result, err)
			}
		})
	}
}

func namespaceProbe(input, output string) error {
	raw, err := os.ReadFile(input)
	if err != nil || string(raw) != "recorded" {
		return fmt.Errorf("recorded input unavailable: %v", err)
	}
	for _, path := range []string{filepath.Join(filepath.Dir(input), "hidden"), "/etc/passwd",
		os.Getenv("TETRA_PARALLEL_ENTRY_OUTPUT")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			return fmt.Errorf("unrecorded path visible: %s", path)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(input))
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(input) {
		return fmt.Errorf("unexpected directory contents: %v, %v", entries, err)
	}
	return os.WriteFile(output, []byte("result"), 0o600)
}

func TestReplayNamespaceHidesUnrecordedFiles(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 replay")
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		t.Skip("bwrap is unavailable")
	}
	if dir := os.Getenv("TETRA_REPLAY_SHM_DIR"); dir != "" {
		t.Setenv("TMPDIR", dir)
		t.Setenv("GOTMPDIR", dir)
		t.Logf("isolated test temporary root: %s", dir)
	}
	inputDir, replayDir, imageDir := t.TempDir(), t.TempDir(), t.TempDir()
	if dir := os.Getenv("TETRA_REPLAY_SHM_DIR"); dir != "" {
		if _, ok := relativeWithin(dir, inputDir); !ok {
			t.Fatalf("fixture was not created in %s: %s", dir, inputDir)
		}
	}
	input, output := filepath.Join(inputDir, "input"), filepath.Join(inputDir, "output")
	if err := os.WriteFile(filepath.Join(inputDir, "hidden"), []byte("host-only"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := []byte("recorded")
	build := &entryledger.BuildInput{InputPath: input, Output: output,
		ImageRoot: imageDir, WorkDir: imageDir, Files: []entryledger.InputFile{{
			Class: "captured", Path: input, Bytes: source, Digest: entryledger.Digest(source),
		}}}
	paths := replayPaths{root: replayDir, imageRoot: imageDir, build: build}
	if err := paths.materialize(); err != nil {
		t.Fatal(err)
	}
	control := filepath.Join(replayDir, "hidden-control")
	if err := os.WriteFile(control, []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args, err := paths.hermeticArgs(binary)
	if err != nil {
		t.Fatal(err)
	}
	args = append(args, "--", binary, "-namespace-probe", input, output)
	cmd := exec.Command(bwrap, args...)
	cmd.Env = []string{"TETRA_PARALLEL_ENTRY_OUTPUT=" + control}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("namespace probe: %v: %s", err, out)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("namespace wrote to the host output: %v", err)
	}
	if raw, err := os.ReadFile(paths.mapPath(output)); err != nil || string(raw) != "result" {
		t.Fatalf("namespace output = %q, %v", raw, err)
	}
}

func TestReplayRuntimeMountPaths(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux runtime mounts")
	}
	for _, tc := range []struct {
		path     string
		reserved bool
	}{
		{"/dev/shm/task/input", false},
		{"/dev/shm", false},
		{"/dev", true},
		{"/dev/null", true},
		{"/dev/sda", true},
		{"/proc/self/exe", true},
		{"/traceproc/self", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if got := isRuntimeMountPath(tc.path); got != tc.reserved {
				t.Fatalf("reserved = %t, want %t", got, tc.reserved)
			}
		})
	}
}

func TestReplayNamespaceRejectsConflictingStates(t *testing.T) {
	dir := t.TempDir()
	image := filepath.Join(dir, "image")
	for _, test := range []struct {
		name  string
		file  entryledger.InputFile
		dirs  map[string]bool
		files map[string]string
		want  string
	}{
		{"absent directory", entryledger.InputFile{Class: "absent", Scope: "image", Path: "a"},
			map[string]bool{filepath.Join(image, "a"): true}, nil, "absent path"},
		{"listing adds directory", entryledger.InputFile{Class: "listing", Scope: "image",
			Path: "*.t4"}, map[string]bool{filepath.Join(image, "extra.t4"): true}, nil,
			"directory listing differs"},
		{"listing adds file", entryledger.InputFile{Class: "listing", Scope: "image",
			Path: "*.t4"}, nil, map[string]string{filepath.Join(image, "extra.t4"): "staged"},
			"directory listing differs"},
	} {
		t.Run(test.name, func(t *testing.T) {
			paths := replayPaths{root: dir, imageRoot: image, build: &entryledger.BuildInput{
				ImageRoot: image, Files: []entryledger.InputFile{test.file},
			}}
			err := paths.checkNamespaceStates(test.dirs, test.files, filepath.Join(dir, "worker"))
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("state error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestReplayExactPathNamespace(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 replay")
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is unavailable")
	}
	inputDir, replayDir := t.TempDir(), t.TempDir()
	input := filepath.Join(inputDir, "main.tetra")
	output := filepath.Join(inputDir, "nested", "program")
	source := []byte("func main() -> Int:\n    return 17\n")
	if err := os.WriteFile(input, source, 0o600); err != nil {
		t.Fatal(err)
	}
	image, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	work, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	digest, err := entryledger.CompilerDigest()
	if err != nil || strings.HasPrefix(digest, "process-") {
		t.Fatalf("compiler identity = %q, error = %v", digest, err)
	}
	build := &entryledger.BuildInput{InputPath: input, Output: output, Target: "linux-x64",
		ImageRoot: image, WorkDir: work, GoRuntimeVersion: runtime.Version(),
		ProcessArgs: []string{"original.test", "-test.run=TestOriginal"}, Options: compiler.BuildOptions{
			Jobs: 1, MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy, EmitMemoryReport: true,
		}, Files: []entryledger.InputFile{
			{Class: "compiler", Path: "/proc/self/exe", Digest: digest},
			{Class: "captured", Path: input, Digest: entryledger.Digest(source), Bytes: source},
		}}
	fixtureFiles := append([]entryledger.InputFile(nil), build.Files...)
	ledger := filepath.Join(t.TempDir(), "ledger")
	raw, err := json.Marshal(entryledger.EnvironmentSnapshot{Schema: entryledger.EnvironmentSchema,
		LedgerPath: ledger, TestName: "./pkg/TestName", TestNameSet: true})
	if err != nil {
		t.Fatal(err)
	}
	name := ".ledger.environment-fixture"
	if err := os.WriteFile(filepath.Join(filepath.Dir(ledger), name), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	build.Environment = &entryledger.EnvironmentReference{File: name, Digest: entryledger.Digest(raw)}
	paths := replayPaths{root: replayDir, imageRoot: image, ledger: ledger, build: build}
	if err := paths.materialize(); err != nil {
		t.Fatal(err)
	}
	entry := entryledger.Entry{Test: "./pkg/TestName", Entry: "BuildFileWithStatsOpt", Build: build,
		EnvDigest: entryledger.Digest([]byte("null"))}
	observed, err := replayIsolated(paths, entry)
	if err != nil {
		t.Fatal(err)
	}
	if observed.Error != "" || observed.Build.InputPath != input || observed.Build.Output != output ||
		observed.OutputDigests["executable"] == "" ||
		observed.OutputDigests["sidecar:.memory.json"] == "" ||
		!reflect.DeepEqual(observed.Build.ProcessArgs, build.ProcessArgs) {
		t.Fatalf("invalid isolated observation: %+v", observed)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("isolated replay wrote the real output path: %v", err)
	}
	t.Run("GOMAXPROCS keeps all output digests", func(t *testing.T) {
		var baseline map[string]string
		for _, procs := range []string{"1", "4", "32"} {
			values := []string{"GOMAXPROCS=" + procs}
			snapshot, err := json.Marshal(entryledger.EnvironmentSnapshot{
				Schema: entryledger.EnvironmentSchema, LedgerPath: ledger,
				TestName: "./pkg/TestName", TestNameSet: true, Values: values,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(filepath.Dir(ledger), name), snapshot, 0o600); err != nil {
				t.Fatal(err)
			}
			build.Environment.Digest = entryledger.Digest(snapshot)
			env, err := json.Marshal(values)
			if err != nil {
				t.Fatal(err)
			}
			entry.EnvDigest = entryledger.Digest(env)
			got, err := replayIsolated(paths, entry)
			if err != nil {
				t.Fatalf("GOMAXPROCS=%s: %v", procs, err)
			}
			if baseline == nil {
				baseline = got.OutputDigests
			} else if !reflect.DeepEqual(baseline, got.OutputDigests) {
				t.Fatalf("GOMAXPROCS=%s: output digests differ: %v != %v",
					procs, baseline, got.OutputDigests)
			}
		}
	})
	t.Run("traced compiler build", func(t *testing.T) {
		build.Files = append([]entryledger.InputFile(nil), observed.Build.Files...)
		changedCacheKey := false
		for i := range build.Files {
			file := &build.Files[i]
			if file.Class == "absent" && strings.HasSuffix(file.Path, ".tobj") &&
				strings.Contains(file.Path, "/.tetra_cache/") {
				file.Path = filepath.Join(filepath.Dir(file.Path), strings.Repeat("0", 64)+".tobj")
				changedCacheKey = true
			}
		}
		if !changedCacheKey {
			t.Fatal("compiler cache miss was not recorded")
		}
		entry.OutputDigests = observed.OutputDigests
		tracedPaths := replayPaths{root: t.TempDir(), imageRoot: image, ledger: ledger,
			build: build, traced: true}
		if err := tracedPaths.materialize(); err != nil {
			t.Fatal(err)
		}
		got, err := replayIsolated(tracedPaths, entry)
		if err != nil {
			t.Fatal(err)
		}
		if got.Error != "" || !reflect.DeepEqual(got.Build.ProcessArgs, build.ProcessArgs) ||
			!reflect.DeepEqual(got.OutputDigests, observed.OutputDigests) {
			t.Fatalf("traced build differs: %+v", got)
		}
	})
	t.Run("traced V2 publication", func(t *testing.T) {
		v2 := *build
		v2.Files = fixtureFiles
		v2.Options.MemoryRuntimePolicy = compiler.MemoryRuntimeAuto
		v2Entry := entry
		v2Entry.Build = &v2
		plain := replayPaths{root: t.TempDir(), imageRoot: image, ledger: ledger, build: &v2}
		if err := plain.materialize(); err != nil {
			t.Fatal(err)
		}
		original, err := replayIsolated(plain, v2Entry)
		if err != nil || original.Error != "" {
			t.Fatalf("V2 baseline: %+v, %v", original, err)
		}
		selection, err := os.ReadFile(plain.mapPath(output + ".memory-runtime.json"))
		if err != nil || !strings.Contains(string(selection), `"v2"`) {
			t.Fatalf("fixture did not select V2: %q, %v", selection, err)
		}
		v2.Files = original.Build.Files
		v2Entry.OutputDigests = original.OutputDigests
		traced := replayPaths{root: t.TempDir(), imageRoot: image, ledger: ledger,
			build: &v2, traced: true}
		if err := traced.materialize(); err != nil {
			t.Fatal(err)
		}
		got, err := replayIsolated(traced, v2Entry)
		if err != nil || !reflect.DeepEqual(got.OutputDigests, original.OutputDigests) {
			t.Fatalf("traced V2 build: %+v, %v", got, err)
		}
	})
	t.Run("traced build under the verify cache redirect", func(t *testing.T) {
		// A slot image holds the redirected cache root; the source is a test temporary file
		// outside the image or a file of the image.
		fake := filepath.Join(t.TempDir(), "image")
		scratch := filepath.Join(fake, ".cache", "compiler-cache")
		for _, dir := range []string{filepath.Join(fake, "src"), scratch} {
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(fake, "src", "main.tetra"), source, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, input string
			file        entryledger.InputFile
			cache       string
		}{
			{"source outside the image", input, fixtureFiles[1],
				filepath.Join(inputDir, ".tetra_cache")},
			{"source inside the image", filepath.Join(fake, "src", "main.tetra"),
				entryledger.InputFile{Class: "image", Path: "src/main.tetra",
					Digest: entryledger.Digest(source)},
				filepath.Join(scratch, "src", ".tetra_cache")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				values := []string{
					"TETRA_VERIFY_CACHE_ROOT=" + scratch, "TETRA_VERIFY_IMAGE_ROOT=" + fake,
				}
				snapshot, err := json.Marshal(entryledger.EnvironmentSnapshot{
					Schema: entryledger.EnvironmentSchema, LedgerPath: ledger,
					TestName: "./pkg/TestName", TestNameSet: true, Values: values,
				})
				if err != nil {
					t.Fatal(err)
				}
				name := ".ledger.environment-redirect"
				if err := os.WriteFile(filepath.Join(filepath.Dir(ledger), name), snapshot,
					0o600); err != nil {
					t.Fatal(err)
				}
				env, err := json.Marshal(values)
				if err != nil {
					t.Fatal(err)
				}
				redirected := *build
				redirected.ImageRoot, redirected.WorkDir, redirected.InputPath =
					fake, filepath.Join(fake, "src"), tc.input
				redirected.Files = []entryledger.InputFile{fixtureFiles[0], tc.file}
				redirected.Environment = &entryledger.EnvironmentReference{File: name,
					Digest: entryledger.Digest(snapshot)}
				redirectedEntry := entryledger.Entry{Test: "./pkg/TestName",
					Entry: "BuildFileWithStatsOpt", Build: &redirected,
					EnvDigest: entryledger.Digest(env)}
				plain := replayPaths{root: t.TempDir(), imageRoot: fake, ledger: ledger,
					build: &redirected}
				if err := plain.materialize(); err != nil {
					t.Fatal(err)
				}
				original, err := replayIsolated(plain, redirectedEntry)
				if err != nil || original.Error != "" {
					t.Fatalf("redirected baseline: %+v, %v", original, err)
				}
				redirected.Files = append([]entryledger.InputFile(nil), original.Build.Files...)
				missed := false
				for _, file := range redirected.Files {
					path := file.Path
					if file.Scope == "image" {
						path = filepath.Join(fake, filepath.FromSlash(path))
					}
					_, within := relativeWithin(tc.cache, path)
					missed = missed || file.Class == "absent" && within
				}
				if !missed {
					t.Fatalf("cache miss was not recorded under %s: %+v", tc.cache,
						redirected.Files)
				}
				redirectedEntry.OutputDigests = original.OutputDigests
				traced := replayPaths{root: t.TempDir(), imageRoot: fake, ledger: ledger,
					build: &redirected, traced: true}
				if err := traced.materialize(); err != nil {
					t.Fatal(err)
				}
				got, err := replayIsolated(traced, redirectedEntry)
				if err != nil || got.Error != "" ||
					!reflect.DeepEqual(got.OutputDigests, original.OutputDigests) {
					t.Fatalf("traced redirected build: %+v, %v", got, err)
				}
			})
		}
	})
	t.Run("unattested runtime is refused", func(t *testing.T) {
		paths.traced = true
		old := build.GoRuntimeVersion
		build.GoRuntimeVersion = "go1.0"
		defer func() { build.GoRuntimeVersion = old }()
		_, err := replayIsolated(paths, entry)
		if err == nil || !strings.Contains(err.Error(), "runtime startup identity is not attested") {
			t.Fatalf("unattested runtime was not refused: %v", err)
		}
	})
}

func TestReplayOutputParentConflictsWithRecordedAbsence(t *testing.T) {
	inputRoot, replayRoot, imageRoot := t.TempDir(), t.TempDir(), t.TempDir()
	parent := filepath.Join(inputRoot, "missing")
	paths := replayPaths{root: replayRoot, imageRoot: imageRoot, build: &entryledger.BuildInput{
		ImageRoot: imageRoot, WorkDir: inputRoot, Output: filepath.Join(parent, "program"),
		Files: []entryledger.InputFile{{Class: "absent", Scope: "captured", Path: parent}},
	}}
	_, err := paths.hermeticArgs(filepath.Join(t.TempDir(), "worker"))
	if err == nil || !strings.Contains(err.Error(), "recorded absent path") {
		t.Fatalf("recorded absent output parent was accepted: %v", err)
	}
}

func TestReplayScratchMounts(t *testing.T) {
	inputRoot := t.TempDir()
	replayRoot := t.TempDir()
	imageRoot := t.TempDir()
	build := &entryledger.BuildInput{ImageRoot: "/old-image",
		Output: filepath.Join(inputRoot, "out"), Files: []entryledger.InputFile{{
			Class: "captured", Path: filepath.Join(inputRoot, "main.t4"),
		}}}
	paths := replayPaths{root: replayRoot, imageRoot: imageRoot, build: build}
	roots, err := paths.scratchMounts()
	if err != nil || len(roots) != 1 || roots[0] != inputRoot {
		t.Fatalf("scratch roots = %v, error = %v", roots, err)
	}
}

func TestReplayScratchMountsFailClosed(t *testing.T) {
	for _, test := range []struct {
		name   string
		input  string
		replay func(string) string
		want   string
	}{
		{"outside temp", "/etc/passwd", func(dir string) string { return dir }, "outside cache or temp"},
		{"hides replay", "", func(dir string) string { return filepath.Join(dir, "replay") },
			"hides replay data"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input := test.input
			if input == "" {
				input = filepath.Join(dir, "source")
			}
			replay := test.replay(dir)
			if err := os.MkdirAll(replay, 0o700); err != nil {
				t.Fatal(err)
			}
			paths := replayPaths{root: replay, imageRoot: t.TempDir(), build: &entryledger.BuildInput{
				Files: []entryledger.InputFile{{Class: "captured", Path: input}},
			}}
			if _, err := paths.scratchMounts(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("scratch error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestReplayNamespaceUnavailableIsChanged(t *testing.T) {
	image, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	work, err := os.MkdirTemp(filepath.Join(image, ".cache"), "replay-unavailable-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	input := filepath.Join(t.TempDir(), "main.tetra")
	source := []byte("func main() -> Int:\n    return 17\n")
	entry := entryledger.Entry{Schema: entryledger.Schema, Test: "./pkg/TestName",
		Entry: "BuildFileWithStatsOpt", Unrecordable: true, Reason: "closure not attested",
		Build: &entryledger.BuildInput{
			InputPath: input, Output: filepath.Join(filepath.Dir(input), "out"),
			Target: "linux-x64", ImageRoot: image, WorkDir: image, Files: []entryledger.InputFile{
				{Class: "compiler", Path: "/proc/self/exe", Digest: strings.Repeat("a", 64)},
				{Class: "captured", Path: input, Digest: entryledger.Digest(source), Bytes: source},
			}}}
	raw, err := json.Marshal(entry)
	if err != nil {
		t.Fatal(err)
	}
	ledger := filepath.Join(t.TempDir(), "ledger")
	if err := os.WriteFile(ledger, append(raw, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", "")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = w
	runErr := runWithOptions(ledger, work, image, 1, []string{"./pkg/TestName"}, "")
	os.Stdout = previous
	_ = w.Close()
	var output report
	decodeErr := json.NewDecoder(r).Decode(&output)
	_ = r.Close()
	if runErr != nil || decodeErr != nil || len(output.Tests) != 1 ||
		len(output.Tests[0].Entries) != 1 {
		t.Fatalf("report = %+v, run = %v, decode = %v", output, runErr, decodeErr)
	}
	result := output.Tests[0].Entries[0]
	if result.Status != "changed" || !result.Unrecordable || result.IRDiff == "" ||
		!strings.Contains(result.Reason, "isolated replay unavailable") {
		t.Fatalf("unavailable namespace result = %+v", result)
	}
	if _, err := os.Stat(result.IRDiff); err != nil {
		t.Fatalf("missing unavailable-IR explanation: %v", err)
	}
}
