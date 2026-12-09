package driver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"tetra_language/compiler/tests/testkit"
)

func TestLinuxX64RuntimeHeapTelemetrySidecarFromCompiledBinary(t *testing.T) {
	t.Parallel()
	sidecar := buildRunReadHeapTelemetrySidecar(t, `func main() -> Int
uses alloc, mem:
    var xs: []i32 = make_i32(2)
    xs[0] = 1
    xs[1] = 2
    return 0
`, "heap-smoke")
	requireHeapTelemetrySidecarIdentity(t, sidecar, "heap-smoke")
	if _, ok := sidecar["heap_allocation_count"].(float64); !ok {
		t.Fatalf(
			"sidecar heap_allocation_count = %#v, want numeric",
			sidecar["heap_allocation_count"],
		)
	}
	if _, ok := sidecar["heap_peak_bytes"].(float64); !ok {
		t.Fatalf("sidecar heap_peak_bytes = %#v, want numeric", sidecar["heap_peak_bytes"])
	}
	requireNoActorHeapTelemetryDomains(t, sidecar)
}

func TestLinuxX64RuntimeHeapTelemetryReportsZeroForStackMakeSlice(t *testing.T) {
	t.Parallel()
	sidecar := buildRunReadHeapTelemetrySidecar(t, `func main() -> Int
uses alloc, mem:
    let n: Int = 4
    var xs: []i32 = core.make_i32(n)
    var i: Int = 0
    while i < n:
        xs[i] = i + 1
        i = i + 1
    if xs[0] == 1:
        return 0
    return 1
`, "heap-stack-smoke")
	requireHeapTelemetrySidecarIdentity(t, sidecar, "heap-stack-smoke")
	if got, ok := sidecar["heap_allocation_count"].(float64); !ok || got != 0 {
		t.Fatalf(
			"sidecar heap_allocation_count = %#v, want 0 for stack-backed allocation",
			sidecar["heap_allocation_count"],
		)
	}
	if got, ok := sidecar["heap_peak_bytes"].(float64); !ok || got != 0 {
		t.Fatalf(
			"sidecar heap_peak_bytes = %#v, want 0 for stack-backed allocation",
			sidecar["heap_peak_bytes"],
		)
	}
	requireNoActorHeapTelemetryDomains(t, sidecar)
}

func TestLinuxX64RuntimeHeapTelemetryActorDomainsFromBuiltinRuntime(t *testing.T) {
	t.Parallel()
	sidecar := buildRunReadHeapTelemetrySidecarWithOptions(t, `func pong() -> i32
uses actors:
    var v: i32 = core.recv()
    if v == 41:
        var _sent: i32 = core.send(core.sender(), 42)
        return 0
    return 1

func main() -> i32
uses actors:
    var p: actor = core.spawn("pong")
    var _sent: i32 = core.send(p, 41)
    var r: i32 = core.recv()
    if r == 42:
        return 0
    return 1
`, "heap-actor-smoke", BuildOptions{Runtime: RuntimeBuiltin})
	requireHeapTelemetrySidecarIdentity(t, sidecar, "heap-actor-smoke")
	requireActorHeapTelemetryDomainWithBytes(t, sidecar)
}

