package surfacetext

import (
	"crypto/sha256"
	"math"
)

const textCowNoNewLeafV1 = -1

type textCowNodeV1 struct {
	old          *textBuiltNodeV1
	oldLeaf      *textLeafV1
	parent       *textCowNodeV1
	children     []*textCowNodeV1
	dirty        bool
	newLeafIndex int
	built        textBuiltNodeV1
	leaf         textLeafV1
}

func (node *textCowNodeV1) leafV1() bool {
	return node != nil && len(node.children) == 0
}

type textCowPlanV1 struct {
	root         *textCowNodeV1
	leafSplice   textLeafSplicePlanV1
	leaves       []*textCowNodeV1
	charge       TextChargeVectorV1
	nodeCount    uint32
	edgeCount    uint32
	oldLeafCount int
}

func planTextCowSpliceV1(
	root textRopeV1,
	leafSplice textLeafSplicePlanV1,
) (*textCowPlanV1, error) {
	if root.tree == nil || len(root.leaves) == 0 || leafSplice.firstOldLeaf < 0 ||
		leafSplice.firstOldLeaf > leafSplice.lastOldLeaf ||
		leafSplice.lastOldLeaf >= len(root.leaves) || len(leafSplice.ranges) == 0 {
		return nil, ErrTextInternalInvariantV1
	}
	leavesByHandle := make(map[uint64]*textLeafV1, len(root.leaves))
	for index := range root.leaves {
		leaf := &root.leaves[index]
		if leaf.nodeHandle == 0 {
			return nil, ErrTextInternalInvariantV1
		}
		if _, duplicate := leavesByHandle[leaf.nodeHandle]; duplicate {
			return nil, ErrTextInternalInvariantV1
		}
		leavesByHandle[leaf.nodeHandle] = leaf
	}
	var clone func(*textBuiltNodeV1, *textCowNodeV1) (*textCowNodeV1, error)
	clone = func(old *textBuiltNodeV1, parent *textCowNodeV1) (*textCowNodeV1, error) {
		if old == nil || old.handle == 0 {
			return nil, ErrTextInternalInvariantV1
		}
		node := &textCowNodeV1{
			old: old, parent: parent, newLeafIndex: textCowNoNewLeafV1,
		}
		if old.height == 0 {
			leaf, ok := leavesByHandle[old.handle]
			if !ok || len(old.children) != 0 {
				return nil, ErrTextInternalInvariantV1
			}
			node.oldLeaf = leaf
			return node, nil
		}
		if len(old.children) < 2 || len(old.children) > 16 {
			return nil, ErrTextInternalInvariantV1
		}
		node.children = make([]*textCowNodeV1, len(old.children))
		for index := range old.children {
			child, err := clone(&old.children[index], node)
			if err != nil {
				return nil, err
			}
			node.children[index] = child
		}
		return node, nil
	}
	planRoot, err := clone(root.tree, nil)
	if err != nil {
		return nil, err
	}
	plan := &textCowPlanV1{
		root: planRoot, leafSplice: leafSplice, oldLeafCount: len(root.leaves),
	}
	oldLeaves := plan.collectLeavesV1()
	if len(oldLeaves) != len(root.leaves) {
		return nil, ErrTextInternalInvariantV1
	}
	newLeaves := make([]*textCowNodeV1, len(leafSplice.ranges))
	for index := range newLeaves {
		newLeaves[index] = &textCowNodeV1{dirty: true, newLeafIndex: index}
	}
	firstOld := oldLeaves[leafSplice.firstOldLeaf]
	if err := plan.replaceLeafV1(firstOld, newLeaves[0]); err != nil {
		return nil, err
	}
	for index := leafSplice.firstOldLeaf + 1; index <= leafSplice.lastOldLeaf; index++ {
		if err := plan.deleteLeafV1(oldLeaves[index]); err != nil {
			return nil, err
		}
	}
	previous := newLeaves[0]
	for index := 1; index < len(newLeaves); index++ {
		if err := plan.insertLeafAfterV1(previous, newLeaves[index]); err != nil {
			return nil, err
		}
		previous = newLeaves[index]
	}
	if err := plan.validateAndChargeV1(); err != nil {
		return nil, err
	}
	return plan, nil
}

