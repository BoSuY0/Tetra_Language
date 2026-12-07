package wasm32_web

import (
	"bytes"

	"encoding/binary"
	"fmt"
	"tetra_language/compiler/internal/backend/wasmcore"
)

const devConstSectionName = "tetra.dev.const.v1"

type devConstPatchRecord struct {
	function      string
	ordinal       uint32
	offset        uint32
	value         int32
	metadataValue int
}

// PatchSingleCodeI32Literal changes one compiler-recorded IR constant in a
// dev-only module. The metadata identifies both the lowered function and the
// exact immediate offset, so no instruction scanning or raw-byte guessing is
// accepted in the incremental delivery path.
func PatchSingleCodeI32Literal(module []byte, function string, oldValue, newValue int32) ([]byte, error) {
	if function == "" {
		return nil, fmt.Errorf("wasm code patch requires a function identity")
	}
	if len(module) < 8 || !bytes.Equal(module[:8], []byte{0, 'a', 's', 'm', 1, 0, 0, 0}) {
		return nil, fmt.Errorf("wasm code patch: invalid module header")
	}
	var codeBodies [][2]int
	var records []devConstPatchRecord
	foundMetadata := false
	for offset := 8; offset < len(module); {
		sectionID := module[offset]
		offset++
		size, payloadStart, ok := readPatchULEB(module, offset)
		if !ok || size > uint32(len(module)-payloadStart) {
			return nil, fmt.Errorf("wasm code patch: malformed section")
		}
		payloadEnd := payloadStart + int(size)
		if sectionID == 10 {
			if codeBodies != nil {
				return nil, fmt.Errorf("wasm code patch: multiple code sections")
			}
			var err error
			codeBodies, err = patchCodeBodyRanges(module, payloadStart, payloadEnd)
			if err != nil {
				return nil, err
			}
		} else if sectionID == 0 {
			name, next, nameOK := readPatchName(module, payloadStart, payloadEnd)
			if !nameOK {
				return nil, fmt.Errorf("wasm code patch: malformed custom section name")
			}
			if name == devConstSectionName {
				if foundMetadata {
					return nil, fmt.Errorf("wasm code patch: duplicate dev metadata")
				}
				foundMetadata = true
				var err error
				records, err = parseDevConstRecords(module, next, payloadEnd)
				if err != nil {
					return nil, err
				}
			}
		}
		offset = payloadEnd
	}
	if !foundMetadata || codeBodies == nil {
		return nil, fmt.Errorf("wasm code patch: dev metadata or code section missing")
	}
	var match *devConstPatchRecord
	for index := range records {
		record := &records[index]
		if record.function != function || record.value != oldValue {
			continue
		}
		if match != nil {
			return nil, fmt.Errorf("wasm code patch: literal occurrence is not unique in %q", function)
		}
		match = record
	}
	if match == nil || int(match.ordinal) >= len(codeBodies) {
		return nil, fmt.Errorf("wasm code patch: recorded literal not found in %q", function)
	}
	body := codeBodies[match.ordinal]
	immediate := body[0] + int(match.offset)
	if immediate <= body[0] || immediate+5 > body[1] || module[immediate-1] != 0x41 {
		return nil, fmt.Errorf("wasm code patch: recorded offset is outside its function")
	}
	oldEncoded := fixedPatchSLEB32(oldValue)
	if !bytes.Equal(module[immediate:immediate+5], oldEncoded[:]) {
		return nil, fmt.Errorf("wasm code patch: recorded instruction does not match module bytes")
	}
	patched := append([]byte(nil), module...)
	newEncoded := fixedPatchSLEB32(newValue)
	copy(patched[immediate:immediate+5], newEncoded[:])
	binary.LittleEndian.PutUint32(patched[match.metadataValue:match.metadataValue+4], uint32(newValue))
	return patched, nil
}

func patchCodeBodyRanges(module []byte, start, end int) ([][2]int, error) {
	count, offset, ok := readPatchULEBBounded(module, start, end)
	if !ok || count > uint32(end-offset) {
		return nil, fmt.Errorf("wasm code patch: malformed code vector")
	}
	bodies := make([][2]int, 0, count)
	for index := uint32(0); index < count; index++ {
		size, bodyStart, sizeOK := readPatchULEBBounded(module, offset, end)
		if !sizeOK || size > uint32(end-bodyStart) {
			return nil, fmt.Errorf("wasm code patch: malformed function body")
		}
		bodyEnd := bodyStart + int(size)
		bodies = append(bodies, [2]int{bodyStart, bodyEnd})
		offset = bodyEnd
	}
	if offset != end {
		return nil, fmt.Errorf("wasm code patch: trailing code bytes")
	}
	return bodies, nil
}

