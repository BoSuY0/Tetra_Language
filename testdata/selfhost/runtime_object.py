"""Exercise a real standalone Linux scheduler from the frozen reference.

Usage: python3 -B testdata/selfhost/runtime_object.py NATIVE SCRATCH PING_OBJECT
The optional reference test uses a v10 actorsrt.BuildLinuxX64(["main", "pong"])
object. It does not download, generate or install the provider.
"""

import hashlib
from pathlib import Path
import struct
import subprocess
import sys
import tempfile

from descriptors import exercise


PING_DIGEST = "73b98abeb397d17c4d4ff30998fa61e4ba843a6a4b5967938c6a3871e4e140d5"
PING = Path("examples/actors/actors_pingpong.tetra")

PAYLOADS = """
enum Mail:
    case flag(Bool)
    case pair(Int, Int)
    case long(i64)
    case empty

enum Failed:
    case stopped
    case small(Bool)
    case payload(Int, i64, Int, Int, Int)

func worker() -> Int throws Failed:
    throw Failed.payload(5, -901234567890i64, 7, 11, 19)

func main() -> Int uses actors, runtime:
    let peer = core.self()
    if core.send_typed(peer, Mail.pair(-13, 55)) != 0:
        return 1
    if core.send_typed(peer, Mail.long(-901234567890i64)) != 0:
        return 2
    if core.send_typed(peer, Mail.empty) != 0:
        return 3
    match core.recv_typed<Mail>():
    case Mail.pair(x, y):
        if x + y != 42:
            return 4
    case _:
        return 5
    match core.recv_typed<Mail>():
    case Mail.long(n):
        if n != -901234567890i64:
            return 6
    case _:
        return 7
    match core.recv_typed<Mail>():
    case Mail.empty:
        let task = core.task_spawn_i32_typed<Failed>("worker")
        return catch core.task_join_i32_typed<Failed>(task):
        case Failed.stopped:
            8
        case Failed.small(flag):
            9
        case Failed.payload(a, b, c, d, e):
            check(a + c + d + e, b)
    case _:
        return 10

func check(sum: Int, wide: i64) -> Int:
    if sum != 42 || wide != -901234567890i64:
        return 11
    return 0
"""


SURFACE = """
func main() -> Int
uses surface, mem, alloc, runtime:
    let screen = core.surface_open("probe", 2, 2)
    if screen < 0:
        return 1
    var pixels = core.make_u8(16)
    var event = core.make_i32(9)
    if core.surface_begin_frame(screen) != 0:
        return 2
    if core.surface_present_rgba(screen, pixels, 2, 2, 8) != 0:
        return 3
    if core.surface_poll_event_into(screen, event) != 9:
        return 4
    if event[0] != core.surface_poll_event_kind(screen):
        return 5
    if event[1] != core.surface_poll_event_x(screen):
        return 6
    if event[2] != core.surface_poll_event_y(screen):
        return 7
    if event[3] != core.surface_poll_event_button(screen):
        return 8
    let length = core.surface_poll_event_text_len(screen)
    if length != 2 || core.surface_poll_event_text_into(screen, pixels) != length:
        return 9
    if pixels[0] != 79 || pixels[1] != 75:
        return 10
    if core.surface_poll_composition_into(screen, event) != 4:
        return 11
    if core.surface_clipboard_write_text(screen, pixels) != 16:
        return 12
    if core.surface_clipboard_read_text_into(screen, pixels) != 3:
        return 13
    if core.surface_request_redraw(screen) != 0:
        return 14
    let before = core.surface_now_ms()
    if core.surface_now_ms() - before < 0:
        return 15
    return core.surface_close(screen)
"""


def named(data, label):
    key = struct.pack("<H", len(label)) + label.encode()
    assert data.count(key) == 1, label
    return data.index(key) + len(key)


def substitute(data, label):
    end = named(data, label)
    return data[:end - 1] + b"!" + data[end:]


