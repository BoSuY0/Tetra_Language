package ir

import (
	"cmp"
	"fmt"
	"slices"
)

type ColumnVectorOp uint8

const (
	ColumnVectorLoad ColumnVectorOp = iota + 1
	ColumnVectorConstant
	ColumnVectorAdd
	ColumnVectorSub
	ColumnVectorMul
	ColumnVectorAnd
	ColumnVectorOr
	ColumnVectorXor
)

func (op ColumnVectorOp) Binary() bool {
	return op >= ColumnVectorAdd && op <= ColumnVectorXor
}

// ColumnVectorValue defines a vector of i32 lanes. Binary operations reference
// earlier values and use wrapping i32 semantics. A load reads one column.
type ColumnVectorValue struct {
	Op     ColumnVectorOp
	Left   int
	Right  int
	Imm    int32
	Column int
}

type ColumnVectorStore struct {
	Column int
	Value  int
}

type ColumnVectorColumn struct {
	Offset int32
	Width  uint8
	Signed bool `json:",omitempty"`
}

// ColumnVectorLoop is immutable after lowering. The backing contains Rows
// elements of the declared width at each column offset. Narrow loads extend
// to i32. Stores write full lanes after all original values have been read.
type ColumnVectorLoop struct {
	Rows    int32
	Bytes   int32
	Columns []ColumnVectorColumn
	Values  []ColumnVectorValue
	Stores  []ColumnVectorStore
}

func (loop *ColumnVectorLoop) Validate() error {
	if loop == nil || loop.Rows <= 0 || loop.Bytes <= 0 || len(loop.Columns) == 0 ||
		len(loop.Values) == 0 || len(loop.Stores) == 0 {
		return fmt.Errorf("incomplete column vector loop")
	}
	columns := slices.Clone(loop.Columns)
	slices.SortFunc(columns, func(a, b ColumnVectorColumn) int {
		return cmp.Compare(a.Offset, b.Offset)
	})
	var end int64
	for _, column := range columns {
		width, start := int64(column.Width), int64(column.Offset)
		if width != 1 && width != 2 && width != 4 {
			return fmt.Errorf("invalid vector column width %d", width)
		}
		limit := start + int64(loop.Rows)*width
		if start < end || start%width != 0 || limit > int64(loop.Bytes) {
			return fmt.Errorf("invalid or overlapping vector column at byte %d", start)
		}
		end = limit
	}
	validColumn := func(column int) bool { return column >= 0 && column < len(loop.Columns) }
	for i, value := range loop.Values {
		switch value.Op {
		case ColumnVectorLoad:
			if !validColumn(value.Column) {
				return fmt.Errorf("vector load %d references an unknown column", i)
			}
		case ColumnVectorConstant:
		case ColumnVectorAdd, ColumnVectorSub, ColumnVectorMul,
			ColumnVectorAnd, ColumnVectorOr, ColumnVectorXor:
			if value.Left < 0 || value.Right < 0 || value.Left >= i || value.Right >= i {
				return fmt.Errorf("vector value %d references a value not yet defined", i)
			}
		default:
			return fmt.Errorf("unknown column vector operation %d", value.Op)
		}
	}
	written := make(map[int]bool, len(loop.Stores))
	for _, store := range loop.Stores {
		if !validColumn(store.Column) || store.Value < 0 || store.Value >= len(loop.Values) ||
			written[store.Column] || loop.Columns[store.Column].Width != 4 {
			return fmt.Errorf("invalid or duplicate vector store for column %d", store.Column)
		}
		written[store.Column] = true
	}
	return nil
}
