// Package surface2frame decodes the versioned, flat renderer input emitted by
// lib.core.scene. It validates the committed canonical scene verbatim and does
// not infer fields from source names, reports, or a second component topology.
package surface2frame

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode/utf8"
)

const (
	packetMagic      int32 = 844318292
	packetVersion    int32 = 2
	packetMaxBytes         = 16 << 20
	packetMaxRecords       = 131072
	packetMaxNodes         = 16384
	headerWords            = 16
	headerBytes            = headerWords * 4

	canonicalSceneVersion int32 = 2
	sceneMagic            int32 = 1396919858
	sceneHeaderWords            = 6
	epochWindowStride     int32 = 1048576

	tagText              int32 = 1
	tagPaint             int32 = 2
	tagNode              int32 = 3
	tagLayout            int32 = 4
	tagInteraction       int32 = 5
	tagState             int32 = 6
	tagMotion            int32 = 7
	tagAsset             int32 = 8
	tagPaintStyle        int32 = 9
	tagAccessibility     int32 = 10
	tagLayoutConstraints int32 = 11
	tagSourceLocation    int32 = 12
	tagTokenProvenance   int32 = 13
	tagTextStyle         int32 = 14
)

const (
	LayoutRow int32 = 1 + iota
	LayoutColumn
	LayoutStack
	LayoutGrid
	LayoutDock
	LayoutAbsolute
	LayoutOverlay
	LayoutScroll
)

const (
	LayoutSizeFixed int32 = iota
	LayoutSizeFit
	LayoutSizeFill
	LayoutSizeMinContent
	LayoutSizeMaxContent
	LayoutSizeIntrinsic
)

const (
	LayoutAlignStart int32 = iota
	LayoutAlignCenter
	LayoutAlignEnd
	LayoutAlignStretch
)

const (
	LayoutJustifyStart int32 = iota
	LayoutJustifyCenter
	LayoutJustifyEnd
	LayoutJustifySpaceBetween
	LayoutJustifySpaceAround
	LayoutJustifySpaceEvenly
)

const (
	LayoutWrapNone int32 = iota
	LayoutWrapEnabled
)

const (
	LayoutOverflowVisible int32 = iota
	LayoutOverflowClip
	LayoutOverflowScroll
)

const (
	LayoutDockNone int32 = iota
	LayoutDockTop
	LayoutDockRight
	LayoutDockBottom
	LayoutDockLeft
	LayoutDockFill
)

const (
	headerMagic = iota
	headerVersion
	headerSize
	headerTotalSize
	headerFlags
	headerWindowID
	headerGeneration
	headerWidth
	headerHeight
	headerScale
	headerSceneOffset
	headerSceneWords
	headerTextOffset
	headerTextBytes
	headerNodeCount
	headerSceneVersion
)

var (
	ErrMalformedPacket    = errors.New("malformed Surface 2 frame packet")
	ErrUnsupportedVersion = errors.New("unsupported Surface 2 frame packet version")
	ErrMalformedScene     = errors.New("malformed Surface 2 canonical scene")
)

type FramePacket struct {
	Version    int32
	WindowID   int32
	Generation int32
	Width26_6  int32
	Height26_6 int32
	Scale26_6  int32
	Scene      Scene
}

type Scene struct {
	Version   int32
	NodeCount int32
	Words     []int32
	Text      []byte
	Records   []Record
}

type Record struct {
	Tag    int32
	Offset int32
	Words  []int32
}

// LayoutConstraints is the lossless typed view of a canonical Surface 2
// layout record. All fields ending in 26_6 are signed logical fixed-point
// coordinates; enum, ratio, grid, z-order and flag fields are plain integers.
type LayoutConstraints struct {
	Mode              int32
	X26_6             int32
	Y26_6             int32
	WidthKind         int32
	HeightKind        int32
	Width26_6         int32
	Height26_6        int32
	MinWidth26_6      int32
	MinHeight26_6     int32
	MaxWidth26_6      int32
	MaxHeight26_6     int32
	GapMain26_6       int32
	GapCross26_6      int32
	PaddingLeft26_6   int32
	PaddingTop26_6    int32
	PaddingRight26_6  int32
	PaddingBottom26_6 int32
	MarginLeft26_6    int32
	MarginTop26_6     int32
	MarginRight26_6   int32
	MarginBottom26_6  int32
	FlexGrow          int32
	FlexShrink        int32
	FlexBasis26_6     int32
	AlignItems        int32
	AlignSelf         int32
	JustifyContent    int32
	Wrap              int32
	OverflowX         int32
	OverflowY         int32
	AspectNumerator   int32
	AspectDenominator int32
	ZIndex            int32
	GridColumns       int32
	GridRows          int32
	GridColumn        int32
	GridRow           int32
	GridColumnSpan    int32
	GridRowSpan       int32
	Dock              int32
	ScrollX26_6       int32
	ScrollY26_6       int32
	Flags             int32
}

