# Standard Library Guide

Status: user guide for release-covered stdlib expectations.

The stable module list and examples are documented in `docs/spec/standard_library/stdlib.md`. Module
naming and versioning rules are documented in
`docs/spec/standard_library/stdlib_naming_versioning.md`. The current support boundary is
`docs/spec/core/current_supported_surface.md`. The production backend web stack and its
runtime/server API are summarized in `docs/user/platform/backend_web_platform.md`.

## Finding Stable Modules

Stable modules live under `lib/core`. Experimental or lower-level modules must not be described as
stable release APIs unless the current release checklist and
`docs/spec/core/current_supported_surface.md` include fresh evidence for them.

Stability labels used below:

- `stable helper`: release-covered helper behavior for the current profile.
- `capability-bound helper`: release-covered helper that still requires matching `uses` effects and
  capability tokens at call sites.

## Generated Docs Naming Policy

Generated docs use a dotted module path for files that declare `module ...`. For example, stable
stdlib modules render as `lib.core.<name>`, experimental stdlib modules render as
`lib.experimental.<name>`, and smoke files that declare modules render as names like
`examples.cli.core.data.core_math_smoke`.

- stable stdlib modules render as `lib.core.<name>`
- experimental stdlib modules render as `lib.experimental.<name>`

Generated docs use a portable file path for source files without a module declaration. Those entries
remain spelled with slashes, such as `examples/cli/flow/flow_hello.tetra`. Treat dotted `examples.*`
headings as module names and `examples/...` headings as file paths; both forms can appear in one
generated docs run.

## Stable Module Choices

- **Need:** RFC 4648 base64 with canonical padding
  - **Import:** `import lib.core.base64 as base64`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Command-line argument parsing
  - **Import:** `import lib.core.cli as cli`
  - **Example:** `examples/cli/stdlib/owned_text.tetra`
  - **Effects:** `mem`

- **Need:** An ordered map
  - **Import:** `import lib.core.collections.btree as btree`
  - **Example:** `examples/cli/stdlib/production_collections.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Packed page storage shared by ordered maps
  - **Import:** `import lib.core.collections.btree_pages as btree_pages`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `mem`

- **Need:** A circular buffer with amortized constant-time insertion at either end
  - **Import:** `import lib.core.collections.deque as deque`
  - **Example:** `examples/cli/stdlib/production_collections.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Open addressing with Robin Hood insertion and backward-shift deletion
  - **Import:** `import lib.core.collections.hash as hash`
  - **Example:** `examples/cli/stdlib/owned_hash.tetra`
  - **Effects:** `alloc, mem`

- **Need:** A max heap that owns its elements
  - **Import:** `import lib.core.collections.heap as heap`
  - **Example:** `examples/cli/stdlib/owned_heap.tetra`
  - **Effects:** `alloc, mem`

- **Need:** A list with a value in every element, and one more element at its end
  - **Import:** `import lib.core.collections.list as list`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Ascending, in-place heap sort
  - **Import:** `import lib.core.collections.order as order`
  - **Example:** `examples/cli/stdlib/owned_heap.tetra`
  - **Effects:** `mem`

- **Need:** Ordered entries with owned keys or values
  - **Import:** `import lib.core.collections.owned_btree as owned_btree`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Robin Hood hashing for flat entries with a heap-owned key or value
  - **Import:** `import lib.core.collections.owned_hash as owned_hash`
  - **Example:** `examples/cli/stdlib/owned_hash.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Backing allocation for collections that own elements
  - **Import:** `import lib.core.collections.storage as storage`
  - **Example:** `examples/cli/stdlib/collection_growth.tetra`
  - **Effects:** `alloc, mem`

- **Need:** A vector backed by an owned slice
  - **Import:** `import lib.core.collections.vector as vector`
  - **Example:** `examples/cli/stdlib/collection_growth.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Shared authenticated encryption parameters
  - **Import:** `import lib.core.crypto.aead as aead`
  - **Example:** `examples/cli/stdlib/authenticated_encryption.tetra`
  - **Effects:** `none`

- **Need:** AES-256 encryption (FIPS 197)
  - **Import:** `import lib.core.crypto.aes256 as aes256`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** AES-256-GCM with full tags and 96-bit nonces (NIST SP 800-38D)
  - **Import:** `import lib.core.crypto.aes256_gcm as aes256_gcm`
  - **Example:** `examples/cli/stdlib/authenticated_encryption.tetra`
  - **Effects:** `none`

- **Need:** ChaCha20-Poly1305 for the Linux x86-64 lane (RFC 8439)
  - **Import:** `import lib.core.crypto.chacha20_poly1305 as chacha20_poly1305`
  - **Example:** `examples/cli/stdlib/authenticated_encryption.tetra`
  - **Effects:** `none`

- **Need:** Deterministic Ed25519 signatures (RFC 8032)
  - **Import:** `import lib.core.crypto.ed25519 as ed25519`
  - **Example:** `examples/cli/stdlib/ed25519.tetra`
  - **Effects:** `io`

- **Need:** Extended Edwards coordinates and the complete addition law from RFC 8032
  - **Import:** `import lib.core.crypto.edwards25519 as edwards25519`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Field arithmetic modulo 2^255 - 19 for Edwards25519
  - **Import:** `import lib.core.crypto.field25519 as field25519`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** GHASH for GCM
  - **Import:** `import lib.core.crypto.ghash as ghash`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** HKDF-SHA-256 (RFC 5869)
  - **Import:** `import lib.core.crypto.hkdf as hkdf`
  - **Example:** `examples/cli/stdlib/crypto_digests.tetra`
  - **Effects:** `io`

- **Need:** Poly1305 for AEAD blocks padded to 16 bytes, using five 26-bit limbs
  - **Import:** `import lib.core.crypto.poly1305 as poly1305`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Random byte buffers
  - **Import:** `import lib.core.crypto.random as random`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io`

- **Need:** Scalar arithmetic modulo the prime order of the Ed25519 base point
  - **Import:** `import lib.core.crypto.scalar25519 as scalar25519`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Bounded raw spans used by native cryptographic primitives
  - **Import:** `import lib.core.crypto.scratch as scratch`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** SHA-1 (FIPS 180-4), only for old protocols that name it as a checksum
  - **Import:** `import lib.core.crypto.sha1 as sha1`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** SHA-256 (FIPS 180-4), HMAC-SHA-256, and single-block PBKDF2-HMAC-SHA-256
  - **Import:** `import lib.core.crypto.sha256 as sha256`
  - **Example:** `examples/cli/stdlib/crypto_digests.tetra`
  - **Effects:** `none`

- **Need:** SHA-512 (FIPS 180-4) and HMAC-SHA-512, in the native Linux x86-64 lane
  - **Import:** `import lib.core.crypto.sha512 as sha512`
  - **Example:** `examples/cli/stdlib/crypto_digests.tetra`
  - **Effects:** `none`

- **Need:** Bounds and digits for the JSON and HTTP writers of byte buffers
  - **Import:** `import lib.core.data.text_output as text_output`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Decode and construct service replies
  - **Import:** `import lib.core.econet.channel as channel`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Bounded, request/reply service transport
  - **Import:** `import lib.core.econet.mesh as mesh`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, link`

- **Need:** Text formatting
  - **Import:** `import lib.core.fmt as fmt`
  - **Example:** `examples/cli/stdlib/format.tetra`
  - **Effects:** `mem`

- **Need:** Linux filesystem operations
  - **Import:** `import lib.core.fs as fs`
  - **Example:** `examples/cli/stdlib/buffered_io.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** Lexical helpers for NUL-terminated Unix pathnames
  - **Import:** `import lib.core.fs.path as path`
  - **Example:** `examples/cli/stdlib/buffered_io.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Pooled client connections for one HTTP or HTTPS origin
  - **Import:** `import lib.core.http.client as client`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, link`

- **Need:** Format an HTTP Date value (IMF-fixdate)
  - **Import:** `import lib.core.http.date as date`
  - **Example:** `examples/cli/stdlib/http_message.tetra`
  - **Effects:** `io`

- **Need:** HTTP/1.1 head writer
  - **Import:** `import lib.core.http.encode as encode`
  - **Example:** `examples/cli/stdlib/http_message.tetra`
  - **Effects:** `none`

- **Need:** Bounded HTTP/1.x parsing
  - **Import:** `import lib.core.http.message as message`
  - **Example:** `examples/cli/stdlib/http_message.tetra`
  - **Effects:** `none`

- **Need:** Drive HTTP/1.1 and HTTP/2 connections of one server from a ready queue
  - **Import:** `import lib.core.http.origin as origin`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, link, runtime`

- **Need:** Forward HTTP/1.1 requests to a service on a Unix socket
  - **Import:** `import lib.core.http.proxy as proxy`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, runtime`

- **Need:** Read an HTTP/1.1 request line without allocating or checking any headers
  - **Import:** `import lib.core.http.request_line as request_line`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** HTTP/1.1 and HTTP/2 server with bounded connections, streams and bodies
  - **Import:** `import lib.core.http.server as server`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, link, runtime`

- **Need:** Native HTTP/1.1 client and origin server sessions
  - **Import:** `import lib.core.http.session as session`
  - **Example:** `examples/cli/stdlib/http_session.tetra`
  - **Effects:** `io, link`

- **Need:** TCP and TLS I/O for HTTP sessions
  - **Import:** `import lib.core.http.transport as transport`
  - **Example:** `examples/cli/stdlib/http_session.tetra`
  - **Effects:** `io, link`

