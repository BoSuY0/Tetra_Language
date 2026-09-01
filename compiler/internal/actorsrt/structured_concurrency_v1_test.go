package actorsrt

import (
	"errors"
	"testing"
	"unsafe"
)

const structuredTestOwnerGenerationV1 = uint64(101)

func TestScopeAllocationCapAndRetirementV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	refs := make([]ScopeRefV1, 0, TaskScopeRowsPerOwnerV1)
	for index := 0; index < TaskScopeRowsPerOwnerV1; index++ {
		ref, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
			OwnerOrdinal:    0,
			OwnerGeneration: structuredTestOwnerGenerationV1,
		})
		if err != nil {
			t.Fatalf("open root %d: %v", index, err)
		}
		refs = append(refs, ref)
	}
	before := runtime.owners[0].LiveScopeBitmap.Load()
	if _, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: structuredTestOwnerGenerationV1,
	}); !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) ||
		runtime.owners[0].LiveScopeBitmap.Load() != before {
		t.Fatal("33rd owner scope did not reject before mutation")
	}
	for index := len(refs) - 1; index >= 0; index-- {
		closeAndRecycleStructuredTestScopeV1(t, runtime, refs[index])
	}
	if err := runtime.ValidateStructuredRuntimeV1(); err != nil {
		t.Fatal(err)
	}
	if err := runtime.UnbindOwnerV1(0, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
}

func TestScopeRetirementSkipsExhaustedLocalRowV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	runtime.mu.Lock()
	row := &runtime.scopeRows[0][0]
	row.ScopeGeneration = taskScopeGenerationMaxV1
	control, _ := EncodeTaskScopeControlV1(
		TaskScopeFreeV1,
		0,
		taskScopeGenerationMaxV1,
	)
	row.Control.Store(control)
	runtime.mu.Unlock()
	ref, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: structuredTestOwnerGenerationV1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ref.OwnerMajorOrdinalPlusOne != 2 ||
		runtime.owners[0].RetiredScopeBitmap.Load() != 1 {
		t.Fatalf("retirement result = ref %d bitmap %#x",
			ref.OwnerMajorOrdinalPlusOne,
			runtime.owners[0].RetiredScopeBitmap.Load())
	}
	closeAndRecycleStructuredTestScopeV1(t, runtime, ref)
	if err := runtime.UnbindOwnerV1(0, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
	nextOwnerGeneration := structuredTestOwnerGenerationV1 + 1
	if err := runtime.BindOwnerV1(
		0,
		nextOwnerGeneration,
		ActorScopeOwnerActorV1,
	); err != nil {
		t.Fatal(err)
	}
	ref, err = runtime.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: nextOwnerGeneration,
	})
	if err != nil || ref.OwnerMajorOrdinalPlusOne != 2 ||
		runtime.owners[0].RetiredScopeBitmap.Load() != 1 {
		t.Fatalf("retired row revived after owner rebind: ref %d bitmap %#x err %v",
			ref.OwnerMajorOrdinalPlusOne,
			runtime.owners[0].RetiredScopeBitmap.Load(),
			err)
	}
	if err := runtime.BeginScopeCloseV1(ref, nextOwnerGeneration, 0); err != nil {
		t.Fatal(err)
	}
	if err := runtime.RecycleScopeV1(ref, nextOwnerGeneration); err != nil {
		t.Fatal(err)
	}
}

