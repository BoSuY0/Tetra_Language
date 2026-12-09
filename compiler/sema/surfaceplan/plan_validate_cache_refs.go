package surfaceplan

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"hash"
	"math"
	"sort"
)

func validateCacheRefsV1(input *RasterPlanInputV1) error {
	var classBytes [4]uint64
	var classCounts [4]uint64
	var snapshotGeneration uint64
	for index, ref := range input.CacheRefs {
		if ref.Class < CacheGlyphV1 || ref.Class > CacheDecodedImageV1 {
			return invalidV1("cache class", "reference %d has unknown class", index)
		}
		if ref.ActionFlags == 0 ||
			ref.ActionFlags&^(CacheActionReadV1|CacheActionInsertV1|CacheActionTouchV1) != 0 {
			return invalidV1("cache action", "reference %d has unknown actions", index)
		}
		if ref.SnapshotGeneration == 0 ||
			(snapshotGeneration != 0 && ref.SnapshotGeneration != snapshotGeneration) {
			return invalidV1("cache snapshot generation", "reference %d is stale or mixed", index)
		}
		snapshotGeneration = ref.SnapshotGeneration
		if ref.EntryBytes == 0 || ref.EntryBytes > MaxCacheEntryBytesV1 ||
			isZeroDigestV1(ref.ContentDigest) ||
			ref.PrivacyDescriptorDigest != input.PrivacyDescriptorDigest {
			return invalidV1("cache privacy/content", "reference %d is invalid", index)
		}
		sourceIdentity := ref.SourceIdentityDigest
		if isZeroDigestV1(sourceIdentity) {
			sourceIdentity = ref.ContentDigest
		}
		if sourceIdentity != ref.ContentDigest {
			return invalidV1(
				"cache source identity",
				"reference %d is not recoverable from its immutable wire identity",
				index,
			)
		}
		if ref.ActionFlags&(CacheActionReadV1|CacheActionTouchV1) != 0 && ref.SlotPlusOne == 0 {
			return invalidV1("cache slot", "reference %d uses slot zero for a hit/touch", index)
		}
		var err error
		classBytes[ref.Class], err = checkedAddV1(classBytes[ref.Class], ref.EntryBytes)
		if err != nil {
			return invalidV1(
				"cache class capacity",
				"reference %d overflows class accounting",
				index,
			)
		}
		classCounts[ref.Class]++
	}
	return validateCacheClassTotalsV1(classBytes, classCounts)
}

func encodePassesV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	for index, pass := range input.Passes {
		at := int(section.Offset) + index*SurfacePassBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, uint32(pass.Kind))
		putU32V1(raw, at+8, entryForPassV1(pass.Kind))
		putU32V1(raw, at+12, pass.Flags)
		putU32V1(raw, at+16, pass.FirstNode)
		putU32V1(raw, at+20, pass.NodeCount)
		putU32V1(raw, at+24, pass.FirstDependencyEdge)
		putU32V1(raw, at+28, pass.DependencyEdgeCount)
		digest := passPredecessorDigestV1(input, uint32(index))
		copy(raw[at+32:at+64], digest[:])
	}
}

func encodeBatchesV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	for index, batch := range input.Batches {
		at := int(section.Offset) + index*SurfaceBatchBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, batch.TerminalPassID)
		putU32V1(raw, at+8, batch.LaneCount)
		putU32V1(raw, at+12, uint32(batch.Flags))
		putU32V1(raw, at+16, batch.FirstNode)
		putU32V1(raw, at+20, batch.NodeCount)
		putU32V1(raw, at+24, batch.FirstCommit)
		putU32V1(raw, at+28, batch.CommitCount)
		putU64V1(raw, at+32, batch.OutputBytes)
		putU64V1(raw, at+40, batch.ScratchBytes)
		digest := batchClosureDigestV1(input, uint32(index))
		copy(raw[at+48:at+80], digest[:])
		copy(raw[at+80:at+112], input.PrivacyDescriptorDigest[:])
	}
}

func encodeNodesV1(raw []byte, section, immutable sectionLayoutV1, input *RasterPlanInputV1) {
	sourceBase := immutable.Offset + SurfaceRasterImmutableBytesV1
	for index, node := range input.Nodes {
		at := int(section.Offset) + index*SurfaceNodeBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, node.PassID)
		putU32V1(raw, at+8, node.BatchID)
		putU32V1(raw, at+12, node.LaneID)
		putU32V1(raw, at+16, uint32(node.Kind))
		putU32V1(raw, at+20, node.Flags)
		putU32V1(raw, at+24, node.TileX)
		putU32V1(raw, at+28, node.TileY)
		putU32V1(raw, at+32, node.TileWidth)
		putU32V1(raw, at+36, node.TileHeight)
		putU32V1(raw, at+40, node.InputSpan)
		putU32V1(raw, at+44, node.OutputSpan)
		putU32V1(raw, at+48, node.ScratchSpan)
		putU32V1(raw, at+52, node.FirstEdge)
		putU32V1(raw, at+56, node.ClipSnapshotID)
		putU32V1(raw, at+60, node.FirstResourceRef)
		putU32V1(raw, at+64, node.ResourceRefCount)
		putU32V1(raw, at+68, uint32(node.PrivacyClass))
		putU64V1(raw, at+72, sourceBase+node.SourceRecordOffset)
		putU64V1(raw, at+80, node.SourceRecordBytes)
		putU32V1(raw, at+88, node.DiagnosticID)
		putU32V1(raw, at+92, node.SourceOpcode)
	}
}

func encodeEdgesV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	for index, edge := range input.Edges {
		at := int(section.Offset) + index*SurfaceEdgeBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, edge.FromPass)
		putU32V1(raw, at+8, edge.ToPass)
		putU32V1(raw, at+12, uint32(edge.Kind))
		putU32V1(raw, at+16, edge.ProducerSpan)
		putU32V1(raw, at+20, edge.ConsumerSpan)
	}
}

func encodeSpansV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	for index, span := range input.Spans {
		at := int(section.Offset) + index*SurfaceSpanBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, uint32(span.Space))
		putU32V1(raw, at+8, span.AccessFlags)
		putU32V1(raw, at+12, span.OwnerLane)
		putU64V1(raw, at+16, span.Offset)
		putU64V1(raw, at+24, span.Bytes)
		putU32V1(raw, at+32, span.Alignment)
		putU32V1(raw, at+36, span.RowBytes)
		putU32V1(raw, at+40, span.RowStride)
		putU32V1(raw, at+44, span.RowCount)
		putU64V1(raw, at+48, span.Generation)
		putU32V1(raw, at+56, span.Flags)
	}
}

