// Package surfaceplan builds and validates the target-neutral Surface raster
// plan frozen by TD-007. The package deliberately owns no Host allocation or
// worker state: a plan becomes publishable only after every byte and semantic
// relation has been validated.
package surfaceplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"sort"
)

const (
	FrozenDescriptorContractSHA256V1 = "5fc432fe6125a0068cf51f89c11c95f18f6c4dbf462e963bc37eb6b0db6ad1ad"
	DisplayListContractSHA256V1      = "5a8e87a89361fb5f80901c7608c90eeb29a6a63fb651b962ed37ff2d5fc1066c"
	CanonicalMicroOpSHA256V1         = "4ed2851db2f909e42c93faab01def977130fb7b248c8110d54dd8378fcee2d9d"

	RasterPlanHeaderBytesV1       = 256
	RasterSectionTableOffsetV1    = RasterPlanHeaderBytesV1
	RasterSectionCountV1          = 10
	SurfacePlanSectionBytesV1     = 64
	SurfacePassBytesV1            = 64
	SurfaceBatchBytesV1           = 128
	SurfaceNodeBytesV1            = 96
	SurfaceEdgeBytesV1            = 32
	SurfaceSpanBytesV1            = 64
	SurfaceCommitBytesV1          = 64
	SurfaceCacheRefBytesV1        = 128
	SurfaceClipSnapshotBytesV1    = 128
	SurfaceResourceRefBytesV1     = 128
	SurfaceRasterImmutableBytesV1 = 128

	CacheSnapshotHeaderBytesV1  = 128
	CacheSnapshotEntryBytesV1   = 160
	CacheSnapshotMaximumBytesV1 = 22_020_224
	CachePayloadMaximumBytesV1  = 16_777_216

	RasterPlanMaximumBytesV1      uint64 = 67_108_864
	RasterFixedMaximumBytesV1     uint64 = 43_008_896
	RasterImmutableMaximumBytesV1 uint64 = 24_099_968

	MaxRasterPassesV1        uint64 = 256
	MaxRasterBatchesV1       uint64 = 8_192
	MaxRasterNodesV1         uint64 = 65_536
	MaxRasterEdgesV1         uint64 = 131_072
	MaxRasterSpansV1         uint64 = 131_072
	MaxRasterCommitsV1       uint64 = 131_072
	MaxRasterCacheRefsV1     uint64 = 32_768
	MaxRasterClipSnapshotsV1 uint64 = 65_536
	MaxRasterResourceRefsV1  uint64 = 16_384
	MaxSourceCommandsV1      uint32 = 65_536
	MaxSourceSpansV1         uint32 = 16_384
	MaxSourceClipsV1         uint32 = 65_536
	MaxSourceResourcesV1     uint32 = 16_384
	MaxSourcePathWordsV1     uint32 = 1_048_576
	MaxSourceGlyphsV1        uint32 = 262_144
	MaxSourceImagesV1        uint32 = 4_096

	MaxLogicalDimensionV1 uint32 = 4_096
	MaxDeviceDimensionV1  uint32 = 4_096
	MaxDevicePixelsV1     uint64 = 16_777_216
	LogicalTileSizeV1     uint32 = 64
	MaxPlanLanesV1        uint32 = 4
	MaxPLiveV1            uint32 = 64
	MaxScratchBytesV1     uint64 = 8_388_608

	MaxCacheEntriesV1      uint64 = 32_768
	MaxCacheEntryBytesV1   uint64 = 1_048_576
	MaxGlyphCacheEntriesV1 uint64 = 15_360
	MaxGeometryEntriesV1   uint64 = 15_360
	MaxImageCacheEntriesV1 uint64 = 1_024
	MaxGlyphCacheBytesV1   uint64 = 4_194_304
	MaxGeometryBytesV1     uint64 = 4_194_304
	MaxImageCacheBytesV1   uint64 = 8_388_608

	NoneIDV1 uint32 = 0xffffffff
)

var (
	descriptorContractDigestV1  = mustParseDigestConstantV1(FrozenDescriptorContractSHA256V1)
	displayListContractDigestV1 = mustParseDigestConstantV1(DisplayListContractSHA256V1)
	canonicalMicroOpDigestV1    = mustParseDigestConstantV1(CanonicalMicroOpSHA256V1)

	// Exported copies are convenient for producers. Validation compares against
	// the private constants so a caller cannot mutate authority through a Go var.
	DescriptorContractDigestV1  = descriptorContractDigestV1
	DisplayListContractDigestV1 = displayListContractDigestV1
	CanonicalMicroOpDigestV1    = canonicalMicroOpDigestV1
)

type SectionKindV1 uint32

const (
	SectionPassV1            SectionKindV1 = 1
	SectionBatchV1           SectionKindV1 = 2
	SectionNodeV1            SectionKindV1 = 3
	SectionEdgeV1            SectionKindV1 = 4
	SectionSpanV1            SectionKindV1 = 5
	SectionCommitV1          SectionKindV1 = 6
	SectionCacheRefV1        SectionKindV1 = 7
	SectionClipSnapshotV1    SectionKindV1 = 8
	SectionResourceRefV1     SectionKindV1 = 9
	SectionRasterImmutableV1 SectionKindV1 = 10
)

type PassKindV1 uint32

const (
	PassRasterV1    PassKindV1 = 1
	PassEffectV1    PassKindV1 = 2
	PassCompositeV1 PassKindV1 = 3
)

const PassFlagFinalOutputV1 uint32 = 1

type BatchFlagV1 uint32

const BatchFlagLastInPlanV1 BatchFlagV1 = 1

type NodeKindV1 uint32

const (
	NodeRasterTileV1    NodeKindV1 = 1
	NodeEffectTileV1    NodeKindV1 = 2
	NodeCompositeTileV1 NodeKindV1 = 3
)

const (
	NodeFlagHasHaloV1       uint32 = 1
	NodeFlagCacheReadV1     uint32 = 2
	NodeFlagZeroPadOutputV1 uint32 = 4
)

type EdgeKindV1 uint32

const (
	EdgeOrderV1           EdgeKindV1 = 1
	EdgeReadAfterWriteV1  EdgeKindV1 = 2
	EdgeCacheDependencyV1 EdgeKindV1 = 3
)

type SpanSpaceV1 uint32

const (
	SpanImmutableInputV1   SpanSpaceV1 = 1
	SpanCacheSnapshotV1    SpanSpaceV1 = 2
	SpanLaneScratchV1      SpanSpaceV1 = 3
	SpanLaneOutputV1       SpanSpaceV1 = 4
	SpanFrameDestinationV1 SpanSpaceV1 = 5
)

const (
	SpanAccessReadV1      uint32 = 1
	SpanAccessWriteV1     uint32 = 2
	SpanFlagHaloV1        uint32 = 1
	SpanFlagExactOutputV1 uint32 = 2
	SpanFlagPinnedV1      uint32 = 4
)

type CommitKindV1 uint32

const (
	CommitCopyRowsV1    CommitKindV1 = 1
	CommitCacheInsertV1 CommitKindV1 = 2
	CommitCacheTouchV1  CommitKindV1 = 3
	CommitCounterAddV1  CommitKindV1 = 4
)

const (
	CommitFlagAfterBatchV1 uint32 = 1
	CommitFlagAfterPlanV1  uint32 = 2
)

type CacheClassV1 uint32

const (
	CacheGlyphV1        CacheClassV1 = 1
	CacheGeometryV1     CacheClassV1 = 2
	CacheDecodedImageV1 CacheClassV1 = 3
)

const (
	CacheActionReadV1   uint32 = 1
	CacheActionInsertV1 uint32 = 2
	CacheActionTouchV1  uint32 = 4
)

type PrivacyClassV1 uint32

const (
	PrivacyPublicV1     PrivacyClassV1 = 0
	PrivacyInternalV1   PrivacyClassV1 = 1
	PrivacySensitiveV1  PrivacyClassV1 = 2
	PrivacySecretV1     PrivacyClassV1 = 3
	PrivacyCredentialV1 PrivacyClassV1 = 4
)

type ClipKindV1 uint32

