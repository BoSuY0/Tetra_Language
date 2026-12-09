package surfacetext

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"sync/atomic"
	"unsafe"
)

func (document *DocumentV1) writeHistoryBlobV1(blob textHistoryBlobV1, payload []byte) error {
	if document == nil || len(payload) == 0 || blob.Handle == 0 ||
		blob.TotalBytes != uint64(len(payload)) || blob.Digest != sha256.Sum256(payload) ||
		blob.Header.kind != textAllocationHistoryBlobV1 ||
		blob.Header.requested != TextBlobHeaderBytesV1 || len(blob.Chunks) == 0 {
		return ErrTextInternalInvariantV1
	}
	cursor := 0
	for index, chunk := range blob.Chunks {
		end := cursor + int(chunk.Used)
		if chunk.Handle == 0 || chunk.Used == 0 || chunk.Used > TextLeafPayloadBytesV1 ||
			end > len(payload) || chunk.Allocation.kind != textAllocationHistoryChunkV1 ||
			chunk.Allocation.requested != TextChunkBytesV1 ||
			(index+1 < len(blob.Chunks) && chunk.Used != TextLeafPayloadBytesV1) {
			return ErrTextInternalInvariantV1
		}
		var previousHandle, nextHandle uint64
		if index > 0 {
			previousHandle = blob.Chunks[index-1].Handle
		}
		if index+1 < len(blob.Chunks) {
			nextHandle = blob.Chunks[index+1].Handle
		}
		piece := payload[cursor:end]
		pieceDigest := sha256.Sum256(piece)
		err := document.withAllocationBytesV1(chunk.Allocation, func(block []byte) error {
			if len(block) != int(TextChunkBytesV1) {
				return ErrTextInternalInvariantV1
			}
			for offset := range block {
				block[offset] = 0
			}
			binary.LittleEndian.PutUint32(block[0:4], 1)
			binary.LittleEndian.PutUint32(block[4:8], uint32(TextChunkBytesV1))
			binary.LittleEndian.PutUint64(block[8:16], chunk.Handle)
			binary.LittleEndian.PutUint64(block[16:24], chunk.Handle>>32)
			binary.LittleEndian.PutUint32(block[24:28], chunk.Used)
			binary.LittleEndian.PutUint32(block[28:32], textChunkHistoryFlagV1)
			binary.LittleEndian.PutUint64(block[32:40], nextHandle)
			binary.LittleEndian.PutUint64(block[40:48], previousHandle)
			copy(block[48:80], document.identity.PrivacyDescriptorDigest[:])
			copy(block[80:112], pieceDigest[:])
			copy(block[textChunkPayloadOffsetV1:textChunkPayloadOffsetV1+len(piece)], piece)
			return nil
		})
		if err != nil {
			return err
		}
		cursor = end
	}
	if cursor != len(payload) {
		return ErrTextInternalInvariantV1
	}
	return document.withAllocationBytesV1(blob.Header, func(block []byte) error {
		if len(block) != int(TextBlobHeaderBytesV1) || len(blob.Chunks) > math.MaxUint32 {
			return ErrTextInternalInvariantV1
		}
		for index := range block {
			block[index] = 0
		}
		binary.LittleEndian.PutUint32(block[0:4], 1)
		binary.LittleEndian.PutUint32(block[4:8], uint32(TextBlobHeaderBytesV1))
		binary.LittleEndian.PutUint64(block[8:16], blob.Handle)
		binary.LittleEndian.PutUint64(block[16:24], blob.Handle>>32)
		binary.LittleEndian.PutUint64(block[24:32], blob.Chunks[0].Handle)
		binary.LittleEndian.PutUint64(block[32:40], blob.Chunks[len(blob.Chunks)-1].Handle)
		binary.LittleEndian.PutUint64(block[40:48], blob.TotalBytes)
		binary.LittleEndian.PutUint32(block[48:52], uint32(len(blob.Chunks)))
		binary.LittleEndian.PutUint32(block[52:56], textBlobHistoryFlagV1)
		copy(block[56:88], document.identity.PrivacyDescriptorDigest[:])
		copy(block[88:120], blob.Digest[:])
		return nil
	})
}

func bytesAllZeroV1(block []byte) bool {
	for _, value := range block {
		if value != 0 {
			return false
		}
	}
	return true
}