// TextStyle is the exact typed view of a canonical Surface 2 text-style
// record. LanguageRecordOffset is either -1 or the offset of a UTF-8 text
// record in the same immutable scene arena.
type TextStyle struct {
	FontStack            int32
	Size26_6             int32
	Weight               int32
	Stretch              int32
	Slant                int32
	ColorRGBA            int32
	LetterSpacing26_6    int32
	LineHeight26_6       int32
	Direction            int32
	LanguageRecordOffset int32
	FeatureBits          int32
	Flags                int32
}

func (record Record) TextStyle() (TextStyle, bool) {
	if record.Tag != tagTextStyle || len(record.Words) != 14 {
		return TextStyle{}, false
	}
	w := record.Words
	return TextStyle{
		FontStack: w[1], Size26_6: w[2], Weight: w[3], Stretch: w[4], Slant: w[5],
		ColorRGBA: w[6], LetterSpacing26_6: w[7], LineHeight26_6: w[8], Direction: w[9],
		LanguageRecordOffset: w[10], FeatureBits: w[11], Flags: w[12],
	}, true
}

func (record Record) LayoutConstraints() (LayoutConstraints, bool) {
	if record.Tag != tagLayoutConstraints || len(record.Words) != 44 {
		return LayoutConstraints{}, false
	}
	w := record.Words
	return LayoutConstraints{
		Mode: w[1], X26_6: w[2], Y26_6: w[3], WidthKind: w[4], HeightKind: w[5],
		Width26_6: w[6], Height26_6: w[7], MinWidth26_6: w[8], MinHeight26_6: w[9],
		MaxWidth26_6: w[10], MaxHeight26_6: w[11], GapMain26_6: w[12], GapCross26_6: w[13],
		PaddingLeft26_6: w[14], PaddingTop26_6: w[15], PaddingRight26_6: w[16], PaddingBottom26_6: w[17],
		MarginLeft26_6: w[18], MarginTop26_6: w[19], MarginRight26_6: w[20], MarginBottom26_6: w[21],
		FlexGrow: w[22], FlexShrink: w[23], FlexBasis26_6: w[24], AlignItems: w[25], AlignSelf: w[26],
		JustifyContent: w[27], Wrap: w[28], OverflowX: w[29], OverflowY: w[30],
		AspectNumerator: w[31], AspectDenominator: w[32], ZIndex: w[33],
		GridColumns: w[34], GridRows: w[35], GridColumn: w[36], GridRow: w[37],
		GridColumnSpan: w[38], GridRowSpan: w[39], Dock: w[40], ScrollX26_6: w[41], ScrollY26_6: w[42], Flags: w[43],
	}, true
}

func (scene Scene) RecordsByTag(tag int32) []Record {
	var records []Record
	for _, record := range scene.Records {
		if record.Tag == tag {
			records = append(records, record)
		}
	}
	return records
}

