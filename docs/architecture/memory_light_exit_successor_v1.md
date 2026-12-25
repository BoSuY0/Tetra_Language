# Light exit of the memory runtime, successor v1

## Decision

The owner decided on 2026-12-25 that a program no longer computes sealed evidence about itself when
it ends. Nothing outside of the process could read that evidence, and each program with a heap paid
about 15 million instructions and 13 KB of code for it. This note succeeds the parts of
`execution_kernel_memrt_binding_v1.md` that are named below. That document keeps its text and
digests as a record.

## What no longer exists in a native program

- The lifecycle authority page, its control word, and the profile and configuration records.
- The frozen teardown plan, its receipt, the freeze set and the external plan.
- The mutable manifest, the progress records and the sealed control page.
- The entry `__tetra_memory_shutdown_v2`. Object files could never bind it: they reach only
  allocate, drop begin and drop finish.
- The faults MEMRT2012, MEMRT2013, MEMRT2014 and MEMRT2019. Their numbers stay reserved.
- The part of MEMRT2011 that compared layout digests in the root at the end. No check reports a
  change of these constant words any more. A changed provider digest is still MEMRT2010.

## What stays

At the end of `main` the runtime still does these steps, in this order:

1. Return the deferred and the kept memory.
2. End the process region.
3. Fail with MEMRT2011 and status 70 if an owner is left. This is the leak check.
4. Compare the counters of the process with the sums of its classes.
5. Detach the main worker and restore its thread register.
6. Unmap all spans, the page map and the records, so the telemetry reports no reserved bytes.

The kernel takes back the root, the authority records and the worker records with the process. The
checks for wild, stale and double releases do not change.

## Provider contract

The registry in `tetra-compiler/runtime/memory_symbols.t4` has 17 entries. Their leaves keep the
digests of version 3. The digest of the following text, with one line feed at the end, names the
provider in snapshots and authority records:
`028ae1108b711ec0fe0288812bce1cab8a028b180e79ae444125e0e54347513d`.

```text
schema=tetra.memrt.full-provider-contract.v4
target=linux-x64
module=__memrt
symbol_count=17
status_abi_sha256=422e7d3a6716ee4d5de577473226a9d9cda99490bc95ebcc570f000de263bf4e
symbol=__tetra_memory_reserve_v1|sha256:f05acdec46f4c8ac65de443177422dd1f9b3195faa4ee1bc0818bfd051c5a5d9
symbol=__tetra_memory_commit_v1|sha256:5db85405821f40762538339a11b263c903b649b551391e5246fc2262050c84ba
symbol=__tetra_memory_decommit_v1|sha256:706a5c85e9e5529820aa6e89654eda903df49b05df7f4d8c3359ded5d2740dd3
symbol=__tetra_memory_release_v1|sha256:bce22d2fbb3bba7a33c32fa2e400397b766c98d79ffabc405e6d71502f980b62
symbol=__tetra_memory_trim_v1|sha256:2e7d2c66640583b1bd24479dd5ef92a2e3d5439c505ce3a1fea9a016227e9a9c
symbol=__tetra_memory_footprint_v1|sha256:83c7a813e4fec6542323a1bd266aa47884dcd308de21192c5716ec94b540347f
symbol=__tetra_memory_init_v2|sha256:fbf11399b2c958f2efc5c62fcd4f56bbff9cb54e3a3ab17a07eae09dbc0449e7
symbol=__tetra_memory_worker_attach_v2|sha256:e947f9d158651645fcfbbb815e1ced3a88f743aea2c972779a9ff1ec86d6bb86
symbol=__tetra_memory_worker_detach_v2|sha256:4ed8b7c10415bd6dd6a4987e5ac2954b03677eceac530807945917639baae27b
symbol=__tetra_memory_allocate_v2|sha256:c2f0746b3dd8bb166f2dcaa45f23947e90c3efca9aec63b2388f3abc56628f97
symbol=__tetra_memory_drop_begin_v2|sha256:41d492f671c837735279a41a62c920de89978c771ff454983d6b8e3a7359c423
symbol=__tetra_memory_drop_finish_v2|sha256:de3fbc2eba183460570e0e8ac7b74d6190a5d87f076e2ebac76a7d9eb53323ec
symbol=__tetra_memory_domain_open_v2|sha256:0b134adf1d5af73426588b95d77dc8d9f552c703f91a010239fa1698095f5dbb
symbol=__tetra_memory_domain_move_v2|sha256:0ee78c3f5c1b13442bffd4b2ef173ff5420177244fb1f39ebda429282d907688
symbol=__tetra_memory_domain_close_v2|sha256:dab602fe857c984f5d851d638a44d9df845c10ca57e0d21a9bfd9ffe96c8c741
symbol=__tetra_memory_trim_v2|sha256:a6a320e2587d665fe0fd8326c37fcb35b9cab9486f6cb295935dde6890930cd4
symbol=__tetra_memory_telemetry_snapshot_v2|sha256:f4325ddb22b7908d0291f11445ec83eb0b023f04bcce752fe8de68f8d1531cdf
```

## Kept memory

The block heap keeps some freed memory for the next allocations and gives the rest back to the
system. Each heap keeps at most 64 KiB and an eighth of the memory that its blocks hold. The
newest freed item always stays, up to 256 KiB. A program that takes the same memory again
raises this bound by a quarter of what it took, so a loop soon runs without system calls. The
bound is never above 1 MiB. The heap of an ended thread keeps the same amount without the
eighth of its live memory, and all these heaps together keep at most 1 MiB. Before this change
each heap kept up to 1 MiB after any burst.
