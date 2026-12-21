"""Private peers for the nonblocking Linux transport. No service or network dependency."""

from pathlib import Path
import os
import socket
import ssl
import struct
import subprocess as sp
import sys
import tempfile

from backend_order import check


def identity(root, name, *, days=1):
    cert, key = root / f"{name}.pem", root / f"{name}.key"
    try:
        sp.run(["openssl", "req", "-x509", "-nodes", "-newkey", "rsa:2048", "-days", str(days),
                "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost",
                "-keyout", key, "-out", cert], timeout=10, check=True, stderr=sp.PIPE)
        ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        ctx.minimum_version = ssl.TLSVersion.TLSv1_3
        ctx.num_tickets = 0
        ctx.load_cert_chain(cert, key)
        return ctx
    finally:
        key.unlink(missing_ok=True)


def exchange(sock, local):
    sock.sendall(b"a")
    sock.sendall(b"bcd")
    # Withhold all TLS reads until a different socket has a valid response.
    with local.accept()[0] as peer:
        peer.settimeout(2)
        peer.sendall(b"go")
        peer.shutdown(socket.SHUT_WR)
        check(peer.recv(2, socket.MSG_WAITALL) == b"go", "independent Unix exchange")
        check(peer.recv(1) == b"", "Unix peer was not closed")
    body = bytearray()
    while len(body) <= 1048576:
        chunk = sock.recv(4096)
        if not chunk:
            break
        body.extend(chunk)
    check(body == (b"abcd" + bytes(16380)) * 64, "lost or repeated TLS bytes")


def exercise(compiler, root, local, context, mode):
    source = Path(__file__).with_suffix(".t4src").read_text()
    with socket.socket() as server:
        server.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 4096)
        server.bind(("127.0.0.1", 0))
        server.settimeout(3)
        server.listen(1)
        src = root / f"case{mode}.t4"
        exe = root / f"client{mode}"
        host = "wrong.test" if mode == 1 else "localhost"
        src.write_text(source.replace("FIXTURE_PORT", str(server.getsockname()[1]))
                       .replace("FIXTURE_MODE", str(mode)).replace("FIXTURE_HOST", host))
        cmd = [compiler, "build", "-O3", "--actor-workers=1", "-l", "ssl", "-l", "crypto",
               "-o", exe, src]
        sp.run(cmd, check=True, timeout=15, env={"PATH": ""})
        with sp.Popen([exe], cwd=root, env={}) as p:
            try:
                with server.accept()[0] as client:
                    client.settimeout(6)
                    if mode != 3:
                        try:
                            with context.wrap_socket(client, server_side=True,
                                                     suppress_ragged_eofs=False) as tls:
                                if mode == 4:
                                    tls.setsockopt(socket.SOL_SOCKET, socket.SO_LINGER,
                                                   struct.pack("ii", 1, 0))
                                else:
                                    check(mode == 0, "certificate accepted")
                                    exchange(tls, local)
                        except ssl.SSLError:
                            if mode not in (1, 2):
                                raise
                    check(p.wait(timeout=6) == 0, f"mode {mode} returned {p.returncode}")
            finally:
                if p.poll() is None:
                    p.kill()
                    p.wait(timeout=2)
                print("mode", mode, "exit", p.returncode, flush=True)


if __name__ == "__main__":
    os.umask(0o077)
    cc, scratch = sys.argv[1:]
    work = Path(tempfile.mkdtemp(dir=scratch, prefix="transport-")).resolve()
    trusted = identity(work, "ca")
    unknown = identity(work, "other")
    path = work / "progress.sock"
    try:
        with socket.socket(socket.AF_UNIX) as listener:
            listener.bind(str(path))
            listener.listen(1)
            listener.settimeout(4)
            for case in range(5):
                exercise(cc, work, listener, unknown if case == 2 else trusted, case)
        print("5 transport checks passed")
    finally:
        path.unlink(missing_ok=True)