const (
	ClipRootV1  ClipKindV1 = 0
	ClipRectV1  ClipKindV1 = 1
	ClipRRectV1 ClipKindV1 = 2
	ClipPathV1  ClipKindV1 = 3
)

type ResourceKindV1 uint32

const (
	ResourceGlyphA8V1    ResourceKindV1 = 1
	ResourceImageBGRA8V1 ResourceKindV1 = 2
	ResourcePathTPB1V1   ResourceKindV1 = 3
)

const (
	PixelFormatBGRA8PremultipliedV1 uint32 = 1
	ColorSpaceSRGBV1                uint32 = 1
	AlphaModePremultipliedV1        uint32 = 1
)

type RasterCountsV1 struct {
	Passes, Batches, Nodes, Edges, Spans uint64
	Commits, CacheRefs, ClipSnapshots    uint64
	ResourceRefs                         uint64
}

type PassInputV1 struct {
	Kind                 PassKindV1
	Flags                uint32
	FirstNode, NodeCount uint32
	FirstDependencyEdge  uint32
	DependencyEdgeCount  uint32
}

type BatchInputV1 struct {
	TerminalPassID uint32
	LaneCount      uint32
	Flags          BatchFlagV1
	FirstNode      uint32
	NodeCount      uint32
	FirstCommit    uint32
	CommitCount    uint32
	OutputBytes    uint64
	ScratchBytes   uint64
}

type NodeInputV1 struct {
	PassID, BatchID, LaneID uint32
	Kind                    NodeKindV1
	Flags                   uint32
	TileX, TileY            uint32
	TileWidth, TileHeight   uint32
	InputSpan, OutputSpan   uint32
	ScratchSpan, FirstEdge  uint32
	ClipSnapshotID          uint32
	FirstResourceRef        uint32
	ResourceRefCount        uint32
	PrivacyClass            PrivacyClassV1
	SourceRecordOffset      uint64 // relative to SourceBundle
	SourceRecordBytes       uint64
	DiagnosticID            uint32
	SourceOpcode            uint32
}

type EdgeInputV1 struct {
	FromPass, ToPass           uint32
	Kind                       EdgeKindV1
	ProducerSpan, ConsumerSpan uint32
}

type SpanInputV1 struct {
	Space       SpanSpaceV1
	AccessFlags uint32
	OwnerLane   uint32
	Offset      uint64
	Bytes       uint64
	Alignment   uint32
	RowBytes    uint32
	RowStride   uint32
	RowCount    uint32
	Generation  uint64
	Flags       uint32
}

type CommitInputV1 struct {
	Kind                      CommitKindV1
	Flags                     uint32
	LaneID                    uint32
	SourceSpan                uint32
	DestinationSpan           uint32
	CacheRef                  uint32
	CounterID                 uint32
	SourceRelativeOffset      uint64
	DestinationRelativeOffset uint64
	ByteCount                 uint64
	Value                     int64
}

type CacheRefInputV1 struct {
	Class                   CacheClassV1
	ActionFlags             uint32
	SlotPlusOne             uint32
	SnapshotGeneration      uint64
	EntryBytes              uint64
	SourceIdentityDigest    [32]byte
	ContentDigest           [32]byte
	PrivacyDescriptorDigest [32]byte
}

type ClipSnapshotInputV1 struct {
	ParentClipSnapshotID uint32
	Kind                 ClipKindV1
	PrivacyClass         PrivacyClassV1
	TransformQ16_16      [6]int32
	BoundsDeviceI32      [4]int32
	PayloadOffset        uint64 // relative to ImmutablePayload
	PayloadBytes         uint64
	SourceRecordOffset   uint64 // relative to SourceBundle
	SourceRecordBytes    uint64
}

type ResourceRefInputV1 struct {
	SourceResourceID   uint32
	Kind               ResourceKindV1
	PrivacyClass       PrivacyClassV1
	Flags              uint32
	BlobOffset         uint64 // relative to ImmutablePayload
	BlobBytes          uint64
	ContentDigest      [32]byte
	SourceRecordOffset uint64 // relative to SourceBundle
	SourceRecordBytes  uint64
}

type RasterImmutableInputV1 struct {
	AggregatePrivacyClass   PrivacyClassV1
	SourceCommandCount      uint32
	SourceSpanCount         uint32
	ClipSnapshotCount       uint32
	ResourceRefCount        uint32
	PrivacyDescriptorDigest [32]byte
}

type RasterPlanInputV1 struct {
	Generation, TopologyGeneration uint64
	PLive, LaneCount               uint32
	LogicalWidth, LogicalHeight    uint32
	DeviceWidth, DeviceHeight      uint32
	DPR                            uint32
	PixelFormat, ColorSpace        uint32
	AlphaMode                      uint32
	SourceBundle                   []byte
	PrivacyDescriptorDigest        [32]byte
	Passes                         []PassInputV1
	Batches                        []BatchInputV1
	Nodes                          []NodeInputV1
	Edges                          []EdgeInputV1
	Spans                          []SpanInputV1
	Commits                        []CommitInputV1
	CacheRefs                      []CacheRefInputV1
	ClipSnapshots                  []ClipSnapshotInputV1
	ResourceRefs                   []ResourceRefInputV1
	Immutable                      RasterImmutableInputV1
	ImmutablePayload               []byte
}

type CacheSnapshotEntryInputV1 struct {
	SlotPlusOne             uint32
	Class                   CacheClassV1
	SlotGeneration          uint64
	LastUsedGeneration      uint64
	AccountedBytes          uint64
	SourceIdentityDigest    [32]byte
	PrivacyDescriptorDigest [32]byte
	Payload                 []byte
}

type CacheSnapshotInputV1 struct {
	Generation              uint64
	DescriptorDigest        [32]byte
	PrivacyDescriptorDigest [32]byte
	Entries                 []CacheSnapshotEntryInputV1
}

type PreparedRasterPlanV1 struct {
	raw    []byte
	digest [32]byte
}

func (plan *PreparedRasterPlanV1) Bytes() []byte {
	if plan == nil {
		return nil
	}
	return append([]byte(nil), plan.raw...)
}

func (plan *PreparedRasterPlanV1) Digest() [32]byte {
	if plan == nil {
		return [32]byte{}
	}
	return plan.digest
}

type PreparedCacheSnapshotV1 struct {
	raw               []byte
	digest            [32]byte
	privacyDescriptor [32]byte
}

func (snapshot *PreparedCacheSnapshotV1) Bytes() []byte {
	if snapshot == nil {
		return nil
	}
	return append([]byte(nil), snapshot.raw...)
}

func (snapshot *PreparedCacheSnapshotV1) Digest() [32]byte {
	if snapshot == nil {
		return [32]byte{}
	}
	return snapshot.digest
}

func (snapshot *PreparedCacheSnapshotV1) PrivacyDescriptorDigest() [32]byte {
	if snapshot == nil {
		return [32]byte{}
	}
	return snapshot.privacyDescriptor
}

type ValidationErrorV1 struct {
	Field  string
	Detail string
}

func (err *ValidationErrorV1) Error() string {
	return fmt.Sprintf("prepared raster plan %s: %s", err.Field, err.Detail)
}

type sectionLayoutV1 struct {
	Kind        SectionKindV1
	RecordBytes uint32
	Count       uint64
	Offset      uint64
	Bytes       uint64
	Alignment   uint32
}

func ParseDigestV1(value string) ([32]byte, error) {
	var result [32]byte
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != len(result) {
		return result, fmt.Errorf("sha256 digest must be 64 lowercase hexadecimal characters")
	}
	if hex.EncodeToString(decoded) != value {
		return result, fmt.Errorf("sha256 digest is not canonical lowercase hexadecimal")
	}
	copy(result[:], decoded)
	return result, nil
}

func RasterFixedMaximumEquationV1() (uint64, error) {
	counts := RasterCountsV1{
		Passes: MaxRasterPassesV1, Batches: MaxRasterBatchesV1,
		Nodes: MaxRasterNodesV1, Edges: MaxRasterEdgesV1,
		Spans: MaxRasterSpansV1, Commits: MaxRasterCommitsV1,
		CacheRefs: MaxRasterCacheRefsV1, ClipSnapshots: MaxRasterClipSnapshotsV1,
		ResourceRefs: MaxRasterResourceRefsV1,
	}
	total, err := CheckRasterCapacityV1(counts, 0)
	if err != nil {
		return 0, err
	}
	return total, nil
}

