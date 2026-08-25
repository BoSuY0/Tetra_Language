package tasks

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

type StructuredScopeRefV1 struct {
	RowPlusOne     uint32
	ReservedZero   uint32
	FullGeneration uint64
}

func (ref StructuredScopeRefV1) IsRootSentinel() bool {
	return ref.RowPlusOne == 0 && ref.ReservedZero == 0 && ref.FullGeneration == 0
}

type StructuredScopeLowerRequestV1 struct {
	Operation      semantics.StructuredScopeOperationV1
	Parent         StructuredScopeRefV1
	HasParent      bool
	UsesCurrentTLS bool
	ExitPath       releasederive.StructuredScopeExitPathV1
	ArgumentSlots  int
	ReturnSlots    int
}

type StructuredScopeLowerPlanV1 struct {
	RuntimeSymbol   string
	Parent          StructuredScopeRefV1
	Instruction     ir.IRInstr
	Cleanup         releasederive.StructuredScopeCleanupPlanV1
	SourceAPIDigest string
	PhysicalDigest  string
}

var structuredScopeRuntimeSymbolsV1 = map[semantics.StructuredScopeOperationV1]string{
	semantics.StructuredScopeOpenV1:       "__tetra_task_scope_open_root_v1",
	semantics.StructuredScopeOpenUntilV1:  "__tetra_task_scope_open_root_until_v1",
	semantics.StructuredScopeOpenChildV1:  "__tetra_task_scope_open_child_v1",
	semantics.StructuredScopeCancelV1:     "__tetra_task_scope_cancel_v1",
	semantics.StructuredScopeCheckpointV1: "__tetra_task_scope_checkpoint_v1",
	semantics.StructuredScopeFinishV1:     "__tetra_task_scope_finish_v1",
	semantics.StructuredScopeSpawnV1:      "__tetra_task_spawn_payload_scoped_v1",
	semantics.StructuredScopeJoinV1:       "__tetra_task_join_scoped_v1",
	semantics.StructuredScopeJoinUntilV1:  "__tetra_task_join_until_scoped_v1",
	semantics.StructuredScopePollV1:       "__tetra_task_poll_scoped_v1",
	semantics.StructuredScopeTaskCancelV1: "__tetra_task_cancel_scoped_v1",
	semantics.StructuredScopeTaskDropV1:   "__tetra_task_drop_scoped_v1",
}

func LowerStructuredScopeV1(
	request StructuredScopeLowerRequestV1,
) (StructuredScopeLowerPlanV1, error) {
	if request.UsesCurrentTLS {
		return StructuredScopeLowerPlanV1{}, fmt.Errorf(
			"structured scope lowering: ambient current-scope TLS is forbidden",
		)
	}
	symbol := structuredScopeRuntimeSymbolsV1[request.Operation]
	if symbol == "" {
		return StructuredScopeLowerPlanV1{}, fmt.Errorf(
			"structured scope lowering: unsupported operation %q",
			request.Operation,
		)
	}
	if request.ArgumentSlots < 0 || request.ReturnSlots < 0 {
		return StructuredScopeLowerPlanV1{}, fmt.Errorf(
			"structured scope lowering: negative call shape",
		)
	}
	rootOpen := request.Operation == semantics.StructuredScopeOpenV1 ||
		request.Operation == semantics.StructuredScopeOpenUntilV1
	if rootOpen {
		if request.HasParent || !request.Parent.IsRootSentinel() {
			return StructuredScopeLowerPlanV1{}, fmt.Errorf(
				"structured scope lowering: root open requires the all-zero parent sentinel",
			)
		}
	} else if request.Operation == semantics.StructuredScopeOpenChildV1 {
		if !request.HasParent || request.Parent.IsRootSentinel() ||
			request.Parent.ReservedZero != 0 {
			return StructuredScopeLowerPlanV1{}, fmt.Errorf(
				"structured scope lowering: child open requires the statically enclosing parent",
			)
		}
	}
	cleanup, err := releasederive.DeriveStructuredScopeCleanupV1(request.ExitPath)
	if err != nil {
		return StructuredScopeLowerPlanV1{}, err
	}
	requirements := ir.IRRequirementStructuredScopeV1
	if request.Operation == semantics.StructuredScopeJoinV1 ||
		request.Operation == semantics.StructuredScopeJoinUntilV1 ||
		request.Operation == semantics.StructuredScopePollV1 ||
		request.Operation == semantics.StructuredScopeTaskCancelV1 {
		requirements |= ir.IRRequirementTaskResultV1
	}
	instruction := ir.IRInstr{
		Kind: ir.IRCall, Name: symbol,
		ArgSlots: request.ArgumentSlots, RetSlots: request.ReturnSlots,
		RequirementUses: requirements,
	}
	return StructuredScopeLowerPlanV1{
		RuntimeSymbol:   symbol,
		Parent:          request.Parent,
		Instruction:     instruction,
		Cleanup:         cleanup,
		SourceAPIDigest: semantics.StructuredScopeSourceAPIDigestV1,
		PhysicalDigest:  physicalabi.StructuredScopeObjectContractDigestV1,
	}, nil
}

func ValidateStructuredScopeP24OwnerReturnV1(
	header physicalabi.StructuredScopeAcquireHeaderV1,
	input physicalabi.StructuredScopeTaskHandleV1,
) error {
	return physicalabi.ValidateStructuredScopeP24V1(header, input)
}
