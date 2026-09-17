package callabi

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func memoryCallRequestV3ForTest(t *testing.T, usesMemory bool) LinuxX64CallABIRequestV3 {
	t.Helper()
	owners, err := NewOwnerTokenABIContractV1([]OwnerTokenLaneV1{
		{Site: OwnerTokenLaneSiteParamV1, ParamIndex: 0, Kind: OwnerTokenLaneAuthorityV1},
		{Site: OwnerTokenLaneSiteInoutV1, ParamIndex: 1, Kind: OwnerTokenLaneAuthorityV1},
		{Site: OwnerTokenLaneSiteResultV1, ParamIndex: -1, Kind: OwnerTokenLaneAuthorityV1},
	})
	if err != nil {
		t.Fatal(err)
	}
	return LinuxX64CallABIRequestV3{
		ParamLayouts: []LinuxX64ParamLayoutV2{
			{Mode: LinuxX64ParamInputV2, InputValueSlots: 2},
			{Mode: LinuxX64ParamInoutV2, InputValueSlots: 1, InoutValueSlots: 1},
		},
		ParamValueSlots: 3, ResultValueSlots: 2, InoutValueSlots: 1,
		UsesMemory: usesMemory, OwnerTokens: owners,
	}
}

func TestLinuxX64CallABIV3MemoryBindingOrder(t *testing.T) {
	for _, sret := range []bool{false, true} {
		for _, usesMemory := range []bool{false, true} {
			t.Run(fmt.Sprintf("sret=%t/mem=%t", sret, usesMemory), func(t *testing.T) {
				request := memoryCallRequestV3ForTest(t, usesMemory)
				if sret {
					request.ResultValueSlots = 11
				}
				abi, err := DeriveLinuxX64CallABIV3(request)
				if err != nil {
					t.Fatal(err)
				}
				start := 0
				if sret {
					start = 1
					if abi.SRetFrame == nil || abi.SRetFrame.HiddenParamSlot != 0 ||
						abi.Transport != LinuxX64ReturnSRetFrameV2 {
						t.Fatal("sret is not the first logical slot")
					}
				} else if abi.SRetFrame != nil || abi.Transport != LinuxX64ReturnRegistersV2 {
					t.Fatal("unexpected hidden sret slot")
				}
				if usesMemory {
					want := &LinuxX64MemoryBindingSlotsV3{start, start + 1}
					if !reflect.DeepEqual(abi.MemoryBinding, want) {
						t.Fatalf("binding = %+v, want %+v", abi.MemoryBinding, want)
					}
					start += 2
				} else if abi.MemoryBinding != nil {
					t.Fatal("function without uses mem received a binding")
				}
				if abi.SourceValueStartSlot != start || abi.SourceParamCount != 2 ||
					abi.ParamValueSlots != 3 || abi.PhysicalParamSlots != start+3+2 {
					t.Fatalf("wrong logical input layout: %+v", abi)
				}
				for i, token := range abi.ParamTokenSlots {
					if token.Slot != start+3+i || token.Lane.ParamIndex != i {
						t.Fatalf("owner token %d moved into source or hidden slots: %+v", i, token)
					}
				}
				if err := ValidateLinuxX64CallABIV3(abi); err != nil {
					t.Fatal(err)
				}
				raw, err := json.Marshal(abi)
				if err != nil {
					t.Fatal(err)
				}
				var decoded LinuxX64CallABIV3
				if err := json.Unmarshal(raw, &decoded); err != nil {
					t.Fatal(err)
				}
				if err := ValidateLinuxX64CallABIV3(decoded); err != nil {
					t.Fatalf("JSON round trip lost the complete binding: %v", err)
				}
			})
		}
	}
}

func TestLinuxX64CallABIV3RejectsStaleAndNoncanonicalBindings(t *testing.T) {
	mutations := map[string]func(*LinuxX64CallABIV3){
		"stale rules":  func(a *LinuxX64CallABIV3) { a.ContractSHA256 = strings.Repeat("0", 64) },
		"v2 schema":    func(a *LinuxX64CallABIV3) { a.Schema = LinuxX64CallABISchemaV2 },
		"missing pair": func(a *LinuxX64CallABIV3) { a.MemoryBinding = nil },
		"domain only":  func(a *LinuxX64CallABIV3) { a.MemoryBinding.AllocatorAuthoritySlot = -1 },
		"same slot":    func(a *LinuxX64CallABIV3) { a.MemoryBinding.AllocatorAuthoritySlot = 0 },
		"swapped pair": func(a *LinuxX64CallABIV3) {
			a.MemoryBinding = &LinuxX64MemoryBindingSlotsV3{1, 0}
		},
		"source overlap":  func(a *LinuxX64CallABIV3) { a.SourceValueStartSlot = 1 },
		"token overlap":   func(a *LinuxX64CallABIV3) { a.ParamTokenSlots[0].Slot = 1 },
		"missing effect":  func(a *LinuxX64CallABIV3) { a.UsesMemory = false },
		"parameter count": func(a *LinuxX64CallABIV3) { a.PhysicalParamSlots-- },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			abi, err := DeriveLinuxX64CallABIV3(memoryCallRequestV3ForTest(t, true))
			if err != nil {
				t.Fatal(err)
			}
			mutate(&abi)
			// A self-consistent hash cannot make a malformed layout canonical.
			abi.Digest, err = linuxX64CallABIDigestV3(abi)
			if err != nil {
				t.Fatal(err)
			}
			if ValidateLinuxX64CallABIV3(abi) == nil {
				t.Fatal("accepted stale or noncanonical memory ABI")
			}
		})
	}
}

