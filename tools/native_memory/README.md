# Native memory worker

The [allocator worker](worker.t4), its [adapter](bridge.t4) and the
[control contract](contract/heap_calls.t4) belong to the
[bounded allocator comparison](../native_frontend/README.md#allocator-lifecycle). That document
shows how to build and run them. The memory tests themselves are suites of the
[test core](../native_verify/README.md), for example `value_owners`, `memory_runtime` and
`heap_threads`.
