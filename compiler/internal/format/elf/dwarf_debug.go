package elf

import (
	"debug/dwarf"
	"encoding/binary"

	"tetra_language/compiler/internal/debuginfo"
)

func appendULEB(out []byte, value uint64) []byte {
	for value >= 128 {
		out = append(out, byte(value)|0x80)
		value >>= 7
	}
	return append(out, byte(value))
}

func appendSLEB(out []byte, value int64) []byte {
	for {
		b := byte(value & 0x7f)
		value >>= 7
		if value == 0 && b&0x40 == 0 || value == -1 && b&0x40 != 0 {
			return append(out, b)
		}
		out = append(out, b|0x80)
	}
}

func appendCString(out []byte, value string) []byte {
	return append(append(out, value...), 0)
}

const (
	dwAddr    = 0x01
	dwData2   = 0x05
	dwData8   = 0x07
	dwString  = 0x08
	dwData1   = 0x0b
	dwUdata   = 0x0f
	dwRef4    = 0x13
	dwSectOff = 0x17
	dwExprloc = 0x18
)

type dwarfAttribute struct {
	attr dwarf.Attr
	form byte
}

const (
	dwUnit = iota + 1
	dwBaseType
	dwRecord
	dwMember
	dwPointer
	dwUntypedPointer
	dwArray
	dwSubrange
	dwRoutine
	dwFunction
	dwParameter
	dwVariable
)

func dwarfAbbreviations() []byte {
	var out []byte
	add := func(id int, tag dwarf.Tag, children bool, attrs ...dwarfAttribute) {
		out = appendULEB(out, uint64(id))
		out = appendULEB(out, uint64(tag))
		if children {
			out = append(out, 1)
		} else {
			out = append(out, 0)
		}
		for _, attr := range attrs {
			out = appendULEB(out, uint64(attr.attr))
			out = append(out, attr.form)
		}
		out = append(out, 0, 0)
	}
	name := dwarfAttribute{dwarf.AttrName, dwString}
	size := dwarfAttribute{dwarf.AttrByteSize, dwUdata}
	typeRef := dwarfAttribute{dwarf.AttrType, dwRef4}
	low := dwarfAttribute{dwarf.AttrLowpc, dwAddr}
	high := dwarfAttribute{dwarf.AttrHighpc, dwData8}
	add(dwUnit, dwarf.TagCompileUnit, true, name, dwarfAttribute{dwarf.AttrProducer, dwString},
		dwarfAttribute{dwarf.AttrLanguage, dwData2}, low, high,
		dwarfAttribute{dwarf.AttrStmtList, dwSectOff})
	add(dwBaseType, dwarf.TagBaseType, false, name, size, dwarfAttribute{dwarf.AttrEncoding, dwData1})
	add(dwRecord, dwarf.TagStructType, true, name, size)
	add(dwMember, dwarf.TagMember, false, name, typeRef,
		dwarfAttribute{dwarf.AttrDataMemberLoc, dwUdata})
	add(dwPointer, dwarf.TagPointerType, false, name, size, typeRef)
	add(dwUntypedPointer, dwarf.TagPointerType, false, name, size)
	add(dwArray, dwarf.TagArrayType, true, name, typeRef)
	add(dwSubrange, dwarf.TagSubrangeType, false, dwarfAttribute{dwarf.AttrCount, dwUdata})
	call := []dwarfAttribute{name, {dwarf.AttrLinkageName, dwString}, low, high,
		{dwarf.AttrDeclFile, dwUdata}, {dwarf.AttrDeclLine, dwUdata},
		{dwarf.AttrFrameBase, dwExprloc}}
	add(dwRoutine, dwarf.TagSubprogram, true, call...)
	add(dwFunction, dwarf.TagSubprogram, true, append(call, typeRef)...)
	loc := dwarfAttribute{dwarf.AttrLocation, dwExprloc}
	add(dwParameter, dwarf.TagFormalParameter, false, name, typeRef, loc,
		dwarfAttribute{dwarf.AttrDeclFile, dwUdata}, dwarfAttribute{dwarf.AttrDeclLine, dwUdata})
	add(dwVariable, dwarf.TagVariable, false, name, typeRef, loc)
	return append(out, 0)
}

type dwarfFiles struct {
	files []string
	index map[string]uint64
}

