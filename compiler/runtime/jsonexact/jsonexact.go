// Package jsonexact writes a value as the very bytes encoding/json.Marshal
// returns for it, several times faster and without allocating.
//
// It is for digests: a digest of a value's JSON text is stored and compared
// outside the process, so not one byte of that text may change. The package
// therefore has no options and no format of its own. Whatever json.Marshal
// would do with a value, it does, and where it cannot it asks json.Marshal:
//
//   - A type is planned once. Its bools, integers, strings, byte slices,
//     slices, arrays, pointers, maps with string or integer keys, and structs
//     with plain fields are then written straight from memory.
//   - A float, a json.Number, a value held in an interface, a type with a
//     MarshalJSON or MarshalText method, a map whose key has a MarshalText
//     method, and a struct for which json.Marshal follows longer rules (two
//     fields of one name, an embedded field that is not a plain struct, a
//     "string" option, or "omitzero" on a type other than a struct without an
//     IsZero method) are passed to json.Marshal. Report lists them.
//   - When json.Marshal would refuse the value, or the value is nested so
//     deep that it may hold itself, the whole value is passed to json.Marshal
//     and the caller gets its result and its error. A marshal method may
//     then be called a second time.
//
// The caller must not change the value during the call.
package jsonexact

import (
	"crypto/sha256"
	"encoding/json"
	"reflect"
	"slices"
	"unsafe"
)

// Append appends to dst what json.Marshal(*value) returns. When json.Marshal
// returns an error, Append returns dst as it was and that error.
func Append[T any](dst []byte, value *T) ([]byte, error) {
	if out, ok := appendAt(dst, reflect.TypeFor[T](), unsafe.Pointer(value)); ok {
		return out, nil
	}
	text, err := json.Marshal(*value)
	if err != nil {
		return dst, err
	}
	return append(dst, text...), nil
}

// AppendPointee is Append for a type known only when the program runs:
// pointer is a pointer to the value.
func AppendPointee(dst []byte, pointer reflect.Value) ([]byte, error) {
	if out, ok := appendAt(dst, pointer.Type().Elem(), pointer.UnsafePointer()); ok {
		return out, nil
	}
	text, err := json.Marshal(pointer.Elem().Interface())
	if err != nil {
		return dst, err
	}
	return append(dst, text...), nil
}

// SHA256 returns the SHA-256 digest of prefix followed by what
// json.Marshal(*value) returns, or the error json.Marshal returns.
func SHA256[T any](prefix string, value *T) ([sha256.Size]byte, error) {
	return sha256Flushing(prefix, value, flushAt)
}

// flushAt is how much text SHA256 lets wait before it hashes it. It is about
// the size of the processor's nearest cache, so the text is hashed while it
// is still there, and a buffer of this size is cheap to make again after the
// garbage collector has emptied the pool.
const flushAt = 32 << 10

func sha256Flushing[T any](prefix string, value *T, flushAt int) ([sha256.Size]byte, error) {
	if value == nil {
		panic("jsonexact: nil value")
	}
	if root := rootOf(reflect.TypeFor[T]()); root != nil {
		s := states.Get().(*state)
		sum, ok := s.digest(root, prefix, unsafe.Pointer(value), flushAt)
		s.release()
		if ok {
			return sum, nil
		}
	}
	text, err := json.Marshal(*value)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	hash := sha256.New()
	hash.Write([]byte(prefix))
	hash.Write(text)
	var sum [sha256.Size]byte
	hash.Sum(sum[:0])
	return sum, nil
}

// digest writes prefix and the value at the given place into the state's own
// buffer, hashes that text whenever flushAt bytes of it wait, and returns the
// digest of it all. It reports false when the whole value has to go to
// json.Marshal.
func (s *state) digest(
	root *node, prefix string, at unsafe.Pointer, flushAt int,
) (sum [sha256.Size]byte, ok bool) {
	if s.hash == nil {
		s.hash = sha256.New()
	} else {
		s.hash.Reset()
	}
	s.buf = append(s.hashed[:0], prefix...)
	s.flushAt = flushAt
	s.encode(root, at)
	if !s.gaveUp {
		s.hash.Write(s.buf)
		sum = [sha256.Size]byte(s.hash.Sum(s.sum[:0]))
	}
	s.hashed = s.buf[:0]
	return sum, !s.gaveUp
}

// appendAt appends the JSON text of the value of type typ at the given place.
// It reports false, and returns dst as it was, when the whole value has to go
// to json.Marshal.
func appendAt(dst []byte, typ reflect.Type, at unsafe.Pointer) ([]byte, bool) {
	if at == nil {
		panic("jsonexact: nil value")
	}
	root := rootOf(typ)
	if root == nil {
		return dst, false
	}
	s := states.Get().(*state)
	s.buf = dst
	s.encode(root, at)
	out, ok := s.buf, !s.gaveUp
	s.release()
	if !ok {
		return dst, false
	}
	return out, true
}

// Report lists the types T is built from that are not written straight from
// memory, one line for each, sorted:
//
//	json.Marshal: <type>   passed to json.Marshal every time
//	kept: <type>           named in KeepTexts
//	interface: <type>      passed to json.Marshal unless nil
//	unsupported: <type>    refused by json.Marshal
//
// A test compares it with the list it expects, so that a change to a type
// which makes writing it slow does not go unnoticed.
func Report[T any]() []string {
	return ReportOf(reflect.TypeFor[T]())
}

// ReportOf is Report for a type known only when the program runs.
func ReportOf(typ reflect.Type) []string {
	root := rootOf(typ)
	if root == nil {
		return []string{"interface: " + typ.String()}
	}
	lines := map[string]bool{}
	seen := map[*node]bool{}
	var visit func(n *node)
	visit = func(n *node) {
		if n == nil || seen[n] {
			return
		}
		seen[n] = true
		switch n.op {
		case opFallback:
			lines["json.Marshal: "+n.typ.String()] = true
		case opKept:
			lines["kept: "+n.typ.String()] = true
		case opInterface:
			lines["interface: "+n.typ.String()] = true
		case opUnsupported:
			lines["unsupported: "+n.typ.String()] = true
		}
		visit(n.elem)
		for index := range n.fields {
			visit(n.fields[index].node)
		}
	}
	visit(root)
	report := make([]string, 0, len(lines))
	for line := range lines {
		report = append(report, line)
	}
	slices.Sort(report)
	return report
}
