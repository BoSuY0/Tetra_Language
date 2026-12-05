package jsonexact

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"hash"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unsafe"
)

// maxDepth is how many slices, pointers and maps may be open at once. A value
// nested deeper may hold itself; json.Marshal knows how to tell, so it gets
// the whole value.
const maxDepth = 1000

// state is what one call needs besides the plan. It is reused between calls.
type state struct {
	buf   []byte
	depth int
	// gaveUp is set when the value cannot be written here. The caller then
	// passes the whole value to json.Marshal, so every error and every byte
	// after an error is json.Marshal's own.
	gaveUp bool

	// entries is a stack: each map being written owns the entries above the
	// length it found. sorted is room to put one map's entries in key order.
	entries []mapEntry
	sorted  []byte

	// hashed is the buffer SHA256 writes into. Once flushAt bytes of text
	// wait in it, they are sent to hash and the buffer starts again, so a
	// long text needs a short buffer. sum is room for the result of hash.
	hashed  []byte
	flushAt int
	hash    hash.Hash
	sum     [sha256.Size]byte
}

// neverFlush is the flushAt of a text that is wanted whole.
const neverFlush = math.MaxInt

// mapEntry is one key of a map and where its text, `"key":value,`, sits in
// the buffer.
type mapEntry struct {
	key              string
	from, keyTo, end int
}

var states = sync.Pool{New: func() any { return &state{flushAt: neverFlush} }}

// release makes the state ready for the next call and drops everything that
// points into the caller's value.
func (s *state) release() {
	s.buf, s.depth, s.gaveUp, s.flushAt = nil, 0, false, neverFlush
	clear(s.entries)
	s.entries = s.entries[:0]
	states.Put(s)
}

// flush sends the text written so far to the hash. It is called between two
// elements or two fields, where nothing remembers a place in the buffer, and
// only for SHA256: every other text has a flushAt that is never reached.
func (s *state) flush() {
	s.hash.Write(s.buf)
	s.buf = s.buf[:0]
}

type sliceHeader struct {
	data     unsafe.Pointer
	len, cap int
}

func (s *state) encode(n *node, at unsafe.Pointer) {
	switch n.op {
	case opBool:
		s.buf = strconv.AppendBool(s.buf, *(*bool)(at))
	case opInt8, opInt16, opInt32, opInt64, opUint8, opUint16, opUint32, opUint64:
		s.buf = appendInteger(s.buf, n.op, at)
	case opString:
		s.buf = appendString(s.buf, *(*string)(at))
	case opBytes:
		raw := *(*[]byte)(at)
		if raw == nil {
			s.buf = append(s.buf, "null"...)
			return
		}
		s.buf = append(s.buf, '"')
		s.buf = base64.StdEncoding.AppendEncode(s.buf, raw)
		s.buf = append(s.buf, '"')
	case opSlice:
		header := (*sliceHeader)(at)
		if header.data == nil {
			s.buf = append(s.buf, "null"...)
			return
		}
		if s.depth++; s.depth > maxDepth {
			s.gaveUp = true
			return
		}
		s.encodeElements(n, header.data, header.len)
		s.depth--
	case opArray:
		s.encodeElements(n, at, n.length)
	case opPointer:
		target := *(*unsafe.Pointer)(at)
		if target == nil {
			s.buf = append(s.buf, "null"...)
			return
		}
		if s.depth++; s.depth > maxDepth {
			s.gaveUp = true
			return
		}
		s.encode(n.elem, target)
		s.depth--
	case opStruct:
		s.encodeStruct(n, at)
	case opMap:
		s.encodeMap(n, at)
	case opInterface:
		if *(*unsafe.Pointer)(at) == nil {
			s.buf = append(s.buf, "null"...)
			return
		}
		s.encodeWithJSON(n, at)
	case opKept:
		number := readInteger(n.size, at)
		if text := n.kept.text(number); text != "" {
			s.buf = append(s.buf, text...)
			return
		}
		from := len(s.buf)
		s.encodeWithJSON(n, at)
		if !s.gaveUp {
			n.kept.keep(number, s.buf[from:])
		}
	case opFallback:
		s.encodeWithJSON(n, at)
	default:
		s.gaveUp = true
	}
}

func appendInteger(dst []byte, kind op, at unsafe.Pointer) []byte {
	switch kind {
	case opInt8:
		return strconv.AppendInt(dst, int64(*(*int8)(at)), 10)
	case opInt16:
		return strconv.AppendInt(dst, int64(*(*int16)(at)), 10)
	case opInt32:
		return strconv.AppendInt(dst, int64(*(*int32)(at)), 10)
	case opInt64:
		return strconv.AppendInt(dst, *(*int64)(at), 10)
	case opUint8:
		return strconv.AppendUint(dst, uint64(*(*uint8)(at)), 10)
	case opUint16:
		return strconv.AppendUint(dst, uint64(*(*uint16)(at)), 10)
	case opUint32:
		return strconv.AppendUint(dst, uint64(*(*uint32)(at)), 10)
	default:
		return strconv.AppendUint(dst, *(*uint64)(at), 10)
	}
}

// readInteger returns the bits of an integer of the given size, so two
// numbers of one type never give the same result.
func readInteger(size uintptr, at unsafe.Pointer) uint64 {
	switch size {
	case 1:
		return uint64(*(*uint8)(at))
	case 2:
		return uint64(*(*uint16)(at))
	case 4:
		return uint64(*(*uint32)(at))
	default:
		return *(*uint64)(at)
	}
}