func (plan *textCowPlanV1) collectLeavesV1() []*textCowNodeV1 {
	if plan == nil || plan.root == nil {
		return nil
	}
	result := make([]*textCowNodeV1, 0)
	var visit func(*textCowNodeV1)
	visit = func(node *textCowNodeV1) {
		if node.leafV1() {
			result = append(result, node)
			return
		}
		for _, child := range node.children {
			visit(child)
		}
	}
	visit(plan.root)
	return result
}

func markTextCowPathDirtyV1(node *textCowNodeV1) {
	for node != nil {
		node.dirty = true
		node = node.parent
	}
}

func textCowChildIndexV1(parent *textCowNodeV1, child *textCowNodeV1) int {
	if parent == nil || child == nil {
		return -1
	}
	for index, candidate := range parent.children {
		if candidate == child {
			return index
		}
	}
	return -1
}

func (plan *textCowPlanV1) replaceLeafV1(
	oldLeaf *textCowNodeV1,
	newLeaf *textCowNodeV1,
) error {
	if plan == nil || oldLeaf == nil || newLeaf == nil || !oldLeaf.leafV1() ||
		!newLeaf.leafV1() || newLeaf.newLeafIndex < 0 {
		return ErrTextInternalInvariantV1
	}
	parent := oldLeaf.parent
	if parent == nil {
		if plan.root != oldLeaf {
			return ErrTextInternalInvariantV1
		}
		plan.root = newLeaf
		newLeaf.parent = nil
		newLeaf.dirty = true
		return nil
	}
	index := textCowChildIndexV1(parent, oldLeaf)
	if index < 0 {
		return ErrTextInternalInvariantV1
	}
	parent.children[index] = newLeaf
	newLeaf.parent = parent
	oldLeaf.parent = nil
	markTextCowPathDirtyV1(parent)
	return nil
}

func removeTextCowChildV1(parent *textCowNodeV1, index int) (*textCowNodeV1, error) {
	if parent == nil || index < 0 || index >= len(parent.children) {
		return nil, ErrTextInternalInvariantV1
	}
	removed := parent.children[index]
	copy(parent.children[index:], parent.children[index+1:])
	parent.children[len(parent.children)-1] = nil
	parent.children = parent.children[:len(parent.children)-1]
	removed.parent = nil
	return removed, nil
}

func insertTextCowChildV1(
	parent *textCowNodeV1,
	index int,
	child *textCowNodeV1,
) error {
	if parent == nil || child == nil || index < 0 || index > len(parent.children) {
		return ErrTextInternalInvariantV1
	}
	parent.children = append(parent.children, nil)
	copy(parent.children[index+1:], parent.children[index:])
	parent.children[index] = child
	child.parent = parent
	return nil
}

func (plan *textCowPlanV1) deleteLeafV1(leaf *textCowNodeV1) error {
	if plan == nil || leaf == nil || !leaf.leafV1() || leaf.parent == nil {
		return ErrTextInternalInvariantV1
	}
	parent := leaf.parent
	index := textCowChildIndexV1(parent, leaf)
	if index < 0 {
		return ErrTextInternalInvariantV1
	}
	if _, err := removeTextCowChildV1(parent, index); err != nil {
		return err
	}
	markTextCowPathDirtyV1(parent)
	return plan.rebalanceAfterDeleteV1(parent)
}