func parseDevConstRecords(module []byte, start, end int) ([]devConstPatchRecord, error) {
	functionCount, offset, ok := readPatchULEBBounded(module, start, end)
	if !ok || functionCount > uint32(end-offset) {
		return nil, fmt.Errorf("wasm code patch: malformed dev metadata")
	}
	var records []devConstPatchRecord
	for functionIndex := uint32(0); functionIndex < functionCount; functionIndex++ {
		name, next, nameOK := readPatchName(module, offset, end)
		if !nameOK || name == "" {
			return nil, fmt.Errorf("wasm code patch: malformed dev function name")
		}
		ordinal, next, ordinalOK := readPatchULEBBounded(module, next, end)
		if !ordinalOK {
			return nil, fmt.Errorf("wasm code patch: malformed dev function ordinal")
		}
		patchCount, next, countOK := readPatchULEBBounded(module, next, end)
		if !countOK || patchCount > uint32(end-next)/5+1 {
			return nil, fmt.Errorf("wasm code patch: malformed dev patch count")
		}
		offset = next
		for patchIndex := uint32(0); patchIndex < patchCount; patchIndex++ {
			patchOffset, afterOffset, offsetOK := readPatchULEBBounded(module, offset, end)
			if !offsetOK || afterOffset > end-4 {
				return nil, fmt.Errorf("wasm code patch: malformed dev patch record")
			}
			value := int32(binary.LittleEndian.Uint32(module[afterOffset : afterOffset+4]))
			records = append(records, devConstPatchRecord{function: name, ordinal: ordinal, offset: patchOffset, value: value, metadataValue: afterOffset})
			offset = afterOffset + 4
		}
	}
	if offset != end {
		return nil, fmt.Errorf("wasm code patch: trailing dev metadata")
	}
	return records, nil
}

func readPatchName(raw []byte, start, end int) (string, int, bool) {
	length, offset, ok := readPatchULEBBounded(raw, start, end)
	if !ok || offset > end || length > uint32(end-offset) {
		return "", offset, false
	}
	next := offset + int(length)
	return string(raw[offset:next]), next, true
}

func readPatchULEBBounded(raw []byte, offset, end int) (uint32, int, bool) {
	if offset < 0 || end < offset || end > len(raw) {
		return 0, offset, false
	}
	var value uint32
	for shift := uint(0); shift < 35 && offset < end; shift += 7 {
		b := raw[offset]
		offset++
		value |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			return value, offset, true
		}
	}
	return 0, offset, false
}

func fixedPatchSLEB32(value int32) [5]byte {
	unsigned := uint32(value)
	var out [5]byte
	for index := 0; index < 4; index++ {
		out[index] = byte(unsigned&0x7f) | 0x80
		unsigned >>= 7
	}
	out[4] = byte(unsigned & 0x0f)
	if value < 0 {
		out[4] |= 0x70
	}
	return out
}

