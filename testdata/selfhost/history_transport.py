"""Exchange signed packs in an isolated network and a private OpenSSH subsystem."""

import base64
import hashlib
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
import os
from pathlib import Path
import shutil
import ssl
import subprocess
import sys
import tempfile
import threading


def isolate(seed, compiler, work):
    server = next(p for p in (
        "/usr/lib/ssh/sftp-server", "/usr/lib/openssh/sftp-server",
        "/usr/libexec/openssh/sftp-server",
    ) if Path(p).is_file())
    with tempfile.TemporaryDirectory(dir=work, prefix="history remote ") as scratch:
        root = Path(scratch)
        source = Path("examples/econet/shop_mesh/billing")
        for file in ("billing.t4", "Capsule.t4"):
            shutil.copyfile(source / file, root / file)
        subprocess.run([
            "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
            "-subj", "/CN=localhost", "-addext", "subjectAltName=IP:127.0.0.1",
            "-days", "1", "-keyout", "private.pem", "-out", "ca.pem",
        ], cwd=root, check=True, stderr=subprocess.PIPE)
        subprocess.run([
            "openssl", "req", "-x509", "-key", "private.pem", "-subj", "/CN=untrusted",
            "-addext", "subjectAltName=IP:127.0.0.1", "-days", "1", "-out", "untrusted.pem",
        ], cwd=root, check=True, stderr=subprocess.PIPE)
        # Run the actual SFTP client in direct-server mode. No SSH account,
        # network, identity file, host key database or remote machine is needed.
        client = root / "sftp"
        client.write_text(
            '#!/bin/sh\ncase " $* " in\n'
            '  *" -oStrictHostKeyChecking=yes "*) ;;\n'
            '  *) exit 90 ;;\nesac\n'
            f'exec /sftp-client -D {server} "$@"\n'
        )
        client.chmod(0o700)
        args = [
            "bwrap", "--unshare-net", "--unshare-pid", "--new-session", "--die-with-parent",
            "--dev", "/dev", "--proc", "/proc", "--tmpfs", "/run",
        ]
        for directory in ("/usr", "/bin", "/lib", "/lib64", "/etc"):
            if Path(directory).exists():
                args += ["--ro-bind", directory, directory]
        paths = ["/etc/ssl/certs/ca-certificates.crt", "/etc/ssl/cert.pem",
                 "/etc/pki/tls/certs/ca-bundle.crt", ssl.get_default_verify_paths().cafile]
        for path in sorted({Path(p).resolve() for p in paths if p and Path(p).is_file()}):
            args += ["--ro-bind", root / "ca.pem", path]
        subprocess.run([
            *args, "--ro-bind", "/usr/bin/sftp", "/sftp-client",
            "--ro-bind", client, "/usr/bin/sftp",
            "--ro-bind", Path(seed).resolve(), "/seed",
            "--ro-bind", Path(compiler).resolve(), "/tetra",
            "--ro-bind", Path(__file__).resolve(), "/transfer.py",
            "--bind", root, "/work", "--chdir", "/work",
            "--", sys.executable, "-B", "/transfer.py", "isolated",
        ], check=True, env={"PATH": "/usr/bin:/bin"})


class History(BaseHTTPRequestHandler):
    data = b""
    visits = []
    untrusted = False

    def handle_one_request(self):
        try:
            super().handle_one_request()
        except (BrokenPipeError, ConnectionResetError):
            # Some TLS stacks terminate immediately after inspecting the certificate.
            if not self.untrusted or getattr(self, "requestline", ""):
                raise
            self.close_connection = True

    def log_message(self, *_):
        pass

    def respond(self, status, data=b""):
        self.visits.append((self.command, self.path))
        self.send_response(status)
        if status == 302:
            self.send_header("Location", "/pack")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_PUT(self):
        data = self.rfile.read(int(self.headers["Content-Length"]))
        if self.path == "/pack":
            History.data = data
            self.respond(201)
        else:
            self.respond(302 if self.path == "/redirect" else 404)

    def do_GET(self):
        if self.path == "/pack":
            self.respond(200, self.data)
        elif self.path == "/damaged":
            self.respond(200, self.data[:-8])
        elif self.path == "/oversized":
            self.send_response(200)
            self.send_header("Content-Length", str(64 * 1024 * 1024 + 1))
            self.end_headers()
        else:
            self.respond(302 if self.path == "/redirect" else 404)


