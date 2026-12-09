package surfacetext

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"tetra_language/compiler/runtime/runtimeabi"
	"unicode/utf8"
)

const (
	TextProfileSHA256V1 = "e8f4b5e4a01b474e1cd6a7c264a3dd5bc0bd7af54e0ccf25ea5e4851b29fbda0"

	TextDocumentUTF8LimitV1         uint64 = 1_000_000
	TextDocumentScalarLimitV1       uint64 = 1_000_000
	TextDocumentGraphemeLimitV1     uint64 = 1_000_000
	TextDocumentHardLineLimitV1     uint64 = 65_536
	TextParagraphUTF8LimitV1        uint64 = 262_144
	TextGraphemeUTF8LimitV1         uint64 = 4_096
	TextLeafPayloadBytesV1                 = 4_096
	TextLeafMinimumBytesV1                 = 2_048
	TextLeafCountLimitV1                   = 512
	TextRopeNodeCountLimitV1               = 640
	TextRopeEdgeCountLimitV1               = 639
	TextHistoryEntryLimitV1                = 4_096
	TextHistoryEditorPayloadLimitV1 uint64 = 4_194_304
	TextHistoryDomainPayloadLimitV1 uint64 = 16_777_216
	TextSnapshotReaderCountV1              = 4
	TextSourceGenerationMaximumV1   uint64 = math.MaxInt64

	TextDocumentHeaderBytesV1             uint64 = 256
	TextRopeNodeBytesV1                   uint64 = 128
	TextRopeEdgeBytesV1                   uint64 = 64
	TextSelectionBytesV1                  uint64 = 64
	TextSnapshotLeaseBytesV1              uint64 = 128
	TextReaderSlotBytesV1                 uint64 = 64
	TextChunkBytesV1                      uint64 = 4_224
	TextBlobHeaderBytesV1                 uint64 = 128
	TextHistoryEntryBytesV1               uint64 = 256
	TextPublishedGenerationBytesV1        uint64 = 384
	TextSemanticReservationBytesV1        uint64 = 128
	TextTransactionScratchWorstCaseV1     uint64 = 6_744_334
	TextSemanticEventQueueLimitV1         uint32 = 64
	TextSemanticReservationDeadlineNSV1   uint64 = 100_000_000
	textChunkPayloadOffsetV1                     = 128
	textRopePackingRingEntriesV1                 = TextLeafPayloadBytesV1 + 1
	textDocumentContentDigestDomainV1            = "tetra.text.document-content.v1\x00"
	textSemanticReservationDigestDomainV1        = "tetra.text.semantic-reservation.v1\x00"
	textDocumentReadyStateV1              uint64 = 1
	textDocumentPublishingStateV1         uint64 = 4
	textDocumentDrainingStateV1           uint64 = 5
	textDocumentClosedStateV1             uint64 = 6
	textDocumentRetiredStateV1            uint64 = 7
	textControlEpochMaximumV1                    = uint64(1<<48 - 1)
	textChunkLiveTextFlagV1               uint32 = 1
	textChunkHistoryFlagV1                uint32 = 2
	textBlobHistoryFlagV1                 uint32 = 1
	textSemanticEventTextChangedV1        uint32 = 1 << 0
	textSemanticEventSelectionChangedV1   uint32 = 1 << 1
	textSemanticEventCaretMovedV1         uint32 = 1 << 2
	textSemanticReservedStateV1           uint8  = 1
	textSemanticPublishedStateV1          uint8  = 2
	textSemanticCanceledStateV1           uint8  = 3
	textSemanticRetiredStateV1            uint8  = 4
)

var (
	ErrTextInvalidUTF8V1       = errors.New("surface text: invalid UTF-8")
	ErrTextInvalidScalarV1     = errors.New("surface text: invalid scalar")
	ErrTextDocumentLimitV1     = errors.New("surface text: document limit")
	ErrTextParagraphLimitV1    = errors.New("surface text: paragraph limit")
	ErrTextGraphemeLimitV1     = errors.New("surface text: grapheme limit")
	ErrTextRopeLimitV1         = errors.New("surface text: rope limit")
	ErrTextHistoryLimitV1      = errors.New("surface text: history limit")
	ErrTextInvalidBoundaryV1   = errors.New("surface text: invalid boundary")
	ErrTextMemoryLimitV1       = errors.New("surface text: memory limit")
	ErrTextMemoryPairV1        = errors.New("surface text: invalid memory pair")
	ErrTextMemoryScrubV1       = errors.New("surface text: memory scrub failed")
	ErrTextMemoryDivergenceV1  = errors.New("surface text: memrt/governor divergence")
	ErrTextReaderBusyV1        = errors.New("surface text: reader identity busy")
	ErrTextStaleHandleV1       = errors.New("surface text: stale handle")
	ErrTextGenerationLimitV1   = errors.New("surface text: generation limit")
	ErrTextInternalInvariantV1 = errors.New("surface text: internal invariant")
)

type TextDomainIdentityV1 struct {
	Ordinal                 uint32
	OwnerHandle             uint64
	OwnerGeneration         uint64
	RootGeneration          uint64
	PrivacyDescriptorDigest [32]byte
}

func (identity TextDomainIdentityV1) validV1() bool {
	return identity.Ordinal < TextDomainCountV1 &&
		identity.OwnerHandle == uint64(identity.Ordinal)+1 &&
		identity.OwnerGeneration != 0 && identity.RootGeneration == 1 &&
		identity.PrivacyDescriptorDigest != ([32]byte{})
}

// TextMemoryV1 deliberately exposes operations, not a Memory pair. Each call
// must resolve and authenticate the ACTIVE V1-043 SURFACE_TEXT row again.
type TextMemoryV1 interface {
	AllocateSurfaceTextV1(
		ordinal uint32,
		ownerHandle uint64,
		ownerGeneration uint64,
		rootGeneration uint64,
		privacyDigest [32]byte,
		requested uint64,
		alignment uint64,
	) (pointer uint64, token uint64, usable uint64, err error)
	DropSurfaceTextV1(
		ordinal uint32,
		ownerHandle uint64,
		ownerGeneration uint64,
		rootGeneration uint64,
		privacyDigest [32]byte,
		pointer uint64,
		token uint64,
		requested uint64,
	) error
	WithSurfaceTextBytesV1(
		ordinal uint32,
		ownerHandle uint64,
		ownerGeneration uint64,
		rootGeneration uint64,
		privacyDigest [32]byte,
		pointer uint64,
		token uint64,
		requested uint64,
		use func([]byte) error,
	) error
	SurfaceTextLiveLogicalBytesV1(
		ordinal uint32,
		ownerHandle uint64,
		ownerGeneration uint64,
		rootGeneration uint64,
		privacyDigest [32]byte,
	) (uint64, error)
}

