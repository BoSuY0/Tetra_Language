package driver

import (
	"runtime"
	"testing"
	"time"
)

func TestActorStateDescriptorAcceptsMoreThanEightTypedSlots(t *testing.T) {
	t.Parallel()
	requireCheckFileOK(t, `
actor Slots:
    var s0: Int = 1
    var s1: Int = 2
    var s2: Int = 3
    var s3: Int = 4
    var s4: Int = 5
    var s5: Int = 6
    var s6: Int = 7
    var s7: Int = 8
    var s8: Int = 9
    func run() -> Int
    uses actors:
        return s8

func main() -> Int
uses actors, runtime:
    let _peer: actor = core.spawn("Slots.run")
    return 0
`)
}

func TestActorStateSlotLimitAllowsEightSlots(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
actor Slots:
    var s0: Int = 1
    var s1: Int = 2
    var s2: Int = 3
    var s3: Int = 4
    var s4: Int = 5
    var s5: Int = 6
    var s6: Int = 7
    var s7: Int = 8
    func run() -> Int
    uses actors:
        let total: Int = s0 + s1 + s2 + s3 + s4 + s5 + s6 + s7
        let _sent: Int = core.send(core.sender(), total)
        return 0

func main() -> Int
uses actors:
    let _peer: actor = core.spawn("Slots.run")
    return core.recv()
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 36 {
		t.Fatalf("exit code = %d, want eight actor state slots to sum to 36", exitCode)
	}
}

func TestActorMessagePoolBudgetAtDocumentedCapacityBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MESSAGE_POOL_SAFE_MESSAGES: i32 = 682
val MAILBOX_CAPACITY: i32 = 256

func main() -> Int
uses actors:
    let me: actor = core.self()
    var sent: Int = 0
    var drift: Int = 0
    while sent < MESSAGE_POOL_SAFE_MESSAGES:
        var batch: Int = 0
        while batch < MAILBOX_CAPACITY && sent < MESSAGE_POOL_SAFE_MESSAGES:
            let ack: Int = core.send(me, sent)
            if ack != sent:
                return 10
            sent = sent + 1
            batch = batch + 1

        var received: Int = 0
        while received < batch:
            let msg: Int = core.recv()
            drift = drift + (msg - ((sent - batch) + received))
            received = received + 1

    if drift != 0:
        return 31
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxBytes: 65536, DeterministicClock: true},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want documented message pool budget smoke to complete", exitCode)
	}
}

func TestActorMessagePoolExhaustionReturnsCheckedFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MAILBOX_CAPACITY: i32 = 256
val THIRD_ACTOR_LIVE_MESSAGES: i32 = 170

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors:
    let peer_a: actor = core.spawn("sleeper")
    let peer_b: actor = core.spawn("sleeper")
    let peer_c: actor = core.spawn("sleeper")

    var sent_a: Int = 0
    while sent_a < MAILBOX_CAPACITY:
        let ack_a: Int = core.send(peer_a, sent_a)
        if ack_a != sent_a:
            return 10
        sent_a = sent_a + 1

    var sent_b: Int = 0
    while sent_b < MAILBOX_CAPACITY:
        let ack_b: Int = core.send(peer_b, sent_b)
        if ack_b != sent_b:
            return 20
        sent_b = sent_b + 1

    var sent_c: Int = 0
    while sent_c < THIRD_ACTOR_LIVE_MESSAGES:
        let ack_c: Int = core.send(peer_c, sent_c)
        if ack_c != sent_c:
            return 30
        sent_c = sent_c + 1

    let overflow: Int = core.send(peer_c, 123)
    if overflow != -1:
        return 40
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
			"exit code = %d, want checked message pool exhaustion without corrupting mailbox",
			exitCode,
		)
	}
}

func TestActorMessagePoolReclaimsDrainedMessagesBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val TOTAL_MESSAGES: i32 = 1000
val MAILBOX_CAPACITY: i32 = 256

