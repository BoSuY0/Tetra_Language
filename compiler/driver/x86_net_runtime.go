package driver

import (
	"tetra_language/compiler/runtime/buildruntime"
)

func buildLinuxX86BasicNetRuntimeObject() *Object {
	return buildruntime.BuildLinuxX86BasicNetRuntimeObject()
}

func appendLinuxX86BasicNetRuntimeObject(rt *Object) error {
	return buildruntime.AppendLinuxX86BasicNetRuntimeObject(rt)
}
