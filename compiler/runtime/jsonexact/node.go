package jsonexact

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unsafe"
)

// op says how the value at a place in memory is written.
type op uint8

const (
	// opUnsupported is a kind json.Marshal refuses. Reaching it gives up on the
	// whole value, so the caller gets json.Marshal's own error.
	opUnsupported op = iota
	// opFallback hands the value at this place to json.Marshal.
	opFallback
	// opKept is opFallback for a type named in KeepTexts.
	opKept
	// opInterface writes null for a nil interface and is opFallback otherwise.
	opInterface
	opBool
	opInt8
	opInt16
	opInt32
	opInt64
	opUint8
	opUint16
	opUint32
	opUint64
	opString
	opBytes
	opSlice
	opArray
	opPointer
	opStruct
	opMap
)

// omit says when a struct field is left out.
type omit uint8

const (
	omitNever omit = iota
	omitAlways
	omitZero1
	omitZero2
	omitZero4
	omitZero8
	omitZeroFloat32
	omitZeroFloat64
	// omitNoLength is for a string or a slice: both hold their length in the
	// second word.
	omitNoLength
	omitEmptyMap
	// omitNil is for a pointer or an interface: both are nil when the first
	// word is.
	omitNil
	omitZeroStruct
)

// node is the plan for one type at one kind of place. It never changes once
// the lock it was built under is released.
type node struct {
	op   op
	typ  reflect.Type
	size uintptr
	// addressable says whether json.Marshal could take the address of a value
	// at this place. It decides whether a marshal method with a pointer
	// receiver is called, so the same type gets one node per answer.
	addressable bool

	// elem is the element of a slice or an array, the target of a pointer, or
	// the value of a map.
	elem   *node
	length int
	fields []field

	keyOp   op
	scratch *sync.Pool

	kept *keptTexts
}

type field struct {
	// open and next are the bytes before the field's value when it is the
	// first field written and when it is not.
	open, next string
	offset     uintptr
	omit       omit
	node       *node
}

// mapScratch is what walking a map needs, with room for one key and one
// value, so walking the map allocates nothing.
type mapScratch struct {
	walk           reflect.MapIter
	key, value     reflect.Value
	keyAt, valueAt unsafe.Pointer
}

type nodeKey struct {
	typ         reflect.Type
	addressable bool
}

var (
	marshalerType     = reflect.TypeFor[json.Marshaler]()
	textMarshalerType = reflect.TypeFor[encoding.TextMarshaler]()
	numberType        = reflect.TypeFor[json.Number]()

	// buildLock guards nodes and kept. roots holds, for each type a caller
	// passed in, the node of that type as json.Marshal's argument.
	buildLock sync.Mutex
	nodes     = map[nodeKey]*node{}
	kept      = map[reflect.Type]*keptTexts{}
	roots     sync.Map
)

// rootOf returns the plan for a value of type typ passed to json.Marshal, or
// nil for an interface type: json.Marshal sees only what such a value holds.
func rootOf(typ reflect.Type) *node {
	if typ.Kind() == reflect.Interface {
		return nil
	}
	if found, ok := roots.Load(typ); ok {
		return found.(*node)
	}
	buildLock.Lock()
	defer buildLock.Unlock()
	root := nodeOf(typ, false)
	roots.Store(typ, root)
	return root
}

// nodeOf must be called with buildLock held. A type that holds values of its
// own type finds its unfinished node in the map and points at it.
func nodeOf(typ reflect.Type, addressable bool) *node {
	key := nodeKey{typ, addressable}
	if found, ok := nodes[key]; ok {
		return found
	}
	built := &node{typ: typ, size: typ.Size(), addressable: addressable}
	nodes[key] = built
	built.build()
	return built
}

// hasMarshalMethod reports whether json.Marshal may call a method on a value
// of type typ instead of writing the value by its kind. A pointer to typ has
// every method of typ, so it is the one type to ask.
//
// A pointer type and an interface type have no such method, whatever methods
// they have themselves: a pointer is written as null or as the value it
// points to, which is where json.Marshal finds the method, and what an
// interface holds goes to json.Marshal.
func hasMarshalMethod(typ reflect.Type) bool {
	pointer := reflect.PointerTo(typ)
	return pointer.Implements(marshalerType) || pointer.Implements(textMarshalerType)
}

