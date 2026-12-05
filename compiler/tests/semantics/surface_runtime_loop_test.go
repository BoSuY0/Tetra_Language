package compiler_test

import "testing"

func TestSurfaceRuntimeLoopDoesNoFrameWorkWhileIdle(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface_loop as loop

func main() -> Int:
    var runtime: loop.FrameScheduler = loop.scheduler_init()
    if !loop.scheduler_should_build(runtime) || loop.scheduler_should_wait(runtime):
        return 1
    if loop.scheduler_begin_frame(runtime) != loop.status_frame():
        return 2
    if loop.scheduler_commit_frame(runtime, true, true) != loop.status_ok():
        return 3
    if !loop.scheduler_should_wait(runtime) || loop.scheduler_should_build(runtime):
        return 4

    var elapsed_ms: Int = 0
    while elapsed_ms < 10000:
        if loop.scheduler_host_waited(runtime) != loop.status_ok():
            return 5
        elapsed_ms = elapsed_ms + 100
    if loop.scheduler_rebuild_count(runtime) != 1 || loop.scheduler_render_count(runtime) != 1 || loop.scheduler_present_count(runtime) != 1:
        return 6
    if loop.scheduler_frame_acquire_count(runtime) != 1 || loop.scheduler_wait_count(runtime) != 100:
        return 7

    if loop.scheduler_request_frame(runtime, loop.dirty_paint()) != loop.status_ok() || !loop.scheduler_should_build(runtime):
        return 8
    if loop.scheduler_begin_frame(runtime) != loop.status_frame() || loop.scheduler_abort_frame(runtime) != loop.status_ok():
        return 9
    if !loop.scheduler_should_build(runtime) || loop.scheduler_render_count(runtime) != 1 || loop.scheduler_present_count(runtime) != 1:
        return 10

    if loop.scheduler_begin_frame(runtime) != loop.status_frame() || loop.scheduler_commit_frame(runtime, true, false) != loop.status_ok():
        return 11
    if loop.scheduler_should_build(runtime) || !loop.scheduler_should_wait(runtime):
        return 12

    if loop.scheduler_start_animation(runtime) != loop.status_ok() || !loop.scheduler_should_build(runtime):
        return 13
    if loop.scheduler_begin_frame(runtime) != loop.status_frame() || loop.scheduler_commit_frame(runtime, true, true) != loop.status_ok():
        return 14
    if loop.scheduler_stop_animation(runtime) != loop.status_ok() || !loop.scheduler_should_wait(runtime):
        return 15
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("idle frame scheduler mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
