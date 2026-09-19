package memrt

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestMemoryRuntimeProviderProfilesUseExactRegistryOrder(t *testing.T) {
	tests := []struct {
		profile MemoryRuntimeProviderProfile
		want    []string
	}{
		{
			profile: MemoryRuntimeProviderProfileV1,
			want:    runtimeabi.RequiredMemoryBackendSymbols(),
		},
		{
			profile: MemoryRuntimeProviderProfileV2Full,
			want:    runtimeabi.RequiredMemoryRuntimeV2FullProviderSymbols(),
		},
	}
	for _, test := range tests {
		got, ok := RequiredSymbolsForProfile(test.profile)
		if !ok {
			t.Fatalf("profile %d is unavailable", test.profile)
		}
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("profile %d symbols = %#v, want %#v", test.profile, got, test.want)
		}
		if len(got) == 0 {
			t.Fatalf("profile %d has no symbols", test.profile)
		}
		got[0] = "mutated"
		again, _ := RequiredSymbolsForProfile(test.profile)
		if again[0] == "mutated" {
			t.Fatalf("profile %d leaked mutable registry state", test.profile)
		}
	}
	if _, ok := RequiredSymbolsForProfile(MemoryRuntimeProviderProfileNone); ok {
		t.Fatal("none profile unexpectedly has a symbol registry")
	}
}

func TestValidateMemoryRuntimeProviderObjectClassifiesExactProfiles(t *testing.T) {
	v1, err := BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	tests := []struct {
		name string
		obj  *tobj.Object
		want MemoryRuntimeProviderProfile
	}{
		{name: "v1", obj: v1, want: MemoryRuntimeProviderProfileV1},
		{
			name: "v2 full",
			obj:  exactV2FullProviderForSelectionTest(),
			want: MemoryRuntimeProviderProfileV2Full,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := ValidateProviderObject(test.obj)
			if err != nil {
				t.Fatalf("ValidateProviderObject: %v", err)
			}
			if got != test.want {
				t.Fatalf("provider profile = %d, want %d", got, test.want)
			}
		})
	}
}

func TestSelectProviderSelectsExactV2FullProvider(t *testing.T) {
	v2Reference := memoryRuntimeReferenceForSelectionTest(
		"linux-x64",
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)
	t.Run("missing v2 provider injects exact embedded full provider", func(t *testing.T) {
		selected, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference})
		if err != nil {
			t.Fatalf("SelectProvider: %v", err)
		}
		if len(selected) != 2 || selected[0] != v2Reference {
			t.Fatalf("selected objects = %#v, want reference plus provider", selected)
		}
		profile, err := ValidateProviderObject(selected[1])
		if err != nil || profile != MemoryRuntimeProviderProfileV2Full {
			t.Fatalf("embedded provider profile = %d, error = %v", profile, err)
		}
	})

	t.Run("embedded v1 cannot satisfy v2", func(t *testing.T) {
		v1, err := BuildLinuxX64Object()
		if err != nil {
			t.Fatalf("BuildLinuxX64Object: %v", err)
		}
		_, err = SelectProvider("linux-x64", []*tobj.Object{v2Reference, v1})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1007")
	})

	t.Run("exact external v2 full provider is reused", func(t *testing.T) {
		provider := exactV2FullProviderForSelectionTest()
		objects := []*tobj.Object{v2Reference, provider}
		selected, err := SelectProvider("linux-x64", objects)
		if err != nil {
			t.Fatalf("SelectProvider: %v", err)
		}
		if len(selected) != len(objects) || selected[1] != provider {
			t.Fatalf("selector replaced or appended to exact v2 provider")
		}
	})

	t.Run("v2 full provider also satisfies v1", func(t *testing.T) {
		provider := exactV2FullProviderForSelectionTest()
		v1Reference := memoryRuntimeReferenceForSelectionTest(
			"linux-x64",
			runtimeabi.MemoryBackendReserveSymbol,
		)
		objects := []*tobj.Object{v1Reference, provider}
		selected, err := SelectProvider("linux-x64", objects)
		if err != nil {
			t.Fatalf("SelectProvider: %v", err)
		}
		if len(selected) != len(objects) || selected[1] != provider {
			t.Fatalf("v1 reference did not reuse exact v2 full provider")
		}
	})

	t.Run("explicit v2 full provider without references is preserved", func(t *testing.T) {
		provider := exactV2FullProviderForSelectionTest()
		objects := []*tobj.Object{provider}
		selected, err := SelectProvider("linux-x64", objects)
		if err != nil {
			t.Fatalf("SelectProvider: %v", err)
		}
		if len(selected) != 1 || selected[0] != provider {
			t.Fatalf("explicit v2 provider was replaced or removed")
		}
	})
}

