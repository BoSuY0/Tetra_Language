"""Opt-in recovery on the frozen pair. Run the optional cache variant separately."""

from contextlib import ExitStack
import os
from pathlib import Path
import socket
import subprocess as sp
import sys
import tempfile
import time

from backend_jobs import Identity, call, finish, migrate, send
from backend_load import IDLE, WAIT, durability
from backend_meter import CLOCK, RECOVERY, sha, verify
from backend_observe import begin, drain, end, metrics
from backend_order import check, child, line, postgres
from backend_peer import Peer, until


def control(root, *args):
    check((root / "db").is_dir() and not (root / "db").is_symlink(), "private data")
    with (root / "control.log").open("ab") as log:
        sp.run(["pg_ctl", "-D", "db", "-w", "-t", "10", *args],
               cwd=root, env={"PATH": os.environ["PATH"], "LC_ALL": "C"},
               check=True, stdout=log, stderr=sp.STDOUT, timeout=15)


def monitor(root, stack, pg, secret, name="recovered"):
    env = dict(PATH=os.environ["PATH"], PGPASSWORD=secret.decode(), PGSSLMODE="verify-full",
               PGSSLROOTCERT=str(root / "ca.pem"), PGHOSTADDR="127.0.0.1",
               PGCONNECT_TIMEOUT="2", PGAPPNAME=name)
    args = ["psql", "-XqAtw", "-v", "ON_ERROR_STOP=1", "-h", "localhost",
            "-U", "tetra_api", "-d", "postgres", "-p", pg]
    session = stack.enter_context(child(root, name, args, env))

    def sql(statement):
        session.stdin.write((statement + ";\n").encode())
        session.stdin.flush()
        return line(session)

    return sql


def wait_pool(addr, size):
    stop = CLOCK() + RECOVERY
    while CLOCK() < stop:
        data = metrics(addr)
        if (data["tetra_pool_idle"] == size and data["tetra_pool_vacant"] == 2 - size and
                data["tetra_pool_held"] == data["tetra_pool_waiters"] == data["tetra_active"] == 0):
            check(data["tetra_pool_grants_total"] == data["tetra_pool_returns_total"], "lease")
            return data
        time.sleep(.01)
    raise RuntimeError("pool did not settle")


def reconcile(sql, count):
    until(sql, "SELECT count(*) FROM jobs.job j JOIN jobs.outbox o USING(tenant,id) "
          "WHERE j.state='done' AND o.finished IS NOT NULL", str(count))
    check(sql("SELECT count(*) FROM jobs.job") == str(count), "duplicate job")
    check(sql("SELECT count(*) FROM jobs.change") == str(2 * count), "duplicate event")
    check(sql("SELECT count(*) FROM jobs.outbox") == str(count), "duplicate outbox")


def held(addr, sql, command):
    wait = ("DO $$ BEGIN PERFORM pg_stat_clear_snapshot(); END $$;" +
            WAIT + " AND application_name='' AND state='active' "
            f"AND query LIKE '%jobs.{command}%'")
    until(sql, wait, "1", .5)
    started = CLOCK()
    time.sleep(.52)
    check(call(addr, None, path="/health") == {"ok": True}, "worker blocked health")
    check(end(begin(addr, "ok")) == b'{"name":"ok"}', "worker blocked SQL")
    check(sql(wait) == "1", "worker discarded a live " + command + " early")
    check(sql("COMMIT; SELECT 1") == "1", "release")
    print("held", command, round(CLOCK() - started, 3), "s; health and independent SQL")


def wait_counter(addr, key, minimum):
    stop = CLOCK() + .6
    while CLOCK() < stop:
        if metrics(addr)["tetra_" + key] >= minimum:
            return
        time.sleep(.005)
    raise RuntimeError("missing " + key)