- **Need:** Validate the decoded fields of an HTTP/2 request
  - **Import:** `import lib.core.http2.fields as fields`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Read and write HTTP/2 frame headers
  - **Import:** `import lib.core.http2.frame as frame`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** HPACK header compression with a bounded dynamic table
  - **Import:** `import lib.core.http2.hpack as hpack`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io`

- **Need:** HTTP/2 streams, flow control and limits of one server connection
  - **Import:** `import lib.core.http2.server as http2`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, link`

- **Need:** Buffered readers and writers with owned byte storage
  - **Import:** `import lib.core.io.buffered as buffered`
  - **Example:** `examples/cli/stdlib/buffered_io.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** A JSON document backed by input bytes and a caller-owned token table
  - **Import:** `import lib.core.json.codec as codec`
  - **Example:** `examples/cli/stdlib/https_json_client.tetra`
  - **Effects:** `none`

- **Need:** Read whitespace-separated JSON values in bounded chunks
  - **Import:** `import lib.core.json.stream as stream`
  - **Example:** `examples/cli/stdlib/json_stream.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** Slice API for the native JSON codec
  - **Import:** `import lib.core.json.value as value`
  - **Example:** `examples/cli/stdlib/data.tetra`
  - **Effects:** `mem`

- **Need:** Exponential, logarithm, and power functions
  - **Import:** `import lib.core.math.exponential as exponential`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Floating-point arithmetic and rounding
  - **Import:** `import lib.core.math.real as real`
  - **Example:** `examples/cli/stdlib/math_real.tetra`
  - **Effects:** `none`

- **Need:** Trigonometric functions for all finite binary64 arguments
  - **Import:** `import lib.core.math.trigonometry as trigonometry`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Look up a host name without blocking the ready queue
  - **Import:** `import lib.core.net.dns as dns`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io`

- **Need:** Poll one Linux x86-64 descriptor against an absolute monotonic deadline
  - **Import:** `import lib.core.net.poll as poll`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io`

- **Need:** Wait for many sockets, deadlines and signals in one ready queue
  - **Import:** `import lib.core.net.reactor as reactor`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, runtime`

- **Need:** Linux x86-64 system DNS and numeric address resolution
  - **Import:** `import lib.core.net.resolver as resolver`
  - **Example:** `examples/cli/stdlib/environment_resolver.tetra`
  - **Effects:** `io, link`

- **Need:** Linux x86-64 sockets backed by syscalls
  - **Import:** `import lib.core.net.socket as socket`
  - **Example:** `examples/cli/stdlib/datagram_unix.tetra`
  - **Effects:** `io`

- **Need:** Nonblocking TCP or TLS bytes with a bounded output buffer
  - **Import:** `import lib.core.net.transport as transport`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, link`

- **Need:** Owned process argument list
  - **Import:** `import lib.core.os.argv as argv`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** Linux environment access in the system link lane
  - **Import:** `import lib.core.os.environment as environment`
  - **Example:** `examples/cli/stdlib/environment_resolver.tetra`
  - **Effects:** `io, link`

- **Need:** Process arguments and paths
  - **Import:** `import lib.core.os as os`
  - **Example:** `examples/cli/stdlib/files.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** Limit the number of running sessions of a program across processes
  - **Import:** `import lib.core.process.admission as admission`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io`

- **Need:** Bounded stdout and stderr capture
  - **Import:** `import lib.core.process.capture as capture`
  - **Example:** `examples/cli/stdlib/process.tetra`
  - **Effects:** `io, link`

- **Need:** Linux x86-64 process creation
  - **Import:** `import lib.core.process as process`
  - **Example:** `examples/cli/stdlib/process.tetra`
  - **Effects:** `io, link`

- **Need:** Decimal to binary64 conversion with round-to-nearest, ties-to-even
  - **Import:** `import lib.core.string.decimal_float as decimal_float`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `alloc, mem`

- **Need:** An owned UTF-8 buffer and UTF-8 decoding
  - **Import:** `import lib.core.string as string`
  - **Example:** `examples/cli/stdlib/data.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Unicode 17 properties of a code point
  - **Import:** `import lib.core.base.unicode as unicode`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Methods of String: `trim`, `lower`, `upper`, `split`, `starts_with`, `contains`, `find`
  - **Import:** `import lib.core.string.text as text`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `alloc, mem`

- **Need:** UTF-8 scalar validation shared by slices and native wire buffers
  - **Import:** `import lib.core.string.utf8 as utf8`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** Linux private futex operations
  - **Import:** `import lib.core.sync.futex as futex`
  - **Example:** `examples/cli/stdlib/channel_contention.tetra`
  - **Effects:** `io, link`

- **Need:** The wait and wake operations shared by both Linux futex implementations
  - **Import:** `import lib.core.sync.futex_sys as futex_sys`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io`

- **Need:** Futex locks for caller-owned shared cells
  - **Import:** `import lib.core.sync.locks as locks`
  - **Example:** `examples/cli/stdlib/synchronization.tetra`
  - **Effects:** `io, link`

- **Need:** Bounded multiple-producer channels
  - **Import:** `import lib.core.sync.mpsc as mpsc`
  - **Example:** `examples/cli/stdlib/channel_contention.tetra`
  - **Effects:** `io, link`

- **Need:** Storage for the owning MPSC channel
  - **Import:** `import lib.core.sync.mpsc.ring as ring`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** Bounded multiple-producer, single-consumer channel for Linux x86-64
  - **Import:** `import lib.core.sync.mpsc.scoped as scoped`
  - **Example:** `examples/cli/stdlib/scoped_channels.tetra`
  - **Effects:** `alloc, capability, io, mem, tasks`

- **Need:** Futex gate for the authenticated Linux x86-64 memory runtime
  - **Import:** `import lib.core.sync.native_futex as native_futex`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `io, mem`

- **Need:** Reusable barriers and once-only initialization
  - **Import:** `import lib.core.sync.primitives as primitives`
  - **Example:** `examples/cli/stdlib/synchronization.tetra`
  - **Effects:** `io, link`

- **Need:** Linux x86-64 system-link threads
  - **Import:** `import lib.core.sync.thread as thread`
  - **Example:** `examples/cli/stdlib/channel_contention.tetra`
  - **Effects:** `io, link`

- **Need:** UTC calendar conversion
  - **Import:** `import lib.core.time.calendar as calendar`
  - **Example:** `examples/cli/stdlib/module_contracts.tetra`
  - **Effects:** `none`

- **Need:** TLS 1.3 through system OpenSSL
  - **Import:** `import lib.core.tls as tls`
  - **Example:** `examples/cli/stdlib/https_json_client.tetra`
  - **Effects:** `io, link`

- **Need:** Bounded byte storage and views
  - **Import:** `import lib.core.wire as wire`
  - **Example:** `examples/cli/stdlib/authenticated_encryption.tetra`
  - **Effects:** `io`

- **Need:** Actor status/result helpers
  - **Import:** `import lib.core.actors as actors`
  - **Example:** `examples/actors/core_actors_smoke.tetra`
  - **Effects:** `actors, runtime`

- **Need:** Actor link, monitor, and node-watch status projections
  - **Import:** `import lib.core.actors.relations as relations`
  - **Example:** `examples/actors/core_actor_contracts_smoke.tetra`
  - **Effects:** none

- **Need:** Actor supervision strategy and restart-policy projections
  - **Import:** `import lib.core.actors.supervisor as supervisor`
  - **Example:** `examples/actors/core_actor_contracts_smoke.tetra`
  - **Effects:** `actors, io, runtime`

- **Need:** Structured task payload failure projections
  - **Import:** `import lib.core.actors.task_payload_v1 as task_payload`
  - **Example:** `examples/actors/core_actor_contracts_smoke.tetra`
  - **Effects:** none

- **Need:** Structured task-scope cancellation projections
  - **Import:** `import lib.core.actors.task_scope as task_scope`
  - **Example:** `examples/actors/core_actor_contracts_smoke.tetra`
  - **Effects:** tasks

- **Need:** Typed actor spawn-failure projections
  - **Import:** `import lib.core.actors.typed_actor_v1 as typed_actor`
  - **Example:** `examples/actors/core_actor_contracts_smoke.tetra`
  - **Effects:** none

- **Need:** Typed actor send-failure projections
  - **Import:** `import lib.core.actors.typed_send_v1 as typed_send`
  - **Example:** `examples/actors/core_actor_contracts_smoke.tetra`
  - **Effects:** none

- **Need:** Async helper functions
  - **Import:** `import lib.core.async as async`
  - **Example:** `examples/actors/async/core_async_smoke.tetra`
  - **Effects:** none

- **Need:** Capability tokens for host-like surfaces
  - **Import:** `import lib.core.capability as cap`
  - **Example:** `examples/cli/core/memory/core_memory_smoke.tetra`
  - **Effects:** `capability, io, mem`

- **Need:** Integer helpers and small arithmetic choices
  - **Import:** `import lib.core.math as math`
  - **Example:** `examples/cli/core/data/core_math_smoke.tetra`
  - **Effects:** none

- **Need:** ASCII length, ASCII sum, and empty checks (`ascii_len`, `ascii_sum`, `is_empty`)
  - **Import:** `import lib.core.strings as strings`
  - **Example:** `examples/cli/core/data/core_strings_smoke.tetra`
  - **Effects:** none

- **Need:** Synchronization status helpers
  - **Import:** `import lib.core.sync as sync`
  - **Example:** `examples/cli/core/runtime/core_sync_smoke.tetra`
  - **Effects:** none

