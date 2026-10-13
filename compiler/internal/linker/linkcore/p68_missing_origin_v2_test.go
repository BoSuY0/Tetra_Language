package linkcore

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/actorprogram"
	"tetra_language/compiler/internal/buildruntime/actorprogramrt"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This fixture proves only the two retained validator/query edges. The other
// roles and callers deliberately have no constructor or source origin.
func p68MissingOriginInputV2(t *testing.T) p68PermitInputV2 {
	t.Helper()
	query, full := p68CompanionsForTestV2(t)
	provider := p68ProviderRoleFixtureV2(t)
	provider.Code = nil
	for index := range provider.Symbols {
		for len(provider.Code)%16 != 0 {
			provider.Code = append(provider.Code, 0x90)
		}
		provider.Symbols[index].Offset = uint32(len(provider.Code))
		if index != 2 && index != 3 {
			provider.Code = append(provider.Code, 0xc3)
			continue
		}
		kind := actorprogram.EntryKindActorV1
		if index == 3 {
			kind = actorprogram.EntryKindTaskV1
		}
		validator, err := actorprogramrt.BuildValidatorV2(kind)
		if err != nil {
			t.Fatal(err)
		}
		provider.Code = append(provider.Code, validator.Code...)
		provider.Relocs = append(provider.Relocs, tobj.Reloc{
			Kind: tobj.RelocCallRel32,
			At:   provider.Symbols[index].Offset + validator.QueryRel32,
			Name: runtimeabi.MemoryRuntimeActorBindingQuerySymbolV1,
		})
	}
	queryBase := len(provider.Code)
	image := &Result{
		Text:    append(append([]byte(nil), provider.Code...), query.Code...),
		Symbols: make(map[string]int),
	}
	for _, symbol := range provider.Symbols {
		image.Symbols[symbol.Name] = int(symbol.Offset)
	}
	for _, symbol := range query.Symbols {
		if symbol.Section == tobj.SymbolSectionCodeV1 {
			image.Symbols[symbol.Name] = queryBase + int(symbol.Offset)
		}
	}
	for _, relocation := range provider.Relocs {
		target := image.Symbols[relocation.Name]
		displacement := int32(target - int(relocation.At) - 4)
		binary.LittleEndian.PutUint32(
			image.Text[relocation.At:relocation.At+4], uint32(displacement),
		)
	}
	caller := func() *tobj.Object {
		return &tobj.Object{Target: "linux-x64", Code: []byte{0xc3}}
	}
	return p68PermitInputV2{
		image: image, provider: provider, query: query, fullMemory: full,
		actorCaller: caller(), taskCaller: caller(), coordinatorCaller: caller(),
	}
}

func TestP68PermitV2RetainedQueriesStillRequireClosedOrigin(t *testing.T) {
	for _, test := range []struct {
		name   string
		leaves []*tobj.Object
	}{
		{name: "no source leaf"},
		{name: "unbound fixture leaf", leaves: []*tobj.Object{
			{Target: "linux-x64", Code: []byte{0xc3}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := p68MissingOriginInputV2(t)
			input.leaves = test.leaves
			permit, err := prepareP68PermitV2(input)
			const want = "P68 permit: closed source, role Code, scheduler, startup, " +
				"leaf and edge origin is absent"
			if permit != nil || err == nil || err.Error() != want {
				t.Fatalf("prepare = (%v, %v), want no permit and %q", permit, err, want)
			}
		})
	}
}
