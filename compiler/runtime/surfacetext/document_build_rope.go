package surfacetext

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
)

func (document *DocumentV1) buildRopeV1(
	content []byte,
	atoms []textAtomV1,
	ranges []TextLeafRangeV1,
	metrics TextMetricsV1,
	nodeCount uint32,
	edgeCount uint32,
	reservationID uint64,
	semanticContext textSemanticReservationContextV1,
) (textRopeV1, error) {
	root := textRopeV1{
		metrics: metrics, leafCount: uint32(len(ranges)), nodeCount: nodeCount,
		edgeCount: edgeCount,
	}
	root.charge, _, _ = textRopeChargeV1(ranges, false)
	root.digest = TextDocumentContentDigestV1(
		document.config.Flags, TextProfileDigestV1(),
		document.identity.PrivacyDescriptorDigest, content,
	)
	var semantic *textSemanticReservationV1
	var err error
	rollback := func(cause error) (textRopeV1, error) {
		if semantic != nil {
			cause = errors.Join(
				cause, document.cancelTextSemanticReservationV1(semantic),
			)
		}
		return textRopeV1{}, errors.Join(
			cause, document.scrubDropAllocationsV1(root.allocations),
		)
	}
	cursor := document.nextRecordSlot
	level := make([]textBuiltNodeV1, 0, len(ranges))
	payloadCursor := 0
	atomCursor := 0
	for _, leafRange := range ranges {
		chunk, err := document.allocateV1(
			TextChunkBytesV1, 64, TextChargeLiveTextV1, reservationID,
		)
		if err != nil {
			return rollback(err)
		}
		chunk.kind = textAllocationChunkV1
		root.allocations = append(root.allocations, chunk)
		chunkHandle, err := nextTextRecordHandleV1(&cursor)
		if err != nil {
			return rollback(err)
		}
		chunk.recordSlot = uint32(chunkHandle)
		leafAllocation, err := document.allocateV1(
			TextRopeNodeBytesV1, 64, TextChargeRopeControlV1, reservationID,
		)
		if err != nil {
			return rollback(err)
		}
		leafAllocation.kind = textAllocationNodeV1
		root.allocations = append(root.allocations, leafAllocation)
		leafHandle, err := nextTextRecordHandleV1(&cursor)
		if err != nil {
			return rollback(err)
		}
		leafAllocation.recordSlot = uint32(leafHandle)
		if leafRange.StartAtom != atomCursor ||
			leafRange.EndAtom < leafRange.StartAtom ||
			leafRange.EndAtom > len(atoms) ||
			int(leafRange.Bytes) > len(content)-payloadCursor {
			return rollback(ErrTextInternalInvariantV1)
		}
		startByte := payloadCursor
		endByte := startByte + int(leafRange.Bytes)
		payloadCursor = endByte
		atomCursor = leafRange.EndAtom
		payload := content[startByte:endByte]
		payloadDigest := sha256.Sum256(payload)
		if err = document.writeChunkRecordV1(
			chunk, chunkHandle, leafRange.Bytes, payloadDigest, payload,
		); err != nil {
			return rollback(err)
		}
		leafMetrics := textLeafMetricsV1(payload, leafRange.EndAtom-leafRange.StartAtom)
		if leafMetrics.UTF8Bytes != uint64(leafRange.Bytes) ||
			leafMetrics.Graphemes != uint64(leafRange.EndAtom-leafRange.StartAtom) {
			return rollback(ErrTextInternalInvariantV1)
		}
		firstParagraphBytes, lastParagraphBytes := textParagraphEdgeBytesV1(payload)
		node := textBuiltNodeV1{
			allocation: leafAllocation, handle: leafHandle, height: 0,
			metrics: leafMetrics, digest: payloadDigest,
			chunkHandle: chunkHandle, usedBytes: leafRange.Bytes,
			chunkAllocation: chunk, root: len(ranges) == 1,
			firstParagraphBytes: firstParagraphBytes,
			lastParagraphBytes:  lastParagraphBytes,
		}
		if err = document.writeNodeRecordV1(node, len(ranges) == 1, nil); err != nil {
			return rollback(err)
		}
		atomLengths, err := textAtomLengthsV1(atoms[leafRange.StartAtom:leafRange.EndAtom])
		if err != nil {
			return rollback(err)
		}
		level = append(level, node)
		root.leaves = append(root.leaves, textLeafV1{
			allocation: chunk, nodeAllocation: leafAllocation,
			chunkHandle: chunkHandle, nodeHandle: leafHandle, used: leafRange.Bytes,
			metrics: leafMetrics, digest: payloadDigest,
			firstParagraphBytes: firstParagraphBytes,
			lastParagraphBytes:  lastParagraphBytes,
			atomLengths:         atomLengths,
		})
	}
	if payloadCursor != len(content) || atomCursor != len(atoms) {
		return rollback(ErrTextInternalInvariantV1)
	}
	for len(level) > 1 {
		groupSizes, err := textNodeGroupSizesV1(len(level))
		if err != nil {
			return rollback(err)
		}
		nextLevel := make([]textBuiltNodeV1, 0, len(groupSizes))
		childStart := 0
		for groupIndex, groupSize := range groupSizes {
			children := append([]textBuiltNodeV1(nil), level[childStart:childStart+groupSize]...)
			childStart += groupSize
			allocation, allocateErr := document.allocateV1(
				TextRopeNodeBytesV1, 64, TextChargeRopeControlV1, reservationID,
			)
			if allocateErr != nil {
				return rollback(allocateErr)
			}
			allocation.kind = textAllocationNodeV1
			root.allocations = append(root.allocations, allocation)
			handle, handleErr := nextTextRecordHandleV1(&cursor)
			if handleErr != nil {
				return rollback(handleErr)
			}
			allocation.recordSlot = uint32(handle)
			edges := make([]textAllocationV1, len(children))
			for index := range children {
				edgeHandle, edgeHandleErr := nextTextRecordHandleV1(&cursor)
				if edgeHandleErr != nil {
					return rollback(edgeHandleErr)
				}
				edge, edgeErr := document.allocateV1(
					TextRopeEdgeBytesV1, 64, TextChargeRopeControlV1, reservationID,
				)
				if edgeErr != nil {
					return rollback(edgeErr)
				}
				edge.kind = textAllocationEdgeV1
				edge.recordSlot = uint32(edgeHandle)
				edges[index] = edge
				root.allocations = append(root.allocations, edge)
			}
			node := buildTextInternalNodeV1(allocation, handle, children)
			isRoot := len(groupSizes) == 1
			node.edges = append([]textAllocationV1(nil), edges...)
			node.root = isRoot
			if err = document.writeNodeRecordV1(node, isRoot, edges); err != nil {
				return rollback(err)
			}
			if err = document.writeEdgeRecordsV1(node, children, edges); err != nil {
				return rollback(err)
			}
			nextLevel = append(nextLevel, node)
			_ = groupIndex
		}
		level = nextLevel
	}
	if len(level) != 1 || level[0].metrics != metrics {
		return rollback(ErrTextInternalInvariantV1)
	}
	semantic, err = document.buildTextSemanticReservationV1(
		&cursor, reservationID, semanticContext,
	)
	if err != nil {
		return rollback(err)
	}
	root.allocations = append(root.allocations, semantic.allocation)
	root.semantic = semantic
	published, err := document.allocateV1(
		TextPublishedGenerationBytesV1, 64, TextChargeRopeControlV1, reservationID,
	)
	if err != nil {
		return rollback(err)
	}
	published.kind = textAllocationPublishedV1
	root.allocations = append(root.allocations, published)
	root.published = published
	readers, err := document.allocateV1(
		TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1,
		64,
		TextChargeRopeControlV1,
		reservationID,
	)
	if err != nil {
		return rollback(err)
	}
	readers.kind = textAllocationReaderRegistryV1
	root.allocations = append(root.allocations, readers)
	root.readers = readers
	root.rootHandle = level[0].handle
	tree := level[0]
	root.tree = &tree
	root.nextSlot = cursor
	root.newAllocations = append([]textAllocationV1(nil), root.allocations...)
	root.reclaimOrder = reverseTextAllocationsV1(root.allocations)
	return root, nil
}

