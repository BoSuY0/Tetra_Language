package compiler_test

import (
	"path/filepath"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestActorMailboxPreservesSenderAcrossSlotReuse(t *testing.T) {
	src := `
enum Packet:
    case marker(Int)

func worker() -> Int
uses actors:
    let command = core.recv()
    let parent = core.sender()
    if command != 0:
        return core.send(parent, command) - command
    if core.send(parent, 11) != 11 || core.send_msg(parent, 13, 2) != 13:
        return 1
    return core.send_typed(parent, Packet.marker(17))

func main() -> Int
uses actors, runtime:
    let first = core.spawn("worker")
    if core.send(first, 0) != 0:
        return 10
    let waited = core.actor_wait_until(first, core.deadline_ms(2000))
    match waited.status:
    case actor.status.exited_normal:
        if core.actor_reap(first) != 0:
            return 11
    case _:
        return 12
    // The two-slot table can start this actor only by reusing the first slot.
    let replacement = core.spawn("worker")
    if replacement == first || core.actor_status_raw(replacement).result != 0:
        return 13

    let plain = core.recv_until(core.deadline_ms(2000))
    if plain.error != 0 || plain.value != 11 || core.sender() != first:
        return 20
    let tagged = core.recv_msg_until(core.deadline_ms(2000))
    if tagged.error != 0 || tagged.value != 13 || tagged.tag != 2 || core.sender() != first:
        return 21
    match core.recv_typed<Packet>():
    case Packet.marker(value):
        if value != 17 || core.sender() != first:
            return 22

    if core.send(replacement, 23) != 23:
        return 30
    let reply = core.recv_until(core.deadline_ms(2000))
    if reply.error != 0 || reply.value != 23 || core.sender() != replacement:
        return 31
    return 0
`
	dir := t.TempDir()
	testkit.WriteFiles(t, dir, map[string]string{"main.tetra": src})
	input := filepath.Join(dir, "main.tetra")
	output := filepath.Join(dir, "actor-sender")
	options := compiler.BuildOptions{
		Runtime: compiler.RuntimeBuiltin, ActorLimit: 2, ActorWorkers: 2,
	}
	if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", options); err != nil {
		t.Fatalf("build actor sender snapshot: %v", err)
	}
	stdout, code := testkit.RunBinary(t, output)
	if code != 0 || stdout != "" {
		t.Fatalf("actor sender snapshot: exit %d, output %q", code, stdout)
	}
}
