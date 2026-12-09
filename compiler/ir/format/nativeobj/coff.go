package nativeobj

import (
	"fmt"
	"math/bits"
)

func writeCOFF(obj *object) ([]byte, error) {
	const headerBytes = 20
	const sectionHeaderBytes = 40
	sectionNames := [sectionCount]string{"", ".text", ".rdata", ".data", ".bss"}
	flags := [sectionCount]uint32{
		0, 0x60000020, 0x40000040, 0xc0000040, 0xc0000080,
	}
	const imageFileMachineAMD64 = 0x8664
	const imageSymClassExternal = 2
	const imageSymClassStatic = 3
	strings := newStringTable(4)
	index := make(map[string]uint32, len(obj.symbols))
	symbolBytes := make([]byte, 0, len(obj.symbols)*18)
	for i, s := range obj.symbols {
		index[s.name] = uint32(i)
		row := make([]byte, 18)
		if len(s.name) > 8 {
			le.PutUint32(row[4:], strings.add(s.name))
		} else {
			copy(row, s.name)
		}
		le.PutUint32(row[8:], s.value)
		le.PutUint16(row[12:], s.section)
		if s.section == textSection {
			le.PutUint16(row[14:], 0x20) // Derived function type.
		}
		row[16] = imageSymClassExternal
		if s.local {
			row[16] = imageSymClassStatic
		}
		symbolBytes = append(symbolBytes, row...)
	}
	le.PutUint32(strings.data, uint32(len(strings.data)))

	var fixups [sectionCount][]byte
	for _, f := range obj.fixups {
		relocs := fixups[f.section]
		if len(relocs)/10 == 0xffff {
			return nil, fmt.Errorf("COFF section %q has too many relocations", sectionNames[f.section])
		}
		typ := uint16(0x0004) // IMAGE_REL_AMD64_REL32.
		switch f.kind {
		case address32:
			typ = 0x0002 // IMAGE_REL_AMD64_ADDR32.
		case address64:
			typ = 0x0001 // IMAGE_REL_AMD64_ADDR64.
		case loadGOT:
			// COFF relocates the address of a normal data or function
			// definition directly. Explicit DLL IAT references use __imp_.
			obj.sections[f.section].bytes[f.at-2] = 0x8d
		}
		relocs = le.AppendUint32(relocs, f.at)
		relocs = le.AppendUint32(relocs, index[f.target])
		fixups[f.section] = le.AppendUint16(relocs, typ)
	}

	out := make([]byte, headerBytes+(sectionCount-1)*sectionHeaderBytes)
	le.PutUint16(out, imageFileMachineAMD64)
	le.PutUint16(out[2:], sectionCount-1)
	for i := textSection; i <= bssSection; i++ {
		sec := obj.sections[i]
		row := make([]byte, sectionHeaderBytes)
		copy(row, sectionNames[i])
		le.PutUint32(row[16:], sec.size)
		if len(sec.bytes) != 0 {
			offset := paddedOffset(uint32(len(out)), sec.align)
			out = append(out, make([]byte, int(offset)-len(out))...)
			le.PutUint32(row[20:], offset)
			out = append(out, sec.bytes...)
		}
		if relocs := fixups[i]; len(relocs) != 0 {
			le.PutUint32(row[24:], uint32(len(out)))
			le.PutUint16(row[32:], uint16(len(relocs)/10))
			out = append(out, relocs...)
		}
		alignment := uint32(bits.TrailingZeros32(sec.align)+1) << 20
		le.PutUint32(row[36:], flags[i]|alignment)
		copy(out[headerBytes+(i-1)*sectionHeaderBytes:], row)
	}
	le.PutUint32(out[8:], uint32(len(out)))
	le.PutUint32(out[12:], uint32(len(obj.symbols)))
	out = append(out, symbolBytes...)
	return append(out, strings.data...), nil
}
