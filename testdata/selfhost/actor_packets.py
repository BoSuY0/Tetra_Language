"""Exercise the native actor endpoints over the relay's local packet interface."""
from collections import Counter
from contextlib import ExitStack
import os
import select
import socket
import struct
import subprocess
import sys


FRAME = struct.Struct("<15I")
MAGIC = 0x52444154
EPOCH = {1: 13, 2: 24}


def typed_tag(name, ordinal):
    # Fingerprint the qualified type independently of the compiler. Two nodes
    # using only the ordinal could otherwise agree with each other by mistake.
    value = 2166136261
    for byte in name.encode():
        value = ((value ^ byte) * 16777619) & 0xFFFFFFFF
    return (value & 0x7FFFFF00) + ordinal


def membership(kind, source, target):
    sequence = int(kind == 2)
    return FRAME.pack(
        MAGIC, kind << 16 | 1, target << 16 | source, sequence, 1 << 16,
        0, 0, EPOCH[source], *([0] * 7),
    )


def launch(stack, program, node):
    server, child = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
    stack.enter_context(server)
    with child:
        fd = child.fileno()
        proc = stack.enter_context(subprocess.Popen(
            [sys.executable, "-B", __file__, "--child", str(fd), program],
            pass_fds=(fd,), stdout=subprocess.PIPE,
        ))
    stack.callback(proc.kill)
    server.sendall(membership(2, node, node))
    if not select.select([proc.stdout], [], [], 4)[0] or proc.stdout.readline() != b"ready\n":
        raise RuntimeError(f"node {node} did not start")
    return proc, server


def relay(programs):
    with ExitStack() as stack:
        processes, peers = {}, {}
        for node in (2, 1):
            processes[node], peers[node] = launch(stack, programs[node - 1], node)
        for node in peers:
            peers[node].sendall(membership(10, 3 - node, node))
        counts = Counter()
        while peers:
            ready = select.select(list(peers.values()), [], [], 6)[0]
            if not ready:
                raise RuntimeError("actor protocol stalled")
            for stream in ready:
                source = next(key for key, value in peers.items() if value == stream)
                dest = 3 - source
                data = stream.recv(FRAME.size + 1)
                if not data:
                    del peers[source]
                    status = processes[source].wait(timeout=2)
                    if status:
                        raise RuntimeError(f"node {source} exited with {status}")
                    if dest in peers:
                        peers[dest].sendall(membership(11, source, dest))
                    continue
                words = list(FRAME.unpack(data))
                kind = words[1] >> 16
                if words[0] != MAGIC or words[1] & 65535 != 1 or words[2] != dest << 16 | source:
                    raise ValueError("invalid actor packet")
                if kind == 7:
                    if words[5] != typed_tag("WireMessage", source - 1) or words[4] >> 16 != 1:
                        raise ValueError("wrong typed actor tag or payload width")
                    if any(words[8:]):
                        raise ValueError("nonzero inactive actor payload")
                if kind == 4:
                    words[8] = EPOCH[source]
                elif kind != 3:
                    if words[6] >> 16 != EPOCH[dest]:
                        raise ValueError("wrong destination epoch")
                    words[6] = EPOCH[source] << 16 | (words[6] & 65535)
                counts[kind] += 1
                peers[dest].sendall(FRAME.pack(*words))
        # No extra wire message for the rejected spawn or local record.
        expected = {3: 2, 4: 2, 5: 2, 6: 2, 7: 2, 12: 1, 14: 1}
        if counts != expected:
            raise ValueError(f"unexpected actor packet counts: {counts}")


if __name__ == "__main__":
    if sys.argv[1] == "--child":
        os.dup2(int(sys.argv[2]), 3, inheritable=True)
        os.execve(sys.argv[3], [sys.argv[3]], {"PATH": ""})
    relay(sys.argv[1:])
