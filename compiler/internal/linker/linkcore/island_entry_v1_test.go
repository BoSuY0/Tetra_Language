package linkcore

import (
	"encoding/binary"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func islandEntryInputForTest(
	t *testing.T, edit func([]byte, *RuntimeTrustEntryStubPatchesV1),
) (*RuntimeTrustPlanV1, RuntimeTrustLinkInputV1) {
	t.Helper()
	objects := islandTrustObjectsForTest(t)
	bootstrap, err := memrt.BuildLinuxX64IslandBootstrapObject()
	if err != nil {
		t.Fatal(err)
	}
	objects = append(objects, bootstrap)
	plan, err := PrepareRuntimeTrustPlanV1(runtimeobjecttrust.ProfileStandalone, objects[3])
	if err != nil {
		t.Fatal(err)
	}
	var stub []byte
	call := func() int {
		at := len(stub) + 1
		stub = append(stub, 0xe8, 0, 0, 0, 0)
		return at
	}
	address := func() int {
		at := len(stub) + 3
		stub = append(stub, 0x48, 0x8d, 0x05, 0, 0, 0, 0)
		return at
	}
	main := call()
	p := &RuntimeTrustEntryStubPatchesV1{StandaloneIsland: true}
	p.EnterAt, p.ShutdownAt = call(), call()
	p.TypedOwnerBindAt[1] = call()
	p.WorkerAttachAt, p.WorkerDetachAt = call(), call()
	p.TypedOwnerDigestAt[1], p.TypedOwnerDigestAt[3] = address(), address()
	stub = append(stub, 0xc3)
	if edit != nil {
		edit(stub, p)
	}
	ordinary, err := LinkX64ObjectsWithRuntimeTrustPlanV1(
		plan, objects, "main", stub, main, 0, 0,
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(ordinary.runtimeTrustOrdinary.deferredPrivateRoots) != 9 {
		t.Fatal("standalone Island closure lacks its nine authenticated private-root loads")
	}
	return plan, RuntimeTrustLinkInputV1{
		Code: ordinary.Text, RData: ordinary.RData, Data: ordinary.Data,
		ProfileBytes: make([]byte, 256), ConfigurationBytes: make([]byte, 512),
		CodeVAddr: 0x4000_1000, RDataVAddr: 0x4000_4000, DataVAddr: 0x4000_6000,
		ControlVAddr: 0x4000_8000, EvidenceVAddr: 0x4000_9000, PlanVAddr: 0x4000_a000,
		CapabilityUnionDigest: ordinary.CapabilityUnionDigest,
		OrdinaryResult:        ordinary, EntryStubPatches: p,
	}
}

func TestIslandEntryBindsOnlyAuthenticatedTargets(t *testing.T) {
	plan, input := islandEntryInputForTest(t, nil)
	linked, err := plan.LinkV1(input)
	if err != nil {
		t.Fatal(err)
	}
	p := input.EntryStubPatches
	target := func(at int) uint64 {
		disp := int32(binary.LittleEndian.Uint32(linked.Code[at : at+4]))
		return uint64(int64(input.CodeVAddr) + int64(at+4) + int64(disp))
	}
	binder := input.OrdinaryResult.Symbols[runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol]
	if target(p.TypedOwnerBindAt[1]) != input.CodeVAddr+uint64(binder) {
		t.Fatal("standalone entry did not bind the authenticated Island bootstrap")
	}
	for _, test := range []struct {
		at   int
		name string
	}{
		{p.WorkerAttachAt, runtimeabi.MemoryRuntimeWorkerAttachV2Symbol},
		{p.WorkerDetachAt, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol},
	} {
		want := uint64(0)
		for _, symbol := range plan.provider.symbols {
			if symbol.Name == test.name {
				want = input.CodeVAddr + uint64(linked.Layout.ProviderCodeOffset) + uint64(symbol.Offset)
			}
		}
		if want == 0 || target(test.at) != want {
			t.Fatalf("worker entry %q did not bind the trusted Memory provider", test.name)
		}
	}
	for _, test := range []struct {
		at   int
		kind tobj.ObjectContractKindV1
	}{
		{p.TypedOwnerDigestAt[1], tobj.ObjectContractIslandLayoutV1},
		{p.TypedOwnerDigestAt[3], tobj.ObjectContractIslandOwnerLayoutV1},
	} {
		row := input.OrdinaryResult.RDataSymbols[tobj.ObjectContractKindSymbolV1(test.kind)]
		if target(test.at) != input.RDataVAddr+uint64(row) {
			t.Fatal("Island owner digest did not bind the sealed union row")
		}
	}
}

func TestIslandEntryRejectsInvalidPatchSets(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func([]byte, *RuntimeTrustEntryStubPatchesV1)
	}{
		{"missing-worker", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.WorkerAttachAt = 0
		}},
		{"missing-digest", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.TypedOwnerDigestAt[3] = 0
		}},
		{"kernel-patch", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.KernelInitAt = p.WorkerAttachAt
		}},
		{"wrong-owner", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.TypedOwnerBindAt[0] = p.TypedOwnerBindAt[1]
		}},
		{"duplicate", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.WorkerAttachAt = p.WorkerDetachAt
		}},
		{"overlap", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.WorkerAttachAt = p.WorkerDetachAt + 1
		}},
		{"outside", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.WorkerAttachAt = int(^uint(0) >> 1)
		}},
		{"coordinator-outside", func(_ []byte, p *RuntimeTrustEntryStubPatchesV1) {
			p.EnterAt = int(^uint(0) >> 1)
		}},
		{"call-opcode", func(code []byte, p *RuntimeTrustEntryStubPatchesV1) {
			code[p.WorkerAttachAt-1] = 0xe9
		}},
		{"call-displacement", func(code []byte, p *RuntimeTrustEntryStubPatchesV1) {
			code[p.TypedOwnerBindAt[1]] = 1
		}},
		{"digest-opcode", func(code []byte, p *RuntimeTrustEntryStubPatchesV1) {
			code[p.TypedOwnerDigestAt[1]-1] = 0x0d
		}},
		{"digest-displacement", func(code []byte, p *RuntimeTrustEntryStubPatchesV1) {
			code[p.TypedOwnerDigestAt[3]] = 1
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, input := islandEntryInputForTest(t, test.edit)
			if _, err := plan.LinkV1(input); err == nil || !strings.Contains(err.Error(), "RTM1007") {
				t.Fatalf("invalid standalone patch set: %v", err)
			}
		})
	}
}

func TestIslandEntryRejectsChangedSymbolAuthority(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(RuntimeTrustLinkInputV1)
	}{
		{"missing-binder", func(input RuntimeTrustLinkInputV1) {
			delete(input.OrdinaryResult.Symbols, runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol)
		}},
		{"redirected-binder", func(input RuntimeTrustLinkInputV1) {
			input.OrdinaryResult.Symbols[runtimeabi.MemoryRuntimeIslandOwnerBindV1Symbol] =
				input.OrdinaryResult.Symbols["main"]
		}},
		{"redirected-digest", func(input RuntimeTrustLinkInputV1) {
			input.OrdinaryResult.RDataSymbols[tobj.ObjectContractKindSymbolV1(
				tobj.ObjectContractIslandLayoutV1)]++
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, input := islandEntryInputForTest(t, nil)
			test.edit(input)
			if _, err := plan.LinkV1(input); err == nil {
				t.Fatal("changed standalone symbol authority was accepted")
			}
		})
	}
}
