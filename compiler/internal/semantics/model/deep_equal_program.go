package model

import (
	"reflect"
	"unsafe"
)

// A deepEqualProgram answers reflect.DeepEqual for two values of one type. It
// is built once from the type and then reads both values straight from memory,
// so a comparison pays for the data it compares and not for a reflective walk
// over every field.
//
// The program follows the type, so a field added to the type later is compared
// without any change here. It decides nothing on its own: each step below is
// the step reflect.DeepEqual takes for that kind, and two maps that are neither
// the same map nor nil are handed to reflect.DeepEqual itself.
//
// reflect.DeepEqual remembers the pairs it has visited so that it terminates on
// cyclic values. A program keeps no such record. Give it at least one value
// that holds no cycle: the walk follows both values in step, so it ends where
// that value ends.
type deepEqualProgram struct {
	op deepEqualOp
	// size is the byte size of one element of a slice or an array.
	size uintptr
	// count is the length of an array.
	count int
	// elem compares the target of a pointer or one element of a slice or an
	// array. wordElems reports that the elements are equal exactly when their
	// bytes are.
	elem      *deepEqualProgram
	wordElems bool
	fields    []deepEqualField
	// mapType is the type of a map.
	mapType reflect.Type
}

type deepEqualField struct {
	offset  uintptr
	program *deepEqualProgram
}

type deepEqualOp uint8

const (
	deepEqualUnset deepEqualOp = iota
	deepEqualWord1
	deepEqualWord2
	deepEqualWord4
	deepEqualWord8
	deepEqualFloat32
	deepEqualFloat64
	deepEqualString
	deepEqualPointer
	deepEqualStruct
	deepEqualArray
	deepEqualSlice
	deepEqualMap
)

// deepEqualSliceHeader is the memory layout of a slice value.
type deepEqualSliceHeader struct {
	data unsafe.Pointer
	len  int
	cap  int
}

// compileDeepEqualProgram returns the program for t. It returns nil for a type
// it does not cover: one that holds an interface, a function, a channel, a
// complex number or an unsafe pointer. It also returns nil when slices or maps
// are not laid out in memory the way a program reads them. A caller without a
// program uses reflect.DeepEqual.
func compileDeepEqualProgram(t reflect.Type) *deepEqualProgram {
	if !deepEqualLayoutHolds() {
		return nil
	}
	compiler := deepEqualCompiler{programs: make(map[reflect.Type]*deepEqualProgram)}
	program := compiler.compile(t)
	if compiler.uncovered {
		return nil
	}
	return program
}

// deepEqualLayoutHolds checks the two facts about memory layout a program
// relies on: a slice value is a data pointer followed by a length, and a map
// value is one pointer that is nil exactly for a nil map.
func deepEqualLayoutHolds() bool {
	filled := []int32{1, 2, 3}
	var none []int32
	filledHeader := (*deepEqualSliceHeader)(unsafe.Pointer(&filled))
	noneHeader := (*deepEqualSliceHeader)(unsafe.Pointer(&none))
	if unsafe.Sizeof(filled) != unsafe.Sizeof(deepEqualSliceHeader{}) ||
		filledHeader.data != unsafe.Pointer(unsafe.SliceData(filled)) ||
		filledHeader.len != len(filled) ||
		noneHeader.data != nil || noneHeader.len != 0 {
		return false
	}
	made := map[string]int{}
	var noMap map[string]int
	return unsafe.Sizeof(made) == unsafe.Sizeof(unsafe.Pointer(nil)) &&
		*(*unsafe.Pointer)(unsafe.Pointer(&made)) == reflect.ValueOf(made).UnsafePointer() &&
		*(*unsafe.Pointer)(unsafe.Pointer(&made)) != nil &&
		*(*unsafe.Pointer)(unsafe.Pointer(&noMap)) == nil
}

type deepEqualCompiler struct {
	programs  map[reflect.Type]*deepEqualProgram
	uncovered bool
}