def disconnect(addr, sql, user, payload, peer):
    current = metrics(addr)["tetra_canceled_total"]
    check(sql("BEGIN; SELECT tenant FROM jobs.stream WHERE tenant=7 FOR UPDATE") == "7",
          "queue barrier")
    with ExitStack() as requests:
        def write(i):
            request = send(addr, user, f"abandoned-{i}", payload)
            requests.callback(request.close)
            return request

        one, two = write(1), write(2)
        clear = "DO $$ BEGIN PERFORM pg_stat_clear_snapshot(); END $$;"
        until(sql, clear + WAIT, "2", .6)
        queued = metrics(addr)["tetra_pool_queued_total"]
        three = write(3)
        wait_counter(addr, "pool_queued_total", queued + 1)
        wait_counter(addr, "pool_waiters", 1)
        three.close()
        wait_counter(addr, "canceled_total", current + 1)
        check(sql(clear + WAIT) == "2", "cancel woke blocked writes")
        one.close()
        two.close()
        wait_counter(addr, "canceled_total", current + 3)
        until(sql, clear + WAIT, "0", .6)
        check(sql("COMMIT; SELECT 1") == "1", "release queued barrier")
    wait_pool(addr, 2)
    reconcile(sql, 2)

    # Stop the real COMMIT inside a deferred trigger. A disconnected client must
    # treat this result as unknown. Resolve it using the same operation key.
    check(sql("""
        CREATE FUNCTION hold_commit() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN PERFORM pg_advisory_xact_lock(817); RETURN NEW; END $$;
        CREATE CONSTRAINT TRIGGER hold AFTER INSERT ON jobs.job
          DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION hold_commit();
        BEGIN; SELECT 1 FROM pg_advisory_xact_lock(817)""") == "1", "commit barrier")
    before = metrics(addr)["tetra_pool_discards_total"]
    pending = send(addr, user, "unknown", payload)
    try:
        until(sql, clear + WAIT + " AND state='active' AND query='COMMIT'", "1", .6)
        check(call(addr, None, path="/health") == {"ok": True}, "commit blocked health")
    finally:
        pending.close()
    wait_counter(addr, "canceled_total", current + 4)
    wait_counter(addr, "pool_discards_total", before + 1)
    check(sql("COMMIT; SELECT 1") == "1", "release commit")
    replay = call(addr, user, "unknown", payload)
    with peer.request() as (tls, path, body):
        check(path == b"/apply" and body["operation"] == replay["id"], "lost commit")
        peer.apply(body)
        peer.reply(tls, 200)
    reconcile(sql, 3)
    check(call(addr, user, "unknown", payload) == dict(replay, state="done"), "duplicate")
    check(len(peer.applied) == 3 and sum(peer.submissions.values()) == 3, "replayed effect")
    print("disconnected pool waiter, two queries and confirmed COMMIT; replay one effect")


def relaunch(root, images, sql, pg, secret, users, payload):
    # Keep the same durable store. Start with less than the measured warm set, then
    # restore the ordinary admission policy. No system memory setting changes.
    for label, limit in (("pressure", "1"), ("restored", "65536")):
        env = dict(TETRA_DB_PORT=pg, TETRA_DB_CONNECTIONS="2", TETRA_RSS_LIMIT_KIB=limit,
                   **users.public("ab"))
        user = users.issue(7)
        with child(root, label, [images / "origin"], env, secret) as process:
            addr = ("127.0.0.1", int(line(process, 10)))
            check(call(addr, None, path="/health") == {"ok": True}, "restart health")
            if label == "pressure":
                end(begin(addr, path="/ready"), 503)
                call(addr, user, "refused", payload, status=503)
                state = wait_pool(addr, 2)
                check(state["tetra_rss_kib"] > 1 and state["tetra_pool_grants_total"] == 0,
                      "pressure admission")
            else:
                end(begin(addr, path="/ready"))
                check(call(addr, user, "unknown", payload)["state"] == "done", "durable replay")
                check(len(call(addr, user)) == 3, "durable list")
                wait_pool(addr, 2)
            process.terminate()
            check(process.wait(timeout=2) == 0, "restart shutdown")
        reconcile(sql, 3)
        data = (root / (label + ".log")).read_bytes()
        check(user.encode() not in data and secret not in data, "sensitive restart diagnostics")
    print("pressure policy rejected before checkout; normal restart preserved three effects")