type TextMetricsV1 struct {
	UTF8Bytes             uint64
	Scalars               uint64
	Graphemes             uint64
	HardLines             uint64
	Paragraphs            uint64
	MaxParagraphUTF8Bytes uint64
	MaxGraphemeUTF8Bytes  uint64
}

func ValidateTextMetricsV1(metrics TextMetricsV1) error {
	if metrics.UTF8Bytes > TextDocumentUTF8LimitV1 ||
		metrics.Scalars > TextDocumentScalarLimitV1 ||
		metrics.Graphemes > TextDocumentGraphemeLimitV1 ||
		metrics.HardLines > TextDocumentHardLineLimitV1 {
		return ErrTextDocumentLimitV1
	}
	if metrics.Paragraphs != metrics.HardLines+1 ||
		metrics.MaxParagraphUTF8Bytes > TextParagraphUTF8LimitV1 {
		return ErrTextParagraphLimitV1
	}
	if metrics.MaxGraphemeUTF8Bytes > TextGraphemeUTF8LimitV1 {
		return ErrTextGraphemeLimitV1
	}
	return nil
}

type TextLeafRangeV1 struct {
	StartAtom int
	EndAtom   int
	Bytes     uint32
}

// PackGraphemeAtomsV1 computes the frozen minimum-edge partition in O(atoms).
// Equal-cost candidates select the greatest predecessor boundary.
func PackGraphemeAtomsV1(
	atoms []uint16,
	beginsDocument bool,
	endsDocument bool,
) ([]TextLeafRangeV1, error) {
	if len(atoms) == 0 {
		if beginsDocument && endsDocument {
			return []TextLeafRangeV1{{}}, nil
		}
		return nil, ErrTextRopeLimitV1
	}
	if uint64(len(atoms)) > TextDocumentGraphemeLimitV1 {
		return nil, ErrTextDocumentLimitV1
	}
	predecessorDistance := make([]uint16, len(atoms)+1)
	prefixRing := make([]uint32, textRopePackingRingEntriesV1)
	indexRing := make([]uint32, textRopePackingRingEntriesV1)
	costRing := make([]uint16, textRopePackingRingEntriesV1)
	for index := range costRing {
		costRing[index] = math.MaxUint16
	}
	indexRing[0] = 0
	prefixRing[0] = 0
	costRing[0] = 0
	deque := make([]uint16, textRopePackingRingEntriesV1)
	dequeHead, dequeLength := 0, 0
	lookup := func(index int) (uint32, uint16, bool) {
		slot := index % textRopePackingRingEntriesV1
		if indexRing[slot] != uint32(index) {
			return 0, 0, false
		}
		return prefixRing[slot], costRing[slot], true
	}
	dequeIndex := func(offset int) (int, bool) {
		if offset < 0 || offset >= dequeLength {
			return 0, false
		}
		slot := int(deque[(dequeHead+offset)%len(deque)])
		return int(indexRing[slot]), true
	}
	popFront := func() {
		dequeHead = (dequeHead + 1) % len(deque)
		dequeLength--
	}
	popBack := func() { dequeLength-- }
	pushBack := func(index int) error {
		_, candidateCost, ok := lookup(index)
		if !ok || candidateCost == math.MaxUint16 || dequeLength == len(deque) {
			return ErrTextInternalInvariantV1
		}
		for dequeLength != 0 {
			lastIndex, valid := dequeIndex(dequeLength - 1)
			if !valid {
				return ErrTextInternalInvariantV1
			}
			_, lastCost, valid := lookup(lastIndex)
			if !valid {
				return ErrTextInternalInvariantV1
			}
			if lastCost < candidateCost || lastCost == candidateCost && lastIndex > index {
				break
			}
			popBack()
		}
		position := (dequeHead + dequeLength) % len(deque)
		deque[position] = uint16(index % textRopePackingRingEntriesV1)
		dequeLength++
		return nil
	}
	better := func(candidate int, candidateCost uint16, current int, currentCost uint16) bool {
		return current < 0 || candidateCost < currentCost ||
			candidateCost == currentCost && candidate > current
	}
	add := 0
	var prefixEnd uint64
	for end := 1; end <= len(atoms); end++ {
		atomBytes := atoms[end-1]
		if atomBytes == 0 || uint64(atomBytes) > TextGraphemeUTF8LimitV1 ||
			prefixEnd > math.MaxUint32-uint64(atomBytes) {
			return nil, ErrTextGraphemeLimitV1
		}
		prefixEnd += uint64(atomBytes)
		upper := uint64(0)
		if prefixEnd >= TextLeafMinimumBytesV1 {
			upper = prefixEnd - TextLeafMinimumBytesV1
			for add < end {
				prefixAdd, costAdd, ok := lookup(add)
				if !ok {
					return nil, ErrTextInternalInvariantV1
				}
				if uint64(prefixAdd) > upper {
					break
				}
				if costAdd != math.MaxUint16 {
					if err := pushBack(add); err != nil {
						return nil, err
					}
				}
				add++
			}
		}
		lower := uint64(0)
		if prefixEnd > TextLeafPayloadBytesV1 {
			lower = prefixEnd - TextLeafPayloadBytesV1
		}
		for dequeLength != 0 {
			frontIndex, ok := dequeIndex(0)
			if !ok {
				return nil, ErrTextInternalInvariantV1
			}
			frontPrefix, _, ok := lookup(frontIndex)
			if !ok {
				return nil, ErrTextInternalInvariantV1
			}
			if uint64(frontPrefix) >= lower {
				break
			}
			popFront()
		}
		candidate := -1
		candidateCost := uint16(math.MaxUint16)
		if dequeLength != 0 {
			var ok bool
			candidate, ok = dequeIndex(0)
			if !ok {
				return nil, ErrTextInternalInvariantV1
			}
			_, candidateCost, ok = lookup(candidate)
			if !ok {
				return nil, ErrTextInternalInvariantV1
			}
		}
		singleton := end - 1
		_, singletonCost, ok := lookup(singleton)
		if ok && singletonCost != math.MaxUint16 &&
			better(singleton, singletonCost, candidate, candidateCost) {
			candidate = singleton
			candidateCost = singletonCost
		}
		if beginsDocument && prefixEnd <= TextLeafPayloadBytesV1 &&
			better(0, 0, candidate, candidateCost) {
			candidate = 0
			candidateCost = 0
		}
		if endsDocument && end == len(atoms) {
			for start := end - 1; start >= 0; start-- {
				prefixStart, startCost, ok := lookup(start)
				if !ok {
					return nil, ErrTextInternalInvariantV1
				}
				if prefixEnd-uint64(prefixStart) > TextLeafPayloadBytesV1 {
					break
				}
				if startCost != math.MaxUint16 &&
					better(start, startCost, candidate, candidateCost) {
					candidate = start
					candidateCost = startCost
				}
			}
		}
		currentCost := uint16(math.MaxUint16)
		if candidate >= 0 {
			if end-candidate > math.MaxUint16 || candidateCost >= math.MaxUint16-1 {
				return nil, ErrTextRopeLimitV1
			}
			currentCost = candidateCost + 1
			predecessorDistance[end] = uint16(end - candidate)
		}
		slot := end % textRopePackingRingEntriesV1
		indexRing[slot] = uint32(end)
		prefixRing[slot] = uint32(prefixEnd)
		costRing[slot] = currentCost
	}
	_, finalCost, ok := lookup(len(atoms))
	if !ok || predecessorDistance[len(atoms)] == 0 ||
		finalCost > TextLeafCountLimitV1 {
		return nil, ErrTextRopeLimitV1
	}
	ranges := make([]TextLeafRangeV1, int(finalCost))
	end := len(atoms)
	for index := len(ranges) - 1; index >= 0; index-- {
		distance := int(predecessorDistance[end])
		if distance <= 0 || distance > end {
			return nil, ErrTextInternalInvariantV1
		}
		start := end - distance
		var leafBytes uint32
		for _, atomBytes := range atoms[start:end] {
			leafBytes += uint32(atomBytes)
		}
		ranges[index] = TextLeafRangeV1{
			StartAtom: start,
			EndAtom:   end,
			Bytes:     leafBytes,
		}
		end = start
	}
	if end != 0 {
		return nil, ErrTextInternalInvariantV1
	}
	return ranges, nil
}