func TestTaskScopeDepthAndStaleReceiptRejectBeforeMutationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	chain := make([]ScopeRefV1, 0, TaskScopeMaxDepthV1)
	parent := ScopeRefV1{}
	for depth := uint32(1); depth <= TaskScopeMaxDepthV1; depth++ {
		ref, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
			OwnerOrdinal:    0,
			OwnerGeneration: structuredTestOwnerGenerationV1,
			Parent:          parent,
		})
		if err != nil {
			t.Fatalf("open depth %d: %v", depth, err)
		}
		chain = append(chain, ref)
		parent = ref
	}
	if _, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: structuredTestOwnerGenerationV1,
		Parent:          parent,
	}); !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) {
		t.Fatalf("depth 33 = %v", err)
	}
	receipt, err := runtime.AcquireScopeAdmissionV1(
		chain[len(chain)-1],
		structuredTestOwnerGenerationV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	stale := receipt
	stale.Token++
	before, err := runtime.ScopeSnapshotV1(
		chain[len(chain)-1],
		structuredTestOwnerGenerationV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtime.ReleaseScopeAdmissionV1(stale); !errors.Is(
		err,
		ErrStructuredScopeStaleV1,
	) {
		t.Fatalf("stale release = %v", err)
	}
	after, err := runtime.ScopeSnapshotV1(
		chain[len(chain)-1],
		structuredTestOwnerGenerationV1,
	)
	if err != nil || after.AdmissionCount != before.AdmissionCount {
		t.Fatal("stale receipt changed admission count")
	}
	if err := runtime.ReleaseScopeAdmissionV1(receipt); err != nil {
		t.Fatal(err)
	}
	for index := len(chain) - 1; index >= 0; index-- {
		closeAndRecycleStructuredTestScopeV1(t, runtime, chain[index])
	}
}

func TestOwnerDrainBlocksUnbindUntilScopeRecycleV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	ref := openStructuredTestRootV1(t, runtime)
	if err := runtime.UnbindOwnerV1(
		0,
		structuredTestOwnerGenerationV1,
	); !errors.Is(err, ErrStructuredScopeNotReadyV1) {
		t.Fatalf("live owner unbind = %v", err)
	}
	closeAndRecycleStructuredTestScopeV1(t, runtime, ref)
	if err := runtime.UnbindOwnerV1(0, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
}

func TestPublisherCapPlusOneRejectsBeforeMutationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	receipts := make([]TaskScopeAdmissionReceiptV1, 0, TaskScopeMaxAdmissionCountV1)
	for index := 0; index < TaskScopeMaxAdmissionCountV1; index++ {
		receipt, err := runtime.AcquireScopeAdmissionV1(
			root,
			structuredTestOwnerGenerationV1,
		)
		if err != nil {
			t.Fatalf("receipt %d: %v", index, err)
		}
		receipts = append(receipts, receipt)
	}
	before, err := runtime.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.AcquireScopeAdmissionV1(
		root,
		structuredTestOwnerGenerationV1,
	); !errors.Is(err, ErrStructuredScopeResourceExhaustedV1) {
		t.Fatalf("receipt cap plus one = %v", err)
	}
	after, err := runtime.ScopeSnapshotV1(root, structuredTestOwnerGenerationV1)
	if err != nil || after.AdmissionCount != before.AdmissionCount {
		t.Fatal("receipt cap plus one changed admission")
	}
	for index := len(receipts) - 1; index >= 0; index-- {
		if err := runtime.ReleaseScopeAdmissionV1(receipts[index]); err != nil {
			t.Fatal(err)
		}
	}
}

func TestStaleScopeAndOwnerIdentityRejectBeforeMutationV1(t *testing.T) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	root := openStructuredTestRootV1(t, runtime)
	stale := root
	stale.Generation++
	before := runtime.scopeRows[0][0].Admission.Load()
	if _, err := runtime.AcquireScopeAdmissionV1(
		stale,
		structuredTestOwnerGenerationV1,
	); !errors.Is(err, ErrStructuredScopeStaleV1) ||
		runtime.scopeRows[0][0].Admission.Load() != before {
		t.Fatal("stale scope identity changed admission")
	}
	if _, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: structuredTestOwnerGenerationV1 + 1,
	}); !errors.Is(err, ErrStructuredScopeStaleV1) ||
		runtime.owners[0].LiveScopeCount != 1 {
		t.Fatal("stale owner identity changed allocation")
	}
	if err := runtime.BindOwnerV1(
		TaskScopeOwnerCountV1,
		1,
		ActorScopeOwnerActorV1,
	); !errors.Is(err, ErrStructuredScopeInvalidV1) {
		t.Fatalf("owner cap plus one = %v", err)
	}
}

func TestStructuredMappingRejectsOverlappingKernelAuthorityV1(t *testing.T) {
	digest := structuredTestDigestV1(1)
	_, err := NewStructuredConcurrencyRuntimeV1(StructuredConcurrencyConfigV1{
		MappingBase:           0x100000,
		RuntimeRootGeneration: 1,
		RuntimeDomainHandle:   1,
		AllocatorAuthority:    1,
		KernelBindingBase:     0x101000,
		DeadlineServiceBase:   0x5000000,
		ActorRuntimeDigest:    digest,
		KernelLayoutDigest:    digest,
		MemoryProviderDigest:  digest,
		TransferPlanDigest:    digest,
	})
	if !errors.Is(err, ErrStructuredScopeInvalidV1) {
		t.Fatalf("overlapping mapping = %v", err)
	}
}

