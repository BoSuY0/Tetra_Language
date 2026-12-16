"""Local TLS interoperability and actor frame ownership, with fresh test keys."""
import json
import os
from pathlib import Path
import select
import socket
import ssl
import struct
import subprocess
import sys
import tempfile
from contextlib import ExitStack


def credentials(path):
    def run(*args):
        subprocess.run(["openssl", *args], cwd=path, check=True, stdout=subprocess.DEVNULL)

    def key(label, name):
        args = ["req", "-new", "-nodes", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:P-256"]
        args.extend(["-subj", "/CN=" + name, "-keyout", label + ".key"])
        if label == "ca":
            args.extend(["-x509", "-days", "1", "-out", "ca.pem"])
            args.extend(["-addext", "basicConstraints=critical,CA:TRUE"])
            args.extend(["-addext", "keyUsage=critical,keyCertSign,cRLSign"])
            args.extend(["-addext", "subjectKeyIdentifier=hash"])
        else:
            args.extend(["-out", label + ".csr"])
        run(*args)

    key("ca", "actor-test")
    (path / "index").touch()
    (path / "serial").write_text("1000\n")
    (path / "sequence").write_text("01\n")
    (path / "ca.conf").write_text("""[ca]
default_ca = test
[test]
database = index
serial = serial
crlnumber = sequence
default_md = sha256
new_certs_dir = .
default_days = 1
default_crl_days = 1
certificate = ca.pem
private_key = ca.key
policy = names
crl_extensions = links
[links]
authorityKeyIdentifier = keyid:always
[names]
commonName = supplied
""")
    args = ["ca", "-batch", "-config", "ca.conf"]
    for label, name in [
        ("broker", "DNS:broker.test"),
        ("client1", "DNS:tetra-node-1"),
        ("client2", "URI:urn:tetra:actor-node:2"),
        ("conflict", "DNS:tetra-node-2,DNS:tetra-node-3"),
        ("revoked", "DNS:tetra-node-3"),
    ]:
        key(label, label)
        purpose = "serverAuth" if label == "broker" else "clientAuth"
        (path / "ext").write_text(
            "basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature\n"
            f"extendedKeyUsage={purpose}\nsubjectAltName={name}\n"
        )
        run(*args, "-notext", "-in", label + ".csr", "-out", label + ".pem", "-extfile", "ext")
    run(*args, "-gencrl", "-out", "old.pem")
    run(*args, "-revoke", "revoked.pem")
    run(*args, "-gencrl", "-out", "list.pem")
    run("crl", "-in", "list.pem", "-outform", "der", "-out", "list.der")
    (path / "bundle.pem").write_bytes(
        (path / "old.pem").read_bytes() + (path / "list.pem").read_bytes()
    )


def run_child(stack, args, path):
    child = stack.enter_context(subprocess.Popen(
        args, cwd=path, env={"PATH": ""}, stdout=subprocess.PIPE,
    ))
    stack.callback(child.kill)
    return child


def line(child):
    if not select.select([child.stdout], [], [], 5)[0]:
        raise TimeoutError("actor command did not become ready")
    text = child.stdout.readline()
    assert text, (child.args, child.poll())
    return text.decode().strip()


def broker_args(cc, report, crl="bundle.pem"):
    return [cc, "actor-net", "--tls-cert", "broker.pem", "--tls-key", "broker.key",
            "--client-ca", "ca.pem", "--client-crl", crl, "--report", report]


def launch(stack, path, cc, address, label, command, name="broker.test", crl="list.der"):
    return run_child(stack, [
        cc, "actor-net", "node", "--addr", address, "--tls-cert", label + ".pem",
        "--tls-key", label + ".key", "--broker-ca", "ca.pem", "--broker-crl", crl,
        "--server-name", name, "--", *command,
    ], path)


def start(stack, path, cc, report):
    broker = run_child(stack, broker_args(cc, report), path)
    prefix = "Actor network broker listening on "
    banner = line(broker)
    assert banner.startswith(prefix), banner
    return broker, banner[len(prefix):]


def stop(broker, report):
    broker.terminate()
    assert broker.wait(timeout=5) == 0
    data = json.loads(report.read_text())
    assert data["transport"] == "mtls-tls13" and data["connected_nodes"] == 0, data
    return data


def exchange(path, broker_cc, node_cc, sender, receiver, report):
    with ExitStack() as stack:
        broker, address = start(stack, path, broker_cc, report)
        second = launch(stack, path, node_cc, address, "client2", [receiver])
        assert line(second) == "ready"
        first = launch(stack, path, node_cc, address, "client1", [sender])
        assert line(first) == "ready"
        for child in (first, second):
            assert child.wait(timeout=6) == 0, (child.args, child.returncode)
        data = stop(broker, report)
        assert data["routed_frames"] == 12 and data["decode_errors"] == 0, data
        assert data["accepted_connections"] == 2 and data["dropped_frames"] == 0, data
        print("actor exchange:", broker_cc.name, node_cc.name, data["routed_frames"])


FRAME = struct.Struct("<15I")
MAGIC = 0x52444154


def frame(kind, source=1, target=1, epoch=0, status=0):
    return FRAME.pack(
        MAGIC, kind << 16 | 1, target << 16 | source, 1, int(epoch != 0) << 16,
        int(kind == 1), status, epoch, *([0] * 7),
    )


def receive(sock):
    data = b""
    while len(data) < FRAME.size:
        block = sock.recv(FRAME.size - len(data))
        if not block:
            raise EOFError("expected an actor packet")
        data += block
    return FRAME.unpack(data)


def peer(stack, path, address, label="client1"):
    ctx = ssl.create_default_context(cafile=str(path / "ca.pem"))
    ctx.load_cert_chain(path / (label + ".pem"), path / (label + ".key"))
    host, port = address.split(":")
    stream = stack.enter_context(socket.create_connection((host, int(port)), 3))
    return stack.enter_context(ctx.wrap_socket(stream, server_hostname="broker.test"))


def policy(path, cc):
    with ExitStack() as stack:
        report = path / "policy.json"
        broker, address = start(stack, path, cc, report)
        # No unverified caller may start the program or claim a node.
        for label in ("conflict", "revoked"):
            bad = launch(stack, path, cc, address, label, ["/usr/bin/true"])
            assert bad.wait(timeout=6) != 0
            with peer(stack, path, address, label) as test:
                try:
                    test.sendall(frame(1, 3, 3))
                    assert test.recv(FRAME.size) == b""
                except (ConnectionError, ssl.SSLError):
                    pass
        bad = launch(stack, path, cc, address, "client1", ["/usr/bin/true"], "wrong.test")
        assert bad.wait(timeout=6) != 0
        good = peer(stack, path, address)
        assert good.version() == "TLSv1.3"
        hello = frame(1)
        good.sendall(hello[:3])
        good.sendall(hello[3:])
        assert receive(good) == FRAME.unpack(frame(2, epoch=1))
        other = peer(stack, path, address)
        other.sendall(hello)
        duplicate = receive(other)
        assert duplicate[1] >> 16 == 9 and duplicate[6] == 2
        # A valid certificate cannot speak on behalf of another node.
        good.sendall(frame(5, source=2, status=65537))
        failure = receive(good)
        assert failure[1] >> 16 == 9 and failure[6] == 3
        current = peer(stack, path, address)
        current.sendall(hello)
        assert receive(current) == FRAME.unpack(frame(2, epoch=2))
        current.sendall(frame(5, status=65537))
        stale = receive(current)
        assert stale[1] >> 16 == 8 and stale[5:7] == (5, 1)
        current.sendall(frame(5, status=131073))
        assert receive(current) == FRAME.unpack(frame(5, status=131073))
        current.sendall(bytes(FRAME.size))
        assert current.recv(1) == b""
        # An idle, incomplete TLS handshake cannot delay shutdown.
        host, port = address.split(":")
        stack.enter_context(socket.create_connection((host, int(port)), 3))
        data = stop(broker, report)
        assert data["routed_frames"] == 1 and data["dropped_frames"] == 3, data
        assert data["decode_errors"] == 1, data
    bad_crl = path / "invalid.crl"
    bad_crl.write_bytes((path / "list.pem").read_bytes() + b"broken")
    failed = subprocess.run(
        broker_args(cc, path / "invalid.json", bad_crl), cwd=path, env={"PATH": ""}, timeout=5,
    )
    assert failed.returncode == 2


def reconnect(path, cc, executable, second):
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    ctx.verify_mode = ssl.CERT_REQUIRED
    ctx.minimum_version = ssl.TLSVersion.TLSv1_3
    ctx.load_cert_chain(path / "broker.pem", path / "broker.key")
    ctx.load_verify_locations(str(path / "ca.pem"))
    with ExitStack() as stack:
        listener = stack.enter_context(socket.socket())
        listener.bind(("127.0.0.1", 0))
        listener.settimeout(5)
        listener.listen(1)
        address = "127.0.0.1:" + str(listener.getsockname()[1])
        node = launch(stack, path, cc, address, "client1", [executable])
        for i, epoch in enumerate((11, second)):
            conn, _ = listener.accept()
            conn.settimeout(3)
            with conn, ctx.wrap_socket(conn, server_side=True) as session:
                assert receive(session) == FRAME.unpack(frame(1))
                session.sendall(frame(2, epoch=epoch))
                if i == 0:
                    assert line(node) == "connected"
                else:
                    code = node.wait(timeout=4)
                    assert code == (0 if second > 11 else 1), code


def descriptor(program):
    # FD 3 must be a sequenced packet socket from the immediate parent.
    with ExitStack() as stack:
        for kind, data in [
            (socket.SOCK_STREAM, frame(2, epoch=1)),
            (socket.SOCK_SEQPACKET, frame(2, epoch=1) + b"!"),
            (socket.SOCK_SEQPACKET, frame(2, epoch=1, status=1)),
            (socket.SOCK_SEQPACKET, frame(2, epoch=0)),
        ]:
            peer, app = socket.socketpair(socket.AF_UNIX, kind)
            with peer, app:
                peer.sendall(data)
                args = [sys.executable, "-B", __file__, "fd", str(app.fileno()), program]
                rc = subprocess.run(args, pass_fds=(app.fileno(),), timeout=3)
                assert rc.returncode == 17, rc
        parent, end = socket.socketpair(socket.AF_UNIX, socket.SOCK_SEQPACKET)
        stack.enter_context(parent)
        stack.enter_context(end)
        parent.sendall(frame(2, epoch=1))
        args = [sys.executable, "-B", __file__, "inherited", str(end.fileno()), program]
        rc = subprocess.run(args, pass_fds=(end.fileno(),), timeout=4)
        assert rc.returncode == 17, rc
        assert subprocess.run([program], timeout=3).returncode == 17


def main():
    bootstrap, native, scratch, sender, receiver = [Path(arg).resolve() for arg in sys.argv[1:]]
    with tempfile.TemporaryDirectory(dir=scratch) as directory:
        path = Path(directory)
        credentials(path)
        for i, (broker, node) in enumerate([
            (native, native), (bootstrap, native), (native, bootstrap),
        ]):
            exchange(path, broker, node, sender, receiver, path / f"report{i}.json")
        policy(path, native)
        program = path / "observe"
        subprocess.run(
            [native, "build", "testdata/selfhost/reconnect.t4", "-o", program],
            env={"PATH": ""}, timeout=4, check=True,
        )
        descriptor(program)
        reconnect(path, native, program, 12)
        reconnect(path, native, program, 11)
        print("actor TLS, peer checks, revocation and epoch changes passed")


if __name__ == "__main__":
    if sys.argv[1] == "inherited":
        child = [sys.executable, "-B", __file__, "fd", sys.argv[2], sys.argv[3]]
        raise SystemExit(subprocess.call(child, pass_fds=(int(sys.argv[2]),), timeout=3))
    if sys.argv[1] == "fd":
        os.dup2(int(sys.argv[2]), 3, inheritable=True)
        os.execve(sys.argv[3], [sys.argv[3]], {"PATH": ""})
    main()
