//go:build linux && amd64

package testkit

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

// authenticGlobalNativeRootV7 returns a process root that carries the current
// provider and layout digests and no counts.
func authenticGlobalNativeRootV7() []byte {
	data := make([]byte, 16_384)
	binary.LittleEndian.PutUint32(data[:4], 2)
	binary.LittleEndian.PutUint32(data[4:8], 16_384)
	binary.LittleEndian.PutUint64(data[16:24], 1)
	binary.LittleEndian.PutUint64(data[120:128], 1)
	provider := runtimeabi.MemoryRuntimeV2FullProviderDigest()
	copy(data[24:56], provider[:])
	layout := runtimeabi.MemoryRuntimeProcessRootLayoutDigest()
	copy(data[11864:11896], layout[:])
	return data
}

func TestGlobalOwnedNativeRootAuthenticationV7(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func([]byte)
		want   bool
	}{
		{"current_root", func([]byte) {}, true},
		{"wrong_version", func(b []byte) { b[0] = 1 }, false},
		{"wrong_extent", func(b []byte) { b[4] = 1 }, false},
		{"absent_handle", func(b []byte) { b[16] = 0 }, false},
		{"absent_generation", func(b []byte) { b[120] = 0 }, false},
		{"wrong_provider", func(b []byte) { b[24] ^= 1 }, false},
		{"wrong_layout", func(b []byte) { b[11864] ^= 1 }, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			data := authenticGlobalNativeRootV7()
			row.change(data)
			if got := globalNativeRootAuthenticatedV7(data); got != row.want {
				t.Fatalf("authenticated=%t, want %t", got, row.want)
			}
		})
	}
}
