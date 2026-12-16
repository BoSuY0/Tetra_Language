"""Exercise Tetra descriptor and path calls on a private loopback connection."""
import socket
import subprocess
import sys
import tempfile
from pathlib import Path


EXCHANGE = r"""
func main() -> Int
uses capability, io, alloc, mem:
    unsafe:
        let cap: cap.io = core.cap_io()
        if !core.fs_exists(".", cap) || core.fs_exists("", cap):
            return 1
        if core.fs_exists(".\0suffix", cap) || core.fs_exists("LONG_PATH", cap):
            return 27
        let listener = core.net_socket_tcp4(cap)
        let client = core.net_socket_tcp4(cap)
        let queue = core.net_epoll_create(cap)
        if listener < 0 || client < 0 || queue < 0:
            return 2
        if core.net_set_nonblocking(listener, cap) != 0:
            return 3
        if core.net_set_reuseport(listener, cap) != 0:
            return 4
        if core.net_set_tcp_nodelay(client, cap) != 0:
            return 5
        if core.net_bind_tcp4_loopback(listener, PORT, cap) != 0:
            return 6
        if core.net_listen(listener, 1, cap) != 0:
            return 7
        if core.net_epoll_ctl_add_read_write(queue, listener, cap) != 0:
            return 8
        if core.net_epoll_ctl_mod_read(queue, listener, cap) != 0:
            return 9
        if core.net_epoll_wait_one(queue, 0, cap) != 0:
            return 10
        var short = core.make_i32(1)
        if core.net_epoll_wait_one_into(queue, short, 0, cap) != -1:
            return 11
        if core.net_connect_tcp4_loopback(client, PORT, cap) != 0:
            return 12
        var event = core.make_i32(2)
        if core.net_epoll_wait_one_into(queue, event, 1000, cap) != 1:
            return 13
        if event[0] != listener || (event[1] & 1) == 0:
            return 14
        let peer = core.net_accept4(listener, 0, cap)
        if peer < 0 || core.net_epoll_ctl_delete(queue, listener, cap) != 0:
            return 15
        if core.net_epoll_ctl_add_read(queue, peer, cap) != 0:
            return 16
        var bytes = core.make_u8(5)
        bytes[3] = 20
        bytes[4] = 22
        if core.net_write(client, bytes, -1, 2, cap) != -1:
            return 17
        if core.net_write(client, bytes, 3, 12, cap) != 2:
            return 18
        if core.net_epoll_wait_one(queue, 1000, cap) != peer:
            return 19
        if core.net_recv(peer, bytes, 1, 2, cap) != 2:
            return 20
        if bytes[1] != 20 || bytes[2] != 22:
            return 21
        if core.net_epoll_ctl_mod_read_write(queue, peer, cap) != 0:
            return 22
        if core.net_send(peer, bytes, 2, 1, cap) != 1:
            return 23
        if core.net_read(client, bytes, 0, 1, cap) != 1 || bytes[0] != 22:
            return 24
        if core.net_close(peer, cap) != 0 || core.net_close(client, cap) != 0:
            return 25
        if core.net_close(queue, cap) != 0 || core.net_close(listener, cap) != 0:
            return 26
    return 0
"""


def exercise(compiler, work, flags):
    with socket.socket() as reservation:
        reservation.bind(("127.0.0.1", 0))
        port = str(reservation.getsockname()[1])
        src = work / "exchange.t4"
        src.write_text(EXCHANGE.replace("PORT", port).replace("LONG_PATH", "a" * 4096))
        output = work / "exchange"
        env = {"PATH": ""}
        built = subprocess.run(
            [compiler, "build", *flags, src, "-o", output],
            env=env, timeout=10, capture_output=True,
        )
        assert built.returncode == 0, (flags, built.stdout, built.stderr)
    # Release the reservation only after the build. The listener, client and
    # accepted peer live in a single process and exchange a known byte pair.
    result = subprocess.run([output], cwd=work, env=env, timeout=6, capture_output=True)
    assert (result.returncode, result.stdout, result.stderr) == (0, b"", b""), (flags, result)


if __name__ == "__main__":
    native, scratch, *extra = sys.argv[1:]
    with tempfile.TemporaryDirectory(dir=scratch) as directory:
        for mode in ("-O0", "-O3"):
            exercise(native, Path(directory).resolve(), [mode, *extra])
    print("Descriptor operations, short transfers, file paths and epoll passed at -O0 and -O3")
