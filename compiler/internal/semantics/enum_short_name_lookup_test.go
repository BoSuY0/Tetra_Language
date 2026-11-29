package semantics

import "testing"

func TestFindUniqueEnumByShortNameRulesOnNameAndKind(t *testing.T) {
	enum := func(name string) *TypeInfo { return &TypeInfo{Name: name, Kind: TypeEnum} }
	record := func(name string) *TypeInfo { return &TypeInfo{Name: name, Kind: TypeStruct} }
	types := map[string]*TypeInfo{
		"app.Color":       enum("app.Color"),
		"lib.Shade":       enum("lib.Shade"),
		"lib.deep.Tone":   enum("lib.deep.Tone"),
		"Plain":           enum("Plain"),
		"one.Twin":        enum("one.Twin"),
		"two.Twin":        enum("two.Twin"),
		"app.Local":       enum("app.Local"),
		"lib.Local":       enum("lib.Local"),
		"lib.Record":      record("lib.Record"),
		"one.Mixed":       enum("one.Mixed"),
		"two.Mixed":       record("two.Mixed"),
		"lib.Missing":     nil,
		"lib.SubColor":    enum("lib.SubColor"),
		"app.Shadow":      record("app.Shadow"),
		"lib.Shadow":      enum("lib.Shadow"),
		"Bare":            record("Bare"),
		"lib.Bare":        enum("lib.Bare"),
		"lib.other.Plain": record("lib.other.Plain"),
	}
	for _, test := range []struct {
		name      string
		shortName string
		module    string
		want      string
	}{
		{"the module's own enum", "Color", "app", "app.Color"},
		{"another module's enum", "Shade", "app", "lib.Shade"},
		{"a nested module's enum", "Tone", "app", "lib.deep.Tone"},
		{"a dotted short name", "deep.Tone", "app", "lib.deep.Tone"},
		{"the whole name", "lib.deep.Tone", "app", "lib.deep.Tone"},
		{"an unqualified enum", "Plain", "app", "Plain"},
		{"an unqualified enum from no module", "Plain", "", "Plain"},
		{"two enums of one short name", "Twin", "app", ""},
		{"the module's own enum wins over another", "Local", "app", "app.Local"},
		{"two enums and no own one", "Local", "other", ""},
		{"a type that is no enum", "Record", "app", ""},
		{"an enum beside a type that is no enum", "Mixed", "app", "one.Mixed"},
		{"a name with no type", "Missing", "app", ""},
		{"a longer last segment", "Color", "lib", "app.Color"},
		{"the module's own type is no enum", "Shadow", "app", "lib.Shadow"},
		{"the unqualified type is no enum", "Bare", "app", "lib.Bare"},
		{"an unknown name", "Absent", "app", ""},
		{"an empty name", "", "app", ""},
	} {
		// The table is walked in a different order every time.
		for round := 0; round < 20; round++ {
			name, info, found := findUniqueEnumByShortName(test.shortName, test.module, types)
			if test.want == "" {
				if name != "" || info != nil || found {
					t.Fatalf("%s: found %q, want nothing", test.name, name)
				}
				continue
			}
			if name != test.want || info != types[test.want] || !found {
				t.Fatalf("%s: found %q (%v), want %q", test.name, name, found, test.want)
			}
		}
	}
	if name, info, found := findUniqueEnumByShortName("Color", "app", nil); found ||
		name != "" || info != nil {
		t.Fatalf("an empty table gives %q", name)
	}
}
