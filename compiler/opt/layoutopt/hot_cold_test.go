package layoutopt

import "testing"

func TestPlanColumnsGroupsColdFieldsWithoutExtraStorage(t *testing.T) {
	word := ColumnField{Size: 8, Align: 8}
	lane := ColumnField{Size: 4, Align: 4, Signed: true}
	fields := []ColumnField{lane, word, word, word, word, lane, word, word, word}
	hot := []bool{true, false, false, false, false, true, false, false, false}
	const rows = 19
	layout, ok := PlanColumns(rows, 64, fields, true, hot)
	if !ok || layout.Bytes != rows*64 {
		t.Fatalf("split storage: %+v, accepted: %v", layout, ok)
	}
	if first, last := layout.Columns[0], layout.Columns[5]; first.Offset != rows*56 ||
		first.Stride != 4 || !first.Signed || last.Offset != rows*60 || last.Stride != 4 {
		t.Fatalf("hot fields are not contiguous: %v, %v", first, last)
	}
	if first, next := layout.Columns[1], layout.Columns[2]; first.Offset != 0 ||
		next.Offset != 8 || first.Stride != 56 || next.Stride != 56 {
		t.Fatalf("cold fields do not share a separate row: %v, %v", first, next)
	}
	fields = append(fields, ColumnField{Size: 1, Align: 1})
	layout, ok = PlanColumns(rows, 72, fields, true, append(hot, false))
	if !ok || layout.Bytes != rows*65 || layout.Columns[1].Stride != 8 {
		t.Fatalf("split would add per-row padding; want compact columns: %+v", layout)
	}
}
