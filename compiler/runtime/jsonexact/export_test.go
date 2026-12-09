package jsonexact

import (
	"crypto/sha256"
	"reflect"
	"unsafe"
)

// FlushAt is how much text SHA256 lets wait before it hashes it.
const FlushAt = flushAt

// SHA256Flushing is SHA256 with a limit of the test's choice on the text that
// waits to be hashed.
func SHA256Flushing[T any](prefix string, value *T, flushAt int) ([sha256.Size]byte, error) {
	return sha256Flushing(prefix, value, flushAt)
}

// WaitingRoom hashes value with a state of its own and returns how long the
// buffer of that state has become: the longest text that waited to be hashed.
func WaitingRoom[T any](value *T, flushAt int) int {
	s := &state{flushAt: neverFlush}
	root := rootOf(reflect.TypeFor[T]())
	if _, ok := s.digest(root, "", unsafe.Pointer(value), flushAt); !ok {
		panic("jsonexact: value is not written here")
	}
	return cap(s.hashed)
}
