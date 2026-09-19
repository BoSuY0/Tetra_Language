package memrt

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func exactSuccessorProviderForSelectionTest(t *testing.T) *tobj.Object {
	t.Helper()
	provider := &tobj.Object{
		Target: "linux-x64",
		Module: "external.memrt.successor",
	}
	for _, contract := range runtimeabi.MemrtSuccessorSymbolContractsV3() {
		raw, err := hex.DecodeString(contract.SHA256)
		if err != nil || len(raw) != 32 {
			t.Fatalf("successor symbol %q digest %q is malformed", contract.Name, contract.SHA256)
		}
		var digest [32]byte
		copy(digest[:], raw)
		provider.Symbols = append(provider.Symbols, tobj.Symbol{
			Name:              contract.Name,
			Section:           tobj.SymbolSectionCodeV1,
			HasSignature:      true,
			ParamSlots:        contract.ParamSlots,
			ReturnSlots:       contract.ReturnSlots,
			HasContractDigest: true,
			ContractDigest:    digest,
		})
	}
	return provider
}

func TestSuccessorProviderOrderIsSixPrefixTwelveExtension(t *testing.T) {
	order := runtimeabi.MemrtSuccessorProviderOrderV3()
	if len(order) != runtimeabi.MemrtSuccessorFullProviderSymbolCountV3 {
		t.Fatalf("successor order has %d symbols, want %d", len(order),
			runtimeabi.MemrtSuccessorFullProviderSymbolCountV3)
	}
	prefix := order[:runtimeabi.MemrtSuccessorProviderV1PrefixSymbolCountV3]
	if !reflect.DeepEqual(prefix, runtimeabi.RequiredMemoryBackendSymbols()) {
		t.Fatalf("successor v1 prefix = %#v, want live v1 order", prefix)
	}
	provider := exactSuccessorProviderForSelectionTest(t)
	names := make([]string, 0, len(provider.Symbols))
	for _, symbol := range provider.Symbols {
		names = append(names, symbol.Name)
	}
	if !reflect.DeepEqual(names, order) {
		t.Fatalf("successor object order = %#v, want %#v", names, order)
	}
}

func TestValidateSuccessorProviderObjectAcceptsExactSuccessorShape(t *testing.T) {
	provider := exactSuccessorProviderForSelectionTest(t)
	if err := ValidateSuccessorProviderObject(provider); err != nil {
		t.Fatalf("ValidateSuccessorProviderObject: %v", err)
	}
	unrelated := cloneProviderForSelectionTest(provider)
	unrelated.Symbols = append(
		[]tobj.Symbol{{Name: "user.main", Section: tobj.SymbolSectionCodeV1}},
		unrelated.Symbols...,
	)
	if err := ValidateSuccessorProviderObject(unrelated); err != nil {
		t.Fatalf("unrelated symbols must be ignored: %v", err)
	}
}

func TestValidateSuccessorProviderObjectAcceptsLiveFullProvider(t *testing.T) {
	v2, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatalf("BuildLinuxX64V2FullObject: %v", err)
	}
	if profile, err := ValidateProviderObject(v2); err != nil ||
		profile != MemoryRuntimeProviderProfileV2Full {
		t.Fatalf("live v2 object must stay a valid live provider: %d, %v", profile, err)
	}
	// Every live row now carries the successor semantics, so the live full
	// object is the successor provider.
	if drift := runtimeabi.MemrtLiveProviderSuccessorDriftV3(); len(drift) != 0 {
		t.Fatalf("live provider drifts from the successor table: %v", drift)
	}
	if err := ValidateSuccessorProviderObject(v2); err != nil {
		t.Fatalf("live v2 object must validate as the successor provider: %v", err)
	}
	// A tampered symbol contract is still rejected at that symbol.
	tampered := cloneProviderForSelectionTest(v2)
	for index := range tampered.Symbols {
		if tampered.Symbols[index].Name != runtimeabi.MemoryRuntimeShutdownV2Symbol {
			continue
		}
		tampered.Symbols[index].ContractDigest[0] ^= 0x01
	}
	err = ValidateSuccessorProviderObject(tampered)
	requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1008")
	if !strings.Contains(err.Error(), strconv.Quote(runtimeabi.MemoryRuntimeShutdownV2Symbol)) {
		t.Fatalf("tampered shutdown row error = %v", err)
	}
	v1, err := BuildLinuxX64Object()
	if err != nil {
		t.Fatalf("BuildLinuxX64Object: %v", err)
	}
	err = ValidateSuccessorProviderObject(v1)
	requireMemoryRuntimeErrorCodeForSelectionTest(t, err, "MEMRT1008")
}