func CheckRasterCapacityV1(counts RasterCountsV1, immutableBytes uint64) (uint64, error) {
	if err := checkCountLimitV1("pass count", counts.Passes, MaxRasterPassesV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("batch count", counts.Batches, MaxRasterBatchesV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("node count", counts.Nodes, MaxRasterNodesV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("edge count", counts.Edges, MaxRasterEdgesV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("span count", counts.Spans, MaxRasterSpansV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("commit count", counts.Commits, MaxRasterCommitsV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("cache reference count", counts.CacheRefs, MaxRasterCacheRefsV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("clip snapshot count", counts.ClipSnapshots, MaxRasterClipSnapshotsV1); err != nil {
		return 0, err
	}
	if err := checkCountLimitV1("resource reference count", counts.ResourceRefs, MaxRasterResourceRefsV1); err != nil {
		return 0, err
	}
	if immutableBytes > RasterImmutableMaximumBytesV1 {
		return 0, invalidV1(
			"immutable bytes",
			"%d exceeds %d",
			immutableBytes,
			RasterImmutableMaximumBytesV1,
		)
	}
	layout, total, err := canonicalRasterLayoutV1(counts, immutableBytes)
	_ = layout
	if err != nil {
		return 0, err
	}
	if total > RasterPlanMaximumBytesV1 {
		return 0, invalidV1("total_bytes", "%d exceeds %d", total, RasterPlanMaximumBytesV1)
	}
	return total, nil
}

func PrepareRasterPlanV1(input RasterPlanInputV1) (*PreparedRasterPlanV1, error) {
	layout, total, sourceDigest, err := validateRasterInputV1(&input)
	if err != nil {
		return nil, err
	}
	raw := make([]byte, total)
	encodeRasterPlanV1(raw, &input, layout, sourceDigest)
	writePlanDigestV1(raw)
	var digest [32]byte
	copy(digest[:], raw[176:208])
	return &PreparedRasterPlanV1{raw: raw, digest: digest}, nil
}

func ValidatePreparedRasterPlanV1(raw []byte) (*PreparedRasterPlanV1, error) {
	if err := validatePreparedRasterBytesV1(raw); err != nil {
		return nil, err
	}
	clone := append([]byte(nil), raw...)
	var digest [32]byte
	copy(digest[:], clone[176:208])
	return &PreparedRasterPlanV1{raw: clone, digest: digest}, nil
}

func PublishPreparedRasterPlanV1(raw []byte, publish func(*PreparedRasterPlanV1) error) error {
	if publish == nil {
		return invalidV1("publisher", "is nil")
	}
	plan, err := ValidatePreparedRasterPlanV1(raw)
	if err != nil {
		return err
	}
	return publish(plan)
}

func validateRasterInputV1(input *RasterPlanInputV1) ([]sectionLayoutV1, uint64, [32]byte, error) {
	counts := RasterCountsV1{
		Passes: uint64(len(input.Passes)), Batches: uint64(len(input.Batches)),
		Nodes: uint64(len(input.Nodes)), Edges: uint64(len(input.Edges)),
		Spans: uint64(len(input.Spans)), Commits: uint64(len(input.Commits)),
		CacheRefs: uint64(len(input.CacheRefs)), ClipSnapshots: uint64(len(input.ClipSnapshots)),
		ResourceRefs: uint64(len(input.ResourceRefs)),
	}
	immutableBytes, err := checkedAddV1(
		SurfaceRasterImmutableBytesV1,
		uint64(len(input.SourceBundle)),
	)
	if err != nil {
		return nil, 0, [32]byte{}, invalidV1("immutable bytes", "%v", err)
	}
	immutableBytes, err = checkedAddV1(immutableBytes, uint64(len(input.ImmutablePayload)))
	if err != nil {
		return nil, 0, [32]byte{}, invalidV1("immutable bytes", "%v", err)
	}
	if _, err := CheckRasterCapacityV1(counts, immutableBytes); err != nil {
		return nil, 0, [32]byte{}, err
	}
	layout, total, err := canonicalRasterLayoutV1(counts, immutableBytes)
	if err != nil {
		return nil, 0, [32]byte{}, err
	}
	if input.Generation == 0 || input.TopologyGeneration == 0 {
		return nil, 0, [32]byte{}, invalidV1(
			"generation",
			"plan and topology generations must be nonzero",
		)
	}
	if input.PLive == 0 || input.PLive > MaxPLiveV1 {
		return nil, 0, [32]byte{}, invalidV1(
			"p_live",
			"%d is outside 1..%d",
			input.PLive,
			MaxPLiveV1,
		)
	}
	maxLanes := input.PLive
	if maxLanes > MaxPlanLanesV1 {
		maxLanes = MaxPlanLanesV1
	}
	if input.LaneCount == 0 || input.LaneCount > maxLanes {
		return nil, 0, [32]byte{}, invalidV1(
			"lane_count",
			"%d is outside 1..%d",
			input.LaneCount,
			maxLanes,
		)
	}
	if input.LogicalWidth == 0 || input.LogicalHeight == 0 ||
		input.LogicalWidth > MaxLogicalDimensionV1 || input.LogicalHeight > MaxLogicalDimensionV1 {
		return nil, 0, [32]byte{}, invalidV1(
			"logical dimensions",
			"%dx%d are outside 1..%d",
			input.LogicalWidth,
			input.LogicalHeight,
			MaxLogicalDimensionV1,
		)
	}
	if input.DPR != 1 && input.DPR != 2 {
		return nil, 0, [32]byte{}, invalidV1("dpr", "%d is not one or two", input.DPR)
	}
	wantDeviceWidth, err := checkedMulV1(uint64(input.LogicalWidth), uint64(input.DPR))
	if err != nil || wantDeviceWidth != uint64(input.DeviceWidth) {
		return nil, 0, [32]byte{}, invalidV1(
			"device width",
			"%d does not equal logical width times DPR",
			input.DeviceWidth,
		)
	}
	wantDeviceHeight, err := checkedMulV1(uint64(input.LogicalHeight), uint64(input.DPR))
	if err != nil || wantDeviceHeight != uint64(input.DeviceHeight) {
		return nil, 0, [32]byte{}, invalidV1(
			"device height",
			"%d does not equal logical height times DPR",
			input.DeviceHeight,
		)
	}
	if input.DeviceWidth > MaxDeviceDimensionV1 || input.DeviceHeight > MaxDeviceDimensionV1 {
		return nil, 0, [32]byte{}, invalidV1(
			"device dimensions",
			"%dx%d exceeds %d",
			input.DeviceWidth,
			input.DeviceHeight,
			MaxDeviceDimensionV1,
		)
	}
	devicePixels, err := checkedMulV1(uint64(input.DeviceWidth), uint64(input.DeviceHeight))
	if err != nil || devicePixels == 0 || devicePixels > MaxDevicePixelsV1 {
		return nil, 0, [32]byte{}, invalidV1(
			"device pixels",
			"%d exceeds %d",
			devicePixels,
			MaxDevicePixelsV1,
		)
	}
	if input.PixelFormat != PixelFormatBGRA8PremultipliedV1 ||
		input.ColorSpace != ColorSpaceSRGBV1 ||
		input.AlphaMode != AlphaModePremultipliedV1 {
		return nil, 0, [32]byte{}, invalidV1("pixel contract", "format/color/alpha must be 1/1/1")
	}
	if isZeroDigestV1(input.PrivacyDescriptorDigest) {
		return nil, 0, [32]byte{}, invalidV1("privacy descriptor digest", "is zero")
	}
	sourceDigest, sourceMeta, err := validateSourceBundleBindingV1(
		input.SourceBundle,
		input.PrivacyDescriptorDigest,
	)
	if err != nil {
		return nil, 0, [32]byte{}, err
	}
	if sourceMeta.logicalWidth != input.LogicalWidth ||
		sourceMeta.logicalHeight != input.LogicalHeight ||
		sourceMeta.dpr != input.DPR {
		return nil, 0, [32]byte{}, invalidV1("source dimensions", "do not match the prepared plan")
	}
	if input.Immutable.PrivacyDescriptorDigest != input.PrivacyDescriptorDigest {
		return nil, 0, [32]byte{}, invalidV1(
			"immutable privacy descriptor digest",
			"does not match plan privacy",
		)
	}
	if !validPrivacyClassV1(input.Immutable.AggregatePrivacyClass) {
		return nil, 0, [32]byte{}, invalidV1(
			"aggregate privacy class",
			"%d is unknown",
			input.Immutable.AggregatePrivacyClass,
		)
	}
	if input.Immutable.AggregatePrivacyClass != sourceMeta.privacyClass {
		return nil, 0, [32]byte{}, invalidV1(
			"aggregate privacy class",
			"does not match the source bundle",
		)
	}
	if input.Immutable.SourceCommandCount != sourceMeta.commandCount ||
		input.Immutable.SourceSpanCount != sourceMeta.spanCount ||
		input.Immutable.ClipSnapshotCount != uint32(len(input.ClipSnapshots)) ||
		input.Immutable.ResourceRefCount != uint32(len(input.ResourceRefs)) {
		return nil, 0, [32]byte{}, invalidV1(
			"immutable counts",
			"do not match source or plan sections",
		)
	}
	if sourceMeta.clipCount > uint32(len(input.ClipSnapshots)) ||
		sourceMeta.resourceCount > uint32(len(input.ResourceRefs)) {
		return nil, 0, [32]byte{}, invalidV1(
			"source snapshot counts",
			"exceed prepared snapshot sections",
		)
	}
	if err := validatePassesAndEdgesV1(input); err != nil {
		return nil, 0, [32]byte{}, err
	}
	if err := validateSpansV1(input); err != nil {
		return nil, 0, [32]byte{}, err
	}
	if err := validateSnapshotsAndResourcesV1(input, sourceMeta.resourceCount); err != nil {
		return nil, 0, [32]byte{}, err
	}
	if err := validateBatchesNodesAndCommitsV1(input); err != nil {
		return nil, 0, [32]byte{}, err
	}
	if err := validateCacheRefsV1(input); err != nil {
		return nil, 0, [32]byte{}, err
	}
	return layout, total, sourceDigest, nil
}

type sourceBundleMetadataV1 struct {
	commandCount, spanCount, clipCount, resourceCount uint32
	logicalWidth, logicalHeight, dpr                  uint32
	privacyClass                                      PrivacyClassV1
}

func validateSourceBundleBindingV1(
	raw []byte,
	privacy [32]byte,
) ([32]byte, sourceBundleMetadataV1, error) {
	if len(raw) < 832 || len(raw) > 16_777_216 {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle",
			"bytes %d are outside 832..16777216",
			len(raw),
		)
	}
	if binary.LittleEndian.Uint32(raw[0:4]) != 0x314c4454 ||
		binary.LittleEndian.Uint32(raw[4:8]) != 1 || binary.LittleEndian.Uint32(raw[8:12]) != 256 ||
		binary.LittleEndian.Uint32(raw[12:16]) != 0 {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle header",
			"magic, version, header bytes or flags are invalid",
		)
	}
	if binary.LittleEndian.Uint64(raw[16:24]) != uint64(len(raw)) ||
		binary.LittleEndian.Uint64(raw[24:32]) == 0 {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle size",
			"total bytes or generation is invalid",
		)
	}
	if binary.LittleEndian.Uint32(raw[64:68]) != 6 || binary.LittleEndian.Uint32(raw[80:84]) != 1 ||
		binary.LittleEndian.Uint32(raw[84:88]) != 1 {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle enums",
			"section, pixel or color contract is invalid",
		)
	}
	commandCount := binary.LittleEndian.Uint32(raw[32:36])
	spanCount := binary.LittleEndian.Uint32(raw[36:40])
	clipCount := binary.LittleEndian.Uint32(raw[40:44])
	resourceCount := binary.LittleEndian.Uint32(raw[44:48])
	pathWords := binary.LittleEndian.Uint32(raw[48:52])
	glyphs := binary.LittleEndian.Uint32(raw[52:56])
	images := binary.LittleEndian.Uint32(raw[56:60])
	privacyClass := PrivacyClassV1(binary.LittleEndian.Uint32(raw[60:64]))
	if commandCount > MaxSourceCommandsV1 || spanCount > MaxSourceSpansV1 ||
		clipCount == 0 || clipCount > MaxSourceClipsV1 || resourceCount > MaxSourceResourcesV1 ||
		pathWords > MaxSourcePathWordsV1 || glyphs > MaxSourceGlyphsV1 || images > MaxSourceImagesV1 ||
		!validPrivacyClassV1(privacyClass) {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle limits",
			"a count or privacy class is outside TD-007-DL",
		)
	}
	if binary.LittleEndian.Uint64(raw[88:96]) != 256 ||
		binary.LittleEndian.Uint64(raw[96:104]) != 576 {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle section table",
			"offset or byte count is invalid",
		)
	}
	tableDigest := sha256.Sum256(raw[256:832])
	if !bytes.Equal(raw[200:232], tableDigest[:]) {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source section table digest",
			"does not match the exact 576 table bytes",
		)
	}
	if !bytes.Equal(raw[104:136], privacy[:]) {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source privacy descriptor digest",
			"does not match the plan",
		)
	}
	if !bytes.Equal(raw[136:168], displayListContractDigestV1[:]) {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source contract digest",
			"does not match TD-007-DL",
		)
	}
	digest := digestWithZeroRangeV1(raw, 168, 32)
	if !bytes.Equal(raw[168:200], digest[:]) {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source content digest",
			"self-zero digest mismatch",
		)
	}
	if !zeroBytesV1(raw[232:256]) {
		return [32]byte{}, sourceBundleMetadataV1{}, invalidV1(
			"source bundle reserved",
			"bytes are nonzero",
		)
	}
	meta := sourceBundleMetadataV1{
		commandCount:  commandCount,
		spanCount:     spanCount,
		clipCount:     clipCount,
		resourceCount: resourceCount,
		logicalWidth:  binary.LittleEndian.Uint32(raw[68:72]),
		logicalHeight: binary.LittleEndian.Uint32(raw[72:76]),
		dpr:           binary.LittleEndian.Uint32(raw[76:80]),
		privacyClass:  privacyClass,
	}
	return digest, meta, nil
}

