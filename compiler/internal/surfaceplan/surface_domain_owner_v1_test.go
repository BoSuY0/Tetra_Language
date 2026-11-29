package surfaceplan

import (
	"crypto/sha256"
	"reflect"
	"testing"
	"unsafe"

	"tetra_language/compiler/internal/semantics/model"
	"tetra_language/compiler/internal/semantics/policy"
)

func TestSurfaceDomainOwnerTypedOwnerABIAndBudgetsV1(t *testing.T) {
	if got := unsafe.Sizeof(SurfaceDomainOwnerSlotV1{}); got != SurfaceDomainOwnerSlotBytesV1 {
		t.Fatalf("SurfaceDomainOwnerSlotV1 bytes = %d, want %d", got, SurfaceDomainOwnerSlotBytesV1)
	}
	if SurfaceDomainOwnerSlotAlignV1 != 64 || SurfaceDomainOwnerCountV1 != 14 ||
		SurfaceDomainOwnerArenaBytesV1 != 896 {
		t.Fatalf(
			"owner ABI = align %d count %d arena %d",
			SurfaceDomainOwnerSlotAlignV1,
			SurfaceDomainOwnerCountV1,
			SurfaceDomainOwnerArenaBytesV1,
		)
	}
	if SurfaceRuntimeOwnerHandleV1 != 2 || SurfaceRegistryHandleV1 != 1 ||
		SurfaceRuntimeBudgetBytesV1 != 268_435_456 ||
		SurfaceRenderBudgetBytesV1 != 176_160_768 ||
		SurfaceTextBudgetBytesV1 != 100_663_296 {
		t.Fatal("Surface Memory identities or budgets changed")
	}

	wantFields := []string{
		"State", "Ordinal", "Generation", "RenderDomain", "RenderAuthority",
		"TextDomain", "TextAuthority", "SurfaceRegistryHandle", "SurfaceRegistryGeneration",
	}
	typeOf := reflect.TypeOf(SurfaceDomainOwnerSlotV1{})
	if typeOf.NumField() != len(wantFields) {
		t.Fatalf("owner field count = %d, want %d", typeOf.NumField(), len(wantFields))
	}
	for index, name := range wantFields {
		if got := typeOf.Field(index).Name; got != name {
			t.Fatalf("owner field %d = %q, want %q", index, got, name)
		}
	}
}

func TestSurfaceDomainOwnerRejectsInvalidRegistryBeforeMemoryMutationV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	registry.Digests[4] = [32]byte{}
	root, err := bootstrapSurfaceMemoryDomainV1(1, registry, surfaceBootstrapFaultV1{})
	if err == nil || root.SnapshotV1().RuntimeDomain != 0 || len(root.LifecycleTraceV1()) != 0 {
		t.Fatalf("zero digest bootstrap = root %#v error %v", root.SnapshotV1(), err)
	}
	registry = surfacePrivacyRegistryForTestV1()
	registry.Digests[4] = registry.Digests[3]
	root, err = bootstrapSurfaceMemoryDomainV1(1, registry, surfaceBootstrapFaultV1{})
	if err == nil || root.SnapshotV1().RuntimeDomain != 0 || len(root.LifecycleTraceV1()) != 0 {
		t.Fatalf("duplicate digest bootstrap = root %#v error %v", root.SnapshotV1(), err)
	}
	if _, err := NewSurfaceMemoryDomainV1(2, surfacePrivacyRegistryForTestV1()); err == nil {
		t.Fatal("accepted a noncanonical v1 Surface root generation")
	}
}