func (c *deepEqualCompiler) compile(t reflect.Type) *deepEqualProgram {
	if program, ok := c.programs[t]; ok {
		// A type that refers to itself reaches its own program here before the
		// program is filled in. Only its address is kept.
		return program
	}
	program := &deepEqualProgram{}
	c.programs[t] = program
	switch t.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		switch t.Size() {
		case 1:
			program.op = deepEqualWord1
		case 2:
			program.op = deepEqualWord2
		case 4:
			program.op = deepEqualWord4
		case 8:
			program.op = deepEqualWord8
		default:
			c.uncovered = true
		}
	case reflect.Float32:
		program.op = deepEqualFloat32
	case reflect.Float64:
		program.op = deepEqualFloat64
	case reflect.String:
		program.op = deepEqualString
	case reflect.Pointer:
		program.op = deepEqualPointer
		program.elem = c.compile(t.Elem())
	case reflect.Struct:
		program.op = deepEqualStruct
		program.fields = make([]deepEqualField, 0, t.NumField())
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			program.fields = append(program.fields, deepEqualField{
				offset:  field.Offset,
				program: c.compile(field.Type),
			})
		}
	case reflect.Array:
		program.op = deepEqualArray
		program.count = t.Len()
		c.compileElem(program, t.Elem())
	case reflect.Slice:
		program.op = deepEqualSlice
		c.compileElem(program, t.Elem())
	case reflect.Map:
		program.op = deepEqualMap
		program.mapType = t
	default:
		c.uncovered = true
	}
	return program
}

func (c *deepEqualCompiler) compileElem(program *deepEqualProgram, elem reflect.Type) {
	program.size = elem.Size()
	program.elem = c.compile(elem)
	switch elem.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		program.wordElems = true
	}
}

// equal reports reflect.DeepEqual for the two values of the program's type that
// a and b point at.
func (p *deepEqualProgram) equal(a, b unsafe.Pointer) bool {
	switch p.op {
	case deepEqualWord1:
		return *(*uint8)(a) == *(*uint8)(b)
	case deepEqualWord2:
		return *(*uint16)(a) == *(*uint16)(b)
	case deepEqualWord4:
		return *(*uint32)(a) == *(*uint32)(b)
	case deepEqualWord8:
		return *(*uint64)(a) == *(*uint64)(b)
	case deepEqualFloat32:
		return *(*float32)(a) == *(*float32)(b)
	case deepEqualFloat64:
		return *(*float64)(a) == *(*float64)(b)
	case deepEqualString:
		return *(*string)(a) == *(*string)(b)
	case deepEqualPointer:
		targetA, targetB := *(*unsafe.Pointer)(a), *(*unsafe.Pointer)(b)
		if targetA == targetB {
			return true
		}
		if targetA == nil || targetB == nil {
			return false
		}
		return p.elem.equal(targetA, targetB)
	case deepEqualStruct:
		for i := range p.fields {
			field := &p.fields[i]
			if !field.program.equal(
				unsafe.Add(a, field.offset), unsafe.Add(b, field.offset)) {
				return false
			}
		}
		return true
	case deepEqualArray:
		return p.elementsEqual(a, b, p.count)
	case deepEqualSlice:
		headerA, headerB := (*deepEqualSliceHeader)(a), (*deepEqualSliceHeader)(b)
		if (headerA.data == nil) != (headerB.data == nil) || headerA.len != headerB.len {
			return false
		}
		if headerA.data == headerB.data {
			return true
		}
		return p.elementsEqual(headerA.data, headerB.data, headerA.len)
	case deepEqualMap:
		mapA, mapB := *(*unsafe.Pointer)(a), *(*unsafe.Pointer)(b)
		if mapA == mapB {
			return true
		}
		if mapA == nil || mapB == nil {
			return false
		}
		return p.mapsEqual(mapA, mapB)
	}
	return false
}

func (p *deepEqualProgram) elementsEqual(a, b unsafe.Pointer, count int) bool {
	if p.wordElems {
		size := uintptr(count) * p.size
		return unsafe.String((*byte)(a), size) == unsafe.String((*byte)(b), size)
	}
	for i := 0; i < count; i++ {
		offset := uintptr(i) * p.size
		if !p.elem.equal(unsafe.Add(a, offset), unsafe.Add(b, offset)) {
			return false
		}
	}
	return true
}

// mapsEqual compares two different maps, neither of them nil. It takes the map
// values themselves and not the addresses they were read from, so handing them
// to reflection does not move the compared values to the heap.
func (p *deepEqualProgram) mapsEqual(a, b unsafe.Pointer) bool {
	return reflect.DeepEqual(
		reflect.NewAt(p.mapType, unsafe.Pointer(&a)).Elem().Interface(),
		reflect.NewAt(p.mapType, unsafe.Pointer(&b)).Elem().Interface(),
	)
}
