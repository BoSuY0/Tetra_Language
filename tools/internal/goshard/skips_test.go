package goshard

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/skips"
)

type skipExecutor struct{}

func (skipExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	for _, line := range []string{
		`{"Action":"output","Test":"TestSkip/sub","Output":"    fixture_test.go:7: fixture missing\n"}`,
		`{"Action":"output","Test":"TestSkip/sub","Output":"--- SKIP: TestSkip/sub (0.00s)\n"}`,
		`{"Action":"skip","Test":"TestSkip/sub"}`,
		`{"Action":"output","Test":"TestSkip","Output":"--- PASS: TestSkip (0.00s)\n"}`,
		`{"Action":"pass","Test":"TestSkip"}`,
	} {
		_, _ = fmt.Fprintln(job.Stdout, line)
	}
	return verifyexec.Outcome{}, nil
}

func TestShardSkipApprovalUsesActualJobEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		approved    bool
	}{
		{"unset in job", "", true},
		{"set in job", "present", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "shards"), 0o700); err != nil {
				t.Fatal(err)
			}
			opts := Options{Timeout: time.Minute, Stream: io.Discard, Executor: skipExecutor{},
				Env: []string{"FIXTURE=outer"}, ApproveSkip: func(pkg, test, message string,
					env []string) string {
					if pkg == "tetra_language/p" && test == "TestSkip/sub" &&
						message == "fixture missing" &&
						strings.Contains("\n"+strings.Join(env, "\n")+"\n", "\nFIXTURE=\n") {
						return "fixture missing (env_unset: FIXTURE empty)"
					}
					return ""
				}}
			job := shard{Package: goPackage{ImportPath: "tetra_language/p", Dir: root},
				Names: []string{"TestSkip"}, Env: map[string]string{"FIXTURE": tc.value}}
			result := runShard(context.Background(), root, opts, job)
			if result.Err != nil || (len(result.Failures) == 0) != tc.approved {
				t.Fatalf("result=%+v", result)
			}
			if tc.approved && (len(result.Tests) != 2 || result.Tests[1].Detail == "") {
				t.Fatalf("approved detail missing: %+v", result.Tests)
			}
		})
	}
}

func TestShardSkipInventoryUsesPackagePathsAndExactConditions(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	entries := []skips.Entry{}
	for _, name := range []string{"TestSkipped", "TestHasSkip/inner"} {
		entries = append(entries, skips.Entry{Package: "./skips", Test: name, Reason: "fixture",
			When: skips.Condition{Kind: "env_unset", Names: []string{"FIXTURE"}}})
	}
	inventory := filepath.Join(root, "inventory.json")
	if err := writeJSON(inventory, map[string]any{"approved_skips": entries}); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"", "present"} {
		out := filepath.Join(root, "out-"+value)
		err := Run(Options{Root: root, Out: out, Patterns: []string{"./skips"},
			SkipInventory: inventory, MaxHeavy: 1, Timeout: time.Minute, Stream: io.Discard,
			Env:         envWith(os.Environ(), map[string]string{"FIXTURE": value}),
			memoryState: fixtureMemory})
		if (err == nil) != (value == "") {
			t.Fatalf("FIXTURE=%q, runner error=%v", value, err)
		}
		var report runResults
		if err := readJSON(filepath.Join(out, "results.json"), &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Packages) != 1 || len(report.Packages[0].Tests) != 3 {
			t.Fatalf("missing terminal tests: %+v", report.Packages)
		}
		if value == "" {
			for _, test := range report.Packages[0].Tests {
				if test.Outcome == "skip" && !strings.Contains(test.Detail, "FIXTURE empty") {
					t.Fatalf("approved skip lost its condition: %+v", test)
				}
			}
		}
	}
}

func TestShardSkipInventoryRejectsUnreadableAndAmbiguousPolicies(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		callback   bool
	}{
		{name: "missing"},
		{name: "malformed", data: `{"approved_skips":`},
		{name: "invalid", data: `{"approved_skips":[{}]}`},
		{name: "callback", data: `{"approved_skips":[]}`, callback: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.data != "" {
				fixtureFile(t, root, "inventory.json", tc.data)
			}
			opts := Options{Root: root, Out: filepath.Join(root, "out"), MaxHeavy: 1,
				Timeout: time.Minute, SkipInventory: "inventory.json", Patterns: []string{"./p"}}
			if tc.callback {
				opts.ApproveSkip = func(string, string, string, []string) string { return "" }
			}
			if err := Run(opts); err == nil || !strings.Contains(err.Error(), "skip") {
				t.Fatalf("invalid skip policy was not refused: %v", err)
			}
		})
	}
}

func TestShardSkipInventoryRequiresDiscoveredPackagesInsideRoot(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	for _, tc := range []struct{ name, root, dir string }{
		{"missing root", filepath.Join(root, "missing"), root},
		{"missing package", root, filepath.Join(root, "missing")},
		{"outside package", root, outside},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := inventorySkipApprover(tc.root, nil,
				[]goPackage{{ImportPath: "example/p", Dir: tc.dir}})
			if err == nil {
				t.Fatal("accepted a package without a repository directory")
			}
		})
	}
	entries := []skips.Entry{{Package: "./.", Test: "TestSkipped", Reason: "fixture",
		When: skips.Condition{Kind: "env_unset", Names: []string{"FIXTURE"}}}}
	approve, err := inventorySkipApprover(root, entries,
		[]goPackage{{ImportPath: "example/root", Dir: root}})
	if err != nil {
		t.Fatal(err)
	}
	if approve("example/root", "TestSkipped", "fixture", nil) == "" {
		t.Fatal("root package lost its exact conditional approval")
	}
	if approve("example/undiscovered", "TestSkipped", "fixture", nil) != "" {
		t.Fatal("approved an undiscovered package")
	}
}
