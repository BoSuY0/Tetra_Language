//go:build linux && amd64

package memrt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const memoryFunctionalObservationMarker = "TETRA_MEMORY_FUNCTIONAL_OBSERVATION "

func TestLinuxX64TelemetrySnapshotUsesCurrentV4Wire(t *testing.T) {
	candidate, err := buildLinuxX64TelemetryCandidateObject()
	if err != nil {
		t.Fatalf("buildLinuxX64TelemetryCandidateObject: %v", err)
	}
	path := linkLifecycleConcurrentBinaryForTest(
		t,
		addLifecycleRootProbeForTest(candidate),
		telemetrySnapshotMainObjectForTest(),
		"telemetry-v4-wire",
	)
	output, err := exec.Command(path).Output()
	if err != nil {
		t.Fatalf("telemetry v4 child: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4Snapshot: %v", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4FunctionalInvariants(output); err != nil {
		t.Fatalf("ValidateMemoryTelemetryV4FunctionalInvariants: %v", err)
	}
	header, err := runtimeabi.DecodeMemoryTelemetryV4Header(output)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV4Header: %v", err)
	}
	if header.DirectoryCount != 47 ||
		header.CounterRecordCount != 47*30+6 ||
		header.TotalBytes != uint64(len(output)) {
		t.Fatalf("telemetry v4 header = %+v, bytes=%d", header, len(output))
	}
	// The stale v3 wire no longer has a decoder in this tree, so the rejection
	// is proved the way runtimeabi proves it: the current snapshot carrying the
	// retired magic must not validate.
	stale := append([]byte(nil), output...)
	copy(stale[runtimeabi.MemoryTelemetryV4HeaderMagicOffset:], "TETMEM3\x00")
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(stale); err == nil {
		t.Fatal("telemetry output carrying the stale v3 magic was accepted")
	}
	entry, err := runtimeabi.DecodeMemoryTelemetryV4DirectoryEntry(
		output[runtimeabi.MemoryRuntimeTelemetryHeaderBytesV4:],
	)
	if err != nil {
		t.Fatalf("DecodeMemoryTelemetryV4DirectoryEntry: %v", err)
	}
	if entry.ScopeKind != runtimeabi.MemoryTelemetryV4ScopeProcess ||
		entry.BudgetMode != runtimeabi.MemoryTelemetryV4BudgetUnlimited ||
		entry.BudgetBytes != 0 || entry.RecordCount != 36 {
		t.Fatalf("telemetry v4 process directory = %+v", entry)
	}
}

func TestLinuxX64TelemetryFunctionalClosureObservation(t *testing.T) {
	type counters struct {
		RequestedBytes   uint64 `json:"requested_bytes"`
		LiveAllocations  uint64 `json:"live_allocations"`
		AllocSuccess     uint64 `json:"alloc_success"`
		FreeComplete     uint64 `json:"free_complete"`
		RemoteEnqueue    uint64 `json:"remote_enqueue"`
		RemoteDrain      uint64 `json:"remote_drain"`
		RemotePending    uint64 `json:"remote_pending"`
		ReleasedBytes    uint64 `json:"released_bytes"`
		IslandVirtualCap uint64 `json:"debug_island_virtual_cap"`
		IslandMappingCap uint64 `json:"debug_island_mapping_cap"`
	}
	type scenarioObservation struct {
		Name             string   `json:"name"`
		SnapshotSHA256   string   `json:"snapshot_sha256"`
		SnapshotBytes    int      `json:"snapshot_bytes"`
		SnapshotSequence uint64   `json:"snapshot_sequence"`
		DirectoryCount   uint32   `json:"directory_count"`
		RecordCount      uint64   `json:"record_count"`
		Process          counters `json:"process"`
	}
	type observation struct {
		Schema             string                `json:"schema"`
		TelemetrySchema    string                `json:"telemetry_schema"`
		WireSHA256         string                `json:"wire_sha256"`
		FullProviderSHA256 string                `json:"full_provider_sha256"`
		Scenarios          []scenarioObservation `json:"scenarios"`
	}

	scenarios := []struct {
		name            string
		main            *tobj.Object
		maintenanceMain func(maintenanceRootProbeForTest) *tobj.Object
	}{
		{name: "direct", main: telemetryLifecycleMainObjectForTest(65536)},
		{
			name: "remote",
			maintenanceMain: func(
				rootProbe maintenanceRootProbeForTest,
			) *tobj.Object {
				return telemetryRemoteSpanMainObjectForTest(32, rootProbe)
			},
		},
		{name: "domain", main: telemetryWorkerDomainMainObjectForTest()},
		{name: "trim", main: telemetryTrimMainObjectForTest(32)},
	}
	wireDigest := runtimeabi.MemoryRuntimeTelemetryWireDigestV4()
	providerDigest := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	result := observation{
		Schema:             "tetra.memory.functional-observation.v1",
		TelemetrySchema:    runtimeabi.MemoryRuntimeTelemetrySchemaV4,
		WireSHA256:         hex.EncodeToString(wireDigest[:]),
		FullProviderSHA256: hex.EncodeToString(providerDigest[:]),
		Scenarios:          make([]scenarioObservation, 0, len(scenarios)),
	}
	for _, scenario := range scenarios {
		var path string
		if scenario.maintenanceMain != nil {
			path = linkRemoteMaintenanceRootProbeBinaryForTest(
				t,
				scenario.maintenanceMain,
				"telemetry-functional-"+scenario.name,
			)
		} else {
			candidate, err := buildLinuxX64TelemetryCandidateObject()
			if err != nil {
				t.Fatalf("%s candidate: %v", scenario.name, err)
			}
			path = linkLifecycleConcurrentBinaryForTest(
				t,
				addLifecycleRootProbeForTest(candidate),
				scenario.main,
				"telemetry-functional-"+scenario.name,
			)
		}
		snapshot, err := exec.Command(path).Output()
		if err != nil {
			t.Fatalf("%s child: %v", scenario.name, err)
		}
		if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(snapshot); err != nil {
			t.Fatalf("%s structure: %v", scenario.name, err)
		}
		if err := runtimeabi.ValidateMemoryTelemetryV4FunctionalInvariants(snapshot); err != nil {
			t.Fatalf("%s invariants: %v", scenario.name, err)
		}
		header, err := runtimeabi.DecodeMemoryTelemetryV4Header(snapshot)
		if err != nil {
			t.Fatalf("%s header: %v", scenario.name, err)
		}
		process := telemetryCountersForScopeForTest(
			t,
			snapshot,
			runtimeabi.MemoryTelemetryV4ScopeProcess,
			runtimeabi.MemoryProcessRootDomainHandleV2,
		)
		digest := sha256.Sum256(snapshot)
		result.Scenarios = append(result.Scenarios, scenarioObservation{
			Name:             scenario.name,
			SnapshotSHA256:   hex.EncodeToString(digest[:]),
			SnapshotBytes:    len(snapshot),
			SnapshotSequence: header.SnapshotSequence,
			DirectoryCount:   header.DirectoryCount,
			RecordCount:      header.CounterRecordCount,
			Process: counters{
				RequestedBytes:   process[runtimeabi.MemoryTelemetryV4CounterRequestedBytes],
				LiveAllocations:  process[runtimeabi.MemoryTelemetryV4CounterLiveAllocations],
				AllocSuccess:     process[runtimeabi.MemoryTelemetryV4CounterAllocSuccess],
				FreeComplete:     process[runtimeabi.MemoryTelemetryV4CounterFreeComplete],
				RemoteEnqueue:    process[runtimeabi.MemoryTelemetryV4CounterRemoteEnqueue],
				RemoteDrain:      process[runtimeabi.MemoryTelemetryV4CounterRemoteDrain],
				RemotePending:    process[runtimeabi.MemoryTelemetryV4CounterRemotePending],
				ReleasedBytes:    process[runtimeabi.MemoryTelemetryV4CounterReleasedBytes],
				IslandVirtualCap: process[runtimeabi.MemoryTelemetryV4CounterDebugIslandVirtualCap],
				IslandMappingCap: process[runtimeabi.MemoryTelemetryV4CounterDebugIslandMappingCap],
			},
		})
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(memoryFunctionalObservationMarker + string(raw))
}
