"""Opt-in Linux tetra-api ordering check. Run from the repository root, without -O."""

from contextlib import ExitStack, contextmanager
import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import select
import shutil
import socket
import subprocess as sp
import tempfile
import time


API = Path("examples/services/tetra-api")
SQL = "SELECT $1::text"
LOCK = SQL + " FROM fixture WHERE id=1 FOR UPDATE"
WAL_SYNC = "fdatasync"


def check(ok, reason):
    if not ok:
        raise RuntimeError(reason)


def fixture_source(root, source):
    parts = API / "main.parts"
    shutil.copytree(parts, root / "main.parts")
    for path in sorted(parts.glob("*.t4")):
        print(path.name, hashlib.sha256(path.read_bytes()).hexdigest())
    fixture = root / "main.t4"
    fixture.write_text(source)
    return fixture


def build(cc, root, workers, includes=()):
    # Keep the extra operation out of the shipped program, including its public routes.
    source = (API / "main.t4").read_text()
    check(source.count(f'"{SQL}"') == 1, "review repository adapter")
    source = source.replace(f'"{SQL}"', "locked(ctx.data.values, rec.size(ctx.data))")
    fixture = fixture_source(root, source + f'''
func locked(name: borrow wire.Buffer, length: Int) -> String:
    if length == 4 && wire.equals_text(name, 0, "held"):
        return "{LOCK}"
    return "{SQL}"
''')
    for exe, src, flags in (("backend", fixture, ["-l", "ssl", "-l", "crypto"]),
                            ("front", API / "front.t4", ["--runtime", "builtin"])):
        cmd = [str(cc), "build", "--target", "linux-x64", *includes, *flags, "-O2",
               f"--actor-workers={workers}", "-o", str(root / exe), str(src)]
        print(json.dumps(cmd), flush=True)
        sp.run(cmd, check=True, timeout=30, env={"PATH": ""})
        for path in (src, root / exe):
            print(path.name, hashlib.sha256(path.read_bytes()).hexdigest())


def line(p, timeout=3):
    check(select.select([p.stdout], [], [], timeout)[0], "startup or control timeout")
    result = p.stdout.readline(256)
    check(result.endswith(b"\n"), "missing or oversized response")
    return result.strip().decode()


@contextmanager
def child(root, name, cmd, env, secret=None):
    with (root / (name + ".log")).open("xb") as log:
        with sp.Popen(cmd, cwd=root, env=env, stdin=sp.PIPE, stdout=sp.PIPE,
                      stderr=log) as p:
            try:
                if secret is not None:
                    p.stdin.write(secret)
                    p.stdin.close()
                yield p
            finally:
                if p.poll() is None:
                    p.terminate()
                try:
                    p.wait(timeout=2)
                except sp.TimeoutExpired:
                    p.kill()
                    p.wait(timeout=2)
                print(name, "exit", p.returncode)


def filesystem(root):
    return sp.check_output(["stat", "-f", "-c", "%T", root], text=True).strip()