func TestSelectProviderRejectsInvalidProfileComposition(t *testing.T) {
	full := exactV2FullProviderForSelectionTest()
	v2Reference := memoryRuntimeReferenceForSelectionTest(
		"linux-x64",
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)

	t.Run("partial", func(t *testing.T) {
		partial := cloneProviderForSelectionTest(full)
		partial.Symbols = partial.Symbols[:len(partial.Symbols)-1]
		_, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference, partial})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1003")
	})

	t.Run("mixed", func(t *testing.T) {
		mixed := cloneProviderForSelectionTest(full)
		mixed.Symbols = mixed.Symbols[:len(runtimeabi.RequiredMemoryBackendSymbols())+1]
		_, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference, mixed})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1003")
	})

	t.Run("split", func(t *testing.T) {
		v1 := cloneProviderForSelectionTest(full)
		v1.Symbols = v1.Symbols[:len(runtimeabi.RequiredMemoryBackendSymbols())]
		v2 := cloneProviderForSelectionTest(full)
		v2.Symbols = v2.Symbols[len(runtimeabi.RequiredMemoryBackendSymbols()):]
		_, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference, v1, v2})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1003")
	})

	t.Run("wrong order", func(t *testing.T) {
		wrongOrder := cloneProviderForSelectionTest(full)
		wrongOrder.Symbols[0], wrongOrder.Symbols[1] =
			wrongOrder.Symbols[1], wrongOrder.Symbols[0]
		_, err := SelectProvider(
			"linux-x64",
			[]*tobj.Object{v2Reference, wrongOrder},
		)
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1003")
	})

	t.Run("duplicate symbol", func(t *testing.T) {
		duplicate := cloneProviderForSelectionTest(full)
		duplicate.Symbols = append(duplicate.Symbols, duplicate.Symbols[0])
		_, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference, duplicate})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1006")
	})

	t.Run("duplicate providers", func(t *testing.T) {
		first, err := BuildLinuxX64Object()
		if err != nil {
			t.Fatalf("BuildLinuxX64Object first: %v", err)
		}
		second, err := BuildLinuxX64Object()
		if err != nil {
			t.Fatalf("BuildLinuxX64Object second: %v", err)
		}
		v1Reference := memoryRuntimeReferenceForSelectionTest(
			"linux-x64",
			runtimeabi.MemoryBackendReserveSymbol,
		)
		_, err = SelectProvider(
			"linux-x64",
			[]*tobj.Object{v1Reference, first, second},
		)
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1006")
	})
}

func TestSelectProviderRetainsStableSymbolAndTargetDiagnostics(t *testing.T) {
	full := exactV2FullProviderForSelectionTest()
	v2Reference := memoryRuntimeReferenceForSelectionTest(
		"linux-x64",
		runtimeabi.MemoryRuntimeAllocateV2Symbol,
	)

	t.Run("signature", func(t *testing.T) {
		mismatch := cloneProviderForSelectionTest(full)
		mismatch.Symbols[len(mismatch.Symbols)-1].ParamSlots++
		_, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference, mismatch})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1004")
	})

	t.Run("digest", func(t *testing.T) {
		mismatch := cloneProviderForSelectionTest(full)
		mismatch.Symbols[len(mismatch.Symbols)-1].ContractDigest[0] ^= 0xff
		_, err := SelectProvider("linux-x64", []*tobj.Object{v2Reference, mismatch})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1005")
	})

	t.Run("unknown reference", func(t *testing.T) {
		unknown := memoryRuntimeReferenceForSelectionTest(
			"linux-x64",
			"__tetra_memory_future_v9",
		)
		_, err := SelectProvider("linux-x64", []*tobj.Object{unknown})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1002")
	})

	t.Run("unknown provider symbol", func(t *testing.T) {
		unknown := cloneProviderForSelectionTest(full)
		unknown.Symbols = append(unknown.Symbols, tobj.Symbol{
			Name:    "__tetra_memory_future_v9",
			Section: tobj.SymbolSectionCodeV1,
		})
		_, err := SelectProvider("linux-x64", []*tobj.Object{unknown})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1002")
	})

	t.Run("non-linux reference object", func(t *testing.T) {
		nonLinux := memoryRuntimeReferenceForSelectionTest(
			"darwin-arm64",
			runtimeabi.MemoryBackendReserveSymbol,
		)
		_, err := SelectProvider("linux-x64", []*tobj.Object{nonLinux})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1001")
	})

	t.Run("non-linux provider object", func(t *testing.T) {
		nonLinux := cloneProviderForSelectionTest(full)
		nonLinux.Target = "darwin-arm64"
		_, err := SelectProvider("linux-x64", []*tobj.Object{nonLinux})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1001")
	})

	t.Run("non-linux link target", func(t *testing.T) {
		nonLinux := memoryRuntimeReferenceForSelectionTest(
			"darwin-arm64",
			runtimeabi.MemoryBackendReserveSymbol,
		)
		_, err := SelectProvider("darwin-arm64", []*tobj.Object{nonLinux})
		requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1001")
	})
}

func exactV2FullProviderForSelectionTest() *tobj.Object {
	provider := &tobj.Object{
		Target: "linux-x64",
		Module: "external.memrt.v2",
	}
	for _, contract := range runtimeabi.MemoryRuntimeV1SymbolContracts() {
		provider.Symbols = append(provider.Symbols, tobj.Symbol{
			Name:              contract.Name,
			Section:           tobj.SymbolSectionCodeV1,
			HasSignature:      true,
			ParamSlots:        contract.ParamSlots,
			ReturnSlots:       contract.ReturnSlots,
			HasContractDigest: true,
			ContractDigest:    contract.Digest,
		})
	}
	for _, contract := range runtimeabi.MemoryRuntimeV2SymbolContracts() {
		provider.Symbols = append(provider.Symbols, tobj.Symbol{
			Name:              contract.Name,
			Section:           tobj.SymbolSectionCodeV1,
			HasSignature:      true,
			ParamSlots:        contract.ParamSlots,
			ReturnSlots:       contract.ReturnSlots,
			HasContractDigest: true,
			ContractDigest:    contract.Digest,
		})
	}
	return provider
}

func memoryRuntimeReferenceForSelectionTest(target, symbol string) *tobj.Object {
	return &tobj.Object{
		Target: target,
		Module: "memrt.selection.caller",
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32,
			Name: symbol,
		}},
	}
}

func cloneProviderForSelectionTest(obj *tobj.Object) *tobj.Object {
	clone := *obj
	clone.Symbols = append([]tobj.Symbol(nil), obj.Symbols...)
	return &clone
}

func requireMemoryRuntimeErrorCodeForSelectionTest(
	t *testing.T,
	err error,
	want string,
) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want %s", err, want)
	}
}
