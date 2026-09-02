package actorsrt

import (
	"errors"
	"testing"
	"unsafe"

	actorsrtmodel "tetra_language/compiler/internal/actorsrt/model"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestTaskScopeCampaignSelectedArchitectureV1(t *testing.T) {
	report, err := actorsrtmodel.ExploreTaskScopeV1()
	if err != nil || !report.FixedPoint || report.TerminalCount == 0 {
		t.Fatalf("structured campaign = %+v, %v", report, err)
	}
	if uint64(unsafe.Sizeof(StructuredScopeMappingImageV1{})) !=
		TaskScopeStructuredMappingBytesV1 ||
		KernelScopeOperationBindingMappingBytesV1 !=
			actorsrtmodel.BindingMappingBytesV1 ||
		KernelDeadlineServiceBytesV1 != actorsrtmodel.DeadlineServiceBytesV1 ||
		TaskScopeOwnerCountV1 != actorsrtmodel.OwnerCountV1 ||
		TaskScopeRowCountV1 != actorsrtmodel.ScopeRowsV1 {
		t.Fatal("campaign topology does not match generated physical authority")
	}
	if report.MaxPendingEvents != 1 || report.MaxResultClaims != 1 ||
		report.MaxInflightIO != 1 {
		t.Fatalf("campaign authority bounds = %+v", report)
	}
}

func TestTaskScopeCampaignRejectsMappingSubstitutionV1(t *testing.T) {
	config := structuredCampaignConfigV1()
	config.KernelBindingBase = config.MappingBase
	if _, err := NewStructuredConcurrencyRuntimeV1(config); !errors.Is(
		err,
		ErrStructuredScopeInvalidV1,
	) {
		t.Fatalf("overlapping Kernel binding mapping = %v", err)
	}
	config = structuredCampaignConfigV1()
	config.DeadlineServiceBase = config.MappingBase
	if _, err := NewStructuredConcurrencyRuntimeV1(config); !errors.Is(
		err,
		ErrStructuredScopeInvalidV1,
	) {
		t.Fatalf("overlapping deadline mapping = %v", err)
	}
}

func structuredCampaignConfigV1() StructuredConcurrencyConfigV1 {
	return StructuredConcurrencyConfigV1{
		MappingBase:           0x100000,
		RuntimeRootGeneration: 9,
		RuntimeDomainHandle:   17,
		AllocatorAuthority:    19,
		KernelBindingBase:     0x4000000,
		DeadlineServiceBase:   0x4300000,
		ActorRuntimeDigest:    structuredTestDigestV1(1),
		KernelLayoutDigest:    structuredTestDigestV1(2),
		MemoryProviderDigest:  structuredTestDigestV1(3),
		TransferPlanDigest:    structuredTestDigestV1(4),
	}
}

func TestRetiredShutdownDrainsStructuredKernelAuthoritiesV1(t *testing.T) {
	scopes, kernel, root := newStructuredKernelRuntimeForTestV1(t)
	if err := kernel.BindDeadlineOwnerV1(0, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
	descriptor := runtimeabi.EncodeKernelHandleV1(1, 1)
	binding, err := kernel.SubmitScopeIOV1(TaskScopeIORequestV1{
		Scope:                   root,
		OwnerGeneration:         structuredTestOwnerGenerationV1,
		ExpectedCompletionEpoch: 0,
		DescriptorKind:          TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle:        descriptor,
		OperationCookie:         1,
		PinnedBytes:             1,
		SubmitStatus:            TaskScopeKernelSubmitOKV1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := kernel.PublishKernelScopeIOCompletionV1(TaskScopeIOCompletionV1{
		DescriptorKind:   TaskScopeKernelDescriptorReactorV1,
		DescriptorHandle: descriptor,
		OperationCookie:  1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.ConsumeScopeIOCompletionV1(
		binding,
		structuredTestOwnerGenerationV1,
	); err != nil {
		t.Fatal(err)
	}
	if err := kernel.UnbindDeadlineOwnerV1(
		0,
		structuredTestOwnerGenerationV1,
	); err != nil {
		t.Fatal(err)
	}
	quiescent, err := kernel.OwnerKernelQuiescentV1(
		0,
		structuredTestOwnerGenerationV1,
	)
	if err != nil || !quiescent {
		t.Fatalf("Kernel owner quiescence = %v, %v", quiescent, err)
	}
	closeAndRecycleStructuredTestScopeV1(t, scopes, root)
	if err := scopes.UnbindOwnerV1(0, structuredTestOwnerGenerationV1); err != nil {
		t.Fatal(err)
	}
	state, _, valid := decodeTaskScopeOwnerControlV1(scopes.owners[0].Control.Load())
	if !valid || state != ActorScopeOwnerEmptyV1 {
		t.Fatalf("shutdown owner state = %d, %v", state, valid)
	}
}
