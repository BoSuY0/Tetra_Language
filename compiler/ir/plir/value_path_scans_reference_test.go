package plir

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
)

// summaryValuesForPathReferenceV1 is the lookup as it was written before it
// stopped building its candidate names: every candidate is a new string, and
// a map remembers the ones already looked up.
func summaryValuesForPathReferenceV1(path string, values map[string]Value) []Value {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	if value, ok := values[path]; ok {
		return []Value{value}
	}
	owner := summaryOwnerPath(path)
	candidates := []string{owner}
	for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
		candidates = append(candidates, prefix+owner)
	}
	if owner != path {
		candidates = append(candidates, path)
		for _, prefix := range []string{"view:", "alloc_intent:", "local:", "param:"} {
			candidates = append(candidates, prefix+path)
		}
	}
	out := []Value(nil)
	seen := map[string]bool{}
	for _, candidate := range candidates {
		if candidate == "" || seen[candidate] {
			continue
		}
		seen[candidate] = true
		if value, ok := values[candidate]; ok {
			out = append(out, value)
		}
	}
	return out
}

// releaseOperationValueMatchesReferenceV1 builds the four IDs of the
// operation value, as the match did before it took the binding value apart.
func releaseOperationValueMatchesReferenceV1(bindingValue string, operationValue string) bool {
	if bindingValue == operationValue {
		return true
	}
	for _, candidate := range valueIDsForPath(operationValue) {
		if candidate == bindingValue {
			return true
		}
	}
	return false
}

// releaseDataflowInputReadsReferenceV1 is the scan as it was written with
// strings.Split, strings.FieldsFunc and a new "owner." string per token.
func releaseDataflowInputReadsReferenceV1(valueID string, inputs []string) bool {
	_, owner, _ := strings.Cut(valueID, ":")
	for _, input := range inputs {
		if releaseOperationValueMatchesReferenceV1(valueID, input) {
			return true
		}
		for _, operand := range strings.Split(input, " ") {
			if strings.HasPrefix(operand, "string:") {
				continue
			}
			for _, token := range strings.FieldsFunc(operand, func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r) &&
					r != '_' && r != '$' && r != '.' && r != ':'
			}) {
				if prefix, path, found := strings.Cut(token, ":"); found {
					switch prefix {
					case "param", "local", "view", "alloc_intent":
						token = path
					default:
						continue
					}
				}
				if token == owner || strings.HasPrefix(token, owner+".") ||
					strings.HasPrefix(owner, token+".") {
					return true
				}
			}
		}
	}
	return false
}

// valuePathNamesForTestV1 lists names with zero, one or two prefixes in front
// of a short, dotted, empty, spaced or long name. The long names do not fit
// the buffer the prefixed lookups write into.
func valuePathNamesForTestV1() []string {
	prefixes := []string{
		"", "view:", "alloc_intent:", "local:", "param:", "derived:", "other:", " ", "view",
	}
	names := []string{
		"", "x", "x.y", "anon", "x ", ":", strings.Repeat("n", 83), strings.Repeat("m", 84),
		strings.Repeat("long.", 40),
	}
	out := make([]string, 0, len(prefixes)*len(prefixes)*len(names))
	for _, first := range prefixes {
		for _, second := range prefixes {
			for _, name := range names {
				out = append(out, first+second+name)
			}
		}
	}
	return out
}