func encodeCommitsV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	for index, commit := range input.Commits {
		at := int(section.Offset) + index*SurfaceCommitBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, uint32(commit.Kind))
		putU32V1(raw, at+8, commit.Flags)
		putU32V1(raw, at+12, commit.LaneID)
		putU32V1(raw, at+16, commit.SourceSpan)
		putU32V1(raw, at+20, commit.DestinationSpan)
		putU32V1(raw, at+24, commit.CacheRef)
		putU32V1(raw, at+28, commit.CounterID)
		putU64V1(raw, at+32, commit.SourceRelativeOffset)
		putU64V1(raw, at+40, commit.DestinationRelativeOffset)
		putU64V1(raw, at+48, commit.ByteCount)
		putU64V1(raw, at+56, uint64(commit.Value))
	}
}

func encodeCacheRefsV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	for index, ref := range input.CacheRefs {
		at := int(section.Offset) + index*SurfaceCacheRefBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, uint32(ref.Class))
		putU32V1(raw, at+8, ref.ActionFlags)
		putU32V1(raw, at+12, ref.SlotPlusOne)
		putU64V1(raw, at+16, ref.SnapshotGeneration)
		putU64V1(raw, at+24, ref.EntryBytes)
		key := cacheKeyDigestV1(ref.Class, ref.ContentDigest, ref.PrivacyDescriptorDigest)
		copy(raw[at+32:at+64], key[:])
		copy(raw[at+64:at+96], ref.ContentDigest[:])
		copy(raw[at+96:at+128], ref.PrivacyDescriptorDigest[:])
	}
}

func encodeClipSnapshotsV1(
	raw []byte,
	section, immutable sectionLayoutV1,
	input *RasterPlanInputV1,
) {
	sourceBase := immutable.Offset + SurfaceRasterImmutableBytesV1
	payloadBase := sourceBase + uint64(len(input.SourceBundle))
	for index, clip := range input.ClipSnapshots {
		at := int(section.Offset) + index*SurfaceClipSnapshotBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, clip.ParentClipSnapshotID)
		putU32V1(raw, at+8, uint32(clip.Kind))
		putU32V1(raw, at+12, uint32(clip.PrivacyClass))
		for valueIndex, value := range clip.TransformQ16_16 {
			putU32V1(raw, at+16+valueIndex*4, uint32(value))
		}
		for valueIndex, value := range clip.BoundsDeviceI32 {
			putU32V1(raw, at+40+valueIndex*4, uint32(value))
		}
		if clip.PayloadBytes != 0 {
			putU64V1(raw, at+56, payloadBase+clip.PayloadOffset)
		}
		putU64V1(raw, at+64, clip.PayloadBytes)
		putU64V1(raw, at+112, sourceBase+clip.SourceRecordOffset)
		putU64V1(raw, at+120, clip.SourceRecordBytes)
		digest := clipSnapshotDigestV1(clip, input.ImmutablePayload)
		copy(raw[at+80:at+112], digest[:])
	}
}

func encodeResourceRefsV1(
	raw []byte,
	section, immutable sectionLayoutV1,
	input *RasterPlanInputV1,
) {
	sourceBase := immutable.Offset + SurfaceRasterImmutableBytesV1
	payloadBase := sourceBase + uint64(len(input.SourceBundle))
	for index, resource := range input.ResourceRefs {
		at := int(section.Offset) + index*SurfaceResourceRefBytesV1
		putU32V1(raw, at, uint32(index))
		putU32V1(raw, at+4, resource.SourceResourceID)
		putU32V1(raw, at+8, uint32(resource.Kind))
		putU32V1(raw, at+12, uint32(resource.PrivacyClass))
		putU32V1(raw, at+16, resource.Flags)
		putU64V1(raw, at+24, payloadBase+resource.BlobOffset)
		putU64V1(raw, at+32, resource.BlobBytes)
		copy(raw[at+40:at+72], resource.ContentDigest[:])
		copy(raw[at+72:at+104], input.PrivacyDescriptorDigest[:])
		putU64V1(raw, at+104, sourceBase+resource.SourceRecordOffset)
		putU64V1(raw, at+112, resource.SourceRecordBytes)
	}
}

func encodeRasterImmutableV1(raw []byte, section sectionLayoutV1, input *RasterPlanInputV1) {
	at := int(section.Offset)
	putU32V1(raw, at, 1)
	putU32V1(raw, at+4, SurfaceRasterImmutableBytesV1)
	putU32V1(raw, at+12, uint32(input.Immutable.AggregatePrivacyClass))
	putU32V1(raw, at+16, input.Immutable.SourceCommandCount)
	putU32V1(raw, at+20, input.Immutable.SourceSpanCount)
	putU32V1(raw, at+24, input.Immutable.ClipSnapshotCount)
	putU32V1(raw, at+28, input.Immutable.ResourceRefCount)
	copy(raw[at+32:at+64], input.PrivacyDescriptorDigest[:])
	copy(raw[at+64:at+96], displayListContractDigestV1[:])
	copy(raw[at+96:at+128], canonicalMicroOpDigestV1[:])
	copy(raw[at+128:at+128+len(input.SourceBundle)], input.SourceBundle)
	copy(
		raw[at+128+len(input.SourceBundle):at+128+len(input.SourceBundle)+len(input.ImmutablePayload)],
		input.ImmutablePayload,
	)
}

func passPredecessorDigestV1(input *RasterPlanInputV1, passID uint32) [32]byte {
	hash := sha256.New()
	hash.Write([]byte("tetra.surface.pass-predecessors.v1\x00"))
	hashU32V1(hash, passID)
	pass := input.Passes[passID]
	hashU32V1(hash, pass.DependencyEdgeCount)
	for edgeIndex := pass.FirstDependencyEdge; edgeIndex < pass.FirstDependencyEdge+pass.DependencyEdgeCount; edgeIndex++ {
		edge := input.Edges[edgeIndex]
		hashU32V1(hash, edgeIndex)
		hashU32V1(hash, edge.FromPass)
		hashU32V1(hash, edge.ToPass)
		hashU32V1(hash, uint32(edge.Kind))
		hashU32V1(hash, edge.ProducerSpan)
		hashU32V1(hash, edge.ConsumerSpan)
	}
	return sumHashV1(hash)
}

func batchClosureDigestV1(input *RasterPlanInputV1, batchID uint32) [32]byte {
	hash := sha256.New()
	hash.Write([]byte("tetra.surface.fused-tile-closure.v1\x00"))
	batch := input.Batches[batchID]
	hashU32V1(hash, batchID)
	hashU32V1(hash, batch.TerminalPassID)
	hashU32V1(hash, batch.LaneCount)
	hashU32V1(hash, batch.FirstNode)
	hashU32V1(hash, batch.NodeCount)
	for nodeIndex := batch.FirstNode; nodeIndex < batch.FirstNode+batch.NodeCount; nodeIndex++ {
		node := input.Nodes[nodeIndex]
		for _, value := range []uint32{nodeIndex, node.PassID, node.BatchID, node.LaneID, uint32(node.Kind), node.Flags, node.TileX, node.TileY, node.TileWidth, node.TileHeight, node.FirstEdge} {
			hashU32V1(hash, value)
		}
	}
	for edgeIndex, edge := range input.Edges {
		hashU32V1(hash, uint32(edgeIndex))
		hashU32V1(hash, edge.FromPass)
		hashU32V1(hash, edge.ToPass)
		hashU32V1(hash, uint32(edge.Kind))
	}
	return sumHashV1(hash)
}