func TestValidateSuccessorProviderObjectRejectsShapeDrift(t *testing.T) {
	exact := exactSuccessorProviderForSelectionTest(t)
	prefix := runtimeabi.MemrtSuccessorProviderV1PrefixSymbolCountV3
	tests := []struct {
		name   string
		mutate func(obj *tobj.Object)
		want   string
	}{
		{
			name: "old provider order",
			mutate: func(obj *tobj.Object) {
				obj.Symbols[prefix], obj.Symbols[prefix+1] =
					obj.Symbols[prefix+1], obj.Symbols[prefix]
			},
			want: "MEMRT1008 successor provider order mismatch",
		},
		{
			name: "missing last extension symbol",
			mutate: func(obj *tobj.Object) {
				obj.Symbols = obj.Symbols[:len(obj.Symbols)-1]
			},
			want: "MEMRT1008 partial successor",
		},
		{
			name: "duplicate symbol",
			mutate: func(obj *tobj.Object) {
				obj.Symbols = append(obj.Symbols, obj.Symbols[prefix])
			},
			want: "MEMRT1008 duplicate successor",
		},
		{
			name: "unknown memory symbol",
			mutate: func(obj *tobj.Object) {
				obj.Symbols = append(obj.Symbols, tobj.Symbol{
					Name:    runtimeabi.MemoryRuntimeV1SymbolPrefix + "unknown_v9",
					Section: tobj.SymbolSectionCodeV1,
				})
			},
			want: "MEMRT1008 unknown successor",
		},
		{
			name: "signature drift",
			mutate: func(obj *tobj.Object) {
				obj.Symbols[prefix].ParamSlots++
			},
			want: "MEMRT1008 successor symbol",
		},
		{
			name: "stale digest",
			mutate: func(obj *tobj.Object) {
				obj.Symbols[len(obj.Symbols)-1].ContractDigest[0] ^= 0x01
			},
			want: "MEMRT1008 stale successor contract digest",
		},
		{
			name: "missing digest",
			mutate: func(obj *tobj.Object) {
				obj.Symbols[prefix].HasContractDigest = false
			},
			want: "MEMRT1008 stale successor contract digest",
		},
		{
			name:   "wrong target",
			mutate: func(obj *tobj.Object) { obj.Target = "linux-arm64" },
			want:   "MEMRT1001",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			obj := cloneProviderForSelectionTest(exact)
			test.mutate(obj)
			requireMemoryRuntimeErrorCodeForSelectionTest(
				t, ValidateSuccessorProviderObject(obj), test.want,
			)
		})
	}
	requireMemoryRuntimeErrorCodeForSelectionTest(
		t, ValidateSuccessorProviderObject(nil), "MEMRT1008",
	)
}

// TestLinuxX64V2FullObjectRoundTripsSuccessorContract proves the live full
// provider object survives a real tobj encode/decode: it validates as the
// exact successor provider both before and after the round trip, every
// symbol's contract digest is preserved in order, and its on-disk bytes are
// deterministic across writes. This binds the memrt object builder to the
// object-format layer, which the v1-only round-trip test did not cover.
func TestLinuxX64V2FullObjectRoundTripsSuccessorContract(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSuccessorProviderObject(full); err != nil {
		t.Fatalf("live full object is not the successor provider: %v", err)
	}
	dir := t.TempDir()
	first := filepath.Join(dir, "memrt-successor.tobj")
	second := filepath.Join(dir, "memrt-successor-2.tobj")
	if err := tobj.WriteObject(first, full); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	if err := tobj.WriteObject(second, full); err != nil {
		t.Fatalf("WriteObject (second): %v", err)
	}
	firstBytes, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondBytes, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstBytes, secondBytes) {
		t.Fatal("successor object bytes are not deterministic across writes")
	}
	roundTripped, err := tobj.ReadObject(first)
	if err != nil {
		t.Fatalf("ReadObject: %v", err)
	}
	if err := ValidateSuccessorProviderObject(roundTripped); err != nil {
		t.Fatalf("round-tripped object is not the successor provider: %v", err)
	}
	if len(roundTripped.Symbols) != len(full.Symbols) {
		t.Fatalf("symbol count %d != %d after round trip",
			len(roundTripped.Symbols), len(full.Symbols))
	}
	contracted := 0
	for index := range full.Symbols {
		want, got := full.Symbols[index], roundTripped.Symbols[index]
		if got.Name != want.Name {
			t.Fatalf("symbol %d name %q != %q", index, got.Name, want.Name)
		}
		if got.HasContractDigest != want.HasContractDigest {
			t.Fatalf("symbol %q contract-digest presence changed by round trip", want.Name)
		}
		if got.ContractDigest != want.ContractDigest {
			t.Fatalf("symbol %q contract digest not preserved by round trip", want.Name)
		}
		if want.HasContractDigest {
			contracted++
		}
	}
	// The eighteen successor entry points carry contract digests; internal
	// helpers (e.g. the SHA-256 routine) legitimately do not.
	if contracted < len(runtimeabi.MemrtSuccessorSymbolContractsV3()) {
		t.Fatalf("contracted symbols %d fewer than the %d successor contracts",
			contracted, len(runtimeabi.MemrtSuccessorSymbolContractsV3()))
	}
}
