package driver

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestActorStatusRunningSurvivesYieldBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func status_code(status: actor.status) -> Int:
    match status:
    case actor.status.running:
        return 2
    case actor.status.ready:
        return 1
    case actor.status.blocked:
        return 3
    case actor.status.waiting:
        return 5
    case actor.status.dead:
        return 11
    case actor.status.starting:
        return 0
    case actor.status.sleeping:
        return 4
    case actor.status.stopping:
        return 6
    case actor.status.exited_normal:
        return 7
    case actor.status.exited_error:
        return 8
    case actor.status.canceled:
        return 9
    case actor.status.restarting:
        return 10

func main() -> Int
uses actors, runtime:
    let before: Int = status_code(core.actor_status(core.self()))
    if before != 2:
        return 20 + before
    let _yielded: Int = core.yield()
    let after: Int = status_code(core.actor_status(core.self()))
    if after != 2:
        return 40 + after
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want current actor to observe running before and after yield", exitCode)
	}
}

func TestActorStatusStartingBeforeFirstDispatchBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func status_code(status: actor.status) -> Int:
    match status:
    case actor.status.starting:
        return 0
    case actor.status.ready:
        return 1
    case actor.status.running:
        return 2
    case actor.status.blocked:
        return 3
    case actor.status.sleeping:
        return 4
    case actor.status.waiting:
        return 5
    case actor.status.stopping:
        return 6
    case actor.status.exited_normal:
        return 7
    case actor.status.exited_error:
        return 8
    case actor.status.canceled:
        return 9
    case actor.status.restarting:
        return 10
    case actor.status.dead:
        return 11

func done() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("done")
    let initial: Int = status_code(core.actor_status(peer))
    if initial != 0:
        return 20 + initial
    let _yielded: Int = core.yield()
    let after: Int = status_code(core.actor_status(peer))
    if after != 7:
        return 40 + after
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, DeterministicClock: true},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want spawned actor to start as starting then exit normally", exitCode)
	}
}

func TestActorStatusStoppingAfterActorStopBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func status_code(status: actor.status) -> Int:
    match status:
    case actor.status.starting:
        return 0
    case actor.status.ready:
        return 1
    case actor.status.running:
        return 2
    case actor.status.blocked:
        return 3
    case actor.status.sleeping:
        return 4
    case actor.status.waiting:
        return 5
    case actor.status.stopping:
        return 6
    case actor.status.exited_normal:
        return 7
    case actor.status.exited_error:
        return 8
    case actor.status.canceled:
        return 9
    case actor.status.restarting:
        return 10
    case actor.status.dead:
        return 11

func target() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("target")
    let reason: actor.exit_reason = core.actor_exit_reason(peer)
    let requested: Int = core.actor_stop(peer, reason)
    if requested != 0:
        return 10 + requested
    let stopping: Int = status_code(core.actor_status(peer))
    if stopping != 6:
        return 20 + stopping
    let _yielded: Int = core.yield()
    let after: Int = status_code(core.actor_status(peer))
    if after != 7:
        return 40 + after
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, DeterministicClock: true},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want actor_stop to expose stopping then finalize normal exit", exitCode)
	}
}

func TestActorStatusCanceledAfterTaskGroupCancelBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func status_code(status: actor.status) -> Int:
    match status:
    case actor.status.starting:
        return 0
    case actor.status.ready:
        return 1
    case actor.status.running:
        return 2
    case actor.status.blocked:
        return 3
    case actor.status.sleeping:
        return 4
    case actor.status.waiting:
        return 5
    case actor.status.stopping:
        return 6
    case actor.status.exited_normal:
        return 7
    case actor.status.exited_error:
        return 8
    case actor.status.canceled:
        return 9
    case actor.status.restarting:
        return 10
    case actor.status.dead:
        return 11

func worker() -> Int
uses actors, runtime:
    let group: task.group = core.task_group_current()
    let _canceled: task.group = core.task_group_cancel(group)
    return status_code(core.actor_status(core.self()))

func main() -> Int
uses actors, runtime:
    var group: task.group = core.task_group_open()
    let task: task.i32 = core.task_spawn_group_i32(group, "worker")
    let result: task.result_i32 = core.task_join_result_i32(task)
    let _closed: Int = core.task_group_close(group)
    if result.error != 0:
        return 20 + result.error
    if result.value != 9:
        return 40 + result.value
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want task-group cancellation to expose actor.status.canceled", exitCode)
	}
}