func canonicalRasterLayoutV1(
	counts RasterCountsV1,
	immutableBytes uint64,
) ([]sectionLayoutV1, uint64, error) {
	specs := []sectionLayoutV1{
		{Kind: SectionPassV1, RecordBytes: SurfacePassBytesV1, Count: counts.Passes, Alignment: 16},
		{
			Kind:        SectionBatchV1,
			RecordBytes: SurfaceBatchBytesV1,
			Count:       counts.Batches,
			Alignment:   64,
		},
		{Kind: SectionNodeV1, RecordBytes: SurfaceNodeBytesV1, Count: counts.Nodes, Alignment: 16},
		{Kind: SectionEdgeV1, RecordBytes: SurfaceEdgeBytesV1, Count: counts.Edges, Alignment: 8},
		{Kind: SectionSpanV1, RecordBytes: SurfaceSpanBytesV1, Count: counts.Spans, Alignment: 16},
		{
			Kind:        SectionCommitV1,
			RecordBytes: SurfaceCommitBytesV1,
			Count:       counts.Commits,
			Alignment:   16,
		},
		{
			Kind:        SectionCacheRefV1,
			RecordBytes: SurfaceCacheRefBytesV1,
			Count:       counts.CacheRefs,
			Alignment:   16,
		},
		{
			Kind:        SectionClipSnapshotV1,
			RecordBytes: SurfaceClipSnapshotBytesV1,
			Count:       counts.ClipSnapshots,
			Alignment:   16,
		},
		{
			Kind:        SectionResourceRefV1,
			RecordBytes: SurfaceResourceRefBytesV1,
			Count:       counts.ResourceRefs,
			Alignment:   16,
		},
		{Kind: SectionRasterImmutableV1, RecordBytes: 1, Count: immutableBytes, Alignment: 16},
	}
	cursor := uint64(RasterPlanHeaderBytesV1 + RasterSectionCountV1*SurfacePlanSectionBytesV1)
	for index := range specs {
		if specs[index].Count == 0 {
			continue
		}
		aligned, err := checkedAlignV1(cursor, uint64(specs[index].Alignment))
		if err != nil {
			return nil, 0, invalidV1("section layout", "%v", err)
		}
		sectionBytes, err := checkedMulV1(specs[index].Count, uint64(specs[index].RecordBytes))
		if err != nil {
			return nil, 0, invalidV1("section bytes", "%v", err)
		}
		specs[index].Offset = aligned
		specs[index].Bytes = sectionBytes
		cursor, err = checkedAddV1(aligned, sectionBytes)
		if err != nil {
			return nil, 0, invalidV1("section end", "%v", err)
		}
	}
	total, err := checkedAlignV1(cursor, 64)
	if err != nil {
		return nil, 0, invalidV1("total_bytes", "%v", err)
	}
	return specs, total, nil
}