- **Need:** Test status helpers
  - **Import:** `import lib.core.testing as testing`
  - **Example:** `examples/cli/core/runtime/core_testing_smoke.tetra`
  - **Effects:** none

- **Need:** Time duration/status helpers
  - **Import:** `import lib.core.time as time`
  - **Example:** `examples/cli/core/platform/core_time_smoke.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** Experimental Surface Block System data model
  - **Import:** `import lib.core.block as block`
  - **Example:** `examples/cli/core/surface/core_block_smoke.tetra`
  - **Effects:** `alloc, mem`

- **Need:** Generic collection views and `[]i32` scans
  - **Import:** `import lib.core.collections as collections`
  - **Example:** `examples/cli/core/data/core_collections_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Crypto interface helpers
  - **Import:** `import lib.core.crypto as crypto`
  - **Example:** `examples/cli/core/memory/core_crypto_smoke.tetra`
  - **Effects:** `alloc, io, mem`

- **Need:** JSON byte-buffer response helpers
  - **Import:** `import lib.core.json as json`
  - **Example:** `examples/cli/core/data/core_json_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Tiny serialization combinators
  - **Import:** `import lib.core.serialization as serialization`
  - **Example:** `examples/cli/core/data/core_serialization_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Slice summation helpers (`sum_i32`, `weighted_sum_i32`, `sum_u8`)
  - **Import:** `import lib.core.slices as slices`
  - **Example:** `examples/cli/core/data/core_slices_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Surface 2 content-addressed asset state and cache control
  - **Import:** `import lib.core.assets as assets`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem, surface`

- **Need:** Surface 2 transactional scene arena
  - **Import:** `import lib.core.scene as scene`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Surface 2 damage-tile frame planning
  - **Import:** `import lib.core.surface_frame as frame`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Surface 2 lazy GPU promotion policy
  - **Import:** `import lib.core.surface_gpu as gpu`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem, surface`

- **Need:** Frozen Surface 2 in-process headless Host ABI target
  - **Import:** `import lib.core.surface_headless_host_v2 as headless_host`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Frozen Surface 2 caller-owned headless backend
  - **Import:** `import lib.core.surface_headless_v2 as headless`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Frozen Surface 2 in-process Host ABI calls
  - **Import:** `import lib.core.surface_host_runtime_v2 as host_runtime`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem, surface`

- **Need:** Frozen Surface 2 Host ABI packet helpers
  - **Import:** `import lib.core.surface_host_v2 as host_packet`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Frozen Surface 2 live inspector state
  - **Import:** `import lib.core.surface_inspector_v2 as inspector`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Surface 2 dirty-only frame scheduling
  - **Import:** `import lib.core.surface_loop as surface_loop`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Surface 2 deterministic animation scheduling
  - **Import:** `import lib.core.surface_motion as motion`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Frozen Surface 2 scoped CPU presentation
  - **Import:** `import lib.core.surface_presenter_v2 as presenter`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `capability, mem, surface`

- **Need:** Frozen Surface 2 Vulkan presentation with CPU fallback
  - **Import:** `import lib.core.surface_presenter_vulkan_v2 as vulkan_presenter`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `capability, mem, surface`

- **Need:** Surface 2 application runtime (window, turns, events, headless)
  - **Import:** `import lib.core.surface_runtime as runtime`
  - **Example:** `examples/cli/core/surface_app/core_surface_runtime_smoke.tetra`
  - **Effects:** `alloc, capability, mem, surface`

- **Need:** Surface 2 transactional hot-reload state migration
  - **Import:** `import lib.core.surface_reload as reload`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Surface 2 canonical CPU rendering
  - **Import:** `import lib.core.surface_renderer as renderer`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Surface 2 immutable prepared raster-plan contract helpers
  - **Import:** `import lib.core.surface_prepared_raster_plan as raster_plan`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Surface Memory-owner and render-domain lifecycle helpers
  - **Import:** `import lib.core.surface_render_domain as render_domain`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Frozen Surface Text v1 document bounds and identity helpers
  - **Import:** `import lib.core.surface.text_document_v1 as text_document`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Frozen Surface Text v1 undo and redo retention helpers
  - **Import:** `import lib.core.surface.text_history_v1 as text_history`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Frozen Surface Text v1 snapshot-reader helpers
  - **Import:** `import lib.core.surface.text_snapshot_v1 as text_snapshot`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** none

- **Need:** Stable Surface Text editor API
  - **Import:** `import lib.core.widgets.text_editor as text_editor`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `alloc, capability, io, islands, mem, privacy`

- **Need:** Surface 2 generation-bound text-frame building
  - **Import:** `import lib.core.surface_text_frame as text_frame`
  - **Example:** `examples/cli/core/surface/core_surface2_smoke.tetra`
  - **Effects:** `mem, surface`

- **Need:** Bounded Surface string tables, locale fallback, formatting hooks, and RTL placeholder
  nonclaims
  - **Import:** `import lib.core.i18n as i18n`
  - **Example:** `examples/cli/core/surface_app/core_i18n_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Filesystem path helpers and host-backed `exists`
  - **Import:** `import lib.core.filesystem as filesystem`
  - **Example:** `examples/cli/core/platform/core_filesystem_smoke.tetra`
  - **Effects:** `io`

- **Need:** HTTP/1.1 String/byte-buffer request routing, request-head framing, and response
  byte-buffer helpers
  - **Import:** `import lib.core.http as http`
  - **Example:** `examples/cli/core/platform/core_http_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Capability-gated IO helpers
  - **Import:** `import lib.core.io as io`
  - **Example:** `examples/cli/core/platform/core_io_smoke.tetra`
  - **Effects:** `capability, io, mem, mmio`

- **Need:** Linux TCP socket client/server I/O helpers
  - **Import:** `import lib.core.net as net`
  - **Example:** `examples/cli/core/platform/core_net_smoke.tetra`
  - **Effects:** `io, mem, runtime`

- **Need:** Networking endpoint policy helpers
  - **Import:** `import lib.core.networking as networking`
  - **Example:** `examples/cli/core/platform/core_networking_smoke.tetra`
  - **Effects:** none

- **Need:** Explicit memory capability wrappers
  - **Import:** `import lib.core.memory as memory`
  - **Example:** `examples/cli/core/memory/core_memory_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Experimental Surface Morph Capsule recipe layer
  - **Import:** `import lib.core.morph as morph`
  - **Example:** `examples/cli/core/surface/core_morph_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Experimental Tetra Surface accessibility metadata helpers
  - **Import:** `import lib.core.accessibility as accessibility`
  - **Example:** `examples/cli/core/surface/core_accessibility_smoke.tetra`
  - **Effects:** none

- **Need:** Planned Tetra Surface static component helpers
  - **Import:** `import lib.core.component as component`
  - **Example:** `examples/cli/core/surface/core_component_smoke.tetra`
  - **Effects:** none

- **Need:** Planned Tetra Surface software draw helpers
  - **Import:** `import lib.core.draw as draw`
  - **Example:** `examples/cli/core/surface/core_draw_smoke.tetra`
  - **Effects:** `mem`

- **Need:** Planned Tetra Surface host/frame/event wrappers
  - **Import:** `import lib.core.surface as surface`
  - **Example:** `examples/cli/core/surface_app/core_surface_smoke.tetra`
  - **Effects:** `alloc, mem, surface`

- **Need:** Caller-owned UTF-8 text buffer helpers
  - **Import:** `import lib.core.text as text`
  - **Example:** `examples/cli/core/surface_app/core_text_smoke.tetra`
  - **Effects:** `mem, surface`

- **Need:** Stable Surface v1 widget style and theme helpers
  - **Import:** `import lib.core.style as style`
  - **Example:** `examples/cli/core/surface/core_style_smoke.tetra`
  - **Effects:** none

- **Need:** Caller-owned Surface app command/reducer helpers
  - **Import:** `import lib.core.surface_app as appmodel`
  - **Example:** `examples/cli/core/surface_app/core_surface_app_smoke.tetra`
  - **Effects:** none

- **Need:** Scoped Linux Surface app-shell state helpers
  - **Import:** `import lib.core.surface_app_shell as shell`
  - **Example:** `examples/cli/core/surface_app/core_surface_app_shell_smoke.tetra`
  - **Effects:** none

- **Need:** Experimental Tetra Surface minimal widget helpers
  - **Import:** `import lib.core.widgets as widgets`
  - **Example:** `examples/cli/core/surface_app/core_widgets_smoke.tetra`
  - **Effects:** none

Entries:

- Need: Integer helpers and small arithmetic choices
  - Import: `import lib.core.math as math`
  - Example: `examples/cli/core/data/core_math_smoke.tetra`
  - Effects: none

- Need: Explicit memory capability wrappers
  - Import: `import lib.core.memory as memory`
  - Example: `examples/cli/core/memory/core_memory_smoke.tetra`
  - Effects: `mem`

- Need: Capability tokens for host-like surfaces
  - Import: `import lib.core.capability as cap`
  - Example: `examples/cli/core/memory/core_memory_smoke.tetra`
  - Effects: `capability`, `io`, `mem`

- Need: Capability-gated IO helpers
  - Import: `import lib.core.io as io`
  - Example: `examples/cli/core/platform/core_io_smoke.tetra`
  - Effects: `capability, io, mem, mmio`

- Need: Test status helpers
  - Import: `import lib.core.testing as testing`
  - Example: `examples/cli/core/runtime/core_testing_smoke.tetra`
  - Effects: none