func TestActorMonitorRefsAreUniqueAndDemonitorableBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func idle() -> Int:
    return 0

func main() -> Int
uses actors:
    let peer: actor = core.spawn("idle")
    let first: actor.monitor = core.actor_monitor(peer)
    let second: actor.monitor = core.actor_monitor(peer)
    if first == second:
        return 20
    let removed_first: Int = core.actor_demonitor(first)
    if removed_first != 0:
        return 30
    let removed_second: Int = core.actor_demonitor(second)
    if removed_second != 0:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want unique monitor refs and successful demonitor cleanup", exitCode)
	}
}

func TestActorLinkPropagatesAbnormalExitBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func waits_then_fails() -> Int
uses actors:
    let _wake: Int = core.recv()
    return 9

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("waits_then_fails")
    let linked: Int = core.actor_link(peer)
    if linked != 0:
        return 20 + linked
    let wake: Int = core.send(peer, 1)
    if wake != 1:
        return 30
    let _settle: Int = core.sleep_ms(5)
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor_link smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 9 {
		t.Fatalf("exit code = %d, want linked abnormal exit to propagate reason 9", exitCode)
	}
}

func TestActorMonitorDeliversExactIdentityAfterExitAndStop(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	src := `
func finish() -> Int:
    return 17

func wait_for_stop() -> Int
uses actors:
    return core.recv()

func main() -> Int
uses actors, io, runtime:
    let exited = core.spawn("finish")
    let _waited = core.actor_wait(exited)
    let _already_done = core.actor_stop(exited, 59)
    let late_monitor = core.actor_monitor(exited)
    let down = core.actor_recv_system_until(core.deadline_ms(500))
    if down.status != 0 || down.kind != 2:
        return 1
    if down.monitor != late_monitor:
        return 2
    if down.subject != exited:
        return 8
    if down.reason_code != 17:
        return 9
    let stopped = core.spawn("wait_for_stop")
    if stopped == exited || stopped == core.self():
        return 3
    let active_monitor = core.actor_monitor(stopped)
    if core.actor_stop(stopped, 23) != 0:
        return 4
    let stop_down = core.actor_recv_system_until(core.deadline_ms(500))
    if stop_down.status != 0 || stop_down.kind != 2:
        return 5
    if stop_down.monitor != active_monitor || stop_down.subject != stopped:
        return 6
    if stop_down.reason_code != 23 || core.actor_recv_system_poll().status != 1:
        return 7
    return 0
`
	for _, workers := range []int{1, 2} {
		t.Run(fmt.Sprintf("%d_workers", workers), func(t *testing.T) {
			stdout, exit, timedOut := buildAndRunWithOptionsTimeout(t, src, BuildOptions{
				Runtime: RuntimeBuiltin, ActorWorkers: workers,
			}, 4*time.Second)
			if timedOut || exit != 0 || stdout != "" {
				t.Fatalf("monitor delivery: exit=%d timeout=%t output=%q", exit, timedOut, stdout)
			}
		})
	}
}

func TestTrappedActorReceivesExitAndCanReuseLinkCredit(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	src := `
func worker() -> Int
uses actors:
    return core.recv()

func main() -> Int
uses actors, io, runtime:
    let _trapped = core.actor_set_trap_exit(1)
    var iteration = 0
    while iteration < 20:
        let peer = core.spawn("worker")
        let mode = iteration % 3
        if mode == 2:
            let _wake_late = core.send(peer, 0)
            let _terminal = core.actor_wait(peer)
        if core.actor_link(peer) != 0:
            return 1
        var reason = 0
        if mode == 0:
            let _sent = core.send(peer, 0)
        if mode == 1:
            reason = 23
            if core.actor_stop(peer, reason) != 0:
                return 2
        let event = core.actor_recv_system_until(core.deadline_ms(500))
        if event.status != 0 || event.kind != 1:
            return 3
        if event.subject != peer || event.reason_code != reason:
            return 4
        iteration = iteration + 1
    if core.actor_recv_system_poll().status != 1:
        return 5
    return 0
`
	for _, workers := range []int{1, 2} {
		t.Run(fmt.Sprintf("%d_workers", workers), func(t *testing.T) {
			stdout, exit, timedOut := buildAndRunWithOptionsTimeout(t, src, BuildOptions{
				Runtime: RuntimeBuiltin, ActorWorkers: workers,
			}, 5*time.Second)
			if timedOut || exit != 0 || stdout != "" {
				t.Fatalf("trapped exit delivery: exit=%d timeout=%t output=%q", exit, timedOut, stdout)
			}
		})
	}
}

