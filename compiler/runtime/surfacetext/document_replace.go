package surfacetext

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"sync/atomic"
	"unsafe"
)

func (document *DocumentV1) ReplaceV1(
	start uint64,
	end uint64,
	replacement []byte,
	kind TextHistoryKindV1,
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
	if kind < TextHistoryTypeV1 || kind > TextHistoryIMECommitV1 ||
		!context.validV1(document.identity) {
		return document.snapshotLockedV1(), TextStatusInvalidV1
	}
	if context.MonotonicNS > math.MaxUint64-TextSemanticReservationDeadlineNSV1 {
		return document.snapshotLockedV1(), TextStatusProcessLimitV1
	}
	oldBytes := document.bytesLockedV1()
	if document.corrupt {
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	if start > end || end > uint64(len(oldBytes)) {
		return document.snapshotLockedV1(), TextStatusInvalidV1
	}
	if document.root.metrics.UTF8Bytes != uint64(len(oldBytes)) {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	startGrapheme, startErr := textGraphemeOrdinalInRopeV1(document.root, start)
	_, endErr := textGraphemeOrdinalInRopeV1(document.root, end)
	if startErr != nil || endErr != nil {
		if errors.Is(startErr, ErrTextInvalidBoundaryV1) ||
			errors.Is(endErr, ErrTextInvalidBoundaryV1) {
			return document.snapshotLockedV1(), TextStatusInvalidV1
		}
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	replacement = normalizeLineEndingsV1(replacement)
	newBytes := make([]byte, 0, len(oldBytes)-int(end-start)+len(replacement))
	newBytes = append(newBytes, oldBytes[:start]...)
	newBytes = append(newBytes, replacement...)
	newBytes = append(newBytes, oldBytes[end:]...)
	if bytesEqualV1(newBytes, oldBytes) {
		return document.snapshotLockedV1(), TextStatusOKV1
	}
	atoms, metrics, err := segmentTextV1(newBytes)
	if err != nil {
		return document.snapshotLockedV1(), statusFromTextErrorV1(err)
	}
	if document.documentGeneration == TextSourceGenerationMaximumV1 ||
		document.snapshotGeneration == TextSourceGenerationMaximumV1 ||
		document.snapshotGeneration == textControlEpochMaximumV1 {
		if err := document.exhaustAdmissionLockedV1(); err != nil {
			document.failStopLockedV1()
			return document.snapshotLockedV1(), TextStatusCorruptV1
		}
		return document.snapshotLockedV1(), TextStatusProcessLimitV1
	}
	caretByte := start + uint64(len(replacement))
	caretGrapheme, err := textGraphemeOrdinalAtByteV1(atoms, caretByte)
	if err != nil {
		return document.snapshotLockedV1(), statusFromTextErrorV1(err)
	}
	proposedSelection := collapsedTextSelectionV1(
		document.documentGeneration+1, caretByte, caretGrapheme,
	)
	leafPlan, err := planTextLeafSpliceV1(document.root, oldBytes, start, end, replacement)
	if err != nil {
		return document.snapshotLockedV1(), statusFromTextErrorV1(err)
	}
	cowPlan, err := planTextCowSpliceV1(document.root, leafPlan)
	if err != nil {
		return document.snapshotLockedV1(), statusFromTextErrorV1(err)
	}
	charge := cowPlan.charge
	deleted := append([]byte(nil), oldBytes[start:end]...)
	historyPayload := uint64(len(deleted) + len(replacement))
	historyCharge, err := textHistoryChargeV1(uint64(len(deleted)), uint64(len(replacement)))
	if err != nil {
		return document.snapshotLockedV1(), TextStatusProcessLimitV1
	}
	charge[TextChargeHistoryV1-1] = historyCharge
	scratch := textScratchChargeV1(uint64(len(newBytes)), uint64(len(atoms)))
	charge[TextChargeTransactionScratchV1-1] = scratch
	reservation, status := document.governor.ReserveV1(document.identity.Ordinal, charge)
	if status != TextStatusOKV1 {
		return document.snapshotLockedV1(), status
	}
	allocationTrace := make([]textAllocationV1, 0)
	cowStage, err := document.stageTextCowLeavesV1(
		cowPlan, reservation.ID, &allocationTrace,
	)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	if document.nextHistoryID == math.MaxUint64 {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			ErrTextGenerationLimitV1, TextStatusInvalidV1,
		)
	}
	historyAllocationCount :=
		3 + int((historyPayload+TextLeafPayloadBytesV1-1)/TextLeafPayloadBytesV1)
	historyAllocations := make([]textAllocationV1, 0, historyAllocationCount)
	historyStart := len(historyAllocations)
	deletedBlob, err := document.buildHistoryBlobV1(
		deleted, &cowStage.cursor, &historyAllocations, reservation.ID,
	)
	allocationTrace = append(allocationTrace, historyAllocations[historyStart:]...)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	historyStart = len(historyAllocations)
	insertedBlob, err := document.buildHistoryBlobV1(
		replacement, &cowStage.cursor, &historyAllocations, reservation.ID,
	)
	allocationTrace = append(allocationTrace, historyAllocations[historyStart:]...)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	historyHandle, err := nextTextRecordHandleV1(&cowStage.cursor)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	historyAllocation, err := document.allocateV1(
		TextHistoryEntryBytesV1, 64, TextChargeHistoryV1, reservation.ID,
	)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	historyAllocation.kind = textAllocationHistoryV1
	historyAllocation.recordSlot = uint32(historyHandle)
	historyAllocations = append(historyAllocations, historyAllocation)
	allocationTrace = append(allocationTrace, historyAllocation)
	proposedHistory := document.history.cloneV1()
	groupID := proposedHistory.nextGroupID
	flags := uint32(0)
	if !document.coalescingClosed && proposedHistory.canCoalesceTypeV1(
		start, deleted, replacement, kind, document.selection, context,
	) {
		groupID = proposedHistory.undo[len(proposedHistory.undo)-1].GroupID
		flags = 1
	}
	entry := textHistoryEntryV1{
		RecordHandle: historyHandle,
		HistoryID:    document.nextHistoryID, GroupID: groupID, Flags: flags,
		BeforeGeneration: document.documentGeneration,
		AfterGeneration:  document.documentGeneration + 1,
		Kind:             kind, Start: start, StartGrapheme: startGrapheme,
		DeletedBytes: uint64(len(deleted)), InsertedBytes: uint64(len(replacement)),
		DeletedBlob: deletedBlob, InsertedBlob: insertedBlob,
		InsertedContainsLF: bytesContainV1(replacement, '\n'),
		BeforeSelection:    document.selection, AfterSelection: proposedSelection,
		Allocation:    historyAllocation,
		Allocations:   append([]textAllocationV1(nil), historyAllocations...),
		ChargeBytes:   historyCharge,
		ReservationID: reservation.ID,
		EditorEpoch:   context.EditorEpoch, PrivacyDescriptorDigest: context.PrivacyDescriptorDigest,
		Script: context.Script, Direction: context.Direction,
		FirstEventMonotonicNS: context.MonotonicNS, LastEventMonotonicNS: context.MonotonicNS,
	}
	if err = document.writeHistoryEntryRecordV1(entry, deleted, replacement); err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	if err = document.validateStagedHistoryEntryV1(
		entry, deleted, replacement,
	); err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	removed, err := proposedHistory.pushUndoWithRemovedV1(entry)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	semanticContext := textSemanticReservationContextV1{
		windowHandle: document.config.WindowHandle, semanticID: document.config.SemanticID,
		documentGeneration: document.documentGeneration + 1,
		requiredEventMask: textSemanticEventMaskV1(
			document.selection, proposedSelection, true,
		),
		deadlineMonotonicNS: context.MonotonicNS + TextSemanticReservationDeadlineNSV1,
	}
	stagedRoot, err := document.finishTextCowRopeV1(
		cowStage, newBytes, metrics, semanticContext,
	)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, cowStage.semantic, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	newHandle, err := document.previewHandleV1()
	if err == nil {
		err = document.writePublishedGenerationV1(
			stagedRoot, newHandle, document.documentGeneration+1,
			document.snapshotGeneration+1,
			proposedSelection, proposedHistory,
		)
	}
	if err == nil {
		err = document.validatePublishedGenerationV1(
			stagedRoot, newHandle, document.documentGeneration+1,
			document.snapshotGeneration+1, proposedSelection, proposedHistory,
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
			stagedRoot, newHandle, document.documentGeneration+1,
			document.snapshotGeneration+1, proposedSelection, proposedHistory,
			stagedReaders,
		)
	}
	oldControl := document.control.Load()
	oldEpoch := textDocumentControlEpochV1(oldControl)
	if oldEpoch == textControlEpochMaximumV1 {
		err = ErrTextGenerationLimitV1
	}
	stagedRegistered := false
	if err == nil && document.fault != TextFaultBeforePublicationV1 {
		err = document.registerRootAllocationsV1(stagedRoot)
		stagedRegistered = err == nil
	}
	if err == nil && document.fault != TextFaultBeforePublicationV1 {
		err = document.publishTextSemanticReservationV1(stagedRoot.semantic)
	}
	if err != nil || document.fault == TextFaultBeforePublicationV1 {
		if rollbackErr := document.rollbackUnpublishedV1(
			reservation, allocationTrace, stagedRoot.semantic,
			stagedRegistered, stagedRoot,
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
	document.documentGeneration++
	document.snapshotGeneration++
	document.publicationHandle = newHandle
	document.selection = proposedSelection
	document.nextHistoryID++
	document.coalescingClosed = false
	scrubRemovedHistoryPayloadsV1(&document.history, removed)
	document.history = proposedHistory
	document.currentReaders = stagedReaders
	document.reservations = append(document.reservations, reservation)
	newReservationIndex := len(document.reservations) - 1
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
	var scratchVector TextChargeVectorV1
	scratchVector[TextChargeTransactionScratchV1-1] = scratch
	if status = document.releasePartV1(newReservationIndex, scratchVector); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), status
	}
	document.retired = append(document.retired, textRetiredGenerationV1{
		publicationHandle: oldReaders.publicationHandle,
		root:              oldRoot,
		readers:           oldReaders,
	})
	if status = document.reclaimRetiredLockedV1(); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), status
	}
	for _, oldEntry := range removed {
		if len(oldEntry.Allocations) != 0 {
			if err := document.scrubDropAllocationsV1(oldEntry.Allocations); err != nil {
				document.failStopLockedV1()
				return document.snapshotLockedV1(), TextStatusCorruptV1
			}
			var historyCharge TextChargeVectorV1
			historyCharge[TextChargeHistoryV1-1] = oldEntry.ChargeBytes
			if status = document.releaseReservationPartV1(
				oldEntry.ReservationID, historyCharge,
			); status != TextStatusOKV1 {
				document.failStopLockedV1()
				return document.snapshotLockedV1(), status
			}
		}
	}
	return document.snapshotLockedV1(), TextStatusOKV1
}