- Need: Slice summation helpers (`sum_i32`, `weighted_sum_i32`, `sum_u8`)
  - Import: `import lib.core.slices as slices`
  - Example: `examples/cli/core/data/core_slices_smoke.tetra`
  - Effects: `mem`

- Need: ASCII length, ASCII sum, and empty checks (`ascii_len`, `ascii_sum`, `is_empty`)
  - Import: `import lib.core.strings as strings`
  - Example: `examples/cli/core/data/core_strings_smoke.tetra`
  - Effects: none

- Need: Caller-owned UTF-8 text buffer helpers
  - Import: `import lib.core.text as text`
  - Example: `examples/cli/core/surface_app/core_text_smoke.tetra`
  - Effects: `mem, surface`

- Need: Bounded Surface string tables, locale fallback, formatting hooks, and RTL placeholder
  nonclaims
  - Import: `import lib.core.i18n as i18n`
  - Example: `examples/cli/core/surface_app/core_i18n_smoke.tetra`,
    `examples/apps/surface/reference_forms/surface_reference_localized_form.tetra`
  - Effects: `mem`

- Need: Caller-owned Surface app command/reducer helpers
  - Import: `import lib.core.surface_app as appmodel`
  - Example: `examples/cli/core/surface_app/core_surface_app_smoke.tetra`,
    `examples/apps/surface/toolkit/surface_app_model.tetra`
  - Effects: none

- Need: Scoped Linux Surface app-shell state helpers with `electron-feature-ledger-v1`,
  `surface-security-permission-v1`, and `surface-performance-budget-v1` release evidence
  - Import: `import lib.core.surface_app_shell as shell`
  - Example: `examples/cli/core/surface_app/core_surface_app_shell_smoke.tetra`,
    `examples/apps/surface/toolkit/surface_linux_app_shell_notes.tetra`
  - Effects: none

- Need: Generic collection views and `[]i32` scans
  - Import: `import lib.core.collections as collections`
  - Example: `examples/cli/core/data/core_collections_smoke.tetra`
  - Effects: `mem`

- Need: Tiny serialization combinators
  - Import: `import lib.core.serialization as serialization`
  - Example: `examples/cli/core/data/core_serialization_smoke.tetra`
  - Effects: `mem`

- Need: Filesystem path helpers and host-backed `exists`
  - Import: `import lib.core.filesystem as filesystem`
  - Example: `examples/cli/core/platform/core_filesystem_smoke.tetra`
  - Effects: `io`

- Need: Linux TCP socket client/server I/O helpers
  - Import: `import lib.core.net as net`
  - Example: `examples/cli/core/platform/core_net_smoke.tetra`
  - Effects: `io, mem, runtime`

- Need: Networking endpoint policy helpers
  - Import: `import lib.core.networking as networking`
  - Example: `examples/cli/core/platform/core_networking_smoke.tetra`
  - Effects: none

- Need: HTTP/1.1 String/byte-buffer request routing, request-head framing, and response byte-buffer
  helpers
  - Import: `import lib.core.http as http`
  - Example: `examples/cli/core/platform/core_http_smoke.tetra`
  - Effects: `mem`

- Need: JSON byte-buffer response helpers
  - Import: `import lib.core.json as json`
  - Example: `examples/cli/core/data/core_json_smoke.tetra`
  - Effects: `mem`

- Need: Async helper functions
  - Import: `import lib.core.async as async`
  - Example: `examples/actors/async/core_async_smoke.tetra`
  - Effects: none

- Need: Synchronization status helpers
  - Import: `import lib.core.sync as sync`
  - Example: `examples/cli/core/runtime/core_sync_smoke.tetra`
  - Effects: none

- Need: Time duration/status helpers
  - Import: `import lib.core.time as time`
  - Example: `examples/cli/core/platform/core_time_smoke.tetra`
  - Effects: `alloc, io, mem`

- Need: Crypto interface helpers
  - Import: `import lib.core.crypto as crypto`
  - Example: `examples/cli/core/memory/core_crypto_smoke.tetra`
  - Effects: `alloc, io, mem`

- Need: Planned Tetra Surface host/frame/event wrappers
  - Import: `import lib.core.surface as surface`
  - Example: `examples/cli/core/surface_app/core_surface_smoke.tetra`
  - Effects: `surface`, `alloc`, `mem`

- Need: Planned Tetra Surface software draw helpers
  - Import: `import lib.core.draw as draw`
  - Example: `examples/cli/core/surface/core_draw_smoke.tetra`
  - Effects: `mem`

- Need: Stable Surface v1 widget style and theme helpers
  - Import: `import lib.core.style as style`
  - Example: `examples/cli/core/surface/core_style_smoke.tetra`
  - Effects: none

- Need: Planned Tetra Surface static component helpers
  - Import: `import lib.core.component as component`
  - Example: `examples/cli/core/surface/core_component_smoke.tetra`
  - Effects: none

- Need: Experimental Surface Block System data model
  - Import: `import lib.core.block as block`
  - Example: `examples/cli/core/surface/core_block_smoke.tetra`
  - Effects: alloc, mem

- Need: Experimental Surface Morph Capsule recipe layer
  - Import: `import lib.core.morph as morph`
  - Example: `examples/cli/core/surface/core_morph_smoke.tetra`,
    `examples/apps/surface/morph_core/surface_morph_command_palette.tetra`,
    `examples/apps/surface/morph_core/surface_morph_project_dashboard.tetra`,
    `examples/apps/surface/morph_core/surface_morph_settings.tetra`,
    `examples/apps/surface/morph_core/surface_morph_editor_shell.tetra`,
    `examples/apps/surface/morph_core/surface_morph_glass_panel.tetra`
  - Effects: mem

- Need: Experimental Tetra Surface accessibility metadata helpers
  - Import: `import lib.core.accessibility as accessibility`
  - Example: `examples/cli/core/surface/core_accessibility_smoke.tetra`
  - Effects: none

- Need: Experimental Tetra Surface minimal widget helpers
  - Import: `import lib.core.widgets as widgets`
  - Example: `examples/cli/core/surface_app/core_widgets_smoke.tetra`
  - Effects: none

Call-shape reminders used by generated docs and smoke examples: `slices.sum_i32(values)`,
`slices.weighted_sum_i32(values)`, `slices.sum_u8(values)`, `strings.ascii_len(value)`,
`strings.ascii_sum(value)`, `strings.is_empty(value)`, `collections.len_i32(values)`,
`collections.contains_i32(values, needle)`, `collections.count_i32(values, needle)`, and
`collections.first_or_i32(values, fallback)`, `collections.vec_from_slice(values)`,
`collections.vec_len(vec)`, `collections.vec_get_or(vec, index, fallback)`,
`collections.hash_map_from_slices(keys, values)`, `collections.hash_map_len(map)`, and the
specialized `collections.hash_map_get_i32_i32_or(map, key, fallback)`,
`json.write_message_object(buffer, message)`, and `json.write_json_string(buffer, value)`,
`http.write_plaintext_response(buffer, server, date, keep_alive)`, and
`http.write_json_message_response(buffer, server, date, message, keep_alive)`,
`http.request_head_len_bytes(buffer, length)`,
`http.route_tech_empower_bytes_at(buffer, start, length)`, and
`http.request_keep_alive_bytes_at(buffer, start, length)`, and `net.socket_tcp4(io_cap)`,
`net.bind_tcp4_loopback(fd, port, io_cap)`, `net.connect_tcp4_loopback(fd, port, io_cap)`,
`net.listen(fd, backlog, io_cap)`, `net.accept4(fd, flags, io_cap)`,
`net.accept_nonblocking(fd, io_cap)`, `net.read(fd, buffer, start, count, io_cap)`,
`net.recv(fd, buffer, start, count, io_cap)`, `net.write(fd, buffer, start, count, io_cap)`,
`net.send(fd, buffer, start, count, io_cap)`, `net.epoll_create(io_cap)`,
`net.epoll_ctl_add_read(epfd, fd, io_cap)`, `net.epoll_ctl_add_read_write(epfd, fd, io_cap)`,
`net.epoll_ctl_mod_read(epfd, fd, io_cap)`, `net.epoll_ctl_mod_read_write(epfd, fd, io_cap)`,
`net.epoll_ctl_delete(epfd, fd, io_cap)`, `net.epoll_wait_one(epfd, timeout_ms, io_cap)`,
`net.epoll_wait_one_into(epfd, event, timeout_ms, io_cap)`, `net.epoll_event_fd(event)`,
`net.epoll_event_flags(event)`, `net.epoll_event_readable(flags)`,
`net.epoll_event_writable(flags)`, `net.epoll_event_has_error(flags)`,
`net.epoll_event_hung_up(flags)`, `net.set_nonblocking(fd, io_cap)`,
`net.set_reuseport(fd, io_cap)`, `net.set_tcp_nodelay(fd, io_cap)`, and `net.close(fd, io_cap)`. For
TechEmpower request-line classification, use `http.route_tech_empower(request)` for request text or
`http.route_tech_empower_bytes(buffer, length)` for bytes read from a socket, then compare the
result with route sentinels such as `http.route_plaintext()` or `http.route_queries()`. The HTTP/1.1
request line must end with CRLF; LF-only or bare-CR terminators are malformed. Request targets must
start with `/` and use visible ASCII bytes before their separating space; tab/control target bytes
are malformed. For pipelined buffers, first split complete request heads with
`http.request_head_len_bytes(buffer, length)` and then use the `_at` helpers for each request
window.