def cli(exe, op, project, *args, data=None, ok=True):
    env = {
        "PATH": "" if exe == "/tetra" else "/usr/bin:/bin",
        "TMPDIR": "/work", "XDG_CACHE_HOME": "/work/cache", "GOMAXPROCS": "2",
    }
    result = subprocess.run(
        [exe, "eco", op, "--root=" + str(project), *args], input=data, env=env,
        capture_output=True, timeout=30,
    )
    assert result.returncode >= 0 and (result.returncode == 0) == ok, (
        exe, op, args, result.returncode, result.stderr, result.stdout
    )
    if not ok:
        assert result.stderr
    return result.stdout.decode().strip()


def capsule(name):
    root = Path(name)
    root.mkdir()
    for file in ("billing.t4", "Capsule.t4"):
        shutil.copyfile(file, root / file)
    return root


def exercise(https, context):
    source = capsule("source")
    tip = cli("/tetra", "commit", source, "-m=transfer", "--dev-seed-stdin",
              data=os.urandom(32)).split()[0]
    rev = json.loads((source / ".tetra/eco/objects" / tip).read_bytes())
    digest = hashlib.sha256(base64.b64decode(rev["Author"])).hexdigest()
    pin = "--trust-signer=sha256:" + digest
    local = Path("local.pack")
    assert cli("/tetra", "push", source, pin, local) == tip
    canonical = local.read_bytes()
    ssh = "ssh://user@private.test/work/remote.pack"
    for writer, reader in [("/seed", "/tetra"), ("/tetra", "/seed")]:
        for url in (ssh, https + "/pack"):
            for op in ("push", "mirror"):
                assert cli(writer, op, source, pin, url) == tip
                value = History.data if url != ssh else Path("remote.pack").read_bytes()
                assert value == canonical
            clone = capsule(reader[1:] + "-" + url.split(":")[0])
            assert cli(reader, "pull", clone, pin, url) == tip
            assert (clone / ".tetra/eco/objects" / tip).read_bytes() == (
                source / ".tetra/eco/objects" / tip
            ).read_bytes()
    refs = source / ".tetra/eco/refs"
    before = refs.read_bytes()
    for op in ("pull", "push"):
        for path in ("/redirect", "/missing"):
            count = len(History.visits)
            cli("/tetra", op, source, pin, https + path, ok=False)
            assert History.visits[count:] == [("GET" if op == "pull" else "PUT", path)]
    cli("/tetra", "pull", source, pin, https + "/damaged", ok=False)
    cli("/tetra", "pull", source, pin, https + "/oversized", ok=False)
    cli("/tetra", "pull", source, pin, "ssh://node/work/missing", ok=False)
    count = len(History.visits)
    for invalid in (
        https.replace("//", "//user@") + "/pack", https.replace("https", "http") + "/pack",
        "ssh://host:22/pack", "ssh://-option/pack", "ssh://user:invalid@host/pack",
        "ssh://host/work/name\nother", "ssh://host/work/*", "file:///work/remote.pack",
    ):
        cli("/tetra", "push", source, pin, invalid, ok=False)
    bad = "--trust-signer=sha256:" + "0" * 64
    cli("/tetra", "push", source, bad, https + "/pack", ok=False)
    assert len(History.visits) == count
    cli("/tetra", "pull", source, bad, https + "/pack", ok=False)
    History.untrusted = True
    context.load_cert_chain("untrusted.pem", "private.pem")
    count = len(History.visits)
    cli("/tetra", "push", source, pin, https + "/pack", ok=False)
    assert len(History.visits) == count
    assert refs.read_bytes() == before
    assert not list(Path(".").rglob(".tetra-stage-*"))
    print("HTTPS and OpenSSH SFTP: canonical push, mirror, pull and rejection checks passed.")


def run():
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain("ca.pem", "private.pem")
    with HTTPServer(("127.0.0.1", 0), History) as server:
        server.socket = context.wrap_socket(server.socket, server_side=True)
        thread = threading.Thread(target=server.serve_forever, daemon=True)
        thread.start()
        try:
            exercise("https://127.0.0.1:" + str(server.server_port), context)
        finally:
            server.shutdown()
            thread.join()


if __name__ == "__main__":
    if sys.argv[1:] == ["isolated"] and Path.cwd() == Path("/work"):
        run()
    else:
        isolate(*sys.argv[1:])
