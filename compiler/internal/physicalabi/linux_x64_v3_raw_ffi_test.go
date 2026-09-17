package physicalabi

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func rawFFICallbackTypesV3(t *testing.T) map[string]*semantics.TypeInfo {
	t.Helper()
	parsed, err := frontend.Parse([]byte("func main() -> Int:\n    return 0\n"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	types := make(map[string]*semantics.TypeInfo, len(checked.Types)+2)
	for name, info := range checked.Types {
		types[name] = info
	}
	types["Int"] = &semantics.TypeInfo{Kind: semantics.TypeI32, SlotCount: 1}
	return types
}

func ffiCallbackSignatureV3(params []string, result, throws string) semantics.FuncSig {
	return semantics.FuncSig{
		ParamTypes:           []string{"Int"},
		ParamSlots:           1,
		ParamFunctionTypes:   []bool{true},
		ParamFunctionParams:  [][]string{params},
		ParamFunctionReturns: []string{result},
		ParamFunctionThrows:  []string{throws},
		ReturnRegionParam:    -1,
		ReturnResourceParam:  -1,
	}
}

func TestDeriveLinuxX64FunctionV3RejectsRawOpaqueOwnersInFFICallbacks(t *testing.T) {
	types := rawFFICallbackTypesV3(t)
	callbackRef := func(params []frontend.TypeRef, result, throws *frontend.TypeRef) frontend.TypeRef {
		return frontend.TypeRef{
			Kind: frontend.TypeRefFunction, Params: params, Return: result, Throws: throws,
		}
	}
	named := func(name string) *frontend.TypeRef {
		return &frontend.TypeRef{Kind: frontend.TypeRefNamed, Name: name}
	}

	cases := []struct {
		name  string
		sig   semantics.FuncSig
		types map[string]*semantics.TypeInfo
	}{
		{
			name: "parameter callback parameter",
			sig:  ffiCallbackSignatureV3([]string{"raw.Allocator"}, "Int", ""),
		},
		{
			name: "parameter callback result",
			sig:  ffiCallbackSignatureV3([]string{"Int"}, "raw.Allocation", ""),
		},
		{
			name: "parameter callback throws",
			sig:  ffiCallbackSignatureV3([]string{"Int"}, "Int", "raw.FreeResult"),
		},
		{
			name: "returned callback parameter",
			sig: semantics.FuncSig{
				ReturnType: "Int", ReturnSlots: 1, ReturnFunctionType: true,
				ReturnFunctionParams: []string{"raw.Allocator"}, ReturnFunctionReturn: "Int",
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "returned callback result",
			sig: semantics.FuncSig{
				ReturnType: "Int", ReturnSlots: 1, ReturnFunctionType: true,
				ReturnFunctionReturn: "raw.Allocation",
				ReturnRegionParam:    -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "returned callback throws",
			sig: semantics.FuncSig{
				ReturnType: "Int", ReturnSlots: 1, ReturnFunctionType: true,
				ReturnFunctionReturn: "Int", ReturnFunctionThrows: "raw.FreeResult",
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "function field type reference",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackBox"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackBox": {
					Kind: semantics.TypeStruct, SlotCount: 1,
					Fields: []semantics.FieldInfo{{
						FunctionTypeValue: true,
						FunctionTypeRef: callbackRef(
							[]frontend.TypeRef{{Kind: frontend.TypeRefNamed, Name: "raw.Allocator"}},
							named("Int"), nil,
						),
					}},
				},
			},
		},
		{
			name: "function field normalized result",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackBox"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackBox": {
					Kind: semantics.TypeStruct, SlotCount: 1,
					FieldMap: map[string]semantics.FieldInfo{"callback": {
						FunctionTypeValue: true, FunctionReturnType: "raw.Allocation",
					}},
				},
			},
		},
		{
			name: "function field normalized parameter",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackBox"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackBox": {
					Kind: semantics.TypeStruct, SlotCount: 1,
					Fields: []semantics.FieldInfo{{
						FunctionTypeValue:  true,
						FunctionParamTypes: []string{"raw.Allocator"},
					}},
				},
			},
		},
		{
			name: "returned callback field",
			sig: semantics.FuncSig{
				ReturnType: "Int", ReturnSlots: 1,
				ReturnFunctionFields: map[string]semantics.FunctionFieldInfo{
					"callback": {FunctionThrowsType: "raw.FreeResult"},
				},
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "enum payload callback throws",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackResult"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackResult": {
					Kind: semantics.TypeEnum, SlotCount: 1,
					EnumCases: []semantics.EnumCaseInfo{{
						PayloadFunctionTypes: []bool{true},
						PayloadFunctionRefs: []frontend.TypeRef{callbackRef(
							nil, named("Int"), named("raw.FreeResult"),
						)},
					}},
				},
			},
		},
		{
			name: "enum payload callback normalized result",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackResult"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackResult": {
					Kind: semantics.TypeEnum, SlotCount: 1,
					CaseMap: map[string]semantics.EnumCaseInfo{"callback": {
						PayloadFunctionTypes:   []bool{true},
						PayloadFunctionParams:  [][]string{{"Int"}},
						PayloadFunctionReturns: []string{"raw.Allocation"},
					}},
				},
			},
		},
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3,
		LinuxX64FFIExportV3,
	} {
		for _, tc := range cases {
			t.Run(string(linkage)+"/"+tc.name, func(t *testing.T) {
				caseTypes := types
				if tc.types != nil {
					caseTypes = make(map[string]*semantics.TypeInfo, len(types)+len(tc.types))
					for name, info := range types {
						caseTypes[name] = info
					}
					for name, info := range tc.types {
						caseTypes[name] = info
					}
				}
				if _, err := DeriveLinuxX64FunctionV3("ffi", tc.sig, caseTypes, nil, linkage); err == nil ||
					!strings.Contains(err.Error(), "opaque raw memory owner") {
					t.Fatalf("FFI accepted raw callback owner: %v", err)
				}
			})
		}
	}

	ordinary := ffiCallbackSignatureV3([]string{"Int"}, "Int", "")
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3,
		LinuxX64FFIExportV3,
	} {
		t.Run(string(linkage)+"/ordinary callback", func(t *testing.T) {
			if _, err := DeriveLinuxX64FunctionV3("ffi", ordinary, types, nil, linkage); err != nil {
				t.Fatalf("FFI rejected ordinary callback: %v", err)
			}
		})
	}
	if _, err := DeriveLinuxX64FunctionV3(
		"local", ffiCallbackSignatureV3([]string{"raw.Allocator"}, "Int", ""),
		types, nil, LinuxX64TetraFunctionV3,
	); err != nil {
		t.Fatalf("Tetra callback raw owner rejected: %v", err)
	}
}

