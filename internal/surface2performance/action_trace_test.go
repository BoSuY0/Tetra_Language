package surface2performance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const canonicalIdleTrace = `{
  "schema": "tetra.surface2.performance.action-trace.v1",
  "workload_id": "studio-1280x800",
  "steps": [
    {
      "sequence": 1,
      "kind": "launch",
      "target": "studio",
      "value": ""
    },
    {
      "sequence": 2,
      "kind": "wait-ready",
      "target": "studio",
      "value": ""
    },
    {
      "sequence": 3,
      "kind": "wait-idle",
      "target": "studio",
      "value": "3000ms"
    }
  ]
}
`

func TestReadCanonicalActionTraceBindsExactRegularFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "idle-trace.json")
	if err := os.WriteFile(path, []byte(canonicalIdleTrace), 0o600); err != nil {
		t.Fatal(err)
	}
	trace, sha, err := readCanonicalActionTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	if trace.WorkloadID != "studio-1280x800" || len(trace.Steps) != 3 || trace.Steps[2].Kind != "wait-idle" || sha != shaBytes([]byte(canonicalIdleTrace)) {
		t.Fatalf("trace=%#v sha=%q", trace, sha)
	}

	if err := os.WriteFile(path, []byte(strings.Replace(canonicalIdleTrace, "\n", "", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readCanonicalActionTrace(path); err == nil || !strings.Contains(err.Error(), "canonical") {
		t.Fatalf("alternate JSON encoding was accepted: %v", err)
	}
	if err := os.WriteFile(path, []byte(canonicalIdleTrace), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "trace-link.json")
	if err := os.Symlink(filepath.Base(path), link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readCanonicalActionTrace(link); err == nil || !strings.Contains(err.Error(), "regular") {
		t.Fatalf("symlinked trace was accepted: %v", err)
	}
}

func TestCanonicalStudioIdleTraceFixtureMatchesRuntimeContract(t *testing.T) {
	path := filepath.Join("..", "..", "compiler", "testdata", "surface2", "performance", "studio-idle-action-trace.json")
	trace, sha, err := readCanonicalActionTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	if trace.WorkloadID != "studio-1280x800" || len(trace.Steps) != 3 || sha != shaBytes([]byte(canonicalIdleTrace)) {
		t.Fatalf("repo action trace = %#v sha=%q", trace, sha)
	}
}

func TestCanonicalStudioInteractionTraceFixtureMatchesPerActionContract(t *testing.T) {
	path := filepath.Join("..", "..", "compiler", "testdata", "surface2", "performance", "studio-interaction-action-trace.json")
	trace, sha, err := readCanonicalActionTrace(path)
	if err != nil {
		t.Fatal(err)
	}
	if trace.WorkloadID != "studio-1280x800-interaction" || len(trace.Steps) != 5 ||
		trace.Steps[2].Kind != "key" || trace.Steps[2].Value != "ctrl+p" || trace.Steps[4].Kind != "close" ||
		!validRawSHA256(sha) || validateInteractiveActionTraceLifecycle(trace) != nil {
		t.Fatalf("repo interaction action trace = %#v sha=%q", trace, sha)
	}
}

func TestReadTargetActionAcknowledgementRequiresCanonicalReadyIdentity(t *testing.T) {
	trace := testIdleActionTrace()
	sha := strings.Repeat("a", 64)
	path := filepath.Join(t.TempDir(), "target-ready.json")
	raw := "{\n  \"schema\": \"tetra.surface2.performance.target-action-ack.v1\",\n  \"action_trace_sha256\": \"" + sha + "\",\n  \"workload_id\": \"studio-1280x800\",\n  \"completed_steps\": 2,\n  \"driver\": \"electron-main-renderer-v1\"\n}\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	ack, err := readTargetActionAcknowledgement(path, trace, sha)
	if err != nil {
		t.Fatalf("read target acknowledgement: %v", err)
	}
	if ack.CompletedSteps != 2 || ack.Driver != "electron-main-renderer-v1" {
		t.Fatalf("target acknowledgement = %#v", ack)
	}
}

func TestReadTargetActionAcknowledgementRejectsSubstituteEvidence(t *testing.T) {
	trace := testIdleActionTrace()
	sha := strings.Repeat("a", 64)
	cases := map[string]string{
		"wrong trace":   "{\"schema\":\"tetra.surface2.performance.target-action-ack.v1\",\"action_trace_sha256\":\"" + strings.Repeat("b", 64) + "\",\"workload_id\":\"studio-1280x800\",\"completed_steps\":2,\"driver\":\"electron-main-renderer-v1\"}\n",
		"claims idle":   "{\"schema\":\"tetra.surface2.performance.target-action-ack.v1\",\"action_trace_sha256\":\"" + sha + "\",\"workload_id\":\"studio-1280x800\",\"completed_steps\":3,\"driver\":\"electron-main-renderer-v1\"}\n",
		"runner driver": "{\"schema\":\"tetra.surface2.performance.target-action-ack.v1\",\"action_trace_sha256\":\"" + sha + "\",\"workload_id\":\"studio-1280x800\",\"completed_steps\":2,\"driver\":\"runner-process-v1\"}\n",
		"non canonical": "{\"schema\": \"tetra.surface2.performance.target-action-ack.v1\", \"action_trace_sha256\": \"" + sha + "\", \"workload_id\": \"studio-1280x800\", \"completed_steps\": 2, \"driver\": \"electron-main-renderer-v1\"}\n",
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "target-ready.json")
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := readTargetActionAcknowledgement(path, trace, sha); err == nil {
				t.Fatal("substitute target acknowledgement was accepted")
			}
		})
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "target.json")
	if err := os.WriteFile(target, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "ack.json")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readTargetActionAcknowledgement(link, trace, sha); err == nil {
		t.Fatal("symlink target acknowledgement was accepted")
	}
}

