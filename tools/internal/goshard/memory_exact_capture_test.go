package goshard

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

const exactFixtureLeaf = "TestMemory/leaf"
const exactFixtureReading = "soak.go:21: exact native smaps Rss=360 Pss=359 " +
	"AnonHugePages=0 KiB (123 samples)"

func exactFixtureEvents(action string) string {
	var raw strings.Builder
	event := func(action, test, output string) {
		data, _ := json.Marshal(map[string]string{
			"Action": action, "Package": tetraMemoryPackage, "Test": test, "Output": output,
		})
		fmt.Fprintln(&raw, string(data))
	}
	event("run", "TestMemory", "")
	event("run", exactFixtureLeaf, "")
	event("output", exactFixtureLeaf, "soak.go:20"+historicalMemoryMarker+"\n")
	event("output", exactFixtureLeaf, exactFixtureReading+"\n")
	for _, name := range []string{exactFixtureLeaf, "TestMemory"} {
		event("output", name, "--- "+strings.ToUpper(action)+": "+name+" (0.01s)\n")
		event(action, name, "")
	}
	event(action, "", "")
	return raw.String()
}

func TestExactMemoryCaptureNamedRecords(t *testing.T) {
	pass := exactFixtureEvents("pass")
	fail := exactFixtureEvents("fail")
	lines := strings.SplitAfter(pass, "\n")
	replace := func(old, new string) string { return strings.Replace(pass, old, new, 1) }
	duplicate := func(i int) string {
		return strings.Join(slices.Insert(slices.Clone(lines), i, lines[i]), "")
	}
	cases := []struct{ name, input, want string }{
		{"exact", pass, "observed"},
		{"failure", fail, "failed"},
		{"skip", exactFixtureEvents("skip"), "skipped"},
		{"duplicate run", duplicate(1), "incomplete"},
		{"duplicate terminal", duplicate(5), "incomplete"},
		{"duplicate marker", duplicate(2), "incomplete"},
		{"duplicate reading", duplicate(3), "incomplete"},
		{"short", replace("historical rounds=2000000", "short rounds=200000"), "incomplete"},
		{"light", replace(historicalMemoryMarker, ": soak tier=light rounds=200000 observer=VmHWM"),
			"incomplete"},
		{"sibling reading", strings.Replace(lines[3], exactFixtureLeaf, "TestMemory/sibling", 1) +
			strings.Replace(pass, lines[3], "", 1), "incomplete"},
		{"wrong package", strings.ReplaceAll(pass, tetraMemoryPackage, "example.test/memory"),
			"not_observed"},
		{"aggregate only", lines[8], "not_observed"},
		{"synthetic", strings.Replace(pass, lines[4], "", 1), "incomplete"},
		{"mismatched explicit terminal", replace("PASS: "+exactFixtureLeaf, "PASS: TestMemory"),
			"incomplete"},
		{"missing terminal", strings.Replace(pass, lines[5], "", 1), "incomplete"},
		{"zero samples", replace("(123 samples)", "(0 samples)"), "incomplete"},
		{"smaps after terminal", strings.Join(slices.Delete(slices.Clone(lines), 3, 4), "") +
			lines[3], "incomplete"},
		{"failure before observer report", strings.NewReplacer(lines[2], "", lines[3], "").Replace(fail),
			"failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state := &exactMemoryCaseState{}
			if err := scanExactMemoryCases(strings.NewReader(tc.input),
				map[string]*exactMemoryCaseState{exactFixtureLeaf: state}); err != nil {
				t.Fatal(err)
			}
			code := 0
			call := &exactMemoryInvocation{Swap: &scopeSwap{}, ProcessExit: &code}
			row := exactMemoryCase{Status: "not_observed"}
			state.apply(&row, call)
			if row.Status != tc.want {
				t.Fatalf("case=%+v want=%s", row, tc.want)
			}
			if tc.want == "observed" {
				if row.TierLine != 3 || row.SmapsLine != 4 || row.Samples != 123 ||
					row.GoTerminal != "pass" || row.TerminalLine != 6 {
					t.Fatalf("actual records=%+v", row)
				}
				call.Swap.OutPages = 1
				state.apply(&row, call)
				if row.Status != "not_measured" {
					t.Fatalf("swapped case=%+v", row)
				}
				call.Swap = nil
				state.apply(&row, call)
				if row.Status != "not_measured" {
					t.Fatalf("unaccounted case=%+v", row)
				}
			}
		})
	}
}

