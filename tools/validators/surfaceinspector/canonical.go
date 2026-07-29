package surfaceinspector

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"

	"tetra_language/internal/surface2frame"
)

const CanonicalSchemaV2 = "tetra.surface.inspector-snapshot.v2"

type CanonicalSnapshot struct {
	Schema          string                     `json:"schema"`
	ReleaseScope    string                     `json:"release_scope"`
	GeneratedFrom   string                     `json:"generated_from"`
	PacketSHA256    string                     `json:"packet_sha256"`
	WindowID        int32                      `json:"window_id"`
	Generation      int32                      `json:"generation"`
	Width26_6       int32                      `json:"width_26_6"`
	Height26_6      int32                      `json:"height_26_6"`
	Scale26_6       int32                      `json:"scale_26_6"`
	NodeCount       int32                      `json:"node_count"`
	TextBytes       int                        `json:"text_bytes"`
	Records         []CanonicalRecord          `json:"records"`
	Nodes           []CanonicalNode            `json:"nodes"`
	SourceLocations []CanonicalSourceLocation  `json:"source_locations"`
	TokenProvenance []CanonicalTokenProvenance `json:"token_provenance"`
	Host            *CanonicalHost             `json:"host,omitempty"`
	NegativeGuards  CanonicalGuards            `json:"negative_guards"`
}

type CanonicalRecord struct {
	Kind       string  `json:"kind"`
	WordOffset int32   `json:"word_offset"`
	Words      []int32 `json:"words"`
}

type CanonicalNode struct {
	KeyHi              int32  `json:"key_hi"`
	KeyLo              int32  `json:"key_lo"`
	ParentKeyHi        int32  `json:"parent_key_hi"`
	ParentKeyLo        int32  `json:"parent_key_lo"`
	Text               string `json:"text"`
	PaintRecordOffset  int32  `json:"paint_record_offset"`
	LayoutRecordOffset int32  `json:"layout_record_offset"`
	EventRecordOffset  int32  `json:"event_record_offset"`
	StateRecordOffset  int32  `json:"state_record_offset"`
	MotionRecordOffset int32  `json:"motion_record_offset"`
	AssetRecordOffset  int32  `json:"asset_record_offset"`
	A11yRecordOffset   int32  `json:"accessibility_record_offset"`
	TextStyleOffset    int32  `json:"text_style_record_offset"`
}

type CanonicalSourceLocation struct {
	KeyHi  int32  `json:"key_hi"`
	KeyLo  int32  `json:"key_lo"`
	Path   string `json:"path"`
	Line   int32  `json:"line"`
	Column int32  `json:"column"`
	Kind   int32  `json:"kind"`
}

type CanonicalTokenProvenance struct {
	KeyHi   int32    `json:"key_hi"`
	KeyLo   int32    `json:"key_lo"`
	TokenID int32    `json:"token_id"`
	Layer   int32    `json:"layer"`
	Kind    int32    `json:"kind"`
	Value   [4]int32 `json:"value"`
}

type CanonicalGuards struct {
	CanonicalPacketValidated bool `json:"canonical_packet_validated"`
	ReportReconstructionUsed bool `json:"report_reconstruction_used"`
	FilenameBranchingUsed    bool `json:"filename_branching_used"`
}

type CanonicalHost struct {
	AccessibilityGeneration int32              `json:"accessibility_generation"`
	DisplayCommands         []CanonicalCommand `json:"display_commands"`
	DamageTileCount         int32              `json:"damage_tile_count"`
	SectionSHA256           []string           `json:"section_sha256"`
	ProvenanceHashes        [3][8]int32        `json:"provenance_hashes"`
}

type CanonicalCommand struct {
	Opcode      int32 `json:"opcode"`
	RecordWords int32 `json:"record_words"`
	NodeSlot    int32 `json:"node_slot"`
	NodeEpoch   int32 `json:"node_epoch"`
	HashHi      int32 `json:"hash_hi"`
	HashLo      int32 `json:"hash_lo"`
	X26_6       int32 `json:"x_26_6"`
	Y26_6       int32 `json:"y_26_6"`
	Width26_6   int32 `json:"width_26_6"`
	Height26_6  int32 `json:"height_26_6"`
}

func CanonicalSnapshotFromFramePacket(raw []byte, generatedFrom string) (CanonicalSnapshot, error) {
	return CanonicalSnapshotFromPackets(raw, nil, generatedFrom)
}

