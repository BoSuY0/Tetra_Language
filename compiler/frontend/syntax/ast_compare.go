package frontend

import (
	"bytes"
	"math"
	"reflect"
)

var parsedPositionType = reflect.TypeFor[Position]()
var parsedSyntaxPackage = reflect.TypeFor[FileAST]().PkgPath()

type syntaxBudget struct {
	values int
	bytes  int
}

// SameParsedSyntax compares two ASTs, including the source and module identity.
// Positions can differ when the loader merges separate source fragments.
func SameParsedSyntax(left, right *FileAST) bool {
	if left == nil || right == nil {
		return false
	}
	remaining := syntaxBudget{values: 2_000_000, bytes: 64 << 20}
	return sameSyntax(reflect.ValueOf(left), reflect.ValueOf(right), 0, &remaining)
}

func sameSyntax(left, right reflect.Value, depth int, remaining *syntaxBudget) bool {
	if depth > 256 || remaining.values <= 0 {
		return false
	}
	remaining.values--
	for indirect := 0; ; indirect++ {
		if indirect > 16 || left.Type() != right.Type() {
			return false
		}
		if left.Kind() != reflect.Interface && left.Kind() != reflect.Pointer {
			break
		}
		if left.Kind() == reflect.Pointer && left.Type().Elem().PkgPath() != parsedSyntaxPackage {
			return false
		}
		if left.IsNil() || right.IsNil() {
			return left.IsNil() && right.IsNil()
		}
		left, right = left.Elem(), right.Elem()
	}
	if left.Type() == parsedPositionType {
		return true
	}
	switch left.Kind() {
	case reflect.Struct:
		// An external type can implement an AST interface by embedding it.
		// Parsed syntax contains only the concrete frontend declarations.
		if left.Type().PkgPath() != parsedSyntaxPackage {
			return false
		}
		for i := range left.NumField() {
			if !sameSyntax(left.Field(i), right.Field(i), depth+1, remaining) {
				return false
			}
		}
	case reflect.Slice, reflect.Array:
		if left.Kind() == reflect.Slice && left.IsNil() != right.IsNil() {
			return false
		}
		if left.Len() != right.Len() {
			return false
		}
		if left.Kind() == reflect.Slice && left.Type().Elem().Kind() == reflect.Uint8 {
			remaining.bytes -= left.Len()
			return remaining.bytes >= 0 && left.Len() <= 12<<20 &&
				bytes.Equal(left.Bytes(), right.Bytes())
		}
		if left.Len() > 1_000_000 {
			return false
		}
		for i := range left.Len() {
			if !sameSyntax(left.Index(i), right.Index(i), depth+1, remaining) {
				return false
			}
		}
	case reflect.Map:
		if left.IsNil() != right.IsNil() || left.Len() != right.Len() ||
			left.Len() > 100_000 {
			return false
		}
		for entries := left.MapRange(); entries.Next(); {
			value := right.MapIndex(entries.Key())
			if !value.IsValid() || !sameSyntax(entries.Value(), value, depth+1, remaining) {
				return false
			}
		}
	case reflect.String:
		remaining.bytes -= left.Len()
		return remaining.bytes >= 0 && left.Len() <= 16<<20 && left.String() == right.String()
	case reflect.Bool:
		return left.Bool() == right.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return left.Int() == right.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return left.Uint() == right.Uint()
	case reflect.Float32, reflect.Float64:
		value := left.Float()
		return !math.IsNaN(value) && !math.IsInf(value, 0) &&
			math.Float64bits(value) == math.Float64bits(right.Float())
	default:
		return false
	}
	return true
}
