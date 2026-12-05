package memory_test

import (
	"encoding/hex"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestDomainOwnerTypedOwnerDirectoryResolvesSixClasses(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	classes := []runtimeabi.MemoryTypedOwnerResolverClassV2{
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		runtimeabi.MemoryTypedOwnerResolverRequestV2,
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2,
		runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2,
	}
	arenas := make(
		map[runtimeabi.MemoryTypedOwnerResolverClassV2]*runtimeabi.MemoryTypedOwnerArenaV2,
	)
	for _, class := range classes[:4] {
		arenas[class] = bindOwnerArenaV2ForTest(t, runtime, class)
	}
	renderArena, textArena, err := runtimeabi.NewMemorySurfaceTypedOwnerArenasV2(1)
	if err != nil {
		t.Fatalf("NewMemorySurfaceTypedOwnerArenasV2: %v", err)
	}
	if status := runtime.BindTypedOwnerArenaV2(renderArena); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("bind Surface Render arena status = %v", status)
	}
	if status := runtime.BindTypedOwnerArenaV2(textArena); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("bind Surface Text arena status = %v", status)
	}
	arenas[runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2] = renderArena
	arenas[runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2] = textArena
	if status := runtime.BindTypedOwnerArenaV2(arenas[classes[0]]); status != runtimeabi.MemoryRuntimeV2StatusStaleHandle {
		t.Fatalf("duplicate directory bind status = %v", status)
	}

	rows := []struct {
		class    runtimeabi.MemoryTypedOwnerResolverClassV2
		kind     runtimeabi.MemoryDomainKindV2
		owner    runtimeabi.MemoryDomainOwnerIdentityV1
		budget   uint64
		capacity uint64
	}{
		{
			classes[0],
			runtimeabi.MemoryDomainTaskV2,
			runtimeabi.MemoryDomainOwnerIdentityV1{
				Kind:       runtimeabi.MemoryDomainOwnerTaskV2,
				Handle:     1,
				Generation: 1,
			},
			runtimeabi.MemoryTaskBudgetBytesV2,
			0,
		},
		{
			classes[1],
			runtimeabi.MemoryDomainRequestV2,
			runtimeabi.MemoryDomainOwnerIdentityV1{
				Kind:       runtimeabi.MemoryDomainOwnerRequestV2,
				Handle:     1,
				Generation: 1,
			},
			runtimeabi.MemoryRequestBudgetBytesV2,
			0,
		},
		{
			classes[2],
			runtimeabi.MemoryDomainIslandV2,
			runtimeabi.MemoryDomainOwnerIdentityV1{
				Kind:       runtimeabi.MemoryDomainOwnerIslandV2,
				Handle:     1,
				Generation: 1,
			},
			0,
			0,
		},
		{
			classes[3],
			runtimeabi.MemoryDomainExternalV2,
			runtimeabi.MemoryDomainOwnerIdentityV1{
				Kind:       runtimeabi.MemoryDomainOwnerRuntimeV2,
				Handle:     1,
				Generation: 1,
			},
			runtimeabi.MemoryRuntimeKernelBudgetBytesV2,
			0,
		},
		{
			classes[4],
			runtimeabi.MemoryDomainSurfaceRenderV2,
			runtimeabi.MemoryDomainOwnerIdentityV1{
				Kind:       runtimeabi.MemoryDomainOwnerSurfaceRenderV2,
				Handle:     1,
				Generation: 1,
			},
			runtimeabi.MemorySurfaceRenderBudgetBytesV2,
			0,
		},
		{
			classes[5],
			runtimeabi.MemoryDomainSurfaceTextV2,
			runtimeabi.MemoryDomainOwnerIdentityV1{
				Kind:       runtimeabi.MemoryDomainOwnerSurfaceTextV2,
				Handle:     1,
				Generation: 1,
			},
			runtimeabi.MemorySurfaceTextBudgetBytesV2,
			0,
		},
	}
	processOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	bindings := make([]runtimeabi.MemoryDomainBindingV1, len(rows))
	for index, row := range rows {
		sequence := uint64(0)
		if row.owner.Kind == runtimeabi.MemoryDomainOwnerRequestV2 {
			sequence = 1
		}
		beginOwnerV2ForTest(
			t, arenas[row.class], row.owner, processOwner, sequence, row.capacity,
		)
		bindings[index] = openOwnedDomainV2ForTest(
			t, runtime, arenas[row.class], root, row.kind, row.owner, row.budget,
		)
	}
	rootSnapshot, ok := runtime.DomainSnapshotV2(root)
	if !ok || rootSnapshot.ChildCount != uint64(len(rows)) {
		t.Fatalf("process parent count after opens = %#v, %v", rootSnapshot, ok)
	}
	if snapshot := runtime.TypedOwnerDirectorySnapshotV2(); snapshot.BoundMask != 0x3f ||
		snapshot.EntryCount != 6 ||
		!snapshot.Active {
		t.Fatalf("typed-owner directory = %#v", snapshot)
	}
	if allocation, status := runtime.AllocateV2(1, 1, bindings[2]); status != runtimeabi.MemoryRuntimeV2StatusBudgetExceeded ||
		allocation != (runtimeabi.MemoryRawAllocationV1{}) {
		t.Fatalf("zero-capacity island allocation = %#v, %v", allocation, status)
	}
	for index := len(rows) - 1; index >= 0; index-- {
		closeOwnedDomainV2ForTest(
			t, runtime, arenas[rows[index].class], rows[index].owner, bindings[index],
		)
	}
	rootSnapshot, ok = runtime.DomainSnapshotV2(root)
	if !ok || rootSnapshot.ChildCount != 0 {
		t.Fatalf("process parent count after closes = %#v, %v", rootSnapshot, ok)
	}
}