func clipSnapshotDigestV1(clip ClipSnapshotInputV1, payload []byte) [32]byte {
	hash := sha256.New()
	hash.Write([]byte("tetra.surface.plan-clip-snapshot.v1\x00"))
	for _, value := range []uint32{clip.ParentClipSnapshotID, uint32(clip.Kind), uint32(clip.PrivacyClass)} {
		hashU32V1(hash, value)
	}
	for _, value := range clip.TransformQ16_16 {
		hashU32V1(hash, uint32(value))
	}
	for _, value := range clip.BoundsDeviceI32 {
		hashU32V1(hash, uint32(value))
	}
	hashU64V1(hash, clip.PayloadBytes)
	hashU64V1(hash, clip.SourceRecordOffset)
	hashU64V1(hash, clip.SourceRecordBytes)
	if clip.PayloadBytes != 0 {
		hash.Write(payload[clip.PayloadOffset : clip.PayloadOffset+clip.PayloadBytes])
	}
	return sumHashV1(hash)
}

func cacheKeyDigestV1(class CacheClassV1, sourceIdentity, privacy [32]byte) [32]byte {
	hash := sha256.New()
	hash.Write([]byte("tetra.surface.cache-key.v1"))
	hashU32V1(hash, uint32(class))
	hash.Write(sourceIdentity[:])
	hash.Write(privacy[:])
	return sumHashV1(hash)
}

func validatePreparedRasterBytesV1(raw []byte) error {
	if len(raw) < RasterPlanHeaderBytesV1+RasterSectionCountV1*SurfacePlanSectionBytesV1 ||
		uint64(len(raw)) > RasterPlanMaximumBytesV1 {
		return invalidV1("total_bytes", "%d is outside the canonical plan range", len(raw))
	}
	if getU32V1(raw, 0) != 1 || getU32V1(raw, 4) != RasterPlanHeaderBytesV1 {
		return invalidV1("header", "ABI version or header bytes are invalid")
	}
	if getU64V1(raw, 8) != uint64(len(raw)) {
		return invalidV1("total_bytes", "header says %d, input has %d", getU64V1(raw, 8), len(raw))
	}
	if getU32V1(raw, 72) != RasterSectionCountV1 {
		return invalidV1("section_count", "%d is not ten", getU32V1(raw, 72))
	}
	if getU32V1(raw, 76) != 0 || getU32V1(raw, 252) != 0 {
		return invalidV1("header reserved", "flags or reserved bytes are nonzero")
	}
	if !bytes.Equal(raw[80:112], displayListContractDigestV1[:]) {
		return invalidV1("source contract digest", "does not match TD-007-DL")
	}
	if !bytes.Equal(raw[144:176], descriptorContractDigestV1[:]) {
		return invalidV1("descriptor digest", "does not match frozen TD-007")
	}
	if isZeroBytesV1(raw[112:144]) || isZeroBytesV1(raw[208:240]) {
		return invalidV1("content/privacy digest", "is zero")
	}
	layout, err := readRasterSectionsV1(raw)
	if err != nil {
		return err
	}
	if getU32V1(raw, 240) != uint32(layout[0].Count) ||
		getU32V1(raw, 244) != uint32(layout[1].Count) ||
		getU32V1(raw, 248) != uint32(layout[2].Count) {
		return invalidV1("header counts", "pass, batch or node count differs from its section")
	}
	wantDigest := digestWithZeroRangeV1(raw, 176, 32)
	if !bytes.Equal(raw[176:208], wantDigest[:]) {
		return invalidV1("plan digest", "self-zero digest mismatch")
	}
	input, err := decodeRasterPlanV1(raw, layout)
	if err != nil {
		return err
	}
	canonical, err := PrepareRasterPlanV1(input)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, canonical.raw) {
		return invalidV1(
			"canonical bytes",
			"IDs, digests, reserved bytes or record fields are noncanonical",
		)
	}
	return nil
}

func readRasterSectionsV1(raw []byte) ([]sectionLayoutV1, error) {
	expectedRecordBytes := [...]uint32{
		SurfacePassBytesV1, SurfaceBatchBytesV1, SurfaceNodeBytesV1,
		SurfaceEdgeBytesV1, SurfaceSpanBytesV1, SurfaceCommitBytesV1,
		SurfaceCacheRefBytesV1, SurfaceClipSnapshotBytesV1,
		SurfaceResourceRefBytesV1, 1,
	}
	expectedAlignment := [...]uint32{16, 64, 16, 8, 16, 16, 16, 16, 16, 16}
	result := make([]sectionLayoutV1, RasterSectionCountV1)
	cursor := uint64(RasterPlanHeaderBytesV1 + RasterSectionCountV1*SurfacePlanSectionBytesV1)
	for index := 0; index < RasterSectionCountV1; index++ {
		at := RasterSectionTableOffsetV1 + index*SurfacePlanSectionBytesV1
		section := sectionLayoutV1{
			Kind: SectionKindV1(getU32V1(raw, at)), RecordBytes: getU32V1(raw, at+4),
			Count: getU64V1(raw, at+8), Offset: getU64V1(raw, at+16),
			Bytes: getU64V1(raw, at+24), Alignment: getU32V1(raw, at+32),
		}
		if section.Kind != SectionKindV1(index+1) {
			return nil, invalidV1(
				"section kind",
				"row %d has %d, want %d",
				index,
				section.Kind,
				index+1,
			)
		}
		if section.RecordBytes != expectedRecordBytes[index] ||
			section.Alignment != expectedAlignment[index] ||
			getU32V1(raw, at+36) != 0 ||
			!zeroBytesV1(raw[at+40:at+64]) {
			return nil, invalidV1(
				"section descriptor",
				"row %d has a wrong record size, alignment, flag or reserved byte",
				index,
			)
		}
		if section.Count == 0 {
			if section.Offset != 0 || section.Bytes != 0 {
				return nil, invalidV1(
					"empty section",
					"row %d must use zero offset and bytes",
					index,
				)
			}
			result[index] = section
			continue
		}
		wantBytes, err := checkedMulV1(section.Count, uint64(section.RecordBytes))
		if err != nil || section.Bytes != wantBytes {
			return nil, invalidV1("section bytes", "row %d count multiplication is invalid", index)
		}
		wantOffset, err := checkedAlignV1(cursor, uint64(section.Alignment))
		if err != nil || section.Offset != wantOffset {
			return nil, invalidV1(
				"section canonical offset",
				"row %d has %d, want %d",
				index,
				section.Offset,
				wantOffset,
			)
		}
		if wantOffset > uint64(len(raw)) || !zeroBytesV1(raw[cursor:wantOffset]) {
			return nil, invalidV1("section padding", "row %d has nonzero alignment padding", index)
		}
		end, err := checkedAddV1(section.Offset, section.Bytes)
		if err != nil || end > uint64(len(raw)) {
			return nil, invalidV1("section bounds", "row %d exceeds total bytes", index)
		}
		cursor = end
		result[index] = section
	}
	wantTotal, err := checkedAlignV1(cursor, 64)
	if err != nil || wantTotal != uint64(len(raw)) {
		return nil, invalidV1(
			"canonical total_bytes",
			"%d does not equal align64(%d)",
			len(raw),
			cursor,
		)
	}
	if !zeroBytesV1(raw[cursor:wantTotal]) {
		return nil, invalidV1("canonical padding", "trailing alignment bytes are nonzero")
	}
	counts := RasterCountsV1{
		Passes: result[0].Count, Batches: result[1].Count, Nodes: result[2].Count,
		Edges: result[3].Count, Spans: result[4].Count, Commits: result[5].Count,
		CacheRefs: result[6].Count, ClipSnapshots: result[7].Count, ResourceRefs: result[8].Count,
	}
	if _, err := CheckRasterCapacityV1(counts, result[9].Bytes); err != nil {
		return nil, err
	}
	return result, nil
}