// Looking the candidate names up in place answers like building them first:
// the same values, in the same order, for a map holding any one candidate,
// all of them, or all but one.
func TestSummaryValuesForPathMatchesTheCandidateList(t *testing.T) {
	prefixes := []string{"view:", "alloc_intent:", "local:", "param:"}
	found, several := 0, 0
	for _, path := range valuePathNamesForTestV1() {
		owner := summaryOwnerPath(path)
		keys := []string{path, owner, strings.TrimSpace(path), "", "noise"}
		for _, prefix := range prefixes {
			keys = append(keys, prefix+owner, prefix+path, prefix+strings.TrimSpace(path))
		}
		all := map[string]Value{}
		for _, key := range keys {
			all[key] = Value{ID: "value of " + key}
		}
		maps := []map[string]Value{nil, {}, all}
		for key := range all {
			maps = append(maps, map[string]Value{key: all[key]})
			without := map[string]Value{}
			for other, value := range all {
				if other != key {
					without[other] = value
				}
			}
			maps = append(maps, without)
		}
		for _, values := range maps {
			got := summaryValuesForPath(path, values)
			want := summaryValuesForPathReferenceV1(path, values)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("path %q in %d values: got %d values, want %d",
					path, len(values), len(got), len(want))
			}
			if len(got) > 0 {
				found++
			}
			if len(got) > 1 {
				several++
			}
		}
	}
	if found < 10000 || several < 500 {
		t.Fatalf("the sweep finds values %d times and several values %d times", found, several)
	}

	for _, row := range []struct {
		path string
		keys []string
		want []string
	}{
		{"x", []string{"x", "view:x", "local:x"}, []string{"x"}},
		{"x", []string{"param:x", "local:x", "alloc_intent:x", "view:x"},
			[]string{"view:x", "alloc_intent:x", "local:x", "param:x"}},
		{"local:x", []string{"x", "param:x", "view:local:x", "param:local:x"},
			[]string{"x", "param:x", "view:local:x", "param:local:x"}},
		{"local:x", []string{"local:x", "x"}, []string{"local:x"}},
		{"derived:derived:x", []string{"x", "derived:x", "local:derived:derived:x"},
			[]string{"x", "local:derived:derived:x"}},
		{" x", []string{"x", "view: x", "view:x"}, []string{"x", "view:x", "view: x"}},
		{"view:", []string{"", "view:", "local:", "param:view:"}, []string{"view:"}},
		{"local:", []string{"", "view:", "param:local:"}, []string{"view:", "param:local:"}},
		{"  ", []string{"", "  ", "view:", "view:  "}, nil},
		{"y", []string{"x", "view:x"}, nil},
	} {
		values := map[string]Value{}
		for _, key := range row.keys {
			values[key] = Value{ID: key}
		}
		var got []string
		for _, value := range summaryValuesForPath(row.path, values) {
			got = append(got, value.ID)
		}
		if !reflect.DeepEqual(got, row.want) {
			t.Fatalf("path %q in %q: got %q, want %q", row.path, row.keys, got, row.want)
		}
	}
}

func TestSummaryValuesForPathBuildsNoCandidateNames(t *testing.T) {
	values := map[string]Value{"local:other": {ID: "local:other"}}
	for _, path := range []string{"x", "local:x.field", strings.Repeat("n", 83)} {
		var got []Value
		allocations := testing.AllocsPerRun(100, func() {
			got = summaryValuesForPath(path, values)
		})
		if got != nil || allocations != 0 {
			t.Fatalf("a miss for %q allocates %v times and finds %d values",
				path, allocations, len(got))
		}
	}
}

// Taking an ID apart at the place its path would start answers like building
// the four IDs of the path.
func TestValueIDIsForPathMatchesTheBuiltIDs(t *testing.T) {
	names := valuePathNamesForTestV1()
	for _, kind := range []ValueKind{ValueView, ValueAllocIntent, ValueLocal, ValueParam} {
		names = append(names, valueID(kind, ""), valueID(kind, "x"), string(kind), string(kind)+"x")
	}
	names = append(names, "View:x", "views:x", "xview:x", "view::x", "view;x", "derived:x",
		"viewx", ":x", "x:", "anon", ":anon", "view:anon:", "alloc_intent:view:x")
	matches := 0
	for _, id := range names {
		for _, path := range names {
			want := containsString(valueIDsForPath(path), id)
			if got := valueIDIsForPath(id, path); got != want {
				t.Fatalf("ID %q for path %q: got %v, want %v", id, path, got, want)
			}
			if want {
				matches++
			}
			want = releaseOperationValueMatchesReferenceV1(id, path)
			if got := releaseOperationValueMatches(id, path); got != want {
				t.Fatalf("binding %q against %q: got %v, want %v", id, path, got, want)
			}
		}
	}
	if matches < 400 {
		t.Fatalf("the sweep matches an ID to its path %d times", matches)
	}
	for _, row := range []struct {
		id, path string
		want     bool
	}{
		{"view:x", "x", true}, {"alloc_intent:x", "x", true}, {"local:x", "x", true},
		{"param:x", "x", true}, {"derived:x", "x", false}, {"x", "x", false},
		{":x", "x", false}, {"view:x", "", false}, {"view:anon", "", true},
		{"local:anon", "anon", true}, {"view:", "", false}, {"view:x.y", "x", false},
		{"view:x", "x.y", false}, {"view:view:x", "view:x", true}, {"", "", false},
		{"view", "", false}, {"xlocal:x", "x", false}, {"local:x", "local:x", false},
	} {
		if got := valueIDIsForPath(row.id, row.path); got != row.want {
			t.Fatalf("ID %q for path %q: got %v, want %v", row.id, row.path, got, row.want)
		}
	}
	allocations := testing.AllocsPerRun(100, func() {
		if !releaseOperationValueMatches("alloc_intent:buffer.items", "buffer.items") ||
			releaseOperationValueMatches("local:buffer.items", "buffer.item") {
			t.Fatal("the match answers wrongly")
		}
	})
	if allocations != 0 {
		t.Fatalf("matching a binding to an operation value allocates %v times", allocations)
	}
}