func TestTypedOwnerSurfaceClassesRequireOneSharedArenaAndRenderFirst(t *testing.T) {
	t.Parallel()
	for _, class := range []runtimeabi.MemoryTypedOwnerResolverClassV2{
		runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2,
		runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2,
	} {
		if arena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(class, 1); err == nil ||
			arena != nil {
			t.Fatalf("independent Surface arena class %d = %#v, %v", class, arena, err)
		}
	}
	runtime, root := newInitializedAllocatorV2ForTest(t)
	renderArena, textArena, err := runtimeabi.NewMemorySurfaceTypedOwnerArenasV2(1)
	if err != nil {
		t.Fatalf("NewMemorySurfaceTypedOwnerArenasV2: %v", err)
	}
	if status := runtime.BindTypedOwnerArenaV2(textArena); status != runtimeabi.MemoryRuntimeV2StatusStaleHandle {
		t.Fatalf("text-first directory bind status = %v", status)
	}
	if status := runtime.BindTypedOwnerArenaV2(renderArena); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("render directory bind status = %v", status)
	}
	if status := runtime.BindTypedOwnerArenaV2(textArena); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("text directory bind status = %v", status)
	}
	processOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	textOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerSurfaceTextV2, Handle: 1, Generation: 1,
	}
	if status := textArena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: textOwner, Parent: processOwner,
	}); status != runtimeabi.MemoryRuntimeV2StatusStaleHandle {
		t.Fatalf("text-before-render owner status = %v", status)
	}
	renderOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerSurfaceRenderV2, Handle: 1, Generation: 1,
	}
	beginOwnerV2ForTest(t, renderArena, renderOwner, processOwner, 0, 0)
	renderBinding := openOwnedDomainV2ForTest(
		t, runtime, renderArena, root, runtimeabi.MemoryDomainSurfaceRenderV2,
		renderOwner, runtimeabi.MemorySurfaceRenderBudgetBytesV2,
	)
	beginOwnerV2ForTest(t, textArena, textOwner, processOwner, 0, 0)
	textBinding := openOwnedDomainV2ForTest(
		t, runtime, textArena, root, runtimeabi.MemoryDomainSurfaceTextV2,
		textOwner, runtimeabi.MemorySurfaceTextBudgetBytesV2,
	)
	if status := renderArena.BeginOwnerCloseV2(renderOwner); status != runtimeabi.MemoryRuntimeV2StatusBusy {
		t.Fatalf("render-before-text close status = %v", status)
	}
	closeOwnedDomainV2ForTest(t, runtime, textArena, textOwner, textBinding)
	closeOwnedDomainV2ForTest(t, runtime, renderArena, renderOwner, renderBinding)
	for _, row := range []struct {
		arena *runtimeabi.MemoryTypedOwnerArenaV2
		owner runtimeabi.MemoryDomainOwnerIdentityV1
	}{{renderArena, renderOwner}, {textArena, textOwner}} {
		snapshot, ok := row.arena.OwnerSnapshotV2(row.owner)
		if !ok || snapshot.State != runtimeabi.MemoryTypedOwnerRetiredV2 {
			t.Fatalf("closed Surface owner = %#v, %v", snapshot, ok)
		}
	}
}