func main() -> Int
uses actors:
    let me: actor = core.self()
    var sent: Int = 0
    var drift: Int = 0
    while sent < TOTAL_MESSAGES:
        var batch: Int = 0
        while batch < MAILBOX_CAPACITY && sent < TOTAL_MESSAGES:
            let ack: Int = core.send(me, sent)
            if ack == -1:
                return 21
            if ack == -2:
                return 22
            if ack != sent:
                return 23
            sent = sent + 1
            batch = batch + 1

        var received: Int = 0
        while received < batch:
            let msg: actor.recv_result_i32 = core.recv_poll()
            if msg.error != 0:
                return 30 + msg.error
            drift = drift + (msg.value - ((sent - batch) + received))
            received = received + 1

    if drift != 0:
        return 40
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
			"exit code = %d, want drained message nodes to be reusable beyond the old bump-only pool budget",
			exitCode,
		)
	}
}

func TestActorTypedMessagePoolReclaimsDrainedMessagesBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Telemetry:
    case sample(Int, Int, Int)
    case reset

val TOTAL_MESSAGES: i32 = 1000
val MAILBOX_CAPACITY: i32 = 256

func main() -> Int
uses actors:
    let me: actor = core.self()
    var sent: Int = 0
    var drift: Int = 0
    while sent < TOTAL_MESSAGES:
        var batch: Int = 0
        while batch < MAILBOX_CAPACITY && sent < TOTAL_MESSAGES:
            let ack: Int = core.send_typed(me, Telemetry.sample(sent, sent + 1, sent + 2))
            if ack == -1:
                return 21
            if ack == -2:
                return 22
            if ack != 0:
                return 23
            sent = sent + 1
            batch = batch + 1

        var received: Int = 0
        while received < batch:
            let msg: Telemetry = core.recv_typed<Telemetry>()
            match msg:
            case Telemetry.sample(a, b, c):
                let expected: Int = (sent - batch) + received
                drift = drift + (a - expected)
                drift = drift + (b - (expected + 1))
                drift = drift + (c - (expected + 2))
            case Telemetry.reset:
                return 30
            received = received + 1

    if drift != 0:
        return 40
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
			("exit code = %d, want drained typed message nodes and " +
				"payload slots to be reusable beyond the old bump-only pool " +
				"budget"),
			exitCode,
		)
	}
}

func TestActorMessagePoolExhaustionCoversTaggedMessages(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MAILBOX_CAPACITY: i32 = 256
val THIRD_ACTOR_LIVE_MESSAGES: i32 = 170

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors:
    let peer_a: actor = core.spawn("sleeper")
    let peer_b: actor = core.spawn("sleeper")
    let peer_c: actor = core.spawn("sleeper")

    var sent_a: Int = 0
    while sent_a < MAILBOX_CAPACITY:
        let ack_a: Int = core.send_msg(peer_a, sent_a, 7)
        if ack_a != sent_a:
            return 10
        sent_a = sent_a + 1

    var sent_b: Int = 0
    while sent_b < MAILBOX_CAPACITY:
        let ack_b: Int = core.send_msg(peer_b, sent_b, 7)
        if ack_b != sent_b:
            return 20
        sent_b = sent_b + 1

    var sent_c: Int = 0
    while sent_c < THIRD_ACTOR_LIVE_MESSAGES:
        let ack_c: Int = core.send_msg(peer_c, sent_c, 7)
        if ack_c != sent_c:
            return 30
        sent_c = sent_c + 1

    let overflow: Int = core.send_msg(peer_c, 123, 8)
    if overflow != -1:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxBytes: 65536, DeterministicClock: true},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked tagged message pool exhaustion", exitCode)
	}
}

func TestActorMessagePoolExhaustionCoversTypedMessages(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Telemetry:
    case item(Int)

val MAILBOX_CAPACITY: i32 = 256
val THIRD_ACTOR_LIVE_MESSAGES: i32 = 170

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors:
    let peer_a: actor = core.spawn("sleeper")
    let peer_b: actor = core.spawn("sleeper")
    let peer_c: actor = core.spawn("sleeper")

    var sent_a: Int = 0
    while sent_a < MAILBOX_CAPACITY:
        let ack_a: Int = core.send_typed(peer_a, Telemetry.item(sent_a))
        if ack_a != 0:
            return 10
        sent_a = sent_a + 1

    var sent_b: Int = 0
    while sent_b < MAILBOX_CAPACITY:
        let ack_b: Int = core.send_typed(peer_b, Telemetry.item(sent_b))
        if ack_b != 0:
            return 20
        sent_b = sent_b + 1

    var sent_c: Int = 0
    while sent_c < THIRD_ACTOR_LIVE_MESSAGES:
        let ack_c: Int = core.send_typed(peer_c, Telemetry.item(sent_c))
        if ack_c != 0:
            return 30
        sent_c = sent_c + 1

    let overflow: Int = core.send_typed(peer_c, Telemetry.item(123))
    if overflow != -1:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxBytes: 65536, DeterministicClock: true},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked typed message pool exhaustion", exitCode)
	}
}