type textAtomV1 = uint16

type textScalarV1 struct {
	r      rune
	offset uint32
}

func segmentTextV1(data []byte) ([]textAtomV1, TextMetricsV1, error) {
	return scanTextV1(data, true)
}

func textMetricsForContentV1(data []byte) (TextMetricsV1, error) {
	_, metrics, err := scanTextV1(data, false)
	return metrics, err
}

func scanTextV1(data []byte, collectAtoms bool) ([]textAtomV1, TextMetricsV1, error) {
	if !utf8.Valid(data) {
		return nil, TextMetricsV1{}, ErrTextInvalidUTF8V1
	}
	metrics := TextMetricsV1{UTF8Bytes: uint64(len(data)), Paragraphs: 1}
	if metrics.UTF8Bytes > TextDocumentUTF8LimitV1 {
		return nil, metrics, ErrTextDocumentLimitV1
	}
	atomCapacity := len(data)
	if atomCapacity > int(TextDocumentGraphemeLimitV1) {
		atomCapacity = int(TextDocumentGraphemeLimitV1)
	}
	var atoms []textAtomV1
	if collectAtoms {
		atoms = make([]textAtomV1, 0, atomCapacity)
	}
	scalarCapacity := len(data)
	if scalarCapacity > int(TextParagraphUTF8LimitV1) {
		scalarCapacity = int(TextParagraphUTF8LimitV1)
	}
	scalars := make([]textScalarV1, 0, scalarCapacity)
	appendAtom := func(start uint32, end uint32) error {
		if end <= start {
			return ErrTextInternalInvariantV1
		}
		bytes := uint64(end - start)
		if bytes > TextGraphemeUTF8LimitV1 {
			return ErrTextGraphemeLimitV1
		}
		if metrics.Graphemes == TextDocumentGraphemeLimitV1 {
			return ErrTextDocumentLimitV1
		}
		metrics.Graphemes++
		if collectAtoms {
			atoms = append(atoms, textAtomV1(bytes))
		}
		if bytes > metrics.MaxGraphemeUTF8Bytes {
			metrics.MaxGraphemeUTF8Bytes = bytes
		}
		return nil
	}
	flushParagraph := func(paragraphBytes int) error {
		if paragraphBytes < 0 || uint64(paragraphBytes) > TextParagraphUTF8LimitV1 {
			return ErrTextParagraphLimitV1
		}
		if len(scalars) == 0 {
			if paragraphBytes != 0 {
				return ErrTextInternalInvariantV1
			}
			return nil
		}
		start := 0
		regionalRun := 0
		if graphemeClassOfV1(scalars[0].r) == textGraphemeRegionalIndicatorV1 {
			regionalRun = 1
		}
		for index := 1; index < len(scalars); index++ {
			shouldBreak := graphemeBreakAtV1(scalars, index, regionalRun)
			if shouldBreak {
				if err := appendAtom(scalars[start].offset, scalars[index].offset); err != nil {
					return err
				}
				start = index
			}
			if graphemeClassOfV1(scalars[index].r) == textGraphemeRegionalIndicatorV1 {
				if shouldBreak {
					regionalRun = 1
				} else {
					regionalRun++
				}
			} else {
				regionalRun = 0
			}
		}
		return appendAtom(scalars[start].offset, uint32(paragraphBytes))
	}
	paragraphStart := 0
	for offset := 0; offset < len(data); {
		r, width := utf8.DecodeRune(data[offset:])
		if !textScalarAllowedV1(r) {
			return nil, metrics, ErrTextInvalidScalarV1
		}
		paragraphBytes := offset + width - paragraphStart
		if uint64(paragraphBytes) > TextParagraphUTF8LimitV1 {
			return nil, metrics, ErrTextParagraphLimitV1
		}
		if metrics.Scalars == TextDocumentScalarLimitV1 {
			return nil, metrics, ErrTextDocumentLimitV1
		}
		scalars = append(scalars, textScalarV1{
			r: r, offset: uint32(offset - paragraphStart),
		})
		metrics.Scalars++
		if r == '\n' {
			if metrics.HardLines == TextDocumentHardLineLimitV1 {
				return nil, metrics, ErrTextDocumentLimitV1
			}
			metrics.HardLines++
			if uint64(paragraphBytes) > metrics.MaxParagraphUTF8Bytes {
				metrics.MaxParagraphUTF8Bytes = uint64(paragraphBytes)
			}
			if err := flushParagraph(paragraphBytes); err != nil {
				return nil, metrics, err
			}
			paragraphStart = offset + width
			scalars = scalars[:0]
		}
		offset += width
	}
	lastParagraphBytes := len(data) - paragraphStart
	if uint64(lastParagraphBytes) > metrics.MaxParagraphUTF8Bytes {
		metrics.MaxParagraphUTF8Bytes = uint64(lastParagraphBytes)
	}
	if err := flushParagraph(lastParagraphBytes); err != nil {
		return nil, metrics, err
	}
	metrics.Paragraphs = metrics.HardLines + 1
	if collectAtoms && metrics.Graphemes != uint64(len(atoms)) {
		return nil, metrics, ErrTextInternalInvariantV1
	}
	if err := ValidateTextMetricsV1(metrics); err != nil {
		return nil, metrics, err
	}
	return atoms, metrics, nil
}

