package physicalabi

import (
	"math"
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/semantics"
)

func memorySignatureV3ForTest() semantics.FuncSig {
	return semantics.FuncSig{
		ReturnRegionParam:   -1,
		ReturnResourceParam: -1,
	}
}

func TestDeriveLinuxX64FunctionV3FromCheckedSource(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
func worker(value: Int) -> Int uses mem:
    return value
func main() -> Int uses mem:
    return worker(7)
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	sig, ok := checked.FuncSigs["worker"]
	if !ok {
		t.Fatal("checked function signature is absent")
	}
	abi, err := DeriveLinuxX64FunctionV3(
		"worker", sig, checked.Types, nil, LinuxX64TetraFunctionV3,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !abi.UsesMemory || abi.SourceValueStartSlot != 2 || abi.PhysicalParamSlots != 3 ||
		len(abi.ParamTokenSlots) != 0 || abi.ResultValueSlots != 1 {
		t.Fatalf("checked memory function lost its binding: %#v", abi)
	}
}

func TestDeriveLinuxX64FunctionV3BindingComesOnlyFromNormalizedEffect(t *testing.T) {
	for _, tc := range []struct {
		name    string
		effects []string
		memory  bool
	}{
		{"empty", nil, false},
		{"alloc is not mem", []string{"alloc"}, false},
		{"mem", []string{"mem"}, true},
		{"other effects", []string{"io", "mem", "actors"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sig := memorySignatureV3ForTest()
			sig.Effects = tc.effects
			sig.Public = true // Public Tetra visibility does not imply an FFI export.
			abi, err := DeriveLinuxX64FunctionV3("plain", sig, nil, nil, LinuxX64TetraFunctionV3)
			if err != nil {
				t.Fatal(err)
			}
			wantSlots := 0
			if tc.memory {
				wantSlots = 2
			}
			if abi == nil || abi.UsesMemory != tc.memory ||
				(abi.MemoryBinding != nil) != tc.memory || abi.PhysicalParamSlots != wantSlots {
				t.Fatalf("effect-derived ABI = %#v", abi)
			}
			if err := callabi.ValidateLinuxX64CallABIV3(*abi); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestDeriveLinuxX64FunctionV3RejectsInvalidEffectsAndFFIBindings(t *testing.T) {
	for _, effects := range [][]string{{"uses mem"}, {"MEM"}, {"mem", "mem"}} {
		sig := memorySignatureV3ForTest()
		sig.Effects = effects
		if _, err := DeriveLinuxX64FunctionV3(
			"bad_effect", sig, nil, nil, LinuxX64TetraFunctionV3,
		); err == nil {
			t.Fatalf("accepted noncanonical effects %q", effects)
		}
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3, LinuxX64FFIExportV3,
	} {
		sig := memorySignatureV3ForTest()
		sig.Effects = []string{"mem"}
		if _, err := DeriveLinuxX64FunctionV3("ffi", sig, nil, nil, linkage); err == nil ||
			!strings.Contains(err.Error(), "FFI uses mem is forbidden") {
			t.Fatalf("linkage %q: error = %v", linkage, err)
		}
		sig.Effects = nil
		if _, err := DeriveLinuxX64FunctionV3("ffi", sig, nil, nil, linkage); err != nil {
			t.Fatalf("non-memory FFI %q: %v", linkage, err)
		}
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{"", "unknown"} {
		if _, err := DeriveLinuxX64FunctionV3(
			"unknown", memorySignatureV3ForTest(), nil, nil, linkage,
		); err == nil {
			t.Fatalf("accepted unspecified linkage %q", linkage)
		}
	}
}

func TestDeriveLinuxX64FunctionV3RejectsOpaqueRawOwnersAtFFIBoundary(t *testing.T) {
	parsed, err := frontend.Parse([]byte("func main() -> Int:\n    return 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	types := make(map[string]*semantics.TypeInfo, len(checked.Types)+1)
	for name, info := range checked.Types {
		types[name] = info
	}
	types["OwnerBox"] = &semantics.TypeInfo{
		Kind:      semantics.TypeStruct,
		SlotCount: 5,
		Fields: []semantics.FieldInfo{{
			Name: "owner", TypeName: "raw.Allocation",
		}},
	}

	cases := []struct {
		name string
		sig  semantics.FuncSig
	}{
		{
			name: "direct parameter",
			sig: semantics.FuncSig{
				ParamTypes: []string{"raw.Allocation"}, ParamSlots: 5,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "nested parameter",
			sig: semantics.FuncSig{
				ParamTypes: []string{"OwnerBox"}, ParamSlots: 5,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "direct result",
			sig: semantics.FuncSig{
				ReturnType: "raw.Allocator", ReturnSlots: 2,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "rejected owner result",
			sig: semantics.FuncSig{
				ReturnType: "raw.FreeResult", ReturnSlots: 7,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "throw result",
			sig: semantics.FuncSig{
				ThrowsType:        "raw.FreeResult",
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3, LinuxX64FFIExportV3,
	} {
		for _, tc := range cases {
			t.Run(string(linkage)+"/"+tc.name, func(t *testing.T) {
				if _, err := DeriveLinuxX64FunctionV3(
					"ffi", tc.sig, types, nil, linkage,
				); err == nil || !strings.Contains(err.Error(), "opaque raw memory owner") {
					t.Fatalf("FFI accepted raw owner: %v", err)
				}
			})
		}
	}
	for _, tc := range cases {
		t.Run("Tetra raw owner/"+tc.name, func(t *testing.T) {
			if _, err := DeriveLinuxX64FunctionV3(
				"local", tc.sig, types, nil, LinuxX64TetraFunctionV3,
			); err != nil {
				t.Fatalf("Tetra raw owner rejected: %v", err)
			}
		})
	}

	for _, tc := range []struct {
		name string
		sig  semantics.FuncSig
	}{
		{
			name: "layout parameter",
			sig: semantics.FuncSig{
				ParamTypes: []string{"raw.Layout"}, ParamSlots: 2,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "allocation error",
			sig: semantics.FuncSig{
				ThrowsType:        "raw.AllocateError",
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
	} {
		t.Run("ordinary FFI/"+tc.name, func(t *testing.T) {
			if _, err := DeriveLinuxX64FunctionV3(
				"ffi", tc.sig, types, nil, LinuxX64FFIImportV3,
			); err != nil {
				t.Fatalf("ordinary FFI rejected: %v", err)
			}
		})
		t.Run("Tetra/"+tc.name, func(t *testing.T) {
			if _, err := DeriveLinuxX64FunctionV3(
				"local", tc.sig, types, nil, LinuxX64TetraFunctionV3,
			); err != nil {
				t.Fatalf("Tetra raw value rejected: %v", err)
			}
		})
	}
}

func TestDeriveLinuxX64FunctionV3OrdersSRetBindingValuesAndAllTokenSites(t *testing.T) {
	release, err := releasederive.DeriveReleaseDescriptorV1(releasederive.OwnershipTree{
		Kind:             releasederive.NodeOwnedAllocation,
		ShapeKey:         "[]u8.v1",
		EarlyReleaseSafe: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ref := release.Root
	sig := memorySignatureV3ForTest()
	sig.ParamTypes = []string{"[]u8", "[]u8", "Int"}
	sig.ParamOwnership = []string{"consume", "inout", "borrow"}
	sig.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{ref, ref, nil}
	sig.ParamSlots = 5
	sig.ReturnType = "[]u8"
	sig.ReturnOwnership = "owned"
	sig.ReturnSlots = 2
	sig.ReturnReleaseDescriptor = ref
	sig.ThrowsType = "[]u8"
	sig.ThrowReleaseDescriptor = ref
	sig.Effects = []string{"mem"}
	types := map[string]*semantics.TypeInfo{
		"[]u8": {SlotCount: 2},
		"Int":  {SlotCount: 1},
	}
	// Add enough inout values to exercise sret without changing token sites.
	sig.ParamTypes = append(sig.ParamTypes, "Wide")
	sig.ParamOwnership = append(sig.ParamOwnership, "inout")
	sig.ParamReleaseDescriptors = append(sig.ParamReleaseDescriptors, nil)
	sig.ParamSlots += 4
	types["Wide"] = &semantics.TypeInfo{SlotCount: 4}
	if _, err := DeriveLinuxX64FunctionV3(
		"relay", sig, types, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted owned signature without its descriptor pool")
	}
	abi, err := DeriveLinuxX64FunctionV3(
		"relay", sig, types, release.Pool.Descriptors, LinuxX64TetraFunctionV3,
	)
	if err != nil {
		t.Fatal(err)
	}
	if abi.SRetFrame == nil || abi.SRetFrame.HiddenParamSlot != 0 ||
		abi.MemoryBinding.DomainHandleSlot != 1 || abi.MemoryBinding.AllocatorAuthoritySlot != 2 ||
		abi.SourceValueStartSlot != 3 || abi.PhysicalParamSlots != 14 {
		t.Fatalf("input order = %#v", abi)
	}
	if len(abi.ParamTokenSlots) != 2 || abi.ParamTokenSlots[0].Slot != 12 ||
		abi.ParamTokenSlots[1].Slot != 13 {
		t.Fatalf("input owner token order = %#v", abi.ParamTokenSlots)
	}
	counts := map[callabi.OwnerTokenLaneSiteV1]int{}
	for _, lane := range abi.OwnerTokens.Lanes {
		counts[lane.Site]++
	}
	for _, site := range []callabi.OwnerTokenLaneSiteV1{
		callabi.OwnerTokenLaneSiteParamV1, callabi.OwnerTokenLaneSiteInoutV1,
		callabi.OwnerTokenLaneSiteResultV1, callabi.OwnerTokenLaneSiteErrorV1,
	} {
		if counts[site] != 1 {
			t.Fatalf("missing or duplicated %q token: %#v", site, counts)
		}
	}
	if err := callabi.ValidateLinuxX64CallABIV3(*abi); err != nil {
		t.Fatal(err)
	}
}

func TestDeriveLinuxX64FunctionV3RejectsUnresolvedAndUnboundedLayouts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		info   *semantics.TypeInfo
		cached int
	}{
		{"missing", nil, 1},
		{"negative", &semantics.TypeInfo{SlotCount: -1}, -1},
		{"overflow", &semantics.TypeInfo{SlotCount: math.MaxInt}, math.MaxInt},
		{"hidden pair exceeds limit", &semantics.TypeInfo{SlotCount: 65535}, 65535},
		{"inconsistent cached slots", &semantics.TypeInfo{SlotCount: 1}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sig := memorySignatureV3ForTest()
			sig.ParamTypes = []string{"Value"}
			sig.ParamSlots = tc.cached
			sig.Effects = []string{"mem"}
			if _, err := DeriveLinuxX64FunctionV3(
				"bad_layout", sig, map[string]*semantics.TypeInfo{"Value": tc.info},
				nil, LinuxX64TetraFunctionV3,
			); err == nil {
				t.Fatal("accepted invalid value layout")
			}
		})
	}
	sig := memorySignatureV3ForTest()
	sig.ThrowsType = "MissingError"
	if _, err := DeriveLinuxX64FunctionV3(
		"bad_error", sig, nil, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted unresolved error layout")
	}
}

func TestDeriveLinuxX64FunctionV3MemoryIntrinsicPhysicalWidths(t *testing.T) {
	parsed, err := frontend.Parse([]byte("func main() -> Int:\n    return 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                     string
		params, result, physical int
		memory                   bool
	}{
		{"core.memrt_allocator", 1, 2, 3, true},
		{"core.allocate_raw", 5, 5, 7, true},
		{"core.borrow_raw", 5, 1, 5, false},
		{"core.free_raw", 6, 6, 8, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sig, ok := checked.FuncSigs[tc.name]
			if !ok {
				t.Fatal("checked prelude signature is absent")
			}
			abi, err := DeriveLinuxX64FunctionV3(
				tc.name, sig, checked.Types, nil, LinuxX64TetraFunctionV3,
			)
			if err != nil {
				t.Fatal(err)
			}
			if abi.ParamValueSlots != tc.params || abi.ResultValueSlots != tc.result ||
				abi.PhysicalParamSlots != tc.physical || abi.UsesMemory != tc.memory {
				t.Fatalf("intrinsic physical width = %#v", abi)
			}
		})
	}
	free := checked.FuncSigs["core.free_raw"]
	if free.ReturnSlots != 7 {
		t.Fatal("physical packing changed the semantic pattern layout")
	}
	sig := memorySignatureV3ForTest()
	sig.ParamTypes = []string{"raw.FreeResult"}
	sig.ParamOwnership = []string{"inout"}
	sig.ParamSlots = 7
	abi, err := DeriveLinuxX64FunctionV3(
		"local", sig, checked.Types, nil, LinuxX64TetraFunctionV3,
	)
	if err != nil || abi.ParamValueSlots != 6 || abi.InoutValueSlots != 6 {
		t.Fatalf("packed inout width = %#v, %v", abi, err)
	}
	info := checked.Types["raw.FreeResult"]
	info.MemoryRawPhysicalSlots = 7
	if _, err := DeriveLinuxX64FunctionV3(
		"bad", sig, checked.Types, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted source width as the frozen physical width")
	}
	info.MemoryRawPhysicalSlots = 0
	info.MemoryRawKind = ""
	if _, err := DeriveLinuxX64FunctionV3(
		"stale", sig, checked.Types, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted raw type with missing physical metadata")
	}
}

func TestDeriveLinuxX64FunctionV3RejectsUnpackedRawComposite(t *testing.T) {
	types := map[string]*semantics.TypeInfo{
		"Box": {
			Kind: semantics.TypeStruct, SlotCount: 7,
			Fields: []semantics.FieldInfo{{Name: "value", TypeName: "raw.FreeResult"}},
		},
	}
	sig := memorySignatureV3ForTest()
	sig.ParamTypes = []string{"Box"}
	sig.ParamSlots = 7
	if _, err := DeriveLinuxX64FunctionV3(
		"param", sig, types, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted a composite without its packed raw field ABI")
	}
	sig = memorySignatureV3ForTest()
	sig.ReturnType = "Box"
	sig.ReturnSlots = 7
	if _, err := DeriveLinuxX64FunctionV3(
		"result", sig, types, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted an unpacked composite result")
	}
	for _, missing := range []string{"raw.FreeResult", "Box"} {
		sig.ReturnType = missing
		if _, err := DeriveLinuxX64FunctionV3(
			"missing", sig, nil, nil, LinuxX64TetraFunctionV3,
		); err == nil {
			t.Fatalf("accepted missing result type %q", missing)
		}
	}
	types["RawSlice"] = &semantics.TypeInfo{
		Kind: semantics.TypeSlice, SlotCount: 2, ElemType: "raw.FreeResult",
	}
	sig.ReturnType = "RawSlice"
	sig.ReturnSlots = 2
	if _, err := DeriveLinuxX64FunctionV3(
		"slice", sig, types, nil, LinuxX64TetraFunctionV3,
	); err == nil {
		t.Fatal("accepted a raw slice beyond the current collection boundary")
	}
}