func TestActorMailboxFullReturnsCheckedBackpressure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MAILBOX_CAPACITY: i32 = 384

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors:
    let peer: actor = core.spawn("sleeper")
    var sent: Int = 0
    while sent < MAILBOX_CAPACITY:
        let ack: Int = core.send(peer, sent)
        if ack != sent:
            return 10
        sent = sent + 1

    let full: Int = core.send(peer, 777)
    if full != -2:
        return 20
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxDepth: 384, ActorWorkers: 1},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked mailbox backpressure", exitCode)
	}
}

func TestActorMailboxBackpressureRecoversAfterSelfDrainBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MAILBOX_CAPACITY: i32 = 384

func main() -> Int
uses actors:
    let me: actor = core.self()
    var sent: Int = 0
    while sent < MAILBOX_CAPACITY:
        let ack: Int = core.send(me, sent)
        if ack != sent:
            return 10
        sent = sent + 1

    let full: Int = core.send(me, 900)
    if full != -2:
        return 20

    var received: Int = 0
    var drift: Int = 0
    while received < MAILBOX_CAPACITY:
        let msg: actor.recv_result_i32 = core.recv_poll()
        if msg.error != 0:
            return 30 + msg.error
        if msg.value == 900:
            return 40
        drift = drift + (msg.value - received)
        received = received + 1

    if drift != 0:
        return 50

    let retry: Int = core.send(me, 777)
    if retry != 777:
        return 60
    let after: actor.recv_result_i32 = core.recv_poll()
    if after.error != 0:
        return 70 + after.error
    if after.value != 777:
        return 80
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxDepth: 384},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want i32 mailbox backpressure to recover after drain", exitCode)
	}
}

func TestActorTaggedMailboxBackpressureRecoversAfterSelfDrainBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
val MAILBOX_CAPACITY: i32 = 384

func main() -> Int
uses actors:
    let me: actor = core.self()
    var sent: Int = 0
    while sent < MAILBOX_CAPACITY:
        let ack: Int = core.send_msg(me, sent, 7)
        if ack != sent:
            return 10
        sent = sent + 1

    let full: Int = core.send_msg(me, 900, 99)
    if full != -2:
        return 20

    var received: Int = 0
    var drift: Int = 0
    while received < MAILBOX_CAPACITY:
        let msg: actor.msg = core.recv_msg()
        if msg.value == 900:
            return 30
        if msg.tag == 99:
            return 40
        if msg.tag != 7:
            return 50 + msg.tag
        drift = drift + (msg.value - received)
        received = received + 1

    if drift != 0:
        return 60

    let retry: Int = core.send_msg(me, 777, 9)
    if retry != 777:
        return 70
    let after: actor.msg = core.recv_msg()
    if after.value != 777:
        return 80
    if after.tag != 9:
        return 90 + after.tag
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxDepth: 384},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			("exit code = %d, want tagged mailbox backpressure to recover " +
				"after drain without enqueued overflow message"),
			exitCode,
		)
	}
}

func TestActorTypedMailboxBackpressureRecoversWithoutPartialPayloadBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Telemetry:
    case sample(Int, Int, Int)
    case poison(Int, Int, Int)

val MAILBOX_CAPACITY: i32 = 384