`lib.core.filesystem` now has a capability-gated linux-x64 `exists` slice plus pure path-shape
helpers. `lib.core.crypto` is a stable crypto interface-helper surface. `lib.core.networking` is a
stable endpoint policy-helper surface. `lib.core.surface`, `lib.core.draw`, `lib.core.style`,
`lib.core.component`, `lib.core.block`, `lib.core.morph`, `lib.core.surface_app`,
`lib.core.surface_app_shell`, and `lib.core.widgets` are Tetra Surface modules for the pure-Tetra UI
direction. The current evidence covers headless frame/event/checksum reports, Linux-x64 starter Host
ABI open/present/close probe reports, Linux-x64 real-window Wayland shm evidence for
`examples/apps/surface/runtime/surface_window_counter.tetra`, and the scoped Linux app-shell subset in
`examples/apps/surface/toolkit/surface_linux_app_shell_notes.tetra`; browser runtime and the scoped
`production-text-input-v1` baseline are release-covered separately, while full String-level IME
editing, rich text, bidi shaping, grapheme-cluster caret movement, and broader all-platform Surface
support remain unpromoted. The app-shell import does not grant ambient host permissions; release
evidence records `surface-security-permission-v1` default-deny filesystem/network rows, scoped
clipboard policy, capability-checked process boundaries, and local hashed asset/font/image safety.
The same app-shell release report records `surface-performance-budget-v1` local
startup/frame/memory/RSS/cache/ framebuffer/binary-size/CPU-proxy evidence without promoting
external benchmark results or unsupported Electron speed comparisons. `lib.core.net` is a stable
linux-x64 TCP socket client/server I/O slice for
open/bind/connect/listen/accept/read/recv/write/send/nonblocking/close, `SO_REUSEPORT`,
`TCP_NODELAY`, plus epoll create/add-read/add-read-write/mod-read/mod-read-write/delete/wait-one and
wait-one-into readiness flags, nonblocking accept convenience, and read/write/error/hangup flag
predicates through a caller-provided `cap.io` token. `lib.core.http` is a stable executable helper
surface for TechEmpower String and byte-buffer request-line routing, request-head framing for
pipelined buffers, keep-alive policy, compact HTTP/1.1 response heads, and TechEmpower-style
plaintext/JSON responses. Response-head helpers return sentinels for non-three-digit status codes
and negative Content-Length values rather than serializing malformed headers, and reject CR/LF
header injection in reason text and response header values plus non-HTAB control-byte header values.
Database clients and service frameworks are separate packages. `lib.core.json` is a stable
executable byte-buffer helper surface for compact JSON response bodies. The runtime package used by
backend services also has a generic deterministic JSON value parser/writer for objects, arrays,
strings, numbers, booleans, and null.

## Capability Unsafe Boundary Recipe

Use `import lib.core.capability as cap` when a stable helper needs an explicit `cap.mem` or `cap.io`
token. Imports and `uses` declarations are only audit surface: they do not manufacture tokens,
validate pointers, or grant host permission by themselves.

The current recipe is:

1. Declare the effects required by the token and the operation. `cap.mem()` needs
   `uses capability, mem`; `cap.io()` needs `uses capability, io`; MMIO calls also need `uses mmio`.
2. Enter a narrow `unsafe:` block for capability acquisition.
3. Call `cap.mem()` or `cap.io()` inside that block.
4. Pass the token to the helper that requires it, such as `memory.memset_u8(..., mem_cap)` or
   `io.mmio_read_i32(..., io_cap)`.
5. Keep the token flow local and auditable. The token proves that the caller crossed the reviewed
   unsafe boundary; it does not prove that an address, length, device register, or buffer is valid.

Minimal memory-token flow:

```tetra
import lib.core.capability as cap
import lib.core.memory as memory

func clear_four_bytes(dst: ptr) -> Int
uses capability, mem:
    unsafe:
        let mem_cap: cap.mem = cap.mem()
        return memory.memset_u8(dst, 0, 4, mem_cap)
    return 0
```

Minimal IO-token flow:

```tetra
import lib.core.capability as cap
import lib.core.io as io

func read_mmio_word(addr: ptr) -> Int
uses capability, io, mmio:
    unsafe:
        let io_cap: cap.io = cap.io()
        return io.mmio_read_i32(addr, io_cap)
    return 0
```

`lib.core.io.capability_io()` is the IO-module equivalent for creating a `cap.io` token; it has the
same `uses capability, io` boundary expectation.

## IO/MMIO Helper Contract

Use `import lib.core.io as io` for the current stable MMIO wrapper surface. These helpers are
capability-gated and describe MMIO-shaped operations. In the current backend, MMIO reads and writes
lower to normal memory loads and stores, so this is not a production device-driver or host-IO
abstraction.

Entries:

- Function: `io.capability_io()`
  - Required effects: `capability`, `io`
  - Behavior: Returns a `cap.io` token from the reviewed unsafe boundary. It does not perform MMIO
    by itself.

- Function: `io.mmio_read_i32(addr, io_cap)`
  - Required effects: `io`, `mmio`
  - Behavior: Reads the current `i32` value at `addr` through the supplied `cap.io` token and
    returns it as `Int`.

- Function: `io.mmio_write_i32(addr, value, io_cap)`
  - Required effects: `io`, `mmio`
  - Behavior: Writes `value` as an `i32` at `addr` through the supplied `cap.io` token and returns
    the written value.

Minimal MMIO example:

```tetra
import lib.core.io as io

func mmio_roundtrip(mem: cap.mem) -> Int throws raw.AllocateError
uses capability, io, mem, mmio:
    unsafe:
        let io_cap: cap.io = io.capability_io()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 4, alignment: 4),
            allocator,
            mem
        )
        let p: ptr = core.borrow_raw(allocation)
        let _: Int = io.mmio_write_i32(p, 42, io_cap)
        let value: Int = io.mmio_read_i32(p, io_cap)
        drop(allocation)
        return value
    return 0
```

The caller remains responsible for choosing a valid address. The `cap.io` token and `uses io, mmio`
effects are gates for the operation; they are not bounds checks, device discovery, ordering beyond
the documented MMIO operation shape, or broad host permission grants.

## Collections Helper Contract

`lib.core.collections` exposes a narrow stable generic collection-view surface plus the older
`[]i32` helper scans. `collections.Vec<T>` wraps a caller-owned `[]T`, and
`collections.HashMap<K,V>` wraps caller-owned parallel key/value slices. These views do not allocate
storage internally, resize, mutate the underlying slices, or provide iterator objects. Use
`collections.sort_by` for an in-place sort with a comparator that borrows two elements. Use
`lib.core.collections.order.sort` if the element implements `Ord`.

On Linux x86-64 with Memory Runtime V2, the sort can move initialized `String` values and flat
records with heap-owned fields. `core.collection_swap` moves their release records with them.
It requires an `inout` slice and stops the program if an index is invalid or either owned
element is empty. See `examples/cli/stdlib/owned_sort.tetra`.
`core.collection_rotate(items, from, to)` moves the element at `from` to `to`, and every element
between them one place towards `from`. It works for every element type and takes empty elements
along.

`lib.core.collections.storage.reallocate` allocates a new backing and moves the initialized
prefix of a collection with flat heap-owned records. The caller can release the old backing
separately. Use `storage.resize(items, used, capacity)` to replace a named local backing and
drop the records left in the old backing. A checked `inout` function can forward the backing
of a struct that has one managed backing and only scalar fields. Initialize the backing directly
in the local struct. A wrapper can call several checked functions on this backing in order,
such as `reserve` followed by `clear`. A caller with an unproven alias cannot call the wrapper.
See `examples/cli/stdlib/collection_growth.tetra`.
`core.collection_transfer` checks both ranges and rejects overlap, an empty source record, or
a live destination record before it changes either backing.

Use `lib.core.collections.vector`, `.deque`, `.heap`, `.hash`, and `.btree` for growing
containers. Their storage supports `i32`, `u8`, `u16`, and `bool`. The memory runtime releases
their backing slices.
On Linux x86-64 with Memory Runtime V2, `vector.new` and `vector.with_capacity`
also construct a vector for `String` or for a flat record with heap-owned fields. Bind the
result to a local. `vector.capacity` reads its capacity, and `vector.as_slice` borrows the
initialized prefix. `vector.reserve` moves that prefix to a larger backing when needed. A backing
above 32 KiB grows in its place while the addresses behind it are free.
It returns false if the requested capacity exceeds the limit for the record layout.
`vector.push` and `vector.insert` copy scalars and consume owned elements. Insertion moves
existing records to make room and keeps their order. If either call returns false, it drops the
unused owned element and leaves the vector unchanged. See `examples/cli/stdlib/owned_vector.tetra`.
`vector.clear` drops initialized owned elements before it returns and keeps the allocated
capacity. `vector.pop` and `vector.remove` transfer an element to the caller as an optional
value. They keep capacity, and `remove` preserves the order of the remaining elements.
`vector.get`, `vector.next`, and `vector.as_slice` borrow initialized elements.

On the same target, `deque.new` also supports owned elements, including `String`, `[]u8`, and
flat records with heap-owned fields. `deque.push_front` and `deque.push_back` consume an owned
element. `deque.reserve` preserves element order when the backing grows, even if the live range
wraps. Both pop functions transfer ownership. `deque.get` borrows an element by logical index.
`deque.clear` drops all live elements and keeps the allocated backing.

