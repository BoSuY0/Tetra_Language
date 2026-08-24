package surfaceplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

func TestPreparedRasterPlanV1DescriptorAndCapacityGolden(t *testing.T) {
	const activeDescriptorSHA256 = "5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad"
	if FrozenDescriptorContractSHA256V1 != activeDescriptorSHA256 {
		t.Fatalf(
			"frozen descriptor digest = %s, want V63 %s",
			FrozenDescriptorContractSHA256V1,
			activeDescriptorSHA256,
		)
	}
	if got := DescriptorContractDigestV1; got != mustDigestV1(t, FrozenDescriptorContractSHA256V1) {
		t.Fatalf("descriptor digest = %x", got)
	}
	fixed, err := RasterFixedMaximumEquationV1()
	if err != nil {
		t.Fatalf("fixed maximum equation: %v", err)
	}
	if fixed != RasterFixedMaximumBytesV1 {
		t.Fatalf("fixed maximum = %d, want %d", fixed, RasterFixedMaximumBytesV1)
	}
	if fixed+RasterImmutableMaximumBytesV1 != RasterPlanMaximumBytesV1 {
		t.Fatalf("cap equation = %d + %d", fixed, RasterImmutableMaximumBytesV1)
	}

	input := validPreparedInputV1(t)
	first, err := PrepareRasterPlanV1(input)
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	second, err := PrepareRasterPlanV1(input)
	if err != nil {
		t.Fatalf("prepare second: %v", err)
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("prepared plan is not deterministic")
	}
	raw := first.Bytes()
	if binary.LittleEndian.Uint32(raw[72:76]) != RasterSectionCountV1 {
		t.Fatalf("section count = %d", binary.LittleEndian.Uint32(raw[72:76]))
	}
	for index := uint32(0); index < RasterSectionCountV1; index++ {
		at := RasterSectionTableOffsetV1 + int(index)*SurfacePlanSectionBytesV1
		if got := binary.LittleEndian.Uint32(raw[at : at+4]); got != index+1 {
			t.Fatalf("section %d kind = %d", index, got)
		}
	}
	validated, err := ValidatePreparedRasterPlanV1(raw)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if validated.Digest() != first.Digest() {
		t.Fatalf("validated digest = %x, want %x", validated.Digest(), first.Digest())
	}
}

func TestPreparedRasterPlanV1IsImmutableAfterPublication(t *testing.T) {
	input := validPreparedInputV1(t)
	plan, err := PrepareRasterPlanV1(input)
	if err != nil {
		t.Fatal(err)
	}
	want := plan.Bytes()

	input.SourceBundle[0] ^= 0xff
	input.ImmutablePayload[0] ^= 0xff
	input.Nodes[0].TileWidth = 1
	if got := plan.Bytes(); !bytes.Equal(got, want) {
		t.Fatal("published plan changed after input mutation")
	}

	exposed := plan.Bytes()
	exposed[0] ^= 0xff
	if got := plan.Bytes(); !bytes.Equal(got, want) {
		t.Fatal("Bytes exposed mutable plan storage")
	}

	mutated := append([]byte(nil), want...)
	immutableAt := RasterSectionTableOffsetV1 + int(
		SectionRasterImmutableV1-1,
	)*SurfacePlanSectionBytesV1
	immutableOffset := binary.LittleEndian.Uint64(mutated[immutableAt+16 : immutableAt+24])
	immutableBytes := binary.LittleEndian.Uint64(mutated[immutableAt+24 : immutableAt+32])
	mutated[immutableOffset+immutableBytes-1] ^= 1
	if _, err := ValidatePreparedRasterPlanV1(mutated); err == nil ||
		!strings.Contains(err.Error(), "digest") {
		t.Fatalf("payload mutation error = %v", err)
	}
}