func encodeRasterPlanV1(
	raw []byte,
	input *RasterPlanInputV1,
	layout []sectionLayoutV1,
	sourceDigest [32]byte,
) {
	putU32V1(raw, 0, 1)
	putU32V1(raw, 4, RasterPlanHeaderBytesV1)
	putU64V1(raw, 8, uint64(len(raw)))
	putU64V1(raw, 16, input.Generation)
	putU64V1(raw, 24, input.TopologyGeneration)
	putU32V1(raw, 32, input.PLive)
	putU32V1(raw, 36, input.LaneCount)
	putU32V1(raw, 40, input.LogicalWidth)
	putU32V1(raw, 44, input.LogicalHeight)
	putU32V1(raw, 48, input.DeviceWidth)
	putU32V1(raw, 52, input.DeviceHeight)
	putU32V1(raw, 56, input.DPR)
	putU32V1(raw, 60, input.PixelFormat)
	putU32V1(raw, 64, input.ColorSpace)
	putU32V1(raw, 68, input.AlphaMode)
	putU32V1(raw, 72, RasterSectionCountV1)
	copy(raw[80:112], displayListContractDigestV1[:])
	copy(raw[112:144], sourceDigest[:])
	copy(raw[144:176], descriptorContractDigestV1[:])
	copy(raw[208:240], input.PrivacyDescriptorDigest[:])
	putU32V1(raw, 240, uint32(len(input.Passes)))
	putU32V1(raw, 244, uint32(len(input.Batches)))
	putU32V1(raw, 248, uint32(len(input.Nodes)))

	for index, section := range layout {
		at := RasterSectionTableOffsetV1 + index*SurfacePlanSectionBytesV1
		putU32V1(raw, at, uint32(section.Kind))
		putU32V1(raw, at+4, section.RecordBytes)
		putU64V1(raw, at+8, section.Count)
		putU64V1(raw, at+16, section.Offset)
		putU64V1(raw, at+24, section.Bytes)
		putU32V1(raw, at+32, section.Alignment)
	}
	encodePassesV1(raw, layout[0], input)
	encodeBatchesV1(raw, layout[1], input)
	encodeNodesV1(raw, layout[2], layout[9], input)
	encodeEdgesV1(raw, layout[3], input)
	encodeSpansV1(raw, layout[4], input)
	encodeCommitsV1(raw, layout[5], input)
	encodeCacheRefsV1(raw, layout[6], input)
	encodeClipSnapshotsV1(raw, layout[7], layout[9], input)
	encodeResourceRefsV1(raw, layout[8], layout[9], input)
	encodeRasterImmutableV1(raw, layout[9], input)
}

func validatePassesAndEdgesV1(input *RasterPlanInputV1) error {
	if len(input.Passes) == 0 {
		return invalidV1("pass count", "must be nonzero")
	}
	for index, pass := range input.Passes {
		if !validPassKindV1(pass.Kind) {
			return invalidV1("pass kind", "pass %d has unknown kind %d", index, pass.Kind)
		}
		if pass.Flags&^PassFlagFinalOutputV1 != 0 {
			return invalidV1(
				"pass flags",
				"pass %d contains a global barrier or unknown flag",
				index,
			)
		}
		wantFinal := index == len(input.Passes)-1
		if (pass.Flags&PassFlagFinalOutputV1 != 0) != wantFinal {
			return invalidV1("pass flags", "exactly the last pass must be FINAL_OUTPUT")
		}
		if !rangeInsideV1(pass.FirstNode, pass.NodeCount, uint32(len(input.Nodes))) {
			return invalidV1("pass node range", "pass %d is outside the node section", index)
		}
		if !rangeInsideV1(
			pass.FirstDependencyEdge,
			pass.DependencyEdgeCount,
			uint32(len(input.Edges)),
		) {
			return invalidV1("pass dependency range", "pass %d is outside the edge section", index)
		}
		for edgeIndex := pass.FirstDependencyEdge; edgeIndex < pass.FirstDependencyEdge+pass.DependencyEdgeCount; edgeIndex++ {
			if input.Edges[edgeIndex].ToPass != uint32(index) {
				return invalidV1(
					"pass dependency range",
					"pass %d contains an edge for pass %d",
					index,
					input.Edges[edgeIndex].ToPass,
				)
			}
		}
	}
	var previous EdgeInputV1
	for index, edge := range input.Edges {
		if edge.FromPass >= uint32(len(input.Passes)) || edge.ToPass >= uint32(len(input.Passes)) ||
			edge.FromPass >= edge.ToPass {
			return invalidV1("edge DAG", "edge %d does not point from an earlier pass", index)
		}
		if edge.Kind < EdgeOrderV1 || edge.Kind > EdgeCacheDependencyV1 {
			return invalidV1("edge kind", "edge %d has unknown kind %d", index, edge.Kind)
		}
		if index > 0 && !edgeLessV1(previous, edge) {
			return invalidV1("edge order", "edges are not strictly sorted by to/from/kind")
		}
		previous = edge
		if edge.ProducerSpan != NoneIDV1 && edge.ProducerSpan >= uint32(len(input.Spans)) {
			return invalidV1("edge producer span", "edge %d is outside the span section", index)
		}
		if edge.ConsumerSpan != NoneIDV1 && edge.ConsumerSpan >= uint32(len(input.Spans)) {
			return invalidV1("edge consumer span", "edge %d is outside the span section", index)
		}
	}
	for passIndex, pass := range input.Passes {
		first := uint32(len(input.Edges))
		count := uint32(0)
		for edgeIndex, edge := range input.Edges {
			if edge.ToPass == uint32(passIndex) {
				if count == 0 {
					first = uint32(edgeIndex)
				}
				count++
			}
		}
		if count == 0 {
			first = pass.FirstDependencyEdge
		}
		if pass.FirstDependencyEdge != first || pass.DependencyEdgeCount != count {
			return invalidV1(
				"pass dependency range",
				"pass %d does not name its exact edge partition",
				passIndex,
			)
		}
	}
	return nil
}

