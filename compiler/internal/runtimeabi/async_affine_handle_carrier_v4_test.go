package runtimeabi

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

const asyncAffineHandleContractDigestPinV4 = "async-affine-handle:sha256:" +
	"34ca5b16a688242b82d9def0d65aa18552386ef3b0bb8ee08c519c02dde5251e"

func TestAsyncAffineHandleCarrierV4LayoutsExact(t *testing.T) {
	want := map[AsyncAffineKindV4]map[AsyncAffineWrapperV4]uint32{
		AsyncAffineKindLegacyTaskI32V4: {
			"direct": 40, "optional": 48, "box": 40, "generic": 40, "enum": 48,
		},
		AsyncAffineKindActorV4: {
			"direct": 40, "optional": 48, "box": 40, "generic": 40, "enum": 48,
		},
		AsyncAffineKindLegacyTaskGroupV4: {
			"direct": 32, "optional": 40, "box": 32, "generic": 32, "enum": 40,
		},
	}
	layouts := AsyncAffineCanonicalLayoutsV4()
	if len(layouts) != 15 {
		t.Fatalf("canonical layouts = %d, want 15", len(layouts))
	}
	for _, layout := range layouts {
		if err := ValidateAsyncAffineCarrierLayoutV4(layout); err != nil {
			t.Fatalf("%s: %v", layout.TypeName, err)
		}
		if got := want[layout.Kind][layout.Wrapper]; layout.Size != got {
			t.Fatalf("%s %s size = %d, want %d", layout.Wrapper, layout.TypeName,
				layout.Size, got)
		}
		if layout.Align != 8 || layout.AffineLeaves != 1 || layout.OwnedLeaves != 0 ||
			layout.ViewLeaves != 0 || layout.ProofOffset+24 != layout.Size ||
			layout.Size != 8*layout.SourceSlots+24 {
			t.Fatalf("%s is not 8*S+24*A with the proof last: %+v", layout.TypeName, layout)
		}
		covered := make([]int, layout.Size)
		for _, field := range layout.Fields {
			for i := field.Offset; i < field.Offset+field.Width; i++ {
				covered[i]++
			}
		}
		for i, count := range covered {
			if count != 1 {
				t.Fatalf("%s byte %d is covered %d times", layout.TypeName, i, count)
			}
		}
	}
	task := layouts[1]
	exact := []AsyncAffineCarrierFieldV4{
		{Path: "$.some.handle", Role: AsyncAffineFieldTaskHandleV4, Offset: 0, Width: 8,
			Guard: "$.tag", GuardValue: 1},
		{Path: "$.some.error", Role: AsyncAffineFieldTaskErrorV4, Offset: 8, Width: 8,
			Guard: "$.tag", GuardValue: 1},
		{Path: "$.tag", Role: AsyncAffineFieldOptionalTagV4, Offset: 16, Width: 8},
		{Path: "$.some#affine.kind", Role: AsyncAffineFieldProofKindV4, Offset: 24, Width: 4,
			Guard: "$.tag", GuardValue: 1},
		{Path: "$.some#affine.reserved", Role: AsyncAffineFieldProofReservedV4, Offset: 28,
			Width: 4, Guard: "$.tag", GuardValue: 1},
		{Path: "$.some#affine.claim", Role: AsyncAffineFieldProofClaimV4, Offset: 32,
			Width: 8, Guard: "$.tag", GuardValue: 1},
		{Path: "$.some#affine.generation", Role: AsyncAffineFieldProofGenerationV4,
			Offset: 40, Width: 8, Guard: "$.tag", GuardValue: 1},
	}
	if task.TypeName != "task.i32?" || len(task.Fields) != len(exact) {
		t.Fatalf("optional task fields = %+v", task.Fields)
	}
	for i := range exact {
		if task.Fields[i] != exact[i] {
			t.Fatalf("optional task field %d = %+v, want %+v", i, task.Fields[i], exact[i])
		}
	}
	group := layouts[14]
	if group.Fields[0].Role != AsyncAffineFieldEnumOrdinalV4 || group.Fields[0].Offset != 0 ||
		group.Fields[1].Path != "$.ready.handle" || group.Fields[1].Offset != 8 ||
		group.ProofOffset != 16 || group.Size != 40 {
		t.Fatalf("enum group layout = %+v", group)
	}
	actor := layouts[7]
	if actor.Wrapper != AsyncAffineWrapperBoxV4 || actor.Fields[0].Path != "$.value.slot_route" ||
		actor.Fields[1].Path != "$.value.generation" || actor.ProofOffset != 16 {
		t.Fatalf("Box actor layout = %+v", actor)
	}
	for kind, ops := range map[AsyncAffineKindV4]string{
		AsyncAffineKindLegacyTaskI32V4: "cancel_legacy_task+drain_legacy_task",
		AsyncAffineKindActorV4:         "consume_actor_right",
		AsyncAffineKindLegacyTaskGroupV4: "cancel_legacy_group+drain_legacy_group+" +
			"close_legacy_group",
	} {
		drop, err := AsyncAffineLegacyDropV4(kind)
		if err != nil {
			t.Fatal(err)
		}
		names := make([]string, len(drop))
		for i, op := range drop {
			names[i] = string(op)
		}
		if strings.Join(names, "+") != ops {
			t.Fatalf("kind %d drop = %v, want %s", kind, names, ops)
		}
	}
	projection := AsyncAffineHandleContractProjectionV4()
	for _, line := range []string{
		"status=UNSELECTED_CONTRACT\n",
		"selection=NONE\n",
		"kind=1,legacy_task_i32,slots=2,drop=cancel_legacy_task+drain_legacy_task\n",
		"kind=2,actor,slots=2,drop=consume_actor_right\n",
		"kind=3,legacy_task_group,slots=1,drop=",
	} {
		if !strings.Contains(projection, line) {
			t.Fatalf("projection lacks %q:\n%s", line, projection)
		}
	}
	if got := AsyncAffineHandleContractDigestV4(); got != asyncAffineHandleContractDigestPinV4 {
		t.Fatalf("contract digest = %s\n%s", got, projection)
	}
}

