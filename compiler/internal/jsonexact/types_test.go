package jsonexact_test

import (
	"errors"
	"fmt"
	"sync/atomic"
	"unsafe"

	"tetra_language/compiler/internal/jsonexact"
)

// The types below are every shape of value json.Marshal tells apart. The
// tests in exact_test.go pass each of them to jsoncheck.

type named string

type leaf struct {
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type scalars struct {
	Bool    bool
	Int     int
	Int8    int8
	Int16   int16
	Int32   int32
	Int64   int64
	Uint    uint
	Uint8   uint8
	Uint16  uint16
	Uint32  uint32
	Uint64  uint64
	Uintptr uintptr
	String  string
	Named   named
	Float32 float32
	Float64 float64
	Any     any
	Leaf    leaf
	Pointer *leaf
	Empty   struct{}
}

type (
	namedBytes      []byte
	namedByte       byte
	byteText        byte
	bytePointerJSON byte
)

func (b byteText) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "byte %d", byte(b)), nil
}

func (b *bytePointerJSON) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `{"byte":%d}`, byte(*b)), nil
}

// byteSlices holds slices of bytes, which json.Marshal writes as base64, and
// slices that only look like them.
type byteSlices struct {
	Bytes       []byte
	Named       namedBytes
	NamedElem   []namedByte
	Array       [3]byte
	Text        []byteText
	PointerJSON []bytePointerJSON
	Signed      []int8
	Omitted     []byte `json:",omitempty"`
	InMap       map[string][]byte
	Pointer     *[]byte
}

type omitted struct {
	Bool    bool              `json:"bool,omitempty"`
	Int     int               `json:"int,omitempty"`
	Int8    int8              `json:"int8,omitempty"`
	Int16   int16             `json:"int16,omitempty"`
	Int32   int32             `json:"int32,omitempty"`
	Int64   int64             `json:"int64,omitempty"`
	Uint    uint              `json:"uint,omitempty"`
	Uint8   uint8             `json:"uint8,omitempty"`
	Uint16  uint16            `json:"uint16,omitempty"`
	Uint32  uint32            `json:"uint32,omitempty"`
	Uint64  uint64            `json:"uint64,omitempty"`
	Uintptr uintptr           `json:"uintptr,omitempty"`
	Float32 float32           `json:"float32,omitempty"`
	Float64 float64           `json:"float64,omitempty"`
	String  string            `json:"string,omitempty"`
	Named   named             `json:"named,omitempty"`
	Slice   []int             `json:"slice,omitempty"`
	Bytes   []byte            `json:"bytes,omitempty"`
	Map     map[string]int    `json:"map,omitempty"`
	IntMap  map[int16]string  `json:"int_map,omitempty"`
	Pointer *int              `json:"pointer,omitempty"`
	Struct  *leaf             `json:"struct_pointer,omitempty"`
	Any     any               `json:"any,omitempty"`
	Array   [2]int            `json:"array,omitempty"`
	NoArray [0]int            `json:"no_array,omitempty"`
	One     [1]int            `json:"one,omitempty"`
	Leaf    leaf              `json:"leaf,omitempty"`
	Kind    valueJSON         `json:"kind,omitempty"`
	Text    pointerText       `json:"text,omitempty"`
	Leaves  map[string][]leaf `json:"leaves,omitempty"`
}

// Every field of allOmitted may be left out, so the value may be written as
// "{}".
type allOmitted struct {
	A string         `json:",omitempty"`
	B []string       `json:",omitempty"`
	C map[string]int `json:",omitempty"`
	D *allOmitted    `json:",omitempty"`
}

type tags struct {
	Skipped     int `json:"-"`
	Dash        int `json:"-,"`
	Renamed     int `json:"renamed"`
	BadName     int `json:"bad\\name"`
	Quote       int `json:"quo\"te,omitempty"`
	Spaced      int `json:"with space"`
	HTML        int `json:"<a&b>"`
	Signs       int `json:"!#$%&()*+-./:;<=>?@[]^_{|}~"`
	NoName      int `json:""`
	OnlyOption  int `json:",omitempty"`
	Unknown     int `json:"unknown,whatever"`
	Both        int `json:"both,whatever,omitempty"`
	Empty       int `json:"empty,,omitempty"`
	OtherKey    int `yaml:"other"`
	TwoKeys     int `yaml:"other" json:"two_keys,omitempty"`
	Untagged    int
	unexported  int
	notVisible  int
	LastWritten int
}

// skipped has a field json.Marshal leaves out. No two of its fields have one
// name, so it is written straight from memory.
type skipped struct {
	First   int
	Skipped int `json:"-"`
	Last    string
}

// quoted holds the options that go to json.Marshal.
type quoted struct {
	Int     int     `json:",string"`
	Bool    bool    `json:"bool,string"`
	Text    string  `json:",string"`
	Float   float64 `json:",string,omitempty"`
	Pointer *int    `json:",string"`
	Slice   []int   `json:",string"`
}