func validateSpansV1(input *RasterPlanInputV1) error {
	destinationIntervals := make([]spanIntervalV1, 0)
	laneOutputIntervals := make([][]spanIntervalV1, int(input.LaneCount))
	for index, span := range input.Spans {
		if span.Space < SpanImmutableInputV1 || span.Space > SpanFrameDestinationV1 {
			return invalidV1("span space", "span %d has unknown space %d", index, span.Space)
		}
		if span.AccessFlags == 0 || span.AccessFlags&^(SpanAccessReadV1|SpanAccessWriteV1) != 0 {
			return invalidV1("span access", "span %d has unknown access flags", index)
		}
		if span.Flags&^(SpanFlagHaloV1|SpanFlagExactOutputV1|SpanFlagPinnedV1) != 0 {
			return invalidV1("span flags", "span %d has unknown flags", index)
		}
		if span.Bytes == 0 || !isPowerOfTwoV1(span.Alignment) || span.Alignment > 4096 ||
			span.Offset%uint64(span.Alignment) != 0 {
			return invalidV1(
				"span alignment",
				"span %d has invalid bytes, alignment or offset",
				index,
			)
		}
		if span.RowBytes == 0 || span.RowCount == 0 || span.RowStride < span.RowBytes {
			return invalidV1("span row envelope", "span %d has invalid row dimensions", index)
		}
		rows, err := checkedMulV1(uint64(span.RowCount-1), uint64(span.RowStride))
		if err != nil {
			return invalidV1("span row envelope", "span %d overflows", index)
		}
		envelope, err := checkedAddV1(rows, uint64(span.RowBytes))
		if err != nil || envelope > span.Bytes {
			return invalidV1(
				"span row envelope",
				"span %d needs %d bytes but declares %d",
				index,
				envelope,
				span.Bytes,
			)
		}
		if span.Generation != input.Generation {
			return invalidV1("span generation", "span %d is stale", index)
		}
		switch span.Space {
		case SpanImmutableInputV1, SpanCacheSnapshotV1:
			if span.AccessFlags != SpanAccessReadV1 || span.OwnerLane != NoneIDV1 {
				return invalidV1(
					"span owner",
					"immutable/cache span %d is not coordinator-owned read-only",
					index,
				)
			}
		case SpanLaneScratchV1:
			if span.OwnerLane >= input.LaneCount || span.AccessFlags&SpanAccessWriteV1 == 0 {
				return invalidV1("span owner", "scratch span %d has invalid lane or access", index)
			}
		case SpanLaneOutputV1:
			if span.OwnerLane >= input.LaneCount || span.AccessFlags&SpanAccessWriteV1 == 0 {
				return invalidV1("span owner", "output span %d has invalid lane or access", index)
			}
		case SpanFrameDestinationV1:
			if span.OwnerLane != NoneIDV1 || span.AccessFlags != SpanAccessWriteV1 {
				return invalidV1(
					"span owner",
					"frame destination span %d is not coordinator-only",
					index,
				)
			}
		}
		end, err := checkedAddV1(span.Offset, span.Bytes)
		if err != nil {
			return invalidV1("span end", "span %d overflows", index)
		}
		interval := spanIntervalV1{offset: span.Offset, end: end, index: index}
		switch span.Space {
		case SpanFrameDestinationV1:
			destinationIntervals = append(destinationIntervals, interval)
		case SpanLaneOutputV1:
			laneOutputIntervals[span.OwnerLane] = append(
				laneOutputIntervals[span.OwnerLane],
				interval,
			)
		}
	}
	if err := validateDisjointSpanIntervalsV1(destinationIntervals, "destination span", "frame"); err != nil {
		return err
	}
	for lane, intervals := range laneOutputIntervals {
		if err := validateDisjointSpanIntervalsV1(intervals, "lane output span", fmt.Sprintf("lane %d", lane)); err != nil {
			return err
		}
	}
	for index, edge := range input.Edges {
		if edge.ProducerSpan == NoneIDV1 || edge.ConsumerSpan == NoneIDV1 {
			continue
		}
		producer, consumer := input.Spans[edge.ProducerSpan], input.Spans[edge.ConsumerSpan]
		if isLaneTransientV1(producer.Space) && isLaneTransientV1(consumer.Space) &&
			producer.OwnerLane != consumer.OwnerLane {
			return invalidV1("fused edge", "edge %d is a transient cross-lane dependency", index)
		}
	}
	return nil
}

type spanIntervalV1 struct {
	offset uint64
	end    uint64
	index  int
}

func validateDisjointSpanIntervalsV1(intervals []spanIntervalV1, field, owner string) error {
	sort.Slice(intervals, func(left, right int) bool {
		if intervals[left].offset != intervals[right].offset {
			return intervals[left].offset < intervals[right].offset
		}
		if intervals[left].end != intervals[right].end {
			return intervals[left].end < intervals[right].end
		}
		return intervals[left].index < intervals[right].index
	})
	for index := 1; index < len(intervals); index++ {
		previous, current := intervals[index-1], intervals[index]
		if current.offset < previous.end {
			return invalidV1(
				field,
				"%s spans %d and %d overlap",
				owner,
				previous.index,
				current.index,
			)
		}
	}
	return nil
}

func validateSnapshotsAndResourcesV1(input *RasterPlanInputV1, sourceResourceCount uint32) error {
	if len(input.ClipSnapshots) == 0 {
		return invalidV1("clip snapshots", "root snapshot is missing")
	}
	maxPrivacy := PrivacyPublicV1
	for index, clip := range input.ClipSnapshots {
		if !validPrivacyClassV1(clip.PrivacyClass) {
			return invalidV1("clip privacy", "snapshot %d has unknown class", index)
		}
		if clip.PrivacyClass > maxPrivacy {
			maxPrivacy = clip.PrivacyClass
		}
		if clip.Kind < ClipRootV1 || clip.Kind > ClipPathV1 {
			return invalidV1("clip kind", "snapshot %d has unknown kind %d", index, clip.Kind)
		}
		if index == 0 {
			if clip.Kind != ClipRootV1 || clip.ParentClipSnapshotID != NoneIDV1 {
				return invalidV1("clip root", "snapshot zero is not the unique root")
			}
		} else if clip.Kind == ClipRootV1 || clip.ParentClipSnapshotID >= uint32(index) {
			return invalidV1("clip parent", "snapshot %d does not name an earlier parent", index)
		}
		if !relativeRangeInsideV1(
			clip.PayloadOffset,
			clip.PayloadBytes,
			uint64(len(input.ImmutablePayload)),
		) {
			return invalidV1(
				"clip payload",
				"snapshot %d payload is outside immutable bytes",
				index,
			)
		}
		if !relativeRangeInsideV1(
			clip.SourceRecordOffset,
			clip.SourceRecordBytes,
			uint64(len(input.SourceBundle)),
		) ||
			clip.SourceRecordBytes == 0 {
			return invalidV1("clip source range", "snapshot %d source is outside the bundle", index)
		}
		x, y := int64(clip.BoundsDeviceI32[0]), int64(clip.BoundsDeviceI32[1])
		width, height := int64(clip.BoundsDeviceI32[2]), int64(clip.BoundsDeviceI32[3])
		if x < 0 || y < 0 || width < 0 || height < 0 ||
			x+width > int64(input.DeviceWidth) || y+height > int64(input.DeviceHeight) {
			return invalidV1("clip bounds", "snapshot %d is outside the device", index)
		}
	}
	for index, resource := range input.ResourceRefs {
		if resource.Kind < ResourceGlyphA8V1 || resource.Kind > ResourcePathTPB1V1 {
			return invalidV1(
				"resource kind",
				"resource %d has unknown kind %d",
				index,
				resource.Kind,
			)
		}
		if resource.Flags != 0 {
			return invalidV1("resource flags", "resource %d has unknown flags", index)
		}
		if resource.SourceResourceID >= sourceResourceCount {
			return invalidV1(
				"resource source id",
				"resource %d is outside the source resource table",
				index,
			)
		}
		if !validPrivacyClassV1(resource.PrivacyClass) {
			return invalidV1("resource privacy", "resource %d has unknown class", index)
		}
		if resource.PrivacyClass > maxPrivacy {
			maxPrivacy = resource.PrivacyClass
		}
		if resource.BlobBytes == 0 ||
			!relativeRangeInsideV1(
				resource.BlobOffset,
				resource.BlobBytes,
				uint64(len(input.ImmutablePayload)),
			) {
			return invalidV1(
				"resource payload",
				"resource %d blob is outside immutable bytes",
				index,
			)
		}
		blob := input.ImmutablePayload[resource.BlobOffset : resource.BlobOffset+resource.BlobBytes]
		if digest := sha256.Sum256(blob); digest != resource.ContentDigest {
			return invalidV1("resource content digest", "resource %d payload mismatch", index)
		}
		if !relativeRangeInsideV1(
			resource.SourceRecordOffset,
			resource.SourceRecordBytes,
			uint64(len(input.SourceBundle)),
		) ||
			resource.SourceRecordBytes == 0 {
			return invalidV1(
				"resource source range",
				"resource %d source is outside the bundle",
				index,
			)
		}
	}
	for _, node := range input.Nodes {
		if node.PrivacyClass > maxPrivacy {
			maxPrivacy = node.PrivacyClass
		}
	}
	if maxPrivacy != input.Immutable.AggregatePrivacyClass {
		return invalidV1(
			"privacy aggregate",
			"immutable class %d does not equal maximum %d",
			input.Immutable.AggregatePrivacyClass,
			maxPrivacy,
		)
	}
	return nil
}