type textGraphemeClassV1 uint8

const (
	textGraphemeOtherV1 textGraphemeClassV1 = iota
	textGraphemeCRV1
	textGraphemeLFV1
	textGraphemeControlV1
	textGraphemeExtendV1
	textGraphemeZWJV1
	textGraphemeRegionalIndicatorV1
	textGraphemePrependV1
	textGraphemeSpacingMarkV1
	textGraphemeLV1
	textGraphemeVV1
	textGraphemeTV1
	textGraphemeLVV1
	textGraphemeLVTV1
)

func graphemeBreakAtV1(scalars []textScalarV1, index int, regionalRun int) bool {
	if index <= 0 || index >= len(scalars) {
		return true
	}
	previous := graphemeClassOfV1(scalars[index-1].r)
	current := graphemeClassOfV1(scalars[index].r)
	if previous == textGraphemeCRV1 && current == textGraphemeLFV1 {
		return false
	}
	if previous == textGraphemeCRV1 || previous == textGraphemeLFV1 ||
		previous == textGraphemeControlV1 || current == textGraphemeCRV1 ||
		current == textGraphemeLFV1 || current == textGraphemeControlV1 {
		return true
	}
	if previous == textGraphemeLV1 && (current == textGraphemeLV1 ||
		current == textGraphemeVV1 || current == textGraphemeLVV1 ||
		current == textGraphemeLVTV1) {
		return false
	}
	if (previous == textGraphemeLVV1 || previous == textGraphemeVV1) &&
		(current == textGraphemeVV1 || current == textGraphemeTV1) {
		return false
	}
	if (previous == textGraphemeLVTV1 || previous == textGraphemeTV1) &&
		current == textGraphemeTV1 {
		return false
	}
	if current == textGraphemeExtendV1 || current == textGraphemeZWJV1 ||
		current == textGraphemeSpacingMarkV1 || previous == textGraphemePrependV1 {
		return false
	}
	if textUnicode17InCBPropertyV1(scalars[index].r) == textInCBConsonantV1 {
		lookback := index - 1
		seenLinker := false
		for lookback >= 0 {
			property := textUnicode17InCBPropertyV1(scalars[lookback].r)
			if property == textInCBLinkerV1 {
				seenLinker = true
				lookback--
				continue
			}
			if property == textInCBExtendV1 {
				lookback--
				continue
			}
			break
		}
		if seenLinker && lookback >= 0 &&
			textUnicode17InCBPropertyV1(scalars[lookback].r) == textInCBConsonantV1 {
			return false
		}
	}
	if current == textGraphemeOtherV1 && isExtendedPictographicV1(scalars[index].r) &&
		previous == textGraphemeZWJV1 {
		lookback := index - 2
		for lookback >= 0 && graphemeClassOfV1(scalars[lookback].r) == textGraphemeExtendV1 {
			lookback--
		}
		if lookback >= 0 && isExtendedPictographicV1(scalars[lookback].r) {
			return false
		}
	}
	if previous == textGraphemeRegionalIndicatorV1 &&
		current == textGraphemeRegionalIndicatorV1 {
		return regionalRun%2 == 0
	}
	return true
}

func graphemeClassOfV1(value rune) textGraphemeClassV1 {
	property := textUnicode17RangeValueV1(textUnicode17GraphemeRangesV1[:], value)
	if property > uint8(textGraphemeLVTV1) {
		return textGraphemeOtherV1
	}
	return textGraphemeClassV1(property)
}

func textScalarAllowedV1(value rune) bool {
	if value == 0 || value >= 0xd800 && value <= 0xdfff ||
		value >= 0xfdd0 && value <= 0xfdef || value&0xffff == 0xfffe ||
		value&0xffff == 0xffff {
		return false
	}
	if value < 0x20 {
		return value == '\t' || value == '\n'
	}
	return value < 0x7f || value > 0x9f
}

const (
	textInCBNoneV1 uint8 = iota
	textInCBConsonantV1
	textInCBLinkerV1
	textInCBExtendV1
)

func textUnicode17InCBPropertyV1(value rune) uint8 {
	return textUnicode17RangeValueV1(textUnicode17InCBRangesV1[:], value)
}

func isExtendedPictographicV1(value rune) bool {
	return textUnicode17RangeValueV1(
		textUnicode17ExtendedPictographicRangesV1[:], value,
	) != 0
}

func normalizeLineEndingsV1(data []byte) []byte {
	if len(data) == 0 {
		return nil
	}
	result := make([]byte, 0, len(data))
	for index := 0; index < len(data); index++ {
		if data[index] != '\r' {
			result = append(result, data[index])
			continue
		}
		if index+1 < len(data) && data[index+1] == '\n' {
			index++
		}
		result = append(result, '\n')
	}
	return result
}

func TextProfileDigestV1() [32]byte {
	var digest [32]byte
	raw, err := hex.DecodeString(TextProfileSHA256V1)
	if err != nil || len(raw) != len(digest) {
		panic("invalid frozen TextProfileV1 digest")
	}
	copy(digest[:], raw)
	return digest
}

func TextDocumentContentDigestV1(
	flags uint32,
	profileDigest [32]byte,
	privacyDigest [32]byte,
	content []byte,
) [32]byte {
	hash := sha256.New()
	_, _ = hash.Write([]byte(textDocumentContentDigestDomainV1))
	var scalar [8]byte
	binary.LittleEndian.PutUint32(scalar[:4], flags)
	_, _ = hash.Write(scalar[:4])
	_, _ = hash.Write(profileDigest[:])
	_, _ = hash.Write(privacyDigest[:])
	binary.LittleEndian.PutUint64(scalar[:], uint64(len(content)))
	_, _ = hash.Write(scalar[:])
	_, _ = hash.Write(content)
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return digest
}

type textAllocationV1 struct {
	pointer       uint64
	token         uint64
	requested     uint64
	usable        uint64
	class         TextChargeClassV1
	kind          textAllocationKindV1
	recordSlot    uint32
	chargeBytes   uint64
	reservationID uint64
}

type textAllocationKindV1 uint32

const (
	textAllocationUnknownV1 textAllocationKindV1 = iota
	textAllocationDocumentHeaderV1
	textAllocationChunkV1
	textAllocationNodeV1
	textAllocationEdgeV1
	textAllocationPublishedV1
	textAllocationHistoryV1
	textAllocationReaderRegistryV1
	textAllocationHistoryChunkV1
	textAllocationHistoryBlobV1
	textAllocationSemanticReservationV1
)

type textLeafV1 struct {
	allocation          textAllocationV1
	nodeAllocation      textAllocationV1
	chunkHandle         uint64
	nodeHandle          uint64
	used                uint32
	metrics             TextMetricsV1
	digest              [32]byte
	firstParagraphBytes uint64
	lastParagraphBytes  uint64
	atomLengths         []uint16
}

