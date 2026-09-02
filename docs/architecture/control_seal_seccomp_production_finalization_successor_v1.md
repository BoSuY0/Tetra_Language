# Control-seal seccomp production-finalization successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v67.json`
- SHA-256: `586b08406d622f453d8a009d7e275bfe53052c949967febd77197be02d43998b`

## Observed contradiction

The V67 `V1-042S` evidence sequence cannot produce the receipt that its final
verifier requires:

1. `V1-042S.tdd.4` writes
   `reports/v1_0/security/control-seal-seccomp-compiler-contract.v2.json`
   with status `COMPILED` and evidence mode `SYMBOLIC_COMPILE_ONLY`.
2. `V1-042S.tdd.5` writes three final-ELF resolved policies. It does not
   update the compiler receipt.
3. `V1-042S.tdd.6` requires that same compiler receipt to have status
   `PASS`, evidence mode `REAL_PINNED_KERNEL`, 32 verified kernel
   installations, final program roots, resolved roots, an independent oracle,
   and a bound negative campaign.
4. V67 has no producer that can create that production receipt. Reusing the
   symbolic path for a later producer would also require an in-place overwrite.

The sequence fails for every environment. A restamp, schema reinterpretation,
simulated kernel result, hidden provider, producer-verdict reuse, or receipt
overwrite cannot repair it.

## Successor transaction

V68 keeps symbolic and production evidence in separate immutable outputs:

- `V1-042S.tdd.4` compiles 32 objects and writes
  `reports/v1_0/security/control-seal-seccomp-symbolic-compiler-contract.v2.json`.
- `V1-042S.tdd.5` resolves the exact candidate, worker, and controller
  policies from the final call-site manifest.
- `V1-042S.tdd.6` is an explicit `finalize` command. It consumes the policy
  template, call-site manifest, object directory, three exact resolved-policy
  files, symbolic receipt, and independent oracle through named arguments. It
  installs and verifies all 32 materialized programs in fresh child processes.
  It also runs and binds the negative campaign. Only then can it write
  `reports/v1_0/security/control-seal-seccomp-compiler-contract.v2.json` with
  status `PASS` and evidence mode `REAL_PINNED_KERNEL`.
- `V1-042S.tdd.7` independently validates the production receipt and writes
  `reports/v1_0/kernel/control-seal-seccomp-final.v1.json`.

Each command has one disjoint output path. No command overwrites an ancestor
receipt. The task graph, task-I/O graph, command-output edges, proof claims,
evidence requirements, mutation selectors, local-output catalog,
output-content registry, invalidation closure, and active manifest carry the
same ordering and ownership.

## Negative contract

The transaction fails closed if it consumes a symbolic receipt as production,
overwrites either receipt, infers a manifest, object tree, resolved policy,
oracle, or kernel input, omits or fabricates any kernel installation, reuses a
producer verdict, omits the negative campaign, runs the final verifier before
the production receipt, or repairs only part of the authority projection.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V68 invalidates exactly that
phase and its transitive descendants. It preserves completed implementation
outside that closure and all immutable V67 predecessor bytes. The next
canonical phase remains `V1-042S#implementation`.