func validateBatchesNodesAndCommitsV1(input *RasterPlanInputV1) error {
	if len(input.Batches) == 0 || len(input.Nodes) == 0 {
		return invalidV1("batch/node count", "both must be nonzero")
	}
	nextNode, nextCommit := uint32(0), uint32(0)
	for batchIndex, batch := range input.Batches {
		if batch.FirstNode != nextNode ||
			!rangeInsideV1(batch.FirstNode, batch.NodeCount, uint32(len(input.Nodes))) {
			return invalidV1(
				"node partition",
				"batch %d is gapped, overlapping or out of range",
				batchIndex,
			)
		}
		if batch.FirstCommit != nextCommit ||
			!rangeInsideV1(batch.FirstCommit, batch.CommitCount, uint32(len(input.Commits))) {
			return invalidV1(
				"commit partition",
				"batch %d is gapped, overlapping or out of range",
				batchIndex,
			)
		}
		nextNode += batch.NodeCount
		nextCommit += batch.CommitCount
		if batch.TerminalPassID >= uint32(len(input.Passes)) {
			return invalidV1("terminal pass", "batch %d is outside the pass section", batchIndex)
		}
		if batch.LaneCount == 0 || batch.LaneCount > input.LaneCount ||
			batch.LaneCount > MaxPlanLanesV1 {
			return invalidV1(
				"batch lane count",
				"batch %d is outside the plan lane count",
				batchIndex,
			)
		}
		wantLast := batchIndex == len(input.Batches)-1
		if (batch.Flags&BatchFlagLastInPlanV1 != 0) != wantLast ||
			batch.Flags&^BatchFlagLastInPlanV1 != 0 {
			return invalidV1("batch flags", "exactly the final batch must be LAST_IN_PLAN")
		}
		if batch.OutputBytes == 0 || batch.ScratchBytes == 0 ||
			batch.ScratchBytes > MaxScratchBytesV1 {
			return invalidV1(
				"batch scratch capacity",
				"batch %d has zero output/scratch or exceeds %d",
				batchIndex,
				MaxScratchBytesV1,
			)
		}
		lastLane := uint32(0)
		for nodeIndex := batch.FirstNode; nodeIndex < batch.FirstNode+batch.NodeCount; nodeIndex++ {
			node := input.Nodes[nodeIndex]
			if node.BatchID != uint32(batchIndex) || node.LaneID >= batch.LaneCount {
				return invalidV1(
					"batch node crosscheck",
					"node %d has the wrong batch or lane",
					nodeIndex,
				)
			}
			if nodeIndex > batch.FirstNode && node.LaneID < lastLane {
				return invalidV1(
					"batch lane grouping",
					"batch %d nodes are not grouped by lane",
					batchIndex,
				)
			}
			lastLane = node.LaneID
		}
	}
	if nextNode != uint32(len(input.Nodes)) {
		return invalidV1("node partition", "batches do not cover every node")
	}
	if nextCommit != uint32(len(input.Commits)) {
		return invalidV1("commit partition", "batches do not cover every commit")
	}

	closure := make(map[nodeClosureKeyV1]struct{}, len(input.Nodes))
	terminalLane := make([][]bool, len(input.Batches))
	for batchIndex, batch := range input.Batches {
		terminalLane[batchIndex] = make([]bool, int(batch.LaneCount))
	}
	for index, node := range input.Nodes {
		if node.PassID >= uint32(len(input.Passes)) || node.BatchID >= uint32(len(input.Batches)) {
			return invalidV1("node pass/batch", "node %d is outside a section", index)
		}
		pass := input.Passes[node.PassID]
		if node.Kind != nodeKindForPassV1(pass.Kind) {
			return invalidV1("node kind", "node %d does not match its pass", index)
		}
		if node.Flags&^(NodeFlagHasHaloV1|NodeFlagCacheReadV1|NodeFlagZeroPadOutputV1) != 0 {
			return invalidV1("node flags", "node %d has unknown flags", index)
		}
		if node.TileWidth == 0 || node.TileHeight == 0 ||
			uint64(node.TileX)+uint64(node.TileWidth) > uint64(input.DeviceWidth) ||
			uint64(node.TileY)+uint64(node.TileHeight) > uint64(input.DeviceHeight) {
			return invalidV1("node tile", "node %d is empty or outside device bounds", index)
		}
		wantFirstEdge := NoneIDV1
		if pass.DependencyEdgeCount != 0 {
			wantFirstEdge = pass.FirstDependencyEdge
		}
		if node.FirstEdge != wantFirstEdge {
			return invalidV1(
				"first_edge",
				"node %d has %08x, want %08x",
				index,
				node.FirstEdge,
				wantFirstEdge,
			)
		}
		if node.InputSpan >= uint32(len(input.Spans)) ||
			node.OutputSpan >= uint32(len(input.Spans)) ||
			node.ScratchSpan >= uint32(len(input.Spans)) {
			return invalidV1("node span", "node %d references an absent span", index)
		}
		inputSpan := input.Spans[node.InputSpan]
		output, scratch := input.Spans[node.OutputSpan], input.Spans[node.ScratchSpan]
		if inputSpan.Space == SpanFrameDestinationV1 ||
			(isLaneTransientV1(inputSpan.Space) &&
				(inputSpan.OwnerLane != node.LaneID || inputSpan.AccessFlags&SpanAccessReadV1 == 0)) {
			return invalidV1("node input span", "node %d cannot read its declared input", index)
		}
		if output.Space != SpanLaneOutputV1 || output.OwnerLane != node.LaneID ||
			scratch.Space != SpanLaneScratchV1 ||
			scratch.OwnerLane != node.LaneID {
			return invalidV1("node span owner", "node %d does not own its output/scratch", index)
		}
		batch := input.Batches[node.BatchID]
		if !relativeRangeInsideV1(output.Offset, output.Bytes, batch.OutputBytes) ||
			!relativeRangeInsideV1(scratch.Offset, scratch.Bytes, batch.ScratchBytes) {
			return invalidV1(
				"batch span capacity",
				"node %d output or scratch exceeds its batch",
				index,
			)
		}
		if node.PassID == batch.TerminalPassID {
			terminalLane[node.BatchID][node.LaneID] = true
		}
		if node.ClipSnapshotID >= uint32(len(input.ClipSnapshots)) {
			return invalidV1("node clip snapshot", "node %d is outside the clip section", index)
		}
		if !rangeInsideV1(
			node.FirstResourceRef,
			node.ResourceRefCount,
			uint32(len(input.ResourceRefs)),
		) {
			return invalidV1(
				"node resource range",
				"node %d is outside the resource section",
				index,
			)
		}
		wantPrivacy := input.ClipSnapshots[node.ClipSnapshotID].PrivacyClass
		for resourceIndex := node.FirstResourceRef; resourceIndex < node.FirstResourceRef+node.ResourceRefCount; resourceIndex++ {
			if input.ResourceRefs[resourceIndex].PrivacyClass > wantPrivacy {
				wantPrivacy = input.ResourceRefs[resourceIndex].PrivacyClass
			}
		}
		if !validPrivacyClassV1(node.PrivacyClass) || node.PrivacyClass != wantPrivacy {
			return invalidV1(
				"node privacy",
				"node %d class %d does not match source class %d",
				index,
				node.PrivacyClass,
				wantPrivacy,
			)
		}
		if !relativeRangeInsideV1(
			node.SourceRecordOffset,
			node.SourceRecordBytes,
			uint64(len(input.SourceBundle)),
		) ||
			node.SourceRecordBytes == 0 ||
			!validSourceOpcodeV1(node.SourceOpcode) {
			return invalidV1("node source", "node %d has an invalid source range or opcode", index)
		}
		key := nodeClosureKeyV1{
			node.BatchID,
			node.LaneID,
			node.PassID,
			node.TileX,
			node.TileY,
			node.TileWidth,
			node.TileHeight,
		}
		if _, exists := closure[key]; exists {
			return invalidV1(
				"fused closure",
				"node %d duplicates a pass/tile/lane closure member",
				index,
			)
		}
		closure[key] = struct{}{}
	}
	for batchIndex, lanes := range terminalLane {
		for lane, present := range lanes {
			if !present {
				return invalidV1(
					"terminal pass",
					"batch %d lane %d has no terminal-pass node",
					batchIndex,
					lane,
				)
			}
		}
	}
	for index, node := range input.Nodes {
		pass := input.Passes[node.PassID]
		for edgeIndex := pass.FirstDependencyEdge; edgeIndex < pass.FirstDependencyEdge+pass.DependencyEdgeCount; edgeIndex++ {
			predecessor := input.Edges[edgeIndex].FromPass
			key := nodeClosureKeyV1{
				node.BatchID,
				node.LaneID,
				predecessor,
				node.TileX,
				node.TileY,
				node.TileWidth,
				node.TileHeight,
			}
			if _, ok := closure[key]; !ok {
				return invalidV1(
					"fused closure",
					"node %d lacks pass %d in its tile/lane closure",
					index,
					predecessor,
				)
			}
		}
	}
	if err := validateFinalTileCoverageV1(input); err != nil {
		return err
	}
	if err := validateCommitsV1(input); err != nil {
		return err
	}
	return nil
}