type textRopeV1 struct {
	leaves         []textLeafV1
	allocations    []textAllocationV1
	newAllocations []textAllocationV1
	reclaimOrder   []textAllocationV1
	metrics        TextMetricsV1
	leafCount      uint32
	nodeCount      uint32
	edgeCount      uint32
	digest         [32]byte
	charge         TextChargeVectorV1
	reservation    uint64
	rootHandle     uint64
	published      textAllocationV1
	readers        textAllocationV1
	semantic       *textSemanticReservationV1
	nextSlot       uint32
	tree           *textBuiltNodeV1
}

type textSemanticReservationContextV1 struct {
	windowHandle        uint64
	semanticID          uint64
	documentGeneration  uint64
	requiredEventMask   uint32
	deadlineMonotonicNS uint64
}

type textSemanticReservationV1 struct {
	document            *DocumentV1
	allocation          textAllocationV1
	handle              uint64
	windowHandle        uint64
	semanticID          uint64
	documentGeneration  uint64
	requiredEventMask   uint32
	reservedSlotCount   uint32
	deadlineMonotonicNS uint64
	digest              [32]byte
	state               uint8
	creditsReleased     bool
}

type TextDocumentConfigV1 struct {
	Flags              uint32
	WindowHandle       uint64
	SemanticID         uint64
	InitialMonotonicNS uint64
	InitialCaretByte   uint64
}

type TextLegacyFlatBufferV1 struct {
	Bytes             []byte
	CaretByte         uint64
	CompositionActive bool
	imported          bool
}

func (legacy *TextLegacyFlatBufferV1) ImportedV1() bool {
	return legacy != nil && legacy.imported
}

func normalizeLegacyLineEndingsV1(
	data []byte,
	caret uint64,
) ([]byte, uint64, bool) {
	if caret > uint64(len(data)) {
		return nil, 0, false
	}
	result := make([]byte, 0, len(data))
	mappedCaret := uint64(0)
	mapped := false
	for index := 0; index < len(data); {
		if uint64(index) == caret {
			mappedCaret = uint64(len(result))
			mapped = true
		}
		if data[index] != '\r' {
			result = append(result, data[index])
			index++
			continue
		}
		if index+1 < len(data) && data[index+1] == '\n' {
			if caret == uint64(index+1) {
				return nil, 0, false
			}
			index += 2
		} else {
			index++
		}
		result = append(result, '\n')
	}
	if caret == uint64(len(data)) {
		mappedCaret = uint64(len(result))
		mapped = true
	}
	if !mapped {
		return nil, 0, false
	}
	return result, mappedCaret, true
}

// ImportLegacyFlatBufferV1 copies one caller-owned legacy buffer into a new
// v1 rope. It never shares storage or rounds an interior grapheme caret.
func ImportLegacyFlatBufferV1(
	identity TextDomainIdentityV1,
	governor *TextGovernorV1,
	memory TextMemoryV1,
	legacy *TextLegacyFlatBufferV1,
	config TextDocumentConfigV1,
) (*DocumentV1, TextStatusV1) {
	if legacy == nil || legacy.CompositionActive || config.InitialCaretByte != 0 {
		return nil, TextStatusInvalidV1
	}
	if legacy.imported {
		return nil, TextStatusStaleGenerationV1
	}
	content, caret, ok := normalizeLegacyLineEndingsV1(legacy.Bytes, legacy.CaretByte)
	if !ok {
		return nil, TextStatusInvalidV1
	}
	atoms, _, err := segmentTextV1(content)
	if err != nil {
		return nil, statusFromTextErrorV1(err)
	}
	if _, err = textGraphemeOrdinalAtByteV1(atoms, caret); err != nil {
		return nil, TextStatusInvalidV1
	}
	config.InitialCaretByte = caret
	document, status := NewDocumentV1(identity, governor, memory, content, config)
	if status != TextStatusOKV1 {
		return nil, status
	}
	legacy.imported = true
	return document, TextStatusOKV1
}

type TextAffinityV1 uint32

const (
	TextAffinityUpstreamV1 TextAffinityV1 = iota + 1
	TextAffinityDownstreamV1
)

const TextSelectionUserInitiatedFlagV1 uint32 = 1 << 1

type TextPositionV1 struct {
	ByteOffset      uint64
	GraphemeOrdinal uint64
	Affinity        TextAffinityV1
}

type TextSelectionV1 struct {
	Generation uint64
	Anchor     TextPositionV1
	Focus      TextPositionV1
	Flags      uint32
}

type TextDocumentSnapshotV1 struct {
	DocumentGeneration uint64
	SnapshotGeneration uint64
	PublicationHandle  uint64
	Selection          TextSelectionV1
	Metrics            TextMetricsV1
	ContentDigest      [32]byte
	LeafCount          uint32
	NodeCount          uint32
	EdgeCount          uint32
	UndoCount          uint32
	RedoCount          uint32
}

type TextFaultPointV1 uint32

const (
	TextFaultNoneV1 TextFaultPointV1 = iota
	TextFaultBeforePublicationV1
)

type TextHistoryKindV1 uint32

const (
	TextHistoryTypeV1 TextHistoryKindV1 = iota + 1
	TextHistoryPasteV1
	TextHistoryCutV1
	TextHistoryDeleteV1
	TextHistoryReplaceV1
	TextHistoryIMECommitV1
)

type TextScriptV1 uint16

const (
	TextScriptCommonV1 TextScriptV1 = iota + 1
	TextScriptLatinV1
	TextScriptCyrillicV1
	TextScriptGreekV1
	TextScriptArmenianV1
	TextScriptHebrewV1
	TextScriptArabicV1
	TextScriptGeorgianV1
)

type TextDirectionV1 uint8

const (
	TextDirectionLTRV1 TextDirectionV1 = iota + 1
	TextDirectionRTLV1
)

type TextEditContextV1 struct {
	EditorEpoch             uint64
	PrivacyDescriptorDigest [32]byte
	Script                  TextScriptV1
	Direction               TextDirectionV1
	MonotonicNS             uint64
}

func (context TextEditContextV1) validV1(identity TextDomainIdentityV1) bool {
	return context.EditorEpoch > 0 && context.EditorEpoch <= TextSourceGenerationMaximumV1 &&
		context.PrivacyDescriptorDigest == identity.PrivacyDescriptorDigest &&
		context.Script >= TextScriptCommonV1 && context.Script <= TextScriptGeorgianV1 &&
		context.Direction >= TextDirectionLTRV1 && context.Direction <= TextDirectionRTLV1 &&
		context.MonotonicNS > 0
}