func reverseTextAllocationsV1(allocations []textAllocationV1) []textAllocationV1 {
	result := make([]textAllocationV1, len(allocations))
	for index := range allocations {
		result[len(allocations)-1-index] = allocations[index]
	}
	return result
}

type textBuiltNodeV1 struct {
	allocation          textAllocationV1
	handle              uint64
	height              uint16
	metrics             TextMetricsV1
	digest              [32]byte
	chunkHandle         uint64
	usedBytes           uint32
	children            []textBuiltNodeV1
	edges               []textAllocationV1
	chunkAllocation     textAllocationV1
	root                bool
	firstParagraphBytes uint64
	lastParagraphBytes  uint64
}

func nextTextRecordHandleV1(cursor *uint32) (uint64, error) {
	if cursor == nil || *cursor == 0 || *cursor == math.MaxUint32 {
		return 0, ErrTextGenerationLimitV1
	}
	handle := uint64(1)<<32 | uint64(*cursor)
	*cursor++
	return handle, nil
}

func textNodeGroupSizesV1(children int) ([]int, error) {
	if children < 2 {
		return nil, ErrTextRopeLimitV1
	}
	if children <= 16 {
		return []int{children}, nil
	}
	parentCount := (children + 15) / 16
	base := children / parentCount
	remainder := children % parentCount
	if base < 8 || base > 16 {
		return nil, ErrTextRopeLimitV1
	}
	result := make([]int, parentCount)
	for index := range result {
		result[index] = base
		if index >= parentCount-remainder {
			result[index]++
		}
		if result[index] < 8 || result[index] > 16 {
			return nil, ErrTextRopeLimitV1
		}
	}
	return result, nil
}

func textLeafMetricsV1(payload []byte, graphemes int) TextMetricsV1 {
	atoms, metrics, err := segmentTextV1(payload)
	if err != nil || len(atoms) != graphemes {
		return TextMetricsV1{}
	}
	return metrics
}

func textParagraphEdgeBytesV1(payload []byte) (uint64, uint64) {
	first := len(payload)
	last := 0
	seen := false
	for index, value := range payload {
		if value != '\n' {
			continue
		}
		if !seen {
			first = index + 1
			seen = true
		}
		last = index + 1
	}
	if !seen {
		return uint64(len(payload)), uint64(len(payload))
	}
	return uint64(first), uint64(len(payload) - last)
}

func buildTextInternalNodeV1(
	allocation textAllocationV1,
	handle uint64,
	children []textBuiltNodeV1,
) textBuiltNodeV1 {
	node := textBuiltNodeV1{
		allocation: allocation, handle: handle, height: children[0].height + 1,
		children: append([]textBuiltNodeV1(nil), children...),
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte("tetra.text.rope-node.v1\x00"))
	var scalar [8]byte
	for index, child := range children {
		if index == 0 {
			node.firstParagraphBytes = child.firstParagraphBytes
			node.lastParagraphBytes = child.lastParagraphBytes
			node.metrics.MaxParagraphUTF8Bytes = child.metrics.MaxParagraphUTF8Bytes
		} else {
			crossParagraphBytes := node.lastParagraphBytes + child.firstParagraphBytes
			if crossParagraphBytes > node.metrics.MaxParagraphUTF8Bytes {
				node.metrics.MaxParagraphUTF8Bytes = crossParagraphBytes
			}
			if child.metrics.MaxParagraphUTF8Bytes > node.metrics.MaxParagraphUTF8Bytes {
				node.metrics.MaxParagraphUTF8Bytes = child.metrics.MaxParagraphUTF8Bytes
			}
			if node.metrics.HardLines == 0 {
				node.firstParagraphBytes += child.firstParagraphBytes
			}
			if child.metrics.HardLines == 0 {
				node.lastParagraphBytes += child.lastParagraphBytes
			} else {
				node.lastParagraphBytes = child.lastParagraphBytes
			}
		}
		node.metrics.UTF8Bytes += child.metrics.UTF8Bytes
		node.metrics.Scalars += child.metrics.Scalars
		node.metrics.Graphemes += child.metrics.Graphemes
		node.metrics.HardLines += child.metrics.HardLines
		if child.metrics.MaxGraphemeUTF8Bytes > node.metrics.MaxGraphemeUTF8Bytes {
			node.metrics.MaxGraphemeUTF8Bytes = child.metrics.MaxGraphemeUTF8Bytes
		}
		binary.LittleEndian.PutUint64(scalar[:], child.handle)
		_, _ = hash.Write(scalar[:])
		_, _ = hash.Write(child.digest[:])
	}
	node.metrics.Paragraphs = node.metrics.HardLines + 1
	copy(node.digest[:], hash.Sum(nil))
	return node
}

func (document *DocumentV1) writeChunkRecordV1(
	allocation textAllocationV1,
	handle uint64,
	used uint32,
	payloadDigest [32]byte,
	payload []byte,
) error {
	return document.withAllocationBytesV1(allocation, func(block []byte) error {
		if len(block) != int(TextChunkBytesV1) || len(payload) != int(used) ||
			len(payload) > TextLeafPayloadBytesV1 {
			return ErrTextInternalInvariantV1
		}
		for index := range block {
			block[index] = 0
		}
		binary.LittleEndian.PutUint32(block[0:4], 1)
		binary.LittleEndian.PutUint32(block[4:8], uint32(TextChunkBytesV1))
		binary.LittleEndian.PutUint64(block[8:16], handle)
		binary.LittleEndian.PutUint64(block[16:24], handle>>32)
		binary.LittleEndian.PutUint32(block[24:28], used)
		binary.LittleEndian.PutUint32(block[28:32], 1)
		copy(block[48:80], document.identity.PrivacyDescriptorDigest[:])
		copy(block[80:112], payloadDigest[:])
		copy(block[textChunkPayloadOffsetV1:textChunkPayloadOffsetV1+len(payload)], payload)
		return nil
	})
}

