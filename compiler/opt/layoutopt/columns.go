package layoutopt

import "math"

type ColumnField struct {
	Size   int
	Align  int
	Signed bool
}

type Column struct {
	Offset int
	Width  int
	Stride int
	Signed bool
}

type ColumnLayout struct {
	Bytes   int
	Columns []Column
}

// PlanColumns uses one backing allocation. Fields are in logical slot order
// in the result. Align the columns without adding padding to every element.
// Use equal-size storage only when direct field accesses can use the columns.
func PlanColumns(
	count, stride int, fields []ColumnField, projected bool, hot []bool,
) (ColumnLayout, bool) {
	if count <= 1 || stride <= 0 || count > math.MaxInt32/stride || len(fields) <= 1 {
		return ColumnLayout{}, false
	}
	alignments := make([]int, len(fields))
	for slot, field := range fields {
		align := field.Align
		if field.Size <= 0 || field.Size > stride || align <= 0 || align&(align-1) != 0 ||
			field.Size%align != 0 {
			return ColumnLayout{}, false
		}
		alignments[slot] = align
	}
	maxBytes := count * stride
	order := FieldOrder("", alignments)
	if projected {
		if layout, ok := planSplitColumns(count, stride, fields, hot, order); ok {
			return layout, true
		}
	}
	layout := ColumnLayout{Columns: make([]Column, len(fields))}
	for _, slot := range order {
		field := fields[slot]
		offset, ok := layout.appendRows(count, field.Size, field.Align, maxBytes)
		if !ok {
			return ColumnLayout{}, false
		}
		layout.Columns[slot] = field.column(offset, field.Size)
	}
	return layout, layout.Bytes < maxBytes || projected
}

func (l *ColumnLayout) appendRows(count, stride, align, limit int) (int, bool) {
	pad := -l.Bytes & (align - 1)
	if pad > limit-l.Bytes || count > (limit-l.Bytes-pad)/stride {
		return 0, false
	}
	offset := l.Bytes + pad
	l.Bytes = offset + count*stride
	return offset, true
}

func (f ColumnField) column(offset, stride int) Column {
	return Column{Offset: offset, Width: f.Size, Stride: stride, Signed: f.Signed}
}

// CompactIntegerColumn selects the smallest lossless lane for a proved interval.
// Its alignment and extension rule apply only to the private column storage.
func CompactIntegerColumn(field ColumnField, low, high int64) ColumnField {
	if field.Size != 4 || low > high {
		return field
	}
	switch {
	case low >= 0 && high <= math.MaxUint8:
		return ColumnField{Size: 1, Align: 1}
	case low >= math.MinInt8 && high <= math.MaxInt8:
		return ColumnField{Size: 1, Align: 1, Signed: true}
	case low >= 0 && high <= math.MaxUint16:
		return ColumnField{Size: 2, Align: 2}
	case low >= math.MinInt16 && high <= math.MaxInt16:
		return ColumnField{Size: 2, Align: 2, Signed: true}
	default:
		return field
	}
}