func (plan *textCowPlanV1) rebalanceAfterDeleteV1(node *textCowNodeV1) error {
	if plan == nil || node == nil || node.leafV1() {
		return ErrTextInternalInvariantV1
	}
	if node.parent == nil {
		if plan.root != node || len(node.children) == 0 || len(node.children) > 16 {
			return ErrTextInternalInvariantV1
		}
		if len(node.children) == 1 {
			child := node.children[0]
			child.parent = nil
			plan.root = child
			child.dirty = true
		}
		return nil
	}
	if len(node.children) >= 8 {
		return nil
	}
	if len(node.children) != 7 {
		return ErrTextInternalInvariantV1
	}
	parent := node.parent
	index := textCowChildIndexV1(parent, node)
	if index < 0 {
		return ErrTextInternalInvariantV1
	}
	var left, right *textCowNodeV1
	if index > 0 {
		left = parent.children[index-1]
	}
	if index+1 < len(parent.children) {
		right = parent.children[index+1]
	}
	if left != nil && len(left.children) > 8 {
		left.dirty = true
		node.dirty = true
		markTextCowPathDirtyV1(parent)
		borrowed, err := removeTextCowChildV1(left, len(left.children)-1)
		if err != nil {
			return err
		}
		return insertTextCowChildV1(node, 0, borrowed)
	}
	if right != nil && len(right.children) > 8 {
		node.dirty = true
		right.dirty = true
		markTextCowPathDirtyV1(parent)
		borrowed, err := removeTextCowChildV1(right, 0)
		if err != nil {
			return err
		}
		return insertTextCowChildV1(node, len(node.children), borrowed)
	}
	if left != nil {
		left.dirty = true
		markTextCowPathDirtyV1(parent)
		for _, child := range node.children {
			child.parent = left
			left.children = append(left.children, child)
		}
		if len(left.children) > 16 {
			return ErrTextInternalInvariantV1
		}
		if _, err := removeTextCowChildV1(parent, index); err != nil {
			return err
		}
		return plan.rebalanceAfterDeleteV1(parent)
	}
	if right == nil {
		return ErrTextInternalInvariantV1
	}
	node.dirty = true
	right.dirty = true
	markTextCowPathDirtyV1(parent)
	for _, child := range right.children {
		child.parent = node
		node.children = append(node.children, child)
	}
	if len(node.children) > 16 {
		return ErrTextInternalInvariantV1
	}
	if _, err := removeTextCowChildV1(parent, index+1); err != nil {
		return err
	}
	return plan.rebalanceAfterDeleteV1(parent)
}

func (plan *textCowPlanV1) insertLeafAfterV1(
	previous *textCowNodeV1,
	leaf *textCowNodeV1,
) error {
	if plan == nil || previous == nil || leaf == nil || !previous.leafV1() ||
		!leaf.leafV1() || leaf.newLeafIndex < 0 {
		return ErrTextInternalInvariantV1
	}
	if previous.parent == nil {
		if plan.root != previous {
			return ErrTextInternalInvariantV1
		}
		previous.dirty = true
		root := &textCowNodeV1{
			children: []*textCowNodeV1{previous, leaf}, dirty: true,
			newLeafIndex: textCowNoNewLeafV1,
		}
		previous.parent = root
		leaf.parent = root
		plan.root = root
		return nil
	}
	parent := previous.parent
	index := textCowChildIndexV1(parent, previous)
	if index < 0 {
		return ErrTextInternalInvariantV1
	}
	if err := insertTextCowChildV1(parent, index+1, leaf); err != nil {
		return err
	}
	markTextCowPathDirtyV1(parent)
	return plan.rebalanceAfterInsertV1(parent)
}

func (plan *textCowPlanV1) rebalanceAfterInsertV1(node *textCowNodeV1) error {
	if plan == nil || node == nil || node.leafV1() {
		return ErrTextInternalInvariantV1
	}
	if len(node.children) <= 16 {
		return nil
	}
	if len(node.children) != 17 {
		return ErrTextInternalInvariantV1
	}
	node.dirty = true
	right := &textCowNodeV1{
		children: append([]*textCowNodeV1(nil), node.children[8:]...),
		dirty:    true, newLeafIndex: textCowNoNewLeafV1,
	}
	node.children = node.children[:8]
	for _, child := range right.children {
		child.parent = right
	}
	parent := node.parent
	if parent == nil {
		root := &textCowNodeV1{
			children: []*textCowNodeV1{node, right}, dirty: true,
			newLeafIndex: textCowNoNewLeafV1,
		}
		node.parent = root
		right.parent = root
		plan.root = root
		return nil
	}
	index := textCowChildIndexV1(parent, node)
	if index < 0 {
		return ErrTextInternalInvariantV1
	}
	if err := insertTextCowChildV1(parent, index+1, right); err != nil {
		return err
	}
	markTextCowPathDirtyV1(parent)
	return plan.rebalanceAfterInsertV1(parent)
}