func TestDeriveLinuxX64FunctionV3TerminatesOnCyclicFFICallbackTypeRef(t *testing.T) {
	types := rawFFICallbackTypesV3(t)
	cyclic := frontend.TypeRef{Kind: frontend.TypeRefFunction}
	cyclic.Elem = &cyclic
	types["CallbackBox"] = &semantics.TypeInfo{
		Kind: semantics.TypeStruct, SlotCount: 1,
		Fields: []semantics.FieldInfo{{
			FunctionTypeValue: true,
			FunctionTypeRef:   cyclic,
		}},
	}
	sig := semantics.FuncSig{
		ParamTypes: []string{"CallbackBox"}, ParamSlots: 1,
		ReturnRegionParam: -1, ReturnResourceParam: -1,
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3,
		LinuxX64FFIExportV3,
	} {
		t.Run(string(linkage), func(t *testing.T) {
			if _, err := DeriveLinuxX64FunctionV3("ffi", sig, types, nil, linkage); err != nil {
				t.Fatalf("FFI rejected callback type reference without raw owner: %v", err)
			}
		})
	}
}

func TestDeriveLinuxX64FunctionV3RejectsRawOpaqueOwnersInFFICallbackContracts(t *testing.T) {
	types := rawFFICallbackTypesV3(t)
	cases := []struct {
		name  string
		sig   semantics.FuncSig
		types map[string]*semantics.TypeInfo
	}{
		{
			name: "function callable contract parameter",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				CallableContract: &semantics.CallableValueContractV1{
					CallableTypeContractV1: semantics.CallableTypeContractV1{
						ParamTypes: []string{"raw.Allocator"},
					},
				},
			},
		},
		{
			name: "function callable contract capture",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				CallableContract: &semantics.CallableValueContractV1{
					Captures: []semantics.ClosureCaptureContractV1{{Type: "raw.Allocation"}},
				},
			},
		},
		{
			name: "function callable contract field",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				CallableContract: &semantics.CallableValueContractV1{
					Fields: map[string]semantics.FunctionFieldContractV1{
						"callback": {CallableTypeContractV1: semantics.CallableTypeContractV1{
							ThrowsType: "raw.FreeResult",
						}},
					},
				},
			},
		},
		{
			name: "function field callable contract",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				ReturnFunctionFields: map[string]semantics.FunctionFieldInfo{
					"callback": {CallableContract: &semantics.CallableValueContractV1{
						CallableTypeContractV1: semantics.CallableTypeContractV1{
							ReturnType: "raw.Allocation",
						},
					}},
				},
			},
		},
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3,
		LinuxX64FFIExportV3,
	} {
		for _, tc := range cases {
			t.Run(string(linkage)+"/"+tc.name, func(t *testing.T) {
				if _, err := DeriveLinuxX64FunctionV3("ffi", tc.sig, types, nil, linkage); err == nil ||
					!strings.Contains(err.Error(), "opaque raw memory owner") {
					t.Fatalf("FFI accepted raw callback contract owner: %v", err)
				}
			})
		}
	}
}