def run(root, images):
    users = Identity()
    user, other = users.issue(7), users.issue(8)
    payload = dict(message="private-recovery-marker", priority=1)
    with postgres(root, True, profile=True) as (pg, secret, ctl, watch), ExitStack() as stack:
        durability(watch)
        migrate(ctl)
        check(ctl("INSERT INTO jobs.stream (tenant) VALUES (7); SELECT 1") == "1", "tenant")
        trace = stack.enter_context(socket.socket(type=socket.SOCK_DGRAM))
        trace.bind(("127.0.0.1", 0))
        trace.settimeout(2)
        listener = stack.enter_context(socket.socket())
        listener.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        peer = Peer(root, listener)
        options = dict(TETRA_API_LOCAL="1", TETRA_DB_PORT=pg, TETRA_DB_CONNECTIONS="2",
                       TETRA_PEER_PORT=peer.port, TETRA_TRACE_PORT=str(trace.getsockname()[1]),
                       **users.public("ab"))
        origin = stack.enter_context(child(root, "origin", [images / "origin"], options, secret))
        check(line(origin, 10) == "ready", "origin start")
        front = stack.enter_context(child(root, "front", [images / "front"], {}))
        addr = ("127.0.0.1", int(line(front)))
        end(begin(addr, path="/ready"))

        def health():
            check(call(addr, None, path="/health") == {"ok": True}, "lost liveness")

        # End a real blocked session while the controller still owns the row. Then
        # stop the cluster, including both psql sessions. No transaction can escape.
        check(ctl("BEGIN; SELECT tenant FROM jobs.stream FOR UPDATE") == "7", "barrier")
        blocked = send(addr, user, "restart", payload)
        until(watch, WAIT, "1", .6)
        health()
        stopped = watch("SELECT pg_terminate_backend(pid, 500) FROM pg_stat_activity "
                        "WHERE wait_event_type='Lock' AND application_name='' "
                        "AND query LIKE '%jobs.submit%'")
        check(stopped == "t", "held operation")
        finish(blocked, 503)
        check(watch("SELECT count(*) FROM jobs.job") == "0", "escaped transaction")
        control(root, "-m", "fast", "stop")
        end(begin(addr, "probe"), 503)
        wait_pool(addr, 0)
        end(begin(addr, path="/ready"), 503)
        health()
        start = CLOCK()
        control(root, "-l", "postgres.log", "start")
        sql = monitor(root, stack, pg, secret)
        durability(sql)
        wait_pool(addr, 2)
        end(begin(addr, path="/ready"))
        check(CLOCK() - start < RECOVERY, "database recovery budget")
        reconcile(sql, 0)
        first = call(addr, user, "restart", payload)
        with peer.request() as (tls, path, body):
            check(path == b"/apply" and body["operation"] == first["id"], "first delivery")
            peer.apply(body)
            check(sql("BEGIN; SELECT attempt FROM jobs.outbox FOR UPDATE") == "1", "claim")
            peer.reply(tls, 200)
        held(addr, sql, "finish")
        reconcile(sql, 1)
        check(sql("BEGIN; LOCK TABLE jobs.outbox IN SHARE MODE; SELECT 1") == "1", "lock")
        held(addr, sql, "claim")
        check(wait_pool(addr, 2)["tetra_job_deferred_total"] == 0, "lost acknowledgement")
        check(call(addr, user, "restart", payload) == dict(first, state="done"), "replay")
        call(addr, other, path="/v1/jobs/" + first["id"], status=404)
        print("blocked operation aborted; outage 503; health 200; restart, replay and isolation",
              round(CLOCK() - start, 3), flush=True)

        # Keep the port bound but not listening until the first failed attempt is durable.
        listener.close()
        replacement = stack.enter_context(socket.socket())
        replacement.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        replacement.bind(("127.0.0.1", int(peer.port)))
        replacement.settimeout(3)
        start = CLOCK()
        second = call(addr, user, "outage", payload)
        until(sql, "SELECT count(*) FROM jobs.outbox WHERE attempt=1 AND finished IS NULL "
              "AND available < clock_timestamp() + interval '150 ms'", "1", 1)
        health()
        check(call(addr, user, path="/v1/jobs/" + second["id"]) == second, "pending job")
        replacement.listen(2)
        peer.listener = replacement
        for route, status in ((b"/lookup", 404), (b"/apply", 200)):
            with peer.request() as (tls, path, body):
                check(path == route and body["operation"] == second["id"], "retry order")
                if status == 200:
                    peer.apply(body)
                peer.reply(tls, status)
        reconcile(sql, 2)
        check(CLOCK() - start < RECOVERY, "peer recovery budget")
        check(sql("SELECT sum(attempt) FROM jobs.outbox") == "3", "attempts")
        check(len(peer.applied) == 2 and sum(peer.submissions.values()) == 2, "effect count")
        print("peer outage; lookup 404 then apply; two effects, three claims",
              round(CLOCK() - start, 3), flush=True)

        disconnect(addr, sql, user, payload, peer)
        wait_pool(addr, 2)
        until(sql, IDLE, "2")
        for proc in (front, origin):
            proc.terminate()
            check(proc.wait(timeout=2) == 0, "termination")
        report = drain(trace)[-1]
        check(report["claims"] == report["acknowledged"] == 4, "worker accounting")
        check(report["canceled"] == 4, "client termination accounting")
        check(not report["deadline"] and not report["deferred"], "unclean exit")
        reconcile(sql, 3)
        # Force real WAL replay after acknowledged effects; a clean shutdown would
        # checkpoint the cluster and conceal a lost durable commit.
        control(root, "-m", "immediate", "stop")
        control(root, "-l", "postgres.log", "start")
        sql = monitor(root, stack, pg, secret, "replayed")
        durability(sql)
        reconcile(sql, 3)
        check("redo starts at" in (root / "postgres.log").read_text(), "no WAL replay")
        print("database crash recovery retained all jobs, acknowledgments and events")
        relaunch(root, images, sql, pg, secret, users, payload)
        for name in ("front", "origin"):
            data = (root / (name + ".log")).read_bytes()
            for marker in (secret, user.encode(), other.encode(), payload["message"].encode()):
                check(marker not in data, "private log field")


if __name__ == "__main__":
    os.umask(0o077)
    cc, images = (Path(s).resolve() for s in sys.argv[1:])
    signature = verify(cc, images)
    root = Path(tempfile.mkdtemp(dir=images, prefix="recovery-"))
    print(root, signature, sha(Path(__file__)), flush=True)
    run(root, images)
    check(verify(cc, images) == signature, "series changed")