func TestTypedOwnerDescriptorsUseExactLinkerSealedLayoutDigests(t *testing.T) {
	t.Parallel()
	classes := []runtimeabi.MemoryTypedOwnerResolverClassV2{
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
		runtimeabi.MemoryTypedOwnerResolverRequestV2,
		runtimeabi.MemoryTypedOwnerResolverIslandV2,
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2,
		runtimeabi.MemoryTypedOwnerResolverSurfaceRenderV2,
		runtimeabi.MemoryTypedOwnerResolverSurfaceTextV2,
	}
	for _, class := range classes {
		descriptor, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(class, 1)
		if !ok {
			t.Fatalf("descriptor class %d is unavailable", class)
		}
		want := runtimeabi.MemoryTypedOwnerExternalLayoutDigestV1Hex
		if class == runtimeabi.MemoryTypedOwnerResolverActorTaskV2 {
			want = runtimeabi.MemoryActorTaskCompositeLayoutDigestV1Hex
		}
		if got := hex.EncodeToString(descriptor.LayoutDigest[:]); got != want {
			t.Fatalf("descriptor class %d layout digest = %s, want %s", class, got, want)
		}
	}
}

func TestDomainOwnerRuntimeRequiresHandleSpecificContractDigest(t *testing.T) {
	t.Parallel()
	arena, err := runtimeabi.NewMemoryTypedOwnerArenaV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
	)
	if err != nil {
		t.Fatalf("NewMemoryTypedOwnerArenaV2: %v", err)
	}
	owner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRuntimeV2, Handle: 1, Generation: 1,
	}
	parent := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	for name, digest := range map[string][32]byte{
		"zero": {},
		"substituted": func() [32]byte {
			value, _ := runtimeabi.MemoryRuntimeOwnerContractDigestV2(2)
			return value
		}(),
	} {
		if status := arena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
			Owner: owner, Parent: parent, ContractDigest: digest,
		}); status != runtimeabi.MemoryRuntimeV2StatusInvalidArgument {
			t.Fatalf("%s Runtime digest status = %v", name, status)
		}
	}
	digest, ok := runtimeabi.MemoryRuntimeOwnerContractDigestV2(1)
	if !ok {
		t.Fatal("Runtime handle 1 contract digest unavailable")
	}
	if status := arena.BeginOwnerV2(runtimeabi.MemoryTypedOwnerBeginV2{
		Owner: owner, Parent: parent, ContractDigest: digest,
	}); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("exact Runtime digest status = %v", status)
	}
}

