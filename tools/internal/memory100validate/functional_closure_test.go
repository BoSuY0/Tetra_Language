package memory100validate

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type functionalFakeRunner struct {
	overrides map[string]func(functionalCommandSpec) functionalCommandExecution
}

func (runner functionalFakeRunner) Run(
	_ string,
	argv []string,
) functionalCommandExecution {
	for _, spec := range functionalCommandSpecs() {
		if !equalFunctionalStrings(argv, spec.Argv) {
			continue
		}
		if override := runner.overrides[spec.ID]; override != nil {
			return override(spec)
		}
		return functionalCommandExecution{
			Output:   functionalGoTestOutputForTest(spec, validFunctionalObservationForTest()),
			ExitCode: 0,
		}
	}
	return functionalCommandExecution{ExitCode: 127, Err: fmt.Errorf("unknown command")}
}

func TestFunctionalMemoryClosureAcceptsRealTestEventsAndKeepsLaterRowsPending(
	t *testing.T,
) {
	report, err := validateFunctionalMemoryClosure(
		repositoryRootForFunctionalTest(t),
		functionalFakeRunner{},
	)
	if err != nil {
		t.Fatalf("validateFunctionalMemoryClosure: %v", err)
	}
	if len(report.Rows) != 27 || len(report.PendingRows) != 11 {
		t.Fatalf("functional/pending rows = %d/%d", len(report.Rows), len(report.PendingRows))
	}
	for _, row := range report.PendingRows {
		if row.State != "PENDING" || row.Class == "FUNCTIONAL" {
			t.Fatalf("later row was promoted: %+v", row)
		}
	}
	first, err := MarshalFunctionalClosureReport(report)
	if err != nil {
		t.Fatal(err)
	}
	second, err := MarshalFunctionalClosureReport(report)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) || !strings.HasSuffix(string(first), "\n") {
		t.Fatal("functional closure JSON is not deterministic LF-terminated output")
	}
}

func TestFunctionalMemoryClosureRejectsZeroTestSelector(t *testing.T) {
	runner := functionalFakeRunner{
		overrides: map[string]func(functionalCommandSpec) functionalCommandExecution{
			"functional-mc03-fixed-point": func(functionalCommandSpec) functionalCommandExecution {
				return functionalCommandExecution{
					Output: []byte(
						"{\"Action\":\"output\",\"Output\":\"testing: warning: no tests to run\\n\"}\n" +
							"{\"Action\":\"pass\",\"Package\":\"fixture\"}\n",
					),
				}
			},
		},
	}
	_, err := validateFunctionalMemoryClosure(repositoryRootForFunctionalTest(t), runner)
	if err == nil || !strings.Contains(err.Error(), "zero-test") {
		t.Fatalf("zero-test selector error = %v", err)
	}
}

func TestFunctionalMemoryClosureRejectsMissingTelemetryObservation(t *testing.T) {
	runner := functionalFakeRunner{
		overrides: map[string]func(functionalCommandSpec) functionalCommandExecution{
			"functional-mc41-runtime-observation": func(spec functionalCommandSpec) functionalCommandExecution {
				spec.Observation = false
				return functionalCommandExecution{
					Output: functionalGoTestOutputForTest(spec, functionalTelemetryObservation{}),
				}
			},
		},
	}
	_, err := validateFunctionalMemoryClosure(repositoryRootForFunctionalTest(t), runner)
	if err == nil || !strings.Contains(err.Error(), "observation count") {
		t.Fatalf("missing observation error = %v", err)
	}
}

func TestFunctionalMemoryClosureRejectsStaleTelemetryObservation(t *testing.T) {
	runner := functionalFakeRunner{
		overrides: map[string]func(functionalCommandSpec) functionalCommandExecution{
			"functional-mc41-runtime-observation": func(spec functionalCommandSpec) functionalCommandExecution {
				observation := validFunctionalObservationForTest()
				observation.TelemetrySchema = "tetra.runtime.memory.v3"
				return functionalCommandExecution{
					Output: functionalGoTestOutputForTest(spec, observation),
				}
			},
		},
	}
	_, err := validateFunctionalMemoryClosure(repositoryRootForFunctionalTest(t), runner)
	if err == nil || !strings.Contains(err.Error(), "authority mismatch") {
		t.Fatalf("stale telemetry error = %v", err)
	}
}

func TestFunctionalClosureReportRejectsNumericalPromotion(t *testing.T) {
	report, err := validateFunctionalMemoryClosure(
		repositoryRootForFunctionalTest(t),
		functionalFakeRunner{},
	)
	if err != nil {
		t.Fatal(err)
	}
	report.PendingRows[0].State = "PASS"
	if err := ValidateFunctionalClosureReport(report); err == nil {
		t.Fatal("functional closure accepted numerical promotion")
	}
}

func functionalGoTestOutputForTest(
	spec functionalCommandSpec,
	observation functionalTelemetryObservation,
) []byte {
	var out []byte
	appendEvent := func(event any) {
		raw, err := json.Marshal(event)
		if err != nil {
			panic(err)
		}
		out = append(out, raw...)
		out = append(out, '\n')
	}
	for _, test := range spec.RequiredTests {
		appendEvent(map[string]any{"Action": "pass", "Test": test})
	}
	if spec.Observation {
		raw, err := json.Marshal(observation)
		if err != nil {
			panic(err)
		}
		appendEvent(map[string]any{
			"Action": "output",
			"Test":   spec.RequiredTests[0],
			"Output": functionalObservationMarker + string(raw) + "\n",
		})
	}
	appendEvent(map[string]any{"Action": "pass", "Package": "fixture"})
	return out
}

func validFunctionalObservationForTest() functionalTelemetryObservation {
	base := functionalTelemetryCounters{
		IslandVirtualCap: 4 * 1024 * 1024 * 1024,
		IslandMappingCap: 4096,
	}
	direct := base
	direct.AllocSuccess = 1
	direct.FreeComplete = 1
	remote := base
	remote.RequestedBytes = 32
	remote.LiveAllocations = 1
	remote.AllocSuccess = 2
	remote.FreeComplete = 1
	remote.RemoteEnqueue = 1
	remote.RemoteDrain = 1
	trim := direct
	trim.ReleasedBytes = 65536
	return functionalTelemetryObservation{
		Schema:             "tetra.memory.functional-observation.v1",
		TelemetrySchema:    functionalTelemetrySchema,
		WireSHA256:         functionalTelemetryWireSHA,
		FullProviderSHA256: functionalProviderSHA,
		Scenarios: []functionalTelemetryScenario{
			functionalScenarioForTest("direct", 48, direct, "1"),
			functionalScenarioForTest("remote", 49, remote, "2"),
			functionalScenarioForTest("domain", 50, base, "3"),
			functionalScenarioForTest("trim", 48, trim, "4"),
		},
	}
}

func functionalScenarioForTest(
	name string,
	directoryCount uint32,
	counters functionalTelemetryCounters,
	digestDigit string,
) functionalTelemetryScenario {
	return functionalTelemetryScenario{
		Name:             name,
		SnapshotSHA256:   strings.Repeat(digestDigit, 64),
		SnapshotBytes:    1024,
		SnapshotSequence: 1,
		DirectoryCount:   directoryCount,
		RecordCount:      uint64(directoryCount)*30 + 6,
		Process:          counters,
	}
}

func repositoryRootForFunctionalTest(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}