type zeroOmitted struct {
	Int   int       `json:",omitzero"`
	Leaf  leaf      `json:"leaf,omitzero"`
	Slice []int     `json:",omitzero,omitempty"`
	Kind  valueJSON `json:",omitzero"`
	Plain string
}

// Inner and Other are exported so that reflection may fill them where they
// are embedded.
type Inner struct {
	A int `json:"a"`
	B string
}

type Other struct {
	C []string `json:"c,omitempty"`
	D *Inner
}

type hidden struct {
	E int `json:"e,omitempty"`
	f int
}

type embedsPlain struct {
	Before int
	Inner
	After []string `json:"after,omitempty"`
}

type embedsTwo struct {
	Inner
	Other
	hidden
}

type embedsNested struct {
	Z int
	embedsPlain
	Other
}

// The types from here to embedsMarshaler make json.Marshal choose between
// fields, or follow an embedded field that is not a plain struct.

type embedsConflict struct {
	Inner
	A string `json:"a"`
}

type SameNames struct {
	B bool
	Q int
}

type embedsSameDepth struct {
	Inner
	SameNames
	Kept int
}

type embedsTwice struct {
	embedsPlain
	Inner
}

type embedsPointer struct {
	*Inner
	X int
}

type embedsTagged struct {
	Inner `json:"in"`
	X     int
}

type embedsOption struct {
	Inner `json:",omitempty"`
	X     int
}

type embedsSkipped struct {
	Inner `json:"-"`
	X     int
}

type Named string

type embedsStrings struct {
	Named
	named
	X int
}

type embedsInterface struct {
	fmt.Stringer
	X int
}

type embedsMarshaler struct {
	valueStruct
	X int
}

type embedsPointerMarshaler struct {
	pointerJSON
	X int
}

// Both embedded types have a MarshalJSON method, so embedsTwoMarshalers has
// none: json.Marshal writes their fields.
type embedsTwoMarshalers struct {
	valueStruct
	pointerJSON
	X int
}

type mapKeys struct {
	String  map[string]int
	Named   map[named]leaf
	Int     map[int]string
	Int8    map[int8]bool
	Int16   map[int16][]int
	Int32   map[int32]*leaf
	Int64   map[int64]any
	Uint    map[uint]string
	Uint8   map[uint8]string
	Uint16  map[uint16]string
	Uint32  map[uint32]string
	Uint64  map[uint64]string
	Uintptr map[uintptr]string
	Nested  map[string]map[int16]map[named][]string
	Empty   map[string]struct{}
}

type textKey struct{ A, B int8 }

func (k textKey) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "<%d/%d>", k.A, k.B), nil
}

type textString string

func (s textString) MarshalText() ([]byte, error) {
	return []byte("never used as a key: " + string(s)), nil
}

type pointerTextInt int

func (p *pointerTextInt) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "pointer text %d", int(*p)), nil
}

// textKeys holds maps whose keys have a MarshalText method. json.Marshal
// calls it for some of them only.
type textKeys struct {
	Struct      map[textKey]int
	Int         map[valueText]string
	String      map[textString]int
	PointerText map[pointerTextInt]int
	Values      map[string]valueText
}

// refusedWhenSet is written until one of its pointers, slices or maps holds
// something.
type refusedWhenSet struct {
	Chan    *chan int
	Func    []func()
	Complex map[string]complex128
	BoolKey *map[bool]int
	Float   *map[float64]int
	Pointer *map[*int]int
	Array   *map[[1]int]int
	Unsafe  *unsafe.Pointer
	Plain   int
}

type refusedAlways struct {
	Plain int
	Chan  chan int `json:",omitempty"`
}

type refusedMap struct {
	Plain   int
	BoolKey map[bool]int `json:",omitempty"`
}

// valueJSON returns text that is not compact and holds characters
// json.Marshal escapes.
type valueJSON int

func (v valueJSON) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, "{ \"v\" : %d,\n\t\"html\": \"<&>\" }", int(v)), nil
}

type pointerJSON struct{ N int }

func (p *pointerJSON) MarshalJSON() ([]byte, error) {
	if p == nil {
		return []byte(`"no pointerJSON"`), nil
	}
	return fmt.Appendf(nil, "[ %d ]", p.N), nil
}

type valueText int

func (v valueText) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "text <%d> \"quoted\"", int(v)), nil
}

type pointerText struct{ S string }

func (p *pointerText) MarshalText() ([]byte, error) {
	if p == nil {
		return []byte("no pointerText"), nil
	}
	return []byte("pointer text & " + p.S), nil
}

// valueBoth has both methods; json.Marshal calls MarshalJSON.
type valueBoth int

func (v valueBoth) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `"json %d"`, int(v)), nil
}

func (v valueBoth) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "text %d", int(v)), nil
}

