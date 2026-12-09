package driver

import (
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/sema/semantics"
)

func buildActorDispatchFunc(entries []string, checked *semantics.CheckedProgram) (IRFunc, error) {
	return buildruntime.BuildActorDispatchFunc(entries, checked)
}

func buildActorMainEntryIDFunc(mainName string) (IRFunc, error) {
	return buildruntime.BuildActorMainEntryIDFunc(mainName)
}