func TestExactMemoryCaptureRun(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("exact standalone planner requires Linux amd64")
	}
	modes := []string{"bound", "pipeline", "default", "prelaunch", "short", "packaging",
		"refuse non-exact", "single core"}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			out := filepath.Join(root, "reports")
			pkgDir := filepath.Join(root, "compiler/tests/memory")
			cfg := filepath.Join(root, "shards.json")
			inv := filepath.Join(root, "scripts/ci/test-tiers.json")
			testFile := "soak_test.go"
			write := func(path, body string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(cfg, `{"schema":"`+configSchema+`","packages":{"`+tetraMemoryPackage+
				`":{"memory_soaks":true,"shards":1}}}`)
			write(inv, `{"schema":"tetra.verify.test-tiers.v1","state":"complete","legs":[
				{"id":"cold.sharded-historical-soaks","cases":["`+memoryCasePrefix+exactFixtureLeaf+`"]}]}`)
			write(filepath.Join(pkgDir, testFile), "package memory\nfunc TestMemory(t *testing.T) {\n"+
				"runTieredSoakRSSV19(t)\n}\n")
			raw := exactFixtureEvents("pass")
			start := time.Unix(200, 0).UTC()
			scope := verifyexec.Outcome{
				StartedAt: start, EndedAt: start.Add(time.Second), SwapAccounted: true,
			}
			var submission verifyexec.Job
			var launched bool
			opts := Options{
				Out: out, Root: root, Config: cfg, Patterns: []string{tetraMemoryPackage}, Timeout: time.Minute,
				RetainExactMemoryEvidence: mode != "default", ExactMemorySlots: 1, MaxHeavy: 1,
				Env: []string{
					"TETRA_MEMORY_SOAK_TIER=full", "TETRA_MEMORY_SOAK_PIN=1",
					"FIXTURE_PRIVATE=not-retained",
				},
				Stream: io.Discard, Class: "cold",
				// The executor records commands without starting any processes.
				exactCores: func() ([]*cpuCore, error) {
					if mode == "single core" {
						return []*cpuCore{{cpus: []int{0, 1}}}, nil
					}
					return []*cpuCore{
						{cpus: []int{0}}, {cpus: []int{1}}, {cpus: []int{2}}, {cpus: []int{3}},
					}, nil
				},
				memoryState: func() (memoryState, error) {
					return memoryState{Available: reserveBytes + 8<<30}, nil
				},
				Executor: memoryCaptureExecutor(func(job verifyexec.Job) (verifyexec.Outcome, error) {
					switch {
					case job.Name == "go list":
						_, err := fmt.Fprintf(job.Stdout, `{"ImportPath":%q,"Dir":%q,"TestGoFiles":[%q]}`,
							tetraMemoryPackage, pkgDir, testFile)
						return scope, err
					case job.Name == "build "+tetraMemoryPackage:
						write(job.Argv[slices.Index(job.Argv, "-o")+1], "fixture binary")
					case job.Name == "list "+tetraMemoryPackage:
						_, err := io.WriteString(job.Stdout, "TestMemory\n")
						return scope, err
					case strings.HasPrefix(job.Name, "shard "):
						if mode == "prelaunch" {
							return verifyexec.Outcome{}, fmt.Errorf("no admission")
						}
						launched, submission = true, job
						if mode == "packaging" {
							dirs, _ := filepath.Glob(filepath.Join(out, "exact-memory-evidence-*"))
							write(filepath.Join(dirs[0], "manifest.json"), "occupied")
						}
						_, err := io.WriteString(job.Stdout, raw)
						return scope, err
					default:
						return verifyexec.Outcome{}, fmt.Errorf("unexpected job %s", job.Name)
					}
					return scope, nil
				}),
			}
			switch mode {
			case "pipeline":
				opts.PipelineExact = true
				opts.ExactMemoryMask = "0"
			case "short":
				opts.Env[0] += "short"
			case "refuse non-exact":
				opts.ExactMemorySlots = 0
			}
			err := Run(opts)
			switch mode {
			case "single core":
				if err == nil || !strings.Contains(err.Error(), "2 distinct cores") || launched {
					t.Fatalf("single core: launched=%t err=%v", launched, err)
				}
				return
			case "refuse non-exact":
				if err == nil || !strings.Contains(err.Error(), "needs standalone") {
					t.Fatalf("accepted non-exact retention: %v", err)
				}
				return
			case "short", "prelaunch":
				if err == nil || launched {
					t.Fatalf("expected refusal or no admission, got launched=%t err=%v", launched, err)
				}
			default:
				if err != nil || !launched {
					t.Fatalf("unexpected run result: launched=%t err=%v", launched, err)
				}
			}
			var results runResults
			if err := readJSON(filepath.Join(out, "results.json"), &results); err != nil {
				t.Fatal(err)
			}
			if data, err := os.ReadFile(filepath.Join(out, "tests.json")); err != nil || len(data) == 0 {
				t.Fatalf("missing original inventory: %v", err)
			}
			if dirs, _ := filepath.Glob(filepath.Join(out, ".binaries-*")); len(dirs) != 0 {
				t.Fatalf("scratch binaries survived: %v", dirs)
			}
			ref := results.ExactMemoryEvidence
			if mode == "default" || mode == "packaging" {
				if ref != nil || results.Outcome != "pass" {
					t.Fatalf("changed normal result: %+v", results)
				}
				if mode == "default" {
					if len(results.Pipeline) != 0 || submission.Argv[0] != "go" {
						t.Fatal("the default run used the opt-in pipeline")
					}
					dirs, _ := filepath.Glob(filepath.Join(out, "exact-memory-evidence-*"))
					if len(dirs) != 0 {
						t.Fatalf("default created evidence directories: %v", dirs)
					}
				}
				return
			}
			if ref == nil {
				t.Fatal("missing attempt manifest reference")
			}
			path := filepath.Join(out, ref.Path)
			meta := readExactFixtureFile(t, path)
			if *ref != exactEvidenceRef(ref.Path, meta) || strings.Contains(string(meta), "not-retained") {
				t.Fatal("manifest reference mismatch or raw environment retained")
			}
			info, statErr := os.Stat(path)
			end := results.Started.Add(time.Duration(results.Seconds * float64(time.Second)))
			if statErr != nil || info.ModTime().After(end) || info.Mode().Perm() != 0o600 {
				t.Fatalf("manifest outside timed reporting boundary or wrong mode: %v", statErr)
			}
			var m exactMemoryManifest
			if err := json.Unmarshal(meta, &m); err != nil {
				t.Fatal(err)
			}
			if m.ReportRoot != out || m.Checkout != root || !m.Started.Equal(results.Started) ||
				m.Attempt != filepath.Dir(ref.Path) || m.ProtectedStatus != "INCOMPLETE" ||
				m.LocalStatus != "incomplete" {
				t.Fatalf("wrong local/shared authority boundary: %+v", m)
			}
			if mode == "short" {
				if len(m.Shards) != 0 || len(m.Preparation) != 0 {
					t.Fatalf("short was attributed to historical scopes: %+v", m)
				}
				return
			}
			if len(m.Preparation) != 3 || m.Binary == nil || len(m.Shards) != 1 ||
				m.Inputs["historical_inventory"] != exactEvidenceRef(inv, readExactFixtureFile(t, inv)) ||
				m.Inputs["shard_config"] != exactEvidenceRef(cfg, readExactFixtureFile(t, cfg)) {
				t.Fatalf("wrong input or preparation context: %+v", m)
			}
			record := m.Shards[0]
			if record.Invocation == nil || len(record.Cases) != 1 {
				t.Fatalf("missing exact invocation or case: %+v", record)
			}
			if mode == "prelaunch" {
				if record.Raw != nil || record.Invocation.Started != nil ||
					record.Cases[0].Status != "not_observed" {
					t.Fatalf("bound a scope that never ran: %+v", record)
				}
				return
			}
			rawPath := filepath.Join("shards", slug(tetraMemoryPackage)+"-0.jsonl")
			bytes := readExactFixtureFile(t, filepath.Join(out, rawPath))
			call := record.Invocation
			if mode == "pipeline" &&
				!slices.Equal(call.Argv[:min(4, len(call.Argv))], []string{"taskset", "-c",
					opts.ExactMemoryMask, "go"}) {
				t.Fatalf("retained invocation lacks the selected CPU: %v", call.Argv)
			}
			envHash := sha256.Sum256([]byte(strings.Join(submission.Env, "\x00")))
			if string(bytes) != raw || record.Raw == nil ||
				*record.Raw != exactEvidenceRef(rawPath, bytes) ||
				!slices.Equal(call.Argv, submission.Argv) || call.Dir != submission.Dir ||
				call.EnvSHA256 != fmt.Sprintf("%x", envHash) ||
				call.RunKey != "" || call.Started == nil || !call.Started.Equal(start) || call.Swap == nil ||
				!call.NoSwap || record.Cases[0].Status != "observed" || record.Cases[0].Samples != 123 {
				t.Fatalf("wrong original stream, job or named observation: %+v", record)
			}
		})
	}
}