func TestLinuxX64CallABIV3BindsFrozenHiddenCallRules(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		"..", "..", "..", "docs", "architecture", "memory_language_api_v1.md",
	))
	if err != nil {
		t.Fatal(err)
	}
	opener := "```text\nschema=" + LinuxX64CallABISchemaV3 + "\n"
	if strings.Count(string(raw), opener) != 1 {
		t.Fatal("expected one frozen CallABI v3 preimage")
	}
	_, after, _ := strings.Cut(string(raw), opener)
	tail, _, ok := strings.Cut(after, "```\n")
	if !ok {
		t.Fatal("unterminated frozen CallABI v3 preimage")
	}
	preimage := "schema=" + LinuxX64CallABISchemaV3 + "\n" + tail
	want := fmt.Sprintf("%x", sha256.Sum256([]byte(preimage)))
	if want != LinuxX64CallABIContractSHA256V3 {
		t.Fatalf("frozen CallABI rules digest = %s", want)
	}
	abi, err := DeriveLinuxX64CallABIV3(memoryCallRequestV3ForTest(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if abi.ContractSHA256 != want {
		t.Fatal("function contract omitted the frozen hidden-call rules")
	}
	before := abi.Digest
	abi.ContractSHA256 = strings.Repeat("0", 64)
	afterDigest, err := linuxX64CallABIDigestV3(abi)
	if err != nil {
		t.Fatal(err)
	}
	if before == afterDigest {
		t.Fatal("function digest does not bind the hidden-call rules")
	}
}

func TestLinuxX64CallABIV3DigestIncludesMemoryEffect(t *testing.T) {
	plain, err := DeriveLinuxX64CallABIV3(memoryCallRequestV3ForTest(t, false))
	if err != nil {
		t.Fatal(err)
	}
	memory, err := DeriveLinuxX64CallABIV3(memoryCallRequestV3ForTest(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if memory.Digest == plain.Digest || !reflect.DeepEqual(memory.ResultSlots, plain.ResultSlots) {
		t.Fatal("memory effect was omitted from the digest or changed return transport")
	}
	memory.Digest = plain.Digest
	if ValidateLinuxX64CallABIV3(memory) == nil {
		t.Fatal("accepted a no-memory digest for a memory function")
	}
}

func TestLinuxX64CallABIV3CountsBindingAgainstLimits(t *testing.T) {
	owners, err := NewOwnerTokenABIContractV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		params, results int
		memory, valid   bool
	}{
		{65536, 0, false, true},
		{65534, 0, true, true},
		{65535, 0, true, false},
		{65534, 1, true, false},
		{65522, 11, true, true},
		{65523, 11, true, false},
		{-1, 0, true, false},
		{math.MaxInt, 0, true, false},
	} {
		t.Run(fmt.Sprint(test), func(t *testing.T) {
			_, err := DeriveLinuxX64CallABIV3(LinuxX64CallABIRequestV3{
				ParamLayouts: []LinuxX64ParamLayoutV2{{
					Mode: LinuxX64ParamInputV2, InputValueSlots: test.params,
				}},
				ParamValueSlots: test.params, ResultValueSlots: test.results,
				UsesMemory: test.memory, OwnerTokens: owners,
			})
			if (err == nil) != test.valid {
				t.Fatalf("valid = %t, error = %v", test.valid, err)
			}
		})
	}
}

func TestLinuxX64CallABIV3DoesNotAliasRequest(t *testing.T) {
	request := memoryCallRequestV3ForTest(t, true)
	abi, err := DeriveLinuxX64CallABIV3(request)
	if err != nil {
		t.Fatal(err)
	}
	request.ParamLayouts[0].InputValueSlots++
	request.OwnerTokens.Lanes[0].ParamIndex++
	if err := ValidateLinuxX64CallABIV3(abi); err != nil {
		t.Fatalf("request mutation changed the derived ABI: %v", err)
	}
}