Use `lib.core.collections.heap.BinaryHeap<T>` for a max heap ordered by `T.less` from `Ord`.
On Linux x86-64 with Memory Runtime V2, it can hold `String` and flat records with owned
fields. `heap.push` consumes its element. `heap.peek` borrows the largest element, and
`heap.pop` transfers it to the caller. `heap.clear` drops all remaining elements and retains
capacity. See `examples/cli/stdlib/owned_heap.tetra`.

Use `lib.core.collections.owned_hash` for a hash map with a flat heap-owned key or value.
Construct an entry with `owned_hash.entry(key, value)` and move it into the map with
`owned_hash.insert`. Inserting an equal key drops the old entry. The entries stand side by
side in one list, and a table of `i32` finds them, so free room of the table costs little.
The map moves entries when it grows, and a removal puts the last entry into the free place.
`get` and `next` borrow an entry, and `remove` transfers the whole entry to the caller.
Use `owned_hash.key` to read its key.
`owned_hash.update(map, key, fn(value: inout V) -> R uses alloc, mem: ...)` changes a value in
its place and gives the result of the function, or `none` without the key.
`get_mut` runs a `ValueEditor` for an existing key. The editor borrows the old value and
returns a replacement. The map drops the old value and leaves the key in place.
`capacity` gives the number of entries the current table can hold before it grows.
See `examples/cli/stdlib/owned_hash.tetra`. This map uses Memory Runtime V2 on Linux x86-64.
Use `owned_hash.new_set<K>()` for a set of heap-owned keys. `set_insert` consumes the
key. An equal key replaces the stored one without changing the count. `set_remove`
drops the key if present. Use `iter`, `set_next`, and `owned_hash.key` to borrow keys.

End a borrowed view before changing its container. `vector.set`, the comparator heap in
`lib.core.collections.vector`, `lib.core.collections.hash`, and the B-tree support scalars only.
See `examples/cli/stdlib/production_collections.tetra` and
`examples/cli/stdlib/collection_growth.tetra`.

P7 adds an internal runtime/storage-planning model for region-aware `Vec`, `StringBuilder`,
`HashMap`, `ByteBuffer`, and `ArenaBuffer` evidence, but that model lives under
`stdlibrt`. It is used to verify storage reports and safe-view provenance for the
web/runtime stack; it is not the allocator-backed runtime for the source-level
`lib.core.collections` generic views.

The P19.1 benchmark gate has a checked dry-run truth-bench-harness artifact for
`p19.1_generic_collections`: a hash-table-equivalent Tetra/C++/Rust source shape with matching
algorithm/input metadata and Tetra proof/allocation/bounds and performance report paths. It is not a
runtime measurement, C++/Rust parity claim, and makes no external benchmark result claim.

- `collections.vec_from_slice(values)` creates a generic `Vec<T>` view over a caller-owned slice and
  records the logical length by scanning it.
- `collections.vec_len(vec)` returns the logical length captured by `vec_from_slice`.
- `collections.vec_first_or(vec, fallback)` returns the first item when present, otherwise
  `fallback`.
- `collections.vec_get_or(vec, index, fallback)` scans to `index` and returns `fallback` for
  negative or missing indexes.
- `collections.hash_map_from_slices(keys, values)` creates a generic `HashMap<K,V>` view over
  caller-owned parallel slices.
- `collections.hash_map_len(map)` returns the captured key count.
- `collections.hash_map_first_value_or(map, fallback)` returns the first value when present,
  otherwise `fallback`.
- `collections.hash_map_get_i32_i32_or(map, key, fallback)` and
  `collections.hash_map_get_u8_i32_or(map, key, fallback)` are the current concrete lookup
  specializations.

- `collections.len_i32(values)` counts the number of `i32` elements by scanning the slice and
  returns that count.
- `collections.contains_i32(values, needle)` returns true when any element is equal to `needle`,
  otherwise false.
- `collections.count_i32(values, needle)` returns the number of elements equal to `needle`.
- `collections.first_or_i32(values, fallback)` returns the first element when the slice is
  non-empty, otherwise `fallback`.

The scan helpers require `uses mem` because they scan slices supplied by the caller. They do not
allocate, mutate the slice, or validate ownership beyond the current slice/effect checks.

## Memory Helper Contract

Use `import lib.core.memory as memory` for capability-bound byte helpers. Calls still require
matching `uses mem` effects and an explicit `cap.mem` token; the import alone does not grant memory
access or validate pointers.

- `memory.memset_u8(dst, value, n, mem)` writes the `UInt8` value to `n` bytes starting at `dst` and
  returns `0`. Passing `0` as the value is the documented clear-buffer pattern once the caller has
  selected a valid writable region. Negative `n` values are rejected before the byte loop and return
  status `2`.
- `memory.memcpy_u8(dst, src, n, mem)` copies `n` bytes from `src` to `dst` in increasing byte order
  and returns `0`. Negative `n` values are rejected before the byte loop and return status `2`.

Both helpers are thin capability wrappers over caller-provided regions. The caller remains
responsible for valid readable/writable memory, suitable sizes, and avoiding overlap assumptions;
these helpers are not bounds checks, null checks, allocation helpers, or host permission grants.

## Writing Raw Memory Safely

For the Memory Production Core, `cap.mem` is not ownership: the token allows a raw operation, but it
does not prove that the pointer still belongs to the caller, that the region is large enough, or
that the same region is not being accessed through another alias. Always check sizes before calling
`memory.memcpy_u8` or `memory.memset_u8`, keep the token and pointer flow local, and avoid
transferring memory-bearing values across task/actor boundaries unless the checker accepts the
transfer.

The runtime bounds diagnostics are a separate production requirement. Until a validated
`tetra.memory.production.v1` report proves those diagnostics for the exercised Linux-x64 path, these
helpers should be used as explicit unsafe building blocks rather than treated as a complete
production allocator/runtime memory model.

The current Linux-x64 slice rejects negative `core.ptr_add` offsets as a runtime bounds diagnostic
before returning the derived pointer. Still check sizes before calling helpers: non-negative offsets
are not yet full upper-bound proofs for arbitrary raw pointers.

`core.borrow_raw` projects a pointer from a live `raw.Allocation` only for the
lexical borrow. A derived `core.ptr_add` pointer cannot escape that borrow, be
stored as an owned pointer, or adopt foreign/interior memory as a
`raw.Allocation`. Keep the allocation owner in the same synchronous frame;
deterministic implicit CFG cleanup or explicit `drop` consumes it exactly once
on every exit edge.

`raw.Layout` validates positive byte and alignment values, power-of-two
alignment no greater than 16, and checked unsigned widening before lowering.
The current V1-022 slice freezes these source, ownership, descriptor, and ABI
rules. Provider-backed allocation, actual free, and recoverable owner-return
execution remain closed until V1-023I; this guide does not claim those runtime
effects early.

The stable helpers reject negative `memcpy_u8` and `memset_u8` lengths with status `2` before
entering the raw byte loop. Positive lengths still rely on the caller selecting valid regions plus
the runtime checks available for the exercised Linux-x64 path.

## Filesystem Contract

`lib.core.filesystem` contains one host-backed linux-x64 slice and several pure string-scanning
helpers. `filesystem.exists(path, io_cap)` calls the runtime
`__tetra_fs_exists(path_ptr, path_len, io_cap)` ABI, requires an explicit `cap.io` token, returns
true when the host path exists, and returns false when the path is missing, contains an embedded NUL
byte, is invalid, too long, or unsupported by the target runtime. The runtime copies `ptr,len` into
a bounded NUL-terminated buffer before using the host filesystem API.

The path-shape helpers scan the ASCII slash character `/`. They do not inspect permissions,
normalize path syntax, resolve `.` or `..`, follow symlinks, or grant filesystem access by import
alone.

Safe intended uses are limited to path-shape checks in tests, examples, and configuration defaults:

- `filesystem.has_leading_slash(path)` returns true only when the first character is `/`. The empty
  string returns false.
- `filesystem.ends_with_slash(path)` returns true only when the final character is `/`. The empty
  string returns false.
- `filesystem.is_root(path)` returns true only for `/`; other strings with a leading slash, trailing
  slash, or multiple slash characters are not root.
- `filesystem.slash_count(path)` counts every `/` character in the string.
- `filesystem.directory_depth(path)` counts non-empty path segments separated by `/`. Leading,
  trailing, and repeated slash characters do not add empty segments.
- `filesystem.exists(path, io_cap)` checks host existence on linux-x64 and linux-x86 through the
  runtime ABI, and has pure `fs_exists`-only linux-x32 smokes. Embedded NUL bytes are rejected
  instead of truncating to a host prefix. linux-x32 programs that mix filesystem calls with
  scheduler runtime surfaces, and other unsupported native targets, report a filesystem runtime
  diagnostic; WASM targets reject the filesystem runtime builtin.

Entries:

- Path: `""`
  - `has_leading_slash`: false
  - `ends_with_slash`: false
  - `is_root`: false
  - `slash_count`: `0`
  - `directory_depth`: `0`

- Path: `"/"`
  - `has_leading_slash`: true
  - `ends_with_slash`: true
  - `is_root`: true
  - `slash_count`: `1`
  - `directory_depth`: `0`

- Path: `"/tmp/cache"`
  - `has_leading_slash`: true
  - `ends_with_slash`: false
  - `is_root`: false
  - `slash_count`: `2`
  - `directory_depth`: `2`

- Path: `"tmp/cache"`
  - `has_leading_slash`: false
  - `ends_with_slash`: false
  - `is_root`: false
  - `slash_count`: `1`
  - `directory_depth`: `2`