func decodeRasterPlanV1(raw []byte, layout []sectionLayoutV1) (RasterPlanInputV1, error) {
	immutable := layout[9]
	if immutable.Bytes < SurfaceRasterImmutableBytesV1+256 {
		return RasterPlanInputV1{}, invalidV1(
			"immutable section",
			"does not contain its header and source bundle",
		)
	}
	immutableAt := int(immutable.Offset)
	if getU32V1(raw, immutableAt) != 1 ||
		getU32V1(raw, immutableAt+4) != SurfaceRasterImmutableBytesV1 ||
		getU32V1(raw, immutableAt+8) != 0 {
		return RasterPlanInputV1{}, invalidV1(
			"immutable header",
			"version, bytes or flags are invalid",
		)
	}
	sourceBase := immutable.Offset + SurfaceRasterImmutableBytesV1
	if sourceBase+24 > uint64(len(raw)) {
		return RasterPlanInputV1{}, invalidV1("source bundle", "header is truncated")
	}
	sourceBytes := getU64V1(raw, int(sourceBase)+16)
	if sourceBytes < 256 || sourceBytes > 16_777_216 ||
		sourceBase+sourceBytes > immutable.Offset+immutable.Bytes {
		return RasterPlanInputV1{}, invalidV1(
			"source bundle",
			"declared bytes are outside immutable section",
		)
	}
	payloadBase := sourceBase + sourceBytes
	input := RasterPlanInputV1{
		Generation: getU64V1(raw, 16), TopologyGeneration: getU64V1(raw, 24),
		PLive: getU32V1(raw, 32), LaneCount: getU32V1(raw, 36),
		LogicalWidth: getU32V1(raw, 40), LogicalHeight: getU32V1(raw, 44),
		DeviceWidth: getU32V1(raw, 48), DeviceHeight: getU32V1(raw, 52),
		DPR: getU32V1(raw, 56), PixelFormat: getU32V1(raw, 60),
		ColorSpace: getU32V1(raw, 64), AlphaMode: getU32V1(raw, 68),
		SourceBundle:     raw[sourceBase : sourceBase+sourceBytes],
		ImmutablePayload: raw[payloadBase : immutable.Offset+immutable.Bytes],
		Immutable: RasterImmutableInputV1{
			AggregatePrivacyClass: PrivacyClassV1(getU32V1(raw, immutableAt+12)),
			SourceCommandCount: getU32V1(
				raw,
				immutableAt+16,
			), SourceSpanCount: getU32V1(raw, immutableAt+20),
			ClipSnapshotCount: getU32V1(
				raw,
				immutableAt+24,
			), ResourceRefCount: getU32V1(raw, immutableAt+28),
		},
	}
	copy(input.PrivacyDescriptorDigest[:], raw[208:240])
	copy(input.Immutable.PrivacyDescriptorDigest[:], raw[immutableAt+32:immutableAt+64])
	if !bytes.Equal(raw[immutableAt+64:immutableAt+96], displayListContractDigestV1[:]) ||
		!bytes.Equal(raw[immutableAt+96:immutableAt+128], canonicalMicroOpDigestV1[:]) {
		return RasterPlanInputV1{}, invalidV1(
			"immutable contract digest",
			"display-list or micro-op digest is invalid",
		)
	}

	input.Passes = make([]PassInputV1, int(layout[0].Count))
	for index := range input.Passes {
		at := int(layout[0].Offset) + index*SurfacePassBytesV1
		input.Passes[index] = PassInputV1{
			Kind:                PassKindV1(getU32V1(raw, at+4)),
			Flags:               getU32V1(raw, at+12),
			FirstNode:           getU32V1(raw, at+16),
			NodeCount:           getU32V1(raw, at+20),
			FirstDependencyEdge: getU32V1(raw, at+24),
			DependencyEdgeCount: getU32V1(raw, at+28),
		}
	}
	input.Batches = make([]BatchInputV1, int(layout[1].Count))
	for index := range input.Batches {
		at := int(layout[1].Offset) + index*SurfaceBatchBytesV1
		input.Batches[index] = BatchInputV1{
			TerminalPassID: getU32V1(raw, at+4),
			LaneCount:      getU32V1(raw, at+8),
			Flags:          BatchFlagV1(getU32V1(raw, at+12)),
			FirstNode:      getU32V1(raw, at+16),
			NodeCount:      getU32V1(raw, at+20),
			FirstCommit:    getU32V1(raw, at+24),
			CommitCount:    getU32V1(raw, at+28),
			OutputBytes:    getU64V1(raw, at+32),
			ScratchBytes:   getU64V1(raw, at+40),
		}
	}
	input.Nodes = make([]NodeInputV1, int(layout[2].Count))
	for index := range input.Nodes {
		at := int(layout[2].Offset) + index*SurfaceNodeBytesV1
		sourceOffset, err := subtractBaseV1(getU64V1(raw, at+72), sourceBase, "node source offset")
		if err != nil {
			return RasterPlanInputV1{}, err
		}
		input.Nodes[index] = NodeInputV1{
			PassID:             getU32V1(raw, at+4),
			BatchID:            getU32V1(raw, at+8),
			LaneID:             getU32V1(raw, at+12),
			Kind:               NodeKindV1(getU32V1(raw, at+16)),
			Flags:              getU32V1(raw, at+20),
			TileX:              getU32V1(raw, at+24),
			TileY:              getU32V1(raw, at+28),
			TileWidth:          getU32V1(raw, at+32),
			TileHeight:         getU32V1(raw, at+36),
			InputSpan:          getU32V1(raw, at+40),
			OutputSpan:         getU32V1(raw, at+44),
			ScratchSpan:        getU32V1(raw, at+48),
			FirstEdge:          getU32V1(raw, at+52),
			ClipSnapshotID:     getU32V1(raw, at+56),
			FirstResourceRef:   getU32V1(raw, at+60),
			ResourceRefCount:   getU32V1(raw, at+64),
			PrivacyClass:       PrivacyClassV1(getU32V1(raw, at+68)),
			SourceRecordOffset: sourceOffset,
			SourceRecordBytes:  getU64V1(raw, at+80),
			DiagnosticID:       getU32V1(raw, at+88),
			SourceOpcode:       getU32V1(raw, at+92),
		}
	}
	input.Edges = make([]EdgeInputV1, int(layout[3].Count))
	for index := range input.Edges {
		at := int(layout[3].Offset) + index*SurfaceEdgeBytesV1
		input.Edges[index] = EdgeInputV1{
			FromPass:     getU32V1(raw, at+4),
			ToPass:       getU32V1(raw, at+8),
			Kind:         EdgeKindV1(getU32V1(raw, at+12)),
			ProducerSpan: getU32V1(raw, at+16),
			ConsumerSpan: getU32V1(raw, at+20),
		}
	}
	input.Spans = make([]SpanInputV1, int(layout[4].Count))
	for index := range input.Spans {
		at := int(layout[4].Offset) + index*SurfaceSpanBytesV1
		input.Spans[index] = SpanInputV1{
			Space:       SpanSpaceV1(getU32V1(raw, at+4)),
			AccessFlags: getU32V1(raw, at+8),
			OwnerLane:   getU32V1(raw, at+12),
			Offset:      getU64V1(raw, at+16),
			Bytes:       getU64V1(raw, at+24),
			Alignment:   getU32V1(raw, at+32),
			RowBytes:    getU32V1(raw, at+36),
			RowStride:   getU32V1(raw, at+40),
			RowCount:    getU32V1(raw, at+44),
			Generation:  getU64V1(raw, at+48),
			Flags:       getU32V1(raw, at+56),
		}
	}
	input.Commits = make([]CommitInputV1, int(layout[5].Count))
	for index := range input.Commits {
		at := int(layout[5].Offset) + index*SurfaceCommitBytesV1
		input.Commits[index] = CommitInputV1{
			Kind:                      CommitKindV1(getU32V1(raw, at+4)),
			Flags:                     getU32V1(raw, at+8),
			LaneID:                    getU32V1(raw, at+12),
			SourceSpan:                getU32V1(raw, at+16),
			DestinationSpan:           getU32V1(raw, at+20),
			CacheRef:                  getU32V1(raw, at+24),
			CounterID:                 getU32V1(raw, at+28),
			SourceRelativeOffset:      getU64V1(raw, at+32),
			DestinationRelativeOffset: getU64V1(raw, at+40),
			ByteCount:                 getU64V1(raw, at+48),
			Value:                     int64(getU64V1(raw, at+56)),
		}
	}
	input.CacheRefs = make([]CacheRefInputV1, int(layout[6].Count))
	for index := range input.CacheRefs {
		at := int(layout[6].Offset) + index*SurfaceCacheRefBytesV1
		ref := CacheRefInputV1{
			Class:              CacheClassV1(getU32V1(raw, at+4)),
			ActionFlags:        getU32V1(raw, at+8),
			SlotPlusOne:        getU32V1(raw, at+12),
			SnapshotGeneration: getU64V1(raw, at+16),
			EntryBytes:         getU64V1(raw, at+24),
		}
		copy(ref.ContentDigest[:], raw[at+64:at+96])
		ref.SourceIdentityDigest = ref.ContentDigest
		copy(ref.PrivacyDescriptorDigest[:], raw[at+96:at+128])
		input.CacheRefs[index] = ref
	}
	var err error
	input.ClipSnapshots = make([]ClipSnapshotInputV1, int(layout[7].Count))
	for index := range input.ClipSnapshots {
		at := int(layout[7].Offset) + index*SurfaceClipSnapshotBytesV1
		clip := ClipSnapshotInputV1{
			ParentClipSnapshotID: getU32V1(raw, at+4),
			Kind:                 ClipKindV1(getU32V1(raw, at+8)),
			PrivacyClass:         PrivacyClassV1(getU32V1(raw, at+12)),
			PayloadBytes:         getU64V1(raw, at+64),
			SourceRecordBytes:    getU64V1(raw, at+120),
		}
		for valueIndex := range clip.TransformQ16_16 {
			clip.TransformQ16_16[valueIndex] = int32(getU32V1(raw, at+16+valueIndex*4))
		}
		for valueIndex := range clip.BoundsDeviceI32 {
			clip.BoundsDeviceI32[valueIndex] = int32(getU32V1(raw, at+40+valueIndex*4))
		}
		if clip.PayloadBytes != 0 {
			clip.PayloadOffset, err = subtractBaseV1(
				getU64V1(raw, at+56),
				payloadBase,
				"clip payload offset",
			)
			if err != nil {
				return RasterPlanInputV1{}, err
			}
		}
		clip.SourceRecordOffset, err = subtractBaseV1(
			getU64V1(raw, at+112),
			sourceBase,
			"clip source offset",
		)
		if err != nil {
			return RasterPlanInputV1{}, err
		}
		input.ClipSnapshots[index] = clip
	}
	input.ResourceRefs = make([]ResourceRefInputV1, int(layout[8].Count))
	for index := range input.ResourceRefs {
		at := int(layout[8].Offset) + index*SurfaceResourceRefBytesV1
		resource := ResourceRefInputV1{
			SourceResourceID:  getU32V1(raw, at+4),
			Kind:              ResourceKindV1(getU32V1(raw, at+8)),
			PrivacyClass:      PrivacyClassV1(getU32V1(raw, at+12)),
			Flags:             getU32V1(raw, at+16),
			BlobBytes:         getU64V1(raw, at+32),
			SourceRecordBytes: getU64V1(raw, at+112),
		}
		resource.BlobOffset, err = subtractBaseV1(
			getU64V1(raw, at+24),
			payloadBase,
			"resource payload offset",
		)
		if err != nil {
			return RasterPlanInputV1{}, err
		}
		resource.SourceRecordOffset, err = subtractBaseV1(
			getU64V1(raw, at+104),
			sourceBase,
			"resource source offset",
		)
		if err != nil {
			return RasterPlanInputV1{}, err
		}
		copy(resource.ContentDigest[:], raw[at+40:at+72])
		input.ResourceRefs[index] = resource
	}
	return input, nil
}