func (plan *textCowPlanV1) validateAndChargeV1() error {
	if plan == nil || plan.root == nil {
		return ErrTextInternalInvariantV1
	}
	var nodes, edges uint64
	var dirtyLeafNodes, dirtyInternalNodes, dirtyInternalEdges, newChunks uint64
	var validate func(*textCowNodeV1, bool) (uint16, error)
	validate = func(node *textCowNodeV1, root bool) (uint16, error) {
		if node == nil || node.parent == node || node.newLeafIndex < textCowNoNewLeafV1 {
			return 0, ErrTextInternalInvariantV1
		}
		nodes++
		if node.leafV1() {
			if node.newLeafIndex >= len(plan.leafSplice.ranges) ||
				(node.newLeafIndex < 0 && (node.old == nil || node.oldLeaf == nil)) {
				return 0, ErrTextInternalInvariantV1
			}
			if node.newLeafIndex >= 0 {
				newChunks++
			}
			if node.dirty {
				dirtyLeafNodes++
			}
			return 0, nil
		}
		childCount := len(node.children)
		if root {
			if childCount < 2 || childCount > 16 {
				return 0, ErrTextRopeLimitV1
			}
		} else if childCount < 8 || childCount > 16 {
			return 0, ErrTextRopeLimitV1
		}
		edges += uint64(childCount)
		if node.dirty {
			dirtyInternalNodes++
			dirtyInternalEdges += uint64(childCount)
		}
		var childHeight uint16
		for index, child := range node.children {
			if child == nil || child.parent != node {
				return 0, ErrTextInternalInvariantV1
			}
			height, err := validate(child, false)
			if err != nil {
				return 0, err
			}
			if index == 0 {
				childHeight = height
			} else if height != childHeight {
				return 0, ErrTextInternalInvariantV1
			}
		}
		if childHeight == math.MaxUint16 {
			return 0, ErrTextGenerationLimitV1
		}
		return childHeight + 1, nil
	}
	if _, err := validate(plan.root, true); err != nil {
		return err
	}
	plan.leaves = plan.collectLeavesV1()
	expectedLeaves := plan.oldLeafCount -
		(plan.leafSplice.lastOldLeaf - plan.leafSplice.firstOldLeaf + 1) +
		len(plan.leafSplice.ranges)
	if len(plan.leaves) < 1 || len(plan.leaves) > TextLeafCountLimitV1 ||
		len(plan.leaves) != expectedLeaves || nodes > TextRopeNodeCountLimitV1 ||
		edges > TextRopeEdgeCountLimitV1 {
		return ErrTextRopeLimitV1
	}
	plan.nodeCount = uint32(nodes)
	plan.edgeCount = uint32(edges)
	plan.charge[TextChargeLiveTextV1-1] = newChunks * textMemoryChargeBytesV1(TextChunkBytesV1)
	plan.charge[TextChargeRopeControlV1-1] =
		(dirtyLeafNodes+dirtyInternalNodes)*textMemoryChargeBytesV1(TextRopeNodeBytesV1) +
			dirtyInternalEdges*textMemoryChargeBytesV1(TextRopeEdgeBytesV1) +
			textMemoryChargeBytesV1(TextSemanticReservationBytesV1) +
			textMemoryChargeBytesV1(TextPublishedGenerationBytesV1) +
			textMemoryChargeBytesV1(
				TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1,
			)
	return nil
}

type textCowStageV1 struct {
	plan            *textCowPlanV1
	reservationID   uint64
	cursor          uint32
	newAllocations  []textAllocationV1
	allocationTrace *[]textAllocationV1
	semantic        *textSemanticReservationV1
}

func (stage *textCowStageV1) appendAllocationV1(allocation textAllocationV1) {
	stage.newAllocations = append(stage.newAllocations, allocation)
	if stage.allocationTrace != nil {
		*stage.allocationTrace = append(*stage.allocationTrace, allocation)
	}
}