@contextmanager
def postgres(root, track=False, *, days=1, profile=False):
    # No inherited libpq service, socket settings, client credentials or remote address.
    env = {"PATH": os.environ["PATH"], "LC_ALL": "C", "HOME": str(root)}
    secret = secrets.token_hex(32).encode()
    with socket.socket() as reserve:
        reserve.bind(("127.0.0.1", 0))
        port = str(reserve.getsockname()[1])
    with (root / "setup.log").open("xb") as log:
        def run(*args):
            sp.run(args, cwd=root, env=env, check=True, timeout=25,
                   stdout=log, stderr=sp.STDOUT)

        password = root / "password"
        key = root / "key.pem"
        try:
            storage = ["--no-sync"]
            if profile:
                # Only this new, private WAL directory inherits the no-CoW flag.
                # Leave database pages, other files and system mount options alone.
                wal = root / "wal"
                wal.mkdir(mode=0o700)
                if filesystem(root) == "btrfs":
                    run("chattr", "+C", "wal")
                    attrs = sp.check_output(["lsattr", "-d", wal], text=True).split()[0]
                    check("C" in attrs, "private WAL directory still uses CoW")
                storage = ["--waldir", str(wal), "--data-checksums"]
            password.write_bytes(secret)
            run("initdb", "-D", "db", "-U", "tetra_api", "--auth=scram-sha-256",
                "--pwfile=password", "--no-locale", "-E", "UTF8", *storage)
            password.unlink()
            run("openssl", "req", "-x509", "-nodes", "-newkey", "rsa:2048", "-days", str(days),
                "-subj", "/CN=localhost", "-addext", "subjectAltName=DNS:localhost",
                "-keyout", "key.pem", "-out", "ca.pem")
            db = root / "db"
            (db / "pg_hba.conf").write_text("hostssl all all 127.0.0.1/32 scram-sha-256\n")
            (db / "postgresql.auto.conf").write_text(f"""listen_addresses = '127.0.0.1'
port = {port}
unix_socket_directories = ''
ssl = on
ssl_cert_file = '../ca.pem'
ssl_key_file = '../key.pem'
ssl_min_protocol_version = 'TLSv1.3'
log_min_error_statement = 'panic'
log_parameter_max_length_on_error = 0
statement_timeout = '5s'
idle_in_transaction_session_timeout = '10s'
""")
            if track:
                with (db / "postgresql.auto.conf").open("a") as config:
                    config.write("shared_preload_libraries = 'pg_stat_statements'\n")
                    config.write("client_connection_check_interval = '50ms'\n")
            if profile:
                with (db / "postgresql.auto.conf").open("a") as config:
                    config.write("fsync = on\nsynchronous_commit = on\nfull_page_writes = on\n")
                    config.write(f"wal_sync_method = '{WAL_SYNC}'\ntrack_wal_io_timing = on\n")
            run("pg_ctl", "-D", "db", "-l", "postgres.log", "-t", "15", "-w", "start")
            with ExitStack() as stack:
                def session(name):
                    options = dict(env, PGPASSWORD=secret.decode(), PGSSLMODE="verify-full",
                                   PGSSLROOTCERT=str(root / "ca.pem"), PGHOSTADDR="127.0.0.1",
                                   PGCONNECT_TIMEOUT="2", PGAPPNAME=name)
                    cmd = ["psql", "-XqAtw", "-v", "ON_ERROR_STOP=1", "-h", "localhost",
                           "-U", "tetra_api", "-d", "postgres", "-p", port]
                    p = stack.enter_context(child(root, name, cmd, options))

                    def query(sql):
                        p.stdin.write((sql + ";\n").encode())
                        p.stdin.flush()
                        return line(p)

                    return query

                yield port, secret, session("controller"), session("observer")
        finally:
            if (root / "db/postmaster.pid").exists():
                run("pg_ctl", "-D", "db", "-m", "fast", "-w", "-t", "15", "stop")
            password.unlink(missing_ok=True)
            key.unlink(missing_ok=True)
            (root / "backend.sock").unlink(missing_ok=True)


def snapshot(p):
    proc = Path("/proc") / str(p.pid)
    fields = (proc / "smaps_rollup").read_text().splitlines()
    rss = next(int(s.split()[1]) for s in fields if s.startswith("Rss:"))
    return dict(fds=len(list((proc / "fd").iterdir())), rss_kib=rss,
                threads=len(list((proc / "task").iterdir())))