type DocumentV1 struct {
	mu sync.Mutex

	control  atomic.Uint64
	identity TextDomainIdentityV1
	governor *TextGovernorV1
	memory   TextMemoryV1
	config   TextDocumentConfigV1
	draining bool
	closed   bool
	corrupt  bool
	fault    TextFaultPointV1

	documentGeneration uint64
	snapshotGeneration uint64
	publicationHandle  uint64
	nextHandleSlot     uint32
	nextRecordSlot     uint32
	nextHistoryID      uint64
	editorHandle       uint64
	selection          TextSelectionV1
	root               textRopeV1
	header             textAllocationV1
	history            textHistoryV1
	reservations       []TextReservationV1
	currentReaders     *textReaderRegistryV1
	retired            []textRetiredGenerationV1
	allocationRefs     map[uint64]uint32
	semanticCredits    uint32
	coalescingClosed   bool
}

type textRetiredGenerationV1 struct {
	publicationHandle uint64
	root              textRopeV1
	readers           *textReaderRegistryV1
}

func NewDocumentV1(
	identity TextDomainIdentityV1,
	governor *TextGovernorV1,
	memory TextMemoryV1,
	initial []byte,
	config TextDocumentConfigV1,
) (*DocumentV1, TextStatusV1) {
	if !identity.validV1() || governor == nil || memory == nil ||
		config.Flags&^uint32(0x0f) != 0 || config.WindowHandle == 0 ||
		config.SemanticID == 0 || config.InitialMonotonicNS == 0 ||
		config.InitialMonotonicNS > math.MaxUint64-TextSemanticReservationDeadlineNSV1 {
		return nil, TextStatusInvalidV1
	}
	content := normalizeLineEndingsV1(initial)
	atoms, metrics, err := segmentTextV1(content)
	if err != nil {
		return nil, statusFromTextErrorV1(err)
	}
	initialCaretGrapheme, err := textGraphemeOrdinalAtByteV1(atoms, config.InitialCaretByte)
	if err != nil || config.InitialCaretByte > uint64(len(content)) {
		return nil, TextStatusInvalidV1
	}
	document := &DocumentV1{
		identity: identity, governor: governor, memory: memory, config: config,
		documentGeneration: 1, snapshotGeneration: 1, nextHandleSlot: 1,
		nextRecordSlot: 1, nextHistoryID: 1, editorHandle: uint64(1)<<32 | 1,
		selection:      collapsedTextSelectionV1(1, config.InitialCaretByte, initialCaretGrapheme),
		history:        newTextHistoryV1(TextHistoryEntryLimitV1, TextHistoryEditorPayloadLimitV1),
		allocationRefs: make(map[uint64]uint32),
	}
	ranges, err := packTextAtomsV1(atoms)
	if err != nil {
		return nil, statusFromTextErrorV1(err)
	}
	charge, nodeCount, edgeCount := textRopeChargeV1(ranges, true)
	scratch := textScratchChargeV1(uint64(len(content)), uint64(len(atoms)))
	charge[TextChargeTransactionScratchV1-1] = scratch
	reservation, status := governor.ReserveV1(identity.Ordinal, charge)
	if status != TextStatusOKV1 {
		return nil, status
	}
	document.reservations = append(document.reservations, reservation)
	header, err := document.allocateV1(
		TextDocumentHeaderBytesV1, 64, TextChargeLiveTextV1, reservation.ID,
	)
	if err != nil {
		return nil, document.rollbackInitialV1(err, nil)
	}
	header.kind = textAllocationDocumentHeaderV1
	document.header = header
	root, err := document.buildRopeV1(
		content, atoms, ranges, metrics, nodeCount, edgeCount, reservation.ID,
		textSemanticReservationContextV1{
			windowHandle: config.WindowHandle, semanticID: config.SemanticID,
			documentGeneration: 1,
			requiredEventMask: textSemanticEventTextChangedV1 |
				textSemanticEventSelectionChangedV1 | textSemanticEventCaretMovedV1,
			deadlineMonotonicNS: config.InitialMonotonicNS + TextSemanticReservationDeadlineNSV1,
		},
	)
	if err != nil {
		cleanupErr := document.scrubDropV1(header)
		document.header = textAllocationV1{}
		return nil, document.rollbackInitialV1(err, cleanupErr)
	}
	root.reservation = reservation.ID
	publicationHandle, err := document.previewHandleV1()
	if err != nil {
		cleanupErr := errors.Join(
			document.cancelTextSemanticReservationV1(root.semantic),
			document.scrubDropRopeV1(root),
			document.scrubDropV1(header),
		)
		return nil, document.rollbackInitialV1(err, cleanupErr)
	}
	if err = document.writePublishedGenerationV1(
		root, publicationHandle, document.documentGeneration, document.snapshotGeneration,
		document.selection, document.history,
	); err == nil {
		err = document.validatePublishedGenerationV1(
			root, publicationHandle, document.documentGeneration,
			document.snapshotGeneration, document.selection, document.history,
		)
	}
	if err != nil {
		cleanupErr := errors.Join(
			document.cancelTextSemanticReservationV1(root.semantic),
			document.scrubDropRopeV1(root),
			document.scrubDropV1(header),
		)
		return nil, document.rollbackInitialV1(err, cleanupErr)
	}
	readers, err := document.initializeTextReaderRegistryV1(
		root, publicationHandle, document.snapshotGeneration,
	)
	if err == nil {
		err = document.validateStagedPublicationV1(
			root, publicationHandle, document.documentGeneration,
			document.snapshotGeneration, document.selection, document.history,
			readers,
		)
	}
	if err != nil {
		cleanupErr := errors.Join(
			document.cancelTextSemanticReservationV1(root.semantic),
			document.scrubDropRopeV1(root),
			document.scrubDropV1(header),
		)
		return nil, document.rollbackInitialV1(err, cleanupErr)
	}
	if err = document.registerRootAllocationsV1(root); err != nil {
		cleanupErr := errors.Join(
			document.cancelTextSemanticReservationV1(root.semantic),
			document.scrubDropRopeV1(root),
			document.scrubDropV1(header),
		)
		return nil, document.rollbackInitialV1(err, cleanupErr)
	}
	if err = document.publishTextSemanticReservationV1(root.semantic); err != nil {
		cleanupErr := errors.Join(
			document.unregisterStagedRootAllocationsV1(root),
			document.cancelTextSemanticReservationV1(root.semantic),
			document.scrubDropRopeV1(root),
			document.scrubDropV1(header),
		)
		return nil, document.rollbackInitialV1(err, cleanupErr)
	}
	document.commitHandleV1()
	document.root = root
	document.nextRecordSlot = root.nextSlot
	document.publicationHandle = publicationHandle
	document.currentReaders = readers
	document.control.Store(textDocumentControlV1(textDocumentReadyStateV1, 1))
	document.writeHeaderV1()
	if document.corrupt {
		cleanupErr := errors.Join(
			document.unregisterStagedRootAllocationsV1(root),
			document.cancelTextSemanticReservationV1(root.semantic),
			document.scrubDropRopeV1(root),
			document.scrubDropV1(header),
		)
		return nil, document.rollbackInitialV1(
			ErrTextInternalInvariantV1, cleanupErr,
		)
	}
	var scratchVector TextChargeVectorV1
	scratchVector[TextChargeTransactionScratchV1-1] = scratch
	if status := document.releasePartV1(0, scratchVector); status != TextStatusOKV1 {
		document.failStopLockedV1()
		return nil, status
	}
	return document, TextStatusOKV1
}