func main() -> Int
uses actors:
    let me: actor = core.self()
    var sent: Int = 0
    while sent < MAILBOX_CAPACITY:
        let ack: Int = core.send_typed(me, Telemetry.sample(sent, sent + 1, sent + 2))
        if ack != 0:
            return 10
        sent = sent + 1

    let full: Int = core.send_typed(me, Telemetry.poison(900, 901, 902))
    if full != -2:
        return 20

    var received: Int = 0
    var drift: Int = 0
    while received < MAILBOX_CAPACITY:
        let msg: Telemetry = core.recv_typed<Telemetry>()
        match msg:
        case Telemetry.sample(a, b, c):
            drift = drift + (a - received)
            drift = drift + (b - (received + 1))
            drift = drift + (c - (received + 2))
        case Telemetry.poison(a, b, c):
            return 30 + a + b + c
        received = received + 1

    if drift != 0:
        return 40

    let retry: Int = core.send_typed(me, Telemetry.sample(777, 778, 779))
    if retry != 0:
        return 50
    let after: Telemetry = core.recv_typed<Telemetry>()
    match after:
    case Telemetry.sample(a, b, c):
        if a != 777:
            return 60
        if b != 778:
            return 70
        if c != 779:
            return 80
    case Telemetry.poison(a, b, c):
        return 90 + a + b + c
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(
		t, src, BuildOptions{Runtime: RuntimeBuiltin, ActorMailboxDepth: 384},
	)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			("exit code = %d, want typed mailbox backpressure to recover " +
				"after drain without exposing failed payload"),
			exitCode,
		)
	}
}

func TestActorInvalidHandleSendReturnsCheckedFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Signal:
    case item(Int)

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors:
    var spawned: Int = 0
    while spawned < 127:
        let _peer: actor = core.spawn("sleeper")
        spawned = spawned + 1

    let failed: actor = core.spawn("sleeper")
    let sent: Int = core.send(failed, 1)
    if sent != -3:
        return 20
    let tagged: Int = core.send_msg(failed, 2, 7)
    if tagged != -3:
        return 30
    let typed: Int = core.send_typed(failed, Signal.item(3))
    if typed != -3:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{
		Runtime: RuntimeBuiltin, ActorLimit: 128, DeterministicClock: true,
	})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked invalid actor handle send-path failures", exitCode)
	}
}

func TestActorSendToDoneActorReturnsCheckedFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Signal:
    case item(Int)

func done() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("done")
    let _sleep: Int = core.sleep_ms(1)
    let sent: Int = core.send(peer, 1)
    if sent != -4:
        return 20
    let tagged: Int = core.send_msg(peer, 2, 7)
    if tagged != -4:
        return 30
    let typed: Int = core.send_typed(peer, Signal.item(3))
    if typed != -4:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked done actor send-path failures", exitCode)
	}
}

func TestActorSendToStoppingActorReturnsCheckedFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Signal:
    case item(Int)

func target() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("target")
    let reason: actor.exit_reason = core.actor_exit_reason(peer)
    let stopped: Int = core.actor_stop(peer, reason)
    if stopped != 0:
        return 10 + stopped
    let sent: Int = core.send(peer, 1)
    if sent != -4:
        return 20
    let tagged: Int = core.send_msg(peer, 2, 7)
    if tagged != -4:
        return 30
    let typed: Int = core.send_typed(peer, Signal.item(3))
    if typed != -4:
        return 40
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked stopping actor send-path failures", exitCode)
	}
}

func TestActorSendToCanceledActorReturnsCheckedFailure(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
enum Signal:
    case item(Int)

func parked() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func worker() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("parked")
    let current: task.group = core.task_group_current()
    let _canceled: task.group = core.task_group_cancel(current)
    let sent: Int = core.send(peer, 1)
    if sent != -4:
        return 20
    let tagged: Int = core.send_msg(peer, 2, 7)
    if tagged != -4:
        return 30
    let typed: Int = core.send_typed(peer, Signal.item(3))
    if typed != -4:
        return 40
    return 0

func main() -> Int
uses actors, runtime:
    var group: task.group = core.task_group_open()
    let task: task.i32 = core.task_spawn_group_i32(group, "worker")
    let result: task.result_i32 = core.task_join_result_i32(task)
    let _closed: Int = core.task_group_close(group)
    if result.error != 0:
        return 50 + result.error
    return result.value
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("program timed out; task_group_close should treat joined reclaimable task actors as done")
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want checked canceled actor send-path failures", exitCode)
	}
}

func TestActorSlotReuseInvalidatesStaleHandleBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func done() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let first: actor = core.spawn("done")
    let _first_settle: Int = core.sleep_ms(2)
    let _first_waited: actor.wait_result = core.actor_wait(first)
    let second: actor = core.spawn("done")
    let stale_send: Int = core.send(first, 1)
    if stale_send != -3:
        return 20
    let _second_settle: Int = core.sleep_ms(1)
    let done_send: Int = core.send(second, 2)
    if done_send != -4:
        return 30
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want stale reused actor handle rejected", exitCode)
	}
}