def exercise(root, serial):
    start = time.monotonic()

    def event(kind, **data):
        print(json.dumps(dict(ms=round(1000 * (time.monotonic() - start), 3),
                              event=kind, **data)), flush=True)

    with postgres(root) as (port, password, lock, observe), ExitStack() as stack:
        controller = lock("CREATE TABLE fixture(id int PRIMARY KEY);"
                          "INSERT INTO fixture VALUES(1),(2); SELECT pg_backend_pid()")
        before = time.monotonic()
        env = dict(TETRA_API_LOCAL="1", TETRA_DB_PORT=port)
        backend = stack.enter_context(child(root, "backend", ["./backend"], env, password))
        check(line(backend, 10) == "ready" and (root / "backend.sock").is_socket(), "backend")
        event("backend", startup_ms=(time.monotonic() - before) * 1000)
        before = time.monotonic()
        front = stack.enter_context(child(root, "front", ["./front"], {}))
        http_port = int(line(front, 10))
        event("front", startup_ms=(time.monotonic() - before) * 1000, port=http_port)

        def send(label, name=None):
            con = http.client.HTTPConnection("127.0.0.1", http_port, timeout=3)
            stack.callback(con.close)
            t = time.monotonic()
            if name is None:
                con.request("GET", "/health")
            else:
                con.request("POST", "/names", json.dumps({"name": name}),
                            {"Content-Type": "application/json"})
            event("sent", request=label)

            def finish():
                with con.getresponse() as response:
                    actual = response.read(1025)
                    expected = {"ok": True} if name is None else {"name": name}
                    check(response.status == 200 and json.loads(actual) == expected, label)
                event("validated", request=label, latency_ms=(time.monotonic() - t) * 1000)
                con.close()

            return con.sock, finish

        send("original", "original")[1]()
        send("health")[1]()
        event("warm", backend=snapshot(backend), front=snapshot(front))
        check(lock("BEGIN; SELECT id FROM fixture WHERE id=1 FOR UPDATE") == "1", "lock")
        a, finish_a = send("A", "held")
        waiting = ("SELECT coalesce(max(pid),0) FROM pg_stat_activity WHERE "
                   f"query='{LOCK}' AND state='active' AND wait_event_type='Lock' "
                   f"AND {controller}=ANY(pg_blocking_pids(pid))")
        deadline = time.monotonic() + 0.6
        while (pid := observe(waiting)) == "0":
            check(time.monotonic() < deadline, "no confirmed lock wait")
        event("blocked", pid=pid)
        check(observe("SELECT id FROM fixture WHERE id=2 FOR UPDATE") == "2", "unrelated row")
        marker = observe("SELECT clock_timestamp()")
        b, finish_b = send("B", "independent")
        c, finish_c = send("C")
        seen = ("SELECT coalesce(max(pid),0) FROM pg_stat_activity "
                f"WHERE query='{SQL}' AND query_start >= '{marker}' AND state='idle'")
        if serial:
            check(not select.select([a, b, c], [], [], 0.2)[0], "unexpected early response")
            check(observe(seen) == "0", "SQL B executed while A held")
        else:
            finish_b()
            finish_c()
            second = observe(seen)
            check(second not in ("0", pid), "B needs a distinct database connection")
            event("independent", pid=second)
        check(observe(waiting) == pid and not select.select([a], [], [], 0)[0], "lost A")
        event("release")
        check(lock("COMMIT; SELECT 1") == "1", "release")
        finish_a()
        if serial:
            finish_b()
            finish_c()
            check(observe(seen) == pid, "expected B on A's original connection")
        event("drain", backend=snapshot(backend), front=snapshot(front))


