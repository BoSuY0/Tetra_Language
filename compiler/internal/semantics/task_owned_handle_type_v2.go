package semantics

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/runtimeabi"
)

const TaskOwnedSliceHandleTypeV2 = "TaskOwnedResultV2<[]u8>"

// EnsureTaskOwnedHandleTypeV2 constructs only the successor capability type.
// It is not registered in the predecessor type parser or resource classifier.
// Those source hooks must accompany the complete owner/entry/birth proof.
func EnsureTaskOwnedHandleTypeV2(
	result string, types map[string]*TypeInfo, explicitV2 bool,
) (string, *TypeInfo, error) {
	if !explicitV2 {
		return "", nil, fmt.Errorf(
			"task owned result v2 requires explicit --memory-runtime-v2 on linux-x64")
	}
	if _, err := runtimeabi.BuildTaskOwnedEntryABIV2(result); err != nil {
		return "", nil, err
	}
	if types == nil {
		return "", nil, fmt.Errorf("task owned result v2: type table is absent")
	}
	want := &TypeInfo{
		Name: TaskOwnedSliceHandleTypeV2, Kind: TypeOpaque, Public: true, SlotCount: 2,
		RuntimeOwned: true, Opaque: true, CompilerOwned: true, Affine: true,
		HiddenLifetimeParams: 1, ScopeSubordinate: true,
		PhantomArgs: []string{result}, InvariantArgs: []string{result},
	}
	if existing, ok := types[want.Name]; ok {
		if !reflect.DeepEqual(existing, want) {
			return "", nil, fmt.Errorf("task owned result v2: affine successor handle type was substituted")
		}
		return want.Name, existing, nil
	}
	types[want.Name] = want
	return want.Name, want, nil
}

// IsTaskOwnedHandleTypeV2 is the narrow future resource-classifier hook.
// A type's two words must never pass through the legacy task.i32 operations.
func IsTaskOwnedHandleTypeV2(name string) bool {
	return name == TaskOwnedSliceHandleTypeV2
}
