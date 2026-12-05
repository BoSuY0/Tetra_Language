package compiler_test

import "testing"

func TestSurfaceMotionSchedulerIsDeterministicInterruptibleAndReducedMotionAware(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface_motion as motion

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(motion.track_stride() * 4)
    var scheduler: motion.MotionScheduler = motion.scheduler(words, false)
    let key: motion.MotionKey = motion.key(4, 9)
    if motion.start(scheduler, key, 0, 160, 0, 640, motion.easing_linear()) != motion.status_ok() || motion.active_count(scheduler) != 1:
        return 1
    if motion.tick(scheduler, 80) != motion.status_ok():
        return 2
    let halfway: motion.MotionSample = motion.sample(scheduler, key)
    if halfway.status != motion.status_ok() || halfway.value != 320 || halfway.finished || halfway.generation != 1:
        return 3
    if motion.start(scheduler, key, 80, 80, 0, 1280, motion.easing_linear()) != motion.status_ok():
        return 4
    let interrupted: motion.MotionSample = motion.sample(scheduler, key)
    if interrupted.value != 320 || interrupted.generation != 2 || interrupted.finished:
        return 5
    if motion.tick(scheduler, 120) != motion.status_ok():
        return 6
    let retargeted: motion.MotionSample = motion.sample(scheduler, key)
    if retargeted.value != 800 || retargeted.generation != 2 || retargeted.finished:
        return 7
    if motion.tick(scheduler, 160) != motion.status_ok():
        return 8
    let completed: motion.MotionSample = motion.sample(scheduler, key)
    if completed.value != 1280 || !completed.finished || motion.active_count(scheduler) != 0:
        return 9
    if motion.tick(scheduler, 159) != motion.status_invalid():
        return 10
    let unchanged: motion.MotionSample = motion.sample(scheduler, key)
    if unchanged.value != 1280 || unchanged.generation != 2:
        return 11

    var reduced_words: []i32 = core.make_i32(motion.track_stride())
    var reduced: motion.MotionScheduler = motion.scheduler(reduced_words, true)
    if motion.start(reduced, key, 0, 240, 0, 999, motion.easing_linear()) != motion.status_ok():
        return 12
    let immediate: motion.MotionSample = motion.sample(reduced, key)
    if immediate.value != 999 || !immediate.finished || motion.active_count(reduced) != 0:
        return 13
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 motion scheduler mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceMotionSchedulerConsumesSceneMotionAndDrivesDirtyOnlyFrames(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_loop as loop
import lib.core.surface_motion as motion

func fixed(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), 100, 40,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(),
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(1024)
    var arena_bytes: []u8 = core.make_u8(16)
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 108)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed(layout_words))
    let motion_ref: scene.MotionRef = scene.draft_motion(arena, scene.motion_props(160, 40, motion.easing_linear(), 0, 0, 0, 64, 64, 0, 255))
    let node: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(7, 8), scene.ref_none(), scene.text_none(), scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), motion_ref, scene.asset_none(), 1, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(node) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    var track_words: []i32 = core.make_i32(motion.track_stride())
    var tracks: motion.MotionScheduler = motion.scheduler(track_words, false)
    var frames: loop.FrameScheduler = loop.scheduler_init()
    if loop.scheduler_begin_frame(frames) != loop.status_frame() || loop.scheduler_commit_frame(frames, true, true) != loop.status_ok():
        return 3
    if motion.start_scene(tracks, arena, node, 0, 0, 640) != motion.status_ok() || motion.sync_frame_scheduler(tracks, frames) != motion.status_ok():
        return 4
    if !loop.scheduler_should_build(frames) || loop.scheduler_begin_frame(frames) != loop.status_frame() || loop.scheduler_rebuild_count(frames) != 1:
        return 5
    if motion.tick(tracks, 20) != motion.status_ok():
        return 6
    let delayed: motion.MotionSample = motion.sample(tracks, motion.key(7, 8))
    if delayed.value != 0 || delayed.finished || loop.scheduler_commit_frame(frames, true, true) != loop.status_ok():
        return 7
    if motion.tick(tracks, 120) != motion.status_ok() || motion.sync_frame_scheduler(tracks, frames) != motion.status_ok():
        return 8
    let halfway: motion.MotionSample = motion.sample(tracks, motion.key(7, 8))
    if halfway.value != 320 || loop.scheduler_begin_frame(frames) != loop.status_frame() || loop.scheduler_rebuild_count(frames) != 1 || loop.scheduler_commit_frame(frames, true, true) != loop.status_ok():
        return 9
    if motion.tick(tracks, 200) != motion.status_ok() || motion.sync_frame_scheduler(tracks, frames) != motion.status_ok():
        return 10
    let done: motion.MotionSample = motion.sample(tracks, motion.key(7, 8))
    if !done.finished || done.value != 640 || !loop.scheduler_should_wait(frames):
        return 11
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 scene motion/frame scheduler integration mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