func (document *DocumentV1) stageTextCowLeavesV1(
	plan *textCowPlanV1,
	reservationID uint64,
	allocationTrace *[]textAllocationV1,
) (*textCowStageV1, error) {
	if document == nil || plan == nil || plan.root == nil || reservationID == 0 ||
		allocationTrace == nil || len(plan.leaves) == 0 {
		return nil, ErrTextInternalInvariantV1
	}
	stage := &textCowStageV1{
		plan: plan, reservationID: reservationID, cursor: document.nextRecordSlot,
		allocationTrace: allocationTrace,
	}
	newPayloadCursor := 0
	newAtomCursor := 0
	nextNewLeaf := 0
	for _, node := range plan.leaves {
		root := node == plan.root
		if node.newLeafIndex >= 0 {
			if node.newLeafIndex != nextNewLeaf ||
				node.newLeafIndex >= len(plan.leafSplice.ranges) {
				return nil, ErrTextInternalInvariantV1
			}
			leafRange := plan.leafSplice.ranges[node.newLeafIndex]
			if leafRange.StartAtom != newAtomCursor ||
				leafRange.EndAtom < leafRange.StartAtom ||
				leafRange.EndAtom > len(plan.leafSplice.atoms) ||
				newPayloadCursor > len(plan.leafSplice.payload) ||
				int(leafRange.Bytes) > len(plan.leafSplice.payload)-newPayloadCursor {
				return nil, ErrTextInternalInvariantV1
			}
			startByte := newPayloadCursor
			endByte := startByte + int(leafRange.Bytes)
			newPayloadCursor = endByte
			newAtomCursor = leafRange.EndAtom
			nextNewLeaf++
			payload := plan.leafSplice.payload[startByte:endByte]
			chunk, err := document.allocateV1(
				TextChunkBytesV1, 64, TextChargeLiveTextV1, reservationID,
			)
			if err != nil {
				return nil, err
			}
			chunk.kind = textAllocationChunkV1
			stage.appendAllocationV1(chunk)
			chunkHandle, err := nextTextRecordHandleV1(&stage.cursor)
			if err != nil {
				return nil, err
			}
			chunk.recordSlot = uint32(chunkHandle)
			stage.newAllocations[len(stage.newAllocations)-1] = chunk
			(*allocationTrace)[len(*allocationTrace)-1] = chunk
			leafAllocation, err := document.allocateV1(
				TextRopeNodeBytesV1, 64, TextChargeRopeControlV1, reservationID,
			)
			if err != nil {
				return nil, err
			}
			leafAllocation.kind = textAllocationNodeV1
			stage.appendAllocationV1(leafAllocation)
			leafHandle, err := nextTextRecordHandleV1(&stage.cursor)
			if err != nil {
				return nil, err
			}
			leafAllocation.recordSlot = uint32(leafHandle)
			stage.newAllocations[len(stage.newAllocations)-1] = leafAllocation
			(*allocationTrace)[len(*allocationTrace)-1] = leafAllocation
			payloadDigest := sha256.Sum256(payload)
			if err := document.writeChunkRecordV1(
				chunk, chunkHandle, leafRange.Bytes, payloadDigest, payload,
			); err != nil {
				return nil, err
			}
			leafMetrics := textLeafMetricsV1(
				payload, leafRange.EndAtom-leafRange.StartAtom,
			)
			if leafMetrics.UTF8Bytes != uint64(leafRange.Bytes) ||
				leafMetrics.Graphemes != uint64(leafRange.EndAtom-leafRange.StartAtom) {
				return nil, ErrTextInternalInvariantV1
			}
			firstParagraphBytes, lastParagraphBytes := textParagraphEdgeBytesV1(payload)
			built := textBuiltNodeV1{
				allocation: leafAllocation, handle: leafHandle, height: 0,
				metrics: leafMetrics, digest: payloadDigest,
				chunkHandle: chunkHandle, usedBytes: leafRange.Bytes,
				chunkAllocation: chunk, root: root,
				firstParagraphBytes: firstParagraphBytes,
				lastParagraphBytes:  lastParagraphBytes,
			}
			if err := document.writeNodeRecordV1(built, root, nil); err != nil {
				return nil, err
			}
			atomLengths, err := textAtomLengthsV1(
				plan.leafSplice.atoms[leafRange.StartAtom:leafRange.EndAtom],
			)
			if err != nil {
				return nil, err
			}
			node.built = built
			node.leaf = textLeafV1{
				allocation: chunk, nodeAllocation: leafAllocation,
				chunkHandle: chunkHandle, nodeHandle: leafHandle, used: leafRange.Bytes,
				metrics: leafMetrics, digest: payloadDigest,
				firstParagraphBytes: firstParagraphBytes,
				lastParagraphBytes:  lastParagraphBytes,
				atomLengths:         atomLengths,
			}
			continue
		}
		if node.old == nil || node.oldLeaf == nil {
			return nil, ErrTextInternalInvariantV1
		}
		if !node.dirty {
			if node.old.root != root {
				return nil, ErrTextInternalInvariantV1
			}
			node.built = *node.old
			node.leaf = *node.oldLeaf
			continue
		}
		leafAllocation, err := document.allocateV1(
			TextRopeNodeBytesV1, 64, TextChargeRopeControlV1, reservationID,
		)
		if err != nil {
			return nil, err
		}
		leafAllocation.kind = textAllocationNodeV1
		stage.appendAllocationV1(leafAllocation)
		leafHandle, err := nextTextRecordHandleV1(&stage.cursor)
		if err != nil {
			return nil, err
		}
		leafAllocation.recordSlot = uint32(leafHandle)
		stage.newAllocations[len(stage.newAllocations)-1] = leafAllocation
		(*allocationTrace)[len(*allocationTrace)-1] = leafAllocation
		built := *node.old
		built.allocation = leafAllocation
		built.handle = leafHandle
		built.root = root
		built.edges = nil
		if err := document.writeNodeRecordV1(built, root, nil); err != nil {
			return nil, err
		}
		leaf := *node.oldLeaf
		leaf.nodeAllocation = leafAllocation
		leaf.nodeHandle = leafHandle
		node.built = built
		node.leaf = leaf
	}
	if nextNewLeaf != len(plan.leafSplice.ranges) ||
		newPayloadCursor != len(plan.leafSplice.payload) ||
		newAtomCursor != len(plan.leafSplice.atoms) {
		return nil, ErrTextInternalInvariantV1
	}
	return stage, nil
}