func Decode(packet []byte) (FramePacket, error) {
	if len(packet) < headerBytes || len(packet) > packetMaxBytes {
		return FramePacket{}, packetError("size %d is outside [%d,%d]", len(packet), headerBytes, packetMaxBytes)
	}
	var header [headerWords]int32
	for i := range header {
		header[i] = readI32(packet, i*4)
	}
	if header[headerMagic] != packetMagic {
		return FramePacket{}, packetError("magic is %#x", uint32(header[headerMagic]))
	}
	if header[headerVersion] != packetVersion {
		return FramePacket{}, fmt.Errorf("%w: got %d, want %d", ErrUnsupportedVersion, header[headerVersion], packetVersion)
	}
	if header[headerSize] != headerBytes || header[headerTotalSize] != int32(len(packet)) || header[headerFlags] != 0 {
		return FramePacket{}, packetError("inconsistent header size, total size, or flags")
	}
	windowID := header[headerWindowID]
	generation := header[headerGeneration]
	if windowID <= 0 || windowID > 2047 || generation <= 0 || generation/epochWindowStride != windowID {
		return FramePacket{}, packetError("window/generation ownership is invalid")
	}
	if header[headerWidth] <= 0 || header[headerHeight] <= 0 || header[headerScale] <= 0 {
		return FramePacket{}, packetError("frame metrics must be positive")
	}
	if header[headerSceneVersion] != canonicalSceneVersion {
		return FramePacket{}, sceneError("scene version is %d", header[headerSceneVersion])
	}
	if header[headerNodeCount] <= 0 || header[headerNodeCount] > packetMaxNodes {
		return FramePacket{}, sceneError("node count %d is outside the renderer boundary", header[headerNodeCount])
	}

	sceneOffset := header[headerSceneOffset]
	sceneWordCount := header[headerSceneWords]
	textOffset := header[headerTextOffset]
	textByteCount := header[headerTextBytes]
	if sceneOffset != headerBytes || sceneWordCount < sceneHeaderWords || textByteCount < 0 {
		return FramePacket{}, packetError("invalid scene/text section dimensions")
	}
	sceneByteCount := int64(sceneWordCount) * 4
	if sceneByteCount < 0 || sceneByteCount > packetMaxBytes || int64(sceneOffset)+sceneByteCount != int64(textOffset) ||
		int64(textOffset)+int64(textByteCount) != int64(len(packet)) {
		return FramePacket{}, packetError("scene/text sections are not exact and contiguous")
	}

	words := make([]int32, int(sceneWordCount))
	for i := range words {
		words[i] = readI32(packet, int(sceneOffset)+i*4)
	}
	textBytes := append([]byte(nil), packet[int(textOffset):]...)
	scene, err := decodeScene(words, textBytes, header[headerNodeCount], header[headerSceneVersion])
	if err != nil {
		return FramePacket{}, err
	}
	return FramePacket{
		Version:    header[headerVersion],
		WindowID:   windowID,
		Generation: generation,
		Width26_6:  header[headerWidth],
		Height26_6: header[headerHeight],
		Scale26_6:  header[headerScale],
		Scene:      scene,
	}, nil
}

