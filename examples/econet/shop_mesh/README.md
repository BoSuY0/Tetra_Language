# Shop mesh

Run these commands in this directory on Linux x64. The cluster needs the system
C linker and OpenSSL. Both modes load the same four signed service Todexes.

```sh
tetra check gateway
tetra net up --topology=local
```

In another terminal, in this directory:

```sh
tetra net call checkout 42 4
tetra net call checkout 5 4
tetra net call checkout 42 20
tetra net status
tetra net trace
```

Expect 28, -1 (customer), and -2 (stock). Stop with Ctrl+C. Repeat with
`tetra net up --topology=cluster`. A local request owns one island. Calls
between services use native arguments in one Tetra process. In the cluster
each actor runs a separate executable. It accepts loopback TLS 1.3 requests
from the supervisor and declared callers. Each start issues a temporary CA
and identities valid for just under two hours. Restart or deploy before expiry.

The wire profile supports up to twelve signed 32-bit words per request:
`Int` arguments and public records of public `Int` fields. Replies are
nonthrowing `Int` values. The host rejects other signatures before launch.
Service methods use ordinary effect, budget, and `where` checks. Requests
have bounded queues and deadlines. The supervisor restarts failed actors
without replaying the last transaction.

## Job status

This example also exposes a **versioned application protocol**, JS 2.1. It does not
change the compiler ABI. The locked jobstatus package sends a bounded list of status
records and returns a typed Summary or a Fault. The monitor handles only already
authorized status pages. The gateway computes totals. It does not fetch tenant data,
authenticate end users, or accept bearer credentials.

Run from the repository root with a private compiler and work directory:

```sh
env PATH='' "$cc" build -O2 -I tetra-compiler -I . \
    -o "$work/compose" tools/backend_workspace/compose.t4
env PATH='' "$cc" build -O2 -I tetra-compiler -I . -I testdata/selfhost -l ssl -l crypto \
    -o "$work/mesh-test" testdata/selfhost/backend_mesh.t4
env -i PATH='' "$work/mesh-test" "$cc" "$work" "$work/compose"
```

The executable example is [monitor.t4](../../services/tetra-api/monitor.t4). Create
one client with `jobs.open()`. Call `jobs.activate(client, port)` before using
`try jobs.report(client, page)`. Close it once with `jobs.close(client)`. Use a
dedicated owner, outside the HTTP reactor. For a generated local island host, port zero
uses its 64-byte request/reply pipes. The example harness relays whole frames, with a
four-second outside deadline. On a failed pipe, tear down both ends. Positive ports
select a loopback TLS gateway. There is no fallback to plaintext.

- Call status_profile with schema 0x4a530201, feature mask 15 (record, string, list,
  result), two items, eight bytes per string and twelve words. Require 0x0f02080c
  before activation. Reject other layouts, feature sets and limits.
- job_status carries the schema, agreement, tenant and count, then two records of
  position, byte count and eight zero-padded big-endian bytes. One or two positions
  must be positive and increasing. Only pending, done and failed are valid. Clear the
  unused record. The receiver checks the profile again, including all padding.
- Replies use 0x4a530000 plus three low nibbles counting pending, done and failed
  respectively. Their sum must equal the list length. Negative values indicate
  incompatible (-1) or malformed (-2) input. Never return transport errors as totals.
  Change the schema on any incompatible edit. A matching Eco history or package version
  alone cannot activate a peer.


### Renew a test monitor

The same native mesh test runs the renewal checks after the pipe and supervisor checks.
Use an isolated directory with mode 0700. Stage node.pem, node.key, ca.pem and crl.pem
as one generation while the monitor is idle. Call activate with the candidate port.
The client checks the new material on a live read-only profile exchange before closing
the previous context. A failed reload leaves that context available. Every report makes
a fresh mutual TLS connection. If its original trust, CRL, or credential is no longer
valid, a report fails. Do not keep using a generation known to be compromised. Close
the client if its replacement cannot be installed. No automatic replay or downgrade.

Roles use exact DNS SANs (control.mesh and gateway.mesh). The mesh disallows wildcard
and subject-only matches using [OpenSSL](https://docs.openssl.org/3.6/man3/X509_check_host/).
A gateway process reads its identity on start. Rotate a gateway by probing another
process before switching, not by overwriting active files. The fixture uses system
OpenSSL to issue one-day disposable certificates, expired controls and signed CRLs.
It removes the test keys after the checks. Never use a real identity for this test.


## Change a service

Run `tetra eco commit --root billing -m baseline`. It prints the revision and
the contract pin. Each `services:` line in the caller's Capsule names a
workspace service, a version constraint and the approved pin. The pin covers
the public types, methods, effects and permissions. Review changes with
`tetra eco diff --root billing OLD NEW` before updating a pin. Changes to
field order or types, increased permissions and new effects cause a nonzero
exit. `tetra net deploy` builds and probes a new generation before switching.
It also compares against the running contracts, even if the pins have changed.

## History

Inside a member directory, use `tetra eco branch NAME [BASE]` to create or
select a branch. This moves the history cursor and never overwrites source.
Use `tetra eco log [REV]` and `tetra eco merge REV` for a fast-forward.
If revisions diverge, resolve the source and use `tetra eco merge --resolved REV`
to compile and sign a two-parent revision. The local object directory is
`.tetra/eco`. Objects include the signed TSIR, checked interface and permission map.

`tetra eco push PATH` and `tetra eco mirror PATH` export the reachable history.
`tetra eco pull PATH` checks all hashes, signatures, program proofs and ancestry
before advancing the branch. A path can be a local pack, an HTTPS GET/PUT
endpoint, or an SSH URL for SFTP. Use `--trust-signer sha256:DIGEST` before the
path to accept another development signer. Only transfer approved content.
