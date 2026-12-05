package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestQuickNamedObservationRetainsExactLocalEvents(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte("go 1.26.5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const output = "{\"Time\":\"2026-11-22T09:00:00Z\",\"Action\":\"start\",\"Package\":" +
		"\"tetra_language/p\"}\n{\"Time\":\"2026-11-22T09:00:01Z\",\"Action\"" +
		":\"run\",\"Package\":\"tetra_language/p\",\"Test\":\"TestOne\"}\n" +
		"{\"Time\":\"2026-11-22T09:00:02Z\",\"Action\":\"pass\",\"Package\":" +
		"\"tetra_language/p\",\"Test\":\"TestOne\",\"Elapsed\":1}\n" +
		"{\"Time\":\"2026-11-22T09:00:03Z\",\"Action\":\"pass\",\"Package\":" +
		"\"tetra_language/p\",\"Elapsed\":3}\n"
	old := services
	services = verify.Services{Executor: fakeExecutor{output: output}}
	t.Cleanup(func() { services = old })
	one := selector.Test{Package: "./p", File: "p/p_test.go", Name: "TestOne"}
	jobs, err := makeJobs([]selector.Test{one}, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	binding := &quickRunBinding{Head: strings.Repeat("1", 40), Tree: strings.Repeat("2", 40),
		Tests: []selector.Test{one}, ObserveNamed: true}
	req := spec{Root: root, ID: "quick-attempt", Options: options{
		NoWait: true, Fresh: true, QuickRun: binding, Selectors: []string{one.ID()},
	}}
	status, results, err := execute(context.Background(), req, root,
		&reservedSlot{path: root, number: 1}, jobs, log)
	if err != nil || status != "passed" || len(results) != 1 || results[0].ID != one.ID() {
		t.Fatalf("ordinary named execution changed: %s %+v %v", status, results, err)
	}
	raw, err := os.ReadFile(filepath.Join(root, quickNamedObservationFile))
	if err != nil {
		t.Fatal(err)
	}
	var observed quickNamedObservation
	if err = json.Unmarshal(raw, &observed); err != nil {
		t.Fatal(err)
	}
	if observed.Schema != "tetra.verify.quick-named-observation.v1" || observed.Run != req.ID ||
		observed.Head != binding.Head || observed.Tree != binding.Tree || observed.PlannedID !=
		one.ID() ||
		observed.Directory != root || observed.LaunchSource != "local-executor-job" ||
		observed.ExitCode != 0 ||
		!slices.Equal(observed.Argv, []string{"go", "test", "-json", "-count=1", "-p=1", "-run",
			"^(TestOne)$", "./p"}) ||
		len(observed.Environment) != 10 || observed.Environment["GOFLAGS"] != "-mod=readonly" ||
		observed.Environment["GOWORK"] != filepath.Join(root, "go.work") ||
		observed.Environment["GOTOOLCHAIN"] != "go1.26.5" ||
		observed.Executable != "unavailable" || observed.ModuleClosure != "unavailable" ||
		observed.IndependentOrigin != "unavailable" || observed.ComparableTime != "unavailable" {
		t.Fatalf("unbound or overstated observation: %s", raw)
	}
	retained, err := os.ReadFile(filepath.Join(root, "results.jsonl"))
	if err != nil || string(retained) != output || observed.StreamBytes != int64(len(retained)) ||
		observed.StreamSHA256 != fmt.Sprintf("%x", sha256.Sum256(retained)) {
		t.Fatalf("result stream changed or is not referenced: %v", err)
	}
	for i, event := range []quickNamedEvent{observed.Start, observed.Terminal} {
		want := strings.SplitAfter(output, "\n")[i+1]
		start := int64(len(strings.Join(strings.SplitAfter(output, "\n")[:i+1], "")))
		if event.Offset != start || event.Size != len(want) ||
			event.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(want))) {
			t.Fatalf("named event does not point to exact original line: %+v", event)
		}
	}
	if observed.TimeBasis != "go-test-json-named-run-to-terminal" ||
		observed.Start.Action != "run" || observed.Terminal.Action != "pass" ||
		observed.Start.Time == nil || observed.Terminal.Time == nil ||
		observed.Start.Time.Format("15:04:05") != "09:00:01" ||
		observed.Terminal.Time.Format("15:04:05") != "09:00:02" {
		t.Fatalf("wrong Go event timestamps: %s", raw)
	}
	t.Logf("observed receipt: %s", strings.TrimSuffix(string(raw), "\n"))
}
