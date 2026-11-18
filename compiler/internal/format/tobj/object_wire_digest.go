package tobj

import (
	"crypto/sha256"
	"hash"
	"io"
)

// objectWireOutput receives the wire image of an object piece by piece. Len
// reports how many bytes it has received.
type objectWireOutput interface {
	io.Writer
	Len() int
}

// objectWireImage is an output that keeps the image. writeObject tells it the
// size of the image before the first byte, so it stores the image once.
type objectWireImage interface {
	objectWireOutput
	Grow(n int)
}

// objectWireDigest hashes the image and keeps none of it.
type objectWireDigest struct {
	hash hash.Hash
	size int
}

func (digest *objectWireDigest) Write(piece []byte) (int, error) {
	digest.size += len(piece)
	return digest.hash.Write(piece)
}

func (digest *objectWireDigest) Len() int {
	return digest.size
}

// objectWireLength counts the bytes of the image and keeps none of it.
type objectWireLength int

func (length *objectWireLength) Write(piece []byte) (int, error) {
	*length += objectWireLength(len(piece))
	return len(piece), nil
}

func (length *objectWireLength) Len() int {
	return int(*length)
}

// ObjectWireSHA256 returns the SHA-256 of the image MarshalObject returns for
// obj, or the error MarshalObject returns. It hashes the image while writing it
// and never holds it, so megabytes of section data are read once and not
// copied.
func ObjectWireSHA256(obj *Object) ([sha256.Size]byte, error) {
	digest := objectWireDigest{hash: sha256.New()}
	if err := writeObject(&digest, obj); err != nil {
		return [sha256.Size]byte{}, err
	}
	var sum [sha256.Size]byte
	digest.hash.Sum(sum[:0])
	return sum, nil
}

// ValidateObject returns the error MarshalObject returns for obj. It runs the
// same writer and keeps no image.
func ValidateObject(obj *Object) error {
	var length objectWireLength
	return writeObject(&length, obj)
}