func TestDomainMovePreflightsPairsBoundsAndBudgetBeforeAtomicCommit(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	arena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
	)
	processOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	owners := []runtimeabi.MemoryDomainOwnerIdentityV1{
		{Kind: runtimeabi.MemoryDomainOwnerTaskV2, Handle: 1, Generation: 1},
		{Kind: runtimeabi.MemoryDomainOwnerTaskV2, Handle: 2, Generation: 1},
	}
	bindings := make([]runtimeabi.MemoryDomainBindingV1, 2)
	for index, owner := range owners {
		beginOwnerV2ForTest(t, arena, owner, processOwner, 0, 0)
		bindings[index] = openOwnedDomainV2ForTest(
			t, runtime, arena, root, runtimeabi.MemoryDomainTaskV2, owner,
			runtimeabi.MemoryTaskBudgetBytesV2,
		)
	}
	allocations := make([]runtimeabi.MemoryRawAllocationV1, 2)
	for index := range allocations {
		allocation, status := runtime.AllocateV2(64, 16, bindings[0])
		if status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("AllocateV2[%d] status = %v", index, status)
		}
		allocations[index] = allocation
	}
	entries := []runtimeabi.MemoryMoveEntryV2{
		{
			Pointer:         allocations[0].PayloadPtr,
			Token:           allocations[0].Token,
			SourceDomain:    bindings[0].DomainHandle,
			SourceAuthority: bindings[0].AllocatorAuthority,
		},
		{
			Pointer:         allocations[1].PayloadPtr,
			Token:           allocations[1].Token,
			SourceDomain:    bindings[0].DomainHandle,
			SourceAuthority: bindings[0].AllocatorAuthority,
		},
	}
	beforeSource, _ := runtime.DomainSnapshotV2(bindings[0])
	beforeDestination, _ := runtime.DomainSnapshotV2(bindings[1])
	guard, guardStatus := runtime.AcquireDomainTransferGuardV2(bindings)
	if guardStatus != runtimeabi.MemoryRuntimeV2StatusOK || guard == nil {
		t.Fatalf("AcquireDomainTransferGuardV2 = %#v, %v", guard, guardStatus)
	}
	if status, err := runtime.DomainMoveV2(
		entries, bindings[1], runtimeabi.MemoryTransferTaskPayloadV2, 128, 0,
	); err != nil || status != runtimeabi.MemoryRuntimeV2StatusBusy {
		t.Fatalf("contended DomainMoveV2 = %v, %v", status, err)
	}
	if got, status := runtime.AllocateV2(1, 1, bindings[0]); status != runtimeabi.MemoryRuntimeV2StatusBusy ||
		got != (runtimeabi.MemoryRawAllocationV1{}) {
		t.Fatalf("allocate under transfer lock = %#v, %v", got, status)
	}
	if status, err := runtime.DropBeginV2(
		allocations[0].PayloadPtr,
		allocations[0].Token,
		bindings[0].DomainHandle,
		bindings[0].AllocatorAuthority,
	); err != nil || status != runtimeabi.MemoryRuntimeV2StatusBusy {
		t.Fatalf("drop under transfer lock = %v, %v", status, err)
	}
	if status := guard.ReleaseV2(); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("transfer guard release = %v", status)
	}
	if status := guard.ReleaseV2(); status != runtimeabi.MemoryRuntimeV2StatusStaleHandle {
		t.Fatalf("duplicate transfer guard release = %v", status)
	}
	afterContentionSource, _ := runtime.DomainSnapshotV2(bindings[0])
	afterContentionDestination, _ := runtime.DomainSnapshotV2(bindings[1])
	if afterContentionSource != beforeSource || afterContentionDestination != beforeDestination {
		t.Fatalf(
			"contended transfer mutated domains: %#v %#v",
			afterContentionSource,
			afterContentionDestination,
		)
	}
	bad := append([]runtimeabi.MemoryMoveEntryV2(nil), entries...)
	bad[1].SourceAuthority++
	status, err := runtime.DomainMoveV2(
		bad,
		bindings[1],
		runtimeabi.MemoryTransferTaskPayloadV2,
		128,
		0,
	)
	if err != nil || status != runtimeabi.MemoryRuntimeV2StatusDomainMismatch {
		t.Fatalf("pair substitution = %v, %v", status, err)
	}
	afterSource, _ := runtime.DomainSnapshotV2(bindings[0])
	afterDestination, _ := runtime.DomainSnapshotV2(bindings[1])
	if afterSource != beforeSource || afterDestination != beforeDestination {
		t.Fatalf("failed preflight mutated domains: %#v %#v", afterSource, afterDestination)
	}

	tooMany := make([]runtimeabi.MemoryMoveEntryV2, 257)
	if status, err = runtime.DomainMoveV2(
		tooMany, bindings[1], runtimeabi.MemoryTransferTaskPayloadV2, 0, 0,
	); err != nil || status != runtimeabi.MemoryRuntimeV2StatusInvalidArgument {
		t.Fatalf("257-entry move = %v, %v", status, err)
	}
	duplicateCases := map[string][]runtimeabi.MemoryMoveEntryV2{
		"pair":         {entries[0], entries[0]},
		"pointer-only": {entries[0], entries[1]},
		"token-only":   {entries[0], entries[1]},
	}
	duplicateCases["pointer-only"][1].Pointer = entries[0].Pointer
	duplicateCases["token-only"][1].Token = entries[0].Token
	for name, duplicate := range duplicateCases {
		if status, err = runtime.DomainMoveV2(
			duplicate, bindings[1], runtimeabi.MemoryTransferTaskPayloadV2, 128, 0,
		); err != nil || status != runtimeabi.MemoryRuntimeV2StatusInvalidArgument {
			t.Fatalf("%s duplicate move = %v, %v", name, status, err)
		}
	}
	if status, err = runtime.DomainMoveV2(
		entries, bindings[1], runtimeabi.MemoryTransferTaskPayloadV2, 128, 0,
	); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("DomainMoveV2 = %v, %v", status, err)
	}
	for index, allocation := range allocations {
		snapshot, ok := runtime.AllocationSnapshotV2(allocation.PayloadPtr, allocation.Token)
		if !ok || snapshot.DomainHandle != bindings[1].DomainHandle ||
			snapshot.AllocatorAuthority != bindings[1].AllocatorAuthority {
			t.Fatalf("moved allocation[%d] = %#v, %v", index, snapshot, ok)
		}
		if status, err = runtime.DropBeginV2(
			allocation.PayloadPtr, allocation.Token,
			bindings[1].DomainHandle, bindings[1].AllocatorAuthority,
		); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropBeginV2[%d] = %v, %v", index, status, err)
		}
		if status, err = runtime.DropFinishV2(
			allocation.PayloadPtr, allocation.Token,
			bindings[1].DomainHandle, bindings[1].AllocatorAuthority,
		); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
			t.Fatalf("DropFinishV2[%d] = %v, %v", index, status, err)
		}
	}
	for index := len(owners) - 1; index >= 0; index-- {
		closeOwnedDomainV2ForTest(t, runtime, arena, owners[index], bindings[index])
	}
}