func TestTaskScopeTaskOwnedRootUsesForeignReceiptsWithoutForeignListWriteV1(
	t *testing.T,
) {
	runtime := newStructuredRuntimeForTestV1(t)
	bindStructuredTestOwnerV1(t, runtime)
	parent := openStructuredTestRootV1(t, runtime)
	taskGeneration := admitStructuredTestTaskV1(t, runtime, parent, 1, false)
	if err := runtime.BindOwnerV1(
		1,
		taskGeneration,
		ActorScopeOwnerTaskV1,
	); err != nil {
		t.Fatal(err)
	}
	beforeParentChildren := runtime.scopeRows[0][0].DirectScopeCount
	ownedRoot, err := runtime.OpenTaskOwnedRootV1(
		1,
		taskGeneration,
		0,
		[16]byte{1},
	)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := runtime.ScopeSnapshotV1(ownedRoot, taskGeneration)
	if err != nil || snapshot.Depth != 3 || ownedRoot.OwnerMajorOrdinalPlusOne != 33 ||
		runtime.scopeRows[0][0].DirectScopeCount != beforeParentChildren ||
		runtime.owners[1].RootHeadLocalPlusOne != 1 {
		t.Fatalf("Task-owned root = %+v, %v", snapshot, err)
	}
	if err := runtime.BeginScopeCloseV1(ownedRoot, taskGeneration, 0); err != nil {
		t.Fatal(err)
	}
	if err := runtime.RecycleScopeV1(ownedRoot, taskGeneration); err != nil {
		t.Fatal(err)
	}
	if err := runtime.UnbindOwnerV1(1, taskGeneration); err != nil {
		t.Fatal(err)
	}
}

func newStructuredRuntimeForTestV1(t *testing.T) *StructuredConcurrencyRuntimeV1 {
	t.Helper()
	digest := func(value byte) [32]byte {
		var result [32]byte
		for index := range result {
			result[index] = value
		}
		return result
	}
	runtime, err := NewStructuredConcurrencyRuntimeV1(StructuredConcurrencyConfigV1{
		MappingBase:           0x100000,
		RuntimeRootGeneration: 9,
		RuntimeDomainHandle:   17,
		AllocatorAuthority:    19,
		KernelBindingBase:     0x4000000,
		DeadlineServiceBase:   0x4300000,
		ActorRuntimeDigest:    digest(1),
		KernelLayoutDigest:    digest(2),
		MemoryProviderDigest:  digest(3),
		TransferPlanDigest:    digest(4),
	})
	if err != nil {
		t.Fatal(err)
	}
	if unsafe.Sizeof(StructuredScopeMappingImageV1{}) !=
		TaskScopeStructuredMappingBytesV1 {
		t.Fatal("structured mapping image size changed")
	}
	return runtime
}

func bindStructuredTestOwnerV1(
	t *testing.T,
	runtime *StructuredConcurrencyRuntimeV1,
) {
	t.Helper()
	if err := runtime.BindOwnerV1(
		0,
		structuredTestOwnerGenerationV1,
		ActorScopeOwnerActorV1,
	); err != nil {
		t.Fatal(err)
	}
}

func openStructuredTestRootV1(
	t *testing.T,
	runtime *StructuredConcurrencyRuntimeV1,
) ScopeRefV1 {
	t.Helper()
	ref, err := runtime.OpenScopeV1(TaskScopeOpenRequestV1{
		OwnerOrdinal:    0,
		OwnerGeneration: structuredTestOwnerGenerationV1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return ref
}

func closeAndRecycleStructuredTestScopeV1(
	t *testing.T,
	runtime *StructuredConcurrencyRuntimeV1,
	ref ScopeRefV1,
) {
	t.Helper()
	if err := runtime.BeginScopeCloseV1(
		ref,
		structuredTestOwnerGenerationV1,
		0,
	); err != nil {
		t.Fatal(err)
	}
	if err := runtime.RecycleScopeV1(ref, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
}