func PrepareCacheSnapshotV1(input CacheSnapshotInputV1) (*PreparedCacheSnapshotV1, error) {
	if input.Generation == 0 {
		return nil, invalidV1("cache snapshot generation", "is zero")
	}
	if input.DescriptorDigest != descriptorContractDigestV1 {
		return nil, invalidV1("cache snapshot descriptor digest", "does not match frozen TD-007")
	}
	if isZeroDigestV1(input.PrivacyDescriptorDigest) {
		return nil, invalidV1("cache snapshot privacy", "descriptor digest is zero")
	}
	if uint64(len(input.Entries)) > MaxCacheEntriesV1 {
		return nil, invalidV1(
			"cache snapshot entry count",
			"%d exceeds %d",
			len(input.Entries),
			MaxCacheEntriesV1,
		)
	}
	type preparedEntryV1 struct {
		input   CacheSnapshotEntryInputV1
		key     [32]byte
		content [32]byte
	}
	entries := make([]preparedEntryV1, len(input.Entries))
	var payloadBytes uint64
	var classBytes [4]uint64
	var classCounts [4]uint64
	for index, entry := range input.Entries {
		if entry.Class < CacheGlyphV1 || entry.Class > CacheDecodedImageV1 {
			return nil, invalidV1("cache class", "entry %d has unknown class", index)
		}
		if entry.SlotPlusOne == 0 || entry.SlotGeneration == 0 || entry.LastUsedGeneration == 0 ||
			entry.LastUsedGeneration > input.Generation {
			return nil, invalidV1(
				"cache slot generation",
				"entry %d has zero, future or ABA-prone identity",
				index,
			)
		}
		entryBytes := uint64(len(entry.Payload))
		if entryBytes == 0 || entryBytes > MaxCacheEntryBytesV1 ||
			entry.AccountedBytes < entryBytes {
			return nil, invalidV1(
				"cache accounted bytes",
				"entry %d payload/accounted bytes are invalid",
				index,
			)
		}
		if entry.PrivacyDescriptorDigest != input.PrivacyDescriptorDigest {
			return nil, invalidV1(
				"cache privacy",
				"entry %d does not bind the complete snapshot privacy descriptor",
				index,
			)
		}
		content := sha256.Sum256(entry.Payload)
		source := entry.SourceIdentityDigest
		if isZeroDigestV1(source) {
			source = content
		}
		if source != content {
			return nil, invalidV1(
				"cache source identity",
				"entry %d is not recoverable from its immutable wire content identity",
				index,
			)
		}
		entries[index] = preparedEntryV1{
			input:   entry,
			content: content,
			key:     cacheKeyDigestV1(entry.Class, content, entry.PrivacyDescriptorDigest),
		}
		var err error
		payloadBytes, err = checkedAddV1(payloadBytes, entryBytes)
		if err != nil {
			return nil, invalidV1("cache payload bytes", "%v", err)
		}
		classBytes[entry.Class], err = checkedAddV1(classBytes[entry.Class], entry.AccountedBytes)
		if err != nil {
			return nil, invalidV1("cache accounted bytes", "%v", err)
		}
		classCounts[entry.Class]++
	}
	if payloadBytes > CachePayloadMaximumBytesV1 {
		return nil, invalidV1(
			"cache payload bytes",
			"%d exceeds %d",
			payloadBytes,
			CachePayloadMaximumBytesV1,
		)
	}
	if err := validateCacheClassTotalsV1(classBytes, classCounts); err != nil {
		return nil, err
	}
	sort.Slice(entries, func(left, right int) bool {
		if entries[left].input.Class != entries[right].input.Class {
			return entries[left].input.Class < entries[right].input.Class
		}
		if comparison := bytes.Compare(entries[left].key[:], entries[right].key[:]); comparison != 0 {
			return comparison < 0
		}
		return entries[left].input.SlotPlusOne < entries[right].input.SlotPlusOne
	})
	for index := 1; index < len(entries); index++ {
		if entries[index-1].input.Class == entries[index].input.Class &&
			entries[index-1].key == entries[index].key &&
			entries[index-1].input.SlotPlusOne == entries[index].input.SlotPlusOne {
			return nil, invalidV1("cache entry order", "duplicate class/key/slot tuple")
		}
	}
	entryArrayBytes, err := checkedMulV1(uint64(len(entries)), CacheSnapshotEntryBytesV1)
	if err != nil {
		return nil, invalidV1("cache entry bytes", "%v", err)
	}
	payloadOffset, err := checkedAddV1(CacheSnapshotHeaderBytesV1, entryArrayBytes)
	if err != nil {
		return nil, invalidV1("cache payload offset", "%v", err)
	}
	payloadOffset, err = checkedAlignV1(payloadOffset, 16)
	if err != nil {
		return nil, invalidV1("cache payload offset", "%v", err)
	}
	total, err := checkedAddV1(payloadOffset, payloadBytes)
	if err != nil || total > CacheSnapshotMaximumBytesV1 {
		return nil, invalidV1(
			"cache snapshot total_bytes",
			"%d exceeds %d",
			total,
			CacheSnapshotMaximumBytesV1,
		)
	}
	raw := make([]byte, total)
	putU32V1(raw, 0, 1)
	putU32V1(raw, 4, CacheSnapshotHeaderBytesV1)
	putU64V1(raw, 8, total)
	putU64V1(raw, 16, input.Generation)
	putU32V1(raw, 24, uint32(len(entries)))
	putU64V1(raw, 32, CacheSnapshotHeaderBytesV1)
	putU64V1(raw, 40, payloadOffset)
	putU64V1(raw, 48, payloadBytes)
	copy(raw[96:128], descriptorContractDigestV1[:])
	payloadCursor := payloadOffset
	for index, entry := range entries {
		at := CacheSnapshotHeaderBytesV1 + index*CacheSnapshotEntryBytesV1
		putU32V1(raw, at, entry.input.SlotPlusOne)
		putU32V1(raw, at+4, uint32(entry.input.Class))
		putU64V1(raw, at+16, entry.input.SlotGeneration)
		putU64V1(raw, at+24, entry.input.LastUsedGeneration)
		putU64V1(raw, at+32, uint64(len(entry.input.Payload)))
		putU64V1(raw, at+40, entry.input.AccountedBytes)
		putU64V1(raw, at+48, payloadCursor)
		copy(raw[at+64:at+96], entry.key[:])
		copy(raw[at+96:at+128], entry.content[:])
		copy(raw[at+128:at+160], entry.input.PrivacyDescriptorDigest[:])
		copy(raw[payloadCursor:payloadCursor+uint64(len(entry.input.Payload))], entry.input.Payload)
		payloadCursor += uint64(len(entry.input.Payload))
	}
	writeCacheSnapshotDigestV1(raw)
	var digest [32]byte
	copy(digest[:], raw[64:96])
	return &PreparedCacheSnapshotV1{
		raw: raw, digest: digest, privacyDescriptor: input.PrivacyDescriptorDigest,
	}, nil
}

