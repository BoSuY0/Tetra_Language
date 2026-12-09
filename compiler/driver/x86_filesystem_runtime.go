package driver

import (
	"tetra_language/compiler/runtime/buildruntime"
)

func buildLinuxX86FilesystemRuntimeObject() *Object {
	return buildruntime.BuildLinuxX86FilesystemRuntimeObject()
}

func appendLinuxX86FilesystemRuntimeObject(rt *Object) error {
	return buildruntime.AppendLinuxX86FilesystemRuntimeObject(rt)
}
