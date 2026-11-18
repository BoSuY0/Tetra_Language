package semantics

import (
	"reflect"
	"slices"
	"sync"

	"tetra_language/compiler/internal/frontend"
)

var (
	ownedStringConcatIdentExprTypeV15      = reflect.TypeOf(frontend.IdentExpr{})
	ownedStringConcatClosureCaptureTypeV15 = reflect.TypeOf(frontend.ClosureCapture{})
)

// ownedStringConcatWalkFieldsCacheV15 maps a struct type to the result of
// ownedStringConcatWalkFieldsV15 for it.
var ownedStringConcatWalkFieldsCacheV15 sync.Map

// ownedStringConcatWalkFieldsV15 returns, in field order, the indexes of the
// fields of a struct type that the V15 syntax walkers descend into: the
// exported fields that hold work for a walker, as
// ownedStringConcatWalkHoldsWorkV15 defines it. A walker that enters any
// other field returns with nothing done, so leaving those fields out changes
// no result. The list is computed once per type: the walkers visit every node
// of every file on each build, and reading a field's description from the
// type allocates.
func ownedStringConcatWalkFieldsV15(structType reflect.Type) []int {
	if cached, ok := ownedStringConcatWalkFieldsCacheV15.Load(structType); ok {
		return cached.([]int)
	}
	fields := make([]int, 0, structType.NumField())
	for i := 0; i < structType.NumField(); i++ {
		field := structType.Field(i)
		if field.IsExported() && ownedStringConcatWalkHoldsWorkV15(field.Type, nil) {
			fields = append(fields, i)
		}
	}
	cached, _ := ownedStringConcatWalkFieldsCacheV15.LoadOrStore(structType, fields)
	return cached.([]int)
}

// ownedStringConcatWalkHoldsWorkV15 reports whether a V15 syntax walker that
// enters a value of this type can do anything but return. It follows the kind
// switch the walkers share. A walker records every pointer it meets, an
// interface can hold any node, and the walkers act on three struct types by
// name. A struct or a slice holds work only if a field or an element does. A
// source position is the common case with none: every node has one, and it
// holds a file name and two numbers.
//
// inside lists the struct types whose fields are being read. A struct met
// again there, which it can be through a slice of itself, adds nothing new.
func ownedStringConcatWalkHoldsWorkV15(valueType reflect.Type, inside []reflect.Type) bool {
	switch valueType.Kind() {
	case reflect.Interface, reflect.Pointer:
		return true
	case reflect.Struct:
		switch valueType {
		case ownedStringConcatFuncDeclTypeV15, ownedStringConcatIdentExprTypeV15,
			ownedStringConcatClosureCaptureTypeV15:
			return true
		}
		if slices.Contains(inside, valueType) {
			return false
		}
		inside = append(inside, valueType)
		for i := 0; i < valueType.NumField(); i++ {
			field := valueType.Field(i)
			if field.IsExported() && ownedStringConcatWalkHoldsWorkV15(field.Type, inside) {
				return true
			}
		}
	case reflect.Slice:
		switch valueType.Elem().Kind() {
		case reflect.Interface, reflect.Pointer, reflect.Struct, reflect.Slice:
			return ownedStringConcatWalkHoldsWorkV15(valueType.Elem(), inside)
		}
	}
	return false
}