def signature(data, label, argc, returns):
    start = named(data, label) + 5
    assert data[start:start + 9] == bytes(9)
    return data[:start] + struct.pack("<BII", 1, argc, returns) + data[start + 9:]


def verify(compiler, work, original):
    assert hashlib.sha256(original).hexdigest() == PING_DIGEST
    obj = work / "scheduler.tobj"
    messages = work / "messages.t4"
    messages.write_text(PAYLOADS)
    surface = work / "surface.t4"
    surface.write_text(SURFACE)
    erased = work / "erased.t4"
    contract = Path("testdata/selfhost/task_contract.t4").read_text()
    erased.write_text(contract.split("\n", 1)[1])
    count = 0

    def case(data, source, error="", status=0, level="-O3", flags=()):
        nonlocal count
        obj.write_bytes(data)
        binary = work / f"case-{count}"
        env = {"PATH": ""}
        cmd = [compiler, "build", level, *flags, "--runtime-object", obj, "-o", binary, source]
        built = subprocess.run(cmd, env=env, timeout=10, capture_output=True)
        assert built.returncode == int(bool(error)), (source, error, built)
        assert error.encode() in built.stderr, (source, error, built)
        assert binary.exists() == (not error)
        if not error:
            ran = subprocess.run([binary], env=env, timeout=5, capture_output=True)
            assert (ran.returncode, ran.stdout, ran.stderr) == (status, b"", b""), (source, ran)
        count += 1

    for mode in ("-O0", "-O3"):
        case(original, PING, level=mode)
        case(original, surface, level=mode)
        case(original, messages, level=mode)
        case(original, erased, status=70, level=mode)
        exercise(compiler, work, [mode, "--runtime-object", obj])
    actor = "__tetra_actor_spawn"
    for flag in ("workers", "limit", "mailbox-depth", "mailbox-bytes"):
        value = 4096 if flag == "mailbox-bytes" else 2
        case(original, PING, "actor limits require", flags=[f"--actor-{flag}={value}"])
    case(signature(original, actor, 1, 2), PING)
    case(signature(original, actor, 1, 1), PING, "signature mismatch")
    case(signature(original, "__tetra_task_join_typed_8", 8, 8), messages, "signature mismatch")
    case(original, Path("examples/cli/smoke/basic/hello.tetra"), "requires runtime usage")
    case(original, Path("testdata/selfhost/actor_mail.t4"), "trusted owning mailbox")
    case(original.replace(b"linux-x64", b"macos-x64"), PING, "target mismatch")
    case(original[:-1], PING, "invalid TOBJ extent")
    case(original + b"\0", PING, "trailing TOBJ bytes")
    case(substitute(original, "__tetra_actor_dispatch"), PING, "scheduler TOBJ relocation")
    groups = Path("examples/actors/tasks/task_group_lifecycle_smoke.tetra")
    for name, source in (
        ("entry", PING),
        ("actor_send_begin", PING),
        ("actor_recv_msg_until", PING),
        ("actor_recv_system_slot", Path("testdata/selfhost/actors.t4")),
        ("time_now_ms", Path("examples/actors/actor_sleep_pingpong.tetra")),
        ("task_group_open", groups),
        ("task_join_result_i32", groups),
        ("task_join_typed_8", messages),
        ("task_result_get", messages),
        ("net_read", work / "exchange.t4"),
        ("surface_present_rgba", surface),
        ("fs_exists", work / "exchange.t4"),
    ):
        key = "__tetra_" + name
        case(substitute(original, key), source, f"missing required symbol '{key}'")
    print(f"Runtime object: {count} cases and two descriptor exchanges passed")


if __name__ == "__main__":
    native, scratch, provider = sys.argv[1:]
    with tempfile.TemporaryDirectory(dir=scratch) as temp:
        verify(native, Path(temp).resolve(), Path(provider).read_bytes())