func decodeScene(words []int32, textBytes []byte, packetNodeCount int32, version int32) (Scene, error) {
	if len(words) < sceneHeaderWords || words[0] != sceneMagic || words[1] != version ||
		words[2] != int32(len(words)) || words[3] != int32(len(textBytes)) ||
		words[4] != packetNodeCount || words[5] != 0 || !utf8.Valid(textBytes) {
		return Scene{}, sceneError("scene header or UTF-8 payload is invalid")
	}

	recordCapacity := len(words) / 16
	if recordCapacity > packetMaxRecords {
		recordCapacity = packetMaxRecords
	}
	records := make([]Record, 0, recordCapacity)
	recordAt := make(map[int32]int, recordCapacity)
	for cursor := int32(sceneHeaderWords); cursor < int32(len(words)); {
		if len(records) >= packetMaxRecords {
			return Scene{}, sceneError("record count exceeds %d", packetMaxRecords)
		}
		tag := words[cursor]
		stride := recordStride(tag)
		if stride <= 0 || int64(cursor)+int64(stride) > int64(len(words)) {
			return Scene{}, sceneError("record at word %d has unknown tag %d or invalid extent", cursor, tag)
		}
		recordAt[cursor] = len(records)
		// Records are immutable views into the one decoded word arena. Keeping a
		// slice here avoids a second allocation/copy for every scene record.
		recordWords := words[cursor : cursor+stride]
		records = append(records, Record{Tag: tag, Offset: cursor, Words: recordWords})
		cursor += stride
	}

	keys := make(map[[2]int32]struct{}, packetNodeCount)
	rootCount := 0
	nodeCount := int32(0)
	for _, record := range records {
		switch record.Tag {
		case tagText:
			if !wordRange(record.Words[1], record.Words[2], int32(len(textBytes))) {
				return Scene{}, sceneError("text record at word %d is outside the text payload", record.Offset)
			}
		case tagPaint:
			if record.Words[1] != 1 {
				return Scene{}, sceneError("paint record at word %d has non-canonical layer count", record.Offset)
			}
		case tagLayoutConstraints:
			constraints, ok := record.LayoutConstraints()
			if !ok || !validLayoutConstraints(constraints) {
				return Scene{}, sceneError("canonical layout record at word %d is invalid", record.Offset)
			}
		case tagTextStyle:
			style, ok := record.TextStyle()
			if !ok || !validTextStyle(style) || record.Words[13] != 0 ||
				(style.LanguageRecordOffset != -1 && !recordHasTag(records, recordAt, style.LanguageRecordOffset, tagText)) {
				return Scene{}, sceneError("canonical text style record at word %d is invalid", record.Offset)
			}
		case tagNode:
			nodeCount++
			key := [2]int32{record.Words[1], record.Words[2]}
			if key == [2]int32{-1, -1} {
				return Scene{}, sceneError("node at word %d uses the sentinel key", record.Offset)
			}
			if _, duplicate := keys[key]; duplicate {
				return Scene{}, sceneError("node key %v is duplicated", key)
			}
			keys[key] = struct{}{}
			parentSlot, parentEpoch := record.Words[3], record.Words[4]
			if parentSlot == -1 && parentEpoch == -1 {
				rootCount++
			} else if parentEpoch != version || parentSlot >= record.Offset || !recordHasTag(records, recordAt, parentSlot, tagNode) {
				return Scene{}, sceneError("node at word %d has an invalid parent reference", record.Offset)
			}
			refs := []struct {
				slot int32
				tags []int32
			}{
				{record.Words[5], []int32{tagText}},
				{record.Words[6], []int32{tagPaint, tagPaintStyle}},
				{record.Words[7], []int32{tagLayout, tagLayoutConstraints}},
				{record.Words[8], []int32{tagInteraction}},
				{record.Words[9], []int32{tagState}},
				{record.Words[10], []int32{tagMotion}},
				{record.Words[11], []int32{tagAsset}},
			}
			for _, ref := range refs {
				if ref.slot != -1 && !recordHasAnyTag(records, recordAt, ref.slot, ref.tags) {
					return Scene{}, sceneError("node at word %d has a typed reference into a non-record", record.Offset)
				}
			}
			if !recordHasTag(records, recordAt, record.Words[12], tagAccessibility) {
				return Scene{}, sceneError("node at word %d has no canonical accessibility record", record.Offset)
			}
			if record.Words[13] != -1 && !recordHasTag(records, recordAt, record.Words[13], tagTextStyle) {
				return Scene{}, sceneError("node at word %d has an invalid canonical text style reference", record.Offset)
			}
		case tagAccessibility:
			for _, slot := range record.Words[2:5] {
				if slot != -1 && !recordHasTag(records, recordAt, slot, tagText) {
					return Scene{}, sceneError("accessibility record at word %d has an invalid text reference", record.Offset)
				}
			}
		}
	}
	if nodeCount != packetNodeCount || nodeCount <= 0 || rootCount != 1 {
		return Scene{}, sceneError("node/root counts are inconsistent")
	}
	for _, record := range records {
		switch record.Tag {
		case tagAccessibility:
			for _, start := range []int{5, 7} {
				key := [2]int32{record.Words[start], record.Words[start+1]}
				if key != [2]int32{-1, -1} {
					if _, ok := keys[key]; !ok {
						return Scene{}, sceneError("accessibility relationship %v has no scene node", key)
					}
				}
			}
		case tagSourceLocation:
			key := [2]int32{record.Words[1], record.Words[2]}
			if _, ok := keys[key]; !ok || !recordHasTag(records, recordAt, record.Words[3], tagText) ||
				record.Words[4] <= 0 || record.Words[5] <= 0 || record.Words[6] < 0 || record.Words[7] != 0 {
				return Scene{}, sceneError("source location at word %d is invalid", record.Offset)
			}
		case tagTokenProvenance:
			key := [2]int32{record.Words[1], record.Words[2]}
			if _, ok := keys[key]; !ok || record.Words[3] <= 0 || record.Words[4] < 0 || record.Words[5] <= 0 || record.Words[10] != 0 {
				return Scene{}, sceneError("token provenance at word %d is invalid", record.Offset)
			}
		}
	}
	return Scene{Version: version, NodeCount: nodeCount, Words: words, Text: textBytes, Records: records}, nil
}