func (n *node) build() {
	typ := n.typ
	if hasMarshalMethod(typ) {
		n.op = opFallback
		if texts := kept[typ]; texts != nil {
			n.op, n.kept = opKept, texts
		}
		return
	}
	switch typ.Kind() {
	case reflect.Bool:
		n.op = opBool
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n.op = integerOp(opInt8, typ)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		n.op = integerOp(opUint8, typ)
	case reflect.String:
		n.op = opString
		if typ == numberType {
			n.op = opFallback
		}
	case reflect.Float32, reflect.Float64:
		n.op = opFallback
	case reflect.Interface:
		n.op = opInterface
	case reflect.Pointer:
		n.op = opPointer
		n.elem = nodeOf(typ.Elem(), true)
	case reflect.Array:
		n.op = opArray
		n.length = typ.Len()
		n.elem = nodeOf(typ.Elem(), n.addressable)
	case reflect.Slice:
		n.buildSlice()
	case reflect.Struct:
		n.buildStruct()
	case reflect.Map:
		n.buildMap()
	default:
		n.op = opUnsupported
	}
}

// integerOp returns the op for an integer type of typ's size; first is the op
// of the one-byte type of the same sign.
func integerOp(first op, typ reflect.Type) op {
	switch typ.Size() {
	case 1:
		return first
	case 2:
		return first + 1
	case 4:
		return first + 2
	default:
		return first + 3
	}
}

func (n *node) buildSlice() {
	elem := n.typ.Elem()
	if elem.Kind() == reflect.Uint8 {
		// json.Marshal writes bytes as base64 unless a pointer to the byte
		// type has a marshal method.
		pointer := reflect.PointerTo(elem)
		if !pointer.Implements(marshalerType) && !pointer.Implements(textMarshalerType) {
			n.op = opBytes
			return
		}
	}
	n.op = opSlice
	n.elem = nodeOf(elem, true)
}

func (n *node) buildMap() {
	key := n.typ.Key()
	// json.Marshal uses a string key as it is, even when its type has a
	// MarshalText method. For a key of any other kind it calls the method.
	if key.Kind() != reflect.String && key.Implements(textMarshalerType) {
		n.op = opFallback
		return
	}
	switch key.Kind() {
	case reflect.String:
		n.keyOp = opString
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		n.keyOp = integerOp(opInt8, key)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		n.keyOp = integerOp(opUint8, key)
	default:
		n.op = opUnsupported
		return
	}
	n.op = opMap
	n.elem = nodeOf(n.typ.Elem(), false)
	n.scratch = new(sync.Pool)
}

func (n *node) newMapScratch() *mapScratch {
	key, value := reflect.New(n.typ.Key()), reflect.New(n.typ.Elem())
	return &mapScratch{
		key:     key.Elem(),
		value:   value.Elem(),
		keyAt:   key.UnsafePointer(),
		valueAt: value.UnsafePointer(),
	}
}

// planned is a field of a struct that json.Marshal writes, found before any
// node is built for it.
type planned struct {
	name      string
	offset    uintptr
	typ       reflect.Type
	omitEmpty bool
	omitZero  bool
}

// buildStruct plans a struct whose fields json.Marshal writes one by one in
// the order they are declared, those of an embedded struct in its place. A
// struct for which json.Marshal has to choose between two fields of one name,
// one with an embedded field that is not a plain struct, or one with an
// unsupported tag option goes to json.Marshal whole.
func (n *node) buildStruct() {
	plan, ok := plannedFields(nil, n.typ, 0)
	taken := make(map[string]bool, len(plan))
	for _, planned := range plan {
		ok = ok && !taken[planned.name]
		taken[planned.name] = true
	}
	if !ok {
		n.op = opFallback
		return
	}

	n.op = opStruct
	n.fields = make([]field, len(plan))
	for at, planned := range plan {
		var escaped bytes.Buffer
		json.HTMLEscape(&escaped, []byte(planned.name))
		key := `"` + escaped.String() + `":`
		n.fields[at] = field{
			open:   "{" + key,
			next:   "," + key,
			offset: planned.offset,
			node:   nodeOf(planned.typ, n.addressable),
		}
		if planned.omitZero {
			n.fields[at].omit = omitZeroStruct
		} else if planned.omitEmpty {
			n.fields[at].omit = omitFor(planned.typ)
		}
	}
}

var zeroerType = reflect.TypeFor[interface{ IsZero() bool }]()