// UndoV1 publishes the state before the newest complete history group.
func (document *DocumentV1) UndoV1(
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
	proposedHistory := document.history.cloneV1()
	group, err := proposedHistory.undoV1()
	if err != nil {
		return document.snapshotLockedV1(), TextStatusStaleGenerationV1
	}
	oldContent := document.bytesLockedV1()
	if document.corrupt {
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	content, err := document.applyHistoryGroupV1(oldContent, group, true)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	selection := group[0].BeforeSelection
	selection.Generation = document.documentGeneration + 1
	return document.publishHistoryReplayLockedV1(
		content, selection, proposedHistory, context,
	)
}

// RedoV1 publishes the state after the newest complete redo group.
func (document *DocumentV1) RedoV1(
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
	proposedHistory := document.history.cloneV1()
	group, err := proposedHistory.redoV1()
	if err != nil {
		return document.snapshotLockedV1(), TextStatusStaleGenerationV1
	}
	oldContent := document.bytesLockedV1()
	if document.corrupt {
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	content, err := document.applyHistoryGroupV1(oldContent, group, false)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	selection := group[len(group)-1].AfterSelection
	selection.Generation = document.documentGeneration + 1
	return document.publishHistoryReplayLockedV1(
		content, selection, proposedHistory, context,
	)
}

func (document *DocumentV1) applyHistoryGroupV1(
	content []byte,
	group []textHistoryEntryV1,
	undo bool,
) ([]byte, error) {
	if document == nil || len(group) == 0 {
		return nil, ErrTextStaleHandleV1
	}
	result := append([]byte(nil), content...)
	apply := func(entry textHistoryEntryV1, reverse bool) error {
		deleted, err := document.readHistoryBlobV1(entry.DeletedBlob)
		if err != nil {
			return err
		}
		inserted, err := document.readHistoryBlobV1(entry.InsertedBlob)
		if err != nil {
			return err
		}
		if err := document.validateHistoryEntryRecordV1(entry, deleted, inserted); err != nil {
			return err
		}
		expected := deleted
		replacement := inserted
		if reverse {
			expected, replacement = inserted, deleted
		}
		if entry.Start > uint64(len(result)) || uint64(len(expected)) > uint64(len(result))-entry.Start {
			return ErrTextInternalInvariantV1
		}
		end := entry.Start + uint64(len(expected))
		if !bytesEqualV1(result[entry.Start:end], expected) {
			return ErrTextInternalInvariantV1
		}
		next := make([]byte, 0, len(result)-len(expected)+len(replacement))
		next = append(next, result[:entry.Start]...)
		next = append(next, replacement...)
		next = append(next, result[end:]...)
		result = next
		return nil
	}
	if undo {
		for index := len(group) - 1; index >= 0; index-- {
			if err := apply(group[index], true); err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	for _, entry := range group {
		if err := apply(entry, false); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func textHistoryReplaySpliceV1(
	oldContent []byte,
	newContent []byte,
	oldRoot textRopeV1,
	newAtoms []textAtomV1,
) (uint64, uint64, []byte, error) {
	if uint64(len(oldContent)) != oldRoot.metrics.UTF8Bytes {
		return 0, 0, nil, ErrTextInternalInvariantV1
	}
	oldGraphemes, err := textGraphemeOrdinalInRopeV1(
		oldRoot, oldRoot.metrics.UTF8Bytes,
	)
	if err != nil || oldGraphemes != oldRoot.metrics.Graphemes {
		return 0, 0, nil, ErrTextInternalInvariantV1
	}
	var newBytes uint64
	for _, atomBytes := range newAtoms {
		if atomBytes == 0 || uint64(atomBytes) > TextGraphemeUTF8LimitV1 ||
			newBytes > math.MaxUint64-uint64(atomBytes) {
			return 0, 0, nil, ErrTextInternalInvariantV1
		}
		newBytes += uint64(atomBytes)
	}
	if newBytes != uint64(len(newContent)) {
		return 0, 0, nil, ErrTextInternalInvariantV1
	}
	oldLeafIndex := 0
	oldAtomIndex := 0
	nextOldAtom := func() (uint16, bool) {
		for oldLeafIndex < len(oldRoot.leaves) {
			leafAtoms := oldRoot.leaves[oldLeafIndex].atomLengths
			if oldAtomIndex < len(leafAtoms) {
				atomBytes := leafAtoms[oldAtomIndex]
				oldAtomIndex++
				return atomBytes, true
			}
			oldLeafIndex++
			oldAtomIndex = 0
		}
		return 0, false
	}
	var oldPrefixOrdinal uint64
	newPrefixIndex := 0
	oldPrefixByte := 0
	newPrefixByte := 0
	for oldPrefixOrdinal < oldGraphemes && newPrefixIndex < len(newAtoms) {
		oldAtomBytes, ok := nextOldAtom()
		if !ok {
			return 0, 0, nil, ErrTextInternalInvariantV1
		}
		oldLength := int(oldAtomBytes)
		newLength := int(newAtoms[newPrefixIndex])
		if oldLength > len(oldContent)-oldPrefixByte ||
			newLength > len(newContent)-newPrefixByte {
			return 0, 0, nil, ErrTextInternalInvariantV1
		}
		if oldLength != newLength ||
			!bytesEqualV1(
				oldContent[oldPrefixByte:oldPrefixByte+oldLength],
				newContent[newPrefixByte:newPrefixByte+newLength],
			) {
			break
		}
		oldPrefixByte += oldLength
		newPrefixByte += newLength
		oldPrefixOrdinal++
		newPrefixIndex++
	}
	oldLeafIndex = len(oldRoot.leaves) - 1
	oldAtomIndex = len(oldRoot.leaves[oldLeafIndex].atomLengths)
	previousOldAtom := func() (uint16, bool) {
		for oldLeafIndex >= 0 {
			leafAtoms := oldRoot.leaves[oldLeafIndex].atomLengths
			if oldAtomIndex > 0 {
				oldAtomIndex--
				atomBytes := leafAtoms[oldAtomIndex]
				return atomBytes, true
			}
			oldLeafIndex--
			if oldLeafIndex >= 0 {
				oldAtomIndex = len(oldRoot.leaves[oldLeafIndex].atomLengths)
			}
		}
		return 0, false
	}
	oldSuffixOrdinal := oldGraphemes
	newSuffixIndex := len(newAtoms)
	oldSuffixByte := len(oldContent)
	newSuffixByte := len(newContent)
	for oldSuffixOrdinal > oldPrefixOrdinal && newSuffixIndex > newPrefixIndex {
		oldAtomBytes, ok := previousOldAtom()
		if !ok {
			return 0, 0, nil, ErrTextInternalInvariantV1
		}
		oldLength := int(oldAtomBytes)
		newLength := int(newAtoms[newSuffixIndex-1])
		if oldLength > oldSuffixByte || newLength > newSuffixByte {
			return 0, 0, nil, ErrTextInternalInvariantV1
		}
		oldStart := oldSuffixByte - oldLength
		newStart := newSuffixByte - newLength
		if oldLength != newLength ||
			!bytesEqualV1(
				oldContent[oldStart:oldSuffixByte],
				newContent[newStart:newSuffixByte],
			) {
			break
		}
		oldSuffixByte = oldStart
		newSuffixByte = newStart
		oldSuffixOrdinal--
		newSuffixIndex--
	}
	if oldPrefixByte != newPrefixByte ||
		len(oldContent)-oldSuffixByte != len(newContent)-newSuffixByte ||
		oldPrefixByte > oldSuffixByte || newPrefixByte > newSuffixByte ||
		!bytesEqualV1(oldContent[:oldPrefixByte], newContent[:newPrefixByte]) ||
		!bytesEqualV1(oldContent[oldSuffixByte:], newContent[newSuffixByte:]) {
		return 0, 0, nil, ErrTextInternalInvariantV1
	}
	replacement := newContent[newPrefixByte:newSuffixByte]
	if oldPrefixByte+len(replacement)+len(oldContent)-oldSuffixByte != len(newContent) {
		return 0, 0, nil, ErrTextInternalInvariantV1
	}
	return uint64(oldPrefixByte), uint64(oldSuffixByte), replacement, nil
}

func (document *DocumentV1) publishHistoryReplayLockedV1(
	content []byte,
	selection TextSelectionV1,
	proposedHistory textHistoryV1,
	context TextEditContextV1,
) (TextDocumentSnapshotV1, TextStatusV1) {
	if document.documentGeneration == TextSourceGenerationMaximumV1 ||
		document.snapshotGeneration == TextSourceGenerationMaximumV1 ||
		document.snapshotGeneration == textControlEpochMaximumV1 {
		if err := document.exhaustAdmissionLockedV1(); err != nil {
			document.failStopLockedV1()
			return document.snapshotLockedV1(), TextStatusCorruptV1
		}
		return document.snapshotLockedV1(), TextStatusProcessLimitV1
	}
	if document.currentReaders == nil || !document.currentReaders.admission {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	atoms, metrics, err := segmentTextV1(content)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	oldContent := document.bytesLockedV1()
	if document.corrupt {
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	oldMetrics, err := textMetricsForContentV1(oldContent)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	if oldMetrics != document.root.metrics {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	start, end, replacement, err := textHistoryReplaySpliceV1(
		oldContent, content, document.root, atoms,
	)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	leafPlan, err := planTextLeafSpliceV1(
		document.root, oldContent, start, end, replacement,
	)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	cowPlan, err := planTextCowSpliceV1(document.root, leafPlan)
	if err != nil {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	charge := cowPlan.charge
	scratch := textScratchChargeV1(uint64(len(content)), uint64(len(atoms)))
	charge[TextChargeTransactionScratchV1-1] = scratch
	reservation, status := document.governor.ReserveV1(document.identity.Ordinal, charge)
	if status != TextStatusOKV1 {
		return document.snapshotLockedV1(), status
	}
	allocationTrace := make([]textAllocationV1, 0)
	cowStage, err := document.stageTextCowLeavesV1(
		cowPlan, reservation.ID, &allocationTrace,
	)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, nil, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	semanticContext := textSemanticReservationContextV1{
		windowHandle: document.config.WindowHandle, semanticID: document.config.SemanticID,
		documentGeneration: document.documentGeneration + 1,
		requiredEventMask: textSemanticEventMaskV1(
			document.selection, selection, true,
		),
		deadlineMonotonicNS: context.MonotonicNS + TextSemanticReservationDeadlineNSV1,
	}
	stagedRoot, err := document.finishTextCowRopeV1(
		cowStage, content, metrics, semanticContext,
	)
	if err != nil {
		return document.snapshotLockedV1(), document.rollbackUnpublishedStatusLockedV1(
			reservation, allocationTrace, cowStage.semantic, false, textRopeV1{},
			err, TextStatusInvalidV1,
		)
	}
	newHandle, err := document.previewHandleV1()
	if err == nil {
		err = document.writePublishedGenerationV1(
			stagedRoot, newHandle, document.documentGeneration+1,
			document.snapshotGeneration+1,
			selection, proposedHistory,
		)
	}
	if err == nil {
		err = document.validatePublishedGenerationV1(
			stagedRoot, newHandle, document.documentGeneration+1,
			document.snapshotGeneration+1, selection, proposedHistory,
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
			stagedRoot, newHandle, document.documentGeneration+1,
			document.snapshotGeneration+1, selection, proposedHistory,
			stagedReaders,
		)
	}
	oldControl := document.control.Load()
	oldEpoch := textDocumentControlEpochV1(oldControl)
	if oldEpoch == textControlEpochMaximumV1 {
		err = ErrTextGenerationLimitV1
	}
	stagedRegistered := false
	if err == nil && document.fault != TextFaultBeforePublicationV1 {
		err = document.registerRootAllocationsV1(stagedRoot)
		stagedRegistered = err == nil
	}
	if err == nil && document.fault != TextFaultBeforePublicationV1 {
		err = document.publishTextSemanticReservationV1(stagedRoot.semantic)
	}
	if err != nil || document.fault == TextFaultBeforePublicationV1 {
		if rollbackErr := document.rollbackUnpublishedV1(
			reservation, allocationTrace, stagedRoot.semantic,
			stagedRegistered, stagedRoot,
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
	if !oldReaders.closeAdmissionV1() {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), TextStatusCorruptV1
	}
	document.commitHandleV1()
	document.root = stagedRoot
	document.nextRecordSlot = stagedRoot.nextSlot
	document.documentGeneration++
	document.snapshotGeneration++
	document.publicationHandle = newHandle
	document.selection = selection
	document.history = proposedHistory
	document.coalescingClosed = true
	document.currentReaders = stagedReaders
	document.reservations = append(document.reservations, reservation)
	newReservationIndex := len(document.reservations) - 1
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
	var scratchVector TextChargeVectorV1
	scratchVector[TextChargeTransactionScratchV1-1] = scratch
	if status = document.releasePartV1(newReservationIndex, scratchVector); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), status
	}
	document.retired = append(document.retired, textRetiredGenerationV1{
		publicationHandle: oldReaders.publicationHandle,
		root:              oldRoot,
		readers:           oldReaders,
	})
	if status = document.reclaimRetiredLockedV1(); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return document.snapshotLockedV1(), status
	}
	return document.snapshotLockedV1(), TextStatusOKV1
}

func collapsedTextSelectionV1(
	generation uint64,
	byteOffset uint64,
	graphemeOrdinal uint64,
) TextSelectionV1 {
	position := TextPositionV1{
		ByteOffset: byteOffset, GraphemeOrdinal: graphemeOrdinal,
		Affinity: TextAffinityDownstreamV1,
	}
	return TextSelectionV1{Generation: generation, Anchor: position, Focus: position}
}

func textGraphemeOrdinalInRopeV1(root textRopeV1, offset uint64) (uint64, error) {
	if offset > root.metrics.UTF8Bytes {
		return 0, ErrTextInvalidBoundaryV1
	}
	if len(root.leaves) == 0 || root.leafCount != uint32(len(root.leaves)) {
		return 0, ErrTextInternalInvariantV1
	}
	var byteCursor uint64
	var graphemeCursor uint64
	found := offset == 0
	var ordinal uint64
	for _, leaf := range root.leaves {
		if leaf.metrics.UTF8Bytes != uint64(leaf.used) ||
			leaf.metrics.Graphemes != uint64(len(leaf.atomLengths)) {
			return 0, ErrTextInternalInvariantV1
		}
		var leafBytes uint64
		for _, atomBytes := range leaf.atomLengths {
			if atomBytes == 0 || uint64(atomBytes) > TextGraphemeUTF8LimitV1 ||
				byteCursor > math.MaxUint64-uint64(atomBytes) {
				return 0, ErrTextInternalInvariantV1
			}
			leafBytes += uint64(atomBytes)
			byteCursor += uint64(atomBytes)
			graphemeCursor++
			if byteCursor == offset {
				found = true
				ordinal = graphemeCursor
			}
		}
		if leafBytes != uint64(leaf.used) {
			return 0, ErrTextInternalInvariantV1
		}
	}
	if byteCursor != root.metrics.UTF8Bytes ||
		graphemeCursor != root.metrics.Graphemes {
		return 0, ErrTextInternalInvariantV1
	}
	if !found {
		return 0, ErrTextInvalidBoundaryV1
	}
	return ordinal, nil
}

func textGraphemeOrdinalAtByteV1(atoms []textAtomV1, offset uint64) (uint64, error) {
	if offset == 0 {
		return 0, nil
	}
	var byteCursor uint64
	for index, atomBytes := range atoms {
		if atomBytes == 0 || uint64(atomBytes) > TextGraphemeUTF8LimitV1 ||
			byteCursor > math.MaxUint64-uint64(atomBytes) {
			return 0, ErrTextInternalInvariantV1
		}
		byteCursor += uint64(atomBytes)
		if byteCursor == offset {
			return uint64(index + 1), nil
		}
		if byteCursor > offset {
			return 0, ErrTextInvalidBoundaryV1
		}
	}
	return 0, ErrTextInvalidBoundaryV1
}

func validTextSelectionV1(selection TextSelectionV1) bool {
	validAffinity := func(affinity TextAffinityV1) bool {
		return affinity == TextAffinityUpstreamV1 || affinity == TextAffinityDownstreamV1
	}
	return selection.Generation != 0 &&
		selection.Generation <= TextSourceGenerationMaximumV1 &&
		selection.Flags&^TextSelectionUserInitiatedFlagV1 == 0 &&
		validAffinity(selection.Anchor.Affinity) &&
		validAffinity(selection.Focus.Affinity)
}

func writeTextSelectionRecordV1(block []byte, selection TextSelectionV1) error {
	if len(block) != int(TextSelectionBytesV1) || !validTextSelectionV1(selection) {
		return ErrTextInternalInvariantV1
	}
	for index := range block {
		block[index] = 0
	}
	binary.LittleEndian.PutUint64(block[0:8], selection.Generation)
	binary.LittleEndian.PutUint64(block[8:16], selection.Anchor.ByteOffset)
	binary.LittleEndian.PutUint64(block[16:24], selection.Anchor.GraphemeOrdinal)
	binary.LittleEndian.PutUint32(block[24:28], uint32(selection.Anchor.Affinity))
	binary.LittleEndian.PutUint64(block[32:40], selection.Focus.ByteOffset)
	binary.LittleEndian.PutUint64(block[40:48], selection.Focus.GraphemeOrdinal)
	binary.LittleEndian.PutUint32(block[48:52], uint32(selection.Focus.Affinity))
	binary.LittleEndian.PutUint32(block[56:60], selection.Flags)
	return nil
}

func decodeTextSelectionRecordV1(block []byte) TextSelectionV1 {
	if len(block) != int(TextSelectionBytesV1) {
		return TextSelectionV1{}
	}
	return TextSelectionV1{
		Generation: binary.LittleEndian.Uint64(block[0:8]),
		Anchor: TextPositionV1{
			ByteOffset:      binary.LittleEndian.Uint64(block[8:16]),
			GraphemeOrdinal: binary.LittleEndian.Uint64(block[16:24]),
			Affinity:        TextAffinityV1(binary.LittleEndian.Uint32(block[24:28])),
		},
		Focus: TextPositionV1{
			ByteOffset:      binary.LittleEndian.Uint64(block[32:40]),
			GraphemeOrdinal: binary.LittleEndian.Uint64(block[40:48]),
			Affinity:        TextAffinityV1(binary.LittleEndian.Uint32(block[48:52])),
		},
		Flags: binary.LittleEndian.Uint32(block[56:60]),
	}
}

func bytesEqualV1(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func bytesContainV1(data []byte, value byte) bool {
	for _, observed := range data {
		if observed == value {
			return true
		}
	}
	return false
}

func (document *DocumentV1) previewHandleV1() (uint64, error) {
	if document.nextHandleSlot == math.MaxUint32 {
		return 0, ErrTextGenerationLimitV1
	}
	return uint64(1)<<32 | uint64(document.nextHandleSlot), nil
}

func (document *DocumentV1) commitHandleV1() {
	document.nextHandleSlot++
}

func textSemanticControlV1(state uint8, generation uint64) uint64 {
	return uint64(state) | generation<<16
}

func textSemanticSlotCountV1(mask uint32) uint32 {
	var count uint32
	for mask != 0 {
		mask &= mask - 1
		count++
	}
	return count
}

func textSemanticEventMaskV1(
	before TextSelectionV1,
	after TextSelectionV1,
	textChanged bool,
) uint32 {
	var mask uint32
	if textChanged {
		mask |= textSemanticEventTextChangedV1
	}
	if before.Anchor != after.Anchor || before.Focus != after.Focus || before.Flags != after.Flags {
		mask |= textSemanticEventSelectionChangedV1
	}
	if after.Anchor == after.Focus &&
		(before.Anchor != after.Anchor || before.Focus != after.Focus) {
		mask |= textSemanticEventCaretMovedV1
	}
	return mask
}

func (document *DocumentV1) buildTextSemanticReservationV1(
	cursor *uint32,
	reservationID uint64,
	context textSemanticReservationContextV1,
) (*textSemanticReservationV1, error) {
	allowedMask := textSemanticEventTextChangedV1 |
		textSemanticEventSelectionChangedV1 | textSemanticEventCaretMovedV1
	slotCount := textSemanticSlotCountV1(context.requiredEventMask)
	if document == nil || cursor == nil || reservationID == 0 ||
		context.windowHandle == 0 || context.semanticID == 0 ||
		context.documentGeneration == 0 ||
		context.documentGeneration > TextSourceGenerationMaximumV1 ||
		context.requiredEventMask == 0 || context.requiredEventMask&^allowedMask != 0 ||
		slotCount == 0 || slotCount > TextSemanticEventQueueLimitV1 ||
		context.deadlineMonotonicNS == 0 ||
		document.semanticCredits > TextSemanticEventQueueLimitV1-slotCount {
		return nil, ErrTextMemoryLimitV1
	}
	allocation, err := document.allocateV1(
		TextSemanticReservationBytesV1, 64, TextChargeRopeControlV1, reservationID,
	)
	if err != nil {
		return nil, err
	}
	allocation.kind = textAllocationSemanticReservationV1
	handle, err := nextTextRecordHandleV1(cursor)
	if err != nil {
		return nil, errors.Join(err, document.scrubDropV1(allocation))
	}
	allocation.recordSlot = uint32(handle)
	reservation := &textSemanticReservationV1{
		document: document, allocation: allocation, handle: handle,
		windowHandle: context.windowHandle, semanticID: context.semanticID,
		documentGeneration: context.documentGeneration,
		requiredEventMask:  context.requiredEventMask, reservedSlotCount: slotCount,
		deadlineMonotonicNS: context.deadlineMonotonicNS,
		state:               textSemanticReservedStateV1,
	}
	var immutable [48]byte
	binary.LittleEndian.PutUint64(immutable[0:8], reservation.handle)
	binary.LittleEndian.PutUint64(immutable[8:16], reservation.windowHandle)
	binary.LittleEndian.PutUint64(immutable[16:24], reservation.semanticID)
	binary.LittleEndian.PutUint64(immutable[24:32], reservation.documentGeneration)
	binary.LittleEndian.PutUint32(immutable[32:36], reservation.requiredEventMask)
	binary.LittleEndian.PutUint32(immutable[36:40], reservation.reservedSlotCount)
	binary.LittleEndian.PutUint64(immutable[40:48], reservation.deadlineMonotonicNS)
	hash := sha256.New()
	_, _ = hash.Write([]byte(textSemanticReservationDigestDomainV1))
	_, _ = hash.Write(immutable[:])
	copy(reservation.digest[:], hash.Sum(nil))
	document.semanticCredits += slotCount
	err = document.withAllocationBytesV1(allocation, func(block []byte) error {
		if len(block) != int(TextSemanticReservationBytesV1) {
			return ErrTextInternalInvariantV1
		}
		for index := range block {
			block[index] = 0
		}
		generation := reservation.handle >> 32
		if generation == 0 || generation > textControlEpochMaximumV1 {
			return ErrTextGenerationLimitV1
		}
		binary.LittleEndian.PutUint64(
			block[0:8], textSemanticControlV1(textSemanticReservedStateV1, generation),
		)
		copy(block[8:56], immutable[:])
		copy(block[56:88], reservation.digest[:])
		return nil
	})
	if err != nil {
		document.semanticCredits -= slotCount
		return nil, errors.Join(err, document.scrubDropV1(allocation))
	}
	return reservation, nil
}

func (document *DocumentV1) validateTextSemanticReservationV1(
	reservation *textSemanticReservationV1,
	expectedState uint8,
) error {
	if document == nil || reservation == nil ||
		reservation.document != document ||
		reservation.allocation.kind != textAllocationSemanticReservationV1 ||
		reservation.allocation.requested != TextSemanticReservationBytesV1 ||
		reservation.handle == 0 ||
		reservation.allocation.recordSlot != uint32(reservation.handle) ||
		reservation.windowHandle == 0 || reservation.semanticID == 0 ||
		reservation.documentGeneration == 0 ||
		reservation.requiredEventMask == 0 ||
		reservation.reservedSlotCount !=
			textSemanticSlotCountV1(reservation.requiredEventMask) ||
		reservation.deadlineMonotonicNS == 0 ||
		reservation.state != expectedState ||
		(expectedState == textSemanticReservedStateV1 &&
			reservation.creditsReleased) {
		return ErrTextInternalInvariantV1
	}
	generation := reservation.handle >> 32
	if generation == 0 || generation > textControlEpochMaximumV1 {
		return ErrTextGenerationLimitV1
	}
	var immutable [48]byte
	binary.LittleEndian.PutUint64(immutable[0:8], reservation.handle)
	binary.LittleEndian.PutUint64(immutable[8:16], reservation.windowHandle)
	binary.LittleEndian.PutUint64(immutable[16:24], reservation.semanticID)
	binary.LittleEndian.PutUint64(immutable[24:32], reservation.documentGeneration)
	binary.LittleEndian.PutUint32(immutable[32:36], reservation.requiredEventMask)
	binary.LittleEndian.PutUint32(immutable[36:40], reservation.reservedSlotCount)
	binary.LittleEndian.PutUint64(immutable[40:48], reservation.deadlineMonotonicNS)
	hash := sha256.New()
	_, _ = hash.Write([]byte(textSemanticReservationDigestDomainV1))
	_, _ = hash.Write(immutable[:])
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	if digest != reservation.digest {
		return ErrTextInternalInvariantV1
	}
	return document.withAllocationBytesV1(
		reservation.allocation,
		func(block []byte) error {
			if len(block) != int(TextSemanticReservationBytesV1) ||
				(uintptr(unsafe.Pointer(&block[0]))&7) != 0 ||
				atomic.LoadUint64(
					(*uint64)(unsafe.Pointer(&block[0])),
				) != textSemanticControlV1(expectedState, generation) ||
				!bytesEqualV1(block[8:56], immutable[:]) ||
				!bytesEqualV1(block[56:88], digest[:]) ||
				!bytesAllZeroV1(block[88:128]) {
				return ErrTextInternalInvariantV1
			}
			return nil
		},
	)
}

func (reservation *textSemanticReservationV1) compareAndSwapStateV1(
	oldState uint8,
	newState uint8,
) bool {
	if reservation == nil || reservation.document == nil || reservation.handle == 0 {
		return false
	}
	generation := reservation.handle >> 32
	oldControl := textSemanticControlV1(oldState, generation)
	newControl := textSemanticControlV1(newState, generation)
	swapped := false
	err := reservation.document.withAllocationBytesV1(
		reservation.allocation,
		func(block []byte) error {
			if len(block) != int(TextSemanticReservationBytesV1) ||
				(uintptr(unsafe.Pointer(&block[0]))&7) != 0 {
				return ErrTextInternalInvariantV1
			}
			control := (*uint64)(unsafe.Pointer(&block[0]))
			swapped = atomic.CompareAndSwapUint64(control, oldControl, newControl)
			return nil
		},
	)
	return err == nil && swapped
}

func (document *DocumentV1) releaseTextSemanticCreditsV1(
	reservation *textSemanticReservationV1,
) error {
	if document == nil || reservation == nil || reservation.document != document ||
		reservation.creditsReleased || reservation.reservedSlotCount == 0 ||
		document.semanticCredits < reservation.reservedSlotCount {
		return ErrTextInternalInvariantV1
	}
	document.semanticCredits -= reservation.reservedSlotCount
	reservation.creditsReleased = true
	return nil
}

func (document *DocumentV1) publishTextSemanticReservationV1(
	reservation *textSemanticReservationV1,
) error {
	if document == nil || reservation == nil || reservation.document != document ||
		reservation.state != textSemanticReservedStateV1 || reservation.creditsReleased ||
		!reservation.compareAndSwapStateV1(
			textSemanticReservedStateV1, textSemanticPublishedStateV1,
		) {
		return ErrTextInternalInvariantV1
	}
	reservation.state = textSemanticPublishedStateV1
	return nil
}

func (document *DocumentV1) cancelTextSemanticReservationV1(
	reservation *textSemanticReservationV1,
) error {
	if document == nil || reservation == nil || reservation.document != document {
		return ErrTextInternalInvariantV1
	}
	if reservation.state == textSemanticPublishedStateV1 {
		return document.retireTextSemanticReservationV1(reservation)
	}
	if reservation.state != textSemanticReservedStateV1 ||
		!reservation.compareAndSwapStateV1(
			textSemanticReservedStateV1, textSemanticCanceledStateV1,
		) {
		return ErrTextStaleHandleV1
	}
	reservation.state = textSemanticCanceledStateV1
	if err := document.releaseTextSemanticCreditsV1(reservation); err != nil {
		return err
	}
	if !reservation.compareAndSwapStateV1(
		textSemanticCanceledStateV1, textSemanticRetiredStateV1,
	) {
		return ErrTextInternalInvariantV1
	}
	reservation.state = textSemanticRetiredStateV1
	return nil
}

func (document *DocumentV1) retireTextSemanticReservationV1(
	reservation *textSemanticReservationV1,
) error {
	if document == nil || reservation == nil || reservation.document != document {
		return ErrTextInternalInvariantV1
	}
	if reservation.state == textSemanticRetiredStateV1 {
		return ErrTextStaleHandleV1
	}
	if reservation.state == textSemanticCanceledStateV1 {
		if !reservation.compareAndSwapStateV1(
			textSemanticCanceledStateV1, textSemanticRetiredStateV1,
		) {
			return ErrTextInternalInvariantV1
		}
		reservation.state = textSemanticRetiredStateV1
		return nil
	}
	if reservation.state != textSemanticPublishedStateV1 ||
		!reservation.compareAndSwapStateV1(
			textSemanticPublishedStateV1, textSemanticRetiredStateV1,
		) {
		return ErrTextInternalInvariantV1
	}
	reservation.state = textSemanticRetiredStateV1
	return document.releaseTextSemanticCreditsV1(reservation)
}

func textDocumentControlV1(state uint64, epoch uint64) uint64 {
	return state | epoch<<16
}

func textDocumentControlEpochV1(control uint64) uint64 {
	return control >> 16
}

func textDocumentControlStateV1(control uint64) uint64 {
	return control & 0xff
}

func (document *DocumentV1) compareAndSwapDocumentControlV1(
	oldControl uint64,
	newControl uint64,
) error {
	if document == nil || oldControl == newControl ||
		!document.control.CompareAndSwap(oldControl, newControl) {
		return ErrTextInternalInvariantV1
	}
	physicalSwapped := false
	err := document.withAllocationBytesV1(document.header, func(block []byte) error {
		if len(block) != int(TextDocumentHeaderBytesV1) ||
			(uintptr(unsafe.Pointer(&block[8]))&7) != 0 {
			return ErrTextInternalInvariantV1
		}
		control := (*uint64)(unsafe.Pointer(&block[8]))
		physicalSwapped = atomic.CompareAndSwapUint64(control, oldControl, newControl)
		return nil
	})
	if err != nil {
		return err
	}
	if !physicalSwapped {
		return ErrTextInternalInvariantV1
	}
	return nil
}

func (document *DocumentV1) beginTextPublicationV1(
	oldControl uint64,
) (uint64, uint64, error) {
	oldEpoch := textDocumentControlEpochV1(oldControl)
	if textDocumentControlStateV1(oldControl) != textDocumentReadyStateV1 ||
		oldControl&0xff00 != 0 || oldEpoch == 0 ||
		oldEpoch == textControlEpochMaximumV1 {
		return 0, 0, ErrTextGenerationLimitV1
	}
	publishingControl := textDocumentControlV1(
		textDocumentPublishingStateV1, oldEpoch+1,
	)
	readyControl := textDocumentControlV1(textDocumentReadyStateV1, oldEpoch+1)
	if err := document.compareAndSwapDocumentControlV1(
		oldControl, publishingControl,
	); err != nil {
		return 0, 0, err
	}
	return publishingControl, readyControl, nil
}

func (document *DocumentV1) finishTextPublicationV1(
	publishingControl uint64,
	readyControl uint64,
) error {
	if textDocumentControlStateV1(publishingControl) != textDocumentPublishingStateV1 ||
		textDocumentControlStateV1(readyControl) != textDocumentReadyStateV1 ||
		textDocumentControlEpochV1(publishingControl) !=
			textDocumentControlEpochV1(readyControl) {
		return ErrTextInternalInvariantV1
	}
	return document.compareAndSwapDocumentControlV1(
		publishingControl, readyControl,
	)
}

func (document *DocumentV1) encodePublishedGenerationV1(
	root textRopeV1,
	publicationHandle uint64,
	documentGeneration uint64,
	snapshotGeneration uint64,
	selection TextSelectionV1,
	history textHistoryV1,
) ([384]byte, error) {
	var record [384]byte
	if publicationHandle == 0 || root.rootHandle == 0 ||
		root.published.kind != textAllocationPublishedV1 ||
		root.semantic == nil || root.semantic.handle == 0 ||
		root.semantic.documentGeneration != documentGeneration ||
		selection.Generation != documentGeneration ||
		selection.Anchor.ByteOffset > root.metrics.UTF8Bytes ||
		selection.Focus.ByteOffset > root.metrics.UTF8Bytes ||
		selection.Anchor.GraphemeOrdinal > root.metrics.Graphemes ||
		selection.Focus.GraphemeOrdinal > root.metrics.Graphemes {
		return record, ErrTextInternalInvariantV1
	}
	historyHead, undoHead, redoHead := history.headsV1()
	binary.LittleEndian.PutUint32(record[0:4], 1)
	binary.LittleEndian.PutUint32(record[4:8], uint32(TextPublishedGenerationBytesV1))
	binary.LittleEndian.PutUint64(record[8:16], publicationHandle)
	binary.LittleEndian.PutUint64(record[16:24], document.editorHandle)
	binary.LittleEndian.PutUint64(record[24:32], documentGeneration)
	binary.LittleEndian.PutUint64(record[32:40], snapshotGeneration)
	binary.LittleEndian.PutUint64(record[40:48], root.rootHandle)
	if err := writeTextSelectionRecordV1(record[48:112], selection); err != nil {
		return record, err
	}
	binary.LittleEndian.PutUint64(record[112:120], historyHead)
	binary.LittleEndian.PutUint64(record[120:128], undoHead)
	binary.LittleEndian.PutUint64(record[128:136], redoHead)
	binary.LittleEndian.PutUint64(record[160:168], root.semantic.handle)
	copy(record[168:200], root.digest[:])
	copy(record[264:296], document.identity.PrivacyDescriptorDigest[:])
	profile := TextProfileDigestV1()
	copy(record[296:328], profile[:])
	aggregateDigest := sha256.Sum256(record[:])
	copy(record[328:360], aggregateDigest[:])
	return record, nil
}

func (document *DocumentV1) writePublishedGenerationV1(
	root textRopeV1,
	publicationHandle uint64,
	documentGeneration uint64,
	snapshotGeneration uint64,
	selection TextSelectionV1,
	history textHistoryV1,
) error {
	record, err := document.encodePublishedGenerationV1(
		root, publicationHandle, documentGeneration, snapshotGeneration,
		selection, history,
	)
	if err != nil {
		return err
	}
	return document.withAllocationBytesV1(root.published, func(block []byte) error {
		if len(block) != int(TextPublishedGenerationBytesV1) {
			return ErrTextInternalInvariantV1
		}
		copy(block, record[:])
		return nil
	})
}

func (document *DocumentV1) validatePublishedGenerationV1(
	root textRopeV1,
	publicationHandle uint64,
	documentGeneration uint64,
	snapshotGeneration uint64,
	selection TextSelectionV1,
	history textHistoryV1,
) error {
	record, err := document.encodePublishedGenerationV1(
		root, publicationHandle, documentGeneration, snapshotGeneration,
		selection, history,
	)
	if err != nil {
		return err
	}
	return document.withAllocationBytesV1(root.published, func(block []byte) error {
		if len(block) != len(record) || !bytesEqualV1(block, record[:]) {
			return ErrTextInternalInvariantV1
		}
		return nil
	})
}

func (document *DocumentV1) validateCurrentPublicationLockedV1() error {
	if document == nil || document.closed || document.corrupt || document.draining ||
		document.currentReaders == nil ||
		document.currentReaders.publicationHandle != document.publicationHandle ||
		document.currentReaders.snapshotGeneration != document.snapshotGeneration ||
		document.currentReaders.digest != document.root.digest {
		return ErrTextInternalInvariantV1
	}
	if err := document.validateDocumentHeaderReadyV1(); err != nil {
		return err
	}
	if err := document.validatePublishedGenerationV1(
		document.root, document.publicationHandle, document.documentGeneration,
		document.snapshotGeneration, document.selection, document.history,
	); err != nil {
		return err
	}
	return document.validateCurrentReaderRegistryV1()
}

func (document *DocumentV1) validateCurrentReaderRegistryV1() error {
	registry := document.currentReaders
	return document.validateReaderRegistryV1(
		document.root, registry, document.publicationHandle,
		document.snapshotGeneration,
	)
}

func (document *DocumentV1) validateReaderRegistryV1(
	root textRopeV1,
	registry *textReaderRegistryV1,
	publicationHandle uint64,
	snapshotGeneration uint64,
) error {
	if registry == nil || registry.document != document || !registry.admission ||
		registry.allocation != root.readers ||
		registry.publicationHandle != publicationHandle ||
		registry.blockHandle != root.rootHandle ||
		registry.blockBytes != uint32(root.metrics.UTF8Bytes) ||
		registry.snapshotGeneration != snapshotGeneration ||
		registry.digest != root.digest {
		return ErrTextInternalInvariantV1
	}
	return document.withAllocationBytesV1(
		registry.allocation,
		func(block []byte) error {
			wantBytes := TextSnapshotLeaseBytesV1 +
				TextSnapshotReaderCountV1*TextReaderSlotBytesV1
			if uint64(len(block)) != wantBytes ||
				(uintptr(unsafe.Pointer(&block[0]))&7) != 0 {
				return ErrTextInternalInvariantV1
			}
			control := atomic.LoadUint64((*uint64)(unsafe.Pointer(&block[0])))
			if control != textSnapshotControlV1(
				textSnapshotOpenStateV1, registry.snapshotGeneration,
			) ||
				binary.LittleEndian.Uint64(block[8:16]) != registry.publicationHandle ||
				binary.LittleEndian.Uint64(block[16:24]) != registry.blockHandle ||
				binary.LittleEndian.Uint32(block[24:28]) != registry.blockBytes ||
				binary.LittleEndian.Uint32(block[28:32]) != TextSnapshotReaderCountV1 ||
				!bytesEqualV1(block[32:64], registry.digest[:]) ||
				binary.LittleEndian.Uint32(block[64:68]) !=
					uint32(TextSnapshotLeaseBytesV1) ||
				binary.LittleEndian.Uint32(block[68:72]) !=
					textSnapshotPlaintextFlagV1 ||
				binary.LittleEndian.Uint64(block[72:80]) !=
					registry.snapshotGeneration ||
				binary.LittleEndian.Uint64(block[80:88]) !=
					registry.snapshotGeneration ||
				!bytesAllZeroV1(block[88:128]) {
				return ErrTextInternalInvariantV1
			}
			for index, slot := range registry.slots {
				offset := int(TextSnapshotLeaseBytesV1) +
					index*int(TextReaderSlotBytesV1)
				if (uintptr(unsafe.Pointer(&block[offset])) & 7) != 0 {
					return ErrTextInternalInvariantV1
				}
				slotControl := atomic.LoadUint64(
					(*uint64)(unsafe.Pointer(&block[offset])),
				)
				flags := textSnapshotPlaintextFlagV1
				blockHandle := registry.blockHandle
				if slot.identity == TextReaderEvidenceV1 {
					flags = textSnapshotDigestOnlyFlagV1
					blockHandle = 0
				}
				if slot.identity != TextReaderIdentityV1(index+1) ||
					slot.generation == 0 ||
					slotControl != textReaderControlV1(
						slot.state, slot.generation,
					) ||
					binary.LittleEndian.Uint64(
						block[offset+8:offset+16],
					) != uint64(slot.identity) ||
					binary.LittleEndian.Uint64(
						block[offset+16:offset+24],
					) != registry.snapshotGeneration ||
					binary.LittleEndian.Uint32(
						block[offset+24:offset+28],
					) != uint32(slot.identity) ||
					binary.LittleEndian.Uint32(
						block[offset+28:offset+32],
					) != flags ||
					binary.LittleEndian.Uint64(
						block[offset+32:offset+40],
					) != blockHandle ||
					!bytesEqualV1(
						block[offset+40:offset+56],
						registry.digest[:16],
					) ||
					!bytesAllZeroV1(block[offset+56:offset+64]) {
					return ErrTextInternalInvariantV1
				}
			}
			return nil
		},
	)
}

func (document *DocumentV1) validateStagedPublicationV1(
	root textRopeV1,
	publicationHandle uint64,
	documentGeneration uint64,
	snapshotGeneration uint64,
	selection TextSelectionV1,
	history textHistoryV1,
	readers *textReaderRegistryV1,
) error {
	if _, err := document.readRootBytesVerifiedV1(root); err != nil {
		return err
	}
	if err := document.validateTextRopeRecordsV1(root); err != nil {
		return err
	}
	if err := document.validateTextSemanticReservationV1(
		root.semantic, textSemanticReservedStateV1,
	); err != nil {
		return err
	}
	if err := document.validatePublishedGenerationV1(
		root, publicationHandle, documentGeneration, snapshotGeneration,
		selection, history,
	); err != nil {
		return err
	}
	return document.validateReaderRegistryV1(
		root, readers, publicationHandle, snapshotGeneration,
	)
}

func (document *DocumentV1) buildHistoryBlobV1(
	payload []byte,
	cursor *uint32,
	allocations *[]textAllocationV1,
	reservationID uint64,
) (textHistoryBlobV1, error) {
	if len(payload) == 0 {
		return textHistoryBlobV1{}, nil
	}
	if document == nil || cursor == nil || allocations == nil {
		return textHistoryBlobV1{}, ErrTextInternalInvariantV1
	}
	blob := textHistoryBlobV1{
		TotalBytes: uint64(len(payload)),
		Digest:     sha256.Sum256(payload),
	}
	for offset := 0; offset < len(payload); offset += TextLeafPayloadBytesV1 {
		end := offset + TextLeafPayloadBytesV1
		if end > len(payload) {
			end = len(payload)
		}
		handle, err := nextTextRecordHandleV1(cursor)
		if err != nil {
			return textHistoryBlobV1{}, err
		}
		allocation, err := document.allocateV1(
			TextChunkBytesV1, 64, TextChargeHistoryV1, reservationID,
		)
		if err != nil {
			return textHistoryBlobV1{}, err
		}
		allocation.kind = textAllocationHistoryChunkV1
		allocation.recordSlot = uint32(handle)
		*allocations = append(*allocations, allocation)
		blob.Chunks = append(blob.Chunks, textHistoryBlobChunkV1{
			Handle: handle, Used: uint32(end - offset), Allocation: allocation,
		})
	}
	blobHandle, err := nextTextRecordHandleV1(cursor)
	if err != nil {
		return textHistoryBlobV1{}, err
	}
	header, err := document.allocateV1(
		TextBlobHeaderBytesV1, 64, TextChargeHistoryV1, reservationID,
	)
	if err != nil {
		return textHistoryBlobV1{}, err
	}
	header.kind = textAllocationHistoryBlobV1
	header.recordSlot = uint32(blobHandle)
	*allocations = append(*allocations, header)
	blob.Handle = blobHandle
	blob.Header = header
	if err := document.writeHistoryBlobV1(blob, payload); err != nil {
		return textHistoryBlobV1{}, err
	}
	return blob, nil
}
