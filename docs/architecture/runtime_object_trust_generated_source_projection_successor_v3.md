# Generated RTM source projection successor v3

This successor changes only the standalone-static V2 source-inventory treatment
of two generated RTM v1 Go inputs. It leaves the frozen RTM v1 wire format,
source-record kinds 1–4, manifest layout, declarations and runtime selection
unchanged. V2 stays opt-in. It grants no new origin or lifecycle authority.

The frozen `runtime_object_trust_manifest_v1.md` source-record rule at lines
935–946 still applies to V1 records: they bind complete file content. Kind 14
belongs only to the later V2 source inventory. Neither V1 self-output exclusion
at lines 921–924 nor its digest preimages change.

## Closed projection kind

Standalone-static V2 input kind 14 is `rtm-v1-generated-source-projection-v3`.
Class stays `Repository`. The existing `path`, `class`, `kind`, `bytes` and
`sha256` keys remain. `bytes` is the full, unchanged source-file length.
`sha256` is SHA-256 of the same-length canonical projection described below.
The record kind is also included in the existing V2 source-closure preimage.
There is no optional projection, inferred path, range supplied by a caller or
general masking interface. Other kinds and paths retain their existing checks.

Exactly these two identities must use kind 14:

- `repo/compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go`
- `repo/compiler/internal/runtimeobjecttrust/generated_denials_v1.go`

A missing, duplicate, relabeled, wrong-kind or extra projection row refuses.

## Exact bytes that depend on V2

RTM v1 source closures bind the complete current V2 generated Go file with its
ordinary whole-file source hash. That hash changes the encoded source digest,
each target's producer-set digest and each toolchain-contract digest. No V1
unit constructor consumes the V2 output as an instruction or declaration input.

For the Linux Go file, mask only the two hexadecimal digits of each byte literal
in these fields:

| Generated variable | Binary byte indexes |
| --- | --- |
| embeddedLinuxX64ManifestBytesV1 | [64,96), the toolchain-contract digest |
| embeddedLinuxX64ManifestBytesV1 | [160,192), the producer-set digest |
| embeddedLinuxX64ManifestDigestV1 | all 32 bytes |
| embeddedLinuxX64GeneratorSourceDigestV1 | all 32 bytes |
| embeddedLinuxX64ProducerSetDigestV1 | all 32 bytes |

This masks exactly 320 Go-source bytes: two digits for each of 160 binary bytes.

For the denial Go file, for each of the four canonical targets, mask only:

- [64,96) and [160,192) in `embeddedDenialManifestBytesV1`;
- all 32 bytes in `embeddedDenialManifestDigestsV1`.

This masks exactly 768 Go-source bytes: two digits for each of 384 binary bytes.
Target order remains macos-x64, windows-x64, wasm32-wasi, wasm32-web.

Replace each selected digit with ASCII `0`. Never replace `0x`, commas,
whitespace, identifiers, array types, target names, declarations, Code digests,
site metadata or any other character. Parsing requires the canonical lowercase
`0xhh` byte form, exact digest extents, all selected variables exactly once and
exact denial target order. Unknown identities and malformed syntax refuse.

## Joint coverage and binding

The projection alone cannot authorize the masked values. Before a projected
source closure or a repository audit succeeds, rebuild the complete existing
RTM v1 bundle from the current tree. Render both V1 Go files by the existing V1
construction. Require exact equality with both complete source files, including
every masked digit. V1 construction still hashes the complete V2 output; it
does not use this projection for that dependency.

Thus the V2 projection pins every unmasked byte, while the V1 construction binds
every masked value to V2 and the other existing V1 source inputs. A changed
masked byte that does not match the complete construction refuses. A changed
unmasked byte cannot retain the accepted projection hash. Existing startup
manifest/declaration comparisons and the source-regenerating V1 oracle remain.

Before compiling helpers, the bootstrap's source audit must check projection
hashes. Before executing the Python projection helper, it must check that
helper's complete raw bytes against its ordinary kind-4 source row. The host's
repeated source checks must use the same closed projection, and its full
source-closure construction must perform the complete V1 binding check. No new
unchecked executable source byte is authorized by the digest projection.

## Regeneration order and acceptance

Under the existing exclusive trust lock, one regeneration pass does:

1. Regenerate both V1 outputs against the current V2 output. This refreshes
   every unmasked V1 byte after any real constructor change.
2. Generate V2 from the V1 projections and verify the complete current V1 binding.
3. Regenerate both V1 outputs against the newly generated complete V2 output.

The last step changes only the classified digest digits when source inputs are
unchanged. Therefore all projection rows stay current. No generated file is
deleted to bootstrap the sequence, and no check is disabled during generation.

Two consecutive passes over unchanged source inputs must be byte-identical for
all generated Go and inventory outputs. Audit every current repository input;
never reduce the audit to an old row-count limit. Positive controls must pass
before byte-mutation cases. Both files need an unmasked one-byte refusal and a
masked one-byte refusal through the complete construction binding. The trust
oracle, startup checks and memory-runtime tests remain required.