func TestActorDoneSlotsRequireWaitBeforeReuseBuildAndRun(t *testing.T) {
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
    var spawned: Int = 0
    while spawned < 127:
        let _peer: actor = core.spawn("done")
        spawned = spawned + 1

    let _settle: Int = core.sleep_ms(5)
    let overflow: actor = core.spawn("done")
    let overflow_wait: actor.wait_result = core.actor_wait(overflow)
    let overflow_status: Int = status_code(overflow_wait.status)
    if overflow_status != 11:
        return 20 + overflow_status
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin, ActorLimit: 128, DeterministicClock: true},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor done-slot reclaimability smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf(
			"exit code = %d, want done-but-unwaited actor slots not reused before wait",
			exitCode,
		)
	}
}

func TestActorWaitBlocksUntilTargetDoneBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func slow_exit() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(5)
    return 7

func main() -> Int
uses actors:
    let peer: actor = core.spawn("slow_exit")
    let _waited: actor.wait_result = core.actor_wait(peer)
    let after_wait: Int = core.send(peer, 1)
    if after_wait != -4:
        return 20
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor_wait smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want actor_wait to return after target exits", exitCode)
	}
}

func TestActorWaitResultStatusUsesPublicLifecycleEnumBuildAndRun(t *testing.T) {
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

func fail() -> Int:
    return 9

func main() -> Int
uses actors:
    let normal: actor = core.spawn("done")
    let normal_result: actor.wait_result = core.actor_wait(normal)
    let normal_status: Int = status_code(normal_result.status)
    if normal_status != 7:
        return 20 + normal_status

    let failed: actor = core.spawn("fail")
    let failed_result: actor.wait_result = core.actor_wait(failed)
    let failed_status: Int = status_code(failed_result.status)
    if failed_status != 8:
        return 60 + failed_status
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor_wait result status smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want actor_wait result to expose public lifecycle statuses", exitCode)
	}
}

func TestActorWaitInvalidAndStaleRefsReturnDeadStatusBuildAndRun(t *testing.T) {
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

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func done() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    var spawned: Int = 0
    while spawned < 127:
        let _peer: actor = core.spawn("sleeper")
        spawned = spawned + 1

    let invalid: actor = core.spawn("sleeper")
    let invalid_wait: actor.wait_result = core.actor_wait(invalid)
    let invalid_status: Int = status_code(invalid_wait.status)
    if invalid_status != 11:
        return 20 + invalid_status

    let _advance: Int = core.sleep_ms(100)
    let first: actor = core.spawn("done")
    let _first_settle: Int = core.sleep_ms(2)
    let _first_waited: actor.wait_result = core.actor_wait(first)
    let _second: actor = core.spawn("done")
    let stale_wait: actor.wait_result = core.actor_wait(first)
    let stale_status: Int = status_code(stale_wait.status)
    if stale_status != 11:
        return 40 + stale_status
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin, ActorLimit: 128, DeterministicClock: true},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor_wait invalid/stale status smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want invalid and stale actor_wait results to expose dead status", exitCode)
	}
}

func TestLibCoreActorsLifecycleWrappersBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
module main

import lib.core.actors as actors

func slow() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(25)
    return 0

func done() -> Int:
    return 0

func fail() -> Int:
    return 9

func status_score(result: actors.StatusResult) -> Int:
    match result:
    case actors.StatusResult.ok(status):
        match status:
        case actors.ActorStatus.starting:
            return 0
        case actors.ActorStatus.ready:
            return 1
        case actors.ActorStatus.running:
            return 2
        case actors.ActorStatus.blocked:
            return 3
        case actors.ActorStatus.sleeping:
            return 4
        case actors.ActorStatus.waiting:
            return 5
        case actors.ActorStatus.stopping:
            return 6
        case actors.ActorStatus.exited_normal:
            return 7
        case actors.ActorStatus.exited_error(code):
            return 80 + code
        case actors.ActorStatus.canceled:
            return 9
        case actors.ActorStatus.restarting:
            return 10
        case actors.ActorStatus.dead:
            return 11
        case actors.ActorStatus.unknown(code):
            return 100 + code
    case actors.StatusResult.invalid:
        return 200
    case actors.StatusResult.stale:
        return 201
    case actors.StatusResult.node_down:
        return 202

