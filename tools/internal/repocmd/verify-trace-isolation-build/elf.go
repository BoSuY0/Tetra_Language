package command

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const (
	tetraTraceELFNoteBytes      = 84
	tetraTraceELFDescriptorSize = 64
	tetraTraceELFNoteType       = 0x54545201
)

var tetraTraceSemanticDigest = mustDecodeHex(
	"298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f",
)

func readExactTetraELFProperty(path string) ([]byte, error) {
	file, err := elf.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open ELF: %w", err)
	}
	defer file.Close()

	var properties [][]byte
	for _, program := range file.Progs {
		if program.Type != elf.PT_NOTE {
			continue
		}
		if program.Filesz > uint64(^uint(0)>>1) {
			return nil, errors.New("ELF PT_NOTE segment exceeds host address space")
		}
		raw, err := io.ReadAll(io.LimitReader(program.Open(), int64(program.Filesz)+1))
		if err != nil {
			return nil, fmt.Errorf("read ELF PT_NOTE segment: %w", err)
		}
		if uint64(len(raw)) != program.Filesz {
			return nil, errors.New("ELF PT_NOTE segment is truncated")
		}
		for offset := 0; offset < len(raw); {
			if len(raw)-offset < 12 {
				if allZero(raw[offset:]) {
					break
				}
				return nil, errors.New("ELF PT_NOTE has a truncated header")
			}
			namesz := file.ByteOrder.Uint32(raw[offset : offset+4])
			descsz := file.ByteOrder.Uint32(raw[offset+4 : offset+8])
			namePadded, ok := align4Uint32(namesz)
			if !ok {
				return nil, errors.New("ELF PT_NOTE name size overflows")
			}
			descPadded, ok := align4Uint32(descsz)
			if !ok {
				return nil, errors.New("ELF PT_NOTE descriptor size overflows")
			}
			recordSize64 := uint64(12) + uint64(namePadded) + uint64(descPadded)
			if recordSize64 > uint64(len(raw)-offset) {
				return nil, errors.New("ELF PT_NOTE record exceeds its segment")
			}
			recordSize := int(recordSize64)
			nameEnd := offset + 12 + int(namesz)
			name := raw[offset+12 : nameEnd]
			if bytes.HasPrefix(name, []byte("TETRA")) {
				property := append([]byte(nil), raw[offset:offset+recordSize]...)
				properties = append(properties, property)
			}
			offset += recordSize
		}
	}
	if len(properties) != 1 {
		return nil, fmt.Errorf(
			"ELF contains %d TETRA trace properties, want exactly one",
			len(properties),
		)
	}
	return properties[0], nil
}

func validateTetraELFProperty(property []byte, expectedRole uint32) error {
	if expectedRole < 1 || expectedRole > 6 {
		return fmt.Errorf("expected image role %d is outside the closed role set", expectedRole)
	}
	if len(property) != tetraTraceELFNoteBytes {
		return fmt.Errorf(
			"TETRA trace property has %d bytes, want %d",
			len(property),
			tetraTraceELFNoteBytes,
		)
	}
	if binary.LittleEndian.Uint32(property[0:4]) != 6 {
		return errors.New("TETRA trace property namesz is not 6")
	}
	if binary.LittleEndian.Uint32(property[4:8]) != tetraTraceELFDescriptorSize {
		return errors.New("TETRA trace property descsz is not 64")
	}
	if binary.LittleEndian.Uint32(property[8:12]) != tetraTraceELFNoteType {
		return errors.New("TETRA trace property type is not 0x54545201")
	}
	if !bytes.Equal(property[12:20], []byte{'T', 'E', 'T', 'R', 'A', 0, 0, 0}) {
		return errors.New("TETRA trace property name or name padding is not canonical")
	}
	if binary.LittleEndian.Uint32(property[20:24]) != 1 {
		return errors.New("TETRA trace descriptor ABI is not 1")
	}
	if binary.LittleEndian.Uint32(property[24:28]) != tetraTraceELFDescriptorSize {
		return errors.New("TETRA trace descriptor byte count is not 64")
	}
	if binary.LittleEndian.Uint64(property[28:36]) != 7 {
		return errors.New("TETRA trace descriptor flags are not the closed value 7")
	}
	if !bytes.Equal(property[36:68], tetraTraceSemanticDigest) {
		return errors.New("TETRA trace semantic projection digest mismatch")
	}
	if actualRole := binary.LittleEndian.Uint32(property[68:72]); actualRole != expectedRole {
		return fmt.Errorf("TETRA trace image role %d, want %d", actualRole, expectedRole)
	}
	if binary.LittleEndian.Uint32(property[72:76]) != 1 {
		return errors.New("TETRA trace required kernel ABI is not 1")
	}
	if !allZero(property[76:84]) {
		return errors.New("TETRA trace descriptor reserved bytes are nonzero")
	}
	return nil
}

func align4Uint32(value uint32) (uint32, bool) {
	if value > ^uint32(0)-3 {
		return 0, false
	}
	return (value + 3) &^ 3, true
}

func allZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func mustDecodeHex(value string) []byte {
	raw, err := hex.DecodeString(value)
	if err != nil {
		panic(err)
	}
	return raw
}