func ValidateCacheSnapshotV1(raw []byte) (*PreparedCacheSnapshotV1, error) {
	if len(raw) < CacheSnapshotHeaderBytesV1 || len(raw) > CacheSnapshotMaximumBytesV1 {
		return nil, invalidV1("cache snapshot total_bytes", "%d is outside the contract", len(raw))
	}
	if getU32V1(raw, 0) != 1 || getU32V1(raw, 4) != CacheSnapshotHeaderBytesV1 ||
		getU64V1(raw, 8) != uint64(len(raw)) ||
		getU64V1(raw, 16) == 0 ||
		getU32V1(raw, 28) != 0 ||
		getU64V1(raw, 56) != 0 {
		return nil, invalidV1(
			"cache snapshot header",
			"version, bytes, generation, flags or reserved fields are invalid",
		)
	}
	entryCount := getU32V1(raw, 24)
	if uint64(entryCount) > MaxCacheEntriesV1 || getU64V1(raw, 32) != CacheSnapshotHeaderBytesV1 {
		return nil, invalidV1(
			"cache snapshot entry count",
			"%d or entries_offset is invalid",
			entryCount,
		)
	}
	entryBytes, err := checkedMulV1(uint64(entryCount), CacheSnapshotEntryBytesV1)
	if err != nil {
		return nil, invalidV1("cache entry bytes", "%v", err)
	}
	wantPayloadOffset, err := checkedAddV1(CacheSnapshotHeaderBytesV1, entryBytes)
	if err != nil {
		return nil, invalidV1("cache payload offset", "%v", err)
	}
	wantPayloadOffset, _ = checkedAlignV1(wantPayloadOffset, 16)
	payloadOffset, payloadBytes := getU64V1(raw, 40), getU64V1(raw, 48)
	if payloadOffset != wantPayloadOffset || payloadBytes > CachePayloadMaximumBytesV1 ||
		payloadOffset+payloadBytes != uint64(len(raw)) {
		return nil, invalidV1(
			"cache payload offset",
			"offset, bytes or total accounting is noncanonical",
		)
	}
	if !bytes.Equal(raw[96:128], descriptorContractDigestV1[:]) {
		return nil, invalidV1("cache snapshot descriptor digest", "does not match frozen TD-007")
	}
	wantDigest := digestWithZeroRangeV1(raw, 64, 32)
	if !bytes.Equal(raw[64:96], wantDigest[:]) {
		return nil, invalidV1("cache snapshot digest", "self-zero digest mismatch")
	}
	var previousClass CacheClassV1
	var previousKey [32]byte
	var previousSlot uint32
	var commonPrivacy [32]byte
	payloadCursor := payloadOffset
	var classTotals [4]uint64
	var classCounts [4]uint64
	for index := uint32(0); index < entryCount; index++ {
		at := CacheSnapshotHeaderBytesV1 + int(index)*CacheSnapshotEntryBytesV1
		slot := getU32V1(raw, at)
		class := CacheClassV1(getU32V1(raw, at+4))
		if slot == 0 || class < CacheGlyphV1 || class > CacheDecodedImageV1 ||
			getU32V1(raw, at+8) != 0 ||
			getU32V1(raw, at+12) != 0 ||
			getU64V1(raw, at+56) != 0 {
			return nil, invalidV1(
				"cache slot generation",
				"entry %d has invalid identity, class, flags or reserved fields",
				index,
			)
		}
		slotGeneration, lastUsed := getU64V1(raw, at+16), getU64V1(raw, at+24)
		entryPayloadBytes, accounted := getU64V1(raw, at+32), getU64V1(raw, at+40)
		if slotGeneration == 0 || lastUsed == 0 || lastUsed > getU64V1(raw, 16) {
			return nil, invalidV1(
				"cache slot generation",
				"entry %d is zero, future or ABA-prone",
				index,
			)
		}
		if entryPayloadBytes == 0 || entryPayloadBytes > MaxCacheEntryBytesV1 ||
			accounted < entryPayloadBytes {
			return nil, invalidV1(
				"cache accounted bytes",
				"entry %d payload/accounted bytes are invalid",
				index,
			)
		}
		if getU64V1(raw, at+48) != payloadCursor ||
			!relativeRangeInsideV1(payloadCursor, entryPayloadBytes, uint64(len(raw))) {
			return nil, invalidV1(
				"cache payload offset",
				"entry %d is gapped or outside payload",
				index,
			)
		}
		var key, content, privacy [32]byte
		copy(key[:], raw[at+64:at+96])
		copy(content[:], raw[at+96:at+128])
		copy(privacy[:], raw[at+128:at+160])
		if isZeroDigestV1(privacy) || (index > 0 && privacy != commonPrivacy) {
			return nil, invalidV1(
				"cache privacy",
				"entry %d does not bind the complete common descriptor",
				index,
			)
		}
		commonPrivacy = privacy
		payload := raw[payloadCursor : payloadCursor+entryPayloadBytes]
		if digest := sha256.Sum256(payload); digest != content {
			return nil, invalidV1("cache content digest", "entry %d payload mismatch", index)
		}
		if wantKey := cacheKeyDigestV1(class, content, privacy); key != wantKey {
			return nil, invalidV1("cache privacy-bound key digest", "entry %d key mismatch", index)
		}
		if index > 0 {
			ordered := previousClass < class ||
				previousClass == class &&
					(bytes.Compare(previousKey[:], key[:]) < 0 || previousKey == key && previousSlot < slot)
			if !ordered {
				return nil, invalidV1(
					"cache entry order",
					"entries are not unique sorted class/key/slot tuples",
				)
			}
		}
		previousClass, previousKey, previousSlot = class, key, slot
		var addErr error
		classTotals[class], addErr = checkedAddV1(classTotals[class], accounted)
		if addErr != nil {
			return nil, invalidV1("cache accounted bytes", "%v", addErr)
		}
		classCounts[class]++
		payloadCursor += entryPayloadBytes
	}
	if payloadCursor != uint64(len(raw)) {
		return nil, invalidV1("cache payload offset", "payload has trailing bytes")
	}
	if err := validateCacheClassTotalsV1(classTotals, classCounts); err != nil {
		return nil, err
	}
	clone := append([]byte(nil), raw...)
	var digest [32]byte
	copy(digest[:], clone[64:96])
	return &PreparedCacheSnapshotV1{
		raw: clone, digest: digest, privacyDescriptor: commonPrivacy,
	}, nil
}