func (document *DocumentV1) writeNodeRecordV1(
	node textBuiltNodeV1,
	root bool,
	edges []textAllocationV1,
) error {
	return document.withAllocationBytesV1(node.allocation, func(block []byte) error {
		if len(block) != int(TextRopeNodeBytesV1) {
			return ErrTextInternalInvariantV1
		}
		for index := range block {
			block[index] = 0
		}
		binary.LittleEndian.PutUint32(block[0:4], 1)
		binary.LittleEndian.PutUint32(block[4:8], uint32(TextRopeNodeBytesV1))
		binary.LittleEndian.PutUint64(block[8:16], node.handle)
		binary.LittleEndian.PutUint64(block[16:24], node.handle>>32)
		kind := uint32(1)
		if node.height == 0 {
			kind = 2
		}
		binary.LittleEndian.PutUint32(block[24:28], kind)
		binary.LittleEndian.PutUint32(block[28:32], uint32(len(node.children)))
		if len(edges) != 0 {
			if edges[0].recordSlot == 0 {
				return ErrTextInternalInvariantV1
			}
			binary.LittleEndian.PutUint32(block[32:36], edges[0].recordSlot)
		}
		binary.LittleEndian.PutUint16(block[36:38], node.height)
		if root {
			binary.LittleEndian.PutUint16(block[38:40], 1)
		}
		binary.LittleEndian.PutUint64(block[40:48], node.chunkHandle)
		binary.LittleEndian.PutUint32(block[48:52], node.usedBytes)
		binary.LittleEndian.PutUint32(block[52:56], uint32(node.metrics.Paragraphs))
		binary.LittleEndian.PutUint64(block[56:64], node.metrics.UTF8Bytes)
		binary.LittleEndian.PutUint64(block[64:72], node.metrics.Scalars)
		binary.LittleEndian.PutUint64(block[72:80], node.metrics.Graphemes)
		binary.LittleEndian.PutUint64(block[80:88], node.metrics.HardLines)
		binary.LittleEndian.PutUint32(block[88:92], uint32(node.metrics.MaxParagraphUTF8Bytes))
		copy(block[96:128], node.digest[:])
		return nil
	})
}

func (document *DocumentV1) writeEdgeRecordsV1(
	parent textBuiltNodeV1,
	children []textBuiltNodeV1,
	edges []textAllocationV1,
) error {
	if len(children) != len(edges) {
		return ErrTextInternalInvariantV1
	}
	var prefix TextMetricsV1
	for index, child := range children {
		edge := edges[index]
		if edge.recordSlot == 0 ||
			(index > 0 && edge.recordSlot != edges[index-1].recordSlot+1) {
			return ErrTextInternalInvariantV1
		}
		err := document.withAllocationBytesV1(edge, func(block []byte) error {
			if len(block) != int(TextRopeEdgeBytesV1) {
				return ErrTextInternalInvariantV1
			}
			for offset := range block {
				block[offset] = 0
			}
			binary.LittleEndian.PutUint64(block[0:8], parent.handle)
			binary.LittleEndian.PutUint64(block[8:16], child.handle)
			binary.LittleEndian.PutUint64(block[16:24], prefix.UTF8Bytes)
			binary.LittleEndian.PutUint64(block[24:32], prefix.Scalars)
			binary.LittleEndian.PutUint64(block[32:40], prefix.Graphemes)
			binary.LittleEndian.PutUint64(block[40:48], prefix.HardLines)
			binary.LittleEndian.PutUint32(block[48:52], uint32(index))
			binary.LittleEndian.PutUint64(block[56:64], child.handle>>32)
			return nil
		})
		if err != nil {
			return err
		}
		prefix.UTF8Bytes += child.metrics.UTF8Bytes
		prefix.Scalars += child.metrics.Scalars
		prefix.Graphemes += child.metrics.Graphemes
		prefix.HardLines += child.metrics.HardLines
	}
	return nil
}

func (document *DocumentV1) allocateV1(
	requested uint64,
	alignment uint64,
	class TextChargeClassV1,
	reservationID uint64,
) (textAllocationV1, error) {
	chargeBytes := textMemoryChargeBytesV1(requested)
	if reservationID == 0 || chargeBytes == math.MaxUint64 {
		return textAllocationV1{}, ErrTextInternalInvariantV1
	}
	identity := document.identity
	pointer, token, usable, err := document.memory.AllocateSurfaceTextV1(
		identity.Ordinal, identity.OwnerHandle, identity.OwnerGeneration,
		identity.RootGeneration, identity.PrivacyDescriptorDigest,
		requested, alignment,
	)
	if err != nil {
		return textAllocationV1{}, err
	}
	if pointer == 0 || token == 0 || usable < requested || pointer%alignment != 0 {
		return textAllocationV1{}, ErrTextMemoryPairV1
	}
	allocation := textAllocationV1{
		pointer: pointer, token: token, requested: requested, usable: usable, class: class,
		chargeBytes: chargeBytes, reservationID: reservationID,
	}
	if err := document.verifyMemoryConservationV1(); err != nil {
		return textAllocationV1{}, errors.Join(err, document.scrubDropV1(allocation))
	}
	return allocation, nil
}

func (document *DocumentV1) withAllocationBytesV1(
	allocation textAllocationV1,
	use func([]byte) error,
) error {
	if allocation.pointer == 0 || allocation.token == 0 || allocation.requested == 0 || use == nil {
		return ErrTextMemoryPairV1
	}
	identity := document.identity
	return document.memory.WithSurfaceTextBytesV1(
		identity.Ordinal, identity.OwnerHandle, identity.OwnerGeneration,
		identity.RootGeneration, identity.PrivacyDescriptorDigest,
		allocation.pointer, allocation.token, allocation.requested, use,
	)
}

func (document *DocumentV1) verifyMemoryConservationV1() error {
	identity := document.identity
	live, err := document.memory.SurfaceTextLiveLogicalBytesV1(
		identity.Ordinal, identity.OwnerHandle, identity.OwnerGeneration,
		identity.RootGeneration, identity.PrivacyDescriptorDigest,
	)
	if err != nil {
		return err
	}
	snapshot := document.governor.SnapshotV1()
	if live > snapshot.Domains[identity.Ordinal].DomainBytes {
		return ErrTextMemoryDivergenceV1
	}
	return nil
}

func (document *DocumentV1) scrubDropV1(allocation textAllocationV1) error {
	if allocation.pointer == 0 && allocation.token == 0 {
		return nil
	}
	if err := document.withAllocationBytesV1(allocation, func(block []byte) error {
		if uint64(len(block)) != allocation.requested {
			return ErrTextMemoryScrubV1
		}
		for index := range block {
			block[index] = 0
		}
		return nil
	}); err != nil {
		return err
	}
	identity := document.identity
	if err := document.memory.DropSurfaceTextV1(
		identity.Ordinal, identity.OwnerHandle, identity.OwnerGeneration,
		identity.RootGeneration, identity.PrivacyDescriptorDigest,
		allocation.pointer, allocation.token, allocation.requested,
	); err != nil {
		return err
	}
	return document.verifyMemoryConservationV1()
}

