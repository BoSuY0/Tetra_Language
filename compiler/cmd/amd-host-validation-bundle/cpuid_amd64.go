//go:build amd64

package main

import (
	"encoding/binary"
	"strings"
)

func nativeCPUID(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32)

func nativeXGETBV(index uint32) (eax, edx uint32)

func captureNativeSnapshot() (AMDSnapshot, error) {
	maxBasic, ebx, ecx, edx := nativeCPUID(0, 0)
	maxExtended, _, _, _ := nativeCPUID(0x80000000, 0)
	snapshot := AMDSnapshot{
		VendorID:        registerText(ebx, edx, ecx),
		MaxBasicLeaf:    maxBasic,
		MaxExtendedLeaf: maxExtended,
	}
	if maxBasic >= 1 {
		snapshot.Leaf1EAX, _, snapshot.Leaf1ECX, snapshot.Leaf1EDX = nativeCPUID(1, 0)
	}
	if maxBasic >= 7 {
		_, snapshot.Leaf7EBX, snapshot.Leaf7ECX, snapshot.Leaf7EDX = nativeCPUID(7, 0)
	}
	if maxExtended >= 0x80000001 {
		_, _, snapshot.Extended1ECX, snapshot.Extended1EDX = nativeCPUID(0x80000001, 0)
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 {
		xcr0Low, xcr0High := nativeXGETBV(0)
		snapshot.XCR0 = uint64(xcr0High)<<32 | uint64(xcr0Low)
	}
	if maxExtended >= 0x80000004 {
		var brand [48]byte
		for index, leaf := range []uint32{0x80000002, 0x80000003, 0x80000004} {
			a, b, c, d := nativeCPUID(leaf, 0)
			offset := index * 16
			binary.LittleEndian.PutUint32(brand[offset:offset+4], a)
			binary.LittleEndian.PutUint32(brand[offset+4:offset+8], b)
			binary.LittleEndian.PutUint32(brand[offset+8:offset+12], c)
			binary.LittleEndian.PutUint32(brand[offset+12:offset+16], d)
		}
		snapshot.BrandString = strings.TrimSpace(strings.TrimRight(string(brand[:]), "\x00"))
	}
	return snapshot, nil
}

func registerText(registers ...uint32) string {
	raw := make([]byte, len(registers)*4)
	for index, register := range registers {
		binary.LittleEndian.PutUint32(raw[index*4:index*4+4], register)
	}
	return strings.TrimRight(string(raw), "\x00")
}
