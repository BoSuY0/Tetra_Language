package driver

import (
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/sema/semantics"
)

func collectActorEntries(checked *semantics.CheckedProgram) (bool, []string, int, error) {
	return buildruntime.CollectActorEntries(checked)
}

func collectActorStateRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectActorStateRuntimeUsage(checked)
}

func collectActorStateRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectActorStateRuntimeUsagePosition(checked)
}

func collectActorRuntimeUsagePosition(checked *semantics.CheckedProgram) (bool, frontend.Position) {
	return buildruntime.CollectActorRuntimeUsagePosition(checked)
}

func collectActorSystemReceiveRuntimeUsagePosition(
	checked *semantics.CheckedProgram,
) (bool, frontend.Position) {
	return buildruntime.CollectActorSystemReceiveRuntimeUsagePosition(checked)
}

func collectTaskRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectTaskRuntimeUsage(checked)
}

func collectTaskRuntimeUsagePosition(checked *semantics.CheckedProgram) (bool, frontend.Position) {
	return buildruntime.CollectTaskRuntimeUsagePosition(checked)
}

func collectTaskGroupRuntimeUsage(checked *semantics.CheckedProgram) bool {
	return buildruntime.CollectTaskGroupRuntimeUsage(checked)
}

func collectTypedTaskRuntimeUsage(checked *semantics.CheckedProgram) (bool, int) {
	return buildruntime.CollectTypedTaskRuntimeUsage(checked)
}