func (document *DocumentV1) rollbackInitialV1(
	cause error,
	cleanupErr error,
) TextStatusV1 {
	status := statusFromTextErrorV1(cause)
	if document == nil || len(document.reservations) != 1 ||
		cleanupErr != nil || status == TextStatusCorruptV1 {
		if document != nil {
			document.failStopLockedV1()
		}
		return TextStatusCorruptV1
	}
	if releaseStatus := document.governor.ReleaseV1(
		document.reservations[0],
	); releaseStatus != TextStatusOKV1 {
		document.failStopLockedV1()
		return TextStatusCorruptV1
	}
	document.reservations = nil
	return status
}

func textScratchChargeV1(bytes, atoms uint64) uint64 {
	if bytes > TextDocumentUTF8LimitV1 || atoms > TextDocumentGraphemeLimitV1 {
		return TextChargeClassCapBytesV1(TextChargeTransactionScratchV1) + 1
	}
	paragraphBytes := minTextUint64V1(bytes, TextParagraphUTF8LimitV1)
	paragraphScalars := minTextUint64V1(bytes, TextParagraphUTF8LimitV1)
	charge := atoms*2 + (atoms+1)*2 + paragraphScalars*8 + paragraphBytes +
		paragraphScalars + 16_388 + 16_388 + 8_194 + 8_194 + 8_192 + 65_536
	if charge > TextTransactionScratchWorstCaseV1 {
		return TextChargeClassCapBytesV1(TextChargeTransactionScratchV1) + 1
	}
	return charge
}

func minTextUint64V1(left, right uint64) uint64 {
	if left < right {
		return left
	}
	return right
}

func packTextAtomsV1(atoms []textAtomV1) ([]TextLeafRangeV1, error) {
	return packTextAtomsWithBoundsV1(atoms, true, true)
}

func packTextAtomsWithBoundsV1(
	atoms []textAtomV1,
	beginsDocument bool,
	endsDocument bool,
) ([]TextLeafRangeV1, error) {
	for _, atomBytes := range atoms {
		if atomBytes == 0 || uint64(atomBytes) > TextGraphemeUTF8LimitV1 {
			return nil, ErrTextGraphemeLimitV1
		}
	}
	return PackGraphemeAtomsV1(atoms, beginsDocument, endsDocument)
}

func textAtomLengthsV1(atoms []textAtomV1) ([]uint16, error) {
	for _, atomBytes := range atoms {
		if atomBytes == 0 || uint64(atomBytes) > TextGraphemeUTF8LimitV1 {
			return nil, ErrTextGraphemeLimitV1
		}
	}
	return append([]uint16(nil), atoms...), nil
}

type textLeafSplicePlanV1 struct {
	firstOldLeaf int
	lastOldLeaf  int
	windowStart  uint64
	windowEnd    uint64
	payload      []byte
	atoms        []textAtomV1
	ranges       []TextLeafRangeV1
}

func textAffectedParagraphSpanV1(
	content []byte,
	start uint64,
	end uint64,
) (uint64, uint64, error) {
	if start > end || end > uint64(len(content)) {
		return 0, 0, ErrTextInvalidBoundaryV1
	}
	paragraphStart := uint64(0)
	for index := int(start) - 1; index >= 0; index-- {
		if content[index] == '\n' {
			paragraphStart = uint64(index + 1)
			break
		}
	}
	paragraphEnd := uint64(len(content))
	if end < uint64(len(content)) {
		for index := int(end); index < len(content); index++ {
			if content[index] == '\n' {
				paragraphEnd = uint64(index + 1)
				break
			}
		}
	}
	return paragraphStart, paragraphEnd, nil
}