func TestSurfaceDomainOwnerBootstrapOpensAllTypedOwnerPairsBeforePublicationV1(t *testing.T) {
	registry := surfacePrivacyRegistryForTestV1()
	root, err := NewSurfaceMemoryDomainV1(1, registry)
	if err != nil {
		t.Fatal(err)
	}
	if !root.HostPublicationReadyV1() {
		t.Fatal("Host publication opened before the complete Surface Memory transaction")
	}
	snapshot := root.SnapshotV1()
	if snapshot.State != SurfaceMemoryActiveV1 || snapshot.RootGeneration != 1 ||
		snapshot.RuntimeOwnerHandle != SurfaceRuntimeOwnerHandleV1 ||
		snapshot.RuntimeDomain == 0 || snapshot.RuntimeAuthority == 0 {
		t.Fatalf("runtime snapshot = %#v", snapshot)
	}
	seenPairs := make(map[uint64]struct{}, SurfaceDomainOwnerCountV1*2)
	for ordinal := uint32(0); ordinal < SurfaceDomainOwnerCountV1; ordinal++ {
		row := snapshot.Owners[ordinal]
		if row.State != uint32(SurfaceDomainOwnerActiveV1) || row.Ordinal != ordinal ||
			row.Generation == 0 || row.RenderDomain == 0 || row.RenderAuthority == 0 ||
			row.TextDomain == 0 || row.TextAuthority == 0 ||
			row.SurfaceRegistryHandle != SurfaceRegistryHandleV1 ||
			row.SurfaceRegistryGeneration != snapshot.RootGeneration {
			t.Fatalf("owner %d = %#v", ordinal, row)
		}
		for _, handle := range []uint64{row.RenderDomain, row.TextDomain} {
			if _, duplicate := seenPairs[handle]; duplicate {
				t.Fatalf("Memory domain handle %x aliases another Surface pair", handle)
			}
			seenPairs[handle] = struct{}{}
		}
		binding, resolveErr := root.ResolveRenderOwnerV1(ordinal, registry.Digests[ordinal], 1)
		if resolveErr != nil {
			t.Fatalf("resolve owner %d: %v", ordinal, resolveErr)
		}
		if binding.OwnerHandle != uint64(ordinal)+1 || binding.OwnerGeneration != row.Generation ||
			binding.RenderDomain != row.RenderDomain || binding.RenderAuthority != row.RenderAuthority {
			t.Fatalf("resolved owner %d = %#v", ordinal, binding)
		}
	}
	if len(seenPairs) != SurfaceDomainOwnerCountV1*2 {
		t.Fatalf("unique pair count = %d", len(seenPairs))
	}
	if _, err := root.ResolveRenderOwnerV1(0, registry.Digests[1], 1); err == nil {
		t.Fatal("accepted a substituted privacy descriptor")
	}
	if _, err := root.ResolveRenderOwnerV1(0, registry.Digests[0], 2); err == nil {
		t.Fatal("accepted a substituted Surface root generation")
	}
	if _, err := root.ResolveRenderOwnerV1(
		SurfaceDomainOwnerCountV1, registry.Digests[0], 1,
	); err == nil {
		t.Fatal("accepted an out-of-range Surface owner")
	}
}

func TestSurfaceDomainOwnerRollbackIsTextThenRenderAndRuntimeLastV1(t *testing.T) {
	root, err := bootstrapSurfaceMemoryDomainV1(
		1, surfacePrivacyRegistryForTestV1(), surfaceBootstrapFaultV1{
			Ordinal: 2,
			Step:    SurfaceBootstrapAfterTextV1,
		})
	if err == nil || root == nil {
		t.Fatalf("faulted bootstrap = root %v error %v", root, err)
	}
	if root.HostPublicationReadyV1() {
		t.Fatal("faulted bootstrap published Host authority")
	}
	snapshot := root.SnapshotV1()
	if snapshot.State != SurfaceMemoryRetiredV1 || snapshot.RuntimeDomain != 0 ||
		snapshot.RuntimeAuthority != 0 {
		t.Fatalf("faulted snapshot = %#v", snapshot)
	}
	for ordinal := uint32(0); ordinal <= 2; ordinal++ {
		row := snapshot.Owners[ordinal]
		if row.State != uint32(SurfaceDomainOwnerRetiredV1) || row.RenderDomain != 0 ||
			row.RenderAuthority != 0 || row.TextDomain != 0 || row.TextAuthority != 0 {
			t.Fatalf("rolled back owner %d = %#v", ordinal, row)
		}
	}
	want := []SurfaceMemoryLifecycleEventV1{
		{Action: SurfaceMemoryCloseTextV1, Ordinal: 2},
		{Action: SurfaceMemoryCloseRenderV1, Ordinal: 2},
		{Action: SurfaceMemoryCloseTextV1, Ordinal: 1},
		{Action: SurfaceMemoryCloseRenderV1, Ordinal: 1},
		{Action: SurfaceMemoryCloseTextV1, Ordinal: 0},
		{Action: SurfaceMemoryCloseRenderV1, Ordinal: 0},
		{Action: SurfaceMemoryCloseRuntimeV1, Ordinal: SurfaceRuntimeOwnerOrdinalV1},
	}
	if got := closeEventsV1(root.LifecycleTraceV1()); !reflect.DeepEqual(got, want) {
		t.Fatalf("rollback close trace = %#v, want %#v", got, want)
	}
	if _, retryErr := root.BootstrapV1(); retryErr == nil {
		t.Fatal("retried a failed Surface bootstrap in the same root generation")
	}
}

