"""Local Ed25519 principals, multitenant jobs and durable state checks."""

import base64
from contextlib import contextmanager
import http.client
import json
import os
from pathlib import Path
import socket
import subprocess as sp
import sys
import tempfile
import time

from cryptography.hazmat.primitives.asymmetric.ed25519 import Ed25519PrivateKey

from backend_order import API, check, child, line, postgres
import backend_peer
import backend_events


def encode(data):
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


class Identity:
    def __init__(self):
        self.keys = {k: Ed25519PrivateKey.generate() for k in ("a", "b")}

    def public(self, slots):
        return {"TETRA_JWT_" + key.upper(): encode(self.keys[key].public_key().public_bytes_raw())
                for key in slots}

    def issue(self, tenant, slot="a", alg="Ed25519", **extra):
        now = int(time.time())
        claims = dict(iss="local-fixture", aud="tetra-api", tenant=tenant, iat=now,
                      exp=now + 600, scope="jobs:write")
        claims.update(extra)
        header = dict(typ="at+jwt", alg=alg, kid=slot)
        body = ".".join(encode(json.dumps(d, separators=(",", ":")).encode())
                        for d in (header, claims))
        return body + "." + encode(self.keys[slot].sign(body.encode("ascii")))


def migrate(control):
    source = (API / "migrations/001_jobs.sql").read_text()
    check(control(source + "\nSELECT 1") == "1", "migration")


@contextmanager
def serve(work, label, pg, secret, identity, keys="ab", **config):
    env = dict(TETRA_DB_PORT=pg, **identity.public(keys), **config)
    with child(work, label, ["./backend"], env, secret) as p:
        addr = ("127.0.0.1", int(line(p, 8)))
        yield addr, p
        if p.poll() is None:
            p.terminate()
            check(p.wait(timeout=2) == 0, "failed graceful exit")


def send(addr, token, key=None, data=None, path="/v1/jobs", headers=None):
    conn = http.client.HTTPConnection(*addr, timeout=4)
    fields = dict(headers or {})
    if token:
        fields["Authorization"] = "Bearer " + token
    if key is not None:
        fields["Idempotency-Key"] = key
    if data is not None:
        fields["Content-Type"] = "application/json"
        conn.request("POST", path, json.dumps(data), fields)
    else:
        conn.request("GET", path, headers=fields)
    return conn


def finish(conn, status=200):
    try:
        with conn.getresponse() as r:
            data = r.read()
            check(r.status == status, f"expected {status}, actual {r.status}")
            if status != 200:
                check(not data, "private error details exposed")
                return None
            return json.loads(data)
    finally:
        conn.close()


def call(*args, status=200, **options):
    return finish(send(*args, **options), status)


def check_auth(addr, identity):
    now = int(time.time())
    tokens = [None, "malformed", Identity().issue(1), identity.issue(1, alg="EdDSA"),
              identity.issue(1, exp=now - 1), identity.issue(1, iat=now + 100),
              identity.issue(1, exp=now + 4000), identity.issue(1, aud="wrong"),
              identity.issue(1, iss="wrong"), identity.issue(1, scope="unrecognized"),
              identity.issue(0), identity.issue(1, unexpected=2)]
    for token in tokens:
        call(addr, token, status=401)
    token = identity.issue(1)
    call(addr, token, headers={"authorization": "Bearer " + token}, status=401)
    read_only = identity.issue(1, scope="jobs:read")
    check(call(addr, read_only) == [], "empty initial page")
    call(addr, read_only, "key", {"message": "restricted", "priority": 2}, status=403)
    print("13 unauthenticated, 1 permission rejection and read-only access")