func TestDeriveLinuxX64FunctionV3RejectsMemoryEffectsInFFICallbacks(t *testing.T) {
	types := rawFFICallbackTypesV3(t)
	cases := []struct {
		name  string
		sig   semantics.FuncSig
		types map[string]*semantics.TypeInfo
	}{
		{
			name: "parameter callback",
			sig: func() semantics.FuncSig {
				sig := ffiCallbackSignatureV3([]string{"Int"}, "Int", "")
				sig.ParamFunctionEffects = [][]string{{"mem"}}
				return sig
			}(),
		},
		{
			name: "returned callback",
			sig: semantics.FuncSig{
				ReturnType: "Int", ReturnSlots: 1, ReturnFunctionType: true,
				ReturnFunctionEffects: []string{"mem"},
				ReturnRegionParam:     -1, ReturnResourceParam: -1,
			},
		},
		{
			name: "function field",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackBox"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackBox": {Kind: semantics.TypeStruct, SlotCount: 1,
					Fields: []semantics.FieldInfo{{FunctionTypeValue: true, FunctionEffects: []string{"mem"}}}},
			},
		},
		{
			name: "function field type reference",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackBox"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackBox": {Kind: semantics.TypeStruct, SlotCount: 1,
					Fields: []semantics.FieldInfo{{
						FunctionTypeValue: true,
						FunctionTypeRef: frontend.TypeRef{
							Kind: frontend.TypeRefFunction, Uses: []string{"mem"},
						},
					}}},
			},
		},
		{
			name: "enum payload callback",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackResult"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackResult": {Kind: semantics.TypeEnum, SlotCount: 1,
					EnumCases: []semantics.EnumCaseInfo{{
						PayloadFunctionTypes: []bool{true}, PayloadFunctionEffects: [][]string{{"mem"}},
					}}},
			},
		},
		{
			name: "enum payload callback type reference",
			sig: semantics.FuncSig{
				ParamTypes: []string{"CallbackResult"}, ParamSlots: 1,
				ReturnRegionParam: -1, ReturnResourceParam: -1,
			},
			types: map[string]*semantics.TypeInfo{
				"CallbackResult": {Kind: semantics.TypeEnum, SlotCount: 1,
					EnumCases: []semantics.EnumCaseInfo{{
						PayloadFunctionRefs: []frontend.TypeRef{{
							Kind: frontend.TypeRefFunction,
							Params: []frontend.TypeRef{{
								Kind: frontend.TypeRefFunction, Uses: []string{"mem"},
							}},
						}},
					}}},
			},
		},
		{
			name: "returned function field",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				ReturnFunctionFields: map[string]semantics.FunctionFieldInfo{
					"callback": {FunctionEffects: []string{"mem"}},
				},
			},
		},
		{
			name: "function callable contract",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				CallableContract: &semantics.CallableValueContractV1{
					CallableTypeContractV1: semantics.CallableTypeContractV1{Effects: []string{"mem"}},
				},
			},
		},
		{
			name: "function callable contract field",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				CallableContract: &semantics.CallableValueContractV1{
					EnumPayloadFunctions: map[string]semantics.FunctionFieldContractV1{
						"callback": {CallableTypeContractV1: semantics.CallableTypeContractV1{
							Effects: []string{"mem"},
						}},
					},
				},
			},
		},
		{
			name: "function field callable contract",
			sig: semantics.FuncSig{
				ReturnRegionParam: -1, ReturnResourceParam: -1,
				ReturnFunctionFields: map[string]semantics.FunctionFieldInfo{
					"callback": {CallableContract: &semantics.CallableValueContractV1{
						CallableTypeContractV1: semantics.CallableTypeContractV1{Effects: []string{"mem"}},
					}},
				},
			},
		},
	}
	for _, linkage := range []LinuxX64FunctionLinkageV3{
		LinuxX64FFIImportV3,
		LinuxX64FFIExportV3,
	} {
		for _, tc := range cases {
			t.Run(string(linkage)+"/"+tc.name, func(t *testing.T) {
				caseTypes := types
				if tc.types != nil {
					caseTypes = make(map[string]*semantics.TypeInfo, len(types)+len(tc.types))
					for name, info := range types {
						caseTypes[name] = info
					}
					for name, info := range tc.types {
						caseTypes[name] = info
					}
				}
				if _, err := DeriveLinuxX64FunctionV3("ffi", tc.sig, caseTypes, nil, linkage); err == nil ||
					!strings.Contains(err.Error(), "FFI callable uses mem is forbidden") {
					t.Fatalf("FFI accepted memory callback: %v", err)
				}
			})
		}
	}
}