// PatchSingleDataLiteral applies a bounded incremental literal update only
// inside the first canonical active data segment emitted by this backend. When
// mutable static data is present, the second segment is validated but remains
// outside the patch range.
// Length changes must fit the compiler-owned slot and retain the encoded i32
// length width, so no section, pointer, heap or unrelated command is relocated.
func PatchSingleDataLiteral(module, oldLiteral, newLiteral []byte) ([]byte, error) {
	if len(oldLiteral) == 0 || len(newLiteral) == 0 {
		return nil, fmt.Errorf("wasm data patch requires non-empty literals")
	}
	if len(module) < 8 || !bytes.Equal(module[:8], []byte{0, 'a', 's', 'm', 1, 0, 0, 0}) {
		return nil, fmt.Errorf("wasm data patch: invalid module header")
	}
	dataStart, dataEnd := -1, -1
	codeStart, codeEnd := -1, -1
	for offset := 8; offset < len(module); {
		sectionID := module[offset]
		offset++
		size, next, ok := readPatchULEB(module, offset)
		if !ok || size > uint32(len(module)-next) {
			return nil, fmt.Errorf("wasm data patch: malformed section")
		}
		end := next + int(size)
		if sectionID == 11 {
			if dataStart >= 0 {
				return nil, fmt.Errorf("wasm data patch: multiple data sections")
			}
			start, finish, err := canonicalDataPayloadRange(module[next:end])
			if err != nil {
				return nil, err
			}
			dataStart, dataEnd = next+start, next+finish
		} else if sectionID == 10 {
			if codeStart >= 0 {
				return nil, fmt.Errorf("wasm data patch: multiple code sections")
			}
			codeStart, codeEnd = next, end
		}
		offset = end
	}
	if dataStart < 0 || dataEnd < dataStart {
		return nil, fmt.Errorf("wasm data patch: canonical data segment missing")
	}
	payload := module[dataStart:dataEnd]
	if bytes.Count(payload, oldLiteral) != 1 {
		return nil, fmt.Errorf("wasm data patch: literal occurrence is not unique")
	}
	index := bytes.Index(payload, oldLiteral)
	capacity := wasmcore.StringSlotCapacity(len(oldLiteral))
	if index > len(payload)-capacity || len(newLiteral) > capacity {
		return nil, fmt.Errorf("wasm data patch: replacement exceeds canonical literal slot")
	}
	for _, value := range payload[index+len(oldLiteral) : index+capacity] {
		if value != 0 {
			return nil, fmt.Errorf("wasm data patch: literal slot padding is not canonical")
		}
	}
	patched := append([]byte(nil), module...)
	for offset := 0; offset < capacity; offset++ {
		patched[dataStart+index+offset] = 0
	}
	copy(patched[dataStart+index:dataStart+index+len(newLiteral)], newLiteral)
	if len(oldLiteral) != len(newLiteral) {
		if codeStart < 0 || codeEnd <= codeStart {
			return nil, fmt.Errorf("wasm data patch: code section missing")
		}
		pointer := int32(dataBase + uint32(index))
		oldPair := encodedPatchStringPair(pointer, int32(len(oldLiteral)))
		newPair := encodedPatchStringPair(pointer, int32(len(newLiteral)))
		if len(oldPair) != len(newPair) || bytes.Count(module[codeStart:codeEnd], oldPair) != 1 {
			return nil, fmt.Errorf("wasm data patch: literal reference is not uniquely width-stable")
		}
		pairIndex := bytes.Index(module[codeStart:codeEnd], oldPair)
		copy(patched[codeStart+pairIndex:codeStart+pairIndex+len(newPair)], newPair)
	}
	return patched, nil
}

func encodedPatchStringPair(pointer, length int32) []byte {
	var encoded bytes.Buffer
	wasmcore.WriteI32Const(&encoded, pointer)
	wasmcore.WriteI32Const(&encoded, length)
	return encoded.Bytes()
}

func canonicalDataPayloadRange(section []byte) (int, int, error) {
	count, offset, ok := readPatchULEB(section, 0)
	if !ok || count < 1 || count > 2 {
		return 0, 0, fmt.Errorf("wasm data patch: noncanonical data vector")
	}
	firstOffset, start, finish, next, err := canonicalActiveDataSegmentV1(
		section,
		offset,
	)
	if err != nil || firstOffset != dataBase {
		return 0, 0, fmt.Errorf("wasm data patch: noncanonical data offset")
	}
	if count == 2 {
		secondOffset, _, _, afterSecond, secondErr := canonicalActiveDataSegmentV1(
			section,
			next,
		)
		if secondErr != nil || secondOffset != dataBase+uint32(finish-start) ||
			afterSecond != len(section) {
			return 0, 0, fmt.Errorf("wasm data patch: noncanonical mutable data segment")
		}
		return start, finish, nil
	}
	if next != len(section) {
		return 0, 0, fmt.Errorf("wasm data patch: malformed data payload")
	}
	return start, finish, nil
}

func canonicalActiveDataSegmentV1(
	section []byte,
	offset int,
) (segmentOffset uint32, start int, finish int, next int, err error) {
	if offset >= len(section) || section[offset] != 0 {
		return 0, 0, 0, offset, fmt.Errorf("wasm data patch: noncanonical data segment")
	}
	offset++
	if offset >= len(section) || section[offset] != 0x41 {
		return 0, 0, 0, offset, fmt.Errorf("wasm data patch: noncanonical data offset")
	}
	offset++
	segmentOffset, offset, ok := readPatchULEB(section, offset)
	if !ok || offset >= len(section) || section[offset] != 0x0b {
		return 0, 0, 0, offset, fmt.Errorf("wasm data patch: malformed data offset expression")
	}
	offset++
	length, start, ok := readPatchULEB(section, offset)
	if !ok || length > uint32(len(section)-start) {
		return 0, 0, 0, offset, fmt.Errorf("wasm data patch: malformed data payload")
	}
	finish = start + int(length)
	return segmentOffset, start, finish, finish, nil
}

func readPatchULEB(raw []byte, offset int) (uint32, int, bool) {
	var value uint32
	for shift := uint(0); shift < 35 && offset < len(raw); shift += 7 {
		b := raw[offset]
		offset++
		value |= uint32(b&0x7f) << shift
		if b&0x80 == 0 {
			return value, offset, true
		}
	}
	return 0, offset, false
}
