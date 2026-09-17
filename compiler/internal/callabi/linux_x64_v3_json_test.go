package callabi

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeLinuxX64CallABIV3PreservesCompleteContract(t *testing.T) {
	for _, memory := range []bool{false, true} {
		abi, err := DeriveLinuxX64CallABIV3(memoryCallRequestV3ForTest(t, memory))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(abi)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		reordered, err := json.MarshalIndent(fields, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		for _, form := range [][]byte{raw, append(reordered, '\n')} {
			got, err := DecodeLinuxX64CallABIV3(form)
			if err != nil || !reflect.DeepEqual(got, abi) {
				t.Fatalf("decoded contract differs: %v", err)
			}
		}
	}
}

func TestDecodeLinuxX64CallABIV3RejectsAmbiguousAndStaleWire(t *testing.T) {
	abi, err := DeriveLinuxX64CallABIV3(memoryCallRequestV3ForTest(t, true))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(abi)
	if err != nil {
		t.Fatal(err)
	}
	replace := func(from, to string) []byte {
		t.Helper()
		if !bytes.Contains(raw, []byte(from)) {
			t.Fatalf("fixture lacks %q", from)
		}
		return []byte(strings.Replace(string(raw), from, to, 1))
	}
	for name, bad := range map[string][]byte{
		"v2":             replace(LinuxX64CallABISchemaV3, LinuxX64CallABISchemaV2),
		"domain only":    replace(`"allocator_authority_slot":1`, `"legacy":1`),
		"unknown root":   append([]byte(`{"unexpected":0,`), raw[1:]...),
		"unknown nested": replace(`"domain_handle_slot":0`, `"domain_handle_slot":0,"extra":0`),
		"duplicate":      replace(`"uses_memory":true`, `"uses_memory":false,"uses_memory":true`),
		"escaped duplicate": replace(`"uses_memory":true`,
			`"uses_memory":false,"uses_\u006demory":true`),
		"root case alias":   replace(`"schema":`, `"Schema":`),
		"nested case alias": replace(`"domain_handle_slot":`, `"Domain_handle_slot":`),
		"missing zero":      replace(`"throws":false,`, ``),
		"missing rule hash": replace(`"contract_sha256":"`+abi.ContractSHA256+`",`, ``),
		"null zero":         replace(`"throws":false`, `"throws":null`),
		"fraction slot":     replace(`"source_value_start_slot":2`, `"source_value_start_slot":2.0`),
		"trailing value":    append(append([]byte(nil), raw...), []byte(` {}`)...),
		"invalid utf8":      append(append([]byte(nil), raw...), 0xff),
		"null":              []byte(`null`),
	} {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeLinuxX64CallABIV3(bad)
			if err == nil || !reflect.DeepEqual(got, LinuxX64CallABIV3{}) {
				t.Fatalf("accepted malformed contract or exposed partial state: %v", err)
			}
		})
	}
}

func FuzzDecodeLinuxX64CallABIV3(f *testing.F) {
	owners, err := NewOwnerTokenABIContractV1(nil)
	if err != nil {
		f.Fatal(err)
	}
	for _, memory := range []bool{false, true} {
		abi, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
			UsesMemory: memory, OwnerTokens: owners,
		})
		if err != nil {
			f.Fatal(err)
		}
		raw, err := json.Marshal(abi)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(raw)
	}
	f.Add([]byte(`{"schema":"tetra.call-abi.linux-x64.v2"}`))
	f.Add([]byte(`{"uses_memory":false,"uses_memory":true}`))
	f.Fuzz(func(t *testing.T, raw []byte) {
		abi, err := DecodeLinuxX64CallABIV3(raw)
		if err != nil {
			if !reflect.DeepEqual(abi, LinuxX64CallABIV3{}) {
				t.Fatal("invalid wire exposed a partial contract")
			}
			return
		}
		if err := ValidateLinuxX64CallABIV3(abi); err != nil {
			t.Fatalf("decoder accepted an invalid contract: %v", err)
		}
		encoded, err := json.Marshal(abi)
		if err != nil {
			t.Fatal(err)
		}
		again, err := DecodeLinuxX64CallABIV3(encoded)
		if err != nil || !reflect.DeepEqual(abi, again) {
			t.Fatalf("accepted contract is not stable across round trip: %v", err)
		}
	})
}

func TestDecodeLinuxX64CallABIV3BoundsArraysBeforeTypedDecode(t *testing.T) {
	for _, tc := range []struct {
		field string
		limit int
	}{
		{"param_layouts", LinuxX64SourceParamLimitV2},
		{"param_token_slots", OwnerTokenLaneLimitV1},
		{"result_slots", LinuxX64PhysicalResultSlotLimitV2},
		{"owner_tokens", OwnerTokenLaneLimitV1},
	} {
		t.Run(tc.field, func(t *testing.T) {
			array := make([]any, tc.limit)
			wire := map[string]any{}
			set := func(value []any) {
				if tc.field == "owner_tokens" {
					wire[tc.field] = map[string]any{"lanes": value}
				} else {
					wire[tc.field] = value
				}
			}
			set(array)
			if err := validateLinuxX64CallABIWireArraysV3(wire); err != nil {
				t.Fatalf("array at limit rejected: %v", err)
			}
			set(append(array, nil))
			if err := validateLinuxX64CallABIWireArraysV3(wire); err == nil {
				t.Fatal("array above limit passed preflight")
			}
			raw, err := json.Marshal(wire)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := DecodeLinuxX64CallABIV3(raw); err == nil ||
				!strings.Contains(err.Error(), "limit") {
				t.Fatalf("oversized array reached typed contract validation: %v", err)
			}
		})
	}
}