func wait_score(result: actors.WaitResult) -> Int:
    match result:
    case actors.WaitResult.exited(reason):
        match reason:
        case actors.ExitReason.normal:
            return 0
        case actors.ExitReason.shutdown(code):
            return 10 + code
        case actors.ExitReason.error(code):
            return 20 + code
        case actors.ExitReason.canceled:
            return 30
        case actors.ExitReason.killed:
            return 40
        case actors.ExitReason.node_down(code):
            return 50 + code
        case actors.ExitReason.protocol_error(code):
            return 60 + code
        case actors.ExitReason.runtime_error(code):
            return 70 + code
        case actors.ExitReason.unknown(kind, code):
            return 80 + kind + code
    case actors.WaitResult.timeout:
        return 100
    case actors.WaitResult.canceled:
        return 101
    case actors.WaitResult.invalid:
        return 102
    case actors.WaitResult.stale:
        return 103
    case actors.WaitResult.node_down:
        return 104

func stop_score(result: actors.StopResult) -> Int:
    match result:
    case actors.StopResult.requested:
        return 0
    case actors.StopResult.already_exited(reason):
        return 10
    case actors.StopResult.invalid:
        return 20
    case actors.StopResult.stale:
        return 21
    case actors.StopResult.node_down:
        return 22

func link_score(result: actors.LinkResult) -> Int:
    match result:
    case actors.LinkResult.linked:
        return 0
    case actors.LinkResult.already_linked:
        return 1
    case actors.LinkResult.target_exited(reason):
        return 2
    case actors.LinkResult.resource_exhausted:
        return 3
    case actors.LinkResult.invalid:
        return 4
    case actors.LinkResult.stale:
        return 5
    case actors.LinkResult.node_down:
        return 6

func monitor_score(result: actors.MonitorResult) -> Int
uses actors:
    match result:
    case actors.MonitorResult.monitoring(reference):
        if actors.demonitor(reference, false):
            return 0
        return 40
    case actors.MonitorResult.target_already_exited(reference):
        if actors.demonitor(reference, false):
            return 1
        return 41
    case actors.MonitorResult.resource_exhausted:
        return 2
    case actors.MonitorResult.invalid:
        return 3
    case actors.MonitorResult.stale:
        return 4
    case actors.MonitorResult.node_down:
        return 5

func main() -> Int
uses actors, runtime:
    let self_status: Int = status_score(actors.status(core.self()))
    if self_status != 2:
        return 10 + self_status

    let normal: actor = core.spawn("done")
    let normal_wait: Int = wait_score(actors.wait(normal))
    if normal_wait != 0:
        return 40 + normal_wait

    let failed: actor = core.spawn("fail")
    let failed_wait: Int = wait_score(actors.wait(failed))
    if failed_wait != 29:
        return 80 + failed_wait

    let timed_peer: actor = core.spawn("slow")
    let timed_wait: Int = wait_score(actors.wait_until(timed_peer, core.deadline_ms(1)))
    if timed_wait != 100:
        return 120 + timed_wait
    let _timed_done: actors.WaitResult = actors.wait(timed_peer)

    let stoppable: actor = core.spawn("slow")
    let stopped: Int = stop_score(actors.stop(stoppable, actors.ExitReason.normal))
    if stopped != 0:
        return 160 + stopped

    let done_peer: actor = core.spawn("done")
    let _settle: Int = core.sleep_ms(3)
    let already_done: Int = stop_score(actors.stop(done_peer, actors.ExitReason.normal))
    if already_done != 10:
        return 200 + already_done

    let linked_peer: actor = core.spawn("slow")
    let linked: Int = link_score(actors.link(linked_peer))
    if linked != 0:
        return 220 + linked
    if !actors.unlink(linked_peer):
        return 230

    let monitored_peer: actor = core.spawn("slow")
    let monitored: Int = monitor_score(actors.monitor(monitored_peer))
    if monitored != 0:
        return 240 + monitored

    if !actors.set_trap_exit(true):
        return 250
    if !actors.set_trap_exit(false):
        return 251

    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{
			Runtime:            RuntimeBuiltin,
			DependencyRoots:    []ModuleRoot{{Root: projectRoot(t)}},
			DeterministicClock: true,
		},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("lib.core.actors lifecycle wrapper smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want lib.core.actors lifecycle wrappers to map current runtime results", exitCode)
	}
}

