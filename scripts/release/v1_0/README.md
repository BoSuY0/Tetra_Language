# scripts/release/v1_0

`gate.sh` is the v1.0 release gate entrypoint.

Run the local release gate on a clean Linux x86-64 checkout:

```sh
bash scripts/release/v1_0/gate.sh
```

The gate requires `v1.0.0`. It compares archive hashes across two builds and installs the
Linux x64 archive outside the checkout. It checks all six apps, WASI, both QEMU architectures,
the Linux driver guest, LSP, and the SEC-001 to SEC-004 regressions. It also runs the 24 local
Actor checks, including the 10,240-Actor RSS soak. Read `actor-local-audit.json` and
`portfolio/result.txt` in the printed report directory. The gate has a 15-minute time limit.

For just the installed portfolio checks, use `--phase9`. Add `--candidate` only to check
older version metadata. That lane does not produce a local release verdict.

Use a prepared Linux guest kernel that matches the module tree and enables UIO and VFIO.
Set `TETRA_DRIVER_KDIR` and `TETRA_DRIVER_KERNEL` as needed. Install the QEMU, EFI, GRUB,
and initramfs tools listed in the [driver guide][phase9-drivers].
Set `TETRA_QEMU_AARCH64` if the ARM64 userspace runner is not named `qemu-aarch64-static`.
The other legs need GDB, PostgreSQL, OpenSSL, Node, socat, Vulkan/XCB development files, and Xvfb.
The studio check uses an installed Vulkan driver. The cluster check uses the Tetra portfolio
broker and disposable mTLS credentials. The security lane also runs the existing broker tests.
The security lane builds the native actor and consent probes with the installed compiler in the
isolated directory. The studio check verifies that the native presenter rejects over-limit
frames before it reads their bodies, and that the installed CLI refuses the retired IPC sidecar.
The older IPC tests remain as source regressions. Python runs the test harness only.

The local gate checks macOS and Windows archives without running their executables. Native
execution on those systems belongs to external CI. Independent multi-host benchmarks and
external security signoff also remain open. Use `--external-evidence` for the original wider
signoff workflow. A local pass does not satisfy V1-086 or publish a release.

[phase9-drivers]: ../../../docs/guides/baremetal-and-linux-drivers.md

The old numbered roadmap validators and orchestration scripts are archived
in Git at `dcd0dd969`. The unnumbered `validate-v1-roadmap.py` remains for
historical contract tests. It is outside the release gate.

This directory also owns the v1.0 release evidence helpers:

- `api-diff.sh`
- `binary-size.sh`
- `reproducible-build.sh`
- `security-review.sh`
- `wasi-smoke.sh`
- `web-smoke.sh`
- `validate-v1-roadmap.py` — validates the adjudicated task DAG, decisions,
  canonical contract preimages, typed task I/O and authority manifest.
- `replay-v1-authority.py` — digest-verifies the manifest allowlist and replays
  it only into a clean detached disposable worktree whose HEAD exactly equals
  `audit_parent`.

Roadmap authority validation is read-only. Authority replay treats the whole
disposable worktree as its transaction boundary: any failure or interruption
invalidates that worktree, which must be discarded rather than resumed. It
rejects an attached branch, wrong HEAD, dirty destination, overlapping paths,
symlink/non-regular source or destination and a stale temporary replay file.
Neither helper publishes a release, consumes credentials or satisfies
`A7-RC`/`A7-FINAL`.

Keep v1.0-specific release behavior in this directory. Do not add root-level
compatibility wrappers under `scripts/`.