func TestPreparedRasterPlanV1RejectsSectionsPaddingAndCapacity(t *testing.T) {
	plan := mustPreparedPlanV1(t)
	raw := plan.Bytes()

	tests := []struct {
		name   string
		mutate func([]byte)
		want   string
	}{
		{
			name: "eight section compatibility",
			mutate: func(candidate []byte) {
				binary.LittleEndian.PutUint32(candidate[72:76], 8)
			},
			want: "section_count",
		},
		{
			name: "reordered section",
			mutate: func(candidate []byte) {
				binary.LittleEndian.PutUint32(
					candidate[RasterSectionTableOffsetV1:RasterSectionTableOffsetV1+4],
					2,
				)
			},
			want: "section kind",
		},
		{
			name: "overlapping section",
			mutate: func(candidate []byte) {
				first := RasterSectionTableOffsetV1
				second := first + SurfacePlanSectionBytesV1
				binary.LittleEndian.PutUint64(
					candidate[second+16:second+24],
					binary.LittleEndian.Uint64(candidate[first+16:first+24]),
				)
			},
			want: "canonical offset",
		},
		{
			name: "nonzero alignment padding",
			mutate: func(candidate []byte) {
				candidate[len(candidate)-1] = 1
			},
			want: "padding",
		},
		{
			name: "unknown enum",
			mutate: func(candidate []byte) {
				pass := sectionOffsetForTestV1(t, candidate, SectionPassV1)
				binary.LittleEndian.PutUint32(candidate[pass+4:pass+8], 99)
			},
			want: "pass kind",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			candidate := append([]byte(nil), raw...)
			test.mutate(candidate)
			writePlanDigestV1(candidate)
			if _, err := ValidatePreparedRasterPlanV1(candidate); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}

	maxCounts := RasterCountsV1{
		Passes: MaxRasterPassesV1, Batches: MaxRasterBatchesV1,
		Nodes: MaxRasterNodesV1, Edges: MaxRasterEdgesV1,
		Spans: MaxRasterSpansV1, Commits: MaxRasterCommitsV1,
		CacheRefs: MaxRasterCacheRefsV1, ClipSnapshots: MaxRasterClipSnapshotsV1,
		ResourceRefs: MaxRasterResourceRefsV1,
	}
	if total, err := CheckRasterCapacityV1(maxCounts, RasterImmutableMaximumBytesV1); err != nil ||
		total != RasterPlanMaximumBytesV1 {
		t.Fatalf("exact maximum = %d, %v", total, err)
	}
	maxPlusOne := []struct {
		name   string
		mutate func(*RasterCountsV1)
	}{
		{name: "passes", mutate: func(counts *RasterCountsV1) { counts.Passes++ }},
		{name: "batches", mutate: func(counts *RasterCountsV1) { counts.Batches++ }},
		{name: "nodes", mutate: func(counts *RasterCountsV1) { counts.Nodes++ }},
		{name: "edges", mutate: func(counts *RasterCountsV1) { counts.Edges++ }},
		{name: "spans", mutate: func(counts *RasterCountsV1) { counts.Spans++ }},
		{name: "commits", mutate: func(counts *RasterCountsV1) { counts.Commits++ }},
		{name: "cache references", mutate: func(counts *RasterCountsV1) { counts.CacheRefs++ }},
		{name: "clip snapshots", mutate: func(counts *RasterCountsV1) { counts.ClipSnapshots++ }},
		{
			name:   "resource references",
			mutate: func(counts *RasterCountsV1) { counts.ResourceRefs++ },
		},
	}
	for _, test := range maxPlusOne {
		t.Run("max plus one "+test.name, func(t *testing.T) {
			candidate := maxCounts
			test.mutate(&candidate)
			if _, err := CheckRasterCapacityV1(candidate, RasterImmutableMaximumBytesV1); err == nil {
				t.Fatalf("accepted max+1 %s", test.name)
			}
		})
	}
	if _, err := CheckRasterCapacityV1(maxCounts, RasterImmutableMaximumBytesV1+1); err == nil {
		t.Fatal("accepted max+1 immutable bytes")
	}
	if _, err := checkedMulV1(math.MaxUint64, 2); err == nil {
		t.Fatal("accepted overflowing size multiplication")
	}
}

func TestFusedPreparedRasterPlanV1RejectsPartitionsAndFirstEdge(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*RasterPlanInputV1)
		want   string
	}{
		{
			name: "gapped node partition",
			mutate: func(input *RasterPlanInputV1) {
				input.Batches[0].FirstNode = 1
			},
			want: "node partition",
		},
		{
			name: "gapped commit partition",
			mutate: func(input *RasterPlanInputV1) {
				input.Batches[0].FirstCommit = 1
			},
			want: "commit partition",
		},
		{
			name: "overlapping node partition",
			mutate: func(input *RasterPlanInputV1) {
				input.Batches[0].Flags = 0
				input.Batches = append(input.Batches, BatchInputV1{
					TerminalPassID: 0, LaneCount: 1, Flags: BatchFlagLastInPlanV1,
					FirstNode: 0, NodeCount: 1, FirstCommit: 1,
					OutputBytes: input.Batches[0].OutputBytes, ScratchBytes: input.Batches[0].ScratchBytes,
				})
			},
			want: "node partition",
		},
		{
			name: "overlapping commit partition",
			mutate: func(input *RasterPlanInputV1) {
				input.Batches[0].Flags = 0
				input.Batches = append(input.Batches, BatchInputV1{
					TerminalPassID: 0, LaneCount: 1, Flags: BatchFlagLastInPlanV1,
					FirstNode: 1, FirstCommit: 0, CommitCount: 1,
					OutputBytes: input.Batches[0].OutputBytes, ScratchBytes: input.Batches[0].ScratchBytes,
				})
			},
			want: "commit partition",
		},
		{
			name: "wrong no-edge sentinel",
			mutate: func(input *RasterPlanInputV1) {
				input.Nodes[0].FirstEdge = 0
			},
			want: "first_edge",
		},
		{
			name: "global barrier flag",
			mutate: func(input *RasterPlanInputV1) {
				input.Passes[0].Flags = 3
			},
			want: "pass flags",
		},
		{
			name: "wrong tile coverage",
			mutate: func(input *RasterPlanInputV1) {
				input.Nodes[0].TileWidth = 63
			},
			want: "64x64",
		},
		{
			name: "zero span bytes",
			mutate: func(input *RasterPlanInputV1) {
				input.Spans[1].Bytes = 0
			},
			want: "span alignment",
		},
		{
			name: "copy row byte mismatch",
			mutate: func(input *RasterPlanInputV1) {
				input.Commits[0].ByteCount--
			},
			want: "copy commit",
		},
		{
			name: "undersized batch output",
			mutate: func(input *RasterPlanInputV1) {
				input.Batches[0].OutputBytes--
			},
			want: "batch span capacity",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validPreparedInputV1(t)
			test.mutate(&input)
			if _, err := PrepareRasterPlanV1(input); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestFusedPreparedRasterPlanV1RequiresSameTileAndLaneClosure(t *testing.T) {
	input := validFusedInputV1(t)
	if _, err := PrepareRasterPlanV1(input); err != nil {
		t.Fatalf("valid fused closure: %v", err)
	}

	missing := validFusedInputV1(t)
	missing.Nodes[0].TileWidth = 32
	if _, err := PrepareRasterPlanV1(missing); err == nil ||
		!strings.Contains(err.Error(), "fused closure") {
		t.Fatalf("missing predecessor closure error = %v", err)
	}

	crossLane := validFusedInputV1(t)
	crossLane.LaneCount = 2
	crossLane.Batches[0].LaneCount = 2
	crossLane.Nodes[1].LaneID = 1
	crossLane.Spans = append(
		crossLane.Spans,
		SpanInputV1{
			Space:       SpanLaneOutputV1,
			AccessFlags: SpanAccessWriteV1,
			OwnerLane:   1,
			Bytes:       64 * 64 * 4,
			Alignment:   64,
			RowBytes:    64 * 4,
			RowStride:   64 * 4,
			RowCount:    64,
			Generation:  11,
			Flags:       SpanFlagExactOutputV1,
		},
		SpanInputV1{
			Space:       SpanLaneScratchV1,
			AccessFlags: SpanAccessReadV1 | SpanAccessWriteV1,
			OwnerLane:   1,
			Bytes:       64 * 64 * 4,
			Alignment:   64,
			RowBytes:    64 * 4,
			RowStride:   64 * 4,
			RowCount:    64,
			Generation:  11,
		},
	)
	crossLane.Nodes[1].OutputSpan = 4
	crossLane.Nodes[1].ScratchSpan = 5
	crossLane.Edges[0].ProducerSpan = 1
	crossLane.Edges[0].ConsumerSpan = 5
	crossLane.Commits[0].LaneID = 1
	crossLane.Commits[0].SourceSpan = 4
	if _, err := PrepareRasterPlanV1(crossLane); err == nil ||
		!strings.Contains(err.Error(), "cross-lane") {
		t.Fatalf("cross-lane transient edge error = %v", err)
	}

	duplicate := validFusedInputV1(t)
	duplicate.Nodes = append(duplicate.Nodes, duplicate.Nodes[1])
	duplicate.Batches[0].NodeCount++
	if _, err := PrepareRasterPlanV1(duplicate); err == nil ||
		!strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("duplicate fused closure error = %v", err)
	}
}

func TestPreparedRasterPlanV1RejectsSpanPrivacyAndSnapshotMutations(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*RasterPlanInputV1)
		want   string
	}{
		{
			name: "overlapping frame destination",
			mutate: func(input *RasterPlanInputV1) {
				input.Spans = append(input.Spans, input.Spans[3])
			},
			want: "destination span",
		},
		{
			name: "privacy substitution",
			mutate: func(input *RasterPlanInputV1) {
				input.ClipSnapshots[0].PrivacyClass = PrivacySecretV1
			},
			want: "privacy",
		},
		{
			name: "unchecked row envelope",
			mutate: func(input *RasterPlanInputV1) {
				input.Spans[1].Bytes--
			},
			want: "row envelope",
		},
		{
			name: "resource range",
			mutate: func(input *RasterPlanInputV1) {
				binary.LittleEndian.PutUint32(input.SourceBundle[44:48], 1)
				rewriteSourceContentDigestV1(input.SourceBundle)
				input.ResourceRefs = []ResourceRefInputV1{{
					SourceResourceID: 0, Kind: ResourceImageBGRA8V1,
					PrivacyClass: PrivacyPublicV1, BlobOffset: uint64(len(input.ImmutablePayload)),
					BlobBytes: 2, ContentDigest: digestForTestV1("resource"),
					SourceRecordOffset: 0, SourceRecordBytes: 16,
				}}
				input.Nodes[0].FirstResourceRef = 0
				input.Nodes[0].ResourceRefCount = 1
				input.Immutable.ResourceRefCount = 1
			},
			want: "resource payload",
		},
		{
			name: "resource privacy mismatch",
			mutate: func(input *RasterPlanInputV1) {
				input.ImmutablePayload = []byte{1, 2, 3, 4}
				binary.LittleEndian.PutUint32(input.SourceBundle[44:48], 1)
				binary.LittleEndian.PutUint32(input.SourceBundle[60:64], uint32(PrivacySecretV1))
				rewriteSourceContentDigestV1(input.SourceBundle)
				input.ResourceRefs = []ResourceRefInputV1{{
					SourceResourceID: 0, Kind: ResourceImageBGRA8V1,
					PrivacyClass: PrivacySecretV1, BlobBytes: 4,
					ContentDigest:     sha256.Sum256(input.ImmutablePayload),
					SourceRecordBytes: 16,
				}}
				input.Nodes[0].ResourceRefCount = 1
				input.Immutable.ResourceRefCount = 1
				input.Immutable.AggregatePrivacyClass = PrivacySecretV1
			},
			want: "node privacy",
		},
		{
			name: "frame destination used as node input",
			mutate: func(input *RasterPlanInputV1) {
				input.Nodes[0].InputSpan = 3
			},
			want: "node input span",
		},
		{
			name: "clip outside device",
			mutate: func(input *RasterPlanInputV1) {
				input.ClipSnapshots[0].BoundsDeviceI32[0] = -1
			},
			want: "clip bounds",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validPreparedInputV1(t)
			test.mutate(&input)
			if _, err := PrepareRasterPlanV1(input); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestPreparedRasterPlanV1RejectsSourceDeviceAndZeroContracts(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*RasterPlanInputV1)
		want   string
	}{
		{
			name: "device dimension above cap",
			mutate: func(input *RasterPlanInputV1) {
				input.LogicalWidth = 2049
				input.LogicalHeight = 32
				input.DPR = 2
				input.DeviceWidth = 4098
				input.DeviceHeight = 64
			},
			want: "device dimensions",
		},
		{
			name: "privacy descriptor substitution",
			mutate: func(input *RasterPlanInputV1) {
				input.PrivacyDescriptorDigest = digestForTestV1("substitute")
			},
			want: "source privacy descriptor digest",
		},
		{
			name: "source content mutation",
			mutate: func(input *RasterPlanInputV1) {
				input.SourceBundle[24] ^= 1
			},
			want: "source content digest",
		},
		{
			name: "source section table mutation",
			mutate: func(input *RasterPlanInputV1) {
				input.SourceBundle[256] ^= 1
			},
			want: "source section table digest",
		},
		{
			name: "source count above cap",
			mutate: func(input *RasterPlanInputV1) {
				binary.LittleEndian.PutUint32(input.SourceBundle[32:36], MaxSourceCommandsV1+1)
				rewriteSourceContentDigestV1(input.SourceBundle)
			},
			want: "source bundle limits",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := validPreparedInputV1(t)
			test.mutate(&input)
			if _, err := PrepareRasterPlanV1(input); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}

	zeroTests := []struct {
		name   string
		mutate func(*RasterPlanInputV1)
	}{
		{name: "passes", mutate: func(input *RasterPlanInputV1) { input.Passes = nil }},
		{name: "batches", mutate: func(input *RasterPlanInputV1) { input.Batches = nil }},
		{name: "nodes", mutate: func(input *RasterPlanInputV1) { input.Nodes = nil }},
		{name: "clip snapshots", mutate: func(input *RasterPlanInputV1) {
			input.ClipSnapshots = nil
			input.Immutable.ClipSnapshotCount = 0
		}},
	}
	for _, test := range zeroTests {
		t.Run("zero "+test.name, func(t *testing.T) {
			input := validPreparedInputV1(t)
			test.mutate(&input)
			if plan, err := PrepareRasterPlanV1(input); err == nil || plan != nil {
				t.Fatalf("accepted zero %s: plan=%v error=%v", test.name, plan, err)
			}
		})
	}
}

func TestPreparedCacheSnapshotV1PrivacyABAAndAccounting(t *testing.T) {
	privacy := digestForTestV1("privacy")
	payload := []byte{1, 2, 3, 4}
	source := sha256.Sum256(payload)
	input := CacheSnapshotInputV1{
		Generation:              41,
		DescriptorDigest:        DescriptorContractDigestV1,
		PrivacyDescriptorDigest: privacy,
		Entries: []CacheSnapshotEntryInputV1{
			{
				SlotPlusOne: 2, Class: CacheGeometryV1, SlotGeneration: 7,
				LastUsedGeneration: 40, AccountedBytes: 4096,
				SourceIdentityDigest: source, PrivacyDescriptorDigest: privacy,
				Payload: payload,
			},
		},
	}
	snapshot, err := PrepareCacheSnapshotV1(input)
	if err != nil {
		t.Fatalf("prepare snapshot: %v", err)
	}
	if _, err := ValidateCacheSnapshotV1(snapshot.Bytes()); err != nil {
		t.Fatalf("validate snapshot: %v", err)
	}

	tests := []struct {
		name   string
		mutate func([]byte)
		want   string
	}{
		{
			name:   "ABA generation",
			mutate: func(raw []byte) { binary.LittleEndian.PutUint64(raw[128+16:128+24], 0) },
			want:   "slot generation",
		},
		{
			name:   "privacy substitution",
			mutate: func(raw []byte) { raw[128+128] ^= 1 },
			want:   "privacy",
		},
		{
			name:   "offset accounting",
			mutate: func(raw []byte) { binary.LittleEndian.PutUint64(raw[128+48:128+56], 0) },
			want:   "payload offset",
		},
		{
			name:   "payload mutation",
			mutate: func(raw []byte) { raw[len(raw)-1] ^= 1 },
			want:   "content digest",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw := snapshot.Bytes()
			test.mutate(raw)
			writeCacheSnapshotDigestV1(raw)
			if _, err := ValidateCacheSnapshotV1(raw); err == nil ||
				!strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}

	bad := input
	bad.Entries = append([]CacheSnapshotEntryInputV1(nil), input.Entries...)
	bad.Entries[0].PrivacyDescriptorDigest = digestForTestV1("other privacy")
	if _, err := PrepareCacheSnapshotV1(bad); err == nil ||
		!strings.Contains(err.Error(), "privacy") {
		t.Fatalf("class-only cache reuse error = %v", err)
	}
	bad = input
	bad.Entries = append([]CacheSnapshotEntryInputV1(nil), input.Entries...)
	bad.Entries[0].AccountedBytes = 2
	if _, err := PrepareCacheSnapshotV1(bad); err == nil ||
		!strings.Contains(err.Error(), "accounted") {
		t.Fatalf("accounting error = %v", err)
	}

	stale := input
	stale.DescriptorDigest = mustDigestV1(
		t,
		"58ec85cdab3a7c347fc25de04c6ccfbaf12eed085e6a15bf0e74e2f2bccab3a2",
	)
	if _, err := PrepareCacheSnapshotV1(stale); err == nil ||
		!strings.Contains(err.Error(), "descriptor digest") {
		t.Fatalf("stale descriptor error = %v", err)
	}
}

func TestPreparedRasterPlanV1DoesNotPublishInvalidInput(t *testing.T) {
	raw := mustPreparedPlanV1(t).Bytes()
	raw[0] ^= 1
	called := false
	err := PublishPreparedRasterPlanV1(raw, func(*PreparedRasterPlanV1) error {
		called = true
		return nil
	})
	if err == nil {
		t.Fatal("published an invalid plan")
	}
	if called {
		t.Fatal("publisher called before complete validation")
	}
}

func validPreparedInputV1(t *testing.T) RasterPlanInputV1 {
	t.Helper()
	privacy := digestForTestV1("privacy")
	source := sourceBundleForTestV1(t, privacy)
	return RasterPlanInputV1{
		Generation: 11, TopologyGeneration: 3, PLive: 4, LaneCount: 1,
		LogicalWidth: 64, LogicalHeight: 64, DeviceWidth: 64, DeviceHeight: 64,
		DPR: 1, PixelFormat: PixelFormatBGRA8PremultipliedV1,
		ColorSpace: ColorSpaceSRGBV1, AlphaMode: AlphaModePremultipliedV1,
		SourceBundle: source, PrivacyDescriptorDigest: privacy,
		Passes: []PassInputV1{{
			Kind: PassRasterV1, Flags: PassFlagFinalOutputV1,
			FirstNode: 0, NodeCount: 1, FirstDependencyEdge: 0, DependencyEdgeCount: 0,
		}},
		Batches: []BatchInputV1{{
			TerminalPassID: 0, LaneCount: 1, Flags: BatchFlagLastInPlanV1,
			FirstNode: 0, NodeCount: 1, FirstCommit: 0, CommitCount: 1,
			OutputBytes: 64 * 64 * 4, ScratchBytes: 2 * 64 * 64 * 4,
		}},
		Nodes: []NodeInputV1{{
			PassID: 0, BatchID: 0, LaneID: 0, Kind: NodeRasterTileV1,
			Flags: NodeFlagZeroPadOutputV1, TileWidth: 64, TileHeight: 64,
			InputSpan: 0, OutputSpan: 1, ScratchSpan: 2, FirstEdge: NoneIDV1,
			ClipSnapshotID: 0, FirstResourceRef: 0, ResourceRefCount: 0,
			PrivacyClass: PrivacyPublicV1, SourceRecordOffset: 0,
			SourceRecordBytes: 16, DiagnosticID: 0x53560002, SourceOpcode: 7,
		}},
		Spans: []SpanInputV1{
			{
				Space:       SpanImmutableInputV1,
				AccessFlags: SpanAccessReadV1,
				OwnerLane:   NoneIDV1,
				Bytes:       256,
				Alignment:   16,
				RowBytes:    16,
				RowStride:   16,
				RowCount:    1,
				Generation:  11,
			},
			{
				Space:       SpanLaneOutputV1,
				AccessFlags: SpanAccessWriteV1,
				OwnerLane:   0,
				Bytes:       64 * 64 * 4,
				Alignment:   64,
				RowBytes:    64 * 4,
				RowStride:   64 * 4,
				RowCount:    64,
				Generation:  11,
				Flags:       SpanFlagExactOutputV1,
			},
			{
				Space:       SpanLaneScratchV1,
				AccessFlags: SpanAccessReadV1 | SpanAccessWriteV1,
				OwnerLane:   0,
				Bytes:       64 * 64 * 4,
				Alignment:   64,
				RowBytes:    64 * 4,
				RowStride:   64 * 4,
				RowCount:    64,
				Generation:  11,
			},
			{
				Space:       SpanFrameDestinationV1,
				AccessFlags: SpanAccessWriteV1,
				OwnerLane:   NoneIDV1,
				Bytes:       64 * 64 * 4,
				Alignment:   64,
				RowBytes:    64 * 4,
				RowStride:   64 * 4,
				RowCount:    64,
				Generation:  11,
				Flags:       SpanFlagExactOutputV1,
			},
		},
		Commits: []CommitInputV1{{
			Kind: CommitCopyRowsV1, Flags: CommitFlagAfterBatchV1, LaneID: 0,
			SourceSpan: 1, DestinationSpan: 3, CacheRef: NoneIDV1,
			CounterID: NoneIDV1, ByteCount: 64 * 64 * 4,
		}},
		ClipSnapshots: []ClipSnapshotInputV1{{
			ParentClipSnapshotID: NoneIDV1, Kind: ClipRootV1,
			PrivacyClass:       PrivacyPublicV1,
			TransformQ16_16:    [6]int32{65536, 0, 0, 65536, 0, 0},
			BoundsDeviceI32:    [4]int32{0, 0, 64, 64},
			SourceRecordOffset: 0, SourceRecordBytes: 16,
		}},
		Immutable: RasterImmutableInputV1{
			AggregatePrivacyClass: PrivacyPublicV1, SourceCommandCount: 1,
			SourceSpanCount: 1, ClipSnapshotCount: 1, ResourceRefCount: 0,
			PrivacyDescriptorDigest: privacy,
		},
		ImmutablePayload: []byte{0, 0, 0, 0},
	}
}

func validFusedInputV1(t *testing.T) RasterPlanInputV1 {
	t.Helper()
	input := validPreparedInputV1(t)
	input.Passes = []PassInputV1{
		{Kind: PassRasterV1, FirstNode: 0, NodeCount: 1, FirstDependencyEdge: 0},
		{
			Kind:                PassCompositeV1,
			Flags:               PassFlagFinalOutputV1,
			FirstNode:           1,
			NodeCount:           1,
			FirstDependencyEdge: 0,
			DependencyEdgeCount: 1,
		},
	}
	predecessor := input.Nodes[0]
	predecessor.PassID = 0
	predecessor.Kind = NodeRasterTileV1
	predecessor.FirstEdge = NoneIDV1
	terminal := predecessor
	terminal.PassID = 1
	terminal.Kind = NodeCompositeTileV1
	terminal.FirstEdge = 0
	terminal.SourceOpcode = 20
	input.Nodes = []NodeInputV1{predecessor, terminal}
	input.Edges = []EdgeInputV1{
		{FromPass: 0, ToPass: 1, Kind: EdgeOrderV1, ProducerSpan: NoneIDV1, ConsumerSpan: NoneIDV1},
	}
	input.Batches[0].TerminalPassID = 1
	input.Batches[0].NodeCount = 2
	return input
}

func sourceBundleForTestV1(t *testing.T, privacy [32]byte) []byte {
	t.Helper()
	raw := make([]byte, 832)
	binary.LittleEndian.PutUint32(raw[0:4], 0x314c4454)
	binary.LittleEndian.PutUint32(raw[4:8], 1)
	binary.LittleEndian.PutUint32(raw[8:12], 256)
	binary.LittleEndian.PutUint64(raw[16:24], uint64(len(raw)))
	binary.LittleEndian.PutUint64(raw[24:32], 5)
	binary.LittleEndian.PutUint32(raw[32:36], 1)
	binary.LittleEndian.PutUint32(raw[36:40], 1)
	binary.LittleEndian.PutUint32(raw[40:44], 1)
	binary.LittleEndian.PutUint32(raw[60:64], uint32(PrivacyPublicV1))
	binary.LittleEndian.PutUint32(raw[64:68], 6)
	binary.LittleEndian.PutUint32(raw[68:72], 64)
	binary.LittleEndian.PutUint32(raw[72:76], 64)
	binary.LittleEndian.PutUint32(raw[76:80], 1)
	binary.LittleEndian.PutUint32(raw[80:84], 1)
	binary.LittleEndian.PutUint32(raw[84:88], 1)
	binary.LittleEndian.PutUint64(raw[88:96], 256)
	binary.LittleEndian.PutUint64(raw[96:104], 576)
	copy(raw[104:136], privacy[:])
	copy(raw[136:168], DisplayListContractDigestV1[:])
	tableDigest := sha256.Sum256(raw[256:832])
	copy(raw[200:232], tableDigest[:])
	digest := digestWithZeroRangeV1(raw, 168, 32)
	copy(raw[168:200], digest[:])
	return raw
}

func rewriteSourceContentDigestV1(raw []byte) {
	for index := 168; index < 200; index++ {
		raw[index] = 0
	}
	digest := sha256.Sum256(raw)
	copy(raw[168:200], digest[:])
}

func mustPreparedPlanV1(t *testing.T) *PreparedRasterPlanV1 {
	t.Helper()
	plan, err := PrepareRasterPlanV1(validPreparedInputV1(t))
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func sectionOffsetForTestV1(t *testing.T, raw []byte, kind SectionKindV1) int {
	t.Helper()
	index := int(kind - 1)
	at := RasterSectionTableOffsetV1 + index*SurfacePlanSectionBytesV1
	return int(binary.LittleEndian.Uint64(raw[at+16 : at+24]))
}

func digestForTestV1(value string) [32]byte {
	return sha256.Sum256([]byte(value))
}

func mustDigestV1(t *testing.T, value string) [32]byte {
	t.Helper()
	digest, err := ParseDigestV1(value)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}