func TestLinuxX64RuntimeHeapTelemetryActorStackTrimReleasesExcessDoneStacks(t *testing.T) {
	t.Parallel()
	src := strings.Join([]string{
		"func done() -> i32:",
		"    return 0",
		"",
		"func main() -> i32",
		"uses actors:",
		"    let _a00: actor = core.spawn(\"done\")",
		"    let _a01: actor = core.spawn(\"done\")",
		"    let _a02: actor = core.spawn(\"done\")",
		"    let _a03: actor = core.spawn(\"done\")",
		"    let _a04: actor = core.spawn(\"done\")",
		"    let _a05: actor = core.spawn(\"done\")",
		"    let _a06: actor = core.spawn(\"done\")",
		"    let _a07: actor = core.spawn(\"done\")",
		"    let _a08: actor = core.spawn(\"done\")",
		"    let _a09: actor = core.spawn(\"done\")",
		"    let _a10: actor = core.spawn(\"done\")",
		"    let _a11: actor = core.spawn(\"done\")",
		"    let _a12: actor = core.spawn(\"done\")",
		"    let _a13: actor = core.spawn(\"done\")",
		"    let _a14: actor = core.spawn(\"done\")",
		"    let _a15: actor = core.spawn(\"done\")",
		"    let _w00: actor.wait_result = core.actor_wait(_a00)",
		"    let _w01: actor.wait_result = core.actor_wait(_a01)",
		"    let _w02: actor.wait_result = core.actor_wait(_a02)",
		"    let _w03: actor.wait_result = core.actor_wait(_a03)",
		"    let _w04: actor.wait_result = core.actor_wait(_a04)",
		"    let _w05: actor.wait_result = core.actor_wait(_a05)",
		"    let _w06: actor.wait_result = core.actor_wait(_a06)",
		"    let _w07: actor.wait_result = core.actor_wait(_a07)",
		"    let _w08: actor.wait_result = core.actor_wait(_a08)",
		"    let _w09: actor.wait_result = core.actor_wait(_a09)",
		"    let _w10: actor.wait_result = core.actor_wait(_a10)",
		"    let _w11: actor.wait_result = core.actor_wait(_a11)",
		"    let _w12: actor.wait_result = core.actor_wait(_a12)",
		"    let _w13: actor.wait_result = core.actor_wait(_a13)",
		"    let _w14: actor.wait_result = core.actor_wait(_a14)",
		"    let _w15: actor.wait_result = core.actor_wait(_a15)",
		"    let _b00: actor = core.spawn(\"done\")",
		"    let _b01: actor = core.spawn(\"done\")",
		"    let _b02: actor = core.spawn(\"done\")",
		"    let _b03: actor = core.spawn(\"done\")",
		"    let _b04: actor = core.spawn(\"done\")",
		"    let _b05: actor = core.spawn(\"done\")",
		"    let _b06: actor = core.spawn(\"done\")",
		"    let _b07: actor = core.spawn(\"done\")",
		"    let _b08: actor = core.spawn(\"done\")",
		"    let _b09: actor = core.spawn(\"done\")",
		"    let _b10: actor = core.spawn(\"done\")",
		"    let _b11: actor = core.spawn(\"done\")",
		"    let _b12: actor = core.spawn(\"done\")",
		"    let _b13: actor = core.spawn(\"done\")",
		"    let _b14: actor = core.spawn(\"done\")",
		"    let _b15: actor = core.spawn(\"done\")",
		"    let _bw00: actor.wait_result = core.actor_wait(_b00)",
		"    let _bw01: actor.wait_result = core.actor_wait(_b01)",
		"    let _bw02: actor.wait_result = core.actor_wait(_b02)",
		"    let _bw03: actor.wait_result = core.actor_wait(_b03)",
		"    let _bw04: actor.wait_result = core.actor_wait(_b04)",
		"    let _bw05: actor.wait_result = core.actor_wait(_b05)",
		"    let _bw06: actor.wait_result = core.actor_wait(_b06)",
		"    let _bw07: actor.wait_result = core.actor_wait(_b07)",
		"    let _bw08: actor.wait_result = core.actor_wait(_b08)",
		"    let _bw09: actor.wait_result = core.actor_wait(_b09)",
		"    let _bw10: actor.wait_result = core.actor_wait(_b10)",
		"    let _bw11: actor.wait_result = core.actor_wait(_b11)",
		"    let _bw12: actor.wait_result = core.actor_wait(_b12)",
		"    let _bw13: actor.wait_result = core.actor_wait(_b13)",
		"    let _bw14: actor.wait_result = core.actor_wait(_b14)",
		"    let _bw15: actor.wait_result = core.actor_wait(_b15)",
		"    return 0",
		"",
	}, "\n")
	sidecar := buildRunReadHeapTelemetrySidecarWithOptions(t, src, "heap-actor-stack-trim-smoke", BuildOptions{Runtime: RuntimeBuiltin})
	requireHeapTelemetrySidecarIdentity(t, sidecar, "heap-actor-stack-trim-smoke")
	requireActorHeapTelemetryStackTrimmed(t, sidecar)
	requireActorHeapTelemetryLiveCountSeparatesDoneSlots(t, sidecar)
}

func buildRunReadHeapTelemetrySidecar(t *testing.T, src string, outputName string) map[string]any {
	t.Helper()
	return buildRunReadHeapTelemetrySidecarWithOptions(t, src, outputName, BuildOptions{})
}

func buildRunReadHeapTelemetrySidecarWithOptions(
	t *testing.T,
	src string,
	outputName string,
	opt BuildOptions,
) map[string]any {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux-x64 runtime heap telemetry smoke requires linux/amd64 host")
	}
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "main.tetra")
	outPath := filepath.Join(dir, outputName)
	telemetryDir := filepath.Join(dir, "heap-telemetry")
	if err := os.MkdirAll(telemetryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	opt.Jobs = 1
	opt.EmitRuntimeHeapTelemetry = true
	opt.RuntimeHeapTelemetryDir = telemetryDir
	if _, err := BuildFileWithStatsOpt(srcPath, outPath, "linux-x64", opt); err != nil {
		t.Fatalf("BuildFileWithStatsOpt telemetry: %v", err)
	}
	if out, exitCode := testkit.RunBinaryCombined(t, outPath); exitCode != 0 {
		t.Fatalf("run telemetry binary: exit %d\n%s", exitCode, out)
	}
	matches, err := filepath.Glob(filepath.Join(telemetryDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("heap telemetry sidecars = %d (%v), want 1", len(matches), matches)
	}
	raw, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("read sidecar: %v", err)
	}
	var sidecar map[string]any
	if err := json.Unmarshal(raw, &sidecar); err != nil {
		t.Fatalf("sidecar JSON: %v\n%s", err, string(raw))
	}
	return sidecar
}

