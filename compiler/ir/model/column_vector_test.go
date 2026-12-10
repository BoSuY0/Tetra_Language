package ir

import "testing"

func TestColumnVectorLoopRejectsInvalidMemoryAndDependencies(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*ColumnVectorLoop)
	}{
		{"valid", nil},
		{"out of backing", func(loop *ColumnVectorLoop) { loop.Bytes-- }},
		{"overlap", func(loop *ColumnVectorLoop) { loop.Columns[0].Offset = 14 }},
		{"negative offset", func(loop *ColumnVectorLoop) { loop.Columns[0].Offset = -1 }},
		{"unsupported width", func(loop *ColumnVectorLoop) { loop.Columns[0].Width = 3 }},
		{"narrow store", func(loop *ColumnVectorLoop) { loop.Stores[0].Column = 0 }},
		{"future input", func(loop *ColumnVectorLoop) { loop.Values[2].Right = 2 }},
		{"unknown load", func(loop *ColumnVectorLoop) { loop.Values[0].Column = 2 }},
		{"duplicate store", func(loop *ColumnVectorLoop) {
			loop.Stores = append(loop.Stores, loop.Stores[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loop := ColumnVectorLoop{
				Rows: 4, Bytes: 20,
				Columns: []ColumnVectorColumn{
					{Offset: 16, Width: 1, Signed: true}, {Offset: 0, Width: 4},
				},
				Values: []ColumnVectorValue{
					{Op: ColumnVectorLoad, Column: 0},
					{Op: ColumnVectorConstant, Imm: 17},
					{Op: ColumnVectorMul, Left: 0, Right: 1},
				},
				Stores: []ColumnVectorStore{{Column: 1, Value: 2}},
			}
			if tc.mutate != nil {
				tc.mutate(&loop)
			}
			if err := loop.Validate(); (err != nil) != (tc.mutate != nil) {
				t.Fatalf("validate column loop: %v", err)
			}
		})
	}
}
