package full

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
)

func TestOrdinaryLiveOnlyExclusionsDoNotHideNamesakes(t *testing.T) {
	leg := inventoryLeg{ID: "merge.go", CommandLines: []string{
		"go test -json ./compiler/... ./cli/... ./tools/... -count=1 -timeout=45m"},
		LiveOnly: []liveonly.Entry{{Package: "./tools/example", Test: "TestLive",
			Reason: "fixture", Inputs: []string{"input"}}}}
	plan := legProofs{packages: []goshard.DiscoveredPackage{
		{ImportPath: "tetra_language/tools/example", Tests: []string{"TestLive", "TestAlso"}},
		{ImportPath: "tetra_language/other", Tests: []string{"TestLive"}},
	}, omitted: map[string]ledger.Result{"./tools/example/TestAlso": {ID: "./tools/example/TestAlso"}}}
	command, _, err := goProofCommandWithLive(leg, plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(command, "\n") {
		if strings.Contains(line, "tetra_language/tools/example") &&
			!strings.Contains(line, "-skip '^(TestAlso|TestLive)$'") {
			t.Fatalf("affected package command=%q", line)
		}
		if strings.Contains(line, "tetra_language/other") && strings.Contains(line, "-skip") {
			t.Fatalf("namesake was excluded: %q", line)
		}
	}
}

func TestColdSuiteExcludesNamesOnlyInTheirPackage(t *testing.T) {
	leg := inventoryLeg{ID: "cold.unsharded", CommandLines: []string{
		"go test -json ./compiler/... ./cli/... ./tools/... -count=1 -timeout=120m"},
		LiveOnly: []liveonly.Entry{{Package: "./tools/example", Test: "TestLive",
			Reason: "fixture", Inputs: []string{"input"}}}}
	command, err := splitColdSuite(leg)
	if err != nil || strings.Count(command, "-skip") != 1 ||
		!strings.Contains(command, "'tetra_language/tools/example'") ||
		!strings.Contains(command, `go test -json "${packages[@]}"`) ||
		!strings.Contains(command, "'./tools/example' -skip '^(TestLive)$'") {
		t.Fatalf("command=%q err=%v", command, err)
	}
	leg.LiveOnly[0].Package = "./tools/unsafe;command"
	if _, err := splitColdSuite(leg); err == nil {
		t.Fatal("unsafe package was accepted")
	}
}

func TestColdSuiteExclusionExecutesBothPackageGroups(t *testing.T) {
	for _, tc := range []struct {
		name, listed string
		failFirst    bool
		wantTests    int
		wantError    bool
	}{
		{"pass", "tetra_language/sample\ntetra_language/tools/example", false, 2, false},
		{"first fails", "tetra_language/sample\ntetra_language/tools/example", true, 2, true},
		{"missing target", "tetra_language/sample", false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			stub := `#!/usr/bin/env bash
set -euo pipefail
if [[ "$1" == list ]]; then printf '%s\n' "$SIM_GO_LIST"; exit 0; fi
printf '%s\n' "$*" >> "$SIM_GO_LOG"
if [[ "$SIM_GO_FAIL_FIRST" == 1 && "$*" == *tetra_language/sample* ]]; then exit 1; fi
`
			if err := os.WriteFile(filepath.Join(dir, "go"), []byte(stub), 0o700); err != nil {
				t.Fatal(err)
			}
			leg := inventoryLeg{ID: "cold.unsharded", CommandLines: []string{
				"go test -json ./compiler/... ./cli/... ./tools/... -count=1 -timeout=120m"},
				LiveOnly: []liveonly.Entry{{Package: "./tools/example", Test: "TestLive",
					Reason: "fixture", Inputs: []string{"input"}}}}
			command, err := splitColdSuite(leg)
			if err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(dir, "go.log")
			cmd := exec.Command("bash", "-euo", "pipefail", "-c", command)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"),
				"SIM_GO_LIST="+tc.listed, "SIM_GO_LOG="+log,
				fmt.Sprintf("SIM_GO_FAIL_FIRST=%d", map[bool]int{false: 0, true: 1}[tc.failFirst]))
			err = cmd.Run()
			if (err != nil) != tc.wantError {
				t.Fatalf("command error=%v", err)
			}
			data, readErr := os.ReadFile(log)
			if readErr != nil && !os.IsNotExist(readErr) {
				t.Fatal(readErr)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(data) == 0 {
				lines = nil
			}
			if len(lines) != tc.wantTests {
				t.Fatalf("calls=%q", data)
			}
			if len(lines) == 2 && (strings.Contains(lines[0], "-skip") ||
				!strings.Contains(lines[0], "tetra_language/sample") ||
				!strings.Contains(lines[1], "./tools/example -skip ^(TestLive)$")) {
				t.Fatalf("calls=%q", data)
			}
		})
	}
}