// pointerJSONValueText is written by MarshalJSON where json.Marshal can take
// its address and by MarshalText where it cannot.
type pointerJSONValueText int

func (v *pointerJSONValueText) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `"by pointer %d"`, int(*v)), nil
}

func (v pointerJSONValueText) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "by value %d", int(v)), nil
}

type valueJSONPointerText int

func (v valueJSONPointerText) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `"json by value %d"`, int(v)), nil
}

func (v *valueJSONPointerText) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "text by pointer %d", int(*v)), nil
}

type failingJSON int

func (v failingJSON) MarshalJSON() ([]byte, error) {
	if v%2 != 0 {
		return nil, fmt.Errorf("failingJSON %d is odd", int(v))
	}
	return fmt.Appendf(nil, "%d", int(v)), nil
}

type failingText int

func (v *failingText) MarshalText() ([]byte, error) {
	if *v%2 != 0 {
		return nil, errors.New("failingText is odd")
	}
	return []byte("even"), nil
}

// brokenJSON returns text that is not JSON for some numbers.
type brokenJSON int

func (v brokenJSON) MarshalJSON() ([]byte, error) {
	switch v % 4 {
	case 1:
		return []byte(`{"open":`), nil
	case 2:
		return nil, nil
	case 3:
		return []byte(`1 2`), nil
	}
	return []byte(` null `), nil
}

type stringJSON string

func (s stringJSON) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, "[%d]", len(s)), nil
}

// sliceJSON and mapJSON are asked even when they are nil.
type sliceJSON []int

func (s sliceJSON) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `{"length":%d,"nil":%v}`, len(s), s == nil), nil
}

type mapJSON map[string]int

func (m mapJSON) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `{"length":%d,"nil":%v}`, len(m), m == nil), nil
}

type valueStruct struct{ A, B int }

func (v valueStruct) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, `"%d+%d"`, v.A, v.B), nil
}

type pointerStruct struct {
	A    int
	Text string
}

func (p *pointerStruct) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "%d:%s", p.A, p.Text), nil
}

// marshaler is an interface json.Marshal asks instead of looking at what it
// holds.
type marshaler interface {
	MarshalJSON() ([]byte, error)
}

// places holds a T at every kind of place: those json.Marshal can take the
// address of, so that it calls a method with a pointer receiver, and those it
// cannot.
type places[T any] struct {
	Field    T
	Omitted  T `json:",omitempty"`
	Pointer  *T
	Double   **T
	Slice    []T
	Array    [2]T
	Map      map[string]T
	Pointers []*T
	InMap    map[string][]T
	Arrays   map[int8][1]T
	Nested   struct{ Inner T }
	Any      any
}

type tree struct {
	Name   string
	Kids   []tree
	Next   *tree            `json:",omitempty"`
	ByName map[string]tree  `json:"by_name"`
	ByID   map[uint8]*tree  `json:",omitempty"`
	Any    any              `json:",omitempty"`
	Leaves [2]*leaf         `json:"leaves"`
	Deep   map[string][]any `json:",omitempty"`
}

// keptKind, keptText and keptWide are named in KeepTexts.
type keptKind int

func (k keptKind) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, " \"kind <%d>\" ", int(k)), nil
}

type keptText int8

func (k keptText) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "text <%d>", int8(k)), nil
}

type keptWide uint16

func (k keptWide) MarshalJSON() ([]byte, error) {
	return fmt.Appendf(nil, "[%d]", uint16(k)), nil
}

func (k *keptWide) MarshalText() ([]byte, error) {
	return []byte("never called"), nil
}

// keptFour is four bytes wide, the one width no other kept type has.
type keptFour int32

func (k keptFour) MarshalText() ([]byte, error) {
	return fmt.Appendf(nil, "four <%d>", int32(k)), nil
}

// counted counts the calls of its method. No test passes it to jsoncheck, so
// each test knows which numbers were written before.
type counted int

var countedCalls atomic.Int64

func (c counted) MarshalJSON() ([]byte, error) {
	countedCalls.Add(1)
	if c == 13 {
		return nil, errors.New("thirteen")
	}
	return fmt.Appendf(nil, `"counted %d"`, int(c)), nil
}

type countedSmall int8

var countedSmallCalls atomic.Int64

func (c countedSmall) MarshalText() ([]byte, error) {
	countedSmallCalls.Add(1)
	return fmt.Appendf(nil, "small %d", int8(c)), nil
}

func init() {
	jsonexact.KeepTexts[keptKind]()
	jsonexact.KeepTexts[keptText]()
	jsonexact.KeepTexts[keptWide]()
	jsonexact.KeepTexts[keptFour]()
	jsonexact.KeepTexts[counted]()
	jsonexact.KeepTexts[countedSmall]()
	// Naming a type twice changes nothing.
	jsonexact.KeepTexts[keptKind]()
}