func debugFiles(functions []debuginfo.Function) dwarfFiles {
	f := dwarfFiles{index: make(map[string]uint64)}
	add := func(name string) {
		if name != "" && f.index[name] == 0 {
			f.files = append(f.files, name)
			f.index[name] = uint64(len(f.files))
		}
	}
	for _, fn := range functions {
		if fn.Source == nil {
			continue
		}
		add(fn.Source.At.File)
		for _, line := range fn.Lines {
			add(line.At.File)
		}
		for _, v := range fn.Source.Variables {
			add(v.At.File)
		}
	}
	return f
}

func dwarfLineTable(functions []debuginfo.Function, files dwarfFiles, address uint64) []byte {
	out := binary.LittleEndian.AppendUint32(nil, 0)
	out = binary.LittleEndian.AppendUint16(out, 4)
	out = binary.LittleEndian.AppendUint32(out, 0)
	headerStart := len(out)
	// DWARF 4: instruction length, operations per instruction, is_stmt,
	// line base, line range, first special opcode, then standard opcode lengths.
	out = append(out, 1, 1, 1, 251, 14, 13, 0, 1, 1, 1, 1, 0, 0, 0, 1, 0, 0, 1)
	out = append(out, 0) // no include directories; each path names its file
	for _, file := range files.files {
		out = appendCString(out, file)
		out = append(out, 0, 0, 0) // directory, mtime, size
	}
	out = append(out, 0)
	putU32(out, 6, uint32(len(out)-headerStart))
	for _, fn := range functions {
		if fn.Source == nil {
			continue
		}
		out = append(out, 0, 9, 2) // DW_LNE_set_address
		out = binary.LittleEndian.AppendUint64(out, address+uint64(fn.Start))
		pc, line, col, file := 0, 1, 0, uint64(1)
		if len(fn.Lines) == 0 || fn.Lines[0].PC > 0 {
			// Keep the declaration visible when a debugger stops in the
			// prologue. The first statement after setup is a separate row.
			file, line = files.index[fn.Source.At.File], fn.Source.At.Line
			out = appendULEB(append(out, 4), file)
			out = appendSLEB(append(out, 3), int64(line-1))
			out = append(out, 6, 1, 6) // copy a non-statement row
		}
		for i, row := range fn.Lines {
			if row.PC < pc || row.PC >= fn.Size {
				continue
			}
			if row.PC != pc {
				out = appendULEB(append(out, 2), uint64(row.PC-pc))
				pc = row.PC
			}
			if next := files.index[row.At.File]; file != next && next != 0 {
				out = appendULEB(append(out, 4), next)
				file = next
			}
			if row.At.Line != line {
				out = appendSLEB(append(out, 3), int64(row.At.Line-line))
				line = row.At.Line
			}
			if row.At.Column != col && row.At.Column >= 0 {
				out = appendULEB(append(out, 5), uint64(row.At.Column))
				col = row.At.Column
			}
			if i == 0 {
				out = append(out, 10) // DW_LNS_set_prologue_end
			}
			out = append(out, 1) // DW_LNS_copy
		}
		out = appendULEB(append(out, 2), uint64(fn.Size-pc))
		out = append(out, 0, 1, 1) // DW_LNE_end_sequence
	}
	putU32(out, 0, uint32(len(out)-4))
	return out
}

func dwarfInfo(debug *DebugInfo, files dwarfFiles, address uint64, textSize int) []byte {
	out := binary.LittleEndian.AppendUint32(nil, 0)
	out = binary.LittleEndian.AppendUint16(out, 4)
	out = binary.LittleEndian.AppendUint32(out, 0) // abbreviation table offset
	out = append(out, 8, dwUnit)
	file := ""
	for _, fn := range debug.Functions {
		if fn.Source != nil && (file == "" || fn.Name == debug.Main) {
			file = fn.Source.At.File
		}
	}
	out = appendCString(out, file)
	out = appendCString(out, "Tetra")
	// Tetra has no registered DWARF language. Use C expression rules in the
	// debugger for the native scalar and record representations.
	out = binary.LittleEndian.AppendUint16(out, 2)
	out = binary.LittleEndian.AppendUint64(out, address)
	out = binary.LittleEndian.AppendUint64(out, uint64(textSize))
	out = binary.LittleEndian.AppendUint32(out, 0) // line table offset
	writer := dwarfInfoWriter{data: out, types: make(map[*debuginfo.Type]uint32)}
	for _, fn := range debug.Functions {
		if fn.Source == nil {
			continue
		}
		writer.addType(fn.Source.Return)
		for _, v := range fn.Source.Variables {
			writer.addType(v.Type)
		}
	}
	for _, fn := range debug.Functions {
		if fn.Source != nil {
			writer.addFunction(fn, files, address)
		}
	}
	writer.data = append(writer.data, 0)
	for _, ref := range writer.refs {
		putU32(writer.data, ref.at, writer.types[ref.typ])
	}
	putU32(writer.data, 0, uint32(len(writer.data)-4))
	return writer.data
}

