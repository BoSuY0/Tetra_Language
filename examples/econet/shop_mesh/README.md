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
change the compiler ABI. The caller sends a bounded list of status records and
gets a count for each state. The caller must be authorized before it sends a page. The
gateway computes totals. It does not fetch tenant data, authenticate end users, or accept
bearer credentials. A client is not part of this example.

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
