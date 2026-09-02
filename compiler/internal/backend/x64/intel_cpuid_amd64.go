//go:build amd64

package x64

func nativeCPUID(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32)

func nativeXGETBV(index uint32) (eax, edx uint32)

func captureHostIntelCPUIDSnapshot() (IntelCPUIDSnapshot, error) {
	maxBasicLeaf, ebx, ecx, edx := nativeCPUID(0, 0)
	snapshot := IntelCPUIDSnapshot{
		VendorID:     cpuidVendorID(ebx, edx, ecx),
		MaxBasicLeaf: maxBasicLeaf,
	}
	if maxBasicLeaf < 1 {
		return snapshot, nil
	}
	snapshot.Leaf1EAX, _, snapshot.Leaf1ECX, snapshot.Leaf1EDX = nativeCPUID(1, 0)
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 {
		xcr0Low, xcr0High := nativeXGETBV(0)
		snapshot.XCR0 = uint64(xcr0High)<<32 | uint64(xcr0Low)
	}
	if maxBasicLeaf >= 7 {
		_, snapshot.Leaf7EBX, _, _ = nativeCPUID(7, 0)
	}
	return snapshot, nil
}