func CanonicalSnapshotFromPackets(raw []byte, hostRaw []byte, generatedFrom string) (CanonicalSnapshot, error) {
	frame, err := surface2frame.Decode(raw)
	if err != nil {
		return CanonicalSnapshot{}, fmt.Errorf("decode canonical Surface 2 frame packet: %w", err)
	}
	digest := sha256.Sum256(raw)
	records := make([]CanonicalRecord, 0, len(frame.Scene.Records))
	recordByOffset := make(map[int32]surface2frame.Record, len(frame.Scene.Records))
	for _, record := range frame.Scene.Records {
		recordByOffset[record.Offset] = record
		records = append(records, CanonicalRecord{
			Kind: canonicalRecordKind(record.Tag), WordOffset: record.Offset,
			Words: append([]int32(nil), record.Words...),
		})
	}
	nodes := make([]CanonicalNode, 0, frame.Scene.NodeCount)
	sourceLocations := make([]CanonicalSourceLocation, 0)
	tokenProvenance := make([]CanonicalTokenProvenance, 0)
	for _, record := range frame.Scene.Records {
		if record.Tag == 12 && len(record.Words) == 8 {
			sourceLocations = append(sourceLocations, CanonicalSourceLocation{
				KeyHi: record.Words[1], KeyLo: record.Words[2],
				Path: canonicalNodeText(frame.Scene, recordByOffset, record.Words[3]),
				Line: record.Words[4], Column: record.Words[5], Kind: record.Words[6],
			})
		}
		if record.Tag == 13 && len(record.Words) == 11 {
			tokenProvenance = append(tokenProvenance, CanonicalTokenProvenance{
				KeyHi: record.Words[1], KeyLo: record.Words[2], TokenID: record.Words[3], Layer: record.Words[4], Kind: record.Words[5],
				Value: [4]int32{record.Words[6], record.Words[7], record.Words[8], record.Words[9]},
			})
		}
		if record.Tag != 3 || len(record.Words) != 14 {
			continue
		}
		parentHi, parentLo := int32(-1), int32(-1)
		if parent, ok := recordByOffset[record.Words[3]]; ok && parent.Tag == 3 && len(parent.Words) == 14 {
			parentHi, parentLo = parent.Words[1], parent.Words[2]
		}
		nodes = append(nodes, CanonicalNode{
			KeyHi: record.Words[1], KeyLo: record.Words[2], ParentKeyHi: parentHi, ParentKeyLo: parentLo,
			Text:              canonicalNodeText(frame.Scene, recordByOffset, record.Words[5]),
			PaintRecordOffset: record.Words[6], LayoutRecordOffset: record.Words[7],
			EventRecordOffset: record.Words[8], StateRecordOffset: record.Words[9],
			MotionRecordOffset: record.Words[10], AssetRecordOffset: record.Words[11],
			A11yRecordOffset: record.Words[12], TextStyleOffset: record.Words[13],
		})
	}
	snapshot := CanonicalSnapshot{
		Schema: CanonicalSchemaV2, ReleaseScope: "surface-2-linux-web-headless",
		GeneratedFrom: generatedFrom, PacketSHA256: hex.EncodeToString(digest[:]),
		WindowID: frame.WindowID, Generation: frame.Generation,
		Width26_6: frame.Width26_6, Height26_6: frame.Height26_6, Scale26_6: frame.Scale26_6,
		NodeCount: frame.Scene.NodeCount, TextBytes: len(frame.Scene.Text), Records: records, Nodes: nodes,
		SourceLocations: sourceLocations, TokenProvenance: tokenProvenance,
		NegativeGuards: CanonicalGuards{CanonicalPacketValidated: true},
	}
	if len(hostRaw) != 0 {
		host, hostErr := canonicalHostSnapshot(hostRaw, frame)
		if hostErr != nil {
			return CanonicalSnapshot{}, hostErr
		}
		snapshot.Host = &host
	}
	return snapshot, nil
}

func canonicalHostSnapshot(raw []byte, frame surface2frame.FramePacket) (CanonicalHost, error) {
	packet, err := surface2frame.DecodeHostPacket(raw)
	if err != nil {
		return CanonicalHost{}, fmt.Errorf("decode canonical Surface Host v2 packet: %w", err)
	}
	if packet.WindowID != frame.WindowID || packet.Generation != frame.Generation ||
		packet.Width26_6 != frame.Width26_6 || packet.Height26_6 != frame.Height26_6 || packet.Scale26_6 != frame.Scale26_6 {
		return CanonicalHost{}, fmt.Errorf("canonical Surface frame and Host packet identity mismatch")
	}
	commands, err := canonicalDisplayCommands(packet.Sections[0], packet.Generation)
	if err != nil {
		return CanonicalHost{}, err
	}
	damage := packet.Sections[2]
	if len(damage) < 24 || readCanonicalI32(damage, 0) != 843924564 || readCanonicalI32(damage, 4) != 2 ||
		readCanonicalI32(damage, 8) != packet.Generation || readCanonicalI32(damage, 16) != 64 ||
		readCanonicalI32(damage, 12) < 0 || len(damage) != 24+int(readCanonicalI32(damage, 12))*8 {
		return CanonicalHost{}, fmt.Errorf("canonical Surface Host damage section is malformed")
	}
	sectionHashes := make([]string, len(packet.Sections))
	for index, section := range packet.Sections {
		digest := sha256.Sum256(section)
		sectionHashes[index] = hex.EncodeToString(digest[:])
	}
	return CanonicalHost{
		AccessibilityGeneration: packet.AccessibilityGeneration,
		DisplayCommands:         commands, DamageTileCount: readCanonicalI32(damage, 12),
		SectionSHA256: sectionHashes, ProvenanceHashes: packet.Hashes,
	}, nil
}