func TestExactMemoryCaptureRejectsMismatchedPayload(t *testing.T) {
	modes := []string{"unrelated loss", "replaced stream", "missing stream", "replaced binary"}
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "shards"), 0o700); err != nil {
				t.Fatal(err)
			}
			capture, err := beginExactMemoryCapture(root, root, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			capture.binary = filepath.Join(root, "fixture.test")
			replace := func(path, data string) {
				t.Helper()
				if err := os.WriteFile(path+".new", []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path+".new", path); err != nil {
					t.Fatal(err)
				}
			}
			replace(capture.binary, "fixture")
			if capture.prepared, err = os.Lstat(capture.binary); err != nil {
				t.Fatal(err)
			}
			job := shard{
				Package: goPackage{ImportPath: tetraMemoryPackage, Dir: root},
				Names:   []string{"TestMemory"}, ExactMemory: []string{exactFixtureLeaf},
				Binary: capture.binary, Soak: true,
			}
			unrelated := job
			unrelated.Index = 1
			unrelated.Names, unrelated.ExactMemory = []string{"TestOther"}, []string{"TestOther"}
			raw := exactFixtureEvents("fail")
			opts := Options{
				exactCapture: capture, Class: "cold", Timeout: time.Second, Stream: io.Discard,
				Env: []string{"TETRA_MEMORY_SOAK_TIER=full"},
				Executor: memoryCaptureExecutor(func(job verifyexec.Job) (verifyexec.Outcome, error) {
					start := time.Now()
					_, err := io.WriteString(job.Stdout, raw)
					return verifyexec.Outcome{StartedAt: start, EndedAt: time.Now(), ExitCode: 1}, err
				}),
			}
			item := runShard(t.Context(), root, opts, job)
			completed := []jobResult{item}
			path := filepath.Join(root, "shards", slug(tetraMemoryPackage)+"-0.jsonl")
			switch mode {
			case "unrelated loss":
				completed = append(completed, runShard(t.Context(), root, opts, unrelated))
				otherPath := filepath.Join(root, "shards", slug(tetraMemoryPackage)+"-1.jsonl")
				if err := os.Remove(otherPath); err != nil {
					t.Fatal(err)
				}
			case "missing stream":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "replaced stream":
				replace(path, raw)
			case "replaced binary":
				replace(capture.binary, "fixture")
			}
			if _, err := capture.save([]shard{job, unrelated}, completed); err != nil {
				t.Fatal(err)
			}
			got := capture.Shards[0]
			unmeasured := capture.Shards[1]
			switch mode {
			case "unrelated loss":
				if capture.LocalStatus != "failed" || got.Cases[0].GoTerminal != "fail" || got.Raw == nil ||
					unmeasured.Raw != nil || unmeasured.Cases[0].Status != "not_observed" {
					t.Fatalf("unique required failure lost: %+v / %+v", got, unmeasured)
				}
			case "replaced binary":
				if capture.Binary != nil || capture.LocalStatus != "incomplete" || got.Raw == nil ||
					got.Cases[0].GoTerminal != "" {
					t.Fatalf("attributed raw bytes to a replaced binary: %+v", got)
				}
			default:
				if capture.LocalStatus != "incomplete" || got.Raw != nil || got.Cases[0].GoTerminal != "" {
					t.Fatalf("attributed missing or replaced bytes: %+v", got)
				}
			}
		})
	}
}