func (document *DocumentV1) finishTextCowRopeV1(
	stage *textCowStageV1,
	content []byte,
	metrics TextMetricsV1,
	semanticContext textSemanticReservationContextV1,
) (textRopeV1, error) {
	if document == nil || stage == nil || stage.plan == nil || stage.plan.root == nil ||
		stage.reservationID == 0 || stage.allocationTrace == nil {
		return textRopeV1{}, ErrTextInternalInvariantV1
	}
	plan := stage.plan
	var materialize func(*textCowNodeV1) (textBuiltNodeV1, error)
	materialize = func(node *textCowNodeV1) (textBuiltNodeV1, error) {
		if node == nil {
			return textBuiltNodeV1{}, ErrTextInternalInvariantV1
		}
		if node.leafV1() {
			if node.built.handle == 0 {
				return textBuiltNodeV1{}, ErrTextInternalInvariantV1
			}
			return node.built, nil
		}
		children := make([]textBuiltNodeV1, len(node.children))
		for index, child := range node.children {
			built, err := materialize(child)
			if err != nil {
				return textBuiltNodeV1{}, err
			}
			children[index] = built
		}
		root := node == plan.root
		if !node.dirty {
			if node.old == nil || node.old.root != root ||
				len(node.old.children) != len(children) || len(node.old.edges) != len(children) {
				return textBuiltNodeV1{}, ErrTextInternalInvariantV1
			}
			for index := range children {
				if node.old.children[index].handle != children[index].handle {
					return textBuiltNodeV1{}, ErrTextInternalInvariantV1
				}
			}
			node.built = *node.old
			return node.built, nil
		}
		allocation, err := document.allocateV1(
			TextRopeNodeBytesV1, 64, TextChargeRopeControlV1, stage.reservationID,
		)
		if err != nil {
			return textBuiltNodeV1{}, err
		}
		allocation.kind = textAllocationNodeV1
		stage.appendAllocationV1(allocation)
		handle, err := nextTextRecordHandleV1(&stage.cursor)
		if err != nil {
			return textBuiltNodeV1{}, err
		}
		allocation.recordSlot = uint32(handle)
		stage.newAllocations[len(stage.newAllocations)-1] = allocation
		(*stage.allocationTrace)[len(*stage.allocationTrace)-1] = allocation
		edges := make([]textAllocationV1, len(children))
		for index := range children {
			edgeHandle, err := nextTextRecordHandleV1(&stage.cursor)
			if err != nil {
				return textBuiltNodeV1{}, err
			}
			edge, err := document.allocateV1(
				TextRopeEdgeBytesV1, 64, TextChargeRopeControlV1, stage.reservationID,
			)
			if err != nil {
				return textBuiltNodeV1{}, err
			}
			edge.kind = textAllocationEdgeV1
			edge.recordSlot = uint32(edgeHandle)
			edges[index] = edge
			stage.appendAllocationV1(edge)
		}
		built := buildTextInternalNodeV1(allocation, handle, children)
		built.edges = append([]textAllocationV1(nil), edges...)
		built.root = root
		if err := document.writeNodeRecordV1(built, root, edges); err != nil {
			return textBuiltNodeV1{}, err
		}
		if err := document.writeEdgeRecordsV1(built, children, edges); err != nil {
			return textBuiltNodeV1{}, err
		}
		node.built = built
		return built, nil
	}
	builtRoot, err := materialize(plan.root)
	if err != nil {
		return textRopeV1{}, err
	}
	if builtRoot.metrics != metrics || builtRoot.handle == 0 {
		return textRopeV1{}, ErrTextInternalInvariantV1
	}
	semantic, err := document.buildTextSemanticReservationV1(
		&stage.cursor, stage.reservationID, semanticContext,
	)
	if err != nil {
		return textRopeV1{}, err
	}
	stage.semantic = semantic
	stage.appendAllocationV1(semantic.allocation)
	published, err := document.allocateV1(
		TextPublishedGenerationBytesV1, 64, TextChargeRopeControlV1,
		stage.reservationID,
	)
	if err != nil {
		return textRopeV1{}, err
	}
	published.kind = textAllocationPublishedV1
	stage.appendAllocationV1(published)
	readers, err := document.allocateV1(
		TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1,
		64, TextChargeRopeControlV1, stage.reservationID,
	)
	if err != nil {
		return textRopeV1{}, err
	}
	readers.kind = textAllocationReaderRegistryV1
	stage.appendAllocationV1(readers)
	root := textRopeV1{
		metrics: metrics, leafCount: uint32(len(plan.leaves)),
		nodeCount: plan.nodeCount, edgeCount: plan.edgeCount,
		digest: TextDocumentContentDigestV1(
			document.config.Flags, TextProfileDigestV1(),
			document.identity.PrivacyDescriptorDigest, content,
		),
		charge: plan.charge, reservation: stage.reservationID,
		rootHandle: builtRoot.handle, published: published, readers: readers,
		semantic: semantic,
		nextSlot: stage.cursor, tree: &builtRoot,
		newAllocations: append([]textAllocationV1(nil), stage.newAllocations...),
	}
	root.leaves = make([]textLeafV1, len(plan.leaves))
	for index, leaf := range plan.leaves {
		root.leaves[index] = leaf.leaf
	}
	var appendTreeAllocations func(*textCowNodeV1)
	appendTreeAllocations = func(node *textCowNodeV1) {
		if node.leafV1() {
			root.allocations = append(
				root.allocations, node.built.chunkAllocation, node.built.allocation,
			)
			return
		}
		for _, child := range node.children {
			appendTreeAllocations(child)
		}
		root.allocations = append(root.allocations, node.built.allocation)
		root.allocations = append(root.allocations, node.built.edges...)
	}
	appendTreeAllocations(plan.root)
	root.allocations = append(root.allocations, semantic.allocation, published, readers)
	seen := make(map[uint64]struct{}, len(root.allocations))
	for _, allocation := range root.allocations {
		if allocation.token == 0 {
			return textRopeV1{}, ErrTextInternalInvariantV1
		}
		if _, duplicate := seen[allocation.token]; duplicate {
			return textRopeV1{}, ErrTextInternalInvariantV1
		}
		seen[allocation.token] = struct{}{}
	}
	root.reclaimOrder = append(root.reclaimOrder, readers, published, semantic.allocation)
	var appendReclaim func(*textCowNodeV1)
	appendReclaim = func(node *textCowNodeV1) {
		if node.leafV1() {
			root.reclaimOrder = append(
				root.reclaimOrder, node.built.chunkAllocation, node.built.allocation,
			)
			return
		}
		for index := len(node.children) - 1; index >= 0; index-- {
			appendReclaim(node.children[index])
		}
		for index := len(node.built.edges) - 1; index >= 0; index-- {
			root.reclaimOrder = append(root.reclaimOrder, node.built.edges[index])
		}
		root.reclaimOrder = append(root.reclaimOrder, node.built.allocation)
	}
	appendReclaim(plan.root)
	if len(root.reclaimOrder) != len(root.allocations) {
		return textRopeV1{}, ErrTextInternalInvariantV1
	}
	return root, nil
}