func (document *DocumentV1) scrubDropAllocationsV1(allocations []textAllocationV1) error {
	var result error
	for index := len(allocations) - 1; index >= 0; index-- {
		if err := document.scrubDropV1(allocations[index]); err != nil {
			result = errors.Join(result, err)
		}
	}
	return result
}

func (document *DocumentV1) scrubDropRopeV1(root textRopeV1) error {
	allocations := root.newAllocations
	if len(allocations) == 0 {
		allocations = root.allocations
	}
	return document.scrubDropAllocationsV1(allocations)
}

func (document *DocumentV1) rollbackUnpublishedV1(
	reservation TextReservationV1,
	allocations []textAllocationV1,
	semantic *textSemanticReservationV1,
	registered bool,
	root textRopeV1,
) error {
	if document == nil || reservation.ID == 0 {
		return ErrTextInternalInvariantV1
	}
	var rollbackErr error
	if semantic != nil {
		rollbackErr = errors.Join(
			rollbackErr, document.cancelTextSemanticReservationV1(semantic),
		)
	}
	if registered {
		rollbackErr = errors.Join(
			rollbackErr, document.unregisterStagedRootAllocationsV1(root),
		)
	}
	rollbackErr = errors.Join(
		rollbackErr, document.scrubDropAllocationsV1(allocations),
	)
	if rollbackErr != nil {
		return rollbackErr
	}
	if status := document.governor.ReleaseV1(reservation); status != TextStatusOKV1 {
		return ErrTextInternalInvariantV1
	}
	return nil
}

func (document *DocumentV1) rollbackUnpublishedStatusLockedV1(
	reservation TextReservationV1,
	allocations []textAllocationV1,
	semantic *textSemanticReservationV1,
	registered bool,
	root textRopeV1,
	cause error,
	fallback TextStatusV1,
) TextStatusV1 {
	if rollbackErr := document.rollbackUnpublishedV1(
		reservation, allocations, semantic, registered, root,
	); rollbackErr != nil {
		document.failStopLockedV1()
		return TextStatusCorruptV1
	}
	if cause != nil {
		status := document.statusFromMutationErrorLockedV1(cause)
		if status == TextStatusCorruptV1 {
			document.failStopLockedV1()
		}
		return status
	}
	return fallback
}

func (document *DocumentV1) registerRootAllocationsV1(root textRopeV1) error {
	if document == nil || len(root.allocations) == 0 {
		return ErrTextInternalInvariantV1
	}
	seen := make(map[uint64]struct{}, len(root.allocations))
	for _, allocation := range root.allocations {
		if allocation.token == 0 || allocation.pointer == 0 || allocation.chargeBytes == 0 ||
			allocation.reservationID == 0 || allocation.class < TextChargeLiveTextV1 ||
			allocation.class > TextChargeTransactionScratchV1 {
			return ErrTextInternalInvariantV1
		}
		if _, duplicate := seen[allocation.token]; duplicate {
			return ErrTextInternalInvariantV1
		}
		seen[allocation.token] = struct{}{}
		if document.allocationRefs[allocation.token] == math.MaxUint32 {
			return ErrTextGenerationLimitV1
		}
	}
	for _, allocation := range root.allocations {
		document.allocationRefs[allocation.token]++
	}
	return nil
}

func (document *DocumentV1) unregisterStagedRootAllocationsV1(root textRopeV1) error {
	if document == nil || len(root.allocations) == 0 {
		return ErrTextInternalInvariantV1
	}
	seen := make(map[uint64]struct{}, len(root.allocations))
	for _, allocation := range root.allocations {
		if _, duplicate := seen[allocation.token]; duplicate {
			return ErrTextInternalInvariantV1
		}
		seen[allocation.token] = struct{}{}
		refs, ok := document.allocationRefs[allocation.token]
		if !ok || refs == 0 {
			return ErrTextInternalInvariantV1
		}
	}
	for _, allocation := range root.allocations {
		refs := document.allocationRefs[allocation.token]
		if refs == 1 {
			delete(document.allocationRefs, allocation.token)
		} else {
			document.allocationRefs[allocation.token] = refs - 1
		}
	}
	return nil
}

func (document *DocumentV1) releaseCommittedRopeV1(root textRopeV1) error {
	if document == nil || len(root.allocations) == 0 {
		return ErrTextInternalInvariantV1
	}
	if root.semantic == nil {
		return ErrTextInternalInvariantV1
	}
	if root.semantic.state != textSemanticRetiredStateV1 {
		if err := document.retireTextSemanticReservationV1(root.semantic); err != nil {
			return err
		}
	}
	order := root.reclaimOrder
	if len(order) == 0 {
		order = reverseTextAllocationsV1(root.allocations)
	}
	if len(order) != len(root.allocations) {
		return ErrTextInternalInvariantV1
	}
	seen := make(map[uint64]struct{}, len(order))
	for _, allocation := range order {
		if _, duplicate := seen[allocation.token]; duplicate {
			return ErrTextInternalInvariantV1
		}
		seen[allocation.token] = struct{}{}
		refs, ok := document.allocationRefs[allocation.token]
		if !ok || refs == 0 {
			return ErrTextInternalInvariantV1
		}
		if refs > 1 {
			document.allocationRefs[allocation.token] = refs - 1
			continue
		}
		delete(document.allocationRefs, allocation.token)
		if err := document.scrubDropV1(allocation); err != nil {
			return err
		}
		var delta TextChargeVectorV1
		delta[allocation.class-1] = allocation.chargeBytes
		if status := document.releaseReservationPartV1(
			allocation.reservationID, delta,
		); status != TextStatusOKV1 {
			return ErrTextInternalInvariantV1
		}
	}
	return nil
}

