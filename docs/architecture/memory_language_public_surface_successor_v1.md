# Memory language public-surface successor v1

Status: `DECIDED`.

Owner: `V1-100`.

Predecessor authority:
`docs/contracts/release/v1-authority-manifest.v49.json`.

Successor authority:
`docs/contracts/release/v1-authority-manifest.v50.json`.

## Reproduced defect

V49 requires `V1-022` to prove that docs and examples expose only the frozen
Memory language API. Its task-I/O contract does not grant writable ownership
of the current user guides, the `lib/core/io/io.tetra` doctest, or the five
root `__rt` actor sources that mirror the compiler-owned runtime sources.
Those files still expose or call the removed public `core.alloc_bytes` entry.

V49 also leaves the recursive `examples` tree outside `V1-023I`, even though
runnable example migration requires the provider-backed owner-return behavior
that `V1-022` explicitly cannot claim. Treating those paths as undocumented
side effects would bypass producer, mutation, evidence, and seal closure.

## Successor decision

V50 assigns the ten exact current user-guide, doctest, validator, and runtime
mirror paths to `V1-022#implementation`. Each is an implementation output of
`V1-022.implementation_producer.0`, receives a closed declared-output proof and
mutation family, and is propagated through every later recursive tools
consumer. The V1-022 done claim now names the current user guides and core
doctests exactly; runnable repository examples remain closed.

V50 assigns the recursive `examples` tree to
`V1-023I.implementation_producer.0`. V1-023I must migrate every runnable source
to the frozen raw owner API after actual provider-backed allocation and
owner-return execution are available. `V1-094` consumes the resulting tree
through the exact `authority-baseline -> V1-023I -> V1-080` producer closure.

V50 refreshes versioned selectors, expands the closed output mutation corpus,
recomputes the complete task-semantic, proof, evidence-dispatch, catalog,
registry, generation, and manifest digest closure, and invalidates exactly the
218 descendants of `V1-022#implementation`. Completed predecessor
implementations remain reusable; product evidence descendants do not.

No V49 artifact is edited or restamped. No public `core.alloc_bytes` alias,
compatibility producer, substitute evidence, simulated external capability, or
early runtime execution claim is admitted.