func TestLiveOnlyComparesInputsBeforeAndAfter(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		status              string
		called              bool
	}{
		{"matching", "image", "image", "passed", true},
		{"changed before", "other", "other", "incomplete", false},
		{"changed after", "image", "other", "incomplete", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			image, live, run := t.TempDir(), t.TempDir(), t.TempDir()
			write := func(root, value string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(root, "input"), []byte(value), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(image, "image")
			write(live, tc.before)
			called := false
			var usedTemp string
			executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (
				verifyexec.Outcome, error,
			) {
				called = true
				if job.Dir != live || !strings.Contains(job.Argv[4], "^(TestLive)$") {
					t.Fatalf("job=%+v", job)
				}
				for _, entry := range job.Env {
					if strings.HasPrefix(entry, "GOTMPDIR=") {
						usedTemp = strings.TrimPrefix(entry, "GOTMPDIR=")
					}
				}
				if !strings.HasPrefix(usedTemp, run+string(os.PathSeparator)) {
					t.Fatalf("live temporary directory is outside the run: %s", usedTemp)
				}
				if info, err := os.Stat(usedTemp); err != nil || !info.IsDir() {
					t.Fatalf("live temporary directory is unavailable: %v", err)
				}
				for _, line := range []string{
					`{"Action":"start","Package":"tetra_language/p"}`,
					`{"Action":"output","Package":"tetra_language/p","Test":"TestLive",` +
						`"Output":"--- PASS: TestLive (0.00s)\n"}`,
					`{"Action":"pass","Package":"tetra_language/p","Test":"TestLive"}`,
					`{"Action":"pass","Package":"tetra_language/p","Elapsed":1}`,
				} {
					_, _ = fmt.Fprintln(job.Stdout, line)
				}
				write(live, tc.after)
				return verifyexec.Outcome{}, nil
			})
			entries := []liveonly.Entry{{Package: "./p", Test: "TestLive", Reason: "fixture",
				Inputs: []string{"input"}}}
			leg := inventoryLeg{ID: "cold.live-only", Kind: "live", Class: "cold",
				Validator: "none", CPUSeconds: 20, WallSeconds: 20,
				CommandLines: []string{
					"go test -json ./p -run <live-pattern> -count=1 -timeout=120m"}}
			result, _, err := runLiveOnly(context.Background(), executor, "run", live, image,
				run, run, nil, entries, leg)
			if err != nil || result.Status != tc.status || called != tc.called ||
				(tc.status == "incomplete" && !strings.Contains(result.Detail, "input")) {
				t.Fatalf("result=%+v called=%t err=%v", result, called, err)
			}
			if called {
				if _, err := os.Stat(usedTemp); !os.IsNotExist(err) {
					t.Fatalf("live temporary directory was not removed: %v", err)
				}
			}
		})
	}
}

func TestCombinedLiveTimeoutUsesBothPackageDurations(t *testing.T) {
	for _, tc := range []struct {
		name          string
		first, second int
		bad           bool
	}{
		{"under limit", 1000, 1500, false},
		{"rounded boundary", 1000, 1700, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for index, duration := range []int{tc.first, tc.second} {
				data := fmt.Sprintf("{\"Action\":\"start\",\"Package\":\"tetra_language/p\"}\n"+
					"{\"Action\":\"pass\",\"Package\":\"tetra_language/p\",\"Elapsed\":%d}\n",
					duration)
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(index)), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			err := checkCombinedLiveTimeout(dir, "0", "1", "./p")
			if (err != nil) != tc.bad {
				t.Fatalf("timeout error=%v", err)
			}
		})
	}
}

