package runtimeabi_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics/model"
)

func TestActorStaticABIContractBindsSourceVisibleLayouts(t *testing.T) {
	contract := runtimeabi.ActorStaticABIContractV1()
	if err := runtimeabi.ValidateActorStaticABIContractV1(contract); err != nil {
		t.Fatalf("validate canonical contract: %v", err)
	}
	if contract.SourceAPISHA256 != model.ActorTaskSourceAPIDigestV1 {
		t.Fatalf("source API digest = %s", contract.SourceAPISHA256)
	}
	if contract.PhysicalABISHA256 != physicalabi.ActorLanguagePhysicalABIDigestV1 {
		t.Fatalf("physical ABI digest = %s", contract.PhysicalABISHA256)
	}
	if contract.TaskResultSHA256 != runtimeabi.TaskResultHeaderPhysicalABIDigestV1 {
		t.Fatalf("Task result digest = %s", contract.TaskResultSHA256)
	}
	assertActorStaticABILayout(t, contract.ActorRef, 16, 8, 2, []string{
		"actor_slot:u32@0", "route_index:u32@4", "generation:u64@8",
	})
	assertActorStaticABILayout(t, contract.TaskHandle, 16, 8, 2, []string{
		"task_slot:u32@0", "route_zero:u32@4", "generation:u64@8",
	})
	assertActorStaticABILayout(t, contract.ContextFrame, 48, 8, 0, []string{
		"r14:u64@0", "r13:u64@8", "r12:u64@16", "rbp:u64@24",
		"rbx:u64@32", "resume_rip:u64@40",
	})
	assertActorStaticABILayout(t, contract.TaskResultHeader, 32, 8, 0, []string{
		"terminal:u32@0", "flags:u32@4", "value:i32@8", "cancel_cause:u32@12",
		"error_offset:u32@16", "total_bytes:u32@20", "reserved_zero:bytes8@24",
	})
	if contract.RouteIdentity.MaxRemoteRoutes != 131_071 ||
		contract.RouteIdentity.RouteIndexSerialized {
		t.Fatalf("route identity = %#v", contract.RouteIdentity)
	}
	if len(contract.Namespaces) != 6 || len(contract.LifecycleStates) != 13 {
		t.Fatalf(
			"namespaces=%d lifecycle states=%d",
			len(contract.Namespaces),
			len(contract.LifecycleStates),
		)
	}
}

func TestActorStaticABIEntryTableIsClosedAndMemoryExplicit(t *testing.T) {
	contract := runtimeabi.ActorStaticABIContractV1()
	wantForms := []string{
		"actor_spawn", "actor_self", "receive_typed", "receive_typed_until",
		"send_typed", "task_scope_open", "task_scope_open_until",
		"task_scope_open_child", "task_scope_open_child_until",
		"task_scope_cancel", "task_scope_checkpoint", "task_scope_finish",
		"generated_scope_unwind", "task_spawn_with_payload", "task_join",
		"task_join_until", "task_poll", "task_cancel", "task_checkpoint",
		"generated_Task_drop", "monotonic_now",
	}
	wantMemory := map[uint16]bool{
		1: true, 3: true, 4: true, 5: true, 14: true,
		15: true, 16: true, 17: true, 18: true,
	}
	if len(contract.Entries) != len(wantForms) {
		t.Fatalf("entry count = %d, want %d", len(contract.Entries), len(wantForms))
	}
	for index, entry := range contract.Entries {
		code := uint16(index + 1)
		if entry.Code != code || entry.Form != wantForms[index] {
			t.Fatalf("entry %d = %#v", index, entry)
		}
		if entry.CallerMemory != wantMemory[code] {
			t.Fatalf("entry %d caller-memory = %v", code, entry.CallerMemory)
		}
		wantGenerated := code == 13 || code == 20
		if entry.GeneratedOnly != wantGenerated {
			t.Fatalf("entry %d generated-only = %v", code, entry.GeneratedOnly)
		}
	}
	if contract.MemoryBinding.Source != "authenticated-execution-context" ||
		!contract.MemoryBinding.ExplicitPair || contract.MemoryBinding.DefaultAllowed {
		t.Fatalf("Memory binding = %#v", contract.MemoryBinding)
	}
	if contract.Forbidden != (runtimeabi.ActorStaticABIForbiddenV1{}) {
		t.Fatalf("forbidden behavior present: %#v", contract.Forbidden)
	}
}