type dwarfInfoWriter struct {
	data  []byte
	types map[*debuginfo.Type]uint32
	refs  []dwarfTypeRef
}

type dwarfTypeRef struct {
	at  int
	typ *debuginfo.Type
}

func (w *dwarfInfoWriter) addType(t *debuginfo.Type) {
	if t == nil || w.types[t] != 0 {
		return
	}
	w.types[t] = uint32(len(w.data))
	switch t.Encoding {
	case debuginfo.Signed, debuginfo.Unsigned, debuginfo.Boolean, debuginfo.Float:
		encoding := map[debuginfo.Encoding]byte{
			debuginfo.Signed: 5, debuginfo.Unsigned: 7, debuginfo.Boolean: 2, debuginfo.Float: 4,
		}[t.Encoding]
		w.named(dwBaseType, t.Name)
		w.data = append(appendULEB(w.data, uint64(t.Bytes)), encoding)
	case debuginfo.Pointer:
		code := uint8(dwUntypedPointer)
		if t.Element != nil {
			code = dwPointer
		}
		w.named(code, t.Name)
		w.data = appendULEB(w.data, uint64(t.Bytes))
		if t.Element != nil {
			w.ref(t.Element)
		}
	case debuginfo.Array:
		w.named(dwArray, t.Name)
		w.ref(t.Element)
		w.data = appendULEB(append(w.data, dwSubrange), uint64(t.Count))
		w.data = append(w.data, 0)
	default:
		w.named(dwRecord, t.Name)
		w.data = appendULEB(w.data, uint64(t.Bytes))
		for _, field := range t.Fields {
			if field.Type != nil {
				w.named(dwMember, field.Name)
				w.ref(field.Type)
				w.data = appendULEB(w.data, uint64(field.Offset))
			}
		}
		w.data = append(w.data, 0)
	}
	w.addType(t.Element)
	for _, field := range t.Fields {
		w.addType(field.Type)
	}
}

func (w *dwarfInfoWriter) named(id byte, name string) {
	w.data = appendCString(append(w.data, id), name)
}

func (w *dwarfInfoWriter) ref(t *debuginfo.Type) {
	w.refs = append(w.refs, dwarfTypeRef{len(w.data), t})
	w.data = binary.LittleEndian.AppendUint32(w.data, 0)
}

func (w *dwarfInfoWriter) addFunction(fn debuginfo.Function, files dwarfFiles, address uint64) {
	code := uint8(dwRoutine)
	source := fn.Source
	if source.Return != nil {
		code = dwFunction
	}
	w.named(code, source.Name)
	w.data = appendCString(w.data, fn.Name)
	w.data = binary.LittleEndian.AppendUint64(w.data, address+uint64(fn.Start))
	w.data = binary.LittleEndian.AppendUint64(w.data, uint64(fn.Size))
	w.data = appendULEB(w.data, files.index[source.At.File])
	w.data = appendULEB(w.data, uint64(source.At.Line))
	w.data = append(w.data, 1, 0x56) // one-byte frame-base expression: DW_OP_reg6 (RBP)
	if source.Return != nil {
		w.ref(source.Return)
	}
	var expr []byte
	for _, v := range source.Variables {
		code := uint8(dwVariable)
		if v.Parameter {
			code = dwParameter
		}
		w.named(code, v.Name)
		w.ref(v.Type)
		expr = expr[:0]
		for i := range v.Slots {
			expr = appendSLEB(append(expr, 0x91), -int64(v.Slot+i+1)*8) // DW_OP_fbreg
			if v.Slots > 1 {
				expr = append(expr, 0x93, 8) // DW_OP_piece: next logical slot
			}
		}
		w.data = append(appendULEB(w.data, uint64(len(expr))), expr...)
		if v.Parameter {
			w.data = appendULEB(w.data, files.index[v.At.File])
			w.data = appendULEB(w.data, uint64(v.At.Line))
		}
	}
	w.data = append(w.data, 0)
}