def concurrent(root, workers, connections):
    origin = time.monotonic()

    def log(action, **attrs):
        elapsed = round((time.monotonic() - origin) * 1000, 3)
        print(json.dumps(dict(ms=elapsed, action=action, **attrs)), flush=True)

    def until(test, label, seconds=0.65):
        stop = time.monotonic() + seconds
        while not (value := test()):
            check(time.monotonic() < stop, label)
        return value

    with ExitStack() as stack:
        port, password, lock, see = stack.enter_context(postgres(root, track=True))
        controller = lock("CREATE EXTENSION pg_stat_statements; "
                          "CREATE TABLE fixture(id int PRIMARY KEY); "
                          "INSERT INTO fixture VALUES (1),(2); SELECT pg_backend_pid()")
        env = dict(TETRA_API_LOCAL="1", TETRA_DB_PORT=port, TETRA_DB_CONNECTIONS=str(connections))
        backend = stack.enter_context(child(root, "backend", ["./backend"], env, password))
        check(line(backend, 10) == "ready" and (root / "backend.sock").is_socket(), "backend")
        front = stack.enter_context(child(root, "front", ["./front"], {}))
        addr = ("127.0.0.1", int(line(front, 5)))
        log("ready", workers=workers, connections=connections)

        def send(label, name=None):
            client = http.client.HTTPConnection(*addr, timeout=3)
            stack.callback(client.close)
            start = time.monotonic()
            if name is None:
                client.request("GET", "/health")
            else:
                client.request("POST", "/names", json.dumps({"name": name}),
                               {"Content-Type": "application/json"})
            log("sent", request=label)

            def finish(code=200):
                with client.getresponse() as response:
                    data = response.read(1025)
                    check(response.status == code, f"{label} expected {code} got {response.status}")
                    if code == 200:
                        expected = {"ok": True} if name is None else {"name": name}
                        check(json.loads(data) == expected, "wrong response: " + label)
                    else:
                        check(not data, "nonempty error body")
                duration = round((time.monotonic() - start) * 1000, 3)
                log("validated", request=label, code=code, latency_ms=duration)
                client.close()

            return client, finish

        app = (" FROM pg_stat_activity WHERE backend_type='client backend' "
               "AND application_name='' AND usename='tetra_api'")
        waiting = ("SELECT coalesce(max(pid),0)" + app +
                   f" AND query='{LOCK}' AND state='active' AND wait_event_type='Lock' "
                   f"AND {controller}=ANY(pg_blocking_pids(pid))")
        calls = ("SELECT coalesce(sum(calls),0) FROM pg_stat_statements "
                 f"WHERE query='{SQL}'")
        idle = ("SELECT count(*)" + app + " AND state='idle' AND xact_start IS NULL")

        def sessions():
            return set(see("SELECT string_agg(pid::text, ',')" + app).split(",")) - {""}

        def drained():
            return (len(sessions()) == connections and int(see(idle)) == connections
                    and all(snapshot(p)["fds"] == warm[i]["fds"]
                            for i, p in enumerate((backend, front))))

        def completed_after(marker):
            return see("SELECT coalesce(max(pid),0)" + app +
                       f" AND state='idle' AND query_start >= '{marker}' AND query='DISCARD ALL'")

        send("original", "original")[1]()
        send("health")[1]()
        for method, path, headers, data, code in [
            ("GET", "/names", {}, "", 405), ("POST", "/health", {}, "", 405),
            ("POST", "/names", {}, "{}", 415), ("GET", "/unknown", {}, "", 404),
            ("POST", "/names", {"Content-Type": "application/json"}, "{", 400),
        ]:
            con = http.client.HTTPConnection(*addr, timeout=3)
            try:
                con.request(method, path, data, headers)
                with con.getresponse() as response:
                    check(response.status == code and not response.read(), f"expected {code}")
            finally:
                con.close()
        check(int(see(calls)) == 1, "expected exactly one unmodified bound query")
        until(lambda: int(see(idle)) == connections, "initial drain")
        warm = [snapshot(backend), snapshot(front)]
        log("warm", backend=warm[0], front=warm[1], database=sorted(sessions()))

        for action in ("release", "cancel", "timeout"):
            check(lock("BEGIN; SELECT id FROM fixture WHERE id=1 FOR UPDATE") == "1", "lock")
            original = sessions()
            a, finish_a = send(action + ":A", "held")
            pid = until(lambda: int(see(waiting)), "no confirmed A lock")
            log("blocked", pid=pid)
            check(str(pid) in original, "unexpected A session")
            check(see("SELECT id FROM fixture WHERE id=2 FOR UPDATE") == "2", "row 2")
            count = int(see(calls))
            marker = see("SELECT clock_timestamp()")
            b, finish_b = send(action + ":B", "independent")
            _, finish_c = send(action + ":C")
            finish_c()
            if connections == 2:
                finish_b()
                second = until(lambda: int(completed_after(marker)), "B did not reset")
                check(second != pid and str(second) in original, "distinct session")
                check(int(see(calls)) == count + 1, "no distinct B execution")
                log("independent", pid=second)
            else:
                check(not select.select([b.sock], [], [], 0.08)[0], "B bypassed pool")
                check(int(see(calls)) == count, "unexpected B execution")
                log("queued", pid=pid)
            check(int(see(waiting)) == pid and not select.select([a.sock], [], [], 0)[0],
                  "A completed before barrier")
            if action == "release":
                log("release")
                check(lock("COMMIT; SELECT 1") == "1", "release")
                finish_a()
                if connections == 1:
                    finish_b()
                    check(int(see(calls)) == count + 1, "queued SQL never ran")
                check(sessions() == original, "unexpected replacement")
            else:
                if action == "cancel":
                    a.close()
                    log("disconnect", pid=pid)
                else:
                    finish_a(503)
                if connections == 1:
                    # Losing the last live session fails current waiters explicitly.
                    finish_b(503)
                until(lambda: drained() and str(pid) not in sessions(), "stale session")
                replacement = sessions() - original
                check(len(replacement) == 1, "wrong replacement count")
                marker = see("SELECT clock_timestamp()")
                send(action + ":reuse", "clean")[1]()
                new = until(lambda: int(completed_after(marker)), "no reuse")
                check(str(new) in replacement, "replacement not used")
                log("replaced", old=pid, new=new)
                check(lock("COMMIT; SELECT 1") == "1", "release after abort")
            until(drained, "resources did not drain")
            log("drained", case=action, backend=snapshot(backend), front=snapshot(front))

        # Fill all leases, then the admission queue. No timing assumption
        # about which one of the next 17 clients will be refused.
        check(lock("BEGIN; SELECT id FROM fixture WHERE id=1 FOR UPDATE") == "1", "lock")
        holders = [send("hold" + str(i), "held") for i in range(connections)]
        blocked = "SELECT count(*)" + app + " AND state='active' AND wait_event_type='Lock'"
        until(lambda: int(see(blocked)) == connections, "pool not full")
        queued = [send("queue" + str(i), "entry" + str(i)) for i in range(17)]
        by_socket = {client.sock: finish for client, finish in queued}
        ready = select.select(list(by_socket), [], [], 0.55)[0]
        check(len(ready) == 1, "expected one queue rejection")
        by_socket.pop(ready[0])(503)
        send("saturated:C")[1]()
        check(int(see(blocked)) == connections, "lost holder")
        check(lock("COMMIT; SELECT 1") == "1", "release saturated pool")
        for _, finish in holders:
            finish()
        for finish in by_socket.values():
            finish()
        until(drained, "overload drain")
        log("overload drained", backend=snapshot(backend), front=snapshot(front))

        with socket.create_connection(addr, timeout=3) as slow:
            slow.sendall(b"POST /names HTTP/1.1\r\nHost: localhost\r\nContent-Length: 15\r\n"
                         b"Content-Type: application/json\r\n\r\n{\"name\":")
            until(lambda: snapshot(backend)["fds"] > warm[0]["fds"], "partial request unseen")
            send("slow:C")[1]()
            send("slow:B", "unblocked")[1]()
            check(not select.select([slow], [], [], 0)[0], "partial request ended early")
            slow.sendall(b'"slow"}')
            with http.client.HTTPResponse(slow) as reply:
                reply.begin()
                check(reply.status == 200 and json.loads(reply.read()) == {"name": "slow"},
                      "wrong partial response")
        until(drained, "slow drain")
        log("slow passed", backend=snapshot(backend), front=snapshot(front))
        check([snapshot(p)["threads"] for p in (backend, front)] ==
              [x["threads"] for x in warm], "unexpected helper threads")


if __name__ == "__main__":
    os.umask(0o077)
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("compiler", type=Path)
    parser.add_argument("scratch", type=Path)
    parser.add_argument("--workers", choices=(1, 2), type=int, default=1)
    parser.add_argument("--connections", choices=(1, 2), type=int, default=2)
    parser.add_argument("--serial", action="store_true", help="expect pre-migration order")
    args = parser.parse_args()
    directory = Path(tempfile.mkdtemp(dir=args.scratch, prefix="order-")).resolve()
    print(directory, flush=True)
    build(args.compiler.resolve(), directory, args.workers)
    if args.serial:
        exercise(directory, True)
    else:
        concurrent(directory, args.workers, args.connections)