type asyncAffineFixtureV4 struct {
	layout AsyncAffineCarrierLayoutV4
	value  AsyncAffineCarrierValueV4
	row    *AsyncAffineLegacyRowV4
	raw    []byte
}

func asyncAffineFixturesV4(t *testing.T) []asyncAffineFixtureV4 {
	t.Helper()
	var out []asyncAffineFixtureV4
	for i, layout := range AsyncAffineCanonicalLayoutsV4() {
		bits := AsyncAffineHandleBitsV4{Handle: uint32(0x31 + i)}
		switch layout.Kind {
		case AsyncAffineKindActorV4:
			bits = AsyncAffineHandleBitsV4{
				SlotRoute:       uint64(3+i)<<32 | uint64(5+i),
				ActorGeneration: uint64(0x700 + i),
			}
		}
		present := AsyncAffineCarrierValueV4{
			Present: true,
			Handle:  bits,
			Proof: AsyncAffineProofV4{
				Kind:            layout.Kind,
				Claim:           0x5a5a_0000_0000_0011 + uint64(i),
				ClaimGeneration: 7 + uint64(i),
			},
		}
		row := &AsyncAffineLegacyRowV4{
			Kind:            layout.Kind,
			Live:            true,
			Handle:          bits,
			Claim:           present.Proof.Claim,
			ClaimGeneration: present.Proof.ClaimGeneration,
		}
		values := []asyncAffineFixtureV4{{layout: layout, value: present, row: row}}
		switch layout.Wrapper {
		case AsyncAffineWrapperOptionalV4:
			values = append(values, asyncAffineFixtureV4{layout: layout})
		case AsyncAffineWrapperEnumV4:
			values = append(values, asyncAffineFixtureV4{
				layout: layout,
				value:  AsyncAffineCarrierValueV4{Ordinal: 1},
			})
		}
		for _, fixture := range values {
			raw, err := EncodeAsyncAffineCarrierV4(fixture.layout, fixture.value)
			if err != nil {
				t.Fatalf("%s: %v", layout.TypeName, err)
			}
			decoded, err := DecodeAsyncAffineCarrierV4(fixture.layout, raw)
			if err != nil || decoded != fixture.value {
				t.Fatalf("%s round trip = %+v, %v", layout.TypeName, decoded, err)
			}
			if err := ValidateAsyncAffineLegacyRowV4(fixture.layout, decoded,
				fixture.row); err != nil {
				t.Fatalf("%s row: %v", layout.TypeName, err)
			}
			fixture.raw = raw
			out = append(out, fixture)
		}
	}
	if len(out) != 21 {
		t.Fatalf("fixtures = %d, want 21", len(out))
	}
	return out
}