func TestActorUnlinkStopsAbnormalExitPropagationBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func waits_then_fails() -> Int
uses actors:
    let _wake: Int = core.recv()
    return 9

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("waits_then_fails")
    let linked: Int = core.actor_link(peer)
    if linked != 0:
        return 20 + linked
    let unlinked: Int = core.actor_unlink(peer)
    if unlinked != 0:
        return 40 + unlinked
    let wake: Int = core.send(peer, 1)
    if wake != 1:
        return 60
    let _settle: Int = core.sleep_ms(5)
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor_unlink smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want actor_unlink to remove abnormal exit propagation", exitCode)
	}
}

func TestActorFailureNonzeroExitBecomesDoneWithoutRestartBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Signal:
    case item(Int)

func fails_after_notify() -> Int
uses actors:
    let _sent: Int = core.send(core.sender(), 21)
    return 9

func notifier() -> Int
uses actors:
    let _sent: Int = core.send(core.sender(), 33)
    return 0

func main() -> Int
uses actors, runtime:
    let failed: actor = core.spawn("fails_after_notify")
    let first: actor.recv_result_i32 = core.recv_until(core.deadline_ms(5))
    if first.error != 0:
        return 10 + first.error
    if first.value != 21:
        return 20 + first.value

    let _settle: Int = core.sleep_ms(5)
    let sent: Int = core.send(failed, 1)
    if sent != -4:
        return 40
    let tagged: Int = core.send_msg(failed, 2, 7)
    if tagged != -4:
        return 50
    let typed: Int = core.send_typed(failed, Signal.item(3))
    if typed != -4:
        return 60

    let _notifier: actor = core.spawn("notifier")
    let wake: actor.recv_result_i32 = core.recv_until(core.deadline_ms(5))
    if wake.error != 0:
        return 70 + wake.error
    if wake.value != 33:
        return 80 + wake.value

    let extra: actor.recv_result_i32 = core.recv_until(core.deadline_ms(1))
    if extra.error != 2:
        return 90 + extra.error
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			("exit code = %d, want nonzero actor exit to become done " +
				"without restart while scheduler keeps running"),
			exitCode,
		)
	}
}

func TestActorLifecycleReceivesPendingMessageFromDoneSenderBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func worker() -> Int
uses actors:
    let _sent: Int = core.send(core.sender(), 42)
    return 0

func main() -> Int
uses actors, runtime:
    let _peer: actor = core.spawn("worker")
    let _sleep: Int = core.sleep_ms(1)
    let msg: Int = core.recv()
    if msg != 42:
        return 20 + msg
    let reply_to_done: Int = core.send(core.sender(), 7)
    if reply_to_done != -4:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			("exit code = %d, want pending message from done sender to " +
				"remain receivable with done reply rejected"),
			exitCode,
		)
	}
}

func TestActorLifecycleDoneActorWithPendingMailboxDoesNotStallBlockedActorsBuildAndRun(
	t *testing.T,
) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func exits_without_receiving() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(2)
    return 0

func blocked_forever() -> Int
uses actors:
    let _msg: Int = core.recv()
    return 0

func notifier() -> Int
uses actors:
    let _sent: Int = core.send(core.sender(), 33)
    return 0

func main() -> Int
uses actors, runtime:
    let done_with_pending: actor = core.spawn("exits_without_receiving")
    let queued: Int = core.send(done_with_pending, 11)
    if queued != 11:
        return 10
    let _blocked: actor = core.spawn("blocked_forever")
    let _notifier: actor = core.spawn("notifier")
    let msg: Int = core.recv()
    if msg != 33:
        return 20 + msg
    let _sleep: Int = core.sleep_ms(3)
    let after_done: Int = core.send(done_with_pending, 12)
    if after_done != -4:
        return 60
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			("exit code = %d, want done actor with pending mailbox not to " +
				"stall blocked actors and later sends to return -4"),
			exitCode,
		)
	}
}

