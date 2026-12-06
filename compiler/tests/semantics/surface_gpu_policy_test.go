package compiler_test

import "testing"

func TestSurfaceGPUPolicyIsLazyBoundedAndFallsBackWithoutSemanticDowngrade(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface_gpu as gpu

func main() -> Int:
    var policy: gpu.GpuPolicy = gpu.policy(1024)
    if gpu.gpu_active(policy) || policy.state != gpu.state_cpu():
        return 1
    if gpu.observe_frame(policy, 0, 0, 0, 9000, 1000) != gpu.status_ok() || policy.state != gpu.state_cpu():
        return 2
    if gpu.observe_frame(policy, 1, 0, 0, 9000, 1000) != gpu.status_ok() || gpu.observe_frame(policy, 1, 1, 0, 9000, 1000) != gpu.status_ok() || policy.state != gpu.state_cpu():
        return 3
    if gpu.observe_frame(policy, 1, 1, 1, 9000, 1000) != gpu.status_ok() || policy.state != gpu.state_probe_pending():
        return 4
    if gpu.begin_backend(policy, gpu.backend_vulkan()) != gpu.status_ok() || gpu.commit_backend_ready(policy, gpu.backend_vulkan(), 1) != gpu.status_ok() || !gpu.gpu_active(policy):
        return 5
    if gpu.promote_layers(policy, 4, 768) != gpu.status_ok() || gpu.promote_layers(policy, 2, 300) != gpu.status_budget():
        return 6
    if gpu.device_lost(policy, 77) != gpu.status_ok() || gpu.gpu_active(policy) || policy.cache_bytes != 0 || policy.promoted_layers != 0:
        return 7
    if gpu.fallback_cpu(policy) != gpu.status_ok() || policy.state != gpu.state_cpu() || policy.diagnostic != 77:
        return 8
    if gpu.observe_frame(policy, 1, 0, 0, 1000, 950) != gpu.status_ok() || policy.state != gpu.state_cpu():
        return 9
    var unmeasured: gpu.GpuPolicy = gpu.policy(1024)
    if gpu.observe_frame(unmeasured, 1, 0, 0, 9000, 0) != gpu.status_ok() || gpu.observe_frame(unmeasured, 1, 0, 0, 9000, 0) != gpu.status_ok() || gpu.observe_frame(unmeasured, 1, 0, 0, 9000, 0) != gpu.status_ok() || unmeasured.state != gpu.state_probe_pending():
        return 10
    var overflow: gpu.GpuPolicy = gpu.policy(1024)
    if gpu.observe_frame(overflow, 1, 0, 0, 2147483647, 2147483647) != gpu.status_ok() || gpu.observe_frame(overflow, 1, 0, 0, 2147483647, 2147483647) != gpu.status_ok() || gpu.observe_frame(overflow, 1, 0, 0, 2147483647, 2147483647) != gpu.status_ok() || overflow.state != gpu.state_cpu():
        return 11
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface GPU policy mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
