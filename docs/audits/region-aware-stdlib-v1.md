# Region-Aware Stdlib v1 Closure

Goal slice: P19.0 Region-aware Stdlib v1.

Baseline: `tetra.truthful-performance-core.baseline.20260602.v1`.

Status: complete for the bounded P19.0 slice after focused implementation and
verification.

## Scope

P19.0 adds a region-aware runtime standard-library helper layer and a
machine-checkable coverage report for the master-plan target list:
`StringBuilder`, `Vec<T>`/array equivalent, `HashMap<K,V>`, JSON
parser/builder, HTTP parser/builder, PostgreSQL protocol helpers, buffers, and
ring buffers.

The implemented collection helpers are deliberately narrow byte-oriented
runtime helpers. They prove region-first storage and report-visible copy/heap
boundaries without promoting broad public generic collection APIs.

## Implemented Rows

- **Row:** StringBuilder
  - **Status:** `implemented_narrow`
  - **Evidence:** `NewStringBuilder`, `StringBuilder.View`, `StorageReport.HiddenHeap=false`

- **Row:** Vec/Array equivalent
  - **Status:** `implemented_narrow`
  - **Evidence:** `NewVecBytes`, `AppendBorrowed`, borrowed `BytesView`

- **Row:** HashMap
  - **Status:** `implemented_narrow`
  - **Evidence:** `NewHashMapBytes`, fixed-capacity open addressing, retained key/value copy reports

- **Row:** JSON parser/builder
  - **Status:** `implemented_narrow`
  - **Evidence:** `ParseValueView`, `AppendValue`, `AppendString`, borrowed/copy JSON reports

- **Row:** HTTP parser/builder
  - **Status:** `implemented_narrow`
  - **Evidence:** `ParseRequestViewInRegion`, `AppendResponseWithReport`, request/response reports

- **Row:** PostgreSQL protocol helpers
  - **Status:** `implemented_narrow`
  - **Evidence:** `AppendBindFormat`, `DecodeDataRowBorrowed`, `RowDecodeReport`

- **Row:** Buffers
  - **Status:** `implemented_narrow`
  - **Evidence:** `NewByteBuffer`, `ByteBuffer.View`, `StorageReport`

- **Row:** Ring buffers
  - **Status:** `implemented_narrow`
  - **Evidence:** `NewRingBuffer`, contiguous borrowed views, wrapped copied snapshots

- **Row:** Borrowed views
  - **Status:** `evidence_only`
  - **Evidence:** `BytesView` storage/provenance metadata

- **Row:** Copy reports
  - **Status:** `evidence_only`
  - **Evidence:** `CopyOperations`, `BytesCopied`, JSON copied strings, wrapped ring snapshots

- **Row:** No hidden heap reports
  - **Status:** `evidence_only`
  - **Evidence:** `HiddenHeap=false`, `HeapAllocations=0`, report-visible heap fallback

- **Row:** Production boundaries
  - **Status:** `boundary_documented`
  - **Evidence:** validator rejects fake production web/db/result claims

## Code Changes

- `compiler/internal/stdlibrt/collections.go` adds byte-oriented
  `StringBuilder`, `VecBytes`, `HashMapBytes`, and `RingBuffer` helpers.
- `StorageReport` now records `CopyOperations`, `BytesCopied`, and
  `BorrowedViews`.
- `compiler/internal/stdlibrt/region_aware_coverage.go` adds
  `RegionAwareStdlibCoverage()` and `ValidateRegionAwareStdlibCoverage()`.
- Focused tests cover real helper behavior, target-row coverage, and negative
  fake-claim validation.

## Graphify Navigation Evidence

Graphify MCP was used before concrete file inspection:

```text
query_graph: P19.0 Region-aware Stdlib v1 StringBuilder Vec Array HashMap JSON parser builder HTTP
parser builder PostgreSQL protocol helpers buffers ring buffers region-first borrowed views copy
only when needed no hidden heap report Tetra_Language
query_graph: compiler internal stdlibrt jsonrt httprt pgrt request region StringBuilder Vec HashMap
ring buffer allocation report borrowed views copy reports hidden heap
get_neighbors: collections.go
get_neighbors: request_view.go
get_neighbors: AppendBindFormat()
get_neighbors: appendTypedPayload()
get_neighbors: ParseRequestViewInRegion()
shortest_path: collections.go -> ParseRequestView
shortest_path: collections.go -> AppendBindFormat
```

The graph identified `compiler/internal/stdlibrt/collections.go`,
`compiler/internal/jsonrt/view.go`, `compiler/internal/httprt/request_view.go`,
`compiler/internal/httprt/request_region.go`, and
`compiler/internal/pgrt/wire.go` as the concrete P19.0 surface.

## Verification Evidence

RED evidence:

```bash
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/internal/stdlibrt -run \
  'TestRegionAwareStdlibHelpersUseRegionReportsAndBorrowedViews|'\
'TestRegionAwareStdlibCoverageCoversP19PlanList|'\
'TestRegionAwareStdlibCoverageRejectsFakeClaims' -count=1
```

Initial result: failed at compile time for the intended reason:
`NewStringBuilder`, `NewVecBytes`, `NewHashMapBytes`,
`HashMapBytesOptions`, `NewRingBuffer`, `RegionAwareStdlibCoverage`, and
`ValidateRegionAwareStdlibCoverage` did not exist.

Focused GREEN evidence:

```bash
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/internal/stdlibrt -run \
  'TestRegionAwareStdlibHelpersUseRegionReportsAndBorrowedViews|'\
'TestRegionAwareStdlibCoverageCoversP19PlanList|'\
'TestRegionAwareStdlibCoverageRejectsFakeClaims' -count=1
```

Result: pass.

Relevant runtime package evidence:

```bash
GOCACHE=$(pwd)/.cache/go-build-ideal-plan go test ./compiler/internal/stdlibrt \
  ./compiler/internal/jsonrt ./compiler/internal/httprt ./compiler/internal/pgrt -count=1
```

Result: pass.

## Non-Claims

- P19.0 does not claim a full production web stack.
- P19.0 does not claim an official TechEmpower result.
- P19.0 does not claim a production PostgreSQL stack or production database
  pool.
- P19.0 does not add a broad public generic `Vec<T>` or `HashMap<K,V>` API.
- P19.0 does not change safe-program semantics or add a public runtime mode.