func TestSurfaceDomainOwnerShutdownClosesReverseOrdinalTypedOwnersV1(t *testing.T) {
	root, err := NewSurfaceMemoryDomainV1(1, surfacePrivacyRegistryForTestV1())
	if err != nil {
		t.Fatal(err)
	}
	if err := root.ShutdownV1(); err != nil {
		t.Fatal(err)
	}
	snapshot := root.SnapshotV1()
	if snapshot.State != SurfaceMemoryRetiredV1 || root.HostPublicationReadyV1() {
		t.Fatalf("shutdown snapshot = %#v", snapshot)
	}
	closes := closeEventsV1(root.LifecycleTraceV1())
	if len(closes) != SurfaceDomainOwnerCountV1*2+1 {
		t.Fatalf("shutdown close count = %d", len(closes))
	}
	for index := 0; index < SurfaceDomainOwnerCountV1; index++ {
		ordinal := uint32(SurfaceDomainOwnerCountV1 - 1 - index)
		wantText := SurfaceMemoryLifecycleEventV1{
			Action: SurfaceMemoryCloseTextV1, Ordinal: ordinal,
		}
		wantRender := SurfaceMemoryLifecycleEventV1{
			Action: SurfaceMemoryCloseRenderV1, Ordinal: ordinal,
		}
		if closes[index*2] != wantText || closes[index*2+1] != wantRender {
			t.Fatalf("shutdown close pair %d = %#v %#v", index, closes[index*2], closes[index*2+1])
		}
	}
	wantRuntime := SurfaceMemoryLifecycleEventV1{
		Action: SurfaceMemoryCloseRuntimeV1, Ordinal: SurfaceRuntimeOwnerOrdinalV1,
	}
	if closes[len(closes)-1] != wantRuntime {
		t.Fatalf("shutdown final close = %#v", closes[len(closes)-1])
	}
	if err := root.ShutdownV1(); err == nil {
		t.Fatal("accepted a second Surface shutdown")
	}
}

func surfacePrivacyRegistryForTestV1() SurfacePrivacyRegistryV1 {
	templates := surfacePrivacyTemplatesForTestV1(SurfaceDomainOwnerCountV1)
	registry, err := NewSurfacePrivacyRegistryWithEntropyV1(
		SurfaceProcessRootGenerationV1,
		templates,
		func(out []byte) error {
			for index := range out {
				out[index] = byte(index + 1)
			}
			return nil
		},
	)
	if err != nil {
		panic(err)
	}
	return registry
}

func surfacePrivacyTemplatesForTestV1(count int) []model.SurfacePrivacyTemplateV1 {
	templates := make([]model.SurfacePrivacyTemplateV1, count)
	for ordinal := range templates {
		templates[ordinal] = model.SurfacePrivacyTemplateV1{
			Class:                uint8(ordinal % 5),
			ProvenanceKind:       model.SurfacePrivacyProvenanceSourceV1,
			ProvenanceDepth:      1,
			SourceLocationDigest: sha256.Sum256([]byte{byte(ordinal + 1), 0x53, 0x56}),
			CheckedJoinDigest:    sha256.Sum256([]byte{byte(ordinal + 1), 0x4a, 0x4f}),
			SinkPolicyDigest:     policy.PrivacySinkPolicyDigestBytesV1(),
		}
	}
	return templates
}

func closeEventsV1(trace []SurfaceMemoryLifecycleEventV1) []SurfaceMemoryLifecycleEventV1 {
	result := make([]SurfaceMemoryLifecycleEventV1, 0, len(trace))
	for _, event := range trace {
		switch event.Action {
		case SurfaceMemoryCloseTextV1, SurfaceMemoryCloseRenderV1, SurfaceMemoryCloseRuntimeV1:
			result = append(result, event)
		}
	}
	return result
}
