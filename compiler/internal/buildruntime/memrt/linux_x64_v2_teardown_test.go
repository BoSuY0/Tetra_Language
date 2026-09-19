package memrt

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

const processRootLeafSchemaForTest = "tetra.memrt.process-root-layout.v2"

func TestLinuxX64TeardownConstantsMatchLeaves(t *testing.T) {
	enum := func(group, name string) int {
		t.Helper()
		value, ok := runtimeabi.MemrtSuccessorEnumV3(processRootLeafSchemaForTest, group, name)
		if !ok {
			t.Fatalf("%s.%s missing from %s", group, name, processRootLeafSchemaForTest)
		}
		return value
	}
	for _, want := range []struct {
		group, name string
		got         int
	}{
		{"root_state", "QUIESCING", int(linuxX64MemoryRootStateQuiescing)},
		{"root_state", "TEARDOWN_RETRY", int(linuxX64MemoryRootStateTeardownRetry)},
		{"teardown_cursor_kind", "NONE", linuxX64MemoryTeardownCursorKindNone},
		{"teardown_cursor_kind", "ARENA", linuxX64MemoryTeardownCursorKindArena},
		{"teardown_cursor_kind", "ROOT", linuxX64MemoryTeardownCursorKindRoot},
		{"teardown_stage", "ROOT_MAPPING", linuxX64MemoryTeardownStageRoot},
		{"root_flag", "AUTHORITY_READY", linuxX64MemoryRootFlagAuthorityReady},
	} {
		if got := enum(want.group, want.name); got != want.got {
			t.Fatalf("%s.%s = %d in the leaf, compiled %d", want.group, want.name, got, want.got)
		}
	}
	// The second root_flag row of the leaf is outside the generated enum table.
	flagRows := strings.Join(contractLeafLinesForTest(t, processRootLeafSchemaForTest), "\n")
	for _, flag := range []string{
		"root_flag|TEARDOWN_MANIFEST_FROZEN=16|OWNER_DIRECTORY_READY=32|other_bits_zero",
	} {
		if !strings.Contains(flagRows, flag) {
			t.Fatalf("process-root leaf lacks %q", flag)
		}
	}
	if linuxX64MemoryRootFlagTeardownManifestFrozen != 16 ||
		linuxX64MemoryRootFlagOwnerDirectoryReady != 32 {
		t.Fatal("teardown or directory root flags diverged from the leaf")
	}
	if linuxX64MemoryManifestStageBitmapTerminal != (1<<(linuxX64MemoryTeardownStageRoot+1))-1 {
		t.Fatalf("terminal stage bitmap = %#x", linuxX64MemoryManifestStageBitmapTerminal)
	}
	// Return address plus six pushes plus the frame keep rsp 16-byte aligned.
	if (8+6*8+teardownFrameBytes)%16 != 0 || teardownFramePointerOffset+4 > teardownFrameBytes {
		t.Fatalf("teardown frame = %d bytes", teardownFrameBytes)
	}
	const retryRow = "teardown_retry|one_absolute_CLOCK_MONOTONIC_30s_window_across_pre_and_post|" +
		"pre_plus_post_no_progress_or_raw_unmap_failures_at_most64|success_never_resets|" +
		"backward_wrap_or_clock_failure_fatal"
	if !strings.Contains(flagRows, retryRow) {
		t.Fatal("process-root leaf lacks the teardown_retry row")
	}
	if linuxX64MemoryLifecycleRetryMax != 64 ||
		linuxX64MemoryLifecycleDeadlineNanoseconds != 30*1_000_000_000 {
		t.Fatal("retry budget or deadline diverged from the leaf")
	}
	retry := lifecycleLeafLineForTest(t, "retry_policy")
	if !strings.Contains(retry, "one_absolute_CLOCK_MONOTONIC_30s_memrt_deadline") {
		t.Fatalf("retry_policy leaf row = %q", retry)
	}
	shutdown := lifecycleLeafLineForTest(t, "memory_shutdown")
	if !strings.Contains(shutdown, "one_generated_call_FROZEN_COORDINATOR_to_MEMRT_TEARDOWN_MEMRT") ||
		!strings.Contains(shutdown, "authenticate_before_each_target") {
		t.Fatalf("memory_shutdown leaf row = %q", shutdown)
	}
	rootSuccess := lifecycleLeafLineForTest(t, "root_success")
	if !strings.Contains(rootSuccess, "raw_root_munmap_success_then_no_root_access") {
		t.Fatalf("root_success leaf row = %q", rootSuccess)
	}
}

func TestLinuxX64PlanTeardownIsPartOfShutdown(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	message := []byte(runtimeabi.MemoryRuntimeV2LifecycleTeardownFatalMessage)
	if !strings.Contains(string(full.Code), string(message)) {
		t.Fatal("shutdown does not carry the MEMRT2013 diagnostic")
	}
}
