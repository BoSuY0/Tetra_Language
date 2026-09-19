package main

import "fmt"

const (
	cpuidLeaf1SSE41       uint32 = 1 << 19
	cpuidLeaf1XSAVE       uint32 = 1 << 26
	cpuidLeaf1OSXSAVE     uint32 = 1 << 27
	cpuidLeaf1AVX         uint32 = 1 << 28
	cpuidLeaf1Hypervisor  uint32 = 1 << 31
	cpuidLeaf1SSE2        uint32 = 1 << 26
	cpuidLeaf7AVX2        uint32 = 1 << 5
	cpuidLeaf7AVX512F     uint32 = 1 << 16
	cpuidExtendedLongMode uint32 = 1 << 29
	xcr0X87State          uint64 = 1 << 0
	xcr0XMMState          uint64 = 1 << 1
	xcr0YMMState          uint64 = 1 << 2
	xcr0OpmaskState       uint64 = 1 << 5
	xcr0ZMMHi256State     uint64 = 1 << 6
	xcr0Hi16ZMMState      uint64 = 1 << 7
	xcr0AVXState                 = xcr0X87State | xcr0XMMState | xcr0YMMState
	xcr0AVX512State              = xcr0AVXState | xcr0OpmaskState |
		xcr0ZMMHi256State | xcr0Hi16ZMMState
)