- Path: `"/tmp/"`
  - `has_leading_slash`: true
  - `ends_with_slash`: true
  - `is_root`: false
  - `slash_count`: `2`
  - `directory_depth`: `1`

Warning: `filesystem.exists` is an existence probe only. It does not open files, return metadata,
distinguish permission errors from missing paths, or imply cross-platform filesystem support.

## Serialization Boundary Examples

Use `import lib.core.serialization as serialization` for small byte-oriented helpers that make
boundary behavior explicit before values are packed or unpacked.

- `serialization.clamp_u8(value)` returns `0` for negative values, `255` for values greater than
  `255`, and the original value for integers already in the inclusive `0..255` range. For example,
  `clamp_u8(-7) == 0`, `clamp_u8(42) == 42`, and `clamp_u8(300) == 255`.
- `serialization.pack_u8_pair(high, low)` clamps both inputs with `clamp_u8`, then returns
  `high * 256 + low`. For example, `pack_u8_pair(-1, 300) == 255` because the packed high byte
  becomes `0` and the packed low byte becomes `255`.
- `serialization.unpack_u8_high(packed)` and `serialization.unpack_u8_low(packed)` both return `0`
  for a negative packed value. For non-negative packed values, the high byte is `packed / 256`
  clamped to `0..255`, and the low byte is `packed % 256` clamped to `0..255`. For example,
  `unpack_u8_high(-1) == 0`, `unpack_u8_low(-1) == 0`, `unpack_u8_high(297) == 1`, and
  `unpack_u8_low(297) == 41`.
- `serialization.checksum_u8(values)` iterates over the `[]u8` values and returns their integer sum.
  It does not clamp, wrap, hash, authenticate, or encrypt the result; an empty slice returns `0`,
  and `[20, 22]` returns `42`.

Concrete example:

```tetra
import lib.core.serialization as serialization

func serialization_boundary_example() -> Int
uses alloc, mem:
    let packed: Int = serialization.pack_u8_pair(-1, 300)
    let neg_hi: Int = serialization.unpack_u8_high(-1)
    let neg_lo: Int = serialization.unpack_u8_low(-1)
    var payload: []u8 = core.make_u8(2)
    payload[0] = 20
    payload[1] = 22
    let checksum: Int = serialization.checksum_u8(payload)
    if packed == 255 && neg_hi == 0 && neg_lo == 0 && checksum == 42:
        return 42
    return 1
```

## Networking Endpoint Policy Contract

`lib.core.networking` is a stable endpoint policy-helper surface. Its helpers are pure integer
routines for deterministic port and retry choices in examples, smoke tests, docs, and configuration
defaults. They do not open connections, reserve ports, inspect host networking state, perform name
resolution, or grant network permission.

Safe intended uses are limited to endpoint-shape checks in tests, examples, and configuration
defaults:

- `networking.default_port_http()` returns `80`.
- `networking.default_port_https()` returns `443`.
- `networking.clamp_port(port)` clamps an integer to the inclusive port range `0..65535`. Negative
  values return `0`; values above `65535` return `65535`.
- `networking.is_valid_port(port)` returns true for every integer in `0..65535`, including `0`, and
  false for negative values or values greater than `65535`.
- `networking.choose_port(preferred, fallback)` returns `preferred` only when it is in `1..65535`. A
  `preferred` value of `0` is treated as "not selected", so the helper returns
  `clamp_port(fallback)` instead. Invalid preferred values, including negatives and values above
  `65535`, also fall back through `clamp_port`.
- `networking.retry_backoff_ms(attempt, base_ms, max_ms)` starts from `base_ms` clamped at a minimum
  of `0`, doubles once for each loop iteration while `step < attempt`, and caps the result at
  `max_ms` when `max_ms` is non-negative. A negative `attempt` performs no doubling. A negative
  `max_ms` means no upper cap.

Host transport APIs should layer sockets, DNS, HTTP, and timers behind a separate capability
boundary. This module promises deterministic endpoint policy helpers only.

### Networking Runtime Boundary

`lib.core.networking` remains endpoint policy only. Use `lib.core.net` for Linux x86-64 TCP
and epoll. The TechEmpower-compatible web stack uses `lib.core.http` for
HTTP String and byte-buffer request-line routing, request-head framing, and response
byte-buffer helpers.
`lib.core.net.socket` also handles IPv6, UDP, and Unix sockets. `lib.core.net.resolver` looks up
addresses with the system resolver.

Use `lib.core.http.session` to send and receive HTTP/1.1 messages over TCP or TLS. Use
`lib.core.json.codec` for JSON and `lib.core.json.stream` to read it from a `Reader`.
Build the TLS examples with a system C linker and OpenSSL. See
`examples/cli/stdlib/https_json_client.tetra` and `examples/cli/stdlib/https_json_server.tetra` for
the client and server.

For `lib.core.net`, loopback bind/connect ports must be in `0..65535`; `0` remains the
ephemeral-port sentinel, while negative and above-range ports return `-1` before the runtime
serializes a TCP port field.

## Crypto Interface Contract

`crypto.random_name(8)` gives a name that nobody can guess, here of 16 hexadecimal digits.
`lib.core.crypto` is a stable interface-helper surface for deterministic byte-oriented examples,
smoke coverage, and API docs. It does not expose keys, ciphers, signatures, random generation, host
entropy, or authenticated encryption.

Intended uses:

- `crypto.checksum_u8(values)` provides a deterministic checksum for smoke assertions and
  documentation examples.
- `crypto.mix_seed(seed, value)` provides deterministic mixing for repeatable examples.
- `crypto.constant_time_eq_u8(lhs, rhs)` compares byte slices and scans equal-length inputs without
  returning early on the first value mismatch.
- `crypto.interface_strength()` returns a stable marker used by examples to assert that the
  interface module is linked and callable.

Security-sensitive products should layer reviewed algorithms and host entropy behind a separate
capability boundary; this module only promises the interface helpers listed above.

The modules with `capability`, `io`, `mem`, or `mmio` effects do not grant host permission by import
alone. The calling function still declares matching `uses` effects and obtains any required
capability token through the documented unsafe boundary.

## Process Environment

On Linux x86-64, import `lib.core.os.environment` and use the system C linker. `env` accepts
a UTF-8 name without a C terminator. It copies the value and its final NUL into a caller-owned
buffer and returns the byte count before the NUL. An empty value returns zero. A missing value,
invalid text, or a short buffer returns a negative status and leaves the buffer unchanged.

`set_env` accepts a UTF-8 name and value without C terminators. It changes only the current
process environment. Keep all environment access, including calls from linked libraries,
synchronized with changes. See `examples/cli/stdlib/environment_resolver.tetra`.

## Native Threads and Channels

In a standalone Linux x86-64 build with `--memory-runtime-v2`, open a scope with
`core.task_scope_open(-1)`. Start a worker with `core.start_thread(scope, work(args))`.
Pass a direct, synchronous function with scalar arguments and an `Int` result. The worker
can allocate and drop its own values. The call does not pass owned values or borrows.

Pass the returned `NativeThread` to `core.join_thread(scope, thread)`. Check `.error` before
reading `.value`. If no worker is available, or if the handle is stale, join returns an error.
Close the scope with `core.task_scope_close(scope)`. Close waits for any unjoined threads.
The threads run to completion. See `examples/cli/stdlib/scoped_threads.tetra` for a build that
runs on two workers.

Use `lib.core.sync.mpsc.scoped` to move owned messages between these workers. Build
`examples/cli/stdlib/scoped_channels.tetra` with `--memory-runtime-v2 --actor-workers 3`.
Pass a `Runner` to `with_channel<T, R>`. Its `run` method receives the scope and the
channel. Its associated `Channel` type is `mpsc.Channel<T>`. A worker can take a
`Sender<T>` as an argument. The root keeps the receiver.

Allocate one `staging<T>()` slice per caller. If `send` succeeds, it clears the
staging slot and the channel owns the message. If it fails, the caller still owns
the message. `receive` moves a message into the slot. Before the next receive, move
the owned value out or drop it with `core.__collection_drop_span_internal`, as the
example shows. Closing the sender stops new messages
and wakes waiting producers. Receive returns `END` once the closed channel is empty.
When the callback returns, `with_channel` closes the sender, joins any remaining
workers, and drops unread messages. The callback must leave scope close to
`with_channel`. Supported messages are packed scalars, `String`, and flat records
with heap-owned fields that the Memory runtime supports.

On Linux x86-64, use `lib.core.sync.thread` with the system C linker and `pthread`. Link
`lib.core.sync.locks`, `.primitives`, and `.mpsc` with `atomic`. Keep shared storage live until all
threads join. Close each handle after its callers finish.

Use `mpsc.value_channel` to send `i32`, `u8`, `u16`, or `bool` by value. Use `mpsc.channel` to send
references to caller-owned data. Keep each referenced message live until the receiver finishes
using it. The channel does not transfer ownership of that data. See
`examples/cli/stdlib/synchronization.tetra`.

## Formatting

Use `lib.core.fmt.format` to replace `{}` with strings in order. Use
`fmt.format_display<T>` for a slice of values that implement `fmt.Display`. Double a brace
to keep it in the output. The functions write into a caller-owned byte buffer and return
the number of bytes written. Discard the partial output if the result is negative.

Use `fmt.display<T>` or `fmt.debug<T>` for one value. `String`, `Bool`, `Int`, `i64`, and
`u64` implement both protocols. String debug output adds quotes and escapes quotes,
backslashes, and ASCII control bytes. A custom type supplies a `display` or `debug` method
with the same buffer contract. See `examples/cli/stdlib/format.tetra`.

