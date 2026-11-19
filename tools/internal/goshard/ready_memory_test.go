package goshard

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestExactReadyMemoryRequiresTheCompleteArchive(t *testing.T) {
	var groups map[string]map[string][2]uint64
	if err := json.Unmarshal(archivedReadyMemory, &groups); err != nil {
		t.Fatal(err)
	}
	job := shard{}
	for parent, leaves := range groups {
		if parent != "" {
			job.Names = append(job.Names, parent)
		}
		for leaf, evidence := range leaves {
			if parent == "" {
				job.Names = append(job.Names, leaf)
			} else {
				leaf = parent + "/" + leaf
			}
			if evidence[1] > 0 {
				job.ExactMemory = append(job.ExactMemory, leaf)
			}
		}
	}
	leaves, err := readyMemoryLeaves(job)
	if err != nil || len(leaves) != 93 {
		t.Fatalf("archived memberships = %d; %v", len(leaves), err)
	}
	var total int
	for _, evidence := range leaves {
		total += evidence.millis
	}
	const transfer = "TestAggregateRuntimeRegressionShapesV1/AggregateTransferModelReleasesNativelyV1"
	if leaves[transfer] != (readyLeafEvidence{369710, 12000038}) || total != 6661930 {
		t.Fatalf("helper estimates lost their archive binding: %v, total %d", leaves, total)
	}
	bad := job
	bad.ExactMemory = bad.ExactMemory[1:]
	if _, err := readyMemoryLeaves(bad); err == nil {
		t.Fatal("accepted an incomplete historical leaf inventory")
	}
	bad = job
	bad.Names = append([]string{"TestOther"}, bad.Names...)
	if _, err := readyMemoryLeaves(bad); err == nil {
		t.Fatal("accepted an unaudited top-level test in the widened Go envelope")
	}
	if err := checkReadyMemorySources(t.TempDir(), readyMemoryFixtureSHA); err == nil {
		t.Fatal("accepted unaudited fixture sources")
	}
}

func TestExactReadyMemoryRejectsSourceOverlays(t *testing.T) {
	err := configureExactMemory(t.TempDir(), Options{ExactReadyFirst: true}, &configFile{})
	if err == nil || !strings.Contains(err.Error(), "--pipeline-exact") {
		t.Fatalf("unscoped ready gate was not rejected: %v", err)
	}
	_, err = bindReadyMemory(shard{}, []string{"GOENV=off", "GOFLAGS=-p=2 -overlay=other.json"})
	if err == nil || !strings.Contains(err.Error(), "-overlay") {
		t.Fatalf("source overlay was not rejected: %v", err)
	}
	if _, err := bindReadyMemory(shard{}, nil); err == nil || !strings.Contains(err.Error(), "GOENV") {
		t.Fatalf("external Go config was not rejected: %v", err)
	}
}

type readyReceiptExecutor struct {
	caseName string
	marker   bool
	samples  int
}

func (e readyReceiptExecutor) Run(_ context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	raw, _ := lookupEnv(job.Env, readyMemoryEnv)
	if !slices.Contains(job.Argv, "-test.parallel=4") || raw != `{"TestExact":120}` {
		return verifyexec.Outcome{}, fmt.Errorf("unexpected ready envelope or weights: %s", raw)
	}
	emit := func(action, name, line string) error {
		return json.NewEncoder(job.Stdout).Encode(testEvent{Action: action, Test: name, Output: line})
	}
	if e.marker {
		if err := emit("output", e.caseName, "fixture_test.go:4"+readyMemoryAdmitted); err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	for _, line := range []string{
		"fixture_test.go:5" + historicalMemoryMarker,
		fmt.Sprintf("fixture_test.go:6: exact native smaps Rss=1 Pss=1 AnonHugePages=0 KiB (%d samples)",
			e.samples),
		"--- PASS: TestExact (0.00s)",
	} {
		if err := emit("output", "TestExact", line); err != nil {
			return verifyexec.Outcome{}, err
		}
	}
	return verifyexec.Outcome{SwapAccounted: true}, emit("pass", "TestExact", "")
}

func TestExactReadyMemoryRequiresAdmissionsAndExactSampleCounts(t *testing.T) {
	for _, c := range []struct {
		name string
		exec readyReceiptExecutor
		fail bool
	}{
		{"complete", readyReceiptExecutor{"TestExact", true, 7}, false},
		{"missing", readyReceiptExecutor{"TestExact", false, 7}, true},
		{"unexpected", readyReceiptExecutor{"TestUnexpected", true, 7}, true},
		{"wrong count", readyReceiptExecutor{"TestExact", true, 6}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := t.TempDir()
			if err := os.Mkdir(filepath.Join(out, "shards"), 0o700); err != nil {
				t.Fatal(err)
			}
			opts := Options{ExactMemorySlots: 1, PipelineExact: true,
				Timeout: time.Second, Executor: c.exec, Stream: io.Discard}
			job := shard{Package: goPackage{ImportPath: tetraMemoryPackage, Dir: out},
				Names: []string{"TestExact"}, ExactMemory: []string{"TestExact"},
				Soak: true, readyLeaves: map[string]readyLeafEvidence{"TestExact": {120, 7}},
			}
			res := runShard(t.Context(), out, opts, job)
			if res.Err != nil || (len(res.Failures) > 0) != c.fail {
				t.Fatalf("ready-first receipt: %+v", res)
			}
		})
	}
}