func asyncAffineAcceptsV4(layout AsyncAffineCarrierLayoutV4, raw []byte,
	row *AsyncAffineLegacyRowV4) bool {
	value, err := DecodeAsyncAffineCarrierV4(layout, raw)
	if err != nil {
		return false
	}
	return ValidateAsyncAffineLegacyRowV4(layout, value, row) == nil
}

func TestAsyncAffineHandleCarrierV4RejectsEveryMutation(t *testing.T) {
	counts := map[string]int{}
	fixtures := asyncAffineFixturesV4(t)
	for _, fixture := range fixtures {
		for bit := 0; bit < len(fixture.raw)*8; bit++ {
			raw := append([]byte(nil), fixture.raw...)
			raw[bit/8] ^= 1 << (bit % 8)
			if asyncAffineAcceptsV4(fixture.layout, raw, fixture.row) {
				t.Fatalf("%s present=%v accepted bit flip %d", fixture.layout.TypeName,
					fixture.value.Present, bit)
			}
			counts["byte_bit_flip"]++
		}
		for _, raw := range [][]byte{
			fixture.raw[:len(fixture.raw)-1],
			append(append([]byte(nil), fixture.raw...), 0),
			nil,
		} {
			if asyncAffineAcceptsV4(fixture.layout, raw, fixture.row) {
				t.Fatalf("%s accepted %d bytes", fixture.layout.TypeName, len(raw))
			}
			counts["byte_length"]++
		}
	}
	for _, fixture := range fixtures {
		if !fixture.value.Present {
			if ValidateAsyncAffineLegacyRowV4(fixture.layout, fixture.value,
				&AsyncAffineLegacyRowV4{Kind: fixture.layout.Kind, Live: true}) == nil {
				t.Fatalf("%s absent leaf accepted a row", fixture.layout.TypeName)
			}
			counts["legacy_row"]++
			continue
		}
		var rows []*AsyncAffineLegacyRowV4
		rows = append(rows, nil)
		edit := func(change func(*AsyncAffineLegacyRowV4)) {
			row := *fixture.row
			change(&row)
			rows = append(rows, &row)
		}
		edit(func(row *AsyncAffineLegacyRowV4) { row.Live = false })
		for _, kind := range []AsyncAffineKindV4{0, 1, 2, 3, 4} {
			if kind != fixture.layout.Kind {
				edit(func(row *AsyncAffineLegacyRowV4) { row.Kind = kind })
			}
		}
		edit(func(row *AsyncAffineLegacyRowV4) { row.Handle.Handle++ })
		edit(func(row *AsyncAffineLegacyRowV4) { row.Handle.SpawnError = -1 })
		edit(func(row *AsyncAffineLegacyRowV4) { row.Handle.SlotRoute ^= 1 << 32 })
		edit(func(row *AsyncAffineLegacyRowV4) { row.Handle.ActorGeneration++ })
		edit(func(row *AsyncAffineLegacyRowV4) { row.Claim++ })
		edit(func(row *AsyncAffineLegacyRowV4) { row.ClaimGeneration++ })
		for _, row := range rows {
			if asyncAffineAcceptsV4(fixture.layout, fixture.raw, row) {
				t.Fatalf("%s accepted row %+v", fixture.layout.TypeName, row)
			}
			counts["legacy_row"]++
		}
	}
	for _, layout := range AsyncAffineCanonicalLayoutsV4() {
		for _, mutate := range asyncAffineLayoutMutationsV4() {
			mutated := layout
			mutated.Fields = append([]AsyncAffineCarrierFieldV4(nil), layout.Fields...)
			mutated.Drop = append([]AsyncAffineDropOpV4(nil), layout.Drop...)
			if !mutate(&mutated) {
				continue
			}
			for _, restamp := range []bool{false, true} {
				candidate := mutated
				if restamp {
					candidate.Digest = asyncAffineLayoutDigestV4(candidate)
					if reflect.DeepEqual(candidate, layout) {
						continue
					}
				}
				if ValidateAsyncAffineCarrierLayoutV4(candidate) == nil {
					t.Fatalf("%s accepted layout mutation %+v", layout.TypeName, candidate)
				}
				counts["layout"]++
			}
		}
	}
	for _, build := range []func() (AsyncAffineCarrierLayoutV4, error){
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(0, "direct", "task.i32", "", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(4, "direct", "task.i32", "", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(1, "full_v1_task", "Task", "", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(1, "direct", "", "", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(1, "direct", "task.i32", "value", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(1, "optional", "task.i32?", "some", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(2, "box", "Box<actor>", "", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(2, "box", "Box<actor>", "a.b", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(3, "box", "Box<task.group>", "v", 2, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(3, "enum", "Slot", "", 2, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(3, "enum", "Slot", "ready", 0, 0)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(3, "enum", "Slot", "ready", 2, 2)
		},
		func() (AsyncAffineCarrierLayoutV4, error) {
			return NewAsyncAffineCarrierLayoutV4(3, "enum", "Slot", "ready",
				math.MaxUint32, 0)
		},
	} {
		if _, err := build(); err == nil {
			t.Fatalf("constructor mutation %d accepted", counts["constructor"])
		}
		counts["constructor"]++
	}
	for _, fixture := range fixtures {
		for _, value := range asyncAffineValueMutationsV4(fixture) {
			if _, err := EncodeAsyncAffineCarrierV4(fixture.layout, value); err == nil {
				t.Fatalf("%s encoded mutation %+v", fixture.layout.TypeName, value)
			}
			counts["encode"]++
		}
	}
	asyncAffineErrorLayoutMutationsV4(t, counts)
	total := 0
	for _, count := range counts {
		total += count
	}
	t.Logf("rejected mutations: total=%d byte_bit_flip=%d byte_length=%d legacy_row=%d "+
		"layout=%d constructor=%d encode=%d error_layout=%d", total, counts["byte_bit_flip"],
		counts["byte_length"], counts["legacy_row"], counts["layout"], counts["constructor"],
		counts["encode"], counts["error_layout"])
	if total != 9106+counts["error_layout"] || counts["byte_bit_flip"] != 7040 ||
		counts["byte_length"] != 63 || counts["legacy_row"] != 186 ||
		counts["layout"] != 1667 || counts["error_layout"] != 29 {
		t.Fatalf("byte mutation counts = %v", counts)
	}
}

func asyncAffineLayoutMutationsV4() []func(*AsyncAffineCarrierLayoutV4) bool {
	always := func(change func(*AsyncAffineCarrierLayoutV4)) func(
		*AsyncAffineCarrierLayoutV4) bool {
		return func(layout *AsyncAffineCarrierLayoutV4) bool {
			change(layout)
			return true
		}
	}
	mutations := []func(*AsyncAffineCarrierLayoutV4) bool{
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Schema += "x" }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Kind = l.Kind%3 + 1 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Size += 8 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Size -= 8 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Align = 16 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.SourceSlots++ }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.OwnedLeaves = 1 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.ViewLeaves = 1 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.AffineLeaves = 2 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.AffineLeaves = 0 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.LeafPath += "x" }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.ProofOffset += 8 }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Digest = "" }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Drop = nil }),
		always(func(l *AsyncAffineCarrierLayoutV4) {
			l.Drop = append(l.Drop, AsyncAffineDropConsumeActorRightV4)
		}),
		always(func(l *AsyncAffineCarrierLayoutV4) {
			l.Drop = []AsyncAffineDropOpV4{AsyncAffineDropCloseGroupV4}
		}),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Fields = l.Fields[1:] }),
		always(func(l *AsyncAffineCarrierLayoutV4) { l.Fields = append(l.Fields, l.Fields[0]) }),
		always(func(l *AsyncAffineCarrierLayoutV4) {
			l.Fields[0], l.Fields[1] = l.Fields[1], l.Fields[0]
		}),
		func(l *AsyncAffineCarrierLayoutV4) bool {
			if len(l.Drop) < 2 {
				return false
			}
			l.Drop[0], l.Drop[1] = l.Drop[1], l.Drop[0]
			return true
		},
	}
	for index := 0; index < 8; index++ {
		index := index
		at := func(change func(*AsyncAffineCarrierFieldV4)) func(
			*AsyncAffineCarrierLayoutV4) bool {
			return func(l *AsyncAffineCarrierLayoutV4) bool {
				if index >= len(l.Fields) {
					return false
				}
				change(&l.Fields[index])
				return true
			}
		}
		mutations = append(mutations,
			at(func(f *AsyncAffineCarrierFieldV4) { f.Path += "x" }),
			at(func(f *AsyncAffineCarrierFieldV4) { f.Role += "x" }),
			at(func(f *AsyncAffineCarrierFieldV4) { f.Offset += 4 }),
			at(func(f *AsyncAffineCarrierFieldV4) { f.Width ^= 12 }),
			at(func(f *AsyncAffineCarrierFieldV4) { f.Guard += "x" }),
			at(func(f *AsyncAffineCarrierFieldV4) { f.GuardValue++ }),
		)
	}
	return mutations
}

