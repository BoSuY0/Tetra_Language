package buildruntime_test

import (
	"testing"

	"tetra_language/compiler/codegen/backend/linux_x86"
	"tetra_language/compiler/runtime/buildruntime"
	selfhostrt "tetra_language/runtime/selfhost"
)

func TestBuildEmbeddedSelfHostRuntimeObject(t *testing.T) {
	const target = "linux-x86"
	src, filename, err := selfhostrt.CompatibilityTime(target)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	obj, err := buildruntime.BuildEmbeddedSelfHostRuntimeObject(
		target, src, filename, linux_x86.CodegenObjectLinuxX86WithDataPrefix,
	)
	if err != nil {
		t.Fatalf("BuildEmbeddedSelfHostRuntimeObject error = %v", err)
	}
	if obj.Target != "linux-x86" || obj.Module != "__selfhostrt" {
		t.Fatalf(
			"runtime object identity = (%q, %q), want linux-x86/__selfhostrt",
			obj.Target,
			obj.Module,
		)
	}
	if len(obj.Code) == 0 {
		t.Fatal("the clock runtime object has no native code")
	}
}
