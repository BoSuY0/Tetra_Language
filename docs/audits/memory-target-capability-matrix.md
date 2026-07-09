# Memory Target Capability Matrix

Status: MPC-13 target claim boundary.

This matrix prevents linux-x64 memory production evidence from being reused as a
cross-target claim. Each row separates artifact production from runtime
execution, diagnostics, lowering, ABI/alignment evidence, and the maximum
memory claim level currently allowed for that target.

- **Target:** linux-x64
  - **Build:** yes
  - **Lower:** yes
  - **Run:** yes
  - **Raw diagnostics:** yes
  - **Region lowering:** yes/partial
  - **Alignment semantics:** yes
  - **Claim level:** production/host_runtime

- **Target:** linux-x86
  - **Build:** yes
  - **Lower:** yes
  - **Run:** no/host-dependent
  - **Raw diagnostics:** partial
  - **Region lowering:** partial
  - **Alignment semantics:** partial
  - **Claim level:** build_lower_only

- **Target:** linux-x32
  - **Build:** yes
  - **Lower:** yes
  - **Run:** no/host-dependent
  - **Raw diagnostics:** partial
  - **Region lowering:** partial
  - **Alignment semantics:** special
  - **Claim level:** build_lower_only

- **Target:** macos-x64
  - **Build:** yes
  - **Lower:** yes
  - **Run:** host-required
  - **Raw diagnostics:** host-required
  - **Region lowering:** host-required
  - **Alignment semantics:** host-required
  - **Claim level:** build_lower_only unless run

- **Target:** windows-x64
  - **Build:** yes
  - **Lower:** yes
  - **Run:** host-required
  - **Raw diagnostics:** host-required
  - **Region lowering:** host-required
  - **Alignment semantics:** host-required
  - **Claim level:** build_lower_only unless run

- **Target:** wasm32-wasi
  - **Build:** yes
  - **Lower:** yes
  - **Run:** runner-smoke if available
  - **Raw diagnostics:** safe-only
  - **Region lowering:** limited
  - **Alignment semantics:** wasm rules
  - **Claim level:** artifact/runtime tiered

- **Target:** wasm32-web
  - **Build:** yes
  - **Lower:** yes
  - **Run:** browser-smoke if available
  - **Raw diagnostics:** safe-only
  - **Region lowering:** limited
  - **Alignment semantics:** wasm rules
  - **Claim level:** artifact/runtime tiered

## Claim Rules

- `production/host_runtime` is currently limited to linux-x64 memory production
  reports that pass the release smoke, validator, benchmark, and audit gates.
- `build_lower_only` means the compiler may build and lower artifacts for that
  target, but the row does not claim production runtime memory behavior.
- `build_lower_only unless run` means macOS and Windows require target-host
  runtime evidence before any runtime memory claim can be made.
- `artifact/runtime tiered` means wasm artifacts may be built and lowered, but
  runtime claims depend on an explicit WASI runner or browser smoke for the
  target and stay within the safe-only/limited memory surface.
- `no cross-target memory production claim without target evidence`: a passing
  linux-x64 memory report does not prove linux-x86, linux-x32, macOS, Windows,
  wasm32-wasi, or wasm32-web runtime memory behavior.

## Validator Rejections

The target validators reject:

- runtime memory claims on build-only targets;
- raw diagnostics claims on targets without raw diagnostics evidence;
- region lowering claims without lowered artifact evidence;
- alignment claims without target-specific ABI evidence.

## Non-Claims

This matrix does not claim target parity, production raw diagnostics outside
linux-x64, full region lowering parity, broad actor/runtime parity, or memory
performance parity across targets.
