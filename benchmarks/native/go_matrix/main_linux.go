// Matrix peer for the Linux native benchmark. Match the work and stop protocol in main.c.
package main

import (
	"encoding/binary"
	"io"
	"os"
	"syscall"
)

const side = 96
const cells = side * side

func next(state *uint32) uint32 {
	*state = *state*1664525 + 1013904223
	return (*state >> 16) & 127
}

func matrix(repeats, state uint32) uint64 {
	var a, b, c [cells]uint32
	for i := range a {
		a[i] = next(&state)
		b[i] = next(&state)
	}
	var digest uint64
	for round := uint32(0); round < repeats; round++ {
		a[round&63] = uint32(digest^uint64(round)) & 127
		for row := 0; row < cells; row += side {
			for col := 0; col < cells; col += side {
				var sum uint32
				for k := 0; k < side; k++ {
					sum += a[row+k] * b[col+k]
				}
				c[row+col/side] = sum
			}
		}
		for i := range c {
			digest += uint64(c[i]) * uint64(i+1)
		}
	}
	return digest
}

func main() {
	var header [13]byte
	if _, err := io.ReadFull(os.Stdin, header[:]); err != nil || header[0] != 1 {
		os.Exit(2)
	}
	repeats := binary.LittleEndian.Uint32(header[1:5])
	seed := binary.LittleEndian.Uint32(header[5:9])
	var out [8]byte
	binary.LittleEndian.PutUint64(out[:], matrix(repeats, seed))
	if _, err := os.Stdout.Write(out[:]); err != nil {
		os.Exit(2)
	}
	if syscall.Kill(os.Getpid(), syscall.SIGSTOP) != nil {
		os.Exit(2)
	}
}