func testIdleActionTrace() actionTrace {
	return actionTrace{
		Schema:     actionTraceSchemaV1,
		WorkloadID: "studio-1280x800",
		Steps: []actionTraceStep{
			{Sequence: 1, Kind: "launch", Target: "studio"},
			{Sequence: 2, Kind: "wait-ready", Target: "studio"},
			{Sequence: 3, Kind: "wait-idle", Target: "studio", Value: "3000ms"},
		},
	}
}

func TestRunnerActionTraceExecutionRequiresExactInteractivePerActionReceipts(t *testing.T) {
	trace := testInteractiveActionTrace()
	sha := strings.Repeat("c", 64)
	workload := rawPerformanceWorkload{
		WorkloadID:        trace.WorkloadID,
		Phase:             "interaction",
		ActionTraceSHA256: sha,
	}
	ack := &targetActionAcknowledgement{
		Schema:            targetActionAckSchemaV2,
		ActionTraceSHA256: sha,
		WorkloadID:        trace.WorkloadID,
		CompletedSteps:    len(trace.Steps),
		Driver:            "surface-linux-host-action-channel-v1",
		Receipts: []targetActionReceipt{
			testTargetActionReceipt(trace.Steps[1], "ready", 1, 100),
			testTargetActionReceipt(trace.Steps[2], "presented", 2, 120),
			testTargetActionReceipt(trace.Steps[3], "presented", 3, 140),
			testTargetActionReceipt(trace.Steps[4], "closed", 3, 150),
		},
	}
	evidence, err := runnerActionTraceExecution(trace, workload, 0, false, ack)
	if err != nil {
		t.Fatalf("interactive action trace execution: %v", err)
	}
	if evidence.CompletedSteps != len(trace.Steps) || evidence.TargetCompletedSteps != len(trace.Steps) ||
		evidence.Driver != "runner-action-channel+target-present-v1" || evidence.TargetDriver != ack.Driver ||
		len(evidence.TargetReceipts) != len(ack.Receipts) || evidence.TargetReceipts[2].Generation != 3 {
		t.Fatalf("interactive action trace evidence = %#v", evidence)
	}

	cases := map[string]func(*targetActionAcknowledgement){
		"missing receipt": func(candidate *targetActionAcknowledgement) {
			candidate.Receipts = candidate.Receipts[:len(candidate.Receipts)-1]
		},
		"wrong sequence": func(candidate *targetActionAcknowledgement) {
			candidate.Receipts[1].Sequence = 4
		},
		"wrong kind": func(candidate *targetActionAcknowledgement) {
			candidate.Receipts[1].Kind = "text"
		},
		"unpresented action": func(candidate *targetActionAcknowledgement) {
			candidate.Receipts[1].Completion = "accepted"
		},
		"nonmonotonic generation": func(candidate *targetActionAcknowledgement) {
			candidate.Receipts[2].Generation = 1
		},
		"nonmonotonic clock": func(candidate *targetActionAcknowledgement) {
			candidate.Receipts[2].TargetMonotonicMicros = 110
		},
		"runner driver": func(candidate *targetActionAcknowledgement) {
			candidate.Driver = "runner-action-channel-v1"
		},
		"wrong trace": func(candidate *targetActionAcknowledgement) {
			candidate.ActionTraceSHA256 = strings.Repeat("d", 64)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			candidate := *ack
			candidate.Receipts = append([]targetActionReceipt(nil), ack.Receipts...)
			mutate(&candidate)
			if _, err := runnerActionTraceExecution(trace, workload, 0, false, &candidate); err == nil {
				t.Fatal("invalid interactive per-action acknowledgement was accepted")
			}
		})
	}
}

func testTargetActionReceipt(step actionTraceStep, completion string, generation, monotonicMicros uint64) targetActionReceipt {
	return targetActionReceipt{
		Sequence:              step.Sequence,
		Kind:                  step.Kind,
		Target:                step.Target,
		ValueSHA256:           shaBytes([]byte(step.Value)),
		Completion:            completion,
		Generation:            generation,
		TargetMonotonicMicros: monotonicMicros,
	}
}

func TestRunnerActionTraceExecutionRejectsInteractiveLifecycleWithoutClose(t *testing.T) {
	trace := testInteractiveActionTrace()
	trace.Steps = trace.Steps[:len(trace.Steps)-1]
	workload := rawPerformanceWorkload{WorkloadID: trace.WorkloadID, Phase: "interaction", ActionTraceSHA256: strings.Repeat("c", 64)}
	if _, err := runnerActionTraceExecution(trace, workload, 0, false, nil); err == nil {
		t.Fatal("interactive action trace without close was accepted")
	}
}

func testInteractiveActionTrace() actionTrace {
	return actionTrace{
		Schema:     actionTraceSchemaV1,
		WorkloadID: "studio-1280x800-interaction",
		Steps: []actionTraceStep{
			{Sequence: 1, Kind: "launch", Target: "studio"},
			{Sequence: 2, Kind: "wait-ready", Target: "studio"},
			{Sequence: 3, Kind: "key", Target: "editor", Value: "ctrl+p"},
			{Sequence: 4, Kind: "key", Target: "command-palette", Value: "escape"},
			{Sequence: 5, Kind: "close", Target: "studio"},
		},
	}
}