func recordStride(tag int32) int32 {
	switch tag {
	case tagText:
		return 3
	case tagPaint:
		return 12
	case tagAccessibility:
		return 13
	case tagNode, tagTextStyle:
		return 14
	case tagLayout, tagInteraction, tagMotion:
		return 11
	case tagState:
		return 9
	case tagAsset:
		return 15
	case tagPaintStyle:
		return 32
	case tagLayoutConstraints:
		return 44
	case tagSourceLocation:
		return 8
	case tagTokenProvenance:
		return 11
	default:
		return 0
	}
}

func validTextStyle(style TextStyle) bool {
	return style.FontStack > 0 && style.Size26_6 > 0 &&
		style.Weight >= 1 && style.Weight <= 1000 &&
		style.Stretch >= 1 && style.Stretch <= 1000 &&
		style.Slant >= 0 && style.Slant <= 2 &&
		style.LineHeight26_6 >= style.Size26_6 &&
		style.Direction >= 0 && style.Direction <= 2 &&
		style.FeatureBits >= 0 && style.Flags >= 0
}

func validLayoutConstraints(p LayoutConstraints) bool {
	if p.Mode < LayoutRow || p.Mode > LayoutScroll ||
		p.WidthKind < LayoutSizeFixed || p.WidthKind > LayoutSizeIntrinsic ||
		p.HeightKind < LayoutSizeFixed || p.HeightKind > LayoutSizeIntrinsic {
		return false
	}
	if p.Width26_6 < 0 || p.Height26_6 < 0 || p.MinWidth26_6 < 0 || p.MinHeight26_6 < 0 ||
		p.MaxWidth26_6 < 0 || p.MaxHeight26_6 < 0 ||
		(p.MaxWidth26_6 != 0 && p.MaxWidth26_6 < p.MinWidth26_6) ||
		(p.MaxHeight26_6 != 0 && p.MaxHeight26_6 < p.MinHeight26_6) {
		return false
	}
	if p.GapMain26_6 < 0 || p.GapCross26_6 < 0 || p.PaddingLeft26_6 < 0 || p.PaddingTop26_6 < 0 ||
		p.PaddingRight26_6 < 0 || p.PaddingBottom26_6 < 0 || p.FlexGrow < 0 || p.FlexShrink < 0 || p.FlexBasis26_6 < 0 {
		return false
	}
	if p.AlignItems < LayoutAlignStart || p.AlignItems > LayoutAlignStretch ||
		p.AlignSelf < LayoutAlignStart || p.AlignSelf > LayoutAlignStretch ||
		p.JustifyContent < LayoutJustifyStart || p.JustifyContent > LayoutJustifySpaceEvenly ||
		p.Wrap < LayoutWrapNone || p.Wrap > LayoutWrapEnabled ||
		p.OverflowX < LayoutOverflowVisible || p.OverflowX > LayoutOverflowScroll ||
		p.OverflowY < LayoutOverflowVisible || p.OverflowY > LayoutOverflowScroll {
		return false
	}
	if (p.AspectNumerator == 0) != (p.AspectDenominator == 0) || p.AspectNumerator < 0 || p.AspectDenominator < 0 ||
		p.GridColumns < 0 || p.GridRows < 0 || p.GridColumn < 0 || p.GridRow < 0 ||
		p.GridColumnSpan <= 0 || p.GridRowSpan <= 0 ||
		(p.Mode == LayoutGrid && (p.GridColumns <= 0 || p.GridRows <= 0)) ||
		p.Dock < LayoutDockNone || p.Dock > LayoutDockFill || p.ScrollX26_6 < 0 || p.ScrollY26_6 < 0 {
		return false
	}
	return true
}

func recordHasTag(records []Record, recordAt map[int32]int, slot int32, tag int32) bool {
	index, ok := recordAt[slot]
	return ok && records[index].Tag == tag
}

func recordHasAnyTag(records []Record, recordAt map[int32]int, slot int32, tags []int32) bool {
	index, ok := recordAt[slot]
	if !ok {
		return false
	}
	for _, tag := range tags {
		if records[index].Tag == tag {
			return true
		}
	}
	return false
}

func wordRange(start, count, limit int32) bool {
	return start >= 0 && count >= 0 && start <= limit && count <= limit-start
}

func readI32(src []byte, offset int) int32 {
	return int32(binary.LittleEndian.Uint32(src[offset : offset+4]))
}

func packetError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformedPacket, fmt.Sprintf(format, args...))
}

func sceneError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrMalformedScene, fmt.Sprintf(format, args...))
}