func asyncAffineValueMutationsV4(fixture asyncAffineFixtureV4) []AsyncAffineCarrierValueV4 {
	base := fixture.value
	var out []AsyncAffineCarrierValueV4
	edit := func(change func(*AsyncAffineCarrierValueV4)) {
		value := base
		change(&value)
		out = append(out, value)
	}
	if !base.Present {
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.Handle = 1 })
		edit(func(v *AsyncAffineCarrierValueV4) { v.Proof.Claim = 1 })
		edit(func(v *AsyncAffineCarrierValueV4) { v.Present = true })
		return out
	}
	edit(func(v *AsyncAffineCarrierValueV4) { v.Proof.Kind = v.Proof.Kind%3 + 1 })
	edit(func(v *AsyncAffineCarrierValueV4) { v.Proof.Claim = 0 })
	edit(func(v *AsyncAffineCarrierValueV4) { v.Proof.ClaimGeneration = 0 })
	edit(func(v *AsyncAffineCarrierValueV4) { v.Proof.ClaimGeneration = math.MaxUint64 })
	edit(func(v *AsyncAffineCarrierValueV4) { v.Ordinal = 1 })
	switch fixture.layout.Kind {
	case AsyncAffineKindLegacyTaskI32V4:
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.Handle = 0 })
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.SpawnError = -1 })
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.SlotRoute = 1 })
	case AsyncAffineKindActorV4:
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.ActorGeneration = 0 })
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.Handle = 1 })
	case AsyncAffineKindLegacyTaskGroupV4:
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.Handle = 0 })
		edit(func(v *AsyncAffineCarrierValueV4) { v.Handle.SpawnError = 1 })
	}
	if fixture.layout.Wrapper != AsyncAffineWrapperOptionalV4 &&
		fixture.layout.Wrapper != AsyncAffineWrapperEnumV4 {
		edit(func(v *AsyncAffineCarrierValueV4) { *v = AsyncAffineCarrierValueV4{} })
	}
	return out
}

