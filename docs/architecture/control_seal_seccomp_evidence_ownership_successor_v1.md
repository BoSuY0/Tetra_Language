# Control-seal seccomp evidence-ownership successor v1

Owner: `V1-100`

Immutable predecessor:

- `docs/contracts/release/v1-authority-manifest.v66.json`
- SHA-256: `555befeb276d1f52afad9fec1c236aca7c04bd0dc351b4f0baa483621e02b492`

Recovered decision source:

- `.workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/ADR-CONTROL-SEAL-EVIDENCE-V1.md`
- SHA-256: `9646430c61d92ef9b583d30706811c30e11fe6ad5cec8e94419585732f22e713`

Four independent retained repository-local cache copies had the same decision
digest. V67 binds the recovered exact bytes as a manifest source. It does not
infer or rewrite the decision.

## Observed contradictions

V66 cannot complete `V1-042S` under one coherent task transaction:

1. `reports/v1_0/security/seccomp-compiler-contract.v2.json` is the read-only
   `V1-041P` evidence envelope. The `V1-042S.tdd.4` command overwrites that path
   with a raw `tetra.seccomp.compiler-contract.v2` receipt. The
   `V1-042S.tdd.6` command then reads the incompatible raw schema from the same
   path.
2. V66 assigns the seccomp object tree, three resolved policies, and final
   policy receipt to the implementation producer. The commands that create
   those artifacts are evidence commands.
3. V66 makes two normative seccomp inputs available only during evidence even
   though the implementation producer must create them before evidence starts.
4. V66 models four Go packages and one fixture collection as exact files. They
   are recursive directory trees.
5. The Go selector `^TestControlSealSuccessorSemantic$` matches zero tests. The
   governed source contains 14 applicable named semantic tests.
6. The successor verifier command uses unsupported option `--repo`. It accepts
   `--root`. V66 also omits the exact governing decision bytes from its manifest
   source closure.

These defects make a green V66 phase either impossible or false. A restamp,
schema reinterpretation, compatibility fallback, simulated artifact, or
zero-test result cannot repair them.

## Phase-correct successor transaction

V67 preserves the `V1-041P` evidence envelope as a read-only input. It adds the
distinct raw compiler receipt:

`reports/v1_0/security/control-seal-seccomp-compiler-contract.v2.json`

The transaction has these exact producer bindings:

1. `V1-042S.tdd.4` owns the raw compiler receipt and
   `reports/v1_0/security/seccomp-objects-v2`.
2. `V1-042S.tdd.5` owns the candidate, worker, and controller resolved policies
   under `reports/v1_0/kernel`.
3. `V1-042S.tdd.6` owns
   `reports/v1_0/kernel/control-seal-seccomp-final.v1.json`.
4. The two versioned seccomp call-site and policy-template JSON inputs are
   implementation outputs. Their availability and consumption phase is
   implementation.
5. `tools/cmd/capture-terminal-seal`,
   `tools/cmd/project-control-seal-archive`,
   `tools/cmd/validate-terminal-seal`, `tools/internal/controlseal`, and
   `tools/scriptstest/release_v10/testdata/control_seal_v3_runtime` are
   recursive trees with canonical tree digests.
6. The verifier uses `--root .`.
7. The semantic Go command uses this exhaustive selector:

   `"^(TestControlSealSuccessor.*|TestControlSealEvidenceV1.*|"`
   `"TestCaptureWorkerStartV2GoldenIsLiteralAndExact)$"`

The task graph, task-I/O graph, command-output edges, local-output catalog,
proof claims, evidence requirements, mutation selectors, output-content
registry, and manifest source closure carry the same bindings.

## Negative contract

The transaction fails closed if it overwrites or reinterprets the `V1-041P`
evidence envelope, aliases the raw receipt to that envelope, assigns an
evidence artifact to the implementation producer, delays a normative seccomp
input until evidence, models a package as one file, uses an unsupported
verifier option, selects zero tests, omits the recovered decision source, or
repairs only part of the authority projection.

## Invalidation and continuation

The repair source is `V1-042S#implementation`. V67 invalidates exactly that
phase and its transitive phase descendants. It preserves
`V1-042#implementation`, all earlier completed implementation outside the
closure, and immutable V66 predecessor bytes. The next canonical phase remains
`V1-042S#implementation`.
