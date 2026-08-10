package buildruntime

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestValidatePrivacyBrokerRuntimeObjectV1RequiresExactClosedABI(t *testing.T) {
	good := privacyBrokerRuntimeObjectForTestV1()
	if err := ValidatePrivacyBrokerRuntimeObjectV1(good); err != nil {
		t.Fatalf("ValidatePrivacyBrokerRuntimeObjectV1(good): %v", err)
	}

	tests := []struct {
		name string
		edit func(*tobj.Object)
		want string
	}{
		{
			name: "missing symbol",
			edit: func(object *tobj.Object) { object.Symbols = object.Symbols[:1] },
			want: "missing required symbol",
		},
		{
			name: "duplicate symbol",
			edit: func(object *tobj.Object) {
				object.Symbols = append(object.Symbols, object.Symbols[0])
			},
			want: "duplicate symbol",
		},
		{
			name: "data symbol",
			edit: func(object *tobj.Object) {
				object.Symbols[0].Section = tobj.SymbolSectionRDataV1
			},
			want: "does not match exact ABI",
		},
		{
			name: "unsigned symbol",
			edit: func(object *tobj.Object) { object.Symbols[0].HasSignature = false },
			want: "does not match exact ABI",
		},
		{
			name: "wrong parameter slots",
			edit: func(object *tobj.Object) { object.Symbols[1].ParamSlots-- },
			want: "does not match exact ABI",
		},
		{
			name: "wrong result slots",
			edit: func(object *tobj.Object) { object.Symbols[0].ReturnSlots-- },
			want: "does not match exact ABI",
		},
		{
			name: "missing purpose registry digest",
			edit: func(object *tobj.Object) {
				object.Symbols = append(object.Symbols[:2], object.Symbols[3:]...)
			},
			want: "missing required registry digest symbol",
		},
		{
			name: "duplicate registry digest",
			edit: func(object *tobj.Object) {
				object.Symbols = append(object.Symbols, object.Symbols[2])
			},
			want: "duplicate registry digest symbol",
		},
		{
			name: "mutable registry digest",
			edit: func(object *tobj.Object) {
				object.Symbols[2].Section = tobj.SymbolSectionDataV1
			},
			want: "must be unsigned RData",
		},
		{
			name: "signed registry digest",
			edit: func(object *tobj.Object) {
				object.Symbols[2].HasSignature = true
			},
			want: "must be unsigned RData",
		},
		{
			name: "out of bounds registry digest",
			edit: func(object *tobj.Object) { object.Symbols[2].Offset = 33 },
			want: "registry digest extent is out of bounds",
		},
		{
			name: "overlapping registry digests",
			edit: func(object *tobj.Object) { object.Symbols[3].Offset = 16 },
			want: "registry digest extents overlap",
		},
		{
			name: "wrong registry digest bytes",
			edit: func(object *tobj.Object) { object.RData[0] ^= 1 },
			want: "registry digest mismatch",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			object := cloneRuntimeObjectForTest(good)
			test.edit(object)
			err := ValidatePrivacyBrokerRuntimeObjectV1(object)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want diagnostic containing %q", err, test.want)
			}
		})
	}
}

func privacyBrokerRuntimeObjectForTestV1() *tobj.Object {
	object := &tobj.Object{Target: "linux-x64", Code: []byte{0xc3, 0xc3}}
	for _, name := range runtimeabi.RequiredPrivacyBrokerSymbolsV1() {
		signature, ok := runtimeabi.PrivacyBrokerSignatureV1(name)
		if !ok {
			panic("missing test signature for " + name)
		}
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name:         name,
			Section:      tobj.SymbolSectionCodeV1,
			Offset:       uint32(len(object.Symbols)),
			HasSignature: true,
			ParamSlots:   signature.ParamSlots,
			ReturnSlots:  signature.ReturnSlots,
		})
	}
	for _, binding := range runtimeabi.RequiredPrivacyBrokerRegistryBindingsV1() {
		offset := uint32(len(object.RData))
		object.RData = append(object.RData, binding.Digest[:]...)
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name:    binding.Symbol,
			Section: tobj.SymbolSectionRDataV1,
			Offset:  offset,
		})
	}
	return object
}