func TestDomainOwnerChildClosesAfterParentEntersClosing(t *testing.T) {
	t.Parallel()
	runtime, root := newInitializedAllocatorV2ForTest(t)
	actorTaskArena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverActorTaskV2,
	)
	requestArena := bindOwnerArenaV2ForTest(
		t, runtime, runtimeabi.MemoryTypedOwnerResolverRequestV2,
	)
	processOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerProcessV2, Handle: 1, Generation: 1,
	}
	parentOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerTaskV2, Handle: 1, Generation: 1,
	}
	beginOwnerV2ForTest(t, actorTaskArena, parentOwner, processOwner, 0, 0)
	parentBinding := openOwnedDomainV2ForTest(
		t, runtime, actorTaskArena, root, runtimeabi.MemoryDomainTaskV2,
		parentOwner, runtimeabi.MemoryTaskBudgetBytesV2,
	)
	childOwner := runtimeabi.MemoryDomainOwnerIdentityV1{
		Kind: runtimeabi.MemoryDomainOwnerRequestV2, Handle: 1, Generation: 1,
	}
	beginOwnerV2ForTest(t, requestArena, childOwner, parentOwner, 1, 0)
	childBinding := openOwnedDomainV2ForTest(
		t, runtime, requestArena, parentBinding, runtimeabi.MemoryDomainRequestV2,
		childOwner, runtimeabi.MemoryRequestBudgetBytesV2,
	)
	if status := actorTaskArena.BeginOwnerCloseV2(parentOwner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("BeginOwnerCloseV2(parent) status = %v", status)
	}
	if status, err := runtime.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: parentBinding, Owner: parentOwner,
	}); err != nil || status != runtimeabi.MemoryRuntimeV2StatusDomainNotEmpty {
		t.Fatalf("first parent close = %v, %v", status, err)
	}
	closeOwnedDomainV2ForTest(t, runtime, requestArena, childOwner, childBinding)
	if status, err := runtime.DomainCloseV2(runtimeabi.MemoryDomainCloseRequestV2{
		Binding: parentBinding, Owner: parentOwner,
	}); err != nil || status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("second parent close = %v, %v", status, err)
	}
	if status := actorTaskArena.FinishOwnerCloseV2(parentOwner); status != runtimeabi.MemoryRuntimeV2StatusOK {
		t.Fatalf("FinishOwnerCloseV2(parent) status = %v", status)
	}
}
