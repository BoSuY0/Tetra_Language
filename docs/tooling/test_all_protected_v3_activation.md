# Protected v3 witness format and activation boundary

This is an inactive format for an authorized observer, not a public
interface. No observer, artifact lookup, signing config, or publisher
is wired. The v1/v2 commands and local v3 comparison remain unchanged.

## Private versioned witness

The only accepted envelope schema is
`tetra.test-all.protected-witness.v3.v1`. It contains an exact identity
object and terminal array; an authenticated run start and a separately
retained failure are optional. The protected caller loads the
independently retained raw v3 plan and approved contract first. Then
the existing certificate verifier and exact job-to-witness-and-bundle
custody gate authenticate the same bytes before this decoder is called.
The decoded identity must match that expected repository, job, run and
attempt, observer, candidate, base and tree, profile, target, and raw
plan, contract and environment digests before any terminal is considered.

The envelope is bounded to 8 MiB and 16,000 terminal records. Unknown
keys, null values, ambiguous JSON and unsupported envelopes fail closed.
Within a well-formed envelope, invalid or duplicate terminal records
are refused, preventing profile completion without erasing an independently
bound failure. Rows use exact `(family_id, id)` and carry the supplied
executed revision, input, invocation and applicability digests, mode,
target and actual times. An unknown key or a terminal outside the
authorized observed time window cannot qualify. Missing run start means
no first-signal timing; it is never filled from the plan or job duration.

A process owns its own exit. A named event owns only its own action and
proof reference; it cannot carry a process or group exit. An approved
exception needs its exact policy pin and observed condition proof, not
an exit or skip label. The decoder doesn't interpret evidence bytes,
attest the facts, or close gaps in either profile. The protected
reconciler still needs independent semantic validators for the exact
artifacts. Do not convert candidate sidecars, reported canonical Go
outcomes, hashes of discarded stdout, or local SWO-70 timings into this
format as protected facts. A candidate-insulated observer that measures
and attributes those facts, and independent authenticated job custody,
do not exist in this slice.

## Controlled activation and rollback

The tracked baseline is [`ci.yml`](../../.github/workflows/ci.yml):
`test` runs `scripts/ci/test.sh` in the canonical Linux x64 matrix,
`test-all-quick-linux` runs the quick wrapper, and
`stabilization-linux` runs the stabilization wrapper.
[`full-platform-ui-runtime.yml`](../../.github/workflows/full-platform-ui-runtime.yml)
defines the `target-host-ui-runtime` matrix and its
`full-platform-ui-runtime-gate-linux` fan-in gate.
These workflow files request read-only contents permission. They are
unchanged; their job definitions do not tell us which contexts live
branch or organization rules currently require. Do not infer protection
settings from this checkout or from report-upload steps.

1. Authorize a separate, candidate-insulated observer and protected
   storage. Provision independently pinned verifier/root and exact
   signer, source and job custody; approve the paired canonical and
   advisory scopes independently. Establish actual scoped observations,
   bounded evidence formats and semantic validators before emitting a
   witness. Do not change the tracked baseline jobs or their permissions.
2. Separately authorize an observational shadow on the exact same
   candidate and tree. Keep existing checks authoritative and publishing
   disabled. Measure named misses, approved exceptions, unavailable
   evidence and actual first useful signals against both recorded arms.
   Review real coverage and false negatives before considering promotion;
   synthetic fixtures, known subsets and unresolved profiles do not pass.
3. After reviewed parity, verify the live protection settings separately
   and get explicit approval for a dedicated publisher and a distinct
   check context. Scope its write authority to the new path. Do not
   replace, rename, weaken or bypass an existing required check as part
   of activating the shadow.
4. If custody, provenance, parity or scope stops holding, fail closed.
   Disable the new observer/publisher path and revoke only its authority
   using the approved controls. Keep prior evidence, tracked jobs and
   existing required contexts intact. Re-enabling the new path needs
   renewed authorization and verified parity.