## Testing Status Helpers

Use `import lib.core.testing as testing` for small status-returning checks in examples, smoke tests,
and documentation tests. These helpers use process-style status conventions: `0` means pass and `1`
means fail.

Entries:

- Helper: `testing.assert_true(value)`
  - Pass status: `0` when `value` is true
  - Fail status: `1` when `value` is false

- Helper: `testing.assert_false(value)`
  - Pass status: `0` when `value` is false
  - Fail status: `1` when `value` is true

- Helper: `testing.assert_eq_i32(actual, expected)`
  - Pass status: `0` when both `i32` values are equal
  - Fail status: `1` when they differ

Use `assert_eq<T>` and `assert_ne<T>` for types with equality. Use `assert_ok`
and `assert_err` to check for a zero or nonzero `Int` status, respectively.

Use `testing.combine(lhs, rhs)` to merge status values. It returns `lhs` when `lhs` is non-zero,
otherwise it returns `rhs`, so the first failing status is preserved and later checks run only as
far as the caller chooses to evaluate them.

## Time Duration Helpers

Use `time.unix_ms()` for the milliseconds since 1970.
Use `import lib.core.time as time` for small duration arithmetic that stays in integer milliseconds
or seconds and has no effects.

- `time.millis_from_seconds(seconds)` converts seconds to milliseconds by multiplying by `1000`. A
  negative seconds value is treated as a negative duration and clamps to `0`; values that would
  overflow `Int` saturate to `2147483647`.
- `time.seconds_from_millis(milliseconds)` converts milliseconds to seconds by integer division by
  `1000`. A negative milliseconds value is treated as a negative duration and clamps to `0`.
- `time.clamp_timeout_ms(value, lo, hi)` clamps a millisecond timeout to the inclusive `lo`/`hi`
  range supplied by the caller.
- `time.add_duration_ms(base, delta)` adds the millisecond `delta` to `base`. If the result would be
  negative, it returns `0`; if a positive result would overflow `Int`, it returns `2147483647`;
  otherwise it returns the summed millisecond duration. A negative `base` can still recover when a
  positive `delta` makes the sum non-negative.

## Native Library Examples

On Linux x86-64, build the file tools with:

```sh
./tetra build -o .cache/tfind examples/cli/stdlib/tfind.tetra
./tetra build -o .cache/tgrep examples/cli/stdlib/tgrep.tetra
```

`tfind [--] ROOT [NAME]` walks directories without following symbolic links.
If you supply `NAME`, it compares each entry's full name. `tgrep [-i] [--]
NEEDLE [FILE]` searches a file or standard input. `-i` ignores ASCII letter
case. The tool returns `1` if no line matches and `2` on error. It rejects
lines longer than 1 MiB.

`lib.core.os.args_into` reads NUL-separated arguments from Linux procfs into a caller
buffer. `lib.core.cli` reads byte ranges from that buffer and respects `--`.
`lib.core.fs` accepts NUL-terminated paths as byte slices, including paths with
non-UTF-8 bytes. Pair each successful `open` with `close`. Use separate storage
for each directory cursor and output buffer. For `read_all`, supply one byte
beyond the maximum accepted length so the function can detect excess input.
Use `mmap_read` only while the file size is stable. It unmaps before returning.

`lib.core.string.StringBuf` owns its UTF-8 bytes. Its append operations return
`false` when the input is malformed or does not fit. Use `copy_with_capacity`
to make a larger buffer. `lib.core.fmt` writes decimal integers and substitutes
string arguments into `{}` slots in a caller buffer. `lib.core.json.value`
validates a complete JSON document and indexes it in a caller token table.
It keeps numbers as source bytes. It does not reject duplicate object keys.

On Linux x86-64, `instant_now` reads the monotonic clock and `system_time_now`
reads UTC. Use `duration_between` with monotonic samples and `format_iso8601`
with UTC samples. `lib.core.crypto.fill_random` fills a caller buffer with
bytes from the Linux kernel. If it returns an error, discard the partial data.

`lib.core.tls` uses system OpenSSL. Build programs that use this module with `-l ssl -l crypto`.
Without these options every context has the status `UNAVAILABLE`. The client uses the system trust
store by default and verifies the server DNS name. Close each context and stream once, and close the
underlying socket separately. Configure socket timeouts and handle SIGPIPE before using the blocking
transport.

## Experimental Mirrors

Experimental mirrors are production compatibility shims in the `v0.4.0` surface: each mirror
forwards to the matching `lib.core.*` module so legacy imports keep compiling. The mirror namespace
still has no stability guarantees for new API growth, so prefer the stable replacement in new code.

Entries:

- Experimental import: `import lib.experimental.async as async`
  - Stable replacement: `import lib.core.async as async`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.collections as collections`
  - Stable replacement: `import lib.core.collections as collections`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.crypto as crypto`
  - Stable replacement: `import lib.core.crypto as crypto`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.filesystem as filesystem`
  - Stable replacement: `import lib.core.filesystem as filesystem`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.io as io`
  - Stable replacement: `import lib.core.io as io`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.math as math`
  - Stable replacement: `import lib.core.math as math`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.memory as memory`
  - Stable replacement: `import lib.core.memory as memory`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.networking as networking`
  - Stable replacement: `import lib.core.networking as networking`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.serialization as serialization`
  - Stable replacement: `import lib.core.serialization as serialization`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.slices as slices`
  - Stable replacement: `import lib.core.slices as slices`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.strings as strings`
  - Stable replacement: `import lib.core.strings as strings`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.sync as sync`
  - Stable replacement: `import lib.core.sync as sync`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.testing as testing`
  - Stable replacement: `import lib.core.testing as testing`
  - Status: Experimental mirror; no stability guarantees.

- Experimental import: `import lib.experimental.time as time`
  - Stable replacement: `import lib.core.time as time`
  - Status: Experimental mirror; no stability guarantees.

## Runnable Examples

Compile the default linux-x64 smoke profile without running it:

```sh
./tetra smoke --target linux-x64 --run=false
```

The default linux-x64 smoke profile is intentionally narrower than the stable stdlib completeness
workflow. In the current profile, `core_math_smoke` and `core_memory_smoke` are active smoke cases;
the other stable-core `examples/core_*_smoke.tetra` files are reported through `excluded_examples`
with `not part of linux-x64 smoke profile`.

Run a focused native example:

```sh
./tetra run --target linux-x64 examples/cli/core/data/core_math_smoke.tetra
```

Check all stable module docs and doctests:

```sh
bash scripts/dev/verify run documentation
```

## Using A Module

Prefer examples already tracked in `examples/` or documented in
`docs/spec/standard_library/stdlib.md`. Before release, every stable module must have:

- API docs generated by `./tetra doc`.
- At least one parseable documentation example where appropriate.
- Effects metadata where required by the stdlib spec.
- Coverage in `bash scripts/dev/verify full` or the current release gate.

## Verification

Use this stdlib completeness workflow before changing the release-covered module set or any
`lib/core` or `lib/experimental` API docs:

```sh
mkdir -p reports
./tetra doc \
  lib/core \
  lib/experimental \
  examples/cli/core/surface/core_accessibility_smoke.tetra \
  examples/actors/async/core_async_smoke.tetra \
  examples/cli/core/memory/core_capability_smoke.tetra \
  examples/cli/core/data/core_collections_smoke.tetra \
  examples/cli/core/surface/core_component_smoke.tetra \
  examples/cli/core/surface_app/core_widgets_smoke.tetra \
  examples/cli/core/memory/core_crypto_smoke.tetra \
  examples/cli/core/platform/core_filesystem_smoke.tetra \
  examples/cli/core/platform/core_http_smoke.tetra \
  examples/cli/core/platform/core_io_smoke.tetra \
  examples/cli/core/data/core_json_smoke.tetra \
  examples/cli/core/data/core_math_smoke.tetra \
  examples/cli/core/memory/core_memory_smoke.tetra \
  examples/cli/core/platform/core_net_smoke.tetra \
  examples/cli/core/platform/core_networking_smoke.tetra \
  examples/cli/core/data/core_serialization_smoke.tetra \
  examples/cli/core/data/core_slices_smoke.tetra \
  examples/cli/core/data/core_strings_smoke.tetra \
  examples/cli/core/runtime/core_sync_smoke.tetra \
  examples/cli/core/runtime/core_testing_smoke.tetra \
  examples/cli/core/platform/core_time_smoke.tetra \
  > reports/stdlib-api-docs.md
bash scripts/dev/verify run documentation
```

This workflow catches missing stable module docs, doctests, effects metadata, and generated API
rendering for `lib.core.*` and `lib.experimental.*` modules and their release-covered core smoke
examples. This is the separate stable stdlib verification workflow for stable-core smoke evidence
that is outside the default linux-x64 smoke profile. The `documentation` test is the completeness
gate; the `./tetra doc lib/core lib/experimental ...` command proves the public API docs render for
the same stdlib surface.

Use this separate examples workflow before changing the example index or smoke profile:

```sh
mkdir -p reports
./tetra doc examples > reports/examples-docs.md
./tetra smoke --list --format=json > reports/smoke-list-linux-x64.json
```

The examples workflow validates example-only generated docs, catches missing example rows through
`validate-example-index`, and catches smoke-profile drift through
`./tetra smoke --list --format=json` plus `validate-smoke-list`. Its smoke-list semantics are
intentionally binary for each example: active cases belong in `cases`, while examples outside the
default linux-x64 profile belong in `excluded_examples` with an explicit reason.