func TestActorLifecycleDoneActorDrainsPendingMailboxIntoMessagePoolBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MAILBOX_CAPACITY: i32 = 256
val THIRD_ACTOR_LIVE_MESSAGES: i32 = 170

func exits_without_receiving() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(2)
    return 0

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors, runtime:
    let done_with_pending: actor = core.spawn("exits_without_receiving")
    var queued: Int = 0
    while queued < MAILBOX_CAPACITY:
        let ack: Int = core.send(done_with_pending, queued)
        if ack != queued:
            return 10
        queued = queued + 1

    let _settle_done: Int = core.sleep_ms(5)
    let done_send: Int = core.send(done_with_pending, 900)
    if done_send != -4:
        return 20

    let peer_a: actor = core.spawn("sleeper")
    let peer_b: actor = core.spawn("sleeper")
    let peer_c: actor = core.spawn("sleeper")

    var sent_a: Int = 0
    while sent_a < MAILBOX_CAPACITY:
        let ack_a: Int = core.send(peer_a, sent_a)
        if ack_a != sent_a:
            return 30
        sent_a = sent_a + 1

    var sent_b: Int = 0
    while sent_b < MAILBOX_CAPACITY:
        let ack_b: Int = core.send(peer_b, sent_b)
        if ack_b != sent_b:
            return 40
        sent_b = sent_b + 1

    var sent_c: Int = 0
    while sent_c < THIRD_ACTOR_LIVE_MESSAGES:
        let ack_c: Int = core.send(peer_c, sent_c)
        if ack_c != sent_c:
            return 50
        sent_c = sent_c + 1

    let overflow: Int = core.send(peer_c, 123)
    if overflow != -1:
        return 60
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxBytes: 65536, DeterministicClock: true},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			"exit code = %d, want done actor pending mailbox nodes reclaimed into message pool",
			exitCode,
		)
	}
}

func TestActorLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val TOTAL_LIFETIME_SPAWNS: i32 = 10001

func done() -> Int:
    return 0

func main() -> Int
uses actors:
    var spawned: Int = 0
    while spawned < TOTAL_LIFETIME_SPAWNS:
        let peer: actor = core.spawn("done")
        let _waited: actor.wait_result = core.actor_wait(peer)
        let done_send: Int = core.send(peer, spawned)
        if done_send == -3:
            return 20
        if done_send != -4:
            return 30
        spawned = spawned + 1
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		5*time.Second,
	)
	if timedOut {
		t.Fatalf("program timed out; actor lifetime spawn soak should stay under the concurrent cap")
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			"exit code = %d, want more than 10000 lifetime spawns under the concurrent cap",
			exitCode,
		)
	}
}

func TestTaskLifetimeSpawnsExceedTenThousandUnderConcurrentCapBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val TOTAL_TASK_LIFETIME_SPAWNS: i32 = 10001

func worker() -> Int:
    return 1

func main() -> Int
uses runtime:
    var spawned: Int = 0
    var total: Int = 0
    while spawned < TOTAL_TASK_LIFETIME_SPAWNS:
        let task: task.i32 = core.task_spawn_i32("worker")
        let result: task.result_i32 = core.task_join_result_i32(task)
        if result.error != 0:
            return 20 + result.error
        total = total + result.value
        spawned = spawned + 1
    if total != TOTAL_TASK_LIFETIME_SPAWNS:
        return 40
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		5*time.Second,
	)
	if timedOut {
		t.Fatalf("program timed out; joined task lifetime spawn soak should stay under the concurrent cap")
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			"exit code = %d, want more than 10000 joined task lifetime spawns under the concurrent cap",
			exitCode,
		)
	}
}