func TestActorStaticABIRouteAndHandleRoundTripRejectsPartialIdentity(t *testing.T) {
	cluster, err := runtimeabi.ParseActorClusterIDV1(
		"123e4567-e89b-42d3-a456-426614174000",
	)
	if err != nil {
		t.Fatalf("parse cluster ID: %v", err)
	}
	text, err := runtimeabi.FormatActorClusterIDV1(cluster)
	if err != nil || text != "123e4567-e89b-42d3-a456-426614174000" {
		t.Fatalf("format cluster ID = %q, %v", text, err)
	}
	route := runtimeabi.ActorRouteIdentityV1{
		ClusterID: cluster, NodeID: 7, NodeEpoch: 11, RouteIndex: 13,
	}
	ref := runtimeabi.ActorRefV1{ActorSlot: 17, RouteIndex: 13, Generation: 19}
	if err := runtimeabi.ValidateActorRefRouteV1(ref, route); err != nil {
		t.Fatalf("validate ActorRef route: %v", err)
	}
	wire, err := runtimeabi.EncodeActorRefV1(ref)
	if err != nil {
		t.Fatalf("encode ActorRef: %v", err)
	}
	decoded, err := runtimeabi.DecodeActorRefV1(wire)
	if err != nil || decoded != ref {
		t.Fatalf("decode ActorRef = %#v, %v", decoded, err)
	}

	badRoute := route
	badRoute.RouteIndex++
	if err := runtimeabi.ValidateActorRefRouteV1(ref, badRoute); err == nil {
		t.Fatal("accepted a route-index substitution")
	}
	for _, invalid := range []string{
		"123E4567-e89b-42d3-a456-426614174000",
		"123e4567e89b42d3a456426614174000",
		"00000000-0000-0000-0000-000000000000",
		"123e4567-e89b-12d3-a456-426614174000",
		"123e4567-e89b-42d3-7456-426614174000",
	} {
		if _, err := runtimeabi.ParseActorClusterIDV1(invalid); err == nil {
			t.Fatalf("accepted invalid cluster ID %q", invalid)
		}
	}
	if _, err := runtimeabi.DecodeActorRefV1(wire[:8]); err == nil {
		t.Fatal("accepted a one-slot ActorRef")
	}
}

func TestActorStaticABIContractRejectsRequiredNegativeMutations(t *testing.T) {
	tests := []struct {
		name   string
		code   string
		mutate func(*runtimeabi.ActorStaticABIContract)
	}{
		{
			"one-slot ActorRef", "TETRA2201",
			func(c *runtimeabi.ActorStaticABIContract) { c.ActorRef.Slots = 1 },
		},
		{
			"i64 Task result", "TETRA2202",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.TaskResultHeader.Fields[2].Type = "i64"
			},
		},
		{
			"reserved program ID", "TETRA2203",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.ProgramEntryIDs = append(c.ProgramEntryIDs, 0x0fff)
			},
		},
		{
			"source-order identity", "TETRA2204",
			func(c *runtimeabi.ActorStaticABIContract) { c.SourceOrderIdentity = true },
		},
		{
			"hidden default Memory", "TETRA2205",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.MemoryBinding.Source = "WorkerLocal.default_domain"
			},
		},
		{
			"missing Memory semantics", "TETRA2206",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.MemoryBinding.ExplicitPair = false
			},
		},
		{
			"stale diagnostic", "TETRA2207",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.Diagnostics[0].Code = "TETRA9999"
			},
		},
		{
			"runtime allocation", "TETRA2208",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.Forbidden.AllocatesActorSlots = true
			},
		},
		{
			"r15 context slot", "TETRA2210",
			func(c *runtimeabi.ActorStaticABIContract) {
				c.ContextFrame.Fields[0].Name = "r15"
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			contract := runtimeabi.CloneActorStaticABIContractV1(
				runtimeabi.ActorStaticABIContractV1(),
			)
			tc.mutate(&contract)
			err := runtimeabi.ValidateActorStaticABIContractV1(contract)
			var diagnostic *runtimeabi.ActorStaticABIDiagnosticErrorV1
			if !errors.As(err, &diagnostic) || diagnostic.Code != tc.code {
				t.Fatalf("diagnostic = %#v, %v; want %s", diagnostic, err, tc.code)
			}
		})
	}
}

func TestActorStaticABIArtifactByteReplaysCanonicalContract(t *testing.T) {
	path := filepath.Join(
		"..", "..", "..", "docs", "contracts", "actors",
		"actor-static-abi.v1.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	want := runtimeabi.ActorStaticABIJSONV1()
	if !bytes.Equal(raw, want) {
		t.Fatalf("%s does not byte-replay the compiler contract", path)
	}
	var decoded runtimeabi.ActorStaticABIContract
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if !reflect.DeepEqual(decoded, runtimeabi.ActorStaticABIContractV1()) {
		t.Fatalf("decoded contract differs from compiler projection")
	}
}

func assertActorStaticABILayout(
	t *testing.T,
	layout runtimeabi.ActorStaticABILayoutV1,
	size uint32,
	align uint32,
	slots uint8,
	wantFields []string,
) {
	t.Helper()
	if layout.SizeBytes != size || layout.AlignBytes != align || layout.Slots != slots {
		t.Fatalf("layout %s = %#v", layout.Name, layout)
	}
	gotFields := make([]string, 0, len(layout.Fields))
	for _, field := range layout.Fields {
		gotFields = append(
			gotFields,
			field.Name+":"+field.Type+"@"+field.OffsetDecimal(),
		)
	}
	if !reflect.DeepEqual(gotFields, wantFields) {
		t.Fatalf("layout %s fields = %v, want %v", layout.Name, gotFields, wantFields)
	}
}
