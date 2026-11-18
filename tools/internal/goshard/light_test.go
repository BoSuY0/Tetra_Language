package goshard

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// weightRecorder runs each job directly and keeps its compiler weight under the
// first word of the job name.
type weightRecorder struct {
	mu      sync.Mutex
	weights map[string]int
	calls   []string
}

func (r *weightRecorder) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	r.mu.Lock()
	r.weights[strings.Fields(job.Name)[0]] = job.CompilerWeight
	r.calls = append(r.calls, job.Name)
	r.mu.Unlock()
	return verifyexec.Direct{}.Run(ctx, job)
}

func TestDefaultRSSMakesUnlistedPackagesLight(t *testing.T) {
	t.Setenv("GOWORK", "off")
	for _, tc := range []struct {
		name               string
		rss                int
		build, list, shard int
		light              bool
	}{
		// After the shared vet a build is one Go build, so it holds no slot.
		{"no default", 0, 0, 0, 1, false},
		{"default under the light limit", 64, 0, 0, 0, true},
		{"default over the light limit", 900, 0, 0, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtureModule(t)
			fixtureFile(t, root, "shards.json", fmt.Sprintf(
				`{"schema":"tetra.test.go-shard.config.v1","default_rss_mib":%d,"packages":{}}`,
				tc.rss))
			recorder := &weightRecorder{weights: map[string]int{}}
			err := Run(Options{Root: root, Out: filepath.Join(root, "out"),
				Patterns: []string{"./ok"}, Config: "shards.json", MaxHeavy: 4, MaxSlots: 2,
				LightRSSMiB: 700, Timeout: time.Minute, Executor: recorder, Stream: io.Discard,
				memoryState: fixtureMemory})
			if err != nil {
				t.Fatal(err)
			}
			var result runResults
			if err := readJSON(filepath.Join(root, "out", "results.json"), &result); err != nil {
				t.Fatal(err)
			}
			if len(result.Shards) != 1 || result.Shards[0].Light != tc.light {
				t.Fatalf("shards = %+v", result.Shards)
			}
			want := map[string]int{"go": 1, "vet": 2, "build": tc.build, "list": tc.list,
				"shard": tc.shard}
			for name, weight := range want {
				if got, ok := recorder.weights[name]; !ok || got != weight {
					t.Errorf("%s job weight = %d (seen %t); want %d", name, got, ok, weight)
				}
			}
		})
	}
}

func TestBuildsHoldASlotWithoutASharedVet(t *testing.T) {
	t.Setenv("GOWORK", "off")
	root := fixtureModule(t)
	recorder := &weightRecorder{weights: map[string]int{}}
	// A single package without a slot limit vets itself during preparation.
	err := Run(Options{Root: root, Out: filepath.Join(root, "out"), Patterns: []string{"./ok"},
		MaxHeavy: 2, Timeout: time.Minute, Executor: recorder, Stream: io.Discard,
		memoryState: fixtureMemory})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"build", "vet", "list", "shard"} {
		if got, ok := recorder.weights[name]; !ok || got != 1 {
			t.Errorf("%s job weight = %d (seen %t); want 1", name, got, ok)
		}
	}
}

func TestSharedVetCoversAllPackagesOnce(t *testing.T) {
	t.Setenv("GOWORK", "off")
	for _, failed := range []bool{false, true} {
		t.Run(fmt.Sprint(failed), func(t *testing.T) {
			root := fixtureModule(t)
			patterns := []string{"./ok", "./empty"}
			if failed {
				patterns[1] = "./badvet"
			}
			recorder := &weightRecorder{weights: map[string]int{}}
			err := Run(Options{Root: root, Out: filepath.Join(root, "out"), Patterns: patterns,
				MaxHeavy: 2, Timeout: time.Minute, Executor: recorder, Stream: io.Discard,
				memoryState: fixtureMemory})
			if (err != nil) != failed {
				t.Fatalf("failed=%t, runner error=%v", failed, err)
			}
			shared, separate := 0, 0
			for _, name := range recorder.calls {
				if name == "vet all" {
					shared++
				} else if strings.HasPrefix(name, "vet ") {
					separate++
				}
			}
			wantSeparate := 0
			if failed {
				wantSeparate = 2
			}
			if shared != 1 || separate != wantSeparate {
				t.Fatalf("vet jobs: shared=%d separate=%d, want 1 and %d: %v",
					shared, separate, wantSeparate, recorder.calls)
			}
			var result runResults
			if err := readJSON(filepath.Join(root, "out", "results.json"), &result); err != nil {
				t.Fatal(err)
			}
			for _, pkg := range result.Packages {
				if strings.HasSuffix(pkg.ImportPath, "/ok") &&
					(pkg.Outcome != "pass" || len(pkg.Tests) == 0) {
					t.Fatalf("passing package did not run: %+v", pkg)
				}
			}
		})
	}
}