func (document *DocumentV1) BytesV1() []byte {
	if document == nil {
		return nil
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	return document.bytesLockedV1()
}

func (document *DocumentV1) bytesLockedV1() []byte {
	if document.closed {
		return nil
	}
	payload, err := document.readRootBytesVerifiedV1(document.root)
	if err != nil {
		document.failStopLockedV1()
		return nil
	}
	return payload
}

func (document *DocumentV1) readRootBytesVerifiedV1(
	root textRopeV1,
) ([]byte, error) {
	if document == nil || root.rootHandle == 0 ||
		uint32(len(root.leaves)) != root.leafCount ||
		root.metrics.UTF8Bytes > TextDocumentUTF8LimitV1 {
		return nil, ErrTextInternalInvariantV1
	}
	result := make([]byte, 0, root.metrics.UTF8Bytes)
	for leafIndex, leaf := range root.leaves {
		if leaf.allocation.kind != textAllocationChunkV1 ||
			leaf.chunkHandle == 0 || leaf.used > TextLeafPayloadBytesV1 ||
			(leaf.used == 0 &&
				(len(root.leaves) != 1 || leafIndex != 0 ||
					root.metrics.UTF8Bytes != 0 || len(leaf.atomLengths) != 0)) ||
			(leaf.used != 0 && len(leaf.atomLengths) == 0) {
			return nil, ErrTextInternalInvariantV1
		}
		err := document.withAllocationBytesV1(leaf.allocation, func(block []byte) error {
			start := textChunkPayloadOffsetV1
			end := start + int(leaf.used)
			if len(block) != int(TextChunkBytesV1) || end > len(block) ||
				binary.LittleEndian.Uint32(block[0:4]) != 1 ||
				binary.LittleEndian.Uint32(block[4:8]) != uint32(TextChunkBytesV1) ||
				binary.LittleEndian.Uint64(block[8:16]) != leaf.chunkHandle ||
				binary.LittleEndian.Uint64(block[16:24]) != leaf.chunkHandle>>32 ||
				binary.LittleEndian.Uint32(block[24:28]) != leaf.used ||
				binary.LittleEndian.Uint32(block[28:32]) != 1 ||
				!bytesAllZeroV1(block[32:48]) ||
				!bytesEqualV1(
					block[48:80], document.identity.PrivacyDescriptorDigest[:],
				) ||
				!bytesEqualV1(block[80:112], leaf.digest[:]) ||
				!bytesAllZeroV1(block[112:128]) ||
				!bytesAllZeroV1(block[end:]) {
				return ErrTextInternalInvariantV1
			}
			payload := block[start:end]
			if digest := sha256.Sum256(payload); digest != leaf.digest {
				return ErrTextInternalInvariantV1
			}
			var atomBytes uint64
			for _, length := range leaf.atomLengths {
				if length == 0 || uint64(length) > TextGraphemeUTF8LimitV1 ||
					atomBytes > math.MaxUint64-uint64(length) {
					return ErrTextInternalInvariantV1
				}
				atomBytes += uint64(length)
			}
			if atomBytes != uint64(leaf.used) ||
				textLeafMetricsV1(payload, len(leaf.atomLengths)) != leaf.metrics {
				return ErrTextInternalInvariantV1
			}
			result = append(result, payload...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	metrics, err := textMetricsForContentV1(result)
	if err != nil || metrics != root.metrics {
		return nil, ErrTextInternalInvariantV1
	}
	if digest := TextDocumentContentDigestV1(
		document.config.Flags, TextProfileDigestV1(),
		document.identity.PrivacyDescriptorDigest, result,
	); digest != root.digest {
		return nil, ErrTextInternalInvariantV1
	}
	return result, nil
}

func (document *DocumentV1) validateTextRopeRecordsV1(
	root textRopeV1,
) error {
	if document == nil || root.tree == nil ||
		root.tree.handle != root.rootHandle ||
		root.leafCount != uint32(len(root.leaves)) ||
		root.leafCount == 0 || root.leafCount > TextLeafCountLimitV1 ||
		root.nodeCount == 0 || root.nodeCount > TextRopeNodeCountLimitV1 ||
		root.edgeCount > TextRopeEdgeCountLimitV1 {
		return ErrTextInternalInvariantV1
	}
	var nodeCount uint32
	var edgeCount uint32
	leafIndex := 0
	var visit func(*textBuiltNodeV1, bool) error
	visit = func(node *textBuiltNodeV1, rootNode bool) error {
		if node == nil || node.handle == 0 ||
			node.allocation.kind != textAllocationNodeV1 ||
			node.allocation.requested != TextRopeNodeBytesV1 ||
			node.allocation.recordSlot != uint32(node.handle) ||
			node.root != rootNode {
			return ErrTextInternalInvariantV1
		}
		nodeCount++
		if nodeCount > TextRopeNodeCountLimitV1 {
			return ErrTextRopeLimitV1
		}
		childCount := len(node.children)
		kind := uint32(1)
		if node.height == 0 {
			kind = 2
			if childCount != 0 || len(node.edges) != 0 ||
				node.chunkHandle == 0 || node.usedBytes > TextLeafPayloadBytesV1 ||
				leafIndex >= len(root.leaves) {
				return ErrTextInternalInvariantV1
			}
			leaf := root.leaves[leafIndex]
			leafIndex++
			if leaf.nodeAllocation != node.allocation ||
				leaf.allocation != node.chunkAllocation ||
				leaf.nodeHandle != node.handle ||
				leaf.chunkHandle != node.chunkHandle ||
				leaf.used != node.usedBytes ||
				leaf.metrics != node.metrics ||
				leaf.digest != node.digest ||
				leaf.firstParagraphBytes != node.firstParagraphBytes ||
				leaf.lastParagraphBytes != node.lastParagraphBytes {
				return ErrTextInternalInvariantV1
			}
		} else {
			if childCount != len(node.edges) || childCount < 2 ||
				childCount > 16 || (!rootNode && childCount < 8) ||
				node.chunkHandle != 0 || node.usedBytes != 0 {
				return ErrTextRopeLimitV1
			}
			expected := buildTextInternalNodeV1(
				node.allocation, node.handle, node.children,
			)
			if expected.height != node.height ||
				expected.metrics != node.metrics ||
				expected.digest != node.digest ||
				expected.firstParagraphBytes != node.firstParagraphBytes ||
				expected.lastParagraphBytes != node.lastParagraphBytes {
				return ErrTextInternalInvariantV1
			}
		}
		firstEdgeSlot := uint32(0)
		if len(node.edges) != 0 {
			firstEdgeSlot = node.edges[0].recordSlot
		}
		err := document.withAllocationBytesV1(
			node.allocation,
			func(block []byte) error {
				rootFlag := uint16(0)
				if rootNode {
					rootFlag = 1
				}
				if len(block) != int(TextRopeNodeBytesV1) ||
					binary.LittleEndian.Uint32(block[0:4]) != 1 ||
					binary.LittleEndian.Uint32(block[4:8]) !=
						uint32(TextRopeNodeBytesV1) ||
					binary.LittleEndian.Uint64(block[8:16]) != node.handle ||
					binary.LittleEndian.Uint64(block[16:24]) != node.handle>>32 ||
					binary.LittleEndian.Uint32(block[24:28]) != kind ||
					binary.LittleEndian.Uint32(block[28:32]) != uint32(childCount) ||
					binary.LittleEndian.Uint32(block[32:36]) != firstEdgeSlot ||
					binary.LittleEndian.Uint16(block[36:38]) != node.height ||
					binary.LittleEndian.Uint16(block[38:40]) != rootFlag ||
					binary.LittleEndian.Uint64(block[40:48]) != node.chunkHandle ||
					binary.LittleEndian.Uint32(block[48:52]) != node.usedBytes ||
					binary.LittleEndian.Uint32(block[52:56]) !=
						uint32(node.metrics.Paragraphs) ||
					binary.LittleEndian.Uint64(block[56:64]) !=
						node.metrics.UTF8Bytes ||
					binary.LittleEndian.Uint64(block[64:72]) !=
						node.metrics.Scalars ||
					binary.LittleEndian.Uint64(block[72:80]) !=
						node.metrics.Graphemes ||
					binary.LittleEndian.Uint64(block[80:88]) !=
						node.metrics.HardLines ||
					binary.LittleEndian.Uint32(block[88:92]) !=
						uint32(node.metrics.MaxParagraphUTF8Bytes) ||
					!bytesAllZeroV1(block[92:96]) ||
					!bytesEqualV1(block[96:128], node.digest[:]) {
					return ErrTextInternalInvariantV1
				}
				return nil
			},
		)
		if err != nil {
			return err
		}
		var prefix TextMetricsV1
		for index := range node.children {
			child := &node.children[index]
			edge := node.edges[index]
			if edge.kind != textAllocationEdgeV1 ||
				edge.requested != TextRopeEdgeBytesV1 ||
				edge.recordSlot == 0 ||
				(index > 0 &&
					edge.recordSlot != node.edges[index-1].recordSlot+1) {
				return ErrTextInternalInvariantV1
			}
			err = document.withAllocationBytesV1(
				edge,
				func(block []byte) error {
					if len(block) != int(TextRopeEdgeBytesV1) ||
						binary.LittleEndian.Uint64(block[0:8]) != node.handle ||
						binary.LittleEndian.Uint64(block[8:16]) != child.handle ||
						binary.LittleEndian.Uint64(block[16:24]) !=
							prefix.UTF8Bytes ||
						binary.LittleEndian.Uint64(block[24:32]) !=
							prefix.Scalars ||
						binary.LittleEndian.Uint64(block[32:40]) !=
							prefix.Graphemes ||
						binary.LittleEndian.Uint64(block[40:48]) !=
							prefix.HardLines ||
						binary.LittleEndian.Uint32(block[48:52]) != uint32(index) ||
						!bytesAllZeroV1(block[52:56]) ||
						binary.LittleEndian.Uint64(block[56:64]) != child.handle>>32 {
						return ErrTextInternalInvariantV1
					}
					return nil
				},
			)
			if err != nil {
				return err
			}
			edgeCount++
			if edgeCount > TextRopeEdgeCountLimitV1 {
				return ErrTextRopeLimitV1
			}
			prefix.UTF8Bytes += child.metrics.UTF8Bytes
			prefix.Scalars += child.metrics.Scalars
			prefix.Graphemes += child.metrics.Graphemes
			prefix.HardLines += child.metrics.HardLines
			if err = visit(child, false); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root.tree, true); err != nil {
		return err
	}
	if nodeCount != root.nodeCount || edgeCount != root.edgeCount ||
		leafIndex != len(root.leaves) ||
		root.tree.metrics != root.metrics {
		return ErrTextInternalInvariantV1
	}
	return nil
}

func (document *DocumentV1) SnapshotV1() TextDocumentSnapshotV1 {
	if document == nil {
		return TextDocumentSnapshotV1{}
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	return document.snapshotLockedV1()
}

type TextSnapshotLeaseV1 struct {
	PublicationHandle  uint64
	ReaderHandle       uint64
	Identity           TextReaderIdentityV1
	SnapshotGeneration uint64
	Digest             [32]byte
}

func (document *DocumentV1) ClaimSnapshotV1(
	publicationHandle uint64,
	identity TextReaderIdentityV1,
) (TextSnapshotLeaseV1, TextStatusV1) {
	if document == nil || publicationHandle == 0 {
		return TextSnapshotLeaseV1{}, TextStatusInvalidV1
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	if document.closed || document.corrupt || document.draining ||
		publicationHandle != document.publicationHandle ||
		document.currentReaders == nil {
		return TextSnapshotLeaseV1{}, TextStatusStaleGenerationV1
	}
	if err := document.validateCurrentPublicationLockedV1(); err != nil {
		document.failStopLockedV1()
		return TextSnapshotLeaseV1{}, TextStatusCorruptV1
	}
	readerHandle, err := document.currentReaders.claimV1(identity)
	if err != nil {
		if errors.Is(err, ErrTextInternalInvariantV1) {
			document.failStopLockedV1()
			return TextSnapshotLeaseV1{}, TextStatusCorruptV1
		}
		if errors.Is(err, ErrTextReaderBusyV1) {
			return TextSnapshotLeaseV1{}, TextStatusInvalidV1
		}
		return TextSnapshotLeaseV1{}, TextStatusStaleGenerationV1
	}
	return TextSnapshotLeaseV1{
		PublicationHandle: publicationHandle,
		ReaderHandle:      readerHandle, Identity: identity,
		SnapshotGeneration: document.currentReaders.snapshotGeneration,
		Digest:             document.currentReaders.digest,
	}, TextStatusOKV1
}

func (document *DocumentV1) ReadSnapshotBytesV1(
	lease TextSnapshotLeaseV1,
) ([]byte, TextStatusV1) {
	if document == nil || lease.PublicationHandle == 0 || lease.ReaderHandle == 0 {
		return nil, TextStatusInvalidV1
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	root, readers, ok := document.generationForLeaseLockedV1(lease.PublicationHandle)
	if !ok || readers.snapshotGeneration != lease.SnapshotGeneration ||
		readers.digest != lease.Digest || !readers.validLeaseV1(lease.ReaderHandle, lease.Identity) ||
		!readers.plaintextAllowedV1(lease.ReaderHandle) {
		return nil, TextStatusStaleGenerationV1
	}
	payload, err := document.readRootBytesVerifiedV1(root)
	if err != nil {
		document.failStopLockedV1()
		return nil, TextStatusCorruptV1
	}
	return payload, TextStatusOKV1
}

func (document *DocumentV1) ReleaseSnapshotV1(lease TextSnapshotLeaseV1) TextStatusV1 {
	if document == nil || lease.PublicationHandle == 0 || lease.ReaderHandle == 0 {
		return TextStatusInvalidV1
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	_, readers, ok := document.generationForLeaseLockedV1(lease.PublicationHandle)
	if !ok || readers.snapshotGeneration != lease.SnapshotGeneration ||
		readers.digest != lease.Digest || !readers.validLeaseV1(lease.ReaderHandle, lease.Identity) {
		return TextStatusStaleGenerationV1
	}
	if err := readers.releaseV1(lease.ReaderHandle); err != nil {
		if errors.Is(err, ErrTextInternalInvariantV1) {
			document.failStopLockedV1()
			return TextStatusCorruptV1
		}
		return TextStatusStaleGenerationV1
	}
	if status := document.reclaimRetiredLockedV1(); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return status
	}
	return TextStatusOKV1
}

func (document *DocumentV1) RetiredGenerationCountV1() int {
	if document == nil {
		return 0
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	return len(document.retired)
}

func (document *DocumentV1) CompleteSemanticReservationV1(
	publicationHandle uint64,
	reservationHandle uint64,
) TextStatusV1 {
	if document == nil || publicationHandle == 0 || reservationHandle == 0 {
		return TextStatusInvalidV1
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	root, _, ok := document.generationForLeaseLockedV1(publicationHandle)
	if !ok || root.semantic == nil || root.semantic.handle != reservationHandle ||
		root.semantic.state == textSemanticRetiredStateV1 {
		return TextStatusStaleGenerationV1
	}
	if err := document.retireTextSemanticReservationV1(root.semantic); err != nil {
		if errors.Is(err, ErrTextStaleHandleV1) {
			return TextStatusStaleGenerationV1
		}
		document.failStopLockedV1()
		return TextStatusCorruptV1
	}
	return TextStatusOKV1
}

func (document *DocumentV1) generationForLeaseLockedV1(
	publicationHandle uint64,
) (textRopeV1, *textReaderRegistryV1, bool) {
	if publicationHandle == document.publicationHandle && document.currentReaders != nil {
		return document.root, document.currentReaders, true
	}
	for index := range document.retired {
		generation := &document.retired[index]
		if generation.publicationHandle == publicationHandle {
			return generation.root, generation.readers, true
		}
	}
	return textRopeV1{}, nil, false
}

func (document *DocumentV1) reclaimRetiredLockedV1() TextStatusV1 {
	for len(document.retired) != 0 {
		generation := document.retired[0]
		if generation.readers == nil || !generation.readers.reclaimableV1() {
			break
		}
		if !generation.readers.retireV1() {
			return TextStatusCorruptV1
		}
		if err := document.releaseCommittedRopeV1(generation.root); err != nil {
			return TextStatusCorruptV1
		}
		document.retired = append([]textRetiredGenerationV1(nil), document.retired[1:]...)
	}
	return TextStatusOKV1
}

func (document *DocumentV1) snapshotLockedV1() TextDocumentSnapshotV1 {
	return TextDocumentSnapshotV1{
		DocumentGeneration: document.documentGeneration,
		SnapshotGeneration: document.snapshotGeneration,
		PublicationHandle:  document.publicationHandle,
		Selection:          document.selection,
		Metrics:            document.root.metrics, ContentDigest: document.root.digest,
		LeafCount: document.root.leafCount, NodeCount: document.root.nodeCount,
		EdgeCount: document.root.edgeCount,
		UndoCount: uint32(len(document.history.undo)), RedoCount: uint32(len(document.history.redo)),
	}
}

func (document *DocumentV1) InjectFaultV1(fault TextFaultPointV1) {
	if document == nil {
		return
	}
	document.mu.Lock()
	document.fault = fault
	document.mu.Unlock()
}

func (document *DocumentV1) exhaustAdmissionLockedV1() error {
	if document == nil || document.closed || document.corrupt || document.currentReaders == nil {
		return ErrTextInternalInvariantV1
	}
	if document.draining {
		return nil
	}
	if document.currentReaders.admission && !document.currentReaders.closeAdmissionV1() {
		return ErrTextInternalInvariantV1
	}
	document.draining = true
	epoch := textDocumentControlEpochV1(document.control.Load())
	if epoch < textControlEpochMaximumV1 {
		epoch++
	}
	document.control.Store(textDocumentControlV1(textDocumentDrainingStateV1, epoch))
	document.writeHeaderV1()
	if document.corrupt {
		return ErrTextInternalInvariantV1
	}
	return nil
}

func (document *DocumentV1) statusFromMutationErrorLockedV1(err error) TextStatusV1 {
	if !errors.Is(err, ErrTextGenerationLimitV1) {
		return statusFromTextErrorV1(err)
	}
	if exhaustErr := document.exhaustAdmissionLockedV1(); exhaustErr != nil {
		document.failStopLockedV1()
		return TextStatusCorruptV1
	}
	return TextStatusProcessLimitV1
}

func validateTextSelectionForDocumentV1(
	selection TextSelectionV1,
	documentGeneration uint64,
	atoms []textAtomV1,
	metrics TextMetricsV1,
) error {
	if !validTextSelectionV1(selection) || selection.Generation != documentGeneration {
		return ErrTextInvalidBoundaryV1
	}
	for _, position := range []TextPositionV1{selection.Anchor, selection.Focus} {
		if position.ByteOffset > metrics.UTF8Bytes ||
			position.GraphemeOrdinal > metrics.Graphemes {
			return ErrTextInvalidBoundaryV1
		}
		ordinal, err := textGraphemeOrdinalAtByteV1(atoms, position.ByteOffset)
		if err != nil || ordinal != position.GraphemeOrdinal {
			return ErrTextInvalidBoundaryV1
		}
	}
	return nil
}

func (document *DocumentV1) stageTextMetadataRootV1(
	reservation TextReservationV1,
	semanticContext textSemanticReservationContextV1,
) (textRopeV1, []textAllocationV1, error) {
	if document == nil || reservation.ID == 0 || document.root.tree == nil ||
		document.root.semantic == nil {
		return textRopeV1{}, nil, ErrTextInternalInvariantV1
	}
	cursor := document.nextRecordSlot
	semantic, err := document.buildTextSemanticReservationV1(
		&cursor, reservation.ID, semanticContext,
	)
	if err != nil {
		return textRopeV1{}, nil, err
	}
	allocations := []textAllocationV1{semantic.allocation}
	rollback := func() error {
		return errors.Join(
			document.cancelTextSemanticReservationV1(semantic),
			document.scrubDropAllocationsV1(allocations),
		)
	}
	published, err := document.allocateV1(
		TextPublishedGenerationBytesV1, 64, TextChargeRopeControlV1, reservation.ID,
	)
	if err != nil {
		return textRopeV1{}, nil, errors.Join(err, rollback())
	}
	published.kind = textAllocationPublishedV1
	allocations = append(allocations, published)
	readers, err := document.allocateV1(
		TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1,
		64, TextChargeRopeControlV1, reservation.ID,
	)
	if err != nil {
		return textRopeV1{}, nil, errors.Join(err, rollback())
	}
	readers.kind = textAllocationReaderRegistryV1
	allocations = append(allocations, readers)
	root := document.root
	root.published = published
	root.readers = readers
	root.semantic = semantic
	root.reservation = reservation.ID
	root.charge = reservation.Vector
	root.nextSlot = cursor
	root.newAllocations = append([]textAllocationV1(nil), allocations...)
	root.allocations = root.allocations[:0:0]
	metadataCount := 0
	for _, allocation := range document.root.allocations {
		switch allocation.kind {
		case textAllocationPublishedV1, textAllocationReaderRegistryV1,
			textAllocationSemanticReservationV1:
			metadataCount++
		default:
			root.allocations = append(root.allocations, allocation)
		}
	}
	if metadataCount != 3 {
		return textRopeV1{}, nil, errors.Join(
			ErrTextInternalInvariantV1, rollback(),
		)
	}
	root.allocations = append(root.allocations, allocations...)
	root.reclaimOrder = append(
		[]textAllocationV1(nil), readers, published, semantic.allocation,
	)
	for _, allocation := range document.root.reclaimOrder {
		switch allocation.kind {
		case textAllocationPublishedV1, textAllocationReaderRegistryV1,
			textAllocationSemanticReservationV1:
			continue
		default:
			root.reclaimOrder = append(root.reclaimOrder, allocation)
		}
	}
	if len(root.allocations) != len(document.root.allocations) ||
		len(root.reclaimOrder) != len(root.allocations) {
		return textRopeV1{}, nil, errors.Join(
			ErrTextInternalInvariantV1, rollback(),
		)
	}
	return root, allocations, nil
}

// SetSelectionV1 publishes one exact logical selection without mutating text
// or history. Byte and grapheme coordinates must name the same boundary.
func (document *DocumentV1) SetSelectionV1(
	selection TextSelectionV1,
	context TextEditContextV1,
) (TextDocumentSnapshotV1, TextStatusV1) {
	if document == nil {
		return TextDocumentSnapshotV1{}, TextStatusInvalidV1
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	if document.closed || document.corrupt {
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	if document.draining {
		return document.snapshotLockedV1(), TextStatusBusyV1
	}
	if !context.validV1(document.identity) {
		return document.snapshotLockedV1(), TextStatusInvalidV1
	}
	if context.MonotonicNS > math.MaxUint64-TextSemanticReservationDeadlineNSV1 {
		return document.snapshotLockedV1(), TextStatusProcessLimitV1
	}
	content := document.bytesLockedV1()
	if document.corrupt {
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	atoms, metrics, err := segmentTextV1(content)
	if err != nil || metrics != document.root.metrics ||
		validateTextSelectionForDocumentV1(
			selection, document.documentGeneration, atoms, metrics,
		) != nil {
		return document.snapshotLockedV1(), TextStatusInvalidV1
	}
	if selection == document.selection {
		return document.snapshotLockedV1(), TextStatusOKV1
	}
	if document.snapshotGeneration == TextSourceGenerationMaximumV1 ||
		document.snapshotGeneration == textControlEpochMaximumV1 {
		if err := document.exhaustAdmissionLockedV1(); err != nil {
			document.failStopLockedV1()
			return document.snapshotLockedV1(), TextStatusCorruptV1
		}
		return document.snapshotLockedV1(), TextStatusProcessLimitV1
	}
	semanticMask := textSemanticEventMaskV1(document.selection, selection, false)
	if semanticMask == 0 {
		return document.snapshotLockedV1(), TextStatusInvalidV1
	}
	var charge TextChargeVectorV1
	charge[TextChargeRopeControlV1-1] =
		textMemoryChargeBytesV1(TextSemanticReservationBytesV1) +
			textMemoryChargeBytesV1(TextPublishedGenerationBytesV1) +
			textMemoryChargeBytesV1(
				TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1,
			)
	reservation, status := document.governor.ReserveV1(document.identity.Ordinal, charge)
	if status != TextStatusOKV1 {
		return document.snapshotLockedV1(), status
	}
	semanticContext := textSemanticReservationContextV1{
		windowHandle: document.config.WindowHandle, semanticID: document.config.SemanticID,
		documentGeneration:  document.documentGeneration,
		requiredEventMask:   semanticMask,
		deadlineMonotonicNS: context.MonotonicNS + TextSemanticReservationDeadlineNSV1,
	}
	stagedRoot, allocationTrace, err := document.stageTextMetadataRootV1(
		reservation, semanticContext,
	)
	if err != nil {
		if statusFromTextErrorV1(err) == TextStatusCorruptV1 {
			document.failStopLockedV1()
			return document.snapshotLockedV1(), TextStatusCorruptV1
		}
		if releaseStatus := document.governor.ReleaseV1(
			reservation,
		); releaseStatus != TextStatusOKV1 {
			document.failStopLockedV1()
			return document.snapshotLockedV1(), TextStatusCorruptV1
		}
		return document.snapshotLockedV1(), document.statusFromMutationErrorLockedV1(err)
	}
	newHandle, err := document.previewHandleV1()
	if err == nil {
		err = document.writePublishedGenerationV1(
			stagedRoot, newHandle, document.documentGeneration,
			document.snapshotGeneration+1, selection, document.history,
		)
	}
	if err == nil {
		err = document.validatePublishedGenerationV1(
			stagedRoot, newHandle, document.documentGeneration,
			document.snapshotGeneration+1, selection, document.history,
		)
	}
	var stagedReaders *textReaderRegistryV1
	if err == nil {
		stagedReaders, err = document.initializeTextReaderRegistryV1(
			stagedRoot, newHandle, document.snapshotGeneration+1,
		)
	}
	if err == nil {
		err = document.validateStagedPublicationV1(
			stagedRoot, newHandle, document.documentGeneration,
			document.snapshotGeneration+1, selection, document.history,
			stagedReaders,
		)
	}
	oldControl := document.control.Load()
	oldEpoch := textDocumentControlEpochV1(oldControl)
	if oldEpoch == textControlEpochMaximumV1 {
		err = ErrTextGenerationLimitV1
	}
	registered := false
	if err == nil && document.fault != TextFaultBeforePublicationV1 {
		err = document.registerRootAllocationsV1(stagedRoot)
		registered = err == nil
	}
	if err == nil && document.fault != TextFaultBeforePublicationV1 {
		err = document.publishTextSemanticReservationV1(stagedRoot.semantic)
	}
	if err != nil || document.fault == TextFaultBeforePublicationV1 {
		if rollbackErr := document.rollbackUnpublishedV1(
			reservation, allocationTrace, stagedRoot.semantic, registered, stagedRoot,
		); rollbackErr != nil {
			document.failStopLockedV1()
			return document.snapshotLockedV1(), TextStatusCorruptV1
		}
		if err != nil {
			failureStatus := document.statusFromMutationErrorLockedV1(err)
			if failureStatus == TextStatusCorruptV1 {
				document.failStopLockedV1()
			}
			return document.snapshotLockedV1(), failureStatus
		}
		return document.snapshotLockedV1(), TextStatusInvalidV1
	}
	publishingControl, readyControl, publishErr := document.beginTextPublicationV1(
		oldControl,
	)
	if publishErr != nil {
		_ = document.rollbackUnpublishedV1(
			reservation, allocationTrace, stagedRoot.semantic, true, stagedRoot,
		)
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	oldRoot := document.root
	oldReaders := document.currentReaders
	if oldReaders == nil || !oldReaders.closeAdmissionV1() {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	document.commitHandleV1()
	document.root = stagedRoot
	document.nextRecordSlot = stagedRoot.nextSlot
	document.snapshotGeneration++
	document.publicationHandle = newHandle
	document.selection = selection
	document.coalescingClosed = true
	document.currentReaders = stagedReaders
	document.reservations = append(document.reservations, reservation)
	document.writeHeaderV1()
	if document.corrupt {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	if err = document.finishTextPublicationV1(
		publishingControl, readyControl,
	); err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	document.retired = append(document.retired, textRetiredGenerationV1{
		publicationHandle: oldReaders.publicationHandle,
		root:              oldRoot, readers: oldReaders,
	})
	if status = document.reclaimRetiredLockedV1(); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), status
	}
	return document.snapshotLockedV1(), TextStatusOKV1
}