def write(addr, identity, ctrl, sql):
    one, two = identity.issue(1), identity.issue(2, "b")
    body = dict(message="private-job-marker", priority=1)
    for key, data in ((None, body), ("bad key", body), ("x" * 65, body),
                      ("key", {"message": "missing"}), ("key", dict(body, tenant=2)),
                      ("key", dict(body, priority=10))):
        call(addr, one, key, data, status=400)
    # Hold the tenant row to guarantee overlap of same-tenant replays.
    ctrl("INSERT INTO jobs.stream(tenant) VALUES(1); BEGIN; "
         "SELECT tenant FROM jobs.stream WHERE tenant=1 FOR UPDATE")
    a = send(addr, one, "same", body)
    b = send(addr, two, "same", body)
    right = finish(b)
    c = send(addr, one, "same", body)
    deadline = time.monotonic() + 0.7
    while sql("SELECT count(*) FROM pg_stat_activity WHERE wait_event_type='Lock'") != "2":
        check(time.monotonic() < deadline, "no overlapping matching-key requests")
    ctrl("COMMIT; SELECT 1")
    left = finish(a)
    check(left == finish(c) and left["id"] != right["id"], "tenant idempotence")
    check(left["position"] == right["position"] == 1, "private cursor")
    check(set(left) == {"id", "state", "position"} and left["state"] == "pending", "status")
    check(left == call(addr, one, "same", dict(reversed(list(body.items())))), "canonical replay")
    call(addr, one, "same", dict(body, priority=2), status=409)
    for tenant, item, other in ((one, left, two), (two, right, one)):
        path = "/v1/jobs/" + item["id"]
        check(call(addr, tenant, path=path) == item, "typed read")
        call(addr, other, path=path, status=404)
        check(call(addr, tenant) == [item], "isolated list")
    check(sql("SELECT count(*) FROM jobs.outbox") == "2", "duplicate event")
    ctrl("""CREATE FUNCTION reject_entry() RETURNS trigger LANGUAGE plpgsql AS $$
        BEGIN RAISE EXCEPTION 'fixture rollback'; END $$;
        CREATE TRIGGER reject_entry BEFORE INSERT ON jobs.outbox FOR EACH ROW
        EXECUTE FUNCTION reject_entry(); SELECT 1""")
    call(addr, one, "retry", body, status=503)
    check(sql("SELECT count(*) FROM jobs.job") == "2", "partial rollback")
    check(sql("SELECT count(*) FROM jobs.change") == "2", "rolled back event")
    ctrl("DROP TRIGGER reject_entry ON jobs.outbox; SELECT 1")
    extra = call(addr, one, "retry", body)
    check(extra["position"] == 2, "rolled back cursor")
    lost = send(addr, two, "unread", body)
    deadline = time.monotonic() + 1
    count = "SELECT count(*) FROM jobs.job WHERE tenant=2 AND operation='unread'"
    while sql(count) != "1":
        check(time.monotonic() < deadline, "write did not commit")
    lost.close()
    check(call(addr, two, "unread", body)["position"] == 2, "lost-response replay")
    check(sql(count) == "1", "durable duplicate")
    check(call(addr, one, path="/v1/jobs?after=1&limit=1") == [extra], "keyset")
    check(call(addr, one, path="/v1/jobs?limit=1") == [left], "first page")
    for args in ("after=-1", "limit=0", "limit=9", "limit=1&limit=1"):
        call(addr, one, path="/v1/jobs?" + args, status=400)
    print("two tenants, three overlapping writes, canonical replay, conflict and rollback")
    return one, two, body


def run(cc, work, flags):
    cmd = [cc, "build", *flags, "-O2", "--actor-workers=1", "-l", "ssl", "-l", "crypto",
           "-o", work / "backend", API / "main.t4"]
    print(" ".join(map(str, cmd)), flush=True)
    sp.run(cmd, check=True, timeout=30, env={"PATH": ""})
    identity = Identity()
    with postgres(work) as (pg, secret, ctrl, sql):
        migrate(ctrl)
        with serve(work, "jobs", pg, secret, identity) as (addr, _):
            check_auth(addr, identity)
            one, two, body = write(addr, identity, ctrl, sql)
        with serve(work, "rotated", pg, secret, identity, "b") as (addr, _):
            call(addr, one, status=401)
            check(len(call(addr, two)) == 2, "key rotation lost tenant")
            check(len(call(addr, identity.issue(1, "b"))) == 2, "new key rejected")
        backend_peer.exercise(work, pg, secret, identity, sql, serve, call)
        backend_events.exercise(work, pg, secret, identity, ctrl, serve, call)
        for path in work.glob("*.log"):
            data = path.read_bytes()
            check(all(word not in data for word in
                      (secret, one.encode(), two.encode(), body["message"].encode())), "leak")
        print("key rotation and secret scan passed")


if __name__ == "__main__":
    os.umask(0o077)
    root = Path(tempfile.mkdtemp(dir=sys.argv[2], prefix="jobs-")).resolve()
    print(root, flush=True)
    run(Path(sys.argv[1]).resolve(), root, sys.argv[3:])