func TestLibCoreActorsStatusResultInvalidAndStaleBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
module main

import lib.core.actors as actors

func done() -> Int:
    return 0

func slow() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(200)
    return 0

func status_result_code(result: actors.StatusResult) -> Int:
    match result:
    case actors.StatusResult.ok(status):
        return 0
    case actors.StatusResult.invalid:
        return 1
    case actors.StatusResult.stale:
        return 2
    case actors.StatusResult.node_down:
        return 3

func main() -> Int
uses actors, runtime:
    let first: actor = core.spawn("done")
    let _first_waited: actors.WaitResult = actors.wait(first)
    let second: actor = core.spawn("done")
    let stale_status: Int = status_result_code(actors.status(first))
    if stale_status != 2:
        return 10 + stale_status
    let _second_waited: actors.WaitResult = actors.wait(second)

    var spawned: Int = 0
    while spawned < 127:
        let _peer: actor = core.spawn("slow")
        spawned = spawned + 1
    let invalid: actor = core.spawn("slow")
    let invalid_status: Int = status_result_code(actors.status(invalid))
    if invalid_status != 1:
        return 30 + invalid_status
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{
			Runtime:         RuntimeBuiltin,
			ActorLimit:      128,
			DependencyRoots: []ModuleRoot{{Root: projectRoot(t)}},
		},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("lib.core.actors status invalid/stale smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want StatusResult.invalid/stale from lib.core.actors.status", exitCode)
	}
}

func TestLibCoreActorsLifecycleWrappersInvalidAndStaleTaxonomyBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
module main

import lib.core.actors as actors

func done() -> Int:
    return 0

func slow() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(200)
    return 0

func stop_result_code(result: actors.StopResult) -> Int:
    match result:
    case actors.StopResult.requested:
        return 0
    case actors.StopResult.already_exited(reason):
        return 4
    case actors.StopResult.invalid:
        return 1
    case actors.StopResult.stale:
        return 2
    case actors.StopResult.node_down:
        return 3

func link_result_code(result: actors.LinkResult) -> Int:
    match result:
    case actors.LinkResult.linked:
        return 0
    case actors.LinkResult.already_linked:
        return 5
    case actors.LinkResult.target_exited(reason):
        return 4
    case actors.LinkResult.resource_exhausted:
        return 6
    case actors.LinkResult.invalid:
        return 1
    case actors.LinkResult.stale:
        return 2
    case actors.LinkResult.node_down:
        return 3

func monitor_result_code(result: actors.MonitorResult) -> Int
uses actors:
    match result:
    case actors.MonitorResult.monitoring(reference):
        let removed_live: Bool = actors.demonitor(reference, false)
        return 0
    case actors.MonitorResult.target_already_exited(reference):
        let removed_done: Bool = actors.demonitor(reference, false)
        return 4
    case actors.MonitorResult.resource_exhausted:
        return 6
    case actors.MonitorResult.invalid:
        return 1
    case actors.MonitorResult.stale:
        return 2
    case actors.MonitorResult.node_down:
        return 3

func main() -> Int
uses actors, runtime:
    let first: actor = core.spawn("done")
    let _first_waited: actors.WaitResult = actors.wait(first)
    let second: actor = core.spawn("done")

    let stale_stop: Int = stop_result_code(actors.stop(first, actors.ExitReason.normal))
    if stale_stop != 2:
        return 10 + stale_stop
    let stale_link: Int = link_result_code(actors.link(first))
    if stale_link != 2:
        return 20 + stale_link
    let stale_monitor: Int = monitor_result_code(actors.monitor(first))
    if stale_monitor != 2:
        return 30 + stale_monitor
    let _second_waited: actors.WaitResult = actors.wait(second)

    var spawned: Int = 0
    while spawned < 127:
        let _peer: actor = core.spawn("slow")
        spawned = spawned + 1
    let invalid: actor = core.spawn("slow")

    let invalid_stop: Int = stop_result_code(actors.stop(invalid, actors.ExitReason.normal))
    if invalid_stop != 1:
        return 40 + invalid_stop
    let invalid_link: Int = link_result_code(actors.link(invalid))
    if invalid_link != 1:
        return 50 + invalid_link
    let invalid_monitor: Int = monitor_result_code(actors.monitor(invalid))
    if invalid_monitor != 1:
        return 60 + invalid_monitor
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{
			Runtime:         RuntimeBuiltin,
			ActorLimit:      128,
			DependencyRoots: []ModuleRoot{{Root: projectRoot(t)}},
		},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("lib.core.actors lifecycle taxonomy smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want StopResult/LinkResult/MonitorResult invalid/stale taxonomy", exitCode)
	}
}