func TestActorRejectedSendsDoNotConsumeMessagePool(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Signal:
    case item(Int)

val MAILBOX_CAPACITY: i32 = 256
val THIRD_ACTOR_LIVE_MESSAGES: i32 = 170
val SLEEPERS_AFTER_DONE_REUSE: i32 = 124

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func done() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let peer_a: actor = core.spawn("sleeper")
    let peer_b: actor = core.spawn("sleeper")
    let peer_c: actor = core.spawn("sleeper")
    var peer_sent: Int = 0
    while peer_sent < MAILBOX_CAPACITY:
        let ack: Int = core.send(peer_a, peer_sent)
        if ack != peer_sent:
            return 10
        peer_sent = peer_sent + 1

    let full: Int = core.send(peer_a, 777)
    if full != -2:
        return 20

    let finished: actor = core.spawn("done")
    let _sleep_done: Int = core.sleep_ms(1)
    let done_send: Int = core.send(finished, 1)
    if done_send != -4:
        return 30

    var spawned: Int = 0
    while spawned < SLEEPERS_AFTER_DONE_REUSE:
        let _actor: actor = core.spawn("sleeper")
        spawned = spawned + 1
    let failed: actor = core.spawn("sleeper")
    let invalid: Int = core.send(failed, 1)
    if invalid != -3:
        return 40

    var sent_b: Int = 0
    while sent_b < MAILBOX_CAPACITY:
        let ack_b: Int = core.send(peer_b, sent_b)
        if ack_b != sent_b:
            return 50
        sent_b = sent_b + 1

    var sent_c: Int = 0
    while sent_c < THIRD_ACTOR_LIVE_MESSAGES:
        let ack_c: Int = core.send(peer_c, sent_c)
        if ack_c != sent_c:
            return 60
        sent_c = sent_c + 1

    let overflow: Int = core.send(peer_c, 123)
    if overflow != -1:
        return 70
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{
			Runtime: RuntimeBuiltin, ActorLimit: 128, ActorMailboxDepth: 256,
			ActorMailboxBytes: 65536, DeterministicClock: true,
		},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			"exit code = %d, want rejected sends to leave message pool budget unchanged",
			exitCode,
		)
	}
}

func TestActorRuntimeCapacityLimitsDocumented(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "docs", "spec", "runtime", "actors.md"))
	if err != nil {
		t.Fatalf("read actors spec: %v", err)
	}
	doc := strings.Join(strings.Fields(string(raw)), " ")
	for _, want := range []string{
		"## Runtime Capacity Limits",
		"`maxActors = 128`",
		"127 child actors",
		"`--actor-limit`",
		"4,096 messages per actor",
		"`--actor-mailbox-depth`",
		"full mailbox",
		"`-2`",
		"backpressure is recoverable when the receiver drains messages",
		"does not enqueue a partial typed payload",
		"64 KiB",
		"682",
		"single-slot",
		"checked failure",
		"`-1`",
		"does not enqueue an",
		"overflow message",
		"Drained message nodes are reclaimed",
		"invalid actor handle",
		"`-3`",
		"done actor",
		"`-4`",
		"Waited reclaimable actor slots reset stored",
		"initial stack frames when a stack is retained",
		"more than 10,000 lifetime spawns",
		"nonzero actor entry returns become the same user-visible `done`",
		"public `lib.core.actors` lifecycle wrapper surface is present",
		"not supervision, restart",
		"missing-node/node_down is status/failure evidence only",
		"`node_down`",
		"does not imply automatic retry, reconnect, restart,",
		"supervision, or delivery retry",
		"## Lifecycle Matrix",
		"`ready`",
		"`blocked`",
		"`sleeping`",
		"`waiting`",
		"`done`",
		"message already queued in another actor's mailbox remains receivable after the",
		"sender is done",
		"Pending mailbox entries are drained into the runtime message-pool free list when the actor reaches",
		"`done`; they are not delivered after completion",
		"not a shutdown API",
		"bounded link/unlink",
		"monitor/demonitor",
		"cleanup, and trap-exit toggling",
		"local lifecycle wrappers now exist",
		"Task join, timed join, poll, and typed task join observers",
		"`reclaimable` target actor slots as terminal result states",
		"Successful `core.task_join_i32(task)`, `core.task_join_result_i32(task)`",
		"mark the target actor slot `reclaimable`",
		"`core.task_poll_i32(task)`",
		"non-consuming: it treats",
		"`core.task_group_close(group)` treats joined",
		"reclaimable task actors as terminal",
		"more than 10,000 sequential task lifetimes",
		"supervision, restart, remote lifecycle completion",
		"8 state slots",
		"rejects programs that require more than 8 actor-state slots before lowering",
	} {
		if !strings.Contains(doc, want) {
			t.Fatalf("actors spec missing capacity-limit text %q", want)
		}
	}
}
