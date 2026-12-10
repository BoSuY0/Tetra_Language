package layoutopt

// Keep frequently accessed fields in contiguous columns. Store the cold fields
// together in a separate compact record so a cold lookup has local reads.
func planSplitColumns(
	count, stride int, fields []ColumnField, hot []bool, order []int,
) (ColumnLayout, bool) {
	const cacheLine = 64
	if len(hot) != len(fields) || stride < cacheLine {
		return ColumnLayout{}, false
	}
	var hotWidth, coldWidth, coldCount, coldAlign int
	for _, slot := range order {
		field := fields[slot]
		if field.Size > stride-hotWidth-coldWidth {
			return ColumnLayout{}, false
		}
		if hot[slot] {
			hotWidth += field.Size
		} else {
			coldWidth += field.Size
			coldCount++
			coldAlign = max(coldAlign, field.Align)
		}
	}
	if hotWidth == 0 || hotWidth > stride/2 || coldCount < 2 {
		return ColumnLayout{}, false
	}
	// Keep the fully columnar layout if grouping adds padding to every row.
	if coldWidth%coldAlign != 0 {
		return ColumnLayout{}, false
	}
	layout := ColumnLayout{Columns: make([]Column, len(fields))}
	limit := count * stride
	// Place both hot columns and the cold segment in decreasing alignment order.
	// This avoids padding before a highly aligned cold record in an odd-sized array.
	var coldBase int
	placedCold := false
	for _, slot := range order {
		field := fields[slot]
		if !placedCold && field.Align <= coldAlign {
			var ok bool
			coldBase, ok = layout.appendRows(count, coldWidth, coldAlign, limit)
			if !ok {
				return ColumnLayout{}, false
			}
			placedCold = true
		}
		if !hot[slot] {
			layout.Columns[slot] = field.column(coldBase, coldWidth)
			coldBase += field.Size
			continue
		}
		base, ok := layout.appendRows(count, field.Size, field.Align, limit)
		if !ok {
			return ColumnLayout{}, false
		}
		layout.Columns[slot] = field.column(base, field.Size)
	}
	return layout, true
}