func TestExactMemoryCaptureRealConverter(t *testing.T) {
	const fixtureMode = "TETRA_TEST_EXACT_CONVERTER_FIXTURE"
	if os.Getenv(fixtureMode) == "1" {
		t.Run("leaf", func(t *testing.T) {
			t.Log(strings.TrimPrefix(historicalMemoryMarker, ": "))
			_, reading, _ := strings.Cut(exactFixtureReading, ": ")
			t.Log(reading)
		})
		return
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "tool", "test2json", "-t", "-p", tetraMemoryPackage,
		exe, "-test.v=test2json", "-test.run=^"+t.Name()+"$")
	cmd.Env = envWith(os.Environ(), map[string]string{fixtureMode: "1"})
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("tiny test2json fixture: %v\n%s", err, raw)
	}
	state := &exactMemoryCaseState{}
	if err := scanExactMemoryCases(strings.NewReader(string(raw)),
		map[string]*exactMemoryCaseState{t.Name() + "/leaf": state}); err != nil {
		t.Fatal(err)
	}
	code := 0
	row := exactMemoryCase{Status: "not_observed"}
	state.apply(&row, &exactMemoryInvocation{Swap: &scopeSwap{}, ProcessExit: &code})
	if row.Status != "observed" || row.Samples != 123 {
		t.Fatalf("real converter records not addressed to leaf: %+v\n%s", row, raw)
	}
}

func readExactFixtureFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
