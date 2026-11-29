# Inactive protected v3 parity comparison

This is a comparison seam, not a verifier, an observer, or a required
check. It has no CLI, deployment configuration, provider credential,
upload, decoder for production witnesses, or publisher. The existing
v1/v2 and local v3 readers do not call it.

## What the protected caller must provide

- Independently selected raw v3 plan and approved contract pins, approved
  Git identities, and a private policy for each run. The policy selects
  the actual input, invocation and applicability digests each key owes.
  A family revision binds the approved child inventory, not the inputs
  actually executed. Approval and actual observation are separate.
- Two distinct custody-bound jobs: a canonical full run and a separately
  scoped advisory run on the same repository, candidate, base and tree.
  The advisory role requires its own approved v3 plan pin and coverage
  decision; the current planner does not produce a protected advisory
  plan. A partial advisory plan or an unresolved canonical family can
  contribute named observations without establishing overall parity.
- The existing [standard attestation and job custody boundary](test_all_provider_witness.md).
  It must authenticate the exact witness and bundle bytes before the
  protected observer's decoder is invoked. The witness carries the actual
  observed run start, terminal start/end, executed revisions, invocation
  and inputs, and measured applicability for each obligation. The attested
  time is only an upper bound on facts, never a substitute for a clock.
- An isolated observer, independently retained proof bytes, and an
  interpretation of those bytes for the exact obligation. The decoder and
  evidence validator belong to the protected caller. There is no default
  adapter from a local capture, hash, fixture, or candidate process.

## Comparison rules

A wrapper name has its own namespace; nested children use
`(family_id, id)`. Compare only exact common policies and report missing,
added and different verdicts, missed canonical failures, and applicable
approved exceptions by key. A missing or duplicate terminal is not
coverage. A matching exception requires the independent exception pin,
measured conditions and their proof; it is reported separately, not as a
passing terminal.

A process terminal needs its own exit and the exact invocation binding.
A named Go or cgo terminal needs its own event and corroborating bytes,
not a package or group exit. A local `reported-pass`, a digest of discarded
Go stdout, a pending row, or an unobserved skip cannot qualify. Native
proof needs the independently interpreted approved suite/validator inputs,
not a lone report digest. A separately bound failure can survive loss of
unrelated proof. An observed nonzero process exit can stand without its
report; a named failure or a zero-exit failure needs its own proof bytes.

First useful signal means the earliest qualified pass or failure on an
exact common key, measured from that arm's authenticated run start.
Exceptions, expected rows, total job duration, and missing starts produce
no timing. An incomplete arm can still report a bound failure, but overall
parity stays incomplete if either profile or its evidence is unresolved.

The current known-subset and active-top-level Go inventories do not
establish dynamic/runtime applicability. SWO-70's local sealed-inode
receipt and local times are not an authenticated process attribution:
inotify does not name the reader PID. Neither those receipts nor candidate
sidecars replace a candidate-insulated observer or exact provider job
custody. No real source authority, production approval, or parity follows
from the synthetic fixtures.