func (s *state) encodeElements(n *node, first unsafe.Pointer, count int) {
	s.buf = append(s.buf, '[')
	for index := range count {
		if index > 0 {
			s.buf = append(s.buf, ',')
		}
		s.encode(n.elem, unsafe.Add(first, uintptr(index)*n.elem.size))
		if s.gaveUp {
			return
		}
		if len(s.buf) >= s.flushAt {
			s.flush()
		}
	}
	s.buf = append(s.buf, ']')
}

func (s *state) encodeStruct(n *node, at unsafe.Pointer) {
	wrote := false
	for index := range n.fields {
		field := &n.fields[index]
		fieldAt := unsafe.Add(at, field.offset)
		if field.omit != omitNever && field.isEmpty(fieldAt) {
			continue
		}
		if wrote {
			s.buf = append(s.buf, field.next...)
		} else {
			s.buf = append(s.buf, field.open...)
			wrote = true
		}
		s.encode(field.node, fieldAt)
		if s.gaveUp {
			return
		}
		if len(s.buf) >= s.flushAt {
			s.flush()
		}
	}
	if !wrote {
		s.buf = append(s.buf, '{')
	}
	s.buf = append(s.buf, '}')
}

func (f *field) isEmpty(at unsafe.Pointer) bool {
	switch f.omit {
	case omitAlways:
		return true
	case omitZero1:
		return *(*uint8)(at) == 0
	case omitZero2:
		return *(*uint16)(at) == 0
	case omitZero4:
		return *(*uint32)(at) == 0
	case omitZero8:
		return *(*uint64)(at) == 0
	case omitZeroFloat32:
		return *(*float32)(at) == 0
	case omitZeroFloat64:
		return *(*float64)(at) == 0
	case omitNoLength:
		return *(*int)(unsafe.Add(at, unsafe.Sizeof(uintptr(0)))) == 0
	case omitEmptyMap:
		return reflect.NewAt(f.node.typ, at).Elem().Len() == 0
	case omitNil:
		return *(*unsafe.Pointer)(at) == nil
	case omitZeroStruct:
		return reflect.NewAt(f.node.typ, at).Elem().IsZero()
	}
	return false
}

// encodeMap writes the keys in the order json.Marshal does: sorted as
// strings. Each entry is written once, in the order the map gives them, and
// the entries are then moved into key order, so no text is sent to the hash
// until the map is closed.
func (s *state) encodeMap(n *node, at unsafe.Pointer) {
	if *(*unsafe.Pointer)(at) == nil {
		s.buf = append(s.buf, "null"...)
		return
	}
	if s.depth++; s.depth > maxDepth {
		s.gaveUp = true
		return
	}
	s.buf = append(s.buf, '{')
	start, mine := len(s.buf), len(s.entries)
	flushAt := s.flushAt
	s.flushAt = neverFlush

	scratch, _ := n.scratch.Get().(*mapScratch)
	if scratch == nil {
		scratch = n.newMapScratch()
	}
	walk := &scratch.walk
	walk.Reset(reflect.NewAt(n.typ, at).Elem())
	for walk.Next() {
		scratch.key.SetIterKey(walk)
		scratch.value.SetIterValue(walk)
		entry := mapEntry{from: len(s.buf)}
		if n.keyOp == opString {
			entry.key = *(*string)(scratch.keyAt)
			s.buf = appendString(s.buf, entry.key)
		} else {
			s.buf = append(s.buf, '"')
			s.buf = appendInteger(s.buf, n.keyOp, scratch.keyAt)
			entry.keyTo = len(s.buf)
			s.buf = append(s.buf, '"')
		}
		s.buf = append(s.buf, ':')
		s.encode(n.elem, scratch.valueAt)
		if s.gaveUp {
			break
		}
		s.buf = append(s.buf, ',')
		entry.end = len(s.buf)
		s.entries = append(s.entries, entry)
	}
	walk.Reset(reflect.Value{})
	scratch.key.SetZero()
	scratch.value.SetZero()
	n.scratch.Put(scratch)
	if s.gaveUp {
		return
	}

	entries := s.entries[mine:]
	s.flushAt = flushAt
	if len(entries) == 0 {
		s.buf = append(s.buf, '}')
		s.depth--
		return
	}
	if n.keyOp != opString {
		// A number key is sorted by its text, which is in the buffer; the
		// buffer does not move any more.
		for index := range entries {
			entry := &entries[index]
			digits := s.buf[entry.from+1 : entry.keyTo]
			entry.key = unsafe.String(unsafe.SliceData(digits), len(digits))
		}
	}
	inOrder := func(a, b mapEntry) int { return strings.Compare(a.key, b.key) }
	if !slices.IsSortedFunc(entries, inOrder) {
		slices.SortFunc(entries, inOrder)
		s.sorted = append(s.sorted[:0], s.buf[start:]...)
		to := start
		for _, entry := range entries {
			to += copy(s.buf[to:], s.sorted[entry.from-start:entry.end-start])
		}
	}
	// The comma after the last entry becomes the closing brace.
	s.buf[len(s.buf)-1] = '}'
	clear(entries)
	s.entries = s.entries[:mine]
	s.depth--
}

// encodeWithJSON hands the value at this place to json.Marshal. A value
// json.Marshal could take the address of is passed by pointer, so that it
// still can; so is an interface, which would otherwise be passed as the value
// it holds.
func (s *state) encodeWithJSON(n *node, at unsafe.Pointer) {
	pointer := reflect.NewAt(n.typ, at)
	var passed any
	if n.addressable || n.typ.Kind() == reflect.Interface {
		passed = pointer.Interface()
	} else {
		passed = pointer.Elem().Interface()
	}
	text, err := json.Marshal(passed)
	if err != nil {
		s.gaveUp = true
		return
	}
	s.buf = append(s.buf, text...)
}