// asyncAffineErrorLayoutMutationsV4 rejects every edited field of the P8
// checked-error carrier, with the stale and the restamped digest, and every
// invalid constructor input.
func asyncAffineErrorLayoutMutationsV4(t *testing.T, counts map[string]int) {
	t.Helper()
	layout, err := NewAsyncAffineErrorLayoutV4("Fault", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateAsyncAffineErrorLayoutV4(layout); err != nil {
		t.Fatal(err)
	}
	if layout.Size != 8 || layout.Align != 8 || layout.SourceSlots != 1 ||
		layout.OrdinalOffset != 0 || layout.OrdinalWidth != 4 ||
		layout.OwnedLeaves+layout.ViewLeaves+layout.AffineLeaves != 0 {
		t.Fatalf("error layout = %+v", layout)
	}
	edits := []func(*AsyncAffineErrorLayoutV4){
		func(l *AsyncAffineErrorLayoutV4) { l.Schema = "tetra.async-scalar-outcome.v4" },
		func(l *AsyncAffineErrorLayoutV4) { l.TypeName = "Other" },
		func(l *AsyncAffineErrorLayoutV4) { l.CaseCount++ },
		func(l *AsyncAffineErrorLayoutV4) { l.Size = 16 },
		func(l *AsyncAffineErrorLayoutV4) { l.Align = 4 },
		func(l *AsyncAffineErrorLayoutV4) { l.SourceSlots = 2 },
		func(l *AsyncAffineErrorLayoutV4) { l.OwnedLeaves = 1 },
		func(l *AsyncAffineErrorLayoutV4) { l.ViewLeaves = 1 },
		func(l *AsyncAffineErrorLayoutV4) { l.AffineLeaves = 1 },
		func(l *AsyncAffineErrorLayoutV4) { l.OrdinalPath = "$.tag" },
		func(l *AsyncAffineErrorLayoutV4) { l.OrdinalOffset = 4 },
		func(l *AsyncAffineErrorLayoutV4) { l.OrdinalWidth = 8 },
		func(l *AsyncAffineErrorLayoutV4) { l.Digest = "" },
	}
	// A restamped type or case-count edit is a well-formed layout of another
	// enum, so the check is the caller's binding: an exact rebuild from the
	// checked enum (Fault, 2 cases), as the semantics certificate does.
	bindsFault := func(candidate AsyncAffineErrorLayoutV4) bool {
		return ValidateAsyncAffineErrorLayoutV4(candidate) == nil && candidate == layout
	}
	for index, edit := range edits {
		mutated := layout
		edit(&mutated)
		for _, restamp := range []bool{false, true} {
			candidate := mutated
			if restamp {
				candidate.Digest = asyncAffineErrorLayoutDigestV4(candidate)
				if candidate == layout {
					continue
				}
			}
			if bindsFault(candidate) {
				t.Fatalf("error layout mutation %d restamp=%v accepted", index, restamp)
			}
			counts["error_layout"]++
		}
	}
	for _, input := range []struct {
		name  string
		cases uint32
	}{{"", 1}, {"Fa\nult", 1}, {"Fault", 0}, {"Fault", math.MaxUint32}} {
		if _, err := NewAsyncAffineErrorLayoutV4(input.name, input.cases); err == nil {
			t.Fatalf("error constructor %q/%d accepted", input.name, input.cases)
		}
		counts["error_layout"]++
	}
}