func requireHeapTelemetrySidecarIdentity(t *testing.T, sidecar map[string]any, program string) {
	t.Helper()
	if sidecar["schema"] != "tetra.runtime.heap_telemetry.v1" {
		t.Fatalf("sidecar schema = %#v", sidecar["schema"])
	}
	if sidecar["method"] != "tetra_linux_x64_heap_telemetry_v1" {
		t.Fatalf("sidecar method = %#v", sidecar["method"])
	}
	if sidecar["program"] != program {
		t.Fatalf("sidecar program = %#v, want %q", sidecar["program"], program)
	}
}

func requireNoActorHeapTelemetryDomains(t *testing.T, sidecar map[string]any) {
	t.Helper()
	for _, domain := range heapTelemetryDomains(t, sidecar) {
		if domain["kind"] == "actor" ||
			strings.HasPrefix(stringValue(domain["domain_id"]), "domain:actor:") {
			t.Fatalf(
				"non-actor heap telemetry sidecar unexpectedly contains actor domain: %#v",
				domain,
			)
		}
	}
}

func requireActorHeapTelemetryDomainWithBytes(t *testing.T, sidecar map[string]any) {
	t.Helper()
	for _, domain := range heapTelemetryDomains(t, sidecar) {
		if domain["kind"] != "actor" ||
			!strings.HasPrefix(stringValue(domain["domain_id"]), "domain:actor:") {
			continue
		}
		peak := numberValue(domain["peak_bytes"])
		copied := numberValue(domain["bytes_copied"])
		stackLive, hasStackLive := domain["stack_live_bytes"]
		stackReserved, hasStackReserved := domain["stack_reserved_bytes"]
		stackRetained, hasStackRetained := domain["stack_retained_bytes"]
		stackReleased, hasStackReleased := domain["stack_released_bytes"]
		if !hasStackLive || !hasStackReserved || !hasStackRetained || !hasStackReleased {
			t.Fatalf("actor heap telemetry domain missing stack byte fields: %#v", domain)
		}
		current := numberValue(domain["current_bytes"])
		mailboxCurrent := numberValue(domain["mailbox_current_bytes"])
		stackLiveBytes := numberValue(stackLive)
		if current < mailboxCurrent+stackLiveBytes {
			t.Fatalf(
				"actor heap telemetry current_bytes = %v below mailbox_current_bytes + stack_live_bytes in %#v",
				current,
				domain,
			)
		}
		if numberValue(stackReserved)+numberValue(stackRetained)+numberValue(stackReleased) > 0 &&
			peak > 0 && copied > 0 {
			return
		}
	}
	t.Fatalf(
		"heap telemetry sidecar missing actor domain with nonzero peak_bytes and bytes_copied: %#v",
		sidecar["domain_bytes"],
	)
}

func requireActorHeapTelemetryStackTrimmed(t *testing.T, sidecar map[string]any) {
	t.Helper()
	const stackSizeBytes = 128 * 1024
	const warmDoneStacks = 8
	var retained float64
	var released float64
	var actorDomains int
	for _, domain := range heapTelemetryDomains(t, sidecar) {
		if domain["kind"] != "actor" ||
			!strings.HasPrefix(stringValue(domain["domain_id"]), "domain:actor:") {
			continue
		}
		actorDomains++
		retained += numberValue(domain["stack_retained_bytes"])
		released += numberValue(domain["stack_released_bytes"])
	}
	if actorDomains < warmDoneStacks+2 {
		t.Fatalf("actor domains = %d, want a completed actor wave in %#v", actorDomains, sidecar)
	}
	if released < stackSizeBytes {
		t.Fatalf("stack_released_bytes total = %v, want at least one released actor stack", released)
	}
	if retained > warmDoneStacks*stackSizeBytes {
		t.Fatalf(
			"stack_retained_bytes total = %v, want bounded warm pool <= %d",
			retained,
			warmDoneStacks*stackSizeBytes,
		)
	}
}

func requireActorHeapTelemetryLiveCountSeparatesDoneSlots(t *testing.T, sidecar map[string]any) {
	t.Helper()
	recordCount, hasRecordCount := sidecar["actor_snapshot_record_count"].(float64)
	liveCount, hasLiveCount := sidecar["actor_live_count"].(float64)
	if !hasRecordCount || !hasLiveCount {
		t.Fatalf(
			"actor heap telemetry missing actor_snapshot_record_count/actor_live_count: %#v",
			sidecar,
		)
	}
	if recordCount <= liveCount {
		t.Fatalf(
			"actor_snapshot_record_count = %v, actor_live_count = %v; want reusable/done slots excluded from live count",
			recordCount,
			liveCount,
		)
	}
}

func heapTelemetryDomains(t *testing.T, sidecar map[string]any) []map[string]any {
	t.Helper()
	rawDomains, ok := sidecar["domain_bytes"].([]any)
	if !ok {
		t.Fatalf("sidecar domain_bytes = %#v, want array", sidecar["domain_bytes"])
	}
	domains := make([]map[string]any, 0, len(rawDomains))
	for _, raw := range rawDomains {
		domain, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("sidecar domain entry = %#v, want object", raw)
		}
		domains = append(domains, domain)
	}
	return domains
}

func stringValue(v any) string {
	s, _ := v.(string)
	return s
}

func numberValue(v any) float64 {
	n, _ := v.(float64)
	return n
}