func canonicalDisplayCommands(section []byte, generation int32) ([]CanonicalCommand, error) {
	if len(section) < 24 || readCanonicalI32(section, 0) != 843859028 || readCanonicalI32(section, 4) != 2 ||
		readCanonicalI32(section, 8) != generation || readCanonicalI32(section, 20) != 0 {
		return nil, fmt.Errorf("canonical Surface Host DisplayList section is malformed")
	}
	displayWords, spanWords := readCanonicalI32(section, 12), readCanonicalI32(section, 16)
	if displayWords < 11 || spanWords < 2 || int64(24)+int64(displayWords+spanWords)*4 != int64(len(section)) {
		return nil, fmt.Errorf("canonical Surface Host DisplayList extent is malformed")
	}
	words := section[24 : 24+int(displayWords)*4]
	if readCanonicalI32(words, 0) != 1145850956 || readCanonicalI32(words, 4) != generation ||
		readCanonicalI32(words, 8) != displayWords || readCanonicalI32(words, 16) != 0 {
		return nil, fmt.Errorf("canonical Surface Host DisplayList header is malformed")
	}
	count := readCanonicalI32(words, 12)
	if count < 0 {
		return nil, fmt.Errorf("canonical Surface Host DisplayList command count is malformed")
	}
	commands := make([]CanonicalCommand, 0, count)
	cursor := int32(11)
	for index := int32(0); index < count; index++ {
		if cursor > displayWords-12 {
			return nil, fmt.Errorf("canonical Surface Host DisplayList command header is truncated")
		}
		base := int(cursor) * 4
		length := readCanonicalI32(words, base+4)
		if length < 12 || length > displayWords-cursor {
			return nil, fmt.Errorf("canonical Surface Host DisplayList command extent is malformed")
		}
		commands = append(commands, CanonicalCommand{
			Opcode: readCanonicalI32(words, base), RecordWords: length,
			NodeSlot: readCanonicalI32(words, base+8), NodeEpoch: readCanonicalI32(words, base+12),
			HashHi: readCanonicalI32(words, base+16), HashLo: readCanonicalI32(words, base+20),
			X26_6: readCanonicalI32(words, base+24), Y26_6: readCanonicalI32(words, base+28),
			Width26_6: readCanonicalI32(words, base+32), Height26_6: readCanonicalI32(words, base+36),
		})
		cursor += length
	}
	if cursor != displayWords {
		return nil, fmt.Errorf("canonical Surface Host DisplayList has trailing command words")
	}
	return commands, nil
}

func readCanonicalI32(raw []byte, offset int) int32 {
	return int32(binary.LittleEndian.Uint32(raw[offset : offset+4]))
}

func canonicalNodeText(scene surface2frame.Scene, records map[int32]surface2frame.Record, offset int32) string {
	record, ok := records[offset]
	if !ok || record.Tag != 1 || len(record.Words) != 3 {
		return ""
	}
	start, length := record.Words[1], record.Words[2]
	if start < 0 || length < 0 || int64(start)+int64(length) > int64(len(scene.Text)) {
		return ""
	}
	return string(scene.Text[start : start+length])
}

func canonicalRecordKind(tag int32) string {
	switch tag {
	case 1:
		return "text"
	case 2:
		return "paint"
	case 3:
		return "node"
	case 4:
		return "layout"
	case 5:
		return "interaction"
	case 6:
		return "state"
	case 7:
		return "motion"
	case 8:
		return "asset"
	case 9:
		return "paint-style"
	case 10:
		return "accessibility"
	case 11:
		return "layout-constraints"
	case 12:
		return "source-location"
	case 13:
		return "token-provenance"
	case 14:
		return "text-style"
	default:
		return "unknown"
	}
}