func TestColdLiveOnlyRunsAfterExclusionAndRequiresStableInputs(t *testing.T) {
	for _, mutate := range []bool{false, true} {
		t.Run(fmt.Sprintf("mutate=%t", mutate), func(t *testing.T) {
			opts, plan, _, slots, maps := machineFixture(t)
			image := slots.lease.path
			write := func(path, content string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, root := range []string{image, opts.Root} {
				write(filepath.Join(root, "input"), "same")
			}
			write(filepath.Join(image, "sample", "sample_test.go"),
				"package sample\nimport \"testing\"\nfunc TestPass(t *testing.T) {}\n")
			write(filepath.Join(image, "tools/example", "example_test.go"),
				"package example\nimport \"testing\"\n"+
					"func TestRemain(t *testing.T) {}\nfunc TestLive(t *testing.T) {}\n")
			plan.LiveOnly = []liveonly.Entry{{Package: "./tools/example", Test: "TestLive",
				Reason: "fixture", Inputs: []string{"input"}}}
			plan.Legs = []inventoryLeg{
				{ID: "merge.go", Kind: "go", Class: "merge", Validator: "none", CPUSeconds: 20,
					WallSeconds: 20, CommandLines: []string{
						"go test -json ./compiler/... ./cli/... ./tools/... -count=1 -timeout=45m"}},
				{ID: "cold.unsharded", Kind: "go", Class: "cold", Validator: "none", CPUSeconds: 20,
					WallSeconds: 20, CommandLines: []string{
						"go test -json ./compiler/... ./cli/... ./tools/... -count=1 -timeout=120m"}},
				{ID: "shards", Kind: "sharded", Class: "cold", CPUSeconds: 20, WallSeconds: 20,
					Patterns:    []string{"./..."},
					ShardLimits: &shardLimits{WallSeconds: 20, DefaultCPUSeconds: 20}},
				{ID: "cold.live-only", Kind: "live", Class: "cold", Validator: "none",
					CPUSeconds: 20, WallSeconds: 20, CommandLines: []string{
						"go test -json ./tools/example -run <live-pattern> -count=1 -timeout=120m"}},
				{ID: "maps", Kind: "maps", Class: "cold", CPUSeconds: 20, WallSeconds: 20},
			}
			raw, err := json.Marshal(plan)
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(image, "scripts/ci/test-tiers.json"), string(raw))
			base := &fakeExecutor{}
			var mu sync.Mutex
			counts := map[string]int{}
			emit := func(job verifyexec.Job, pkg, name string) {
				encoder := json.NewEncoder(job.Stdout)
				_ = encoder.Encode(goEvent{Action: "start", Package: pkg})
				_ = encoder.Encode(goEvent{Action: "output", Package: pkg, Test: name,
					Output: "--- PASS: " + name + " (0.00s)\n"})
				_ = encoder.Encode(goEvent{Action: "pass", Package: pkg, Test: name})
				_ = encoder.Encode(goEvent{Action: "pass", Package: pkg, Elapsed: 1})
			}
			executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
				verifyexec.Outcome, error,
			) {
				mu.Lock()
				counts[job.Name]++
				mu.Unlock()
				switch {
				case job.Name == "go list":
					encoder := json.NewEncoder(job.Stdout)
					for _, pkg := range []struct{ path, dir, test string }{
						{"tetra_language/sample", "sample", "sample_test.go"},
						{"tetra_language/tools/example", "tools/example", "example_test.go"},
					} {
						_ = encoder.Encode(map[string]any{"ImportPath": pkg.path,
							"Dir": filepath.Join(image, pkg.dir), "TestGoFiles": []string{pkg.test}})
					}
				case job.Name == "cold.unsharded" || job.Name == "merge.go":
					if !strings.Contains(job.Argv[4], "'./tools/example' -skip '^(TestLive)$'") {
						t.Errorf("missing package-specific skip: %s", job.Argv[4])
					}
					emit(job, "tetra_language/sample", "TestPass")
					emit(job, "tetra_language/tools/example", "TestRemain")
				case job.Name == "list tetra_language/sample":
					_, _ = fmt.Fprintln(job.Stdout, "TestPass")
				case job.Name == "list tetra_language/tools/example":
					_, _ = fmt.Fprintln(job.Stdout, "TestLive\nTestRemain")
				case strings.HasPrefix(job.Name, "shard tetra_language/sample:"):
					emit(job, "tetra_language/sample", "TestPass")
				case strings.HasPrefix(job.Name, "shard tetra_language/tools/example:"):
					if !strings.Contains(strings.Join(job.Argv, " "), "-test.skip=^(TestLive)$") {
						t.Errorf("missing shard exclusion: %v", job.Argv)
					}
					emit(job, "tetra_language/tools/example", "TestRemain")
				case job.Name == "cold.live-only":
					if job.Dir != opts.Root {
						t.Errorf("live job ran in %s", job.Dir)
					}
					emit(job, "tetra_language/tools/example", "TestLive")
					if mutate {
						write(filepath.Join(opts.Root, "input"), "changed")
					}
				default:
					return base.Run(ctx, job)
				}
				return verifyexec.Outcome{}, nil
			})
			code, err := runPlan(context.Background(), opts,
				verify.Services{Executor: executor}, plan, raw)
			want := 0
			if mutate {
				want = 2
			}
			if code != want || err != nil || counts["merge.go"] != 0 ||
				counts["cold.live-only"] != 1 || maps.called != 1-want/2 {
				t.Fatalf("code=%d err=%v jobs=%v maps=%d", code, err, counts, maps.called)
			}
			runs, err := os.ReadDir(opts.RunDir)
			if err != nil || len(runs) != 1 {
				t.Fatalf("runs=%v err=%v", runs, err)
			}
			receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, runs[0].Name()))
			if err != nil || mutate && (receipt.Status != "incomplete" ||
				!strings.Contains(strings.Join(receipt.Warnings, "\n"), "input")) {
				t.Fatalf("receipt=%+v err=%v", receipt, err)
			}
			const fresh = "Live-only tests are always fresh by design."
			if !strings.Contains(strings.Join(receipt.Warnings, "\n"), fresh) ||
				!strings.Contains(opts.Output.(interface{ String() string }).String(), fresh) {
				t.Fatalf("live-only freshness missing from receipt or output: %+v", receipt.Warnings)
			}
			if !mutate {
				opts.Cold = false
				image = filepath.Join(opts.Root, "ordinary-slot")
				write(filepath.Join(image, "input"), "same")
				write(filepath.Join(image, ".toolchain", "launcher"), "go")
				write(filepath.Join(image, "sample", "sample_test.go"),
					"package sample\nimport \"testing\"\nfunc TestPass(t *testing.T) {}\n")
				write(filepath.Join(image, "tools/example", "example_test.go"),
					"package example\nimport \"testing\"\n"+
						"func TestRemain(t *testing.T) {}\nfunc TestLive(t *testing.T) {}\n")
				write(filepath.Join(image, "scripts/ci/test-tiers.json"), string(raw))
				slots.lease.path = image
				mu.Lock()
				counts = map[string]int{}
				mu.Unlock()
				code, err := runPlan(context.Background(), opts,
					verify.Services{Executor: executor}, plan, raw)
				if code != 0 || err != nil || counts["merge.go"] != 1 ||
					counts["cold.unsharded"] != 1 || counts["cold.live-only"] != 1 {
					t.Fatalf("ordinary code=%d err=%v jobs=%v", code, err, counts)
				}
				ordinaryRuns, err := os.ReadDir(opts.RunDir)
				if err != nil || len(ordinaryRuns) != 2 {
					t.Fatalf("ordinary runs=%v err=%v", ordinaryRuns, err)
				}
				for _, run := range ordinaryRuns {
					if run.Name() == runs[0].Name() {
						continue
					}
					receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, run.Name()))
					if err != nil || !strings.Contains(strings.Join(receipt.Warnings, "\n"), fresh) {
						t.Fatalf("ordinary receipt=%+v err=%v", receipt, err)
					}
				}
				if strings.Count(opts.Output.(interface{ String() string }).String(), fresh) != 2 {
					t.Fatal("ordinary output did not repeat the freshness notice")
				}
			}
		})
	}
}
