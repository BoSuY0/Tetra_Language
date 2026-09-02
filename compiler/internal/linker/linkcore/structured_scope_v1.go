package linkcore

import (
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

var structuredScopeRuntimeSymbolsV1 = map[string]struct{}{
	"__tetra_task_scope_open_root_v1":        {},
	"__tetra_task_scope_open_root_until_v1":  {},
	"__tetra_task_scope_open_child_v1":       {},
	"__tetra_task_scope_open_child_until_v1": {},
	"__tetra_task_scope_cancel_v1":           {},
	"__tetra_task_scope_checkpoint_v1":       {},
	"__tetra_task_scope_finish_v1":           {},
	"__tetra_task_scope_unwind_v1":           {},
	"__tetra_task_spawn_payload_scoped_v1":   {},
	"__tetra_task_join_scoped_v1":            {},
	"__tetra_task_join_until_scoped_v1":      {},
	"__tetra_task_poll_scoped_v1":            {},
	"__tetra_task_cancel_scoped_v1":          {},
	"__tetra_task_checkpoint_current_v1":     {},
	"__tetra_task_drop_scoped_v1":            {},
}

// ValidateStructuredScopeObjectV1 rejects scoped call sites before code
// selection unless each call carries requirement bit 14 and its own reserved
// k26 relocation. Generic profile validation proves the full transitive rows.
func ValidateStructuredScopeObjectV1(obj *tobj.Object) error {
	if obj == nil {
		return fmt.Errorf("structured scope linker: nil object")
	}
	kind26Name := tobj.ObjectContractKindSymbolV1(
		tobj.ObjectContractActorStructuredScopeV1,
	)
	operationCount := 0
	kind26Count := 0
	for _, reloc := range obj.Relocs {
		if _, ok := structuredScopeRuntimeSymbolsV1[reloc.Name]; ok {
			operationCount++
		}
		if reloc.Name == kind26Name {
			if err := tobj.ValidateStructuredScopeContractRelocationV1(reloc); err != nil {
				return fmt.Errorf("structured scope linker: %w", err)
			}
			kind26Count++
		}
	}
	if operationCount == 0 && kind26Count == 0 {
		return nil
	}
	if obj.RequirementProfile == nil {
		return fmt.Errorf("structured scope linker: TOBJ v9 requirement profile is missing")
	}
	if err := tobj.ValidateStructuredScopeRequirementProfileV1(*obj.RequirementProfile); err != nil {
		return fmt.Errorf("structured scope linker: %w", err)
	}
	if operationCount == 0 {
		return fmt.Errorf("structured scope linker: orphan reserved k26 relocation")
	}
	if kind26Count != operationCount {
		return fmt.Errorf(
			"structured scope linker: %d scoped call(s) have %d reserved k26 relocation(s)",
			operationCount,
			kind26Count,
		)
	}
	return nil
}