// plannedFields appends the fields of typ, a struct that starts at the given
// offset in the struct being planned. It reports false when the struct has to
// go to json.Marshal.
func plannedFields(plan []planned, typ reflect.Type, offset uintptr) ([]planned, bool) {
	for index := range typ.NumField() {
		declared := typ.Field(index)
		tag, tagged := declared.Tag.Lookup("json")
		if declared.Anonymous {
			// json.Marshal writes the fields of an embedded struct as fields
			// of the struct that holds it. As long as no two names are equal
			// that is all there is to it; buildStruct checks the names.
			if tagged || declared.Type.Kind() != reflect.Struct {
				return plan, false
			}
			var ok bool
			plan, ok = plannedFields(plan, declared.Type, offset+declared.Offset)
			if !ok {
				return plan, false
			}
			continue
		}
		if !declared.IsExported() || tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if !validName(name) {
			name = declared.Name
		}
		field := planned{name: name, offset: offset + declared.Offset, typ: declared.Type}
		for options != "" {
			var option string
			option, options, _ = strings.Cut(options, ",")
			switch option {
			case "omitempty":
				field.omitEmpty = true
			case "omitzero":
				// Go uses the exact zero value for a struct without a
				// custom IsZero method. Other forms still use json.Marshal.
				if field.typ.Kind() != reflect.Struct || field.typ.Implements(zeroerType) ||
					reflect.PointerTo(field.typ).Implements(zeroerType) {
					return plan, false
				}
				field.omitZero = true
			case "string":
				return plan, false
			}
		}
		plan = append(plan, field)
	}
	return plan, true
}

// validName reports whether json.Marshal accepts name from a field tag. It
// uses the field's Go name otherwise.
func validName(name string) bool {
	if name == "" {
		return false
	}
	for _, char := range name {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", char):
		case !unicode.IsLetter(char) && !unicode.IsDigit(char):
			return false
		}
	}
	return true
}

// omitFor says when json.Marshal leaves out an omitempty field of type typ.
// Only the kind of the type counts.
func omitFor(typ reflect.Type) omit {
	switch typ.Kind() {
	case reflect.Array:
		if typ.Len() == 0 {
			return omitAlways
		}
	case reflect.Map:
		return omitEmptyMap
	case reflect.Slice, reflect.String:
		return omitNoLength
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
		switch typ.Size() {
		case 1:
			return omitZero1
		case 2:
			return omitZero2
		case 4:
			return omitZero4
		default:
			return omitZero8
		}
	case reflect.Float32:
		return omitZeroFloat32
	case reflect.Float64:
		return omitZeroFloat64
	case reflect.Interface, reflect.Pointer:
		return omitNil
	}
	return omitNever
}

// keptLimit is how many texts are kept for one type: those of the numbers
// below it.
const keptLimit = 256

// keptTexts holds what json.Marshal returned for numbers of one type.
type keptTexts struct {
	lock sync.Mutex
	// table is replaced, never changed, so a reader needs no lock. An empty
	// text means "not kept": json.Marshal never returns one.
	table atomic.Pointer[[keptLimit]string]
}

func (k *keptTexts) text(number uint64) string {
	if number >= keptLimit {
		return ""
	}
	table := k.table.Load()
	if table == nil {
		return ""
	}
	return table[number]
}

func (k *keptTexts) keep(number uint64, text []byte) {
	if number >= keptLimit || len(text) == 0 {
		return
	}
	k.lock.Lock()
	defer k.lock.Unlock()
	next := new([keptLimit]string)
	if table := k.table.Load(); table != nil {
		*next = *table
	}
	next[number] = string(text)
	k.table.Store(next)
}

// KeepTexts says that the MarshalJSON or MarshalText method of T returns the
// same text for the same number every time, and that the text does not depend
// on anything else. Append and SHA256 then call the method once for each
// number below 256 and write the text they kept after that.
//
// T must be an integer type whose method has a value receiver. Call KeepTexts
// from the init function of the package that declares T, before any value
// holding a T is written.
func KeepTexts[T any]() {
	typ := reflect.TypeFor[T]()
	switch typ.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Uintptr:
	default:
		panic(fmt.Sprintf("jsonexact: KeepTexts: %s is not an integer type", typ))
	}
	// json.Marshal looks for MarshalJSON first. A method with a pointer
	// receiver is called at some places and not at others, so its text is not
	// a function of the number alone.
	byValue := typ.Implements(marshalerType)
	if !byValue && !reflect.PointerTo(typ).Implements(marshalerType) {
		byValue = typ.Implements(textMarshalerType)
	}
	if !byValue {
		panic(fmt.Sprintf(
			"jsonexact: KeepTexts: %s has no marshal method with a value receiver", typ))
	}

	buildLock.Lock()
	defer buildLock.Unlock()
	if kept[typ] != nil {
		return
	}
	if nodes[nodeKey{typ, false}] != nil || nodes[nodeKey{typ, true}] != nil {
		panic(fmt.Sprintf("jsonexact: KeepTexts: a value holding %s was already written", typ))
	}
	kept[typ] = new(keptTexts)
}
