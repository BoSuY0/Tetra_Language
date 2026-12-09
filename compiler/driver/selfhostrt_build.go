package driver

import (
	"fmt"
	"tetra_language/compiler/driver/buildnative"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/actorsrt"
	"tetra_language/compiler/runtime/faultabi"
	selfhostrt "tetra_language/runtime/selfhost"
)

func buildEmbeddedSelfHostActorsRuntimeObject(
	native nativeBuildTarget,
) (*Object, error) {
	src, filename, err := selfhostrt.CompatibilityActors(native.triple)
	if err != nil {
		return nil, err
	}
	return buildnative.BuildCachedSelfHostRuntimeObject(native.selection, src, filename)
}

func buildEmbeddedSelfHostTimeRuntimeObject(
	native nativeBuildTarget,
) (*Object, error) {
	src, filename, err := selfhostrt.CompatibilityTime(native.triple)
	if err != nil {
		return nil, err
	}
	return buildnative.BuildCachedSelfHostRuntimeObject(native.selection, src, filename)
}

func buildEmbeddedActorSchedulerObject(native nativeBuildTarget, input []*Object) (*Object, error) {
	source, filename, err := selfhostrt.Scheduler(native.triple)
	if err != nil {
		return nil, err
	}
	scheduler, err := buildnative.BuildCachedSelfHostRuntimeObject(
		native.selection, source, filename,
	)
	if err != nil {
		return nil, err
	}
	if err := actorsrt.BindActorScheduler(scheduler, input, native.triple); err != nil {
		return nil, err
	}
	return scheduler, nil
}

func buildEmbeddedSurfaceV2RuntimeObject(
	native nativeBuildTarget,
) (*Object, error) {
	if native.triple != "linux-x64" {
		return nil, fmt.Errorf("Surface v2 trusted runtime not available for target %s", native.triple)
	}
	return buildnative.BuildCachedSelfHostRuntimeObject(
		native.selection,
		embeddedSurfaceV2LinuxX64,
		"<embedded selfhostrt surface_v2_linux_x64>",
	)
}

func buildEmbeddedFaultRuntime(native nativeBuildTarget) ([]*Object, error) {
	source, filename, err := selfhostrt.FaultReporter()
	if err != nil {
		return nil, err
	}
	reporter, err := buildnative.BuildCachedSelfHostRuntimeObject(
		native.selection, source, filename,
	)
	if err != nil {
		return nil, err
	}
	for i := range reporter.Relocs {
		ref := &reporter.Relocs[i]
		if ref.Kind == tobj.RelocCCallRel32 &&
			(ref.Name == faultabi.Index || ref.Name == faultabi.Origin || ref.Name == faultabi.Syscall) {
			ref.Kind = tobj.RelocCallRel32
		}
	}
	bridge, err := faultabi.Build()
	if err != nil {
		return nil, err
	}
	objects := []*Object{reporter, bridge}
	if err := finalizeCompilerGeneratedObjectsV9(objects, native.triple, 0); err != nil {
		return nil, err
	}
	for _, obj := range objects {
		if err := attestCompilerGeneratedNativeObject(native, obj); err != nil {
			return nil, err
		}
	}
	return objects, nil
}