func validateCacheClassTotalsV1(classBytes, classCounts [4]uint64) error {
	limits := [...]struct{ bytes, count uint64 }{
		{},
		{MaxGlyphCacheBytesV1, MaxGlyphCacheEntriesV1},
		{MaxGeometryBytesV1, MaxGeometryEntriesV1},
		{MaxImageCacheBytesV1, MaxImageCacheEntriesV1},
	}
	var totalBytes, totalCount uint64
	for class := 1; class <= 3; class++ {
		if classBytes[class] > limits[class].bytes || classCounts[class] > limits[class].count {
			return invalidV1(
				"cache class capacity",
				"class %d uses %d/%d bytes or %d/%d entries",
				class,
				classBytes[class],
				limits[class].bytes,
				classCounts[class],
				limits[class].count,
			)
		}
		var err error
		totalBytes, err = checkedAddV1(totalBytes, classBytes[class])
		if err != nil {
			return invalidV1("cache aggregate capacity", "%v", err)
		}
		totalCount, err = checkedAddV1(totalCount, classCounts[class])
		if err != nil {
			return invalidV1("cache aggregate capacity", "%v", err)
		}
	}
	if totalBytes > CachePayloadMaximumBytesV1 || totalCount > MaxCacheEntriesV1 {
		return invalidV1(
			"cache aggregate capacity",
			"%d bytes or %d entries exceeds the fixed cap",
			totalBytes,
			totalCount,
		)
	}
	return nil
}

