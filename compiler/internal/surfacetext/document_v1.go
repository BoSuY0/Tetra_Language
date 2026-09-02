package surfacetext

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"unsafe"

	"tetra_language/compiler/internal/runtimeabi"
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