func validateAMDSnapshot(snapshot AMDSnapshot) (AMDHostDerived, error) {
	if snapshot.VendorID != amdVendorID {
		return AMDHostDerived{}, fmt.Errorf(
			"AMD validation requires CPUID vendor %q, got %q",
			amdVendorID,
			snapshot.VendorID,
		)
	}
	if snapshot.MaxBasicLeaf < 1 {
		return AMDHostDerived{}, fmt.Errorf("CPUID leaf 1 is unavailable")
	}
	if snapshot.MaxExtendedLeaf < 0x80000001 {
		return AMDHostDerived{}, fmt.Errorf("extended CPUID leaf 0x80000001 is unavailable")
	}
	if snapshot.MaxBasicLeaf < 7 &&
		(snapshot.Leaf7EBX != 0 || snapshot.Leaf7ECX != 0 || snapshot.Leaf7EDX != 0) {
		return AMDHostDerived{}, fmt.Errorf("CPUID leaf 7 evidence is present but unavailable")
	}
	if snapshot.Leaf1EDX&cpuidLeaf1SSE2 == 0 {
		return AMDHostDerived{}, fmt.Errorf("x86-64 baseline SSE2 is unavailable")
	}
	if snapshot.Extended1EDX&cpuidExtendedLongMode == 0 {
		return AMDHostDerived{}, fmt.Errorf("AMD long mode is unavailable")
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE == 0 && snapshot.XCR0 != 0 {
		return AMDHostDerived{}, fmt.Errorf("XCR0 evidence is present without OSXSAVE")
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1XSAVE == 0 {
		return AMDHostDerived{}, fmt.Errorf("OSXSAVE evidence is present without XSAVE")
	}
	if snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0 && snapshot.XCR0&xcr0X87State == 0 {
		return AMDHostDerived{}, fmt.Errorf("OSXSAVE evidence lacks mandatory x87 XCR0 state")
	}
	if snapshot.Leaf1ECX&cpuidLeaf1AVX != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1XSAVE == 0 {
		return AMDHostDerived{}, fmt.Errorf("AVX evidence is present without XSAVE")
	}
	if snapshot.Leaf7EBX&cpuidLeaf7AVX2 != 0 && snapshot.Leaf1ECX&cpuidLeaf1AVX == 0 {
		return AMDHostDerived{}, fmt.Errorf("AVX2 evidence is present without AVX")
	}
	if snapshot.Leaf7EBX&cpuidLeaf7AVX512F != 0 &&
		snapshot.Leaf1ECX&cpuidLeaf1AVX == 0 {
		return AMDHostDerived{}, fmt.Errorf("AVX-512F evidence is present without AVX")
	}
	if snapshot.XCR0&xcr0YMMState != 0 && snapshot.XCR0&xcr0XMMState == 0 {
		return AMDHostDerived{}, fmt.Errorf("XCR0 enables YMM state without XMM state")
	}
	if snapshot.XCR0&xcr0YMMState != 0 && snapshot.Leaf1ECX&cpuidLeaf1AVX == 0 {
		return AMDHostDerived{}, fmt.Errorf("XCR0 enables YMM state without AVX evidence")
	}
	avx512Only := snapshot.XCR0 & (xcr0OpmaskState | xcr0ZMMHi256State | xcr0Hi16ZMMState)
	wantAVX512Only := xcr0OpmaskState | xcr0ZMMHi256State | xcr0Hi16ZMMState
	if avx512Only != 0 && avx512Only != wantAVX512Only {
		return AMDHostDerived{}, fmt.Errorf("XCR0 has incomplete AVX-512 state")
	}
	if avx512Only != 0 && snapshot.XCR0&xcr0AVXState != xcr0AVXState {
		return AMDHostDerived{}, fmt.Errorf("XCR0 enables AVX-512 without complete AVX state")
	}
	if avx512Only != 0 && snapshot.Leaf7EBX&cpuidLeaf7AVX512F == 0 {
		return AMDHostDerived{}, fmt.Errorf("XCR0 enables AVX-512 without AVX-512F evidence")
	}

	family, model, stepping := decodeAMDSignature(snapshot.Leaf1EAX)
	derived := AMDHostDerived{
		Family:             family,
		Model:              model,
		Stepping:           stepping,
		LongMode:           true,
		SSE2:               true,
		SSE41:              snapshot.Leaf1ECX&cpuidLeaf1SSE41 != 0,
		XSAVE:              snapshot.Leaf1ECX&cpuidLeaf1XSAVE != 0,
		OSXSAVE:            snapshot.Leaf1ECX&cpuidLeaf1OSXSAVE != 0,
		HardwareAVX:        snapshot.Leaf1ECX&cpuidLeaf1AVX != 0,
		HardwareAVX2:       snapshot.MaxBasicLeaf >= 7 && snapshot.Leaf7EBX&cpuidLeaf7AVX2 != 0,
		HardwareAVX512F:    snapshot.MaxBasicLeaf >= 7 && snapshot.Leaf7EBX&cpuidLeaf7AVX512F != 0,
		HypervisorCPUIDBit: snapshot.Leaf1ECX&cpuidLeaf1Hypervisor != 0,
		TestTier:           "amd_x64_baseline",
	}
	derived.AVXStateEnabled = derived.HardwareAVX && derived.OSXSAVE &&
		snapshot.XCR0&xcr0AVXState == xcr0AVXState
	derived.AVX512StateEnabled = derived.AVXStateEnabled &&
		snapshot.XCR0&xcr0AVX512State == xcr0AVX512State
	if derived.SSE41 {
		derived.TestTier = "amd_sse4_1"
	}
	if derived.SSE41 && derived.HardwareAVX2 && derived.AVXStateEnabled {
		derived.TestTier = "amd_avx2"
	}
	if derived.TestTier == "amd_avx2" && derived.HardwareAVX512F &&
		derived.AVX512StateEnabled {
		derived.TestTier = "amd_avx512f"
	}
	return derived, nil
}

func decodeAMDSignature(signature uint32) (family, model, stepping uint32) {
	stepping = signature & 0xf
	baseModel := (signature >> 4) & 0xf
	baseFamily := (signature >> 8) & 0xf
	extendedModel := (signature >> 16) & 0xf
	extendedFamily := (signature >> 20) & 0xff
	family = baseFamily
	model = baseModel
	if baseFamily == 0xf {
		family += extendedFamily
		model += extendedModel << 4
	}
	return family, model, stepping
}
