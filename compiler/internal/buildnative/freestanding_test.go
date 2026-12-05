package buildnative

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
)

func TestFreestandingCodeGuards(t *testing.T) {
	const bits = 64
	opt := buildapi.BuildOptions{NoSSE: true, NoRedZone: true}
	cases := []struct {
		name string
		code []byte
		want string
	}{
		{"stack frame", []byte{0x50, 0x48, 0x89, 0x04, 0x24, 0x58, 0xc3}, ""},
		{"immediate", []byte{0xb8, 0x0f, 0x05, 0x66, 0x0f, 0xc3}, ""},
		{"simd", []byte{0x66, 0x0f, 0xef, 0xc0}, "--no-sse"},
		{"floating point", []byte{0xd9, 0xe8}, "--no-sse"},
		{"red zone", []byte{0x48, 0x89, 0x44, 0x24, 0xf8}, "--no-red-zone"},
		{"syscall", []byte{0x0f, 0x05}, "userland system calls"},
		{"invalid", []byte{0x0f}, "cannot verify"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateFreestandingCode(tc.code, bits, opt)
			if tc.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