func planTextLeafSpliceV1(
	root textRopeV1,
	oldContent []byte,
	start uint64,
	end uint64,
	replacement []byte,
) (textLeafSplicePlanV1, error) {
	if len(root.leaves) == 0 || root.metrics.UTF8Bytes != uint64(len(oldContent)) {
		return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
	}
	spanStart, spanEnd, err := textAffectedParagraphSpanV1(oldContent, start, end)
	if err != nil {
		return textLeafSplicePlanV1{}, err
	}
	starts := make([]uint64, len(root.leaves))
	ends := make([]uint64, len(root.leaves))
	var cursor uint64
	for index, leaf := range root.leaves {
		starts[index] = cursor
		if uint64(leaf.used) > math.MaxUint64-cursor {
			return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
		}
		cursor += uint64(leaf.used)
		ends[index] = cursor
	}
	if cursor != uint64(len(oldContent)) {
		return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
	}
	leafAt := func(position uint64) int {
		if position >= cursor {
			return len(root.leaves) - 1
		}
		for index, leafEnd := range ends {
			if position < leafEnd || leafEnd == 0 {
				return index
			}
		}
		return len(root.leaves) - 1
	}
	first := leafAt(spanStart)
	last := first
	if spanEnd > spanStart {
		last = leafAt(spanEnd - 1)
	}
	if first > 0 {
		first--
	}
	if last+1 < len(root.leaves) {
		last++
	}
	windowStart := starts[first]
	windowEnd := ends[last]
	if windowStart > spanStart || spanStart > start || end > spanEnd ||
		spanEnd > windowEnd || windowEnd > uint64(len(oldContent)) {
		return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
	}
	payload := make([]byte, 0, int(windowEnd-windowStart-(end-start))+len(replacement))
	payload = append(payload, oldContent[windowStart:start]...)
	payload = append(payload, replacement...)
	payload = append(payload, oldContent[end:windowEnd]...)
	oldWindowLengths := make([]uint16, 0)
	var oldWindowBytes uint64
	for index := first; index <= last; index++ {
		leaf := root.leaves[index]
		var leafBytes uint64
		for _, atomBytes := range leaf.atomLengths {
			leafBytes += uint64(atomBytes)
		}
		if leafBytes != uint64(leaf.used) {
			return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
		}
		oldWindowBytes += leafBytes
		oldWindowLengths = append(oldWindowLengths, leaf.atomLengths...)
	}
	if oldWindowBytes != windowEnd-windowStart {
		return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
	}
	boundaryIndex := func(offset uint64) (int, error) {
		var bytes uint64
		for index, atomBytes := range oldWindowLengths {
			if bytes == offset {
				return index, nil
			}
			bytes += uint64(atomBytes)
		}
		if bytes == offset {
			return len(oldWindowLengths), nil
		}
		return 0, ErrTextInternalInvariantV1
	}
	prefixEnd, err := boundaryIndex(spanStart - windowStart)
	if err != nil {
		return textLeafSplicePlanV1{}, err
	}
	suffixStart, err := boundaryIndex(spanEnd - windowStart)
	if err != nil {
		return textLeafSplicePlanV1{}, err
	}
	affectedPayload := make([]byte, 0, int(spanEnd-spanStart-(end-start))+len(replacement))
	affectedPayload = append(affectedPayload, oldContent[spanStart:start]...)
	affectedPayload = append(affectedPayload, replacement...)
	affectedPayload = append(affectedPayload, oldContent[end:spanEnd]...)
	affectedAtoms, _, err := segmentTextV1(affectedPayload)
	if err != nil {
		return textLeafSplicePlanV1{}, err
	}
	affectedLengths, err := textAtomLengthsV1(affectedAtoms)
	if err != nil {
		return textLeafSplicePlanV1{}, err
	}
	lengths := make([]uint16, 0, prefixEnd+len(affectedLengths)+len(oldWindowLengths)-suffixStart)
	lengths = append(lengths, oldWindowLengths[:prefixEnd]...)
	lengths = append(lengths, affectedLengths...)
	lengths = append(lengths, oldWindowLengths[suffixStart:]...)
	atoms := lengths
	var byteCursor uint64
	for _, atomBytes := range atoms {
		byteCursor += uint64(atomBytes)
	}
	if byteCursor != uint64(len(payload)) {
		return textLeafSplicePlanV1{}, ErrTextInternalInvariantV1
	}
	ranges, err := packTextAtomsWithBoundsV1(
		atoms, windowStart == 0, windowEnd == uint64(len(oldContent)),
	)
	if err != nil {
		return textLeafSplicePlanV1{}, err
	}
	finalLeafCount := first + len(ranges) + len(root.leaves) - last - 1
	if finalLeafCount < 1 || finalLeafCount > TextLeafCountLimitV1 {
		return textLeafSplicePlanV1{}, ErrTextRopeLimitV1
	}
	return textLeafSplicePlanV1{
		firstOldLeaf: first, lastOldLeaf: last,
		windowStart: windowStart, windowEnd: windowEnd,
		payload: payload, atoms: atoms, ranges: ranges,
	}, nil
}

func textRopeRecordCountsV1(leafCount int) (uint32, uint32, error) {
	if leafCount < 1 || leafCount > TextLeafCountLimitV1 {
		return 0, 0, ErrTextRopeLimitV1
	}
	nodes := uint64(leafCount)
	edges := uint64(0)
	children := leafCount
	for children > 1 {
		parents := 1
		if children > 16 {
			parents = (children + 15) / 16
			if children/parents < 8 {
				return 0, 0, ErrTextRopeLimitV1
			}
		}
		nodes += uint64(parents)
		edges += uint64(children)
		children = parents
	}
	if nodes > TextRopeNodeCountLimitV1 || edges > TextRopeEdgeCountLimitV1 {
		return 0, 0, ErrTextRopeLimitV1
	}
	return uint32(nodes), uint32(edges), nil
}

func textRopeChargeV1(
	ranges []TextLeafRangeV1,
	includeHeader bool,
) (TextChargeVectorV1, uint32, uint32) {
	nodeCount, edgeCount, err := textRopeRecordCountsV1(len(ranges))
	if err != nil {
		return TextChargeVectorV1{}, 0, 0
	}
	var charge TextChargeVectorV1
	charge[TextChargeLiveTextV1-1] = uint64(len(ranges)) * textMemoryChargeBytesV1(TextChunkBytesV1)
	if includeHeader {
		charge[TextChargeLiveTextV1-1] += textMemoryChargeBytesV1(TextDocumentHeaderBytesV1)
	}
	charge[TextChargeRopeControlV1-1] =
		uint64(nodeCount)*textMemoryChargeBytesV1(TextRopeNodeBytesV1) +
			uint64(edgeCount)*textMemoryChargeBytesV1(TextRopeEdgeBytesV1) +
			textMemoryChargeBytesV1(TextSemanticReservationBytesV1) +
			textMemoryChargeBytesV1(TextPublishedGenerationBytesV1) +
			textMemoryChargeBytesV1(
				TextSnapshotLeaseBytesV1+TextSnapshotReaderCountV1*TextReaderSlotBytesV1,
			)
	return charge, nodeCount, edgeCount
}

func textMemoryChargeBytesV1(requested uint64) uint64 {
	if requested == 0 || requested > math.MaxUint64-64 {
		return math.MaxUint64
	}
	class, status := runtimeabi.MemoryAllocationClassForRequestV2(requested + 64)
	if status != runtimeabi.MemoryRuntimeV2StatusOK || class.UsableBytes < requested+64 {
		return math.MaxUint64
	}
	return class.UsableBytes
}

func textHistoryBlobChargeV1(payloadBytes uint64) (uint64, error) {
	if payloadBytes == 0 {
		return 0, nil
	}
	if payloadBytes > math.MaxUint64-(TextLeafPayloadBytesV1-1) {
		return 0, ErrTextMemoryLimitV1
	}
	chunkCount := (payloadBytes + TextLeafPayloadBytesV1 - 1) / TextLeafPayloadBytesV1
	chunkCharge := textMemoryChargeBytesV1(TextChunkBytesV1)
	headerCharge := textMemoryChargeBytesV1(TextBlobHeaderBytesV1)
	if chunkCharge == math.MaxUint64 || headerCharge == math.MaxUint64 ||
		chunkCount > (math.MaxUint64-headerCharge)/chunkCharge {
		return 0, ErrTextMemoryLimitV1
	}
	return chunkCount*chunkCharge + headerCharge, nil
}

func textHistoryChargeV1(deletedBytes uint64, insertedBytes uint64) (uint64, error) {
	charge := textMemoryChargeBytesV1(TextHistoryEntryBytesV1)
	if charge == math.MaxUint64 {
		return 0, ErrTextMemoryLimitV1
	}
	for _, payloadBytes := range []uint64{deletedBytes, insertedBytes} {
		blobCharge, err := textHistoryBlobChargeV1(payloadBytes)
		if err != nil || blobCharge > math.MaxUint64-charge {
			return 0, ErrTextMemoryLimitV1
		}
		charge += blobCharge
	}
	return charge, nil
}