func writePlanDigestV1(raw []byte) {
	if len(raw) < 208 {
		return
	}
	for index := 176; index < 208; index++ {
		raw[index] = 0
	}
	digest := sha256.Sum256(raw)
	copy(raw[176:208], digest[:])
}

func writeCacheSnapshotDigestV1(raw []byte) {
	if len(raw) < 96 {
		return
	}
	for index := 64; index < 96; index++ {
		raw[index] = 0
	}
	digest := sha256.Sum256(raw)
	copy(raw[64:96], digest[:])
}

func digestWithZeroRangeV1(raw []byte, offset, count int) [32]byte {
	hash := sha256.New()
	hash.Write(raw[:offset])
	var zeros [32]byte
	remaining := count
	for remaining > 0 {
		chunk := remaining
		if chunk > len(zeros) {
			chunk = len(zeros)
		}
		hash.Write(zeros[:chunk])
		remaining -= chunk
	}
	hash.Write(raw[offset+count:])
	return sumHashV1(hash)
}

func checkedAddV1(left, right uint64) (uint64, error) {
	if right > math.MaxUint64-left {
		return 0, fmt.Errorf("u64 addition overflow")
	}
	return left + right, nil
}

func checkedMulV1(left, right uint64) (uint64, error) {
	if left != 0 && right > math.MaxUint64/left {
		return 0, fmt.Errorf("u64 multiplication overflow")
	}
	return left * right, nil
}

func checkedAlignV1(value, alignment uint64) (uint64, error) {
	if alignment == 0 || alignment&(alignment-1) != 0 {
		return 0, fmt.Errorf("alignment is not a power of two")
	}
	added, err := checkedAddV1(value, alignment-1)
	if err != nil {
		return 0, err
	}
	return added &^ (alignment - 1), nil
}

func checkCountLimitV1(field string, value, limit uint64) error {
	if value > limit {
		return invalidV1(field, "%d exceeds %d", value, limit)
	}
	return nil
}

func invalidV1(field, format string, arguments ...any) error {
	return &ValidationErrorV1{Field: field, Detail: fmt.Sprintf(format, arguments...)}
}

func mustParseDigestConstantV1(value string) [32]byte {
	digest, err := ParseDigestV1(value)
	if err != nil {
		panic(err)
	}
	return digest
}

func isZeroDigestV1(digest [32]byte) bool { return digest == [32]byte{} }

func isZeroBytesV1(raw []byte) bool { return zeroBytesV1(raw) }

func zeroBytesV1(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func putU32V1(raw []byte, offset int, value uint32) {
	binary.LittleEndian.PutUint32(raw[offset:offset+4], value)
}

func putU64V1(raw []byte, offset int, value uint64) {
	binary.LittleEndian.PutUint64(raw[offset:offset+8], value)
}

func getU32V1(raw []byte, offset int) uint32 {
	return binary.LittleEndian.Uint32(raw[offset : offset+4])
}

func getU64V1(raw []byte, offset int) uint64 {
	return binary.LittleEndian.Uint64(raw[offset : offset+8])
}

func hashU32V1(target hash.Hash, value uint32) {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	target.Write(raw[:])
}

func hashU64V1(target hash.Hash, value uint64) {
	var raw [8]byte
	binary.LittleEndian.PutUint64(raw[:], value)
	target.Write(raw[:])
}

func sumHashV1(target hash.Hash) [32]byte {
	var result [32]byte
	copy(result[:], target.Sum(nil))
	return result
}

func validPassKindV1(
	kind PassKindV1,
) bool {
	return kind >= PassRasterV1 && kind <= PassCompositeV1
}

func entryForPassV1(kind PassKindV1) uint32 { return uint32(kind) }

func nodeKindForPassV1(kind PassKindV1) NodeKindV1 { return NodeKindV1(kind) }

func validPrivacyClassV1(class PrivacyClassV1) bool { return class <= PrivacyCredentialV1 }

func validSourceOpcodeV1(opcode uint32) bool {
	if opcode < 1 || opcode > 20 {
		return false
	}
	return opcode != 10 && opcode != 11 && opcode != 18
}

func isPowerOfTwoV1(value uint32) bool { return value != 0 && value&(value-1) == 0 }

func isLaneTransientV1(space SpanSpaceV1) bool {
	return space == SpanLaneScratchV1 || space == SpanLaneOutputV1
}

func rangeInsideV1(
	first, count, total uint32,
) bool {
	return first <= total && count <= total-first
}

func relativeRangeInsideV1(offset, count, total uint64) bool {
	return offset <= total && count <= total-offset
}

func edgeLessV1(left, right EdgeInputV1) bool {
	if left.ToPass != right.ToPass {
		return left.ToPass < right.ToPass
	}
	if left.FromPass != right.FromPass {
		return left.FromPass < right.FromPass
	}
	return left.Kind < right.Kind
}

func batchForCommitV1(batches []BatchInputV1, commit uint32) int {
	for index, batch := range batches {
		if commit >= batch.FirstCommit && commit-batch.FirstCommit < batch.CommitCount {
			return index
		}
	}
	return -1
}

func subtractBaseV1(value, base uint64, field string) (uint64, error) {
	if value < base {
		return 0, invalidV1(field, "%d precedes base %d", value, base)
	}
	return value - base, nil
}

func minU32V1(left, right uint32) uint32 {
	if left < right {
		return left
	}
	return right
}