func TestLibCoreActorsWaitInvalidAndStaleTaxonomyBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
module main

import lib.core.actors as actors

func done() -> Int:
    return 0

func slow() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(200)
    return 0

func wait_result_code(result: actors.WaitResult) -> Int:
    match result:
    case actors.WaitResult.exited(reason):
        return 0
    case actors.WaitResult.timeout:
        return 4
    case actors.WaitResult.canceled:
        return 5
    case actors.WaitResult.invalid:
        return 1
    case actors.WaitResult.stale:
        return 2
    case actors.WaitResult.node_down:
        return 3

func main() -> Int
uses actors, runtime:
    let first: actor = core.spawn("done")
    let _first_waited: actors.WaitResult = actors.wait(first)
    let second: actor = core.spawn("done")

    let stale_wait: Int = wait_result_code(actors.wait(first))
    if stale_wait != 2:
        return 10 + stale_wait
    let stale_wait_until: Int = wait_result_code(actors.wait_until(first, 0))
    if stale_wait_until != 2:
        return 20 + stale_wait_until
    let _second_waited: actors.WaitResult = actors.wait(second)

    var spawned: Int = 0
    while spawned < 127:
        let _peer: actor = core.spawn("slow")
        spawned = spawned + 1
    let invalid: actor = core.spawn("slow")

    let invalid_wait: Int = wait_result_code(actors.wait(invalid))
    if invalid_wait != 1:
        return 30 + invalid_wait
    let invalid_wait_until: Int = wait_result_code(actors.wait_until(invalid, 0))
    if invalid_wait_until != 1:
        return 40 + invalid_wait_until
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{
			Runtime:         RuntimeBuiltin,
			ActorLimit:      128,
			DependencyRoots: []ModuleRoot{{Root: projectRoot(t)}},
		},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("lib.core.actors wait taxonomy smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want WaitResult invalid/stale taxonomy", exitCode)
	}
}

func TestActorWaitUntilTimesOutBeforeTargetDoneBuildAndRun(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}

	src := `
func slow_exit() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(10)
    return 7

func main() -> Int
uses actors, runtime:
    let peer: actor = core.spawn("slow_exit")
    let _early: actor.wait_result = core.actor_wait_until(peer, core.deadline_ms(3))
    let after_timeout: Int = core.time_now_ms()
    if after_timeout != 3:
        return 10 + after_timeout
    let still_alive_send: Int = core.send(peer, 1)
    if still_alive_send != 1:
        return 30
    let _final: actor.wait_result = core.actor_wait(peer)
    let done_send: Int = core.send(peer, 2)
    if done_send != -4:
        return 40
    return 0
`
	stdout, exitCode, timedOut := buildAndRunWithOptionsTimeout(
		t,
		src,
		BuildOptions{Runtime: RuntimeBuiltin, DeterministicClock: true},
		2*time.Second,
	)
	if timedOut {
		t.Fatalf("actor_wait_until smoke timed out; stdout=%q", stdout)
	}
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want actor_wait_until to time out before target exits", exitCode)
	}
}

func TestActorStatusEnumReadyAndExitedBuildAndRun(t *testing.T) {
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

func fail() -> Int:
    return 9

func main() -> Int
uses actors, runtime:
    let self_status: Int = status_code(core.actor_status(core.self()))
    if self_status != 2:
        return 20 + self_status
    let normal: actor = core.spawn("done")
    let failed: actor = core.spawn("fail")
    let _settle: Int = core.sleep_ms(2)
    let normal_status: Int = status_code(core.actor_status(normal))
    if normal_status != 7:
        return 40 + normal_status
    let failed_status: Int = status_code(core.actor_status(failed))
    if failed_status != 8:
        return 60 + failed_status
    return 0
`
	stdout, exitCode := buildAndRunWithOptions(t, src, BuildOptions{Runtime: RuntimeBuiltin})
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 0 {
		t.Fatalf("exit code = %d, want actor_status v1 enum mapping with running self", exitCode)
	}
}
