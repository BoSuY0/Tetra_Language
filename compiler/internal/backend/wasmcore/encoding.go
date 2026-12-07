package wasmcore

import (
	"bytes"
	"encoding/binary"
)

func WriteSection(dst *bytes.Buffer, id byte, fn func(*bytes.Buffer)) {
	var sec bytes.Buffer
	fn(&sec)
	dst.WriteByte(id)
	WriteULEB(dst, uint32(sec.Len()))
	dst.Write(sec.Bytes())
}

func WriteName(dst *bytes.Buffer, s string) {
	WriteULEB(dst, uint32(len(s)))
	dst.WriteString(s)
}

// WriteFunctionNames records the names of consecutive defined functions.
func WriteFunctionNames(
	module *bytes.Buffer, importCount int, functions []Function, entryWrapper string,
) {
	count := len(functions)
	if entryWrapper != "" {
		count++
	}
	WriteSection(module, 0, func(section *bytes.Buffer) {
		WriteName(section, "name")
		WriteSection(section, 1, func(names *bytes.Buffer) {
			WriteULEB(names, uint32(count))
			for i, fn := range functions {
				WriteULEB(names, uint32(importCount+i))
				WriteName(names, fn.Name)
			}
			if entryWrapper != "" {
				WriteULEB(names, uint32(importCount+len(functions)))
				WriteName(names, entryWrapper)
			}
		})
	})
}

func repeatWasmValueType(valueType byte, count int) []byte {
	out := make([]byte, count)
	for i := range out {
		out[i] = valueType
	}
	return out
}

func WriteI32Const(dst *bytes.Buffer, v int32) {
	dst.WriteByte(0x41)
	WriteSLEB32(dst, v)
}

func writeDevI32Const(dst *bytes.Buffer, value int32, enabled bool, patches *[]ConstantPatch) {
	if !enabled {
		WriteI32Const(dst, value)
		return
	}
	dst.WriteByte(0x41)
	offset := dst.Len()
	unsigned := uint32(value)
	for index := 0; index < 4; index++ {
		dst.WriteByte(byte(unsigned&0x7f) | 0x80)
		unsigned >>= 7
	}
	last := byte(unsigned & 0x0f)
	if value < 0 {
		last |= 0x70
	}
	dst.WriteByte(last)
	if patches != nil {
		*patches = append(*patches, ConstantPatch{Offset: uint32(offset), Value: value})
	}
}

func WriteULEB(dst *bytes.Buffer, v uint32) {
	var tmp [binary.MaxVarintLen32]byte
	n := binary.PutUvarint(tmp[:], uint64(v))
	dst.Write(tmp[:n])
}

func WriteSLEB32(dst *bytes.Buffer, v int32) {
	x := int64(v)
	for {
		b := byte(x & 0x7f)
		x >>= 7
		signSet := (b & 0x40) != 0
		done := (x == 0 && !signSet) || (x == -1 && signSet)
		if !done {
			b |= 0x80
		}
		dst.WriteByte(b)
		if done {
			return
		}
	}
}