// releaseDataflowOperandsForTestV1 lists pieces of expression path operands:
// plain, dotted and prefixed names, the separators that end a name, text
// labels, non-ASCII letters and digits, and bytes that are not UTF-8.
func releaseDataflowOperandsForTestV1() []string {
	return []string{
		"", "x", "x.y", "x.y.z", "xy", "x.", ".x", "y", "y.x", "X",
		"local:x", "param:x.y", "view:x", "alloc_intent:x", "alloc_intent:x.y", "other:x",
		"local:", ":x", "::x", "x:y", "local:x:y", "local:local:x", "derived:x",
		"string:x", "string:local:x", "astring:x", "x+y", "(x)", "x,y", "f(local:x)",
		"a.b[x.y]", "-x", "x$", "$x", "_x", "x_", "x.y$z", "x-y.z", "!x", "x==y",
		"\xc3\xa9", "x\xc3\xa9", "\xc3\xa9.x", "x.\xc3\xa9", "local:\xc3\xa9",
		"x\xd9\xa3", "\xd9\xa3", "x\xc2\xa0y", "x\xe2\x80\xa8y", "x\xffy", "x\xff", "\xffx",
		"\xff", "x\xc3", "\xc3x.y", "x\x00y", "x\ty", "x\ny",
		// A name that only starts like the text label is still a name.
		"string", "strings", "strings.len", "stringy:x",
	}
}

// The scan over operands and name tokens answers like splitting the input
// into lists first.
func TestReleaseDataflowInputReadsMatchesTheSplitLists(t *testing.T) {
	operands := releaseDataflowOperandsForTestV1()
	inputs := [][]string{nil, {}}
	for _, first := range operands {
		inputs = append(inputs, []string{first})
		for _, second := range operands {
			inputs = append(inputs,
				[]string{first + " " + second},
				[]string{first + second},
				[]string{first, second},
				[]string{" " + first + "  " + second + " "},
			)
		}
	}
	valueIDs := []string{
		"local:x", "x", "param:x.y", "view:x.y.z", ":x", "local:", "", "alloc_intent:y",
		"local:\xc3\xa9", "local:x\xff", "other:x", "local:x:y", "string:x", "local:x$",
		"local:strings", "local:string",
	}
	reads := 0
	for _, valueID := range valueIDs {
		for _, input := range inputs {
			want := releaseDataflowInputReadsReferenceV1(valueID, input)
			if got := releaseDataflowInputReadsV1(valueID, input); got != want {
				t.Fatalf("value %q read by %q: got %v, want %v", valueID, input, got, want)
			}
			if want {
				reads++
			}
		}
	}
	if reads < 5000 {
		t.Fatalf("the sweep reads a value %d times", reads)
	}

	for _, row := range []struct {
		valueID string
		input   string
		want    bool
	}{
		{"local:x", "x", true}, {"local:x", "local:x", true}, {"local:x", "view:x", true},
		{"local:x", "x.len", true}, {"local:x.y", "x", true}, {"local:x", "xy", false},
		{"local:x", "y + x", true}, {"local:x", "f(x,y)", true}, {"local:x", "other:x", false},
		{"local:x", "string:x", false}, {"local:x", "string:a x", true},
		{"local:x", "y string:x", false}, {"local:x", "a.b[param:x.y]", true},
		{"local:x", "x\xc3\xa9", false}, {"local:x", "x\xffy", true},
		{"local:x", "x\xd9\xa3", false}, {"local:x", "x\xc2\xa0y", true},
		{"local:x", "x$", false}, {"local:x", "local:x:y", false}, {"local:x", "", false},
		{"local:x.y", "x.z", false}, {"local:x.y", "x.y.z", true}, {"x", "x", true},
		{"x", "y", false}, {"local:", "view:", true}, {"local:", ".y", true},
		{"local:strings", "strings.len", true}, {"local:string", "string", true},
		{"local:string", "string:x", false},
	} {
		got := releaseDataflowInputReadsV1(row.valueID, []string{row.input})
		if got != row.want {
			t.Fatalf("value %q read by %q: got %v, want %v", row.valueID, row.input, got, row.want)
		}
	}
}

func TestReleaseDataflowInputReadsBuildsNoLists(t *testing.T) {
	inputs := []string{"other.field + count", "f(param:left, local:right.items)", "string:x y"}
	allocations := testing.AllocsPerRun(100, func() {
		if releaseDataflowInputReadsV1("local:buffer.items", inputs) {
			t.Fatal("the inputs read a value they do not name")
		}
	})
	if allocations != 0 {
		t.Fatalf("scanning inputs that read nothing allocates %v times", allocations)
	}
}