type nodeClosureKeyV1 struct {
	batch, lane, pass   uint32
	x, y, width, height uint32
}

func validateFinalTileCoverageV1(input *RasterPlanInputV1) error {
	finalPass := uint32(len(input.Passes) - 1)
	tile := LogicalTileSizeV1 * input.DPR
	expectedX, expectedY := uint32(0), uint32(0)
	seen := uint64(0)
	for _, node := range input.Nodes {
		if node.PassID != finalPass {
			continue
		}
		wantWidth := minU32V1(tile, input.DeviceWidth-expectedX)
		wantHeight := minU32V1(tile, input.DeviceHeight-expectedY)
		if node.TileX != expectedX || node.TileY != expectedY || node.TileWidth != wantWidth ||
			node.TileHeight != wantHeight {
			return invalidV1(
				"64x64 halo coverage",
				"final nodes are not the exact deterministic tile partition",
			)
		}
		seen++
		expectedX += wantWidth
		if expectedX == input.DeviceWidth {
			expectedX = 0
			expectedY += wantHeight
		}
	}
	columns := (uint64(input.DeviceWidth) + uint64(tile) - 1) / uint64(tile)
	rows := (uint64(input.DeviceHeight) + uint64(tile) - 1) / uint64(tile)
	if seen != columns*rows || expectedX != 0 || expectedY != input.DeviceHeight {
		return invalidV1(
			"64x64 halo coverage",
			"final pass covers %d tiles, want %d",
			seen,
			columns*rows,
		)
	}
	return nil
}

func validateCommitsV1(input *RasterPlanInputV1) error {
	for index, commit := range input.Commits {
		owner := batchForCommitV1(input.Batches, uint32(index))
		if owner < 0 {
			return invalidV1("commit partition", "commit %d has no batch", index)
		}
		lastBatch := owner == len(input.Batches)-1
		switch commit.Kind {
		case CommitCopyRowsV1:
			if commit.Flags != CommitFlagAfterBatchV1 || commit.LaneID >= input.Batches[owner].LaneCount ||
				commit.SourceSpan >= uint32(len(input.Spans)) ||
				commit.DestinationSpan >= uint32(len(input.Spans)) ||
				commit.CacheRef != NoneIDV1 ||
				commit.CounterID != NoneIDV1 ||
				commit.Value != 0 ||
				commit.ByteCount == 0 ||
				commit.SourceRelativeOffset != 0 ||
				commit.DestinationRelativeOffset != 0 {
				return invalidV1("copy commit", "commit %d fields are invalid", index)
			}
			source, destination := input.Spans[commit.SourceSpan], input.Spans[commit.DestinationSpan]
			rowBytes, rowErr := checkedMulV1(uint64(source.RowBytes), uint64(source.RowCount))
			if source.Space != SpanLaneOutputV1 || source.OwnerLane != commit.LaneID ||
				destination.Space != SpanFrameDestinationV1 ||
				source.Flags&SpanFlagExactOutputV1 == 0 ||
				destination.Flags&SpanFlagExactOutputV1 == 0 ||
				source.RowBytes != destination.RowBytes ||
				source.RowCount != destination.RowCount ||
				rowErr != nil ||
				rowBytes != commit.ByteCount ||
				source.Bytes != destination.Bytes ||
				!relativeRangeInsideV1(0, commit.ByteCount, source.Bytes) ||
				!relativeRangeInsideV1(0, commit.ByteCount, destination.Bytes) {
				return invalidV1(
					"copy commit",
					"commit %d is outside an exact source/destination span",
					index,
				)
			}
		case CommitCacheInsertV1:
			if commit.Flags != CommitFlagAfterPlanV1 || !lastBatch ||
				commit.SourceSpan >= uint32(len(input.Spans)) ||
				commit.CacheRef >= uint32(len(input.CacheRefs)) ||
				commit.DestinationSpan != NoneIDV1 ||
				commit.CounterID != NoneIDV1 ||
				commit.Value != 0 ||
				commit.ByteCount != 0 {
				return invalidV1(
					"cache insert commit",
					"commit %d is not final coordinator-only",
					index,
				)
			}
			source, ref := input.Spans[commit.SourceSpan], input.CacheRefs[commit.CacheRef]
			if !isLaneTransientV1(source.Space) || commit.LaneID != source.OwnerLane ||
				ref.ActionFlags&CacheActionInsertV1 == 0 ||
				!relativeRangeInsideV1(commit.SourceRelativeOffset, ref.EntryBytes, source.Bytes) ||
				commit.DestinationRelativeOffset != 0 {
				return invalidV1(
					"cache insert commit",
					"commit %d source or cache action is invalid",
					index,
				)
			}
		case CommitCacheTouchV1:
			if commit.Flags != CommitFlagAfterPlanV1 || !lastBatch || commit.CacheRef >= uint32(len(input.CacheRefs)) ||
				commit.LaneID != NoneIDV1 || commit.SourceSpan != NoneIDV1 ||
				commit.DestinationSpan != NoneIDV1 ||
				commit.CounterID != NoneIDV1 ||
				commit.SourceRelativeOffset != 0 ||
				commit.DestinationRelativeOffset != 0 ||
				commit.ByteCount != 0 ||
				commit.Value != 0 {
				return invalidV1(
					"cache touch commit",
					"commit %d is not final coordinator-only",
					index,
				)
			}
			if input.CacheRefs[commit.CacheRef].ActionFlags&CacheActionTouchV1 == 0 {
				return invalidV1(
					"cache touch commit",
					"commit %d does not name a touch reference",
					index,
				)
			}
		case CommitCounterAddV1:
			if commit.Flags != CommitFlagAfterPlanV1 || !lastBatch || commit.CounterID < 1 || commit.CounterID > 5 ||
				commit.LaneID != NoneIDV1 ||
				commit.SourceSpan != NoneIDV1 ||
				commit.DestinationSpan != NoneIDV1 ||
				commit.CacheRef != NoneIDV1 ||
				commit.SourceRelativeOffset != 0 ||
				commit.DestinationRelativeOffset != 0 ||
				commit.ByteCount != 0 {
				return invalidV1("counter commit", "commit %d is not final coordinator-only", index)
			}
		default:
			return invalidV1("commit kind", "commit %d has unknown kind %d", index, commit.Kind)
		}
	}
	return nil
}