func (document *DocumentV1) readHistoryBlobV1(blob textHistoryBlobV1) ([]byte, error) {
	if document == nil {
		return nil, ErrTextInternalInvariantV1
	}
	if blob.TotalBytes == 0 {
		if blob.Handle != 0 || blob.Header.pointer != 0 || len(blob.Chunks) != 0 ||
			blob.Digest != ([32]byte{}) {
			return nil, ErrTextInternalInvariantV1
		}
		return nil, nil
	}
	if blob.TotalBytes > uint64(math.MaxInt) || blob.Handle == 0 ||
		blob.Header.kind != textAllocationHistoryBlobV1 ||
		blob.Header.requested != TextBlobHeaderBytesV1 || len(blob.Chunks) == 0 ||
		uint64(len(blob.Chunks)) != (blob.TotalBytes+TextLeafPayloadBytesV1-1)/TextLeafPayloadBytesV1 {
		return nil, ErrTextInternalInvariantV1
	}
	err := document.withAllocationBytesV1(blob.Header, func(block []byte) error {
		if len(block) != int(TextBlobHeaderBytesV1) ||
			binary.LittleEndian.Uint32(block[0:4]) != 1 ||
			binary.LittleEndian.Uint32(block[4:8]) != uint32(TextBlobHeaderBytesV1) ||
			binary.LittleEndian.Uint64(block[8:16]) != blob.Handle ||
			binary.LittleEndian.Uint64(block[16:24]) != blob.Handle>>32 ||
			binary.LittleEndian.Uint64(block[24:32]) != blob.Chunks[0].Handle ||
			binary.LittleEndian.Uint64(block[32:40]) != blob.Chunks[len(blob.Chunks)-1].Handle ||
			binary.LittleEndian.Uint64(block[40:48]) != blob.TotalBytes ||
			binary.LittleEndian.Uint32(block[48:52]) != uint32(len(blob.Chunks)) ||
			binary.LittleEndian.Uint32(block[52:56]) != textBlobHistoryFlagV1 ||
			!bytesEqualV1(block[56:88], document.identity.PrivacyDescriptorDigest[:]) ||
			!bytesEqualV1(block[88:120], blob.Digest[:]) || !bytesAllZeroV1(block[120:128]) {
			return ErrTextInternalInvariantV1
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	payload := make([]byte, 0, int(blob.TotalBytes))
	seen := make(map[uint64]struct{}, len(blob.Chunks))
	for index, chunk := range blob.Chunks {
		if chunk.Handle == 0 || chunk.Used == 0 || chunk.Used > TextLeafPayloadBytesV1 ||
			chunk.Allocation.kind != textAllocationHistoryChunkV1 ||
			chunk.Allocation.requested != TextChunkBytesV1 {
			return nil, ErrTextInternalInvariantV1
		}
		if _, exists := seen[chunk.Handle]; exists {
			return nil, ErrTextInternalInvariantV1
		}
		seen[chunk.Handle] = struct{}{}
		var previousHandle, nextHandle uint64
		if index > 0 {
			previousHandle = blob.Chunks[index-1].Handle
		}
		if index+1 < len(blob.Chunks) {
			nextHandle = blob.Chunks[index+1].Handle
		}
		err := document.withAllocationBytesV1(chunk.Allocation, func(block []byte) error {
			used := int(chunk.Used)
			if len(block) != int(TextChunkBytesV1) ||
				binary.LittleEndian.Uint32(block[0:4]) != 1 ||
				binary.LittleEndian.Uint32(block[4:8]) != uint32(TextChunkBytesV1) ||
				binary.LittleEndian.Uint64(block[8:16]) != chunk.Handle ||
				binary.LittleEndian.Uint64(block[16:24]) != chunk.Handle>>32 ||
				binary.LittleEndian.Uint32(block[24:28]) != chunk.Used ||
				binary.LittleEndian.Uint32(block[28:32]) != textChunkHistoryFlagV1 ||
				binary.LittleEndian.Uint64(block[32:40]) != nextHandle ||
				binary.LittleEndian.Uint64(block[40:48]) != previousHandle ||
				!bytesEqualV1(block[48:80], document.identity.PrivacyDescriptorDigest[:]) ||
				!bytesAllZeroV1(block[112:128]) ||
				!bytesAllZeroV1(block[textChunkPayloadOffsetV1+used:]) {
				return ErrTextInternalInvariantV1
			}
			piece := block[textChunkPayloadOffsetV1 : textChunkPayloadOffsetV1+used]
			pieceDigest := sha256.Sum256(piece)
			if !bytesEqualV1(block[80:112], pieceDigest[:]) {
				return ErrTextInternalInvariantV1
			}
			payload = append(payload, piece...)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if uint64(len(payload)) != blob.TotalBytes || sha256.Sum256(payload) != blob.Digest {
		return nil, ErrTextInternalInvariantV1
	}
	return payload, nil
}

func encodeHistoryEntryRecordV1(
	entry textHistoryEntryV1,
	deleted []byte,
	inserted []byte,
) ([]byte, error) {
	if entry.Allocation.kind != textAllocationHistoryV1 ||
		entry.Allocation.requested != TextHistoryEntryBytesV1 || entry.RecordHandle == 0 ||
		entry.HistoryID == 0 || entry.GroupID == 0 || entry.BeforeGeneration == 0 ||
		entry.AfterGeneration != entry.BeforeGeneration+1 ||
		entry.Kind < TextHistoryTypeV1 || entry.Kind > TextHistoryIMECommitV1 ||
		entry.Flags&^uint32(1) != 0 || entry.DeletedBytes != uint64(len(deleted)) ||
		entry.InsertedBytes != uint64(len(inserted)) ||
		(entry.DeletedBytes == 0) != (entry.DeletedBlob.Handle == 0) ||
		(entry.InsertedBytes == 0) != (entry.InsertedBlob.Handle == 0) ||
		entry.DeletedBlob.TotalBytes != entry.DeletedBytes ||
		entry.InsertedBlob.TotalBytes != entry.InsertedBytes ||
		entry.BeforeSelection.Generation != entry.BeforeGeneration ||
		entry.AfterSelection.Generation != entry.AfterGeneration ||
		!validTextSelectionV1(entry.BeforeSelection) || !validTextSelectionV1(entry.AfterSelection) ||
		entry.EditorEpoch == 0 || entry.EditorEpoch > TextSourceGenerationMaximumV1 ||
		entry.PrivacyDescriptorDigest == ([32]byte{}) ||
		entry.Script < TextScriptCommonV1 || entry.Script > TextScriptGeorgianV1 ||
		entry.Direction < TextDirectionLTRV1 || entry.Direction > TextDirectionRTLV1 ||
		entry.FirstEventMonotonicNS == 0 ||
		entry.LastEventMonotonicNS < entry.FirstEventMonotonicNS {
		return nil, ErrTextInternalInvariantV1
	}
	record := make([]byte, TextHistoryEntryBytesV1)
	binary.LittleEndian.PutUint32(record[0:4], 1)
	binary.LittleEndian.PutUint32(record[4:8], uint32(TextHistoryEntryBytesV1))
	binary.LittleEndian.PutUint64(record[8:16], entry.HistoryID)
	binary.LittleEndian.PutUint64(record[16:24], entry.GroupID)
	binary.LittleEndian.PutUint64(record[24:32], entry.BeforeGeneration)
	binary.LittleEndian.PutUint64(record[32:40], entry.AfterGeneration)
	binary.LittleEndian.PutUint32(record[40:44], uint32(entry.Kind))
	binary.LittleEndian.PutUint32(record[44:48], entry.Flags)
	binary.LittleEndian.PutUint64(record[48:56], entry.Start)
	binary.LittleEndian.PutUint64(record[56:64], entry.StartGrapheme)
	binary.LittleEndian.PutUint64(record[64:72], entry.DeletedBlob.Handle)
	binary.LittleEndian.PutUint64(record[72:80], entry.DeletedBytes)
	binary.LittleEndian.PutUint64(record[80:88], entry.InsertedBlob.Handle)
	binary.LittleEndian.PutUint64(record[88:96], entry.InsertedBytes)
	binary.LittleEndian.PutUint64(record[96:104], entry.BeforeSelection.Anchor.ByteOffset)
	binary.LittleEndian.PutUint64(record[104:112], entry.BeforeSelection.Anchor.GraphemeOrdinal)
	binary.LittleEndian.PutUint64(record[112:120], entry.BeforeSelection.Focus.ByteOffset)
	binary.LittleEndian.PutUint64(record[120:128], entry.BeforeSelection.Focus.GraphemeOrdinal)
	binary.LittleEndian.PutUint64(record[128:136], entry.AfterSelection.Anchor.ByteOffset)
	binary.LittleEndian.PutUint64(record[136:144], entry.AfterSelection.Anchor.GraphemeOrdinal)
	binary.LittleEndian.PutUint64(record[144:152], entry.AfterSelection.Focus.ByteOffset)
	binary.LittleEndian.PutUint64(record[152:160], entry.AfterSelection.Focus.GraphemeOrdinal)
	beforeAffinity := uint32(entry.BeforeSelection.Anchor.Affinity) |
		uint32(entry.BeforeSelection.Focus.Affinity)<<8
	afterAffinity := uint32(entry.AfterSelection.Anchor.Affinity) |
		uint32(entry.AfterSelection.Focus.Affinity)<<8
	binary.LittleEndian.PutUint32(record[160:164], beforeAffinity)
	binary.LittleEndian.PutUint32(record[164:168], afterAffinity)
	binary.LittleEndian.PutUint64(record[168:176], entry.FirstEventMonotonicNS)
	binary.LittleEndian.PutUint64(record[176:184], entry.LastEventMonotonicNS)
	hash := sha256.New()
	_, _ = hash.Write([]byte("tetra.text.history-transaction.v1\x00"))
	_, _ = hash.Write(record[:184])
	var coalescingIdentity [48]byte
	binary.LittleEndian.PutUint64(coalescingIdentity[0:8], entry.EditorEpoch)
	copy(coalescingIdentity[8:40], entry.PrivacyDescriptorDigest[:])
	binary.LittleEndian.PutUint16(coalescingIdentity[40:42], uint16(entry.Script))
	coalescingIdentity[42] = byte(entry.Direction)
	_, _ = hash.Write(coalescingIdentity[:])
	_, _ = hash.Write(deleted)
	_, _ = hash.Write(inserted)
	copy(record[184:216], hash.Sum(nil))
	return record, nil
}

func (document *DocumentV1) writeHistoryEntryRecordV1(
	entry textHistoryEntryV1,
	deleted []byte,
	inserted []byte,
) error {
	record, err := encodeHistoryEntryRecordV1(entry, deleted, inserted)
	if err != nil {
		return err
	}
	return document.withAllocationBytesV1(entry.Allocation, func(block []byte) error {
		if len(block) != len(record) {
			return ErrTextInternalInvariantV1
		}
		copy(block, record)
		return nil
	})
}

func (document *DocumentV1) validateHistoryEntryRecordV1(
	entry textHistoryEntryV1,
	deleted []byte,
	inserted []byte,
) error {
	record, err := encodeHistoryEntryRecordV1(entry, deleted, inserted)
	if err != nil {
		return err
	}
	return document.withAllocationBytesV1(entry.Allocation, func(block []byte) error {
		if !bytesEqualV1(block, record) {
			return ErrTextInternalInvariantV1
		}
		return nil
	})
}

func (document *DocumentV1) validateStagedHistoryEntryV1(
	entry textHistoryEntryV1,
	deleted []byte,
	inserted []byte,
) error {
	storedDeleted, err := document.readHistoryBlobV1(entry.DeletedBlob)
	if err != nil || !bytesEqualV1(storedDeleted, deleted) {
		return ErrTextInternalInvariantV1
	}
	storedInserted, err := document.readHistoryBlobV1(entry.InsertedBlob)
	if err != nil || !bytesEqualV1(storedInserted, inserted) {
		return ErrTextInternalInvariantV1
	}
	return document.validateHistoryEntryRecordV1(
		entry, storedDeleted, storedInserted,
	)
}

func (document *DocumentV1) releasePartV1(
	index int,
	delta TextChargeVectorV1,
) TextStatusV1 {
	if index < 0 || index >= len(document.reservations) {
		return TextStatusCorruptV1
	}
	remaining, status := document.governor.ReleasePartV1(document.reservations[index], delta)
	if status != TextStatusOKV1 {
		return status
	}
	document.reservations[index] = remaining
	return TextStatusOKV1
}

func (document *DocumentV1) releaseReservationPartV1(
	reservationID uint64,
	delta TextChargeVectorV1,
) TextStatusV1 {
	if reservationID == 0 || delta.zeroV1() {
		return TextStatusCorruptV1
	}
	for index := range document.reservations {
		reservation := document.reservations[index]
		if reservation.ID != reservationID {
			continue
		}
		return document.releasePartV1(index, delta)
	}
	return TextStatusCorruptV1
}

func (document *DocumentV1) encodeDocumentHeaderV1(
	control uint64,
) ([256]byte, error) {
	var record [256]byte
	state := textDocumentControlStateV1(control)
	epoch := textDocumentControlEpochV1(control)
	if document == nil || control&0xff00 != 0 || epoch == 0 ||
		epoch > textControlEpochMaximumV1 ||
		state < textDocumentReadyStateV1 ||
		state > textDocumentRetiredStateV1 {
		return record, ErrTextInternalInvariantV1
	}
	binary.LittleEndian.PutUint32(record[0:4], 1)
	binary.LittleEndian.PutUint32(record[4:8], uint32(TextDocumentHeaderBytesV1))
	binary.LittleEndian.PutUint64(record[8:16], control)
	binary.LittleEndian.PutUint64(record[16:24], document.editorHandle)
	binary.LittleEndian.PutUint64(record[24:32], document.documentGeneration)
	binary.LittleEndian.PutUint64(record[32:40], document.snapshotGeneration)
	binary.LittleEndian.PutUint64(record[40:48], document.publicationHandle)
	binary.LittleEndian.PutUint64(record[48:56], document.root.metrics.UTF8Bytes)
	binary.LittleEndian.PutUint64(record[56:64], document.root.metrics.Scalars)
	binary.LittleEndian.PutUint64(record[64:72], document.root.metrics.Graphemes)
	binary.LittleEndian.PutUint64(record[72:80], document.root.metrics.HardLines)
	binary.LittleEndian.PutUint32(record[80:84], uint32(document.root.metrics.Paragraphs))
	binary.LittleEndian.PutUint32(record[84:88], document.config.Flags)
	binary.LittleEndian.PutUint64(record[88:96], document.selection.Anchor.ByteOffset)
	binary.LittleEndian.PutUint64(record[96:104], document.selection.Anchor.GraphemeOrdinal)
	binary.LittleEndian.PutUint64(record[104:112], document.selection.Focus.ByteOffset)
	binary.LittleEndian.PutUint64(record[112:120], document.selection.Focus.GraphemeOrdinal)
	binary.LittleEndian.PutUint32(record[120:124], uint32(document.selection.Anchor.Affinity))
	binary.LittleEndian.PutUint32(record[124:128], uint32(document.selection.Focus.Affinity))
	binary.LittleEndian.PutUint32(record[128:132], uint32(len(document.history.undoGroupIDsV1())))
	binary.LittleEndian.PutUint32(record[132:136], uint32(len(document.history.undo)))
	binary.LittleEndian.PutUint32(record[136:140], uint32(len(document.history.redo)))
	binary.LittleEndian.PutUint32(record[140:144], document.root.leafCount)
	binary.LittleEndian.PutUint32(record[144:148], document.root.nodeCount)
	binary.LittleEndian.PutUint32(record[148:152], document.root.edgeCount)
	binary.LittleEndian.PutUint64(record[160:168], document.history.payloadBytes)
	binary.LittleEndian.PutUint64(record[168:176], document.root.metrics.UTF8Bytes)
	copy(record[176:208], document.root.digest[:])
	profile := TextProfileDigestV1()
	copy(record[208:240], profile[:])
	return record, nil
}

func (document *DocumentV1) validateDocumentHeaderReadyV1() error {
	control := document.control.Load()
	if textDocumentControlStateV1(control) != textDocumentReadyStateV1 {
		return ErrTextInternalInvariantV1
	}
	record, err := document.encodeDocumentHeaderV1(control)
	if err != nil {
		return err
	}
	return document.withAllocationBytesV1(document.header, func(block []byte) error {
		if len(block) != len(record) ||
			(uintptr(unsafe.Pointer(&block[8]))&7) != 0 {
			return ErrTextInternalInvariantV1
		}
		physicalControl := atomic.LoadUint64(
			(*uint64)(unsafe.Pointer(&block[8])),
		)
		if physicalControl != control ||
			!bytesEqualV1(block[0:8], record[0:8]) ||
			!bytesEqualV1(block[16:], record[16:]) {
			return ErrTextInternalInvariantV1
		}
		return nil
	})
}

func (document *DocumentV1) writeHeaderV1() {
	control := document.control.Load()
	record, encodeErr := document.encodeDocumentHeaderV1(control)
	err := encodeErr
	if err == nil {
		err = document.withAllocationBytesV1(document.header, func(block []byte) error {
			if len(block) != len(record) ||
				(uintptr(unsafe.Pointer(&block[8]))&7) != 0 {
				return ErrTextMemoryPairV1
			}
			copy(block[0:8], record[0:8])
			copy(block[16:], record[16:])
			atomic.StoreUint64(
				(*uint64)(unsafe.Pointer(&block[8])), control,
			)
			return nil
		})
	}
	if err != nil {
		document.corrupt = true
	}
}

func (document *DocumentV1) CloseV1() TextStatusV1 {
	if document == nil {
		return TextStatusInvalidV1
	}
	document.mu.Lock()
	defer document.mu.Unlock()
	if document.closed {
		return TextStatusStaleGenerationV1
	}
	if !document.draining {
		if document.currentReaders == nil || !document.currentReaders.closeAdmissionV1() {
			document.failStopLockedV1()
			return TextStatusCorruptV1
		}
		document.draining = true
		epoch := textDocumentControlEpochV1(document.control.Load())
		if epoch == textControlEpochMaximumV1 {
			document.failStopLockedV1()
			return TextStatusCorruptV1
		}
		document.control.Store(textDocumentControlV1(textDocumentDrainingStateV1, epoch+1))
		document.writeHeaderV1()
		if document.corrupt {
			document.failStopLockedV1()
			return TextStatusCorruptV1
		}
	}
	if status := document.reclaimRetiredLockedV1(); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return status
	}
	if len(document.retired) != 0 || document.currentReaders == nil ||
		!document.currentReaders.reclaimableV1() {
		return TextStatusBusyV1
	}
	if !document.currentReaders.retireV1() {
		document.failStopLockedV1()
		return TextStatusCorruptV1
	}
	var closeErr error
	for index := range document.history.undo {
		entry := &document.history.undo[index]
		document.history.scrubbedBytes += scrubHistoryEntryBytesV1(entry)
		if len(entry.Allocations) != 0 {
			closeErr = errors.Join(closeErr, document.scrubDropAllocationsV1(entry.Allocations))
		}
	}
	for index := range document.history.redo {
		entry := &document.history.redo[index]
		document.history.scrubbedBytes += scrubHistoryEntryBytesV1(entry)
		if len(entry.Allocations) != 0 {
			closeErr = errors.Join(closeErr, document.scrubDropAllocationsV1(entry.Allocations))
		}
	}
	closeErr = errors.Join(closeErr, document.releaseCommittedRopeV1(document.root))
	epoch := textDocumentControlEpochV1(document.control.Load())
	if epoch == textControlEpochMaximumV1 {
		document.control.Store(textDocumentControlV1(textDocumentRetiredStateV1, epoch))
	} else {
		document.control.Store(textDocumentControlV1(textDocumentClosedStateV1, epoch+1))
	}
	document.writeHeaderV1()
	closeErr = errors.Join(closeErr, document.scrubDropV1(document.header))
	for _, reservation := range document.reservations {
		if reservation.ID == 0 {
			continue
		}
		if status := document.governor.ReleaseV1(reservation); status != TextStatusOKV1 {
			closeErr = errors.Join(closeErr, ErrTextInternalInvariantV1)
		}
	}
	document.reservations = nil
	document.root = textRopeV1{}
	document.header = textAllocationV1{}
	document.history = textHistoryV1{}
	document.currentReaders = nil
	document.retired = nil
	document.closed = true
	if closeErr != nil {
		document.corrupt = true
		return TextStatusCorruptV1
	}
	return TextStatusOKV1
}

func (document *DocumentV1) failStopLockedV1() {
	document.corrupt = true
	_ = document.governor.CloseDomainAdmissionV1(document.identity.Ordinal)
}

func statusFromTextErrorV1(err error) TextStatusV1 {
	switch {
	case err == nil:
		return TextStatusOKV1
	case errors.Is(err, ErrTextMemoryDivergenceV1), errors.Is(err, ErrTextMemoryScrubV1),
		errors.Is(err, ErrTextMemoryPairV1), errors.Is(err, ErrTextInternalInvariantV1):
		return TextStatusCorruptV1
	case errors.Is(err, ErrTextDocumentLimitV1), errors.Is(err, ErrTextParagraphLimitV1),
		errors.Is(err, ErrTextGraphemeLimitV1), errors.Is(err, ErrTextRopeLimitV1),
		errors.Is(err, ErrTextHistoryLimitV1), errors.Is(err, ErrTextMemoryLimitV1),
		errors.Is(err, ErrTextGenerationLimitV1):
		return TextStatusProcessLimitV1
	default:
		return TextStatusInvalidV1
	}
}

type textHistoryBlobChunkV1 struct {
	Handle     uint64
	Used       uint32
	Allocation textAllocationV1
}

type textHistoryBlobV1 struct {
	Handle     uint64
	TotalBytes uint64
	Digest     [32]byte
	Header     textAllocationV1
	Chunks     []textHistoryBlobChunkV1
}

type textHistoryEntryV1 struct {
	RecordHandle            uint64
	HistoryID               uint64
	GroupID                 uint64
	BeforeGeneration        uint64
	AfterGeneration         uint64
	Kind                    TextHistoryKindV1
	Flags                   uint32
	Start                   uint64
	StartGrapheme           uint64
	DeletedBytes            uint64
	InsertedBytes           uint64
	DeletedBlob             textHistoryBlobV1
	InsertedBlob            textHistoryBlobV1
	InsertedContainsLF      bool
	BeforeSelection         TextSelectionV1
	AfterSelection          TextSelectionV1
	Allocation              textAllocationV1
	Allocations             []textAllocationV1
	ChargeBytes             uint64
	ReservationID           uint64
	EditorEpoch             uint64
	PrivacyDescriptorDigest [32]byte
	Script                  TextScriptV1
	Direction               TextDirectionV1
	FirstEventMonotonicNS   uint64
	LastEventMonotonicNS    uint64
}

type textHistoryV1 struct {
	entryLimit    int
	payloadLimit  uint64
	payloadBytes  uint64
	nextGroupID   uint64
	undo          []textHistoryEntryV1
	redo          []textHistoryEntryV1
	scrubbedBytes uint64
}

func (history textHistoryV1) headsV1() (uint64, uint64, uint64) {
	var historyHead uint64
	var historyID uint64
	var undoHead uint64
	var redoHead uint64
	if len(history.undo) != 0 {
		entry := history.undo[len(history.undo)-1]
		undoHead = entry.RecordHandle
		historyHead = entry.RecordHandle
		historyID = entry.HistoryID
	}
	if len(history.redo) != 0 {
		entry := history.redo[len(history.redo)-1]
		redoHead = entry.RecordHandle
		if entry.HistoryID > historyID {
			historyHead = entry.RecordHandle
		}
	}
	return historyHead, undoHead, redoHead
}

func newTextHistoryV1(entryLimit int, payloadLimit uint64) textHistoryV1 {
	return textHistoryV1{entryLimit: entryLimit, payloadLimit: payloadLimit, nextGroupID: 1}
}

func (history *textHistoryV1) canCoalesceTypeV1(
	start uint64,
	deleted []byte,
	inserted []byte,
	kind TextHistoryKindV1,
	selection TextSelectionV1,
	context TextEditContextV1,
) bool {
	if history == nil || kind != TextHistoryTypeV1 || len(deleted) != 0 ||
		len(inserted) == 0 || bytesContainV1(inserted, '\n') || len(history.redo) != 0 ||
		len(history.undo) == 0 || selection.Anchor != selection.Focus ||
		selection.Anchor.ByteOffset != start {
		return false
	}
	previous := history.undo[len(history.undo)-1]
	groupPayload := uint64(len(deleted) + len(inserted))
	if groupPayload > 65_536 {
		return false
	}
	for index := len(history.undo) - 1; index >= 0; index-- {
		candidate := history.undo[index]
		if candidate.GroupID != previous.GroupID {
			break
		}
		payload := historyEntryPayloadBytesV1(candidate)
		if payload > 65_536-groupPayload {
			return false
		}
		groupPayload += payload
	}
	return previous.Kind == TextHistoryTypeV1 && previous.DeletedBytes == 0 &&
		!previous.InsertedContainsLF &&
		previous.Start+previous.InsertedBytes == start &&
		previous.AfterSelection == selection &&
		previous.AfterSelection.Anchor == previous.AfterSelection.Focus &&
		previous.EditorEpoch == context.EditorEpoch &&
		previous.PrivacyDescriptorDigest == context.PrivacyDescriptorDigest &&
		previous.Script == context.Script && previous.Direction == context.Direction &&
		context.MonotonicNS >= previous.LastEventMonotonicNS &&
		context.MonotonicNS-previous.LastEventMonotonicNS <= 1_000_000_000
}

func (history textHistoryV1) cloneV1() textHistoryV1 {
	cloneEntries := func(entries []textHistoryEntryV1) []textHistoryEntryV1 {
		result := make([]textHistoryEntryV1, len(entries))
		copy(result, entries)
		for index := range result {
			result[index].Allocations = append([]textAllocationV1(nil), result[index].Allocations...)
			result[index].DeletedBlob.Chunks = append(
				[]textHistoryBlobChunkV1(nil), result[index].DeletedBlob.Chunks...,
			)
			result[index].InsertedBlob.Chunks = append(
				[]textHistoryBlobChunkV1(nil), result[index].InsertedBlob.Chunks...,
			)
		}
		return result
	}
	history.undo = cloneEntries(history.undo)
	history.redo = cloneEntries(history.redo)
	return history
}

func (history *textHistoryV1) pushUndoV1(entry textHistoryEntryV1) error {
	_, err := history.pushUndoWithRemovedV1(entry)
	return err
}

func (history *textHistoryV1) pushUndoWithRemovedV1(
	entry textHistoryEntryV1,
) ([]textHistoryEntryV1, error) {
	if history == nil || entry.GroupID == 0 || history.entryLimit <= 0 || history.payloadLimit == 0 {
		return nil, ErrTextHistoryLimitV1
	}
	entryBytes := historyEntryPayloadBytesV1(entry)
	if entryBytes > history.payloadLimit {
		return nil, ErrTextHistoryLimitV1
	}
	if entry.GroupID >= history.nextGroupID && entry.GroupID == math.MaxUint64 {
		return nil, ErrTextGenerationLimitV1
	}
	remainingPayload := history.payloadBytes
	for _, redoEntry := range history.redo {
		redoBytes := historyEntryPayloadBytesV1(redoEntry)
		if redoBytes > remainingPayload {
			return nil, ErrTextInternalInvariantV1
		}
		remainingPayload -= redoBytes
	}
	if entryBytes > math.MaxUint64-remainingPayload {
		return nil, ErrTextHistoryLimitV1
	}
	remainingPayload += entryBytes
	entryCount := len(history.undo) + 1
	entryAt := func(index int) textHistoryEntryV1 {
		if index == len(history.undo) {
			return entry
		}
		return history.undo[index]
	}
	evictEnd := 0
	for entryCount-evictEnd > history.entryLimit || remainingPayload > history.payloadLimit {
		if evictEnd >= entryCount {
			return nil, ErrTextHistoryLimitV1
		}
		oldestGroup := entryAt(evictEnd).GroupID
		end := evictEnd
		for end < entryCount && entryAt(end).GroupID == oldestGroup {
			end++
		}
		if end == entryCount && oldestGroup == entry.GroupID {
			return nil, ErrTextHistoryLimitV1
		}
		for index := evictEnd; index < end; index++ {
			bytes := historyEntryPayloadBytesV1(entryAt(index))
			if bytes > remainingPayload {
				return nil, ErrTextInternalInvariantV1
			}
			remainingPayload -= bytes
		}
		evictEnd = end
	}
	removed := append([]textHistoryEntryV1(nil), history.redo...)
	for index := range history.redo {
		bytes := historyEntryPayloadBytesV1(history.redo[index])
		if bytes > history.payloadBytes {
			return nil, ErrTextInternalInvariantV1
		}
		history.payloadBytes -= bytes
		history.scrubbedBytes += scrubHistoryEntryBytesV1(&history.redo[index])
	}
	history.redo = nil
	history.undo = append(history.undo, entry)
	history.payloadBytes += entryBytes
	if entry.GroupID >= history.nextGroupID {
		history.nextGroupID = entry.GroupID + 1
	}
	if evictEnd != 0 {
		for index := 0; index < evictEnd; index++ {
			history.payloadBytes -= historyEntryPayloadBytesV1(history.undo[index])
			history.scrubbedBytes += scrubHistoryEntryBytesV1(&history.undo[index])
			removed = append(removed, history.undo[index])
		}
		history.undo = append([]textHistoryEntryV1(nil), history.undo[evictEnd:]...)
	}
	return removed, nil
}

func (history *textHistoryV1) undoV1() ([]textHistoryEntryV1, error) {
	if history == nil || len(history.undo) == 0 {
		return nil, ErrTextStaleHandleV1
	}
	groupID := history.undo[len(history.undo)-1].GroupID
	start := len(history.undo) - 1
	for start > 0 && history.undo[start-1].GroupID == groupID {
		start--
	}
	group := append([]textHistoryEntryV1(nil), history.undo[start:]...)
	history.undo = history.undo[:start]
	history.redo = append(history.redo, group...)
	return group, nil
}

func (history *textHistoryV1) redoV1() ([]textHistoryEntryV1, error) {
	if history == nil || len(history.redo) == 0 {
		return nil, ErrTextStaleHandleV1
	}
	groupID := history.redo[len(history.redo)-1].GroupID
	start := len(history.redo) - 1
	for start > 0 && history.redo[start-1].GroupID == groupID {
		start--
	}
	group := append([]textHistoryEntryV1(nil), history.redo[start:]...)
	history.redo = history.redo[:start]
	history.undo = append(history.undo, group...)
	return group, nil
}

func (history *textHistoryV1) undoGroupIDsV1() []uint64 {
	if history == nil {
		return nil
	}
	var result []uint64
	var previous uint64
	for _, entry := range history.undo {
		if entry.GroupID != previous {
			result = append(result, entry.GroupID)
			previous = entry.GroupID
		}
	}
	return result
}

func (history *textHistoryV1) redoCountV1() int {
	if history == nil {
		return 0
	}
	return len(history.redo)
}

func (history *textHistoryV1) scrubbedBytesV1() uint64 {
	if history == nil {
		return 0
	}
	return history.scrubbedBytes
}

func historyEntryPayloadBytesV1(entry textHistoryEntryV1) uint64 {
	if entry.DeletedBytes > math.MaxUint64-entry.InsertedBytes {
		return math.MaxUint64
	}
	return entry.DeletedBytes + entry.InsertedBytes
}

func scrubHistoryEntryBytesV1(entry *textHistoryEntryV1) uint64 {
	if entry == nil {
		return 0
	}
	return historyEntryPayloadBytesV1(*entry)
}

func scrubRemovedHistoryPayloadsV1(
	history *textHistoryV1,
	removed []textHistoryEntryV1,
) {
	if history == nil || len(removed) == 0 {
		return
	}
	removedIDs := make(map[uint64]struct{}, len(removed))
	for _, entry := range removed {
		if entry.HistoryID != 0 {
			removedIDs[entry.HistoryID] = struct{}{}
		}
	}
	for _, entries := range [][]textHistoryEntryV1{history.undo, history.redo} {
		for index := range entries {
			if _, ok := removedIDs[entries[index].HistoryID]; !ok {
				continue
			}
			history.scrubbedBytes += scrubHistoryEntryBytesV1(&entries[index])
		}
	}
}

type TextReaderIdentityV1 uint32

const (
	TextReaderDisplayV1 TextReaderIdentityV1 = iota + 1
	TextReaderA11yV1
	TextReaderCoordinatorQueryV1
	TextReaderEvidenceV1
)

const (
	TextReaderUIV1     = TextReaderDisplayV1
	TextReaderLayoutV1 = TextReaderCoordinatorQueryV1
)

func (identity TextReaderIdentityV1) String() string {
	switch identity {
	case TextReaderDisplayV1:
		return "DISPLAY"
	case TextReaderA11yV1:
		return "A11Y"
	case TextReaderCoordinatorQueryV1:
		return "COORDINATOR_QUERY"
	case TextReaderEvidenceV1:
		return "EVIDENCE"
	default:
		return "UNKNOWN"
	}
}

type textReaderStateV1 uint32

const (
	textReaderFreeV1 textReaderStateV1 = iota
	textReaderReservedV1
	textReaderClaimedV1
	textReaderReleasedV1
	textReaderRetiredV1
)

const (
	textSnapshotFreeStateV1 uint8 = iota
	textSnapshotBuildingStateV1
	textSnapshotOpenStateV1
	textSnapshotClosingStateV1
	textSnapshotRetiredStateV1
	textSnapshotDeadStateV1
)

const (
	textSnapshotPlaintextFlagV1 uint32 = 1 << iota
	textSnapshotDigestOnlyFlagV1
)

type textReaderSlotV1 struct {
	identity   TextReaderIdentityV1
	state      textReaderStateV1
	generation uint32
}

type textReaderRegistryV1 struct {
	document           *DocumentV1
	allocation         textAllocationV1
	publicationHandle  uint64
	blockHandle        uint64
	blockBytes         uint32
	snapshotGeneration uint64
	digest             [32]byte
	admission          bool
	slots              [TextSnapshotReaderCountV1]textReaderSlotV1
}

func newTextReaderRegistryV1(
	snapshotGeneration uint64,
	digest [32]byte,
) *textReaderRegistryV1 {
	registry := &textReaderRegistryV1{
		snapshotGeneration: snapshotGeneration, digest: digest, admission: true,
	}
	for index := range registry.slots {
		registry.slots[index] = textReaderSlotV1{
			identity: TextReaderIdentityV1(index + 1), state: textReaderFreeV1, generation: 1,
		}
	}
	return registry
}

func (document *DocumentV1) initializeTextReaderRegistryV1(
	root textRopeV1,
	publicationHandle uint64,
	snapshotGeneration uint64,
) (*textReaderRegistryV1, error) {
	if document == nil || publicationHandle == 0 || root.rootHandle == 0 ||
		root.readers.kind != textAllocationReaderRegistryV1 ||
		root.metrics.UTF8Bytes > math.MaxUint32 ||
		snapshotGeneration == 0 || snapshotGeneration > textControlEpochMaximumV1 {
		return nil, ErrTextInternalInvariantV1
	}
	registry := newTextReaderRegistryV1(snapshotGeneration, root.digest)
	registry.document = document
	registry.allocation = root.readers
	registry.publicationHandle = publicationHandle
	registry.blockHandle = root.rootHandle
	registry.blockBytes = uint32(root.metrics.UTF8Bytes)
	err := document.withAllocationBytesV1(root.readers, func(block []byte) error {
		wantBytes := TextSnapshotLeaseBytesV1 +
			TextSnapshotReaderCountV1*TextReaderSlotBytesV1
		if uint64(len(block)) != wantBytes {
			return ErrTextInternalInvariantV1
		}
		for index := range block {
			block[index] = 0
		}
		binary.LittleEndian.PutUint64(
			block[0:8],
			textSnapshotControlV1(textSnapshotOpenStateV1, snapshotGeneration),
		)
		binary.LittleEndian.PutUint64(block[8:16], publicationHandle)
		binary.LittleEndian.PutUint64(block[16:24], root.rootHandle)
		binary.LittleEndian.PutUint32(block[24:28], registry.blockBytes)
		binary.LittleEndian.PutUint32(block[28:32], TextSnapshotReaderCountV1)
		copy(block[32:64], root.digest[:])
		binary.LittleEndian.PutUint32(block[64:68], uint32(TextSnapshotLeaseBytesV1))
		binary.LittleEndian.PutUint32(block[68:72], textSnapshotPlaintextFlagV1)
		binary.LittleEndian.PutUint64(block[72:80], snapshotGeneration)
		binary.LittleEndian.PutUint64(block[80:88], snapshotGeneration)
		for index, slot := range registry.slots {
			offset := int(TextSnapshotLeaseBytesV1) + index*int(TextReaderSlotBytesV1)
			binary.LittleEndian.PutUint64(
				block[offset:offset+8],
				textReaderControlV1(textReaderFreeV1, slot.generation),
			)
			binary.LittleEndian.PutUint64(
				block[offset+8:offset+16],
				uint64(slot.identity),
			)
			binary.LittleEndian.PutUint64(
				block[offset+16:offset+24],
				snapshotGeneration,
			)
			binary.LittleEndian.PutUint32(
				block[offset+24:offset+28],
				uint32(slot.identity),
			)
			flags := textSnapshotPlaintextFlagV1
			blockHandle := root.rootHandle
			if slot.identity == TextReaderEvidenceV1 {
				flags = textSnapshotDigestOnlyFlagV1
				blockHandle = 0
			}
			binary.LittleEndian.PutUint32(block[offset+28:offset+32], flags)
			binary.LittleEndian.PutUint64(block[offset+32:offset+40], blockHandle)
			copy(block[offset+40:offset+56], root.digest[:16])
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return registry, nil
}

func textSnapshotControlV1(state uint8, generation uint64) uint64 {
	return uint64(state) | generation<<16
}

func textReaderControlV1(state textReaderStateV1, generation uint32) uint64 {
	return uint64(state) | uint64(generation)<<16
}

func (registry *textReaderRegistryV1) compareAndSwapPhysicalControlV1(
	offset int,
	old uint64,
	next uint64,
) bool {
	if registry == nil {
		return false
	}
	if registry.document == nil || registry.allocation.pointer == 0 {
		return true
	}
	swapped := false
	err := registry.document.withAllocationBytesV1(
		registry.allocation,
		func(block []byte) error {
			if offset < 0 || offset+8 > len(block) ||
				(uintptr(unsafe.Pointer(&block[offset]))&7) != 0 {
				return ErrTextInternalInvariantV1
			}
			control := (*uint64)(unsafe.Pointer(&block[offset]))
			swapped = atomic.CompareAndSwapUint64(control, old, next)
			return nil
		},
	)
	return err == nil && swapped
}

func (registry *textReaderRegistryV1) claimV1(identity TextReaderIdentityV1) (uint64, error) {
	if registry == nil || identity < TextReaderDisplayV1 || identity > TextReaderEvidenceV1 {
		return 0, ErrTextInvalidBoundaryV1
	}
	if !registry.admission {
		return 0, ErrTextStaleHandleV1
	}
	slot := &registry.slots[identity-1]
	if slot.state != textReaderFreeV1 || slot.identity != identity || slot.generation == 0 {
		return 0, ErrTextReaderBusyV1
	}
	offset := int(TextSnapshotLeaseBytesV1) +
		int(identity-1)*int(TextReaderSlotBytesV1)
	free := textReaderControlV1(textReaderFreeV1, slot.generation)
	reserved := textReaderControlV1(textReaderReservedV1, slot.generation)
	claimed := textReaderControlV1(textReaderClaimedV1, slot.generation)
	if !registry.compareAndSwapPhysicalControlV1(offset, free, reserved) {
		return 0, ErrTextInternalInvariantV1
	}
	slot.state = textReaderReservedV1
	handle := uint64(slot.generation)<<32 | uint64(identity)
	if !registry.compareAndSwapPhysicalControlV1(offset, reserved, claimed) {
		return 0, ErrTextInternalInvariantV1
	}
	slot.state = textReaderClaimedV1
	return handle, nil
}

func (registry *textReaderRegistryV1) closeAdmissionV1() bool {
	if registry == nil || !registry.admission {
		return false
	}
	open := textSnapshotControlV1(textSnapshotOpenStateV1, registry.snapshotGeneration)
	closing := textSnapshotControlV1(textSnapshotClosingStateV1, registry.snapshotGeneration)
	if !registry.compareAndSwapPhysicalControlV1(0, open, closing) {
		return false
	}
	registry.admission = false
	return true
}

func (registry *textReaderRegistryV1) reclaimableV1() bool {
	if registry == nil || registry.admission {
		return false
	}
	for _, slot := range registry.slots {
		if slot.state != textReaderFreeV1 && slot.state != textReaderReleasedV1 {
			return false
		}
	}
	return true
}

func (registry *textReaderRegistryV1) retireV1() bool {
	if registry == nil || !registry.reclaimableV1() {
		return false
	}
	for index := range registry.slots {
		slot := &registry.slots[index]
		offset := int(TextSnapshotLeaseBytesV1) + index*int(TextReaderSlotBytesV1)
		old := textReaderControlV1(slot.state, slot.generation)
		retired := textReaderControlV1(textReaderRetiredV1, slot.generation)
		if !registry.compareAndSwapPhysicalControlV1(offset, old, retired) {
			return false
		}
		slot.state = textReaderRetiredV1
	}
	closing := textSnapshotControlV1(textSnapshotClosingStateV1, registry.snapshotGeneration)
	retired := textSnapshotControlV1(textSnapshotRetiredStateV1, registry.snapshotGeneration)
	return registry.compareAndSwapPhysicalControlV1(0, closing, retired)
}

func (registry *textReaderRegistryV1) releaseV1(handle uint64) error {
	if registry == nil || handle == 0 {
		return ErrTextStaleHandleV1
	}
	identity := TextReaderIdentityV1(uint32(handle))
	if identity < TextReaderDisplayV1 || identity > TextReaderEvidenceV1 {
		return ErrTextStaleHandleV1
	}
	slot := &registry.slots[identity-1]
	if slot.state != textReaderClaimedV1 || uint32(handle>>32) != slot.generation {
		return ErrTextStaleHandleV1
	}
	offset := int(TextSnapshotLeaseBytesV1) +
		int(identity-1)*int(TextReaderSlotBytesV1)
	claimed := textReaderControlV1(textReaderClaimedV1, slot.generation)
	released := textReaderControlV1(textReaderReleasedV1, slot.generation)
	if !registry.compareAndSwapPhysicalControlV1(offset, claimed, released) {
		return ErrTextInternalInvariantV1
	}
	slot.state = textReaderReleasedV1
	return nil
}

func (registry *textReaderRegistryV1) plaintextAllowedV1(handle uint64) bool {
	if registry == nil || handle == 0 {
		return false
	}
	identity := TextReaderIdentityV1(uint32(handle))
	if identity < TextReaderDisplayV1 || identity > TextReaderEvidenceV1 {
		return false
	}
	slot := registry.slots[identity-1]
	return slot.state == textReaderClaimedV1 && uint32(handle>>32) == slot.generation &&
		identity != TextReaderEvidenceV1
}

func (registry *textReaderRegistryV1) validLeaseV1(
	handle uint64,
	identity TextReaderIdentityV1,
) bool {
	if registry == nil || handle == 0 || identity < TextReaderUIV1 ||
		identity > TextReaderEvidenceV1 || TextReaderIdentityV1(uint32(handle)) != identity {
		return false
	}
	slot := registry.slots[identity-1]
	return slot.state == textReaderClaimedV1 && uint32(handle>>32) == slot.generation
}
